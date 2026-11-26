package svc

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RuleSpec 描述單一已驗證與正規化的批次轉檔規則。
type RuleSpec struct {
	Name           string
	SourceDir      string
	Pattern        string
	Recursive      bool
	FromTypes      []Format
	MinBytes       int64
	MinWidth       int
	MinHeight      int
	OutputDir      string
	RetainOriginal bool
	ArchiveDir     string
	Request        ConvertRequest
}

// RunOptions 控制批次執行行為。
type RunOptions struct {
	DryRun    bool
	Overwrite bool
	Audit     *AuditLogger
}

// RuleSummary 匯總單一規則的執行結果。
type RuleSummary struct {
	Rule      string   `json:"rule"`
	Matched   int      `json:"matched"`
	Converted int      `json:"converted"`
	DryRun    int      `json:"dry_run,omitempty"`
	Skipped   int      `json:"skipped"`
	Failed    int      `json:"failed"`
	Results   []Result `json:"results,omitempty"`
	Errors    []string `json:"errors,omitempty"`
}

// RunRules 依序執行一組規則並寫入轉檔審計日誌。
func RunRules(rules []RuleSpec, opts RunOptions) []RuleSummary {
	summaries := make([]RuleSummary, 0, len(rules))
	for _, r := range rules {
		summaries = append(summaries, RunRule(r, opts))
	}
	return summaries
}

// RunRule 執行單一規則。單一檔案失敗不中斷其餘檔案，且絕不於失敗或 dry-run 時刪除原檔。
func RunRule(rule RuleSpec, opts RunOptions) RuleSummary {
	summary := RuleSummary{Rule: rule.Name}

	files, err := collectRuleFiles(rule)
	if err != nil {
		summary.Failed++
		summary.Errors = append(summary.Errors, err.Error())
		return summary
	}

	req := rule.Request
	if opts.Overwrite {
		req.Overwrite = true
	}

	for _, src := range files {
		info, err := Inspect(src)
		if err != nil || !info.Decodable {
			// 非支援影像或無法解析時略過（除非副檔名本身像影像卻損毀）。
			if isImageExt(filepath.Ext(src)) && err != nil {
				summary.Failed++
				summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %v", src, err))
				logAudit(opts.Audit, AuditEntry{
					Rule:             rule.Name,
					SourcePath:       src,
					OriginalRetained: true,
					OriginalAction:   "retained",
					Status:           "failed",
					Error:            err.Error(),
				})
			}
			continue
		}

		if !matchesRuleFilter(rule, info) {
			continue
		}
		summary.Matched++

		dest := resolveRuleDest(rule, src)

		if filepath.Clean(src) == filepath.Clean(dest) && !req.Overwrite {
			summary.Skipped++
			continue
		}
		if !req.Overwrite {
			if _, err := os.Stat(dest); err == nil {
				summary.Skipped++
				reconcileExistingOutput(rule, opts, &summary, src, dest, info, req.Target)
				continue
			}
		}

		if opts.DryRun {
			summary.DryRun++
			action := "retained"
			retained := true
			if !rule.RetainOriginal {
				retained = false
				action = plannedOriginalAction(rule, src, dest)
			}
			logAudit(opts.Audit, AuditEntry{
				Rule:             rule.Name,
				SourcePath:       src,
				DestPath:         dest,
				SourceFormat:     string(info.Format),
				DestFormat:       string(req.Target),
				SourceBytes:      info.Bytes,
				SourceWidth:      info.Width,
				SourceHeight:     info.Height,
				OriginalRetained: retained,
				OriginalAction:   action,
				Status:           "dry_run",
			})
			continue
		}

		res, err := ConvertFile(src, dest, req)
		if err != nil {
			summary.Failed++
			summary.Errors = append(summary.Errors, fmt.Sprintf("%s: %v", src, err))
			logAudit(opts.Audit, AuditEntry{
				Rule:             rule.Name,
				SourcePath:       src,
				DestPath:         dest,
				SourceFormat:     string(info.Format),
				DestFormat:       string(req.Target),
				SourceBytes:      info.Bytes,
				SourceWidth:      info.Width,
				SourceHeight:     info.Height,
				OriginalRetained: true,
				OriginalAction:   "retained",
				Status:           "failed",
				Error:            err.Error(),
			})
			continue
		}

		action, retained, origErr := handleOriginal(rule, src, dest)
		if origErr != nil {
			summary.Failed++
			summary.Errors = append(summary.Errors, fmt.Sprintf("%s: handle original: %v", src, origErr))
			logAudit(opts.Audit, AuditEntry{
				Rule:             rule.Name,
				SourcePath:       src,
				DestPath:         dest,
				SourceFormat:     string(info.Format),
				DestFormat:       string(res.Format),
				SourceBytes:      res.SourceBytes,
				DestBytes:        res.Bytes,
				SourceWidth:      info.Width,
				SourceHeight:     info.Height,
				DestWidth:        res.Width,
				DestHeight:       res.Height,
				OriginalRetained: true,
				OriginalAction:   "retained",
				Status:           "failed",
				Error:            origErr.Error(),
			})
			continue
		}

		summary.Converted++
		summary.Results = append(summary.Results, res)
		logAudit(opts.Audit, AuditEntry{
			Rule:             rule.Name,
			SourcePath:       src,
			DestPath:         dest,
			SourceFormat:     string(info.Format),
			DestFormat:       string(res.Format),
			SourceBytes:      res.SourceBytes,
			DestBytes:        res.Bytes,
			SourceWidth:      info.Width,
			SourceHeight:     info.Height,
			DestWidth:        res.Width,
			DestHeight:       res.Height,
			OriginalRetained: retained,
			OriginalAction:   action,
			Status:           "converted",
		})
	}

	return summary
}

func collectRuleFiles(rule RuleSpec) ([]string, error) {
	stat, err := os.Stat(rule.SourceDir)
	if err != nil {
		return nil, fmt.Errorf("source_dir %s: %w", rule.SourceDir, err)
	}
	if !stat.IsDir() {
		return nil, fmt.Errorf("source_dir %s is not a directory", rule.SourceDir)
	}

	var files []string
	if rule.Recursive {
		err = filepath.WalkDir(rule.SourceDir, func(path string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() {
				return nil
			}
			if strings.HasPrefix(d.Name(), ".img-") {
				return nil
			}
			if matchGlobList(rule.Pattern, d.Name()) {
				files = append(files, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	} else {
		entries, err := os.ReadDir(rule.SourceDir)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".img-") {
				continue
			}
			if matchGlobList(rule.Pattern, e.Name()) {
				files = append(files, filepath.Join(rule.SourceDir, e.Name()))
			}
		}
	}

	sort.Strings(files)
	return files, nil
}

// matchGlobList 支援逗號分隔的多組 glob pattern，並對檔名做大小寫無關比對。
func matchGlobList(patterns, filename string) bool {
	if strings.TrimSpace(patterns) == "" || strings.TrimSpace(patterns) == "*" {
		return true
	}
	lowerName := strings.ToLower(filename)
	for _, raw := range strings.Split(patterns, ",") {
		p := strings.ToLower(strings.TrimSpace(raw))
		if p == "" {
			continue
		}
		if ok, err := filepath.Match(p, lowerName); err == nil && ok {
			return true
		}
	}
	return false
}

func matchesRuleFilter(rule RuleSpec, info Info) bool {
	if len(rule.FromTypes) > 0 {
		matched := false
		for _, f := range rule.FromTypes {
			if info.Format == f {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}

	if rule.MinBytes > 0 && info.Bytes < rule.MinBytes {
		return false
	}

	effW, effH := info.Width, info.Height
	if rule.Request.AutoRotate && info.Orientation >= 5 && info.Orientation <= 8 {
		effW, effH = effH, effW
	}
	if rule.MinWidth > 0 && effW < rule.MinWidth {
		return false
	}
	if rule.MinHeight > 0 && effH < rule.MinHeight {
		return false
	}
	return true
}

func resolveRuleDest(rule RuleSpec, src string) string {
	if rule.OutputDir == "" {
		return replaceExt(src, rule.Request.Target.Ext())
	}
	if rule.Recursive {
		if rel, err := filepath.Rel(rule.SourceDir, src); err == nil {
			return filepath.Join(rule.OutputDir, replaceExt(rel, rule.Request.Target.Ext()))
		}
	}
	return filepath.Join(rule.OutputDir, replaceExt(filepath.Base(src), rule.Request.Target.Ext()))
}

// reconcileExistingOutput 在輸出檔已存在 (先前執行產生) 時, 依 retain_original=false 處置原檔.
// 僅當既有輸出可解碼且格式符合目標時才動原檔, 避免把無關或損毀的同名檔當成成品.
func reconcileExistingOutput(rule RuleSpec, opts RunOptions, summary *RuleSummary, src, dest string, info Info, target Format) {
	if rule.RetainOriginal {
		return
	}
	out, err := Inspect(dest)
	if err != nil || !out.Decodable || out.Format != target {
		return
	}
	entry := AuditEntry{
		Rule:         rule.Name,
		SourcePath:   src,
		DestPath:     dest,
		SourceFormat: string(info.Format),
		DestFormat:   string(out.Format),
		SourceBytes:  info.Bytes,
		DestBytes:    out.Bytes,
		SourceWidth:  info.Width,
		SourceHeight: info.Height,
		DestWidth:    out.Width,
		DestHeight:   out.Height,
	}
	if opts.DryRun {
		entry.OriginalAction = plannedOriginalAction(rule, src, dest)
		entry.Status = "dry_run"
		logAudit(opts.Audit, entry)
		return
	}
	action, retained, err := handleOriginal(rule, src, dest)
	entry.OriginalAction, entry.OriginalRetained = action, retained
	entry.Status = "existing_output"
	if err != nil {
		summary.Failed++
		summary.Errors = append(summary.Errors, fmt.Sprintf("%s: handle original: %v", src, err))
		entry.OriginalAction, entry.OriginalRetained = "retained", true
		entry.Status, entry.Error = "failed", err.Error()
	}
	logAudit(opts.Audit, entry)
}

func plannedOriginalAction(rule RuleSpec, src, dest string) string {
	if filepath.Clean(src) == filepath.Clean(dest) {
		return "replaced"
	}
	if rule.ArchiveDir != "" {
		return "archived"
	}
	return "deleted"
}

func handleOriginal(rule RuleSpec, src, dest string) (action string, retained bool, err error) {
	if filepath.Clean(src) == filepath.Clean(dest) {
		return "replaced", false, nil
	}
	if rule.RetainOriginal {
		return "retained", true, nil
	}
	if rule.ArchiveDir != "" {
		archivePath := filepath.Join(rule.ArchiveDir, filepath.Base(src))
		if rule.Recursive {
			if rel, rerr := filepath.Rel(rule.SourceDir, src); rerr == nil {
				archivePath = filepath.Join(rule.ArchiveDir, rel)
			}
		}
		if err := moveFile(src, archivePath); err != nil {
			return "", true, err
		}
		return "archived", false, nil
	}
	if err := os.Remove(src); err != nil {
		return "", true, err
	}
	return "deleted", false, nil
}

func moveFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// 跨磁碟區時改以複製 + 移除。
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(dst)
		return err
	}
	return os.Remove(src)
}

func logAudit(l *AuditLogger, entry AuditEntry) {
	if l == nil {
		return
	}
	_ = l.Log(entry)
}
