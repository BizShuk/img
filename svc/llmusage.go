package svc

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/bizshuk/gosdk/v2/metric"
)

// LLM token 用量 metric 依工作區 metric 命名標準 (llm_tokens, 四類互斥 token_type)。
const (
	LLM_METRIC_NAME       = "llm_tokens"
	LLM_METRIC_REQUESTS   = "llm_requests"
	LLM_SERVICE           = "img"
	LLM_PROVIDER          = "minimax"
	LLM_OPERATION_GEN     = "generate"
	LLM_OPERATION_EDIT    = "edit"
	LLM_OPERATION_REWRITE = "rewrite"
	TOKEN_TYPE_INPUT      = "input"
	TOKEN_TYPE_OUTPUT     = "output"
	TOKEN_TYPE_CACHE_RD   = "cache_read"
)

// TokenUsage 是單次呼叫的 token 用量；Input 已扣除 cache read。
type TokenUsage struct {
	Input     int64
	Output    int64
	CacheRead int64
}

type minimaxUsage struct {
	InputTokens        int64 `json:"input_tokens"`
	OutputTokens       int64 `json:"output_tokens"`
	PromptTokens       int64 `json:"prompt_tokens"`
	CompletionTokens   int64 `json:"completion_tokens"`
	CachedTokens       int64 `json:"cached_tokens"`
	InputTokensDetails struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	PromptTokensDetails struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

// ParseTokenUsage 從 MiniMax 回應的 usage 解析 token 用量，相容
// input/output 與 prompt/completion 兩種欄位命名。
func ParseTokenUsage(raw json.RawMessage) TokenUsage {
	var u minimaxUsage
	if len(raw) == 0 || json.Unmarshal(raw, &u) != nil {
		return TokenUsage{}
	}
	input := max(u.InputTokens, u.PromptTokens)
	cached := max(u.CachedTokens, u.InputTokensDetails.CachedTokens, u.PromptTokensDetails.CachedTokens)
	return TokenUsage{
		Input:     max(input-cached, 0),
		Output:    max(u.OutputTokens, u.CompletionTokens),
		CacheRead: cached,
	}
}

// LLMTokenMetrics 把一次 generate（含可選的 rewrite）的用量展開成 llm_tokens samples；值為 0 不送。
func LLMTokenMetrics(report GenerateReport, now time.Time) []metric.Metric {
	operation := LLM_OPERATION_GEN
	if strings.HasSuffix(report.Endpoint, "/edits") {
		operation = LLM_OPERATION_EDIT
	}
	out := appendLLMTokenMetrics(nil, report.Model, operation, report.Usage, now)
	if report.Rewrite != nil {
		out = appendLLMTokenMetrics(out, report.Rewrite.Model, LLM_OPERATION_REWRITE, report.Rewrite.Usage, now)
	}
	return out
}

func appendLLMTokenMetrics(out []metric.Metric, model, operation string, rawUsage json.RawMessage, now time.Time) []metric.Metric {
	usage := ParseTokenUsage(rawUsage)
	add := func(tokenType string, n int64) {
		if n <= 0 {
			return
		}
		out = append(out, metric.Metric{
			Name:  LLM_METRIC_NAME,
			Time:  now,
			Value: n,
			Tags: map[string]string{
				"service":    LLM_SERVICE,
				"provider":   LLM_PROVIDER,
				"model":      model,
				"operation":  operation,
				"token_type": tokenType,
			},
		})
	}
	add(TOKEN_TYPE_INPUT, usage.Input)
	add(TOKEN_TYPE_OUTPUT, usage.Output)
	add(TOKEN_TYPE_CACHE_RD, usage.CacheRead)
	if model != "" {
		out = append(out, metric.Metric{
			Name:  LLM_METRIC_REQUESTS,
			Time:  now,
			Value: 1,
			Tags: map[string]string{
				"service":   LLM_SERVICE,
				"provider":  LLM_PROVIDER,
				"model":     model,
				"operation": operation,
				"status":    "success",
			},
		})
	}
	return out
}

// SendLLMTokenUsage 推送 token 用量到 remote-write 端點；url 為空不送。
func SendLLMTokenUsage(ctx context.Context, url string, report GenerateReport) error {
	metrics := LLMTokenMetrics(report, time.Now())
	if url == "" || len(metrics) == 0 {
		return nil
	}
	return metric.NewMetricService(url).SendMultiContext(ctx, metrics)
}
