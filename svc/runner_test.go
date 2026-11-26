package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRunRuleConvertsHEICAndLogsAndRetainsOrDeletesOriginal(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	logsDir := t.TempDir()

	// 產生一個大圖 (800x600) 與一個小圖 (100x100) 的真實 HEIC。
	bigHEIC := seed(t, srcDir, "IMG_BIG.HEIC", FORMAT_HEIC, 800, 600, true)
	smallHEIC := seed(t, srcDir, "IMG_SMALL.HEIC", FORMAT_HEIC, 100, 100, true)
	otherPNG := seed(t, srcDir, "ignore.png", FORMAT_PNG, 800, 600, true)

	fixedNow := time.Date(2026, 11, 26, 9, 0, 0, 0, time.Local)
	audit := NewAuditLogger(logsDir, 30)
	audit.now = func() time.Time { return fixedNow }

	rule := RuleSpec{
		Name:           "heic-4k-webp",
		SourceDir:      srcDir,
		Pattern:        "*.heic",
		FromTypes:      []Format{FORMAT_HEIC},
		MinWidth:       400,
		OutputDir:      outDir,
		RetainOriginal: false,
		Request: ConvertRequest{
			Target:       FORMAT_WEBP,
			Resize:       ResizeSpec{Width: 400, Mode: MODE_FIT},
			Encode:       EncodeOptions{Quality: 82, Method: 4},
			AutoRotate:   true,
			PreserveExif: true,
		},
	}

	summary := RunRule(rule, RunOptions{Audit: audit})
	if summary.Matched != 1 || summary.Converted != 1 || summary.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", summary)
	}

	// 大圖已轉成 400x300 WebP，且因 retain_original=false 已被移除。
	outWebP := filepath.Join(outDir, "IMG_BIG.webp")
	info, err := Inspect(outWebP)
	if err != nil {
		t.Fatalf("inspect output: %v", err)
	}
	if info.Format != FORMAT_WEBP || info.Width != 400 || info.Height != 300 {
		t.Errorf("output = %dx%d %s, want 400x300 webp", info.Width, info.Height, info.Format)
	}
	if _, err := os.Stat(bigHEIC); !os.IsNotExist(err) {
		t.Errorf("big HEIC should have been removed when retain_original=false")
	}

	// 小圖因未達 MinWidth 且 PNG 不符合 pattern/from_types，原檔應保留。
	if _, err := os.Stat(smallHEIC); err != nil {
		t.Errorf("small HEIC should be untouched: %v", err)
	}
	if _, err := os.Stat(otherPNG); err != nil {
		t.Errorf("other PNG should be untouched: %v", err)
	}

	// 審計日誌應記錄來源與目的路徑。
	logRaw, err := os.ReadFile(filepath.Join(logsDir, "convert-2026-11-26.jsonl"))
	if err != nil {
		t.Fatalf("read audit log: %v", err)
	}
	var entry AuditEntry
	if err := json.Unmarshal([]byte(strings.TrimSpace(string(logRaw))), &entry); err != nil {
		t.Fatalf("unmarshal audit log: %v", err)
	}
	if entry.SourcePath != bigHEIC || entry.DestPath != outWebP || entry.OriginalRetained || entry.OriginalAction != "deleted" {
		t.Errorf("unexpected audit entry: %+v", entry)
	}
}

func TestRunRuleDryRunDoesNotWriteOrDelete(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	src := seed(t, srcDir, "a.png", FORMAT_PNG, 200, 200, true)

	rule := RuleSpec{
		Name:           "dry",
		SourceDir:      srcDir,
		Pattern:        "*.png",
		OutputDir:      outDir,
		RetainOriginal: false,
		Request: ConvertRequest{
			Target: FORMAT_WEBP,
			Resize: ResizeSpec{Mode: MODE_FIT},
		},
	}

	summary := RunRule(rule, RunOptions{DryRun: true})
	if summary.DryRun != 1 || summary.Converted != 0 {
		t.Fatalf("unexpected dry-run summary: %+v", summary)
	}
	if _, err := os.Stat(src); err != nil {
		t.Errorf("dry-run must keep source file: %v", err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "a.webp")); !os.IsNotExist(err) {
		t.Errorf("dry-run must not write output file")
	}
}

func TestRunRuleArchiveDirMovesOriginal(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	archDir := t.TempDir()
	src := seed(t, srcDir, "photo.jpg", FORMAT_JPEG, 320, 240, true)

	rule := RuleSpec{
		Name:           "archive-test",
		SourceDir:      srcDir,
		Pattern:        "*.jpg",
		OutputDir:      outDir,
		RetainOriginal: false,
		ArchiveDir:     archDir,
		Request: ConvertRequest{
			Target: FORMAT_WEBP,
			Resize: ResizeSpec{Mode: MODE_FIT},
		},
	}

	summary := RunRule(rule, RunOptions{})
	if summary.Converted != 1 || summary.Failed != 0 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("source should be moved out of srcDir")
	}
	if _, err := os.Stat(filepath.Join(archDir, "photo.jpg")); err != nil {
		t.Errorf("source should exist in archiveDir: %v", err)
	}
}

func TestRunRuleExistingOutputRemovesOriginalOnRerun(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	src := seed(t, srcDir, "a.png", FORMAT_PNG, 200, 200, true)

	rule := RuleSpec{
		Name:           "rerun",
		SourceDir:      srcDir,
		Pattern:        "*.png",
		OutputDir:      outDir,
		RetainOriginal: true,
		Request:        ConvertRequest{Target: FORMAT_WEBP, Resize: ResizeSpec{Mode: MODE_FIT}},
	}
	if s := RunRule(rule, RunOptions{}); s.Converted != 1 {
		t.Fatalf("first run: %+v", s)
	}

	rule.RetainOriginal = false
	s := RunRule(rule, RunOptions{})
	if s.Skipped != 1 || s.Failed != 0 {
		t.Fatalf("rerun: %+v", s)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("original should be removed when output already exists and retain_original=false")
	}
}
