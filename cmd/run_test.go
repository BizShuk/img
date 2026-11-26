package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/viper"
)

func TestRunExecutesConfiguredRules(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()
	src := seedPNG(t, srcDir, "shot.png", 400, 300)

	viper.Set(config.KEY_RULES, []map[string]any{
		{
			"name":            "png-to-webp",
			"enabled":         true,
			"source_dir":      srcDir,
			"pattern":         "*.png",
			"from_types":      []string{"png"},
			"to_type":         "webp",
			"output_dir":      outDir,
			"retain_original": false,
			"resize": map[string]any{
				"width": 200,
				"mode":  "fit",
			},
		},
		{
			"name":       "disabled-rule",
			"enabled":    false,
			"source_dir": "/nonexistent/path",
			"to_type":    "webp",
		},
	})
	defer viper.Set(config.KEY_RULES, nil)

	out, err := run(t, RunCmd, "--json")
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	var summaries []svc.RuleSummary
	if err := json.Unmarshal([]byte(out), &summaries); err != nil {
		t.Fatalf("unmarshal run json: %v\n%s", err, out)
	}
	if len(summaries) != 1 || summaries[0].Converted != 1 {
		t.Fatalf("unexpected summaries: %+v", summaries)
	}
	if _, err := os.Stat(src); !os.IsNotExist(err) {
		t.Errorf("source should be removed when retain_original=false")
	}
	info, err := svc.Inspect(filepath.Join(outDir, "shot.webp"))
	if err != nil {
		t.Fatalf("inspect output: %v", err)
	}
	if info.Width != 200 || info.Height != 150 {
		t.Errorf("output = %dx%d, want 200x150", info.Width, info.Height)
	}
}

func TestRunRejectsUnknownRuleFilter(t *testing.T) {
	viper.Set(config.KEY_RULES, []map[string]any{})
	defer viper.Set(config.KEY_RULES, nil)

	if _, err := run(t, RunCmd, "--rule", "missing"); err == nil {
		t.Error("expected error when --rule matches no rule")
	}
}
