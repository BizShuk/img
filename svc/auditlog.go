package svc

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	AUDIT_LOG_PREFIX       = "convert-"
	AUDIT_LOG_EXT          = ".jsonl"
	AUDIT_DATE_FMT         = "2006-01-02"
	DEFAULT_RETENTION_DAYS = 30
)

// AuditEntry 記錄單一檔案的轉檔結果與原檔處置狀態。
type AuditEntry struct {
	Timestamp        string `json:"timestamp"`
	Rule             string `json:"rule"`
	SourcePath       string `json:"source_path"`
	DestPath         string `json:"dest_path,omitempty"`
	SourceFormat     string `json:"source_format,omitempty"`
	DestFormat       string `json:"dest_format,omitempty"`
	SourceBytes      int64  `json:"source_bytes,omitempty"`
	DestBytes        int64  `json:"dest_bytes,omitempty"`
	SourceWidth      int    `json:"source_width,omitempty"`
	SourceHeight     int    `json:"source_height,omitempty"`
	DestWidth        int    `json:"dest_width,omitempty"`
	DestHeight       int    `json:"dest_height,omitempty"`
	OriginalRetained bool   `json:"original_retained"`
	OriginalAction   string `json:"original_action"`
	Status           string `json:"status"`
	Error            string `json:"error,omitempty"`
}

// AuditLogger 將轉檔明細以每日日期輪替寫入 <logsDir>/convert-YYYY-MM-DD.jsonl，
// 並自動清理超過保留天數的舊檔。
type AuditLogger struct {
	dir           string
	retentionDays int
	now           func() time.Time
	mu            sync.Mutex
	prunedDate    string
}

// NewAuditLogger 建立紀錄器；dir 為空時寫入為 no-op（供未啟用 config 的測試使用）。
func NewAuditLogger(dir string, retentionDays int) *AuditLogger {
	if retentionDays <= 0 {
		retentionDays = DEFAULT_RETENTION_DAYS
	}
	return &AuditLogger{
		dir:           dir,
		retentionDays: retentionDays,
		now:           time.Now,
	}
}

// Log 寫入一筆轉檔紀錄，並在日期切換或首次寫入時執行過期日誌清理。
func (l *AuditLogger) Log(entry AuditEntry) error {
	if l == nil || l.dir == "" {
		return nil
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	if entry.Timestamp == "" {
		entry.Timestamp = now.Format(time.RFC3339)
	}

	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return fmt.Errorf("create audit log dir: %w", err)
	}

	today := now.Format(AUDIT_DATE_FMT)
	if l.prunedDate != today {
		if err := l.pruneLocked(now); err != nil {
			return err
		}
		l.prunedDate = today
	}

	line, err := json.Marshal(entry)
	if err != nil {
		return fmt.Errorf("marshal audit entry: %w", err)
	}

	logPath := filepath.Join(l.dir, AUDIT_LOG_PREFIX+today+AUDIT_LOG_EXT)
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open audit log %s: %w", logPath, err)
	}
	defer f.Close()

	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write audit log: %w", err)
	}
	return nil
}

// Prune 清理超過 retentionDays 天的每日轉檔紀錄。
func (l *AuditLogger) Prune() error {
	if l == nil || l.dir == "" {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pruneLocked(l.now())
}

func (l *AuditLogger) pruneLocked(now time.Time) error {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("read audit log dir: %w", err)
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	// 保留含今日在內最近 retentionDays 天的每日紀錄（例如 30 天即保留 today 與前 29 天）。
	cutoff := today.AddDate(0, 0, -(l.retentionDays - 1))

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		d, ok := parseAuditLogDate(e.Name(), now.Location())
		if !ok {
			continue
		}
		if d.Before(cutoff) {
			if err := os.Remove(filepath.Join(l.dir, e.Name())); err != nil && !os.IsNotExist(err) {
				return fmt.Errorf("remove expired log %s: %w", e.Name(), err)
			}
		}
	}
	return nil
}

func parseAuditLogDate(name string, loc *time.Location) (time.Time, bool) {
	if !strings.HasPrefix(name, AUDIT_LOG_PREFIX) || !strings.HasSuffix(name, AUDIT_LOG_EXT) {
		return time.Time{}, false
	}
	dateStr := strings.TrimSuffix(strings.TrimPrefix(name, AUDIT_LOG_PREFIX), AUDIT_LOG_EXT)
	t, err := time.ParseInLocation(AUDIT_DATE_FMT, dateStr, loc)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}
