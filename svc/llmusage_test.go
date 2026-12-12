package svc

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestParseTokenUsage(t *testing.T) {
	cases := []struct {
		raw  string
		want TokenUsage
	}{
		{`{"input_tokens":120,"output_tokens":4096}`, TokenUsage{Input: 120, Output: 4096}},
		{`{"prompt_tokens":100,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":30}}`, TokenUsage{Input: 70, Output: 50, CacheRead: 30}},
		{`{"generated_images":1}`, TokenUsage{}},
		{``, TokenUsage{}},
	}
	for _, c := range cases {
		if got := ParseTokenUsage(json.RawMessage(c.raw)); got != c.want {
			t.Errorf("ParseTokenUsage(%s) = %+v, want %+v", c.raw, got, c.want)
		}
	}
}

func TestLLMTokenMetrics(t *testing.T) {
	report := GenerateReport{Endpoint: "https://x/v1/images/edits", Model: "MiniMax-H3-Image", Usage: json.RawMessage(`{"input_tokens":10,"output_tokens":20}`)}
	ms := LLMTokenMetrics(report, time.Unix(0, 0))
	if len(ms) != 3 {
		t.Fatalf("got %d metrics, want 3", len(ms))
	}
	if ms[2].Name != "llm_requests" || ms[2].Tags["status"] != "success" || ms[2].Value != 1 {
		t.Errorf("unexpected llm_requests metric: %+v", ms[2])
	}
	tags := ms[1].Tags
	if ms[1].Name != "llm_tokens" || tags["token_type"] != "output" || tags["operation"] != "edit" || tags["service"] != "img" || tags["provider"] != "minimax" || ms[1].Value != int64(20) {
		t.Errorf("unexpected output metric: %+v", ms[1])
	}
}

func TestSendLLMTokenUsage(t *testing.T) {
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	report := GenerateReport{Model: "m", Usage: json.RawMessage(`{"output_tokens":5}`)}
	if err := SendLLMTokenUsage(t.Context(), srv.URL, report); err != nil {
		t.Fatal(err)
	}
	if err := SendLLMTokenUsage(t.Context(), "", report); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Errorf("hits = %d, want 1", hits)
	}
}

func TestLLMTokenMetricsIncludesRewrite(t *testing.T) {
	report := GenerateReport{
		Endpoint: "https://x/v1/images/generations",
		Model:    "MiniMax-H3-Image",
		Usage:    json.RawMessage(`{"output_tokens":4096}`),
		Rewrite: &RewriteResult{
			Model: "MiniMax-M2.7",
			Usage: json.RawMessage(`{"prompt_tokens":40,"completion_tokens":80}`),
		},
	}
	ms := LLMTokenMetrics(report, time.Unix(0, 0))
	var sawRewriteInput, sawRewriteReq bool
	for _, m := range ms {
		if m.Tags["operation"] == LLM_OPERATION_REWRITE && m.Tags["model"] == "MiniMax-M2.7" {
			if m.Name == LLM_METRIC_NAME && m.Tags["token_type"] == TOKEN_TYPE_INPUT && m.Value == int64(40) {
				sawRewriteInput = true
			}
			if m.Name == LLM_METRIC_REQUESTS && m.Value == 1 {
				sawRewriteReq = true
			}
		}
	}
	if !sawRewriteInput || !sawRewriteReq {
		t.Errorf("missing rewrite metrics in %+v", ms)
	}
}
