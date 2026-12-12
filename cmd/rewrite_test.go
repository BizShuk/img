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

func TestRewriteCommandPhilosophicalSummaryTableBeforePrompt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "MiniMax-M2.7",
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{
  "breakdown": {
    "phenomenology": {"noema": "ceramic tea cup", "internal_horizon": "crackle glaze | fine rim", "external_horizon": "tatami mat"},
    "four_causes": {"matter": "stoneware clay", "form": "45-degree close-up", "force": "rising steam", "telos": "editorial still life"},
    "figure_ground": {"figure": "warm celadon glaze", "ground": "charcoal shoji shadow", "separation": "soft window rim light"}
  },
  "expanded_caption": "A handmade celadon ceramic tea cup steams gently on a woven tatami mat in soft morning window light.",
  "aspect_ratio": "4:5"
}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	out, err := run(t, RewriteCmd,
		"--type", svc.REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT,
		"--prompt", "清晨茶杯",
		"--chat-base-url", srv.URL,
		"--api-key", "test-key",
	)
	if err != nil {
		t.Fatalf("rewrite philosophical: %v", err)
	}
	tableIdx := strings.Index(out, "| 哲學維度 | 核心要素 | 畫面補全展開 |")
	captionIdx := strings.Index(out, "expanded_caption: A handmade celadon ceramic tea cup")
	if tableIdx < 0 || captionIdx < 0 || tableIdx > captionIdx {
		t.Fatalf("expected breakdown table before expanded_caption, got:\n%s", out)
	}
	if !strings.Contains(out, `crackle glaze \| fine rim`) {
		t.Errorf("expected pipe escaped in table cell, got:\n%s", out)
	}
	if !strings.Contains(out, "邊界分離 (Separation)") || !strings.Contains(out, "目的 (Telos)") {
		t.Errorf("missing expected philosophical rows:\n%s", out)
	}
}

func TestRewriteCommandInteractiveSelectsPhilosophical(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"model": "MiniMax-M2.7",
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{
  "breakdown": {
    "phenomenology": {"noema": "watch", "internal_horizon": "gears", "external_horizon": "alley"},
    "four_causes": {"matter": "brass", "form": "macro", "force": "rain", "telos": "35mm photo"},
    "figure_ground": {"figure": "warm dial", "ground": "dark slate", "separation": "rim light"}
  },
  "expanded_caption": "An antique brass watch on dark wet slate.",
  "aspect_ratio": "16:9"
}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	out, errOut, err := runWithInput(t, RewriteCmd, "2\n",
		"雨夜懷錶",
		"--chat-base-url", srv.URL,
		"--api-key", "test-key",
		"--json",
	)
	if err != nil {
		t.Fatalf("interactive philosophical: %v", err)
	}
	if !strings.Contains(errOut, "[2] philosophical-t2i-prompt") {
		t.Errorf("expected option [2] philosophical-t2i-prompt on stderr, got %q", errOut)
	}
	var res svc.RewriteResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if res.Type != svc.REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT || res.Breakdown == nil {
		t.Errorf("unexpected result: %+v", res)
	}
}
