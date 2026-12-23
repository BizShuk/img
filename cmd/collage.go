package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	collageFormat      string
	collageOutput      string
	collageArrangement string
	collageRatio       string
	collageWidth       int
	collageHeight      int
	collageGap         int
	collageMargin      int
	collageBackground  string
	collageCell        string
	collageQuality     int
	collageMethod      int
	collageLossless    bool
	collageNoRotate    bool
	collageOverwrite   bool
	collageJSON        bool
)

// CollageCmd 把多張影像排成一張圖.
var CollageCmd = &cobra.Command{
	Use:   "collage <path>... -o <file>",
	Short: "Arrange images into one picture",
	Long: `把多張影像依順序排成一張圖, 由左至右, 再由上至下.
來源支援 jpg / png / webp / gif / tiff / heic / avif / svg. 動畫只取第一格.

--arrangement 為 grid (預設, 接近正方形), horizontal, vertical, 或 CxR (欄 x 列, 例如 3x2).
格子數可以多於圖片數, 空格用 --background 填滿. 格子數少於圖片數會拒絕.

--ratio 是畫布長寬比 W:H. 只給 -w 或 -H 時用它補上另一邊.
都沒給時, 長邊為 1920, 而且每格是正方形.
--cell cover 會填滿格子並置中裁切; fit 會整張放進格子, 留白用背景色.

-o 必須是單檔. 未指定 -f 時依 -o 副檔名決定格式. 預設不覆寫. 來源檔一律保留.`,
	Args: cobra.MinimumNArgs(2),
	RunE: func(c *cobra.Command, args []string) error {
		req, err := buildCollageRequest(c, args)
		if err != nil {
			return err
		}
		res, err := svc.Collage(req)
		if err != nil {
			return err
		}
		audit := svc.NewAuditLogger(config.LogsDir(), viper.GetInt(config.KEY_LOG_RETENTION_DAYS))
		_ = audit.Log(svc.AuditEntry{
			Rule:             "collage",
			SourcePath:       strings.Join(res.Sources, ", "),
			DestPath:         res.Dest,
			DestFormat:       string(res.Format),
			DestBytes:        res.Bytes,
			DestWidth:        res.Width,
			DestHeight:       res.Height,
			OriginalRetained: true,
			OriginalAction:   "retained",
			Status:           "collaged",
		})
		if collageJSON {
			return writeCollageJSON(c.OutOrStdout(), res)
		}
		writeCollageLine(c.OutOrStdout(), res)
		return nil
	},
}

func init() {
	f := CollageCmd.Flags()
	f.StringVarP(&collageFormat, "format", "f", "", "target format: webp, jpg, png, heic, avif or tiff (default: output extension)")
	f.StringVarP(&collageOutput, "output", "o", "", "output file (required)")
	f.StringVar(&collageArrangement, "arrangement", "grid", "grid, horizontal, vertical, or CxR such as 3x2")
	f.StringVar(&collageRatio, "ratio", "", "canvas aspect ratio W:H, such as 16:9 or 1:1")
	f.IntVarP(&collageWidth, "width", "w", 0, "canvas width in pixels")
	f.IntVarP(&collageHeight, "height", "H", 0, "canvas height in pixels")
	f.IntVar(&collageGap, "gap", 0, "pixels between cells")
	f.IntVar(&collageMargin, "margin", 0, "pixels around the grid")
	f.StringVar(&collageBackground, "background", "#ffffff", "opaque cell and gap color, #RGB or #RRGGBB")
	f.StringVar(&collageCell, "cell", "cover", "how each image fills its cell: cover or fit")
	f.IntVarP(&collageQuality, "quality", "q", 0, "encode quality 1-100 for webp, jpg, heic, avif and tiff; rejected for png")
	f.IntVar(&collageMethod, "method", 0, "compression effort (0-6 webp, 0-9 heic/avif; default from settings)")
	f.BoolVar(&collageLossless, "lossless", false, "encode losslessly (webp, heic, avif, tiff), ignoring --quality")
	f.BoolVar(&collageNoRotate, "no-auto-rotate", false, "keep the stored pixel orientation instead of applying EXIF rotation")
	f.BoolVar(&collageOverwrite, "overwrite", false, "replace an existing output file")
	f.BoolVar(&collageJSON, "json", false, "emit one JSON object instead of a line")

	if err := CollageCmd.MarkFlagRequired("output"); err != nil {
		panic(err)
	}
}

func buildCollageRequest(c *cobra.Command, sources []string) (svc.CollageRequest, error) {
	var target svc.Format
	if c.Flags().Changed("format") && collageFormat != "" {
		var err error
		target, err = svc.ParseTargetFormat(collageFormat)
		if err != nil {
			return svc.CollageRequest{}, err
		}
		if ext := filepath.Ext(collageOutput); ext != "" {
			if inferred, inferErr := svc.ParseTargetFormat(ext); inferErr == nil && inferred != target {
				return svc.CollageRequest{}, fmt.Errorf("-f %s does not match output extension %s", target, ext)
			}
		}
	} else if ext := filepath.Ext(collageOutput); ext != "" {
		if inferred, err := svc.ParseTargetFormat(ext); err == nil {
			target = inferred
		}
	}
	if collageLossless && target != "" && target != svc.FORMAT_WEBP && target != svc.FORMAT_HEIC && target != svc.FORMAT_AVIF && target != svc.FORMAT_TIFF {
		return svc.CollageRequest{}, fmt.Errorf("--lossless does not apply to %s", target)
	}
	if target == svc.FORMAT_PNG && c.Flags().Changed("quality") {
		return svc.CollageRequest{}, fmt.Errorf("--quality does not apply to png; png uses compression 0-9")
	}

	rw, rh, err := svc.ParseRatio(collageRatio)
	if err != nil {
		return svc.CollageRequest{}, err
	}
	bg, err := svc.ParseBackground(collageBackground)
	if err != nil {
		return svc.CollageRequest{}, err
	}
	cell, err := svc.ParseCellFit(collageCell)
	if err != nil {
		return svc.CollageRequest{}, err
	}

	quality := collageQuality
	if !c.Flags().Changed("quality") {
		quality = viper.GetInt(config.KEY_QUALITY)
	}
	method := collageMethod
	if !c.Flags().Changed("method") {
		method = viper.GetInt(config.KEY_WEBP_METHOD)
	}

	return svc.CollageRequest{
		Sources: sources,
		Target:  target,
		Encode:  svc.EncodeOptions{Quality: quality, Lossless: collageLossless, Method: method},
		Spec: svc.CollageSpec{
			Arrangement: collageArrangement,
			RatioW:      rw,
			RatioH:      rh,
			Width:       collageWidth,
			Height:      collageHeight,
			Gap:         collageGap,
			Margin:      collageMargin,
			Background:  bg,
			Cell:        cell,
		},
		AutoRotate: !collageNoRotate,
		Overwrite:  collageOverwrite,
		Output:     collageOutput,
	}, nil
}

func writeCollageJSON(w io.Writer, res svc.CollageResult) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(res)
}

func writeCollageLine(w io.Writer, res svc.CollageResult) {
	fmt.Fprintf(w, "%s -> %s  %s %dx%d  %dx%d %s\n",
		strings.Join(res.Sources, " + "), res.Dest, res.Format, res.Width, res.Height, res.Columns, res.Rows, res.Cell)
}
