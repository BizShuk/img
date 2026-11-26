package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuditLoggerWritesDailyFileAndPrunesOlderThan30Days(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 11, 26, 9, 0, 0, 0, time.Local)

	// 建置 0 天前（今日）、29 天前（第 30 天，應保留）、30 天前（第 31 天，應刪除）與無關檔案。
	keepToday := filepath.Join(dir, "convert-2026-11-26.jsonl")
	keepBoundary := filepath.Join(dir, "convert-2026-10-28.jsonl")
	expired := filepath.Join(dir, "convert-2026-10-27.jsonl")
	veryOld := filepath.Join(dir, "convert-2026-09-01.jsonl")
	unrelated := filepath.Join(dir, "other.log")

	for _, p := range []string{keepBoundary, expired, veryOld, unrelated} {
		if err := os.WriteFile(p, []byte("old\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	logger := NewAuditLogger(dir, 30)
	logger.now = func() time.Time { return now }

	err := logger.Log(AuditEntry{
		Rule:             "heic-4k-webp",
		SourcePath:       "/tmp/a.heic",
		DestPath:         "/tmp/a.webp",
		SourceFormat:     "heic",
		DestFormat:       "webp",
		SourceBytes:      1024,
		DestBytes:        512,
		OriginalRetained: true,
		OriginalAction:   "retained",
		Status:           "converted",
	})
	if err != nil {
		t.Fatalf("Log: %v", err)
	}

	// 今日檔案應含這筆 JSONL 紀錄。
	raw, err := os.ReadFile(keepToday)
	if err != nil {
		t.Fatalf("read today log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
	}
	var got AuditEntry
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatalf("unmarshal log line: %v", err)
	}
	if got.SourcePath != "/tmp/a.heic" || got.DestPath != "/tmp/a.webp" || !got.OriginalRetained {
		t.Errorf("unexpected audit entry: %+v", got)
	}

	// 保留邊界內檔案與無關檔案；刪除超過 30 天的舊檔。
	for _, p := range []string{keepBoundary, unrelated} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected %s to remain: %v", filepath.Base(p), err)
		}
	}
	for _, p := range []string{expired, veryOld} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("expected %s to be pruned, stat err=%v", filepath.Base(p), err)
		}
	}
}
