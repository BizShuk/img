package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	convertFormat         string
	convertOutput         string
	convertWidth          int
	convertHeight         int
	convertScale          float64
	convertMode           string
	convertUpscale        bool
	convertQuality        int
	convertMethod         int
	convertLossless       bool
	convertNoRotate       bool
	convertStripExif      bool
	convertFirstFrame     bool
	convertOverwrite      bool
	convertDeleteOriginal bool
	convertJSON           bool
)

// ConvertCmd 在支援的格式之間轉換影像並調整尺寸。
var ConvertCmd = &cobra.Command{
	Use:   "convert <path>... -f <format>",
	Short: "Convert images between webp, jpg, png, heic, avif and tiff, optionally resizing",
	Long: `在 webp / jpg / png / heic / avif / tiff 之間轉換影像，並可同時調整尺寸。
來源支援 jpg / png / webp / gif / tiff / heic / avif / svg。svg 會先光柵化，不能當 -f 的目標。

輸入接受多個檔案路徑，也接受目錄（只掃該層，不遞迴）。
-o 指向目錄時逐檔輸出並沿用原檔名；指向檔名時只允許單一輸入；
未給時輸出到原檔旁邊。預設不覆寫既有檔案且保留原檔。`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		req, err := buildConvertRequest(c)
		if err != nil {
			return err
		}
		return runTransformCommand(c, args, req, convertDeleteOriginal, convertJSON, "cli")
	},
}

func runTransformCommand(c *cobra.Command, args []string, req svc.ConvertRequest, deleteOriginal, asJSON bool, rule string) error {
	results, errs := svc.Convert(args, req)

	audit := svc.NewAuditLogger(config.LogsDir(), viper.GetInt(config.KEY_LOG_RETENTION_DAYS))
	for i := range results {
		action := "retained"
		retained := true
		if deleteOriginal && results[i].Source != results[i].Dest {
			if rerr := os.Remove(results[i].Source); rerr != nil {
				errs = append(errs, fmt.Errorf("%s: remove original: %w", results[i].Source, rerr))
			} else {
				action = "deleted"
				retained = false
			}
		} else if results[i].Source == results[i].Dest {
			action = "replaced"
			retained = false
		}
		_ = audit.Log(svc.AuditEntry{
			Rule:             rule,
			SourcePath:       results[i].Source,
			DestPath:         results[i].Dest,
			SourceFormat:     string(results[i].SourceFormat),
			DestFormat:       string(results[i].Format),
			SourceBytes:      results[i].SourceBytes,
			DestBytes:        results[i].Bytes,
			SourceWidth:      results[i].SourceWidth,
			SourceHeight:     results[i].SourceHeight,
			DestWidth:        results[i].Width,
			DestHeight:       results[i].Height,
			OriginalRetained: retained,
			OriginalAction:   action,
			Status:           "converted",
		})
	}

	if asJSON {
		if err := writeResultJSON(c.OutOrStdout(), results); err != nil {
			return err
		}
	} else {
		writeResultTable(c.OutOrStdout(), results)
	}

	if len(results) == 0 && len(errs) > 0 {
		return errors.Join(errs...)
	}
	reportErrors(c.ErrOrStderr(), errs)
	return nil
}

func init() {
	f := ConvertCmd.Flags()
	f.StringVarP(&convertFormat, "format", "f", "", "target format: webp, jpg, png, heic, avif or tiff (required)")
	f.StringVarP(&convertOutput, "output", "o", "", "output file or directory (default: alongside the source)")
	f.IntVarP(&convertWidth, "width", "w", 0, "target width in pixels")
	f.IntVarP(&convertHeight, "height", "H", 0, "target height in pixels")
	f.Float64Var(&convertScale, "scale", 0, "scale factor, e.g. 0.5 (cannot be combined with --width/--height)")
	f.StringVar(&convertMode, "mode", "", "how to fit both dimensions: fit, cover or exact (default from settings)")
	f.BoolVar(&convertUpscale, "upscale", false, "allow enlarging images smaller than the target")
	f.IntVarP(&convertQuality, "quality", "q", 0, "encode quality 1-100 for webp, jpg, heic, avif and tiff; rejected for png")
	f.IntVar(&convertMethod, "method", 0, "compression effort (0-6 webp, 0-9 heic/avif; default from settings)")
	f.BoolVar(&convertLossless, "lossless", false, "encode losslessly (webp, heic, avif, tiff), ignoring --quality")
	f.BoolVar(&convertNoRotate, "no-auto-rotate", false, "keep the stored pixel orientation instead of applying EXIF rotation")
	f.BoolVar(&convertStripExif, "strip-exif", false, "drop capture time, camera and GPS metadata instead of carrying it over")
	f.BoolVar(&convertFirstFrame, "first-frame", false, "flatten an animated source to its first frame")
	f.BoolVar(&convertOverwrite, "overwrite", false, "replace existing output files")
	f.BoolVar(&convertDeleteOriginal, "delete-original", false, "delete source file after successful conversion")
	f.BoolVar(&convertJSON, "json", false, "emit a JSON array instead of a table")

	if err := ConvertCmd.MarkFlagRequired("format"); err != nil {
		panic(err)
	}
}

func buildConvertRequest(c *cobra.Command) (svc.ConvertRequest, error) {
	target, err := svc.ParseTargetFormat(convertFormat)
	if err != nil {
		return svc.ConvertRequest{}, err
	}
	if convertLossless && target != svc.FORMAT_WEBP && target != svc.FORMAT_HEIC && target != svc.FORMAT_AVIF && target != svc.FORMAT_TIFF {
		return svc.ConvertRequest{}, fmt.Errorf("--lossless does not apply to %s", target)
	}
	if target == svc.FORMAT_PNG && c.Flags().Changed("quality") {
		return svc.ConvertRequest{}, fmt.Errorf("--quality does not apply to png; png uses compression 0-9")
	}

	modeName := convertMode
	if !c.Flags().Changed("mode") {
		modeName = viper.GetString(config.KEY_RESIZE_MODE)
	}
	mode, err := svc.ParseMode(modeName)
	if err != nil {
		return svc.ConvertRequest{}, err
	}

	quality := convertQuality
	if !c.Flags().Changed("quality") {
		quality = viper.GetInt(config.KEY_QUALITY)
	}
	method := convertMethod
	if !c.Flags().Changed("method") {
		method = viper.GetInt(config.KEY_WEBP_METHOD)
	}

	resize := svc.ResizeSpec{
		Width:   convertWidth,
		Height:  convertHeight,
		Scale:   convertScale,
		Mode:    mode,
		Upscale: convertUpscale,
	}
	if err := resize.Validate(); err != nil {
		return svc.ConvertRequest{}, err
	}

	return svc.ConvertRequest{
		Target:       target,
		Resize:       resize,
		Encode:       svc.EncodeOptions{Quality: quality, Lossless: convertLossless, Method: method},
		AutoRotate:   !convertNoRotate,
		PreserveExif: !convertStripExif,
		FirstFrame:   convertFirstFrame,
		Overwrite:    convertOverwrite,
		Output:       convertOutput,
	}, nil
}

func writeResultJSON(w io.Writer, results []svc.Result) error {
	if results == nil {
		results = []svc.Result{}
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(results)
}

func writeResultTable(w io.Writer, results []svc.Result) {
	for _, r := range results {
		notes := ""
		if r.SourceFrames > 1 {
			notes += fmt.Sprintf("  %d/%d frames", r.Frames, r.SourceFrames)
		}
		switch {
		case r.Exif && r.ExifReduced:
			notes += "  exif kept (reduced)"
		case r.Exif:
			notes += "  exif kept"
		}
		fmt.Fprintf(w, "%s -> %s  %s %dx%d  %s -> %s (%s)%s\n",
			r.Source, r.Dest, r.Format, r.Width, r.Height,
			humanBytes(r.SourceBytes), humanBytes(r.Bytes), sizeDelta(r.SourceBytes, r.Bytes), notes)
	}
}

func sizeDelta(before, after int64) string {
	if before <= 0 {
		return "n/a"
	}
	pct := (float64(after) - float64(before)) / float64(before) * 100
	return fmt.Sprintf("%+.0f%%", pct)
}
