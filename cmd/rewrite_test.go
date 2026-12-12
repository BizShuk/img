package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bizshuk/img/svc"
)

func TestRewriteCommandWithExplicitTypeJSON(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "rw-1",
			"model": "MiniMax-M2.7",
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"expanded_caption":"A misty mountain tea house at sunrise.","aspect_ratio":"16:9"}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	out, err := run(t, RewriteCmd,
		"--type", svc.REWRITE_TYPE_MINIMAX_H3_T2I_PROMPT,
		"--prompt", "清晨山中茶屋",
		"--chat-base-url", srv.URL,
		"--api-key", "test-key",
		"--json",
	)
	if err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if gotBody["model"] != svc.DEFAULT_MINIMAX_CHAT_MODEL || gotBody["reasoning_effort"] != svc.DEFAULT_MINIMAX_CHAT_EFFORT {
		t.Errorf("unexpected chat body: %+v", gotBody)
	}

	var res svc.RewriteResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, out)
	}
	if res.Type != svc.REWRITE_TYPE_MINIMAX_H3_T2I_PROMPT || res.AspectRatio != "16:9" || res.ExpandedCaption != "A misty mountain tea house at sunrise." {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestRewriteCommandInteractiveSelectionWhenTypeOmitted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "MiniMax-M2.7",
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{"expanded_caption":"Warm lantern light along an old alley.","aspect_ratio":"3:4"}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	for _, tc := range []struct {
		name  string
		input string
	}{
		{"numeric choice", "1\n"},
		{"enter default", "\n"},
		{"by name", "minimax-h3-t2i-prompt\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, errOut, err := runWithInput(t, RewriteCmd, tc.input,
				"夜晚燈籠小巷",
				"--chat-base-url", srv.URL,
				"--api-key", "test-key",
				"--json",
			)
			if err != nil {
				t.Fatalf("rewrite interactive (%s): %v", tc.name, err)
			}
			if !strings.Contains(errOut, "Select rewrite type:") || !strings.Contains(errOut, "[1] minimax-h3-t2i-prompt") {
				t.Errorf("expected interactive menu on stderr, got %q", errOut)
			}
			var res svc.RewriteResult
			if err := json.Unmarshal([]byte(out), &res); err != nil {
				t.Fatalf("invalid json: %v\n%s", err, out)
			}
			if res.Type != svc.REWRITE_TYPE_MINIMAX_H3_T2I_PROMPT {
				t.Errorf("Type = %q, want %q", res.Type, svc.REWRITE_TYPE_MINIMAX_H3_T2I_PROMPT)
			}
		})
	}
}

func TestRewriteCommandErrorsWhenTypeOmittedAndNonInteractive(t *testing.T) {
	_, _, err := runWithInput(t, RewriteCmd, "", "--prompt", "cat", "--api-key", "k")
	if err == nil || !strings.Contains(err.Error(), "--type is required") {
		t.Errorf("expected non-interactive --type error, got %v", err)
	}
}

func TestRewriteCommandRejectsUnknownType(t *testing.T) {
	_, err := run(t, RewriteCmd, "--type", "unknown-type", "--prompt", "cat", "--api-key", "k")
	if err == nil || !strings.Contains(err.Error(), "unsupported rewrite type") {
		t.Errorf("expected unsupported rewrite type error, got %v", err)
	}
}
