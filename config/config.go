// Package config 是 img 設定的單一初始化入口。設定值全部走 viper。
package config

import (
	_ "embed"
	"log/slog"
	"os"
	"strings"

	gosdkcmdconfig "github.com/bizshuk/gosdk/v2/cmd/config"
	sdkconfig "github.com/bizshuk/gosdk/v2/config"
	"github.com/spf13/viper"
)

//go:embed example/settings.example.json
var defaultSettingsJSON string

//go:embed example/.env.example
var defaultEnv string

// init 登記內嵌範例, 供 `config default` 複製到設定目錄.
func init() {
	gosdkcmdconfig.MustRegisterDefault("settings.json", []byte(defaultSettingsJSON))
	gosdkcmdconfig.MustRegisterDefault(".env", []byte(defaultEnv))
}

// 設定鍵一律用扁平的 snake_case 命名；viper 查環境變數時會轉大寫，
// 因此同名 SCREAMING_SNAKE 環境變數（如 QUALITY）仍可覆寫。
const (
	KEY_QUALITY                      = "quality"
	KEY_WEBP_METHOD                  = "webp_method"
	KEY_RESIZE_MODE                  = "resize_mode"
	KEY_MINIMAX_API_KEY              = "minimax_api_key"
	KEY_MINIMAX_IMAGE_BASE_URL       = "minimax_image_base_url"
	KEY_MINIMAX_IMAGE_MODEL          = "minimax_image_model"
	KEY_MINIMAX_IMAGE_AREA           = "minimax_image_area"
	KEY_MINIMAX_REWRITE              = "minimax_rewrite"
	KEY_MINIMAX_CHAT_BASE_URL        = "minimax_chat_base_url"
	KEY_MINIMAX_CHAT_MODEL           = "minimax_chat_model"
	KEY_MINIMAX_CHAT_EFFORT          = "minimax_chat_effort"
	KEY_MINIMAX_CHAT_TEMPERATURE     = "minimax_chat_temperature"
	KEY_MINIMAX_CHAT_MAX_TOKENS      = "minimax_chat_max_tokens"
	KEY_MINIMAX_CHAT_TIMEOUT_SECONDS = "minimax_chat_timeout_seconds"
	KEY_MINIMAX_CHAT_REASONING_SPLIT = "minimax_chat_reasoning_split"
	KEY_METRIC_URL                   = "metric_url"
	KEY_LOG_LEVEL                    = "log_level"
	KEY_LOG_FORMAT                   = "log_format"
	KEY_LOG_RETENTION_DAYS           = "log_retention_days"
	KEY_RULES                        = "rules"

	DEFAULT_LOG_RETENTION_DAYS           = 30
	DEFAULT_MINIMAX_IMAGE_BASE_URL       = "https://api.minimax.io"
	DEFAULT_MINIMAX_IMAGE_MODEL          = "MiniMax-H3-Image"
	DEFAULT_MINIMAX_IMAGE_AREA           = "1K"
	DEFAULT_MINIMAX_REWRITE              = false
	DEFAULT_MINIMAX_CHAT_BASE_URL        = "https://api.minimax.io"
	DEFAULT_MINIMAX_CHAT_MODEL           = "MiniMax-M2.7"
	DEFAULT_MINIMAX_CHAT_EFFORT          = "medium"
	DEFAULT_MINIMAX_CHAT_TEMPERATURE     = 0.7
	DEFAULT_MINIMAX_CHAT_MAX_TOKENS      = 4096
	DEFAULT_MINIMAX_CHAT_TIMEOUT_SECONDS = 180
	DEFAULT_MINIMAX_CHAT_REASONING_SPLIT = true
	DEFAULT_METRIC_URL                   = "https://victoriametrics.local:8428/api/v1/write"
)

// Default 載入設定並套用日誌等級。首次執行時 gosdk 會在
// ~/.config/img/ 落下 settings.json。
func Default() {
	sdkconfig.Default(
		sdkconfig.WithAppName("img"),
		sdkconfig.WithDefaultValue(defaultSettingsJSON),
	)

	viper.SetDefault(KEY_QUALITY, 82)
	viper.SetDefault(KEY_WEBP_METHOD, 4)
	viper.SetDefault(KEY_RESIZE_MODE, "fit")
	viper.SetDefault(KEY_MINIMAX_IMAGE_BASE_URL, DEFAULT_MINIMAX_IMAGE_BASE_URL)
	viper.SetDefault(KEY_MINIMAX_IMAGE_MODEL, DEFAULT_MINIMAX_IMAGE_MODEL)
	viper.SetDefault(KEY_MINIMAX_IMAGE_AREA, DEFAULT_MINIMAX_IMAGE_AREA)
	viper.SetDefault(KEY_MINIMAX_REWRITE, DEFAULT_MINIMAX_REWRITE)
	viper.SetDefault(KEY_MINIMAX_CHAT_BASE_URL, DEFAULT_MINIMAX_CHAT_BASE_URL)
	viper.SetDefault(KEY_MINIMAX_CHAT_MODEL, DEFAULT_MINIMAX_CHAT_MODEL)
	viper.SetDefault(KEY_MINIMAX_CHAT_EFFORT, DEFAULT_MINIMAX_CHAT_EFFORT)
	viper.SetDefault(KEY_MINIMAX_CHAT_TEMPERATURE, DEFAULT_MINIMAX_CHAT_TEMPERATURE)
	viper.SetDefault(KEY_MINIMAX_CHAT_MAX_TOKENS, DEFAULT_MINIMAX_CHAT_MAX_TOKENS)
	viper.SetDefault(KEY_MINIMAX_CHAT_TIMEOUT_SECONDS, DEFAULT_MINIMAX_CHAT_TIMEOUT_SECONDS)
	viper.SetDefault(KEY_MINIMAX_CHAT_REASONING_SPLIT, DEFAULT_MINIMAX_CHAT_REASONING_SPLIT)
	viper.SetDefault(KEY_METRIC_URL, DEFAULT_METRIC_URL)
	viper.SetDefault(KEY_LOG_LEVEL, "info")
	viper.SetDefault(KEY_LOG_FORMAT, "text")
	viper.SetDefault(KEY_LOG_RETENTION_DAYS, DEFAULT_LOG_RETENTION_DAYS)

	InitLogger()
}

// InitLogger 依目前 viper 的 LOG_LEVEL 與 LOG_FORMAT 初始化 slog。
func InitLogger() {
	opts := &slog.HandlerOptions{
		Level: logLevel(viper.GetString(KEY_LOG_LEVEL)),
	}
	var handler slog.Handler
	if strings.EqualFold(strings.TrimSpace(viper.GetString(KEY_LOG_FORMAT)), "json") {
		handler = slog.NewJSONHandler(os.Stderr, opts)
	} else {
		handler = slog.NewTextHandler(os.Stderr, opts)
	}
	slog.SetDefault(slog.New(handler))
}

// LogsDir 回傳應用程式的 logs 目錄（預設 ~/.config/img/logs）。
func LogsDir() string {
	if sdkconfig.GetAppConfigDir() == "" {
		return ""
	}
	return sdkconfig.GetAppLogsDir()
}

// logLevel 把設定字串轉成 slog 等級，無法辨識時退回 warn。
func logLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "error":
		return slog.LevelError
	default:
		return slog.LevelWarn
	}
}
