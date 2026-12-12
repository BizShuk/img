package svc

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestRewriteRequestValidation(t *testing.T) {
	negTemp := -0.5
	tooHighTemp := 2.5
	cases := []struct {
		name string
		req  RewriteRequest
	}{
		{"missing api key", RewriteRequest{Prompt: "cat"}},
		{"empty prompt", RewriteRequest{APIKey: "k", Prompt: "  "}},
		{"prompt too long", RewriteRequest{APIKey: "k", Prompt: strings.Repeat("a", MINIMAX_REWRITE_MAX_PROMPT+1)}},
		{"bad effort", RewriteRequest{APIKey: "k", Prompt: "cat", Effort: "none"}},
		{"bad temperature negative", RewriteRequest{APIKey: "k", Prompt: "cat", Temperature: &negTemp}},
		{"bad temperature high", RewriteRequest{APIKey: "k", Prompt: "cat", Temperature: &tooHighTemp}},
		{"max tokens too high", RewriteRequest{APIKey: "k", Prompt: "cat", MaxTokens: MINIMAX_CHAT_MAX_TOKENS_LIMIT + 1}},
		{"timeout too high", RewriteRequest{APIKey: "k", Prompt: "cat", TimeoutSeconds: MINIMAX_CHAT_MAX_TIMEOUT_SEC + 1}},
		{"bad aspect ratio", RewriteRequest{APIKey: "k", Prompt: "cat", AspectRatio: "1:4"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.req.Validate(); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}

func TestRewritePromptSuccessAndPayload(t *testing.T) {
	var gotAuth string
	var gotPath string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chat-1",
			"model": "MiniMax-M2.7",
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"reasoning_content": "thinking about lighting",
						"content":           "```json\n{\"expanded_caption\":\"At dawn on a quiet street, a retro cafe glows warmly.\",\"aspect_ratio\":\"3:4\"}\n```",
					},
				},
			},
			"usage": map[string]any{
				"prompt_tokens":     80,
				"completion_tokens": 120,
			},
		})
	}))
	defer srv.Close()

	res, err := RewritePrompt(context.Background(), RewriteRequest{
		APIKey:  "secret",
		BaseURL: srv.URL,
		Prompt:  "清晨台北復古咖啡店",
		Effort:  "high",
	})
	if err != nil {
		t.Fatalf("RewritePrompt: %v", err)
	}
	if gotAuth != "Bearer secret" || gotPath != "/v1/chat/completions" {
		t.Errorf("auth=%q path=%q", gotAuth, gotPath)
	}
	if gotBody["model"] != DEFAULT_MINIMAX_CHAT_MODEL || gotBody["reasoning_effort"] != "high" || gotBody["reasoning_split"] != true {
		t.Errorf("unexpected chat payload: %+v", gotBody)
	}
	if gotBody["temperature"] != DEFAULT_MINIMAX_CHAT_TEMPERATURE || gotBody["max_tokens"] != float64(DEFAULT_MINIMAX_CHAT_MAX_TOKENS) {
		t.Errorf("unexpected sampling payload: %+v", gotBody)
	}
	if res.AspectRatio != "3:4" || res.Model != "MiniMax-M2.7" || res.Effort != "high" || res.RequestID != "chat-1" {
		t.Errorf("unexpected result: %+v", res)
	}
	if !strings.Contains(res.ExpandedCaption, "retro cafe") {
		t.Errorf("unexpected caption: %q", res.ExpandedCaption)
	}
}

func TestRewritePromptStripsThinkAndPreservesFixedRatio(t *testing.T) {
	omitTemp := -1.0
	noSplit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if _, hasTemp := body["temperature"]; hasTemp {
			t.Errorf("expected temperature omitted when -1, got %v", body["temperature"])
		}
		if _, hasEffort := body["reasoning_effort"]; hasEffort {
			t.Errorf("expected reasoning_effort omitted when empty, got %v", body["reasoning_effort"])
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": "<think>plan</think>\n{\"expanded_caption\":\"Wide desert dunes under dusk.\",\"aspect_ratio\":\"1:1\"}",
					},
				},
			},
		})
	}))
	defer srv.Close()

	res, err := RewritePrompt(context.Background(), RewriteRequest{
		APIKey:         "k",
		BaseURL:        srv.URL,
		Temperature:    &omitTemp,
		ReasoningSplit: &noSplit,
		Prompt:         "desert dusk",
		AspectRatio:    "16:9",
	})
	if err != nil {
		t.Fatalf("RewritePrompt: %v", err)
	}
	if res.AspectRatio != "16:9" {
		t.Errorf("AspectRatio = %q, want fixed 16:9", res.AspectRatio)
	}
}

func TestGenerateWithRewriteDefaultsTo1KAndDisablesServerEnhance(t *testing.T) {
	pngBytes := encodeTestPNG(t, 32, 24)
	var gotChatBody map[string]any
	var gotImageBody map[string]any

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			if err := json.NewDecoder(r.Body).Decode(&gotChatBody); err != nil {
				t.Fatal(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "chat-req",
				"model": "MiniMax-M4",
				"choices": []map[string]any{
					{
						"message": map[string]any{
							"content": `{"expanded_caption":"A sunlit botanical conservatory in soft morning light.","aspect_ratio":"4:3"}`,
						},
					},
				},
				"usage": map[string]any{"prompt_tokens": 50, "completion_tokens": 90},
			})
		case "/v1/images/generations":
			if err := json.NewDecoder(r.Body).Decode(&gotImageBody); err != nil {
				t.Fatal(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":    "img-req",
				"output_format": "png",
				"data":          []map[string]any{{"url": srv.URL + "/out.png", "size": "1152x896"}},
			})
		case "/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outPath := filepath.Join(t.TempDir(), "conservatory.png")
	report, errs := Generate(context.Background(), GenerateRequest{
		APIKey:       "k",
		BaseURL:      srv.URL,
		Prompt:       "sunlit greenhouse",
		OutputFormat: "png",
		Output:       outPath,
		Rewrite:      true,
		ChatModel:    "MiniMax-M4",
		ChatEffort:   "low",
	})
	if len(errs) != 0 {
		t.Fatalf("unexpected errs: %v", errs)
	}
	if gotChatBody["model"] != "MiniMax-M4" || gotChatBody["reasoning_effort"] != "low" {
		t.Errorf("unexpected chat body: %+v", gotChatBody)
	}
	if gotImageBody["area"] != "1K" || gotImageBody["aspect_ratio"] != "4:3" || gotImageBody["disable_prompt_enhanced"] != true {
		t.Errorf("unexpected image body: %+v", gotImageBody)
	}
	if gotImageBody["prompt"] != "A sunlit botanical conservatory in soft morning light." {
		t.Errorf("image prompt = %v", gotImageBody["prompt"])
	}
	if report.Rewrite == nil || report.Rewrite.OriginalPrompt != "sunlit greenhouse" || report.Rewrite.AspectRatio != "4:3" {
		t.Errorf("unexpected report.Rewrite: %+v", report.Rewrite)
	}
}

func TestGenerateRewriteWithAttachBehavior(t *testing.T) {
	reqExplicit := GenerateRequest{
		APIKey:          "k",
		Prompt:          "edit",
		Attach:          []string{"a.png"},
		Rewrite:         true,
		RewriteExplicit: true,
	}
	if err := reqExplicit.Validate(); err == nil {
		t.Error("expected error when explicit --rewrite is combined with --attach")
	}

	reqConfig := GenerateRequest{
		APIKey:  "k",
		Prompt:  "edit",
		Attach:  []string{"a.png"},
		Rewrite: true,
	}
	if err := reqConfig.Validate(); err != nil {
		t.Fatalf("unexpected error when config rewrite meets --attach: %v", err)
	}
	if reqConfig.Rewrite {
		t.Error("expected config-level Rewrite disabled automatically when --attach is present")
	}
}

func TestRewritePromptPhilosophicalSuccessAndValidation(t *testing.T) {
	var gotMessages []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]string `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		gotMessages = body.Messages
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":    "chat-phil-1",
			"model": "MiniMax-M2.7",
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": `{
  "breakdown": {
    "phenomenology": {
      "noema": "  open brass pocket watch on wet granite  ",
      "internal_horizon": "hairline enamel crazing and blued-steel hands",
      "external_horizon": "rain-streaked cobblestone alley fading into mist"
    },
    "four_causes": {
      "matter": "oxidized bronze, beaded glass, dark granite",
      "form": "low-angle 85mm macro rule-of-thirds composition",
      "force": "diagonal rainfall and warm amber backlight",
      "telos": "cinematic 35mm still film photograph"
    },
    "figure_ground": {
      "figure": "warm brass and ivory dial focus",
      "ground": "deep slate-blue rain-slicked shadow backdrop",
      "separation": "amber rim light and f/1.8 bokeh falloff"
    }
  },
  "expanded_caption": "An open antique brass pocket watch rests on rain-slicked dark granite steps at night.",
  "aspect_ratio": "3:2"
}`,
					},
				},
			},
		})
	}))
	defer srv.Close()

	res, err := RewritePrompt(context.Background(), RewriteRequest{
		Type:    REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT,
		APIKey:  "secret",
		BaseURL: srv.URL,
		Prompt:  "雨夜銅製懷錶",
	})
	if err != nil {
		t.Fatalf("RewritePrompt philosophical: %v", err)
	}
	if len(gotMessages) < 2 || !strings.Contains(gotMessages[0]["content"], "Phenomenology") || !strings.Contains(gotMessages[0]["content"], "Four Causes") || !strings.Contains(gotMessages[0]["content"], "Figure-Ground") {
		t.Errorf("expected philosophical system prompt, got %+v", gotMessages)
	}
	if res.Breakdown == nil {
		t.Fatal("expected non-nil Breakdown")
	}
	if res.Breakdown.Phenomenology.Noema != "open brass pocket watch on wet granite" {
		t.Errorf("Noema not trimmed: %q", res.Breakdown.Phenomenology.Noema)
	}
	if res.Breakdown.FigureGround.Separation != "amber rim light and f/1.8 bokeh falloff" {
		t.Errorf("Separation = %q", res.Breakdown.FigureGround.Separation)
	}
	if res.AspectRatio != "3:2" || !strings.Contains(res.ExpandedCaption, "brass pocket watch") {
		t.Errorf("unexpected result: %+v", res)
	}
}

func TestRewritePromptPhilosophicalRejectsIncompleteBreakdown(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "missing breakdown",
			content: `{"expanded_caption":"A watch on steps.","aspect_ratio":"1:1"}`,
			wantErr: "did not return breakdown",
		},
		{
			name: "blank breakdown field",
			content: `{
  "breakdown": {
    "phenomenology": {"noema": "watch", "internal_horizon": "gears", "external_horizon": "alley"},
    "four_causes": {"matter": "brass", "form": "macro", "force": "rain", "telos": "film"},
    "figure_ground": {"figure": "warm dial", "ground": "dark stone", "separation": "   "}
  },
  "expanded_caption": "A watch on steps.",
  "aspect_ratio": "1:1"
}`,
			wantErr: "figure_ground.separation",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"choices": []map[string]any{{"message": map[string]any{"content": tc.content}}},
				})
			}))
			defer srv.Close()

			_, err := RewritePrompt(context.Background(), RewriteRequest{
				Type:    REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT,
				APIKey:  "k",
				BaseURL: srv.URL,
				Prompt:  "watch",
			})
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}
