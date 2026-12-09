package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
)

var (
	contentJSON   bool
	contentColors int
)

// ContentCmd 解碼像素並回報平均亮度與主色。analyze 不解碼，所以這項不放在那裡。
var ContentCmd = &cobra.Command{
	Use:   "content <path>...",
	Short: "Decode pixels and report brightness and dominant colors",
	Long: `解碼影像像素，回報平均亮度與主色。

亮度是 Rec. 709 相對亮度，範圍 0 到 1。主色把取樣像素量化後取占比最高的幾色，
以 #rrggbb 與占比表示。完全透明的像素不計入。

長邊超過 64 px 時以格點取樣，仍是解碼後的像素。動畫只解第一格。
--json 供腳本與 AI 消費。`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		if contentColors < 1 || contentColors > svc.CONTENT_COLORS_MAX {
			return fmt.Errorf("--colors must be between 1 and %d", svc.CONTENT_COLORS_MAX)
		}

		reports, errs := svc.ContentAll(args, contentColors)

		if contentJSON {
			if err := writeContentJSON(c.OutOrStdout(), reports); err != nil {
				return err
			}
		} else {
			writeContentTable(c.OutOrStdout(), reports)
		}

		if len(reports) == 0 && len(errs) > 0 {
			return errors.Join(errs...)
		}
		reportErrors(c.ErrOrStderr(), errs)
		return nil
	},
}

func init() {
	ContentCmd.Flags().BoolVar(&contentJSON, "json", false, "emit a JSON array instead of a table")
	ContentCmd.Flags().IntVar(&contentColors, "colors", svc.CONTENT_COLORS_DEFAULT, "number of dominant colors to report (1-12)")
}

func writeContentJSON(w io.Writer, reports []svc.ContentReport) error {
	if reports == nil {
		reports = []svc.ContentReport{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(reports)
}

func writeContentTable(w io.Writer, reports []svc.ContentReport) {
	for i, report := range reports {
		if i > 0 {
			fmt.Fprintln(w)
		}
		row(w, "file", report.Path)
		row(w, "format", string(report.Format))
		row(w, "size", fmt.Sprintf("%d x %d", report.Width, report.Height))
		row(w, "brightness", fmt.Sprintf("%.4f", report.Brightness))
		if len(report.Colors) == 0 {
			row(w, "colors", "none")
		} else {
			for j, color := range report.Colors {
				label := ""
				if j == 0 {
					label = "colors"
				}
				fmt.Fprintf(w, "%-10s%s  %.1f%%\n", label, color.Hex, color.Share*100)
			}
		}
		if report.Frames > 1 {
			row(w, "frames", fmt.Sprintf("%d (first frame)", report.Frames))
		}
	}
}
