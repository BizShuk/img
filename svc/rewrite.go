package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	DEFAULT_MINIMAX_CHAT_BASE_URL        = "https://api.minimax.io"
	DEFAULT_MINIMAX_CHAT_MODEL           = "MiniMax-M2.7"
	DEFAULT_MINIMAX_CHAT_EFFORT          = "medium"
	DEFAULT_MINIMAX_CHAT_TEMPERATURE     = 0.7
	DEFAULT_MINIMAX_CHAT_MAX_TOKENS      = 4096
	DEFAULT_MINIMAX_CHAT_TIMEOUT_SECONDS = 180
	DEFAULT_MINIMAX_CHAT_REASONING_SPLIT = true

	REWRITE_TYPE_MINIMAX_H3_T2I_PROMPT    = "minimax-h3-t2i-prompt"
	REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT = "philosophical-t2i-prompt"

	MINIMAX_REWRITE_MAX_PROMPT    = 32000
	MINIMAX_CHAT_MAX_TOKENS_LIMIT = 131072
	MINIMAX_CHAT_MAX_TIMEOUT_SEC  = 3600
	minimaxRewriteSystemPrompt    = "Write a precise prompt for MiniMax-H3-Image describing one finished still image. Follow the user's subject, composition, style and other constraints. Describe the visible details, spatial relationships, framing, lighting, colors and materials in natural English. Retain the exact wording and language of text the image should contain. Clarify underspecified details without changing the intent. Output a JSON object containing only the requested fields. Put one unformatted English paragraph in expanded_caption, with no commentary or headings. Express the aspect ratio as integer W:H between 1:3 and 3:1."
	philosophicalRewriteSysPrompt = "Expand a text-to-image idea using three philosophical completion lenses without changing the user's core intent: (1) Husserl's Phenomenology: noema (core subject and action), internal_horizon (micro-textures and structural parts), external_horizon (surrounding light, spatial boundaries and off-frame continuity); (2) Aristotle's Four Causes: matter (physical materials and wear), form (geometry, lens framing and spatial order), force (directional light, gravity, wind or motion), telos (narrative mood and visual medium); (3) Gestalt Figure-Ground: figure (subject luminance and key palette), ground (contrasting background layers derived from the figure), separation (rim light, depth-of-field bokeh or atmospheric separation). Output a single JSON object containing only breakdown, expanded_caption and aspect_ratio. Keep breakdown fields concise in the user's language (or English). Synthesize all ten breakdown elements into expanded_caption as one unformatted natural English paragraph with no headings, lists or tag soup, retaining any rendered text verbatim in its original language. Express aspect_ratio as integer W:H between 1:3 and 3:1."
)

// RewriteTypeInfo 描述一種支援的 prompt rewrite 方式。
type RewriteTypeInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

var supportedRewriteTypes = []RewriteTypeInfo{
	{
		Name:        REWRITE_TYPE_MINIMAX_H3_T2I_PROMPT,
		Description: "MiniMax-H3-Image text-to-image prompt expansion (English paragraph + aspect_ratio)",
	},
	{
		Name:        REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT,
		Description: "Triadic philosophical T2I rewrite (Phenomenology + Four Causes + Figure-Ground table + English prompt)",
	},
}

// RewriteTypes 回傳目前所有支援的 rewrite 方式清單。
func RewriteTypes() []RewriteTypeInfo {
	out := make([]RewriteTypeInfo, len(supportedRewriteTypes))
	copy(out, supportedRewriteTypes)
	return out
}

// RewriteRequest 描述透過 MiniMax Chat Completions 擴寫純文字生圖提示詞的請求。
type RewriteRequest struct {
	Type           string
	APIKey         string
	BaseURL        string
	Model          string
	Effort         string
	Temperature    *float64
	MaxTokens      int
	TimeoutSeconds int
	ReasoningSplit *bool
	Prompt         string
	AspectRatio    string

	// HTTPClient 僅供測試注入；為 nil 時依 TimeoutSeconds 建立獨立 client。
	HTTPClient *http.Client
}

// PhenomenologyHorizon 對應胡塞爾現象學的意向性與視域三要素。
type PhenomenologyHorizon struct {
	Noema           string `json:"noema"`
	InternalHorizon string `json:"internal_horizon"`
	ExternalHorizon string `json:"external_horizon"`
}

// FourCausesBreakdown 對應亞里斯多德四因說的跨場景物理維度。
type FourCausesBreakdown struct {
	Matter string `json:"matter"`
	Form   string `json:"form"`
	Force  string `json:"force"`
	Telos  string `json:"telos"`
}

// FigureGroundBreakdown 對應格式塔心理學的圖地對比與分離關係。
type FigureGroundBreakdown struct {
	Figure     string `json:"figure"`
	Ground     string `json:"ground"`
	Separation string `json:"separation"`
}

// PhilosophicalBreakdown 保存三維哲學文生圖補全拆解表。
type PhilosophicalBreakdown struct {
	Phenomenology PhenomenologyHorizon  `json:"phenomenology"`
	FourCauses    FourCausesBreakdown   `json:"four_causes"`
	FigureGround  FigureGroundBreakdown `json:"figure_ground"`
}

// RewriteResult 記錄提示詞擴寫前後的內容、建議比例與模型用量。
type RewriteResult struct {
	Type            string                  `json:"type"`
	OriginalPrompt  string                  `json:"original_prompt"`
	Breakdown       *PhilosophicalBreakdown `json:"breakdown,omitempty"`
	ExpandedCaption string                  `json:"expanded_caption"`
	AspectRatio     string                  `json:"aspect_ratio"`
	Model           string                  `json:"model"`
	Effort          string                  `json:"effort,omitempty"`
	RequestID       string                  `json:"request_id,omitempty"`
	Usage           json.RawMessage         `json:"usage,omitempty"`
}

type minimaxChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type minimaxChatRequest struct {
	Model           string               `json:"model"`
	Messages        []minimaxChatMessage `json:"messages"`
	ReasoningEffort string               `json:"reasoning_effort,omitempty"`
	ReasoningSplit  bool                 `json:"reasoning_split,omitempty"`
	Temperature     *float64             `json:"temperature,omitempty"`
	MaxTokens       int                  `json:"max_tokens,omitempty"`
}

type minimaxChatResponse struct {
	ID      string `json:"id,omitempty"`
	Model   string `json:"model,omitempty"`
	Choices []struct {
		Message struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content,omitempty"`
		} `json:"message"`
		FinishReason string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage    json.RawMessage  `json:"usage,omitempty"`
	Error    *minimaxAPIError `json:"error,omitempty"`
	BaseResp *minimaxBaseResp `json:"base_resp,omitempty"`
}

type rewritePayloadJSON struct {
	Breakdown         *PhilosophicalBreakdown `json:"breakdown,omitempty"`
	ExpandedCaption   string                  `json:"expanded_caption"`
	AspectRatio       string                  `json:"aspect_ratio"`
	TargetAspectRatio string                  `json:"target_aspect_ratio"`
}

// Validate 正規化 MiniMax Chat 改寫參數並檢查範圍。
func (r *RewriteRequest) Validate() error {
	r.Type = strings.ToLower(strings.TrimSpace(r.Type))
	if r.Type == "" {
		r.Type = REWRITE_TYPE_MINIMAX_H3_T2I_PROMPT
	}
	if !isSupportedRewriteType(r.Type) {
		return fmt.Errorf("unsupported rewrite type %q (want %s)", r.Type, supportedRewriteTypeNames())
	}

	r.APIKey = strings.TrimSpace(r.APIKey)
	if r.APIKey == "" {
		return errors.New("missing MiniMax API key (set MINIMAX_API_KEY or pass --api-key)")
	}

	r.Prompt = strings.TrimSpace(r.Prompt)
	if r.Prompt == "" {
		return errors.New("--prompt cannot be empty")
	}
	if utf8.RuneCountInString(r.Prompt) > MINIMAX_REWRITE_MAX_PROMPT {
		return fmt.Errorf("--prompt exceeds %d characters", MINIMAX_REWRITE_MAX_PROMPT)
	}

	r.BaseURL = strings.TrimRight(strings.TrimSpace(r.BaseURL), "/")
	if r.BaseURL == "" {
		r.BaseURL = DEFAULT_MINIMAX_CHAT_BASE_URL
	}

	r.Model = strings.TrimSpace(r.Model)
	if r.Model == "" {
		r.Model = DEFAULT_MINIMAX_CHAT_MODEL
	}

	r.Effort = strings.ToLower(strings.TrimSpace(r.Effort))
	if r.Effort != "" {
		switch r.Effort {
		case "low", "medium", "high", "xhigh", "max":
		default:
			return fmt.Errorf("unsupported --chat-effort %q (want low, medium, high, xhigh or max)", r.Effort)
		}
	}

	if r.Temperature == nil {
		v := DEFAULT_MINIMAX_CHAT_TEMPERATURE
		r.Temperature = &v
	} else {
		t := *r.Temperature
		if math.IsNaN(t) || math.IsInf(t, 0) || t > 2 || (t != -1 && t < 0) {
			return fmt.Errorf("invalid --chat-temperature %v (want -1 to omit, or 0..2)", t)
		}
	}

	if r.MaxTokens == 0 {
		r.MaxTokens = DEFAULT_MINIMAX_CHAT_MAX_TOKENS
	}
	if r.MaxTokens < 1 || r.MaxTokens > MINIMAX_CHAT_MAX_TOKENS_LIMIT {
		return fmt.Errorf("--chat-max-tokens must be between 1 and %d, got %d", MINIMAX_CHAT_MAX_TOKENS_LIMIT, r.MaxTokens)
	}

	if r.TimeoutSeconds == 0 {
		r.TimeoutSeconds = DEFAULT_MINIMAX_CHAT_TIMEOUT_SECONDS
	}
	if r.TimeoutSeconds < 1 || r.TimeoutSeconds > MINIMAX_CHAT_MAX_TIMEOUT_SEC {
		return fmt.Errorf("--chat-timeout must be between 1 and %d seconds, got %d", MINIMAX_CHAT_MAX_TIMEOUT_SEC, r.TimeoutSeconds)
	}

	if r.ReasoningSplit == nil {
		v := DEFAULT_MINIMAX_CHAT_REASONING_SPLIT
		r.ReasoningSplit = &v
	}

	r.AspectRatio = strings.TrimSpace(r.AspectRatio)
	if r.AspectRatio == "" || strings.EqualFold(r.AspectRatio, "auto") {
		r.AspectRatio = "auto"
	} else if err := validateAspectRatio(r.AspectRatio); err != nil {
		return err
	}

	return nil
}

// RewritePrompt 呼叫 MiniMax Chat Completions 將純文字提示詞擴寫為 MiniMax-H3-Image 格式。
func RewritePrompt(ctx context.Context, req RewriteRequest) (RewriteResult, error) {
	if err := req.Validate(); err != nil {
		return RewriteResult{}, err
	}

	client := req.HTTPClient
	if client == nil {
		client = newMinimaxHTTPClientWithTimeout(time.Duration(req.TimeoutSeconds) * time.Second)
	}

	userMsg, err := buildRewriteUserMessage(req.Type, req.Prompt, req.AspectRatio)
	if err != nil {
		return RewriteResult{}, err
	}

	chatReq := minimaxChatRequest{
		Model: req.Model,
		Messages: []minimaxChatMessage{
			{Role: "system", Content: rewriteSystemPromptForType(req.Type)},
			{Role: "user", Content: userMsg},
		},
		ReasoningEffort: req.Effort,
		ReasoningSplit:  *req.ReasoningSplit,
		MaxTokens:       req.MaxTokens,
	}
	if *req.Temperature >= 0 {
		chatReq.Temperature = req.Temperature
	}

	payload, err := json.Marshal(chatReq)
	if err != nil {
		return RewriteResult{}, fmt.Errorf("marshal rewrite request: %w", err)
	}

	endpointURL := req.BaseURL + "/v1/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointURL, bytes.NewReader(payload))
	if err != nil {
		return RewriteResult{}, fmt.Errorf("build rewrite request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+req.APIKey)
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(httpReq)
	if err != nil {
		return RewriteResult{}, fmt.Errorf("minimax chat rewrite failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return RewriteResult{}, formatMinimaxHTTPError(resp.StatusCode, body)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return RewriteResult{}, fmt.Errorf("read minimax chat response: %w", err)
	}

	var parsed minimaxChatResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return RewriteResult{}, fmt.Errorf("decode minimax chat response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return RewriteResult{}, errors.New(parsed.Error.String())
	}
	if parsed.BaseResp != nil && parsed.BaseResp.StatusCode != 0 {
		return RewriteResult{}, fmt.Errorf("minimax error %d: %s", parsed.BaseResp.StatusCode, parsed.BaseResp.StatusMsg)
	}
	if len(parsed.Choices) == 0 {
		return RewriteResult{}, errors.New("minimax chat returned no choices")
	}

	content := parsed.Choices[0].Message.Content
	caption, ratio, breakdown, err := parseRewriteResponse(req.Type, content, req.AspectRatio)
	if err != nil {
		if parsed.Choices[0].FinishReason == "length" {
			return RewriteResult{}, fmt.Errorf("%w (truncated at max_tokens=%d; increase --chat-max-tokens)", err, req.MaxTokens)
		}
		return RewriteResult{}, err
	}

	modelUsed := strings.TrimSpace(parsed.Model)
	if modelUsed == "" {
		modelUsed = req.Model
	}
	return RewriteResult{
		Type:            req.Type,
		OriginalPrompt:  req.Prompt,
		Breakdown:       breakdown,
		ExpandedCaption: caption,
		AspectRatio:     ratio,
		Model:           modelUsed,
		Effort:          req.Effort,
		RequestID:       parsed.ID,
		Usage:           parsed.Usage,
	}, nil
}

func isSupportedRewriteType(name string) bool {
	for _, t := range supportedRewriteTypes {
		if t.Name == name {
			return true
		}
	}
	return false
}

func supportedRewriteTypeNames() string {
	names := make([]string, len(supportedRewriteTypes))
	for i, t := range supportedRewriteTypes {
		names[i] = t.Name
	}
	return strings.Join(names, ", ")
}

func rewriteSystemPromptForType(rewriteType string) string {
	if rewriteType == REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT {
		return philosophicalRewriteSysPrompt
	}
	return minimaxRewriteSystemPrompt
}

func buildRewriteUserMessage(rewriteType, prompt, ratio string) (string, error) {
	escaped, err := json.Marshal(prompt)
	if err != nil {
		return "", fmt.Errorf("encode prompt: %w", err)
	}
	if rewriteType == REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT {
		return fmt.Sprintf(
			"Target aspect ratio: %s. Choose a suitable ratio when it is auto.\nUser instruction (JSON string): %s\nReturn a JSON object with breakdown (phenomenology.{noema,internal_horizon,external_horizon}, four_causes.{matter,form,force,telos}, figure_ground.{figure,ground,separation}), expanded_caption, and aspect_ratio.",
			ratio,
			string(escaped),
		), nil
	}
	return fmt.Sprintf(
		"Target aspect ratio: %s. Choose a suitable ratio when it is auto.\nUser instruction (JSON string): %s\nReturn expanded_caption and aspect_ratio as strings in a JSON object.",
		ratio,
		string(escaped),
	), nil
}

func parseRewriteResponse(rewriteType, raw, requestedRatio string) (string, string, *PhilosophicalBreakdown, error) {
	cleaned := stripThinkTags(raw)
	cleaned = stripCodeFence(cleaned)

	var out rewritePayloadJSON
	if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
		start := strings.IndexByte(cleaned, '{')
		end := strings.LastIndexByte(cleaned, '}')
		if start < 0 || end <= start || json.Unmarshal([]byte(cleaned[start:end+1]), &out) != nil {
			return "", "", nil, errors.New("minimax chat did not return a valid JSON expanded_caption")
		}
	}

	caption := strings.TrimSpace(out.ExpandedCaption)
	if caption == "" {
		return "", "", nil, errors.New("minimax chat returned an empty expanded_caption")
	}

	if rewriteType == REWRITE_TYPE_PHILOSOPHICAL_T2I_PROMPT {
		if err := normalizePhilosophicalBreakdown(out.Breakdown); err != nil {
			return "", "", nil, err
		}
	} else {
		out.Breakdown = nil
	}

	ratio := requestedRatio
	if ratio == "auto" {
		candidate := strings.TrimSpace(out.AspectRatio)
		if candidate == "" {
			candidate = strings.TrimSpace(out.TargetAspectRatio)
		}
		if err := validateAspectRatio(candidate); err != nil {
			return "", "", nil, fmt.Errorf("minimax chat returned invalid aspect_ratio %q: %w", candidate, err)
		}
		ratio = candidate
	}
	return caption, ratio, out.Breakdown, nil
}

func normalizePhilosophicalBreakdown(b *PhilosophicalBreakdown) error {
	if b == nil {
		return errors.New("minimax chat did not return breakdown for philosophical-t2i-prompt")
	}
	fields := []struct {
		name string
		ptr  *string
	}{
		{"phenomenology.noema", &b.Phenomenology.Noema},
		{"phenomenology.internal_horizon", &b.Phenomenology.InternalHorizon},
		{"phenomenology.external_horizon", &b.Phenomenology.ExternalHorizon},
		{"four_causes.matter", &b.FourCauses.Matter},
		{"four_causes.form", &b.FourCauses.Form},
		{"four_causes.force", &b.FourCauses.Force},
		{"four_causes.telos", &b.FourCauses.Telos},
		{"figure_ground.figure", &b.FigureGround.Figure},
		{"figure_ground.ground", &b.FigureGround.Ground},
		{"figure_ground.separation", &b.FigureGround.Separation},
	}
	for _, f := range fields {
		*f.ptr = strings.TrimSpace(*f.ptr)
		if *f.ptr == "" {
			return fmt.Errorf("minimax chat returned empty breakdown field %s", f.name)
		}
	}
	return nil
}

func stripThinkTags(s string) string {
	for {
		start := strings.Index(s, "<think>")
		if start < 0 {
			break
		}
		end := strings.Index(s[start:], "</think>")
		if end < 0 {
			s = s[:start]
			break
		}
		s = s[:start] + s[start+end+len("</think>"):]
	}
	return strings.TrimSpace(s)
}

func stripCodeFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	nl := strings.IndexByte(s, '\n')
	if nl < 0 {
		return s
	}
	body := s[nl+1:]
	if end := strings.LastIndex(body, "```"); end >= 0 {
		body = body[:end]
	}
	return strings.TrimSpace(body)
}
