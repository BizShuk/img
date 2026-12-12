package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

type minimaxChatFlags struct {
	baseURL        string
	model          string
	effort         string
	temperature    float64
	maxTokens      int
	timeoutSeconds int
	reasoningSplit bool
}

type minimaxChatConfig struct {
	baseURL        string
	model          string
	effort         string
	temperature    *float64
	maxTokens      int
	timeoutSeconds int
	reasoningSplit *bool
}

var (
	rwPrompt      string
	rwType        string
	rwAspectRatio string
	rwAPIKey      string
	rwJSON        bool
	rwChat        minimaxChatFlags
)

// RewriteCmd 透過 MiniMax Chat Completions 將簡短生圖提示詞擴寫成目標格式。
var RewriteCmd = &cobra.Command{
	Use:   "rewrite [--prompt <text> | <text>] [flags]",
	Short: "Rewrite or expand a text-to-image prompt via MiniMax Chat",
	Long: `透過 MiniMax Chat Completions 擴寫純文字生圖提示詞。
未指定 --type 時會在終端機提供互動式選項供選擇；目前支援：
  - minimax-h3-t2i-prompt: MiniMax-H3-Image 純文字生圖英文段落與長寬比擴寫
  - philosophical-t2i-prompt: 現象學 + 四因說 + 圖地關係三維哲學拆解表與英文生圖提示詞

API 金鑰預設讀取 MINIMAX_API_KEY (可寫在 ~/.config/img/.env 或環境變數)。`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		prompt := rwPrompt
		if len(args) == 1 {
			if c.Flags().Changed("prompt") {
				return errors.New("cannot specify both --prompt and a positional prompt argument")
			}
			prompt = args[0]
		}
		if strings.TrimSpace(prompt) == "" {
			return errors.New("--prompt is required")
		}

		rewriteType := strings.TrimSpace(rwType)
		if rewriteType == "" {
			chosen, err := promptRewriteType(c.InOrStdin(), c.ErrOrStderr(), svc.RewriteTypes())
			if err != nil {
				return err
			}
			rewriteType = chosen
		}

		f := c.Flags()
		chatCfg := resolveMiniMaxChatConfig(f, rwChat, "")
		req := svc.RewriteRequest{
			Type:           rewriteType,
			APIKey:         resolveMiniMaxAPIKey(f, rwAPIKey),
			BaseURL:        chatCfg.baseURL,
			Model:          chatCfg.model,
			Effort:         chatCfg.effort,
			Temperature:    chatCfg.temperature,
			MaxTokens:      chatCfg.maxTokens,
			TimeoutSeconds: chatCfg.timeoutSeconds,
			ReasoningSplit: chatCfg.reasoningSplit,
			Prompt:         prompt,
			AspectRatio:    rwAspectRatio,
		}

		ctx := c.Context()
		if ctx == nil {
			ctx = context.Background()
		}

		res, err := svc.RewritePrompt(ctx, req)
		if err != nil {
			return err
		}

		metricURL := strings.TrimSpace(viper.GetString(config.KEY_METRIC_URL))
		if err := svc.SendLLMTokenUsage(ctx, metricURL, svc.GenerateReport{Rewrite: &res}); err != nil {
			slog.Warn("send llm token usage failed", "err", err, "metric_url", metricURL, "model", res.Model, "request_id", res.RequestID)
		}

		if rwJSON {
			return writeIndentedJSON(c.OutOrStdout(), res)
		}
		writeRewriteSummary(c.OutOrStdout(), res)
		return nil
	},
}

func init() {
	f := RewriteCmd.Flags()
	f.StringVarP(&rwPrompt, "prompt", "p", "", "text prompt to rewrite or expand")
	f.StringVarP(&rwType, "type", "t", "", "rewrite type (e.g. minimax-h3-t2i-prompt, philosophical-t2i-prompt; prompts interactively if omitted)")
	f.StringVar(&rwAspectRatio, "aspect-ratio", svc.DEFAULT_MINIMAX_ASPECT_RATIO, "target aspect ratio: auto or X:Y within 1:3..3:1")
	f.StringVar(&rwAPIKey, "api-key", "", "MiniMax API key (default from MINIMAX_API_KEY)")
	f.BoolVar(&rwJSON, "json", false, "emit JSON result instead of a summary")
	registerMiniMaxChatFlags(f, &rwChat)
}

func registerMiniMaxChatFlags(f *pflag.FlagSet, v *minimaxChatFlags) {
	f.StringVar(&v.baseURL, "chat-base-url", svc.DEFAULT_MINIMAX_CHAT_BASE_URL, "MiniMax Chat API base URL for prompt rewrite")
	f.StringVar(&v.model, "chat-model", svc.DEFAULT_MINIMAX_CHAT_MODEL, "MiniMax Chat model for prompt rewrite")
	f.StringVar(&v.effort, "chat-effort", svc.DEFAULT_MINIMAX_CHAT_EFFORT, "reasoning effort for prompt rewrite: low, medium, high, xhigh, max (empty omits)")
	f.Float64Var(&v.temperature, "chat-temperature", svc.DEFAULT_MINIMAX_CHAT_TEMPERATURE, "sampling temperature for prompt rewrite (-1 omits, or 0..2)")
	f.IntVar(&v.maxTokens, "chat-max-tokens", svc.DEFAULT_MINIMAX_CHAT_MAX_TOKENS, "max completion tokens for prompt rewrite")
	f.IntVar(&v.timeoutSeconds, "chat-timeout", svc.DEFAULT_MINIMAX_CHAT_TIMEOUT_SECONDS, "timeout in seconds for prompt rewrite")
	f.BoolVar(&v.reasoningSplit, "chat-reasoning-split", svc.DEFAULT_MINIMAX_CHAT_REASONING_SPLIT, "separate reasoning_content from content in MiniMax Chat")
}

func resolveMiniMaxAPIKey(f *pflag.FlagSet, flagVal string) string {
	if f.Changed("api-key") {
		return flagVal
	}
	if key := viper.GetString(config.KEY_MINIMAX_API_KEY); key != "" {
		return key
	}
	return os.Getenv("MINIMAX_API_KEY")
}

func resolveMiniMaxChatConfig(f *pflag.FlagSet, v minimaxChatFlags, fallbackBaseURL string) minimaxChatConfig {
	chatBaseURL := v.baseURL
	if !f.Changed("chat-base-url") {
		if cfgChatURL := strings.TrimSpace(viper.GetString(config.KEY_MINIMAX_CHAT_BASE_URL)); cfgChatURL != "" {
			chatBaseURL = cfgChatURL
		}
		if fallbackBaseURL != "" && f.Changed("base-url") && chatBaseURL == svc.DEFAULT_MINIMAX_CHAT_BASE_URL {
			chatBaseURL = fallbackBaseURL
		}
	}

	chatModel := v.model
	if !f.Changed("chat-model") {
		if cfgChatModel := strings.TrimSpace(viper.GetString(config.KEY_MINIMAX_CHAT_MODEL)); cfgChatModel != "" {
			chatModel = cfgChatModel
		}
	}

	chatEffort := v.effort
	if !f.Changed("chat-effort") && viper.IsSet(config.KEY_MINIMAX_CHAT_EFFORT) {
		chatEffort = viper.GetString(config.KEY_MINIMAX_CHAT_EFFORT)
	}

	chatTemp := v.temperature
	if !f.Changed("chat-temperature") && viper.IsSet(config.KEY_MINIMAX_CHAT_TEMPERATURE) {
		chatTemp = viper.GetFloat64(config.KEY_MINIMAX_CHAT_TEMPERATURE)
	}

	chatMaxTokens := v.maxTokens
	if !f.Changed("chat-max-tokens") && viper.IsSet(config.KEY_MINIMAX_CHAT_MAX_TOKENS) {
		chatMaxTokens = viper.GetInt(config.KEY_MINIMAX_CHAT_MAX_TOKENS)
	}

	chatTimeout := v.timeoutSeconds
	if !f.Changed("chat-timeout") && viper.IsSet(config.KEY_MINIMAX_CHAT_TIMEOUT_SECONDS) {
		chatTimeout = viper.GetInt(config.KEY_MINIMAX_CHAT_TIMEOUT_SECONDS)
	}

	chatReasoningSplit := v.reasoningSplit
	if !f.Changed("chat-reasoning-split") && viper.IsSet(config.KEY_MINIMAX_CHAT_REASONING_SPLIT) {
		chatReasoningSplit = viper.GetBool(config.KEY_MINIMAX_CHAT_REASONING_SPLIT)
	}

	return minimaxChatConfig{
		baseURL:        chatBaseURL,
		model:          chatModel,
		effort:         chatEffort,
		temperature:    &chatTemp,
		maxTokens:      chatMaxTokens,
		timeoutSeconds: chatTimeout,
		reasoningSplit: &chatReasoningSplit,
	}
}

func promptRewriteType(in io.Reader, errOut io.Writer, types []svc.RewriteTypeInfo) (string, error) {
	if len(types) == 0 {
		return "", errors.New("no rewrite types available")
	}

	fmt.Fprintln(errOut, "Select rewrite type:")
	for i, t := range types {
		fmt.Fprintf(errOut, "  [%d] %s - %s\n", i+1, t.Name, t.Description)
	}

	reader := bufio.NewReader(in)
	for attempt := 0; attempt < 3; attempt++ {
		fmt.Fprint(errOut, "Choice [1]: ")
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", fmt.Errorf("read rewrite type selection: %w", err)
		}
		if errors.Is(err, io.EOF) && line == "" {
			return "", fmt.Errorf("--type is required when stdin is not interactive (available: %s)", formatRewriteTypeNames(types))
		}

		choice := strings.TrimSpace(line)
		if choice == "" {
			return types[0].Name, nil
		}
		if idx, convErr := strconv.Atoi(choice); convErr == nil {
			if idx >= 1 && idx <= len(types) {
				return types[idx-1].Name, nil
			}
		}
		for _, t := range types {
			if strings.EqualFold(choice, t.Name) {
				return t.Name, nil
			}
		}

		if errors.Is(err, io.EOF) {
			return "", fmt.Errorf("invalid rewrite type selection %q", choice)
		}
		fmt.Fprintf(errOut, "Invalid selection %q. Enter 1..%d or a type name.\n", choice, len(types))
	}
	return "", errors.New("too many invalid rewrite type selections")
}

func formatRewriteTypeNames(types []svc.RewriteTypeInfo) string {
	names := make([]string, len(types))
	for i, t := range types {
		names[i] = t.Name
	}
	return strings.Join(names, ", ")
}

func writeIndentedJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func writeRewriteSummary(w io.Writer, res svc.RewriteResult) {
	if res.Breakdown != nil {
		writePhilosophicalBreakdownTable(w, *res.Breakdown)
		fmt.Fprintf(w, "\nexpanded_caption: %s\n", res.ExpandedCaption)
		fmt.Fprintf(w, "aspect_ratio: %s\n", res.AspectRatio)
		fmt.Fprintf(w, "type: %s\n", res.Type)
		fmt.Fprintf(w, "model: %s\n", res.Model)
		if res.Effort != "" {
			fmt.Fprintf(w, "effort: %s\n", res.Effort)
		}
		return
	}
	fmt.Fprintf(w, "type: %s\n", res.Type)
	fmt.Fprintf(w, "model: %s\n", res.Model)
	if res.Effort != "" {
		fmt.Fprintf(w, "effort: %s\n", res.Effort)
	}
	fmt.Fprintf(w, "aspect_ratio: %s\n", res.AspectRatio)
	fmt.Fprintf(w, "expanded_caption: %s\n", res.ExpandedCaption)
}

func writePhilosophicalBreakdownTable(w io.Writer, b svc.PhilosophicalBreakdown) {
	rows := []struct {
		dimension string
		element   string
		detail    string
	}{
		{"現象學 (Intentionality & Horizon)", "焦點核心 (Noema)", b.Phenomenology.Noema},
		{"現象學 (Intentionality & Horizon)", "內視域 (Internal Horizon)", b.Phenomenology.InternalHorizon},
		{"現象學 (Intentionality & Horizon)", "外視域 (External Horizon)", b.Phenomenology.ExternalHorizon},
		{"亞里斯多德四因說 (Four Causes)", "質料 (Matter)", b.FourCauses.Matter},
		{"亞里斯多德四因說 (Four Causes)", "形式 (Form)", b.FourCauses.Form},
		{"亞里斯多德四因說 (Four Causes)", "動力 (Force)", b.FourCauses.Force},
		{"亞里斯多德四因說 (Four Causes)", "目的 (Telos)", b.FourCauses.Telos},
		{"格式塔圖地關係 (Figure-Ground)", "圖 (Figure)", b.FigureGround.Figure},
		{"格式塔圖地關係 (Figure-Ground)", "地 (Ground)", b.FigureGround.Ground},
		{"格式塔圖地關係 (Figure-Ground)", "邊界分離 (Separation)", b.FigureGround.Separation},
	}
	fmt.Fprintln(w, "| 哲學維度 | 核心要素 | 畫面補全展開 |")
	fmt.Fprintln(w, "| :--- | :--- | :--- |")
	for _, row := range rows {
		fmt.Fprintf(w, "| %s | %s | %s |\n", row.dimension, row.element, sanitizeTableCell(row.detail))
	}
}

func sanitizeTableCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", "\\|")
	return strings.TrimSpace(s)
}
