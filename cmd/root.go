package cmd

import (
	"fmt"
	"os"

	gosdkcmd "github.com/bizshuk/gosdk/v2/cmd"
	"github.com/spf13/cobra"
)

// RootCmd 是 CLI 的根命令。
var RootCmd = &cobra.Command{
	Use:   "img",
	Short: "Image conversion, rule-based batch processing, and inspection CLI",
	Long: `img 支援在 webp / jpg / png / heic / avif / tiff 之間轉換影像並調整尺寸，
透過 settings.json 的 rules[] 進行資料夾與規則批次轉檔（含 30 天輪替日誌），
把多張圖排成 collage，或只讀檔頭快速回報影像屬性。像素內容（亮度與主色）用 content，它會解碼。

底層採用 libvips (cshum/vipsgen)，支援 HEIC/AVIF/WebP/JPEG/PNG/GIF/TIFF 解碼。`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute 執行根命令。
func Execute() {
	if err := RootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func init() {
	RootCmd.AddCommand(gosdkcmd.ConfigCmd, AnalyzeCmd, ContentCmd, ConvertCmd, CropCmd, CollageCmd, RunCmd, GenerateCmd, RewriteCmd)
}
