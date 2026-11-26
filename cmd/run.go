package cmd

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/model"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	runRuleName  string
	runDryRun    bool
	runOverwrite bool
	runJSON      bool
)

// RunCmd 依 settings.json 中的 rules[] 批次轉換符合條件的影像。
var RunCmd = &cobra.Command{
	Use:   "run",
	Short: "Run configured batch conversion rules from settings.json",
	Long: `讀取設定檔中的 rules[] 並依序執行批次轉檔。
每條規則可設定資料夾、檔名 glob pattern、來源格式與大小/尺寸下限、
目標格式與尺寸、是否保留原檔 (retain_original)，並將所有處理紀錄寫入
<config_dir>/logs/convert-YYYY-MM-DD.jsonl (保留最多 30 天)。`,
	Args: cobra.NoArgs,
	RunE: func(c *cobra.Command, _ []string) error {
		specs, err := loadEnabledRules(runRuleName)
		if err != nil {
			return err
		}
		if len(specs) == 0 {
			if runJSON {
				return writeRunJSON(c.OutOrStdout(), []svc.RuleSummary{})
			}
			fmt.Fprintln(c.OutOrStdout(), "no enabled rules to run")
			return nil
		}

		audit := svc.NewAuditLogger(config.LogsDir(), viper.GetInt(config.KEY_LOG_RETENTION_DAYS))
		summaries := svc.RunRules(specs, svc.RunOptions{
			DryRun:    runDryRun,
			Overwrite: runOverwrite,
			Audit:     audit,
		})

		if runJSON {
			if err := writeRunJSON(c.OutOrStdout(), summaries); err != nil {
				return err
			}
		} else {
			writeRunSummary(c.OutOrStdout(), summaries)
		}

		totalFailed := 0
		for _, s := range summaries {
			totalFailed += s.Failed
			for _, msg := range s.Errors {
				fmt.Fprintln(c.ErrOrStderr(), "error:", msg)
			}
		}
		if totalFailed > 0 {
			return fmt.Errorf("%d file(s) failed during rule execution", totalFailed)
		}
		return nil
	},
}

func init() {
	f := RunCmd.Flags()
	f.StringVar(&runRuleName, "rule", "", "run only the named rule")
	f.BoolVar(&runDryRun, "dry-run", false, "evaluate and log matches without writing outputs or removing originals")
	f.BoolVar(&runOverwrite, "overwrite", false, "overwrite existing output files even when rule overwrite is false")
	f.BoolVar(&runJSON, "json", false, "emit rule summaries as JSON")
}

func loadEnabledRules(filterName string) ([]svc.RuleSpec, error) {
	var rawRules []model.Rule
	if err := viper.UnmarshalKey(config.KEY_RULES, &rawRules); err != nil {
		return nil, fmt.Errorf("parse rules: %w", err)
	}

	defaults := model.Defaults{
		Quality:    viper.GetInt(config.KEY_QUALITY),
		WebpMethod: viper.GetInt(config.KEY_WEBP_METHOD),
		ResizeMode: viper.GetString(config.KEY_RESIZE_MODE),
	}

	var specs []svc.RuleSpec
	for _, r := range rawRules {
		if filterName != "" && r.Name != filterName {
			continue
		}
		if !r.IsEnabled() && filterName == "" {
			continue
		}
		spec, err := r.ResolveAndConvert(defaults)
		if err != nil {
			return nil, err
		}
		specs = append(specs, spec)
	}

	if filterName != "" && len(specs) == 0 {
		return nil, fmt.Errorf("rule %q not found", filterName)
	}
	return specs, nil
}

func writeRunJSON(w io.Writer, summaries []svc.RuleSummary) error {
	if summaries == nil {
		summaries = []svc.RuleSummary{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(summaries)
}

func writeRunSummary(w io.Writer, summaries []svc.RuleSummary) {
	for _, s := range summaries {
		if s.DryRun > 0 {
			fmt.Fprintf(w, "[%s] matched=%d dry_run=%d skipped=%d failed=%d\n",
				s.Rule, s.Matched, s.DryRun, s.Skipped, s.Failed)
		} else {
			fmt.Fprintf(w, "[%s] matched=%d converted=%d skipped=%d failed=%d\n",
				s.Rule, s.Matched, s.Converted, s.Skipped, s.Failed)
		}
		writeResultTable(w, s.Results)
	}
}
