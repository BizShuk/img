package cmd

import (
	"fmt"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	cropFormat         string
	cropOutput         string
	cropX              int
	cropY              int
	cropWidth          int
	cropHeight         int
	cropQuality        int
	cropMethod         int
	cropLossless       bool
	cropNoRotate       bool
	cropStripExif      bool
	cropFirstFrame     bool
	cropOverwrite      bool
	cropDeleteOriginal bool
	cropJSON           bool
)

// CropCmd 裁切影像的指定矩形區域，並可同時轉換輸出格式。
var CropCmd = &cobra.Command{
	Use:   "crop <path>... -w <width> -H <height>",
	Short: "Crop a rectangular region from images, optionally converting format",
	Long: `依指定的座標 (--x, --y) 與尺寸 (-w, -H) 裁切影像矩形區域。
來源支援 jpg / png / webp / gif / tiff / heic / avif / svg。svg 沒有可沿用的點陣格式，裁切時要指定 -f。

未指定 -f 時沿用各來源格式（或依單一輸出檔 -o 的副檔名推斷）；
未給 -o 時輸出到原檔旁邊。預設不覆寫既有檔案且保留原檔。`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		req, err := buildCropRequest(c)
		if err != nil {
			return err
		}
		return runTransformCommand(c, args, req, cropDeleteOriginal, cropJSON, "crop")
	},
}

func init() {
	f := CropCmd.Flags()
	f.IntVar(&cropX, "x", 0, "left offset in pixels (default 0)")
	f.IntVar(&cropY, "y", 0, "top offset in pixels (default 0)")
	f.IntVarP(&cropWidth, "width", "w", 0, "crop width in pixels (required)")
	f.IntVarP(&cropHeight, "height", "H", 0, "crop height in pixels (required)")
	f.StringVarP(&cropFormat, "format", "f", "", "target format: webp, jpg, png, heic, avif or tiff (default: keep source)")
	f.StringVarP(&cropOutput, "output", "o", "", "output file or directory (default: alongside the source)")
	f.IntVarP(&cropQuality, "quality", "q", 0, "encode quality 1-100 for webp, jpg, heic, avif and tiff; rejected for png")
	f.IntVar(&cropMethod, "method", 0, "compression effort (0-6 webp, 0-9 heic/avif; default from settings)")
	f.BoolVar(&cropLossless, "lossless", false, "encode losslessly (webp, heic, avif, tiff), ignoring --quality")
	f.BoolVar(&cropNoRotate, "no-auto-rotate", false, "keep the stored pixel orientation instead of applying EXIF rotation")
	f.BoolVar(&cropStripExif, "strip-exif", false, "drop capture time, camera and GPS metadata instead of carrying it over")
	f.BoolVar(&cropFirstFrame, "first-frame", false, "flatten an animated source to its first frame")
	f.BoolVar(&cropOverwrite, "overwrite", false, "replace existing output files")
	f.BoolVar(&cropDeleteOriginal, "delete-original", false, "delete source file after successful crop")
	f.BoolVar(&cropJSON, "json", false, "emit a JSON array instead of a table")

	if err := CropCmd.MarkFlagRequired("width"); err != nil {
		panic(err)
	}
	if err := CropCmd.MarkFlagRequired("height"); err != nil {
		panic(err)
	}
}

func buildCropRequest(c *cobra.Command) (svc.ConvertRequest, error) {
	crop := svc.CropSpec{
		X:      cropX,
		Y:      cropY,
		Width:  cropWidth,
		Height: cropHeight,
	}
	if err := crop.Validate(); err != nil {
		return svc.ConvertRequest{}, err
	}

	var target svc.Format
	if c.Flags().Changed("format") && cropFormat != "" {
		var err error
		target, err = svc.ParseTargetFormat(cropFormat)
		if err != nil {
			return svc.ConvertRequest{}, err
		}
		if cropLossless && target != svc.FORMAT_WEBP && target != svc.FORMAT_HEIC && target != svc.FORMAT_AVIF && target != svc.FORMAT_TIFF {
			return svc.ConvertRequest{}, fmt.Errorf("--lossless does not apply to %s", target)
		}
		if target == svc.FORMAT_PNG && c.Flags().Changed("quality") {
			return svc.ConvertRequest{}, fmt.Errorf("--quality does not apply to png; png uses compression 0-9")
		}
	}

	quality := cropQuality
	if !c.Flags().Changed("quality") {
		quality = viper.GetInt(config.KEY_QUALITY)
	}
	method := cropMethod
	if !c.Flags().Changed("method") {
		method = viper.GetInt(config.KEY_WEBP_METHOD)
	}

	return svc.ConvertRequest{
		Target:       target,
		Crop:         crop,
		Encode:       svc.EncodeOptions{Quality: quality, Lossless: cropLossless, Method: method},
		AutoRotate:   !cropNoRotate,
		PreserveExif: !cropStripExif,
		FirstFrame:   cropFirstFrame,
		Overwrite:    cropOverwrite,
		Output:       cropOutput,
	}, nil
}
