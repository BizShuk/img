package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var (
	genPrompt                string
	genAttach                []string
	genModel                 string
	genN                     int
	genSize                  string
	genAspectRatio           string
	genArea                  string
	genOutputFormat          string
	genResponseFormat        string
	genStream                bool
	genDisablePromptEnhanced bool
	genOutput                string
	genOverwrite             bool
	genBaseURL               string
	genAPIKey                string
	genJSON                  bool
	genRewrite               bool
	genChat                  minimaxChatFlags
)

// GenerateCmd 透過 MiniMax Image API 生成或編輯影像並儲存至本地。
var GenerateCmd = &cobra.Command{
	Use:   "generate --prompt <text> [flags]",
	Short: "Generate or edit images via the MiniMax Image API",
	Long: `呼叫 MiniMax Image API 生成影像；未附帶 --attach 時走純文字生圖
(/v1/images/generations)，附帶 1-16 張 --attach 時走參考圖編輯/合成
(/v1/images/edits)。

--attach 可重複指定多次，接受本地圖片路徑 (自動轉成 data URI，HEIC/AVIF/TIFF/GIF
會先轉為 PNG)、http(s) URL、data URI 或 mm_file:// ID。
API 金鑰預設讀取 MINIMAX_API_KEY (可寫在 ~/.config/img/.env 或環境變數)。`,
	Args: cobra.NoArgs,
	RunE: func(c *cobra.Command, _ []string) error {
		req := buildGenerateRequest(c)

		ctx := c.Context()
		if ctx == nil {
			ctx = context.Background()
		}

		report, errs := svc.Generate(ctx, req)
		if len(report.Images) > 0 {
			metricURL := strings.TrimSpace(viper.GetString(config.KEY_METRIC_URL))
			if err := svc.SendLLMTokenUsage(ctx, metricURL, report); err != nil {
				slog.Warn("send llm token usage failed", "err", err, "metric_url", metricURL, "model", report.Model, "request_id", report.RequestID)
			}
		}

		if len(report.Images) > 0 {
			if genJSON {
				if err := writeGenerateJSON(c.OutOrStdout(), report); err != nil {
					return err
				}
			} else {
				writeGenerateSummary(c.OutOrStdout(), report)
			}
		}

		if len(report.Images) == 0 && len(errs) > 0 {
			return errors.Join(errs...)
		}
		reportErrors(c.ErrOrStderr(), errs)
		return nil
	},
}

func init() {
	f := GenerateCmd.Flags()
	f.StringVarP(&genPrompt, "prompt", "p", "", "text prompt describing the image to generate or edit (required)")
	f.StringArrayVarP(&genAttach, "attach", "a", nil, "reference image file path, URL, data URI or mm_file:// ID (repeatable, 1-16)")
	f.StringVarP(&genModel, "model", "m", svc.DEFAULT_MINIMAX_MODEL, "MiniMax model (MiniMax-H3-Image or MiniMax-H3-Image-Highspeed)")
	f.IntVarP(&genN, "n", "n", svc.DEFAULT_MINIMAX_N, "number of images to generate (1-10)")
	f.StringVar(&genSize, "size", svc.DEFAULT_MINIMAX_SIZE, "output size: auto or WIDTHxHEIGHT (cannot combine with --aspect-ratio/--area)")
	f.StringVar(&genAspectRatio, "aspect-ratio", svc.DEFAULT_MINIMAX_ASPECT_RATIO, "aspect ratio: auto or X:Y within 1:3..3:1 (e.g. 16:9, 3:4)")
	f.StringVar(&genArea, "area", svc.DEFAULT_MINIMAX_AREA, "resolution tier when --size=auto: 1K, 2K or 4K (default from minimax_image_area); aspect ratio stays auto")
	f.StringVarP(&genOutputFormat, "output-format", "f", svc.DEFAULT_MINIMAX_OUTPUT_FORMAT, "output image format: jpeg, jpg, png or webp")
	f.StringVar(&genResponseFormat, "response-format", svc.DEFAULT_MINIMAX_RESPONSE_FORMAT, "API response payload format: url or b64_json")
	f.BoolVar(&genStream, "stream", false, "stream partial results via SSE (requires --response-format url)")
	f.BoolVar(&genDisablePromptEnhanced, "disable-prompt-enhanced", false, "disable built-in prompt enhancement (generations only; requires explicit --size or --aspect-ratio)")
	f.StringVarP(&genOutput, "output", "o", "", "output file path (when --n=1) or directory (default: current directory)")
	f.BoolVar(&genOverwrite, "overwrite", false, "replace existing output files")
	f.StringVar(&genBaseURL, "base-url", svc.DEFAULT_MINIMAX_BASE_URL, "MiniMax API base URL")
	f.StringVar(&genAPIKey, "api-key", "", "MiniMax API key (default from MINIMAX_API_KEY)")
	f.BoolVar(&genJSON, "json", false, "emit JSON report instead of a summary")
	f.BoolVar(&genRewrite, "rewrite", false, "rewrite text-to-image prompt via MiniMax Chat before generating")
	registerMiniMaxChatFlags(f, &genChat)

	if err := GenerateCmd.MarkFlagRequired("prompt"); err != nil {
		panic(err)
	}
}

func buildGenerateRequest(c *cobra.Command) svc.GenerateRequest {
	f := c.Flags()

	apiKey := resolveMiniMaxAPIKey(f, genAPIKey)

	baseURL := genBaseURL
	if !f.Changed("base-url") {
		if cfgURL := strings.TrimSpace(viper.GetString(config.KEY_MINIMAX_IMAGE_BASE_URL)); cfgURL != "" {
			baseURL = cfgURL
		}
	}

	modelName := genModel
	if !f.Changed("model") {
		if cfgModel := strings.TrimSpace(viper.GetString(config.KEY_MINIMAX_IMAGE_MODEL)); cfgModel != "" {
			modelName = cfgModel
		}
	}

	area := genArea
	if !f.Changed("area") {
		if cfgArea := strings.TrimSpace(viper.GetString(config.KEY_MINIMAX_IMAGE_AREA)); cfgArea != "" {
			area = cfgArea
		}
	}

	outputFormat := genOutputFormat
	if !f.Changed("output-format") && genOutput != "" {
		if inferred := inferMinimaxOutputFormat(genOutput); inferred != "" {
			outputFormat = inferred
		}
	}

	rewrite := genRewrite
	if !f.Changed("rewrite") && viper.IsSet(config.KEY_MINIMAX_REWRITE) {
		rewrite = viper.GetBool(config.KEY_MINIMAX_REWRITE)
	}

	chatCfg := resolveMiniMaxChatConfig(f, genChat, baseURL)

	return svc.GenerateRequest{
		APIKey:                apiKey,
		BaseURL:               baseURL,
		Model:                 modelName,
		Prompt:                genPrompt,
		Attach:                genAttach,
		N:                     genN,
		Size:                  genSize,
		AspectRatio:           genAspectRatio,
		Area:                  area,
		AreaExplicit:          f.Changed("area"),
		OutputFormat:          outputFormat,
		ResponseFormat:        genResponseFormat,
		Stream:                genStream,
		DisablePromptEnhanced: genDisablePromptEnhanced,
		Output:                genOutput,
		Overwrite:             genOverwrite,
		Rewrite:               rewrite,
		RewriteExplicit:       f.Changed("rewrite"),
		ChatBaseURL:           chatCfg.baseURL,
		ChatModel:             chatCfg.model,
		ChatEffort:            chatCfg.effort,
		ChatTemperature:       chatCfg.temperature,
		ChatMaxTokens:         chatCfg.maxTokens,
		ChatTimeoutSeconds:    chatCfg.timeoutSeconds,
		ChatReasoningSplit:    chatCfg.reasoningSplit,
	}
}

func inferMinimaxOutputFormat(output string) string {
	if strings.HasSuffix(output, "/") || strings.HasSuffix(output, string(filepath.Separator)) {
		return ""
	}
	switch strings.ToLower(filepath.Ext(output)) {
	case ".jpg", ".jpeg":
		return "jpeg"
	case ".png":
		return "png"
	case ".webp":
		return "webp"
	default:
		return ""
	}
}

func writeGenerateJSON(w io.Writer, report svc.GenerateReport) error {
	if report.Images == nil {
		report.Images = []svc.GeneratedImage{}
	}
	return writeIndentedJSON(w, report)
}

func writeGenerateSummary(w io.Writer, report svc.GenerateReport) {
	if report.Rewrite != nil {
		fmt.Fprintf(w, "rewrite: %s (%s) -> %s\n", report.Rewrite.Model, report.Rewrite.AspectRatio, report.Rewrite.ExpandedCaption)
	}
	for _, img := range report.Images {
		dims := ""
		if img.Width > 0 && img.Height > 0 {
			dims = fmt.Sprintf(" %dx%d", img.Width, img.Height)
		}
		fmt.Fprintf(w, "%s  %s%s  %s\n", img.Path, img.Format, dims, humanBytes(img.Bytes))
		if img.RevisedPrompt != "" {
			fmt.Fprintf(w, "  revised_prompt: %s\n", img.RevisedPrompt)
		}
	}
}
