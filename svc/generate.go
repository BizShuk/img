package svc

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	DEFAULT_MINIMAX_BASE_URL        = "https://api.minimax.io"
	DEFAULT_MINIMAX_MODEL           = "MiniMax-H3-Image"
	DEFAULT_MINIMAX_N               = 1
	DEFAULT_MINIMAX_SIZE            = "auto"
	DEFAULT_MINIMAX_ASPECT_RATIO    = "auto"
	DEFAULT_MINIMAX_AREA            = "1K"
	DEFAULT_MINIMAX_OUTPUT_FORMAT   = "jpeg"
	DEFAULT_MINIMAX_RESPONSE_FORMAT = "url"

	MINIMAX_MAX_ATTACH       = 16
	MINIMAX_MAX_N            = 10
	MINIMAX_MAX_PAYLOAD_SIZE = 64 * 1024 * 1024
	MINIMAX_HTTP_TIMEOUT     = 600 * time.Second
)

// GenerateRequest 描述一次 MiniMax 影像生成或編輯請求。
type GenerateRequest struct {
	APIKey                string
	BaseURL               string
	Model                 string
	Prompt                string
	Attach                []string
	N                     int
	Size                  string
	AspectRatio           string
	Area                  string
	AreaExplicit          bool
	OutputFormat          string
	ResponseFormat        string
	Stream                bool
	DisablePromptEnhanced bool
	Output                string
	Overwrite             bool
	Rewrite               bool
	RewriteExplicit       bool
	ChatBaseURL           string
	ChatModel             string
	ChatEffort            string
	ChatTemperature       *float64
	ChatMaxTokens         int
	ChatTimeoutSeconds    int
	ChatReasoningSplit    *bool

	// HTTPClient 僅供測試注入；為 nil 時使用內建的 600s timeout client（不重試）。
	HTTPClient *http.Client
	Now        func() time.Time
}

// GeneratedImage 代表單張生成並落盤的影像資訊。
type GeneratedImage struct {
	Index         int    `json:"index"`
	Path          string `json:"path"`
	Format        Format `json:"format"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	Bytes         int64  `json:"bytes"`
	URL           string `json:"url,omitempty"`
	RevisedPrompt string `json:"revised_prompt,omitempty"`
	Size          string `json:"size,omitempty"`
}

// GenerateReport 是單次 generate 執行的完整結果。
type GenerateReport struct {
	Endpoint  string           `json:"endpoint"`
	Model     string           `json:"model"`
	RequestID string           `json:"request_id,omitempty"`
	Usage     json.RawMessage  `json:"usage,omitempty"`
	Rewrite   *RewriteResult   `json:"rewrite,omitempty"`
	Images    []GeneratedImage `json:"images"`
}

type minimaxAttachImage struct {
	ImageURL string `json:"image_url"`
}

type minimaxImageRequest struct {
	Model                 string               `json:"model"`
	Prompt                string               `json:"prompt"`
	Images                []minimaxAttachImage `json:"images,omitempty"`
	N                     int                  `json:"n,omitempty"`
	Size                  string               `json:"size,omitempty"`
	AspectRatio           string               `json:"aspect_ratio,omitempty"`
	Area                  string               `json:"area,omitempty"`
	OutputFormat          string               `json:"output_format,omitempty"`
	ResponseFormat        string               `json:"response_format,omitempty"`
	Stream                bool                 `json:"stream,omitempty"`
	DisablePromptEnhanced bool                 `json:"disable_prompt_enhanced,omitempty"`
}

type minimaxAPIError struct {
	Code    any    `json:"code"`
	Message string `json:"message"`
	Type    string `json:"type,omitempty"`
}

func (e *minimaxAPIError) String() string {
	if e == nil {
		return ""
	}
	if e.Code != nil && fmt.Sprint(e.Code) != "" && fmt.Sprint(e.Code) != "0" {
		return fmt.Sprintf("minimax error %v: %s", e.Code, e.Message)
	}
	return fmt.Sprintf("minimax error: %s", e.Message)
}

type minimaxBaseResp struct {
	StatusCode int    `json:"status_code"`
	StatusMsg  string `json:"status_msg"`
}

type minimaxImageItem struct {
	Index         int              `json:"index,omitempty"`
	URL           string           `json:"url,omitempty"`
	B64JSON       string           `json:"b64_json,omitempty"`
	Size          string           `json:"size,omitempty"`
	RevisedPrompt string           `json:"revised_prompt,omitempty"`
	Error         *minimaxAPIError `json:"error,omitempty"`
}

type minimaxImageResponse struct {
	Created      int64              `json:"created,omitempty"`
	Data         []minimaxImageItem `json:"data"`
	OutputFormat string             `json:"output_format,omitempty"`
	Usage        json.RawMessage    `json:"usage,omitempty"`
	RequestID    string             `json:"request_id,omitempty"`
	Error        *minimaxAPIError   `json:"error,omitempty"`
	BaseResp     *minimaxBaseResp   `json:"base_resp,omitempty"`
}

type minimaxStreamEvent struct {
	Type          string             `json:"type,omitempty"`
	Index         int                `json:"index,omitempty"`
	URL           string             `json:"url,omitempty"`
	B64JSON       string             `json:"b64_json,omitempty"`
	Size          string             `json:"size,omitempty"`
	RevisedPrompt string             `json:"revised_prompt,omitempty"`
	OutputFormat  string             `json:"output_format,omitempty"`
	Usage         json.RawMessage    `json:"usage,omitempty"`
	RequestID     string             `json:"request_id,omitempty"`
	Error         *minimaxAPIError   `json:"error,omitempty"`
	Data          []minimaxImageItem `json:"data,omitempty"`
}

func newMinimaxHTTPClient() *http.Client {
	return newMinimaxHTTPClientWithTimeout(MINIMAX_HTTP_TIMEOUT)
}

func newMinimaxHTTPClientWithTimeout(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			MaxIdleConns:        10,
			MaxIdleConnsPerHost: 4,
			MaxConnsPerHost:     8,
			IdleConnTimeout:     90 * time.Second,
		},
	}
}

// Validate 正規化預設值並驗證所有請求參數。
func (r *GenerateRequest) Validate() error {
	r.APIKey = strings.TrimSpace(r.APIKey)
	if r.APIKey == "" {
		return errors.New("missing MiniMax API key (set MINIMAX_API_KEY or pass --api-key)")
	}

	r.Prompt = strings.TrimSpace(r.Prompt)
	if r.Prompt == "" {
		return errors.New("--prompt cannot be empty")
	}

	r.BaseURL = strings.TrimRight(strings.TrimSpace(r.BaseURL), "/")
	if r.BaseURL == "" {
		r.BaseURL = DEFAULT_MINIMAX_BASE_URL
	}

	r.Model = strings.TrimSpace(r.Model)
	if r.Model == "" {
		r.Model = DEFAULT_MINIMAX_MODEL
	}

	if r.N == 0 {
		r.N = DEFAULT_MINIMAX_N
	}
	if r.N < 1 || r.N > MINIMAX_MAX_N {
		return fmt.Errorf("--n must be between 1 and %d, got %d", MINIMAX_MAX_N, r.N)
	}

	if len(r.Attach) > MINIMAX_MAX_ATTACH {
		return fmt.Errorf("too many --attach images (%d): maximum is %d", len(r.Attach), MINIMAX_MAX_ATTACH)
	}

	r.Size = strings.TrimSpace(r.Size)
	if r.Size == "" {
		r.Size = DEFAULT_MINIMAX_SIZE
	}

	r.AspectRatio = strings.TrimSpace(r.AspectRatio)
	if r.AspectRatio == "" {
		r.AspectRatio = DEFAULT_MINIMAX_ASPECT_RATIO
	}

	r.Area = strings.ToUpper(strings.TrimSpace(r.Area))
	if r.Area == "" {
		r.Area = DEFAULT_MINIMAX_AREA
	}
	switch r.Area {
	case "1K", "2K", "4K":
	default:
		return fmt.Errorf("unsupported --area %q (want 1K, 2K or 4K)", r.Area)
	}

	if !strings.EqualFold(r.Size, "auto") {
		if err := validateExplicitSize(r.Size); err != nil {
			return err
		}
		if !strings.EqualFold(r.AspectRatio, "auto") || r.AreaExplicit {
			return errors.New("--size cannot be combined with --aspect-ratio or --area")
		}
	} else {
		r.Size = "auto"
	}

	if !strings.EqualFold(r.AspectRatio, "auto") {
		if err := validateAspectRatio(r.AspectRatio); err != nil {
			return err
		}
	} else {
		r.AspectRatio = "auto"
	}

	r.OutputFormat = strings.ToLower(strings.TrimSpace(r.OutputFormat))
	if r.OutputFormat == "" {
		r.OutputFormat = DEFAULT_MINIMAX_OUTPUT_FORMAT
	}
	switch r.OutputFormat {
	case "jpeg", "jpg", "png", "webp":
	default:
		return fmt.Errorf("unsupported --output-format %q (want jpeg, jpg, png or webp)", r.OutputFormat)
	}

	r.ResponseFormat = strings.ToLower(strings.TrimSpace(r.ResponseFormat))
	if r.ResponseFormat == "" {
		r.ResponseFormat = DEFAULT_MINIMAX_RESPONSE_FORMAT
	}
	switch r.ResponseFormat {
	case "url", "b64_json":
	default:
		return fmt.Errorf("unsupported --response-format %q (want url or b64_json)", r.ResponseFormat)
	}

	if r.Stream && r.ResponseFormat == "b64_json" {
		return errors.New("--stream cannot be combined with --response-format b64_json")
	}

	if r.Rewrite && len(r.Attach) > 0 {
		if r.RewriteExplicit {
			return errors.New("--rewrite is only supported for text-to-image generation (without --attach)")
		}
		r.Rewrite = false
	}

	if r.Rewrite {
		rw := r.rewriteRequest()
		if err := rw.Validate(); err != nil {
			return err
		}
	}

	if r.DisablePromptEnhanced {
		if len(r.Attach) > 0 {
			return errors.New("--disable-prompt-enhanced is not supported with --attach")
		}
		if !r.Rewrite && r.Size == "auto" && r.AspectRatio == "auto" {
			return errors.New("--disable-prompt-enhanced requires an explicit --size or --aspect-ratio")
		}
	}

	if r.N > 1 && isExplicitFileOutput(r.Output) {
		return errors.New("--output must be a directory when --n > 1")
	}

	if r.Output != "" && !isDirOutput(r.Output) && !r.Overwrite {
		if info, err := os.Stat(r.Output); err == nil && !info.IsDir() {
			return fmt.Errorf("%s already exists (use --overwrite)", r.Output)
		}
	}

	return nil
}

func validateExplicitSize(size string) error {
	parts := strings.Split(strings.ToLower(size), "x")
	if len(parts) != 2 {
		return fmt.Errorf("invalid --size %q (want auto or WIDTHxHEIGHT)", size)
	}
	w, errW := strconv.Atoi(parts[0])
	h, errH := strconv.Atoi(parts[1])
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return fmt.Errorf("invalid --size %q (width and height must be positive integers)", size)
	}
	return nil
}

func validateAspectRatio(ratio string) error {
	parts := strings.Split(ratio, ":")
	if len(parts) != 2 {
		return fmt.Errorf("invalid --aspect-ratio %q (want auto or X:Y)", ratio)
	}
	x, errX := strconv.Atoi(parts[0])
	y, errY := strconv.Atoi(parts[1])
	if errX != nil || errY != nil || x < 1 || x > 300 || y < 1 || y > 300 {
		return fmt.Errorf("invalid --aspect-ratio %q (X and Y must be integers in 1..300)", ratio)
	}
	if x*3 < y || y*3 < x {
		return fmt.Errorf("invalid --aspect-ratio %q (ratio must be between 1:3 and 3:1)", ratio)
	}
	return nil
}

// Generate 呼叫 MiniMax 影像生成/編輯 API 並將產出儲存至磁碟。
// 若請求多張影像且部分失敗，已成功的影像仍會寫入磁碟並一併回傳錯誤列表。
func Generate(ctx context.Context, req GenerateRequest) (GenerateReport, []error) {
	if err := req.Validate(); err != nil {
		return GenerateReport{}, []error{err}
	}

	client := req.HTTPClient
	if client == nil {
		client = newMinimaxHTTPClient()
	}
	nowFn := req.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	var rewriteRes *RewriteResult
	if req.Rewrite {
		rw, err := RewritePrompt(ctx, req.rewriteRequest())
		if err != nil {
			return GenerateReport{}, []error{err}
		}
		req.Prompt = rw.ExpandedCaption
		if req.Size == "auto" && req.AspectRatio == "auto" {
			req.AspectRatio = rw.AspectRatio
		}
		req.DisablePromptEnhanced = true
		rewriteRes = &rw
	}

	endpointPath := "/v1/images/generations"
	var attached []minimaxAttachImage
	if len(req.Attach) > 0 {
		endpointPath = "/v1/images/edits"
		var err error
		attached, err = prepareAttachImages(req.Attach)
		if err != nil {
			return GenerateReport{}, []error{err}
		}
	}

	apiReq := buildMinimaxPayload(req, attached)
	payload, err := json.Marshal(apiReq)
	if err != nil {
		return GenerateReport{}, []error{fmt.Errorf("marshal request: %w", err)}
	}
	if len(payload) > MINIMAX_MAX_PAYLOAD_SIZE {
		return GenerateReport{}, []error{fmt.Errorf("request payload %d bytes exceeds MiniMax 64 MiB limit", len(payload))}
	}

	endpointURL := req.BaseURL + endpointPath
	apiResp, err := sendMinimaxRequest(ctx, client, endpointURL, req.APIKey, payload, req.Stream)
	if err != nil {
		return GenerateReport{}, []error{err}
	}

	outFmtStr := apiResp.OutputFormat
	if outFmtStr == "" {
		outFmtStr = req.OutputFormat
	}
	outFmt, err := ParseFormat(outFmtStr)
	if err != nil {
		outFmt = FORMAT_JPEG
	}

	dests, err := resolveGenerateDests(req.Output, len(apiResp.Data), outFmt.Ext(), req.Overwrite, nowFn())
	if err != nil {
		return GenerateReport{}, []error{err}
	}

	report := GenerateReport{
		Endpoint:  endpointURL,
		Model:     req.Model,
		RequestID: apiResp.RequestID,
		Usage:     apiResp.Usage,
		Rewrite:   rewriteRes,
		Images:    make([]GeneratedImage, 0, len(apiResp.Data)),
	}

	var errs []error
	for i, item := range apiResp.Data {
		if item.Error != nil {
			errs = append(errs, fmt.Errorf("image %d: %s", i+1, item.Error.String()))
			continue
		}

		rawBytes, err := fetchImagePayload(ctx, client, item)
		if err != nil {
			errs = append(errs, fmt.Errorf("image %d: %w", i+1, err))
			continue
		}

		dest := dests[i]
		if err := writeAtomically(dest, rawBytes); err != nil {
			errs = append(errs, fmt.Errorf("image %d: write %s: %w", i+1, dest, err))
			continue
		}

		info, ierr := Inspect(dest)
		actualFmt := outFmt
		var w, h int
		if ierr == nil {
			actualFmt = info.Format
			w, h = info.Width, info.Height
		}

		idx := item.Index
		if idx == 0 {
			idx = i + 1
		}
		report.Images = append(report.Images, GeneratedImage{
			Index:         idx,
			Path:          dest,
			Format:        actualFmt,
			Width:         w,
			Height:        h,
			Bytes:         int64(len(rawBytes)),
			URL:           item.URL,
			RevisedPrompt: item.RevisedPrompt,
			Size:          item.Size,
		})
	}

	return report, errs
}

func (r GenerateRequest) rewriteRequest() RewriteRequest {
	chatBaseURL := strings.TrimSpace(r.ChatBaseURL)
	if chatBaseURL == "" {
		chatBaseURL = r.BaseURL
	}
	ratio := r.AspectRatio
	if r.Size != "" && !strings.EqualFold(r.Size, "auto") {
		if derived := aspectRatioFromSize(r.Size); derived != "" {
			ratio = derived
		}
	}
	return RewriteRequest{
		APIKey:         r.APIKey,
		BaseURL:        chatBaseURL,
		Model:          r.ChatModel,
		Effort:         r.ChatEffort,
		Temperature:    r.ChatTemperature,
		MaxTokens:      r.ChatMaxTokens,
		TimeoutSeconds: r.ChatTimeoutSeconds,
		ReasoningSplit: r.ChatReasoningSplit,
		Prompt:         r.Prompt,
		AspectRatio:    ratio,
		HTTPClient:     r.HTTPClient,
	}
}

func aspectRatioFromSize(size string) string {
	parts := strings.Split(strings.ToLower(size), "x")
	if len(parts) != 2 {
		return ""
	}
	w, errW := strconv.Atoi(parts[0])
	h, errH := strconv.Atoi(parts[1])
	if errW != nil || errH != nil || w <= 0 || h <= 0 {
		return ""
	}
	g := gcdInt(w, h)
	rw, rh := w/g, h/g
	if rw > 300 || rh > 300 || rw*3 < rh || rh*3 < rw {
		return ""
	}
	return fmt.Sprintf("%d:%d", rw, rh)
}

func gcdInt(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func buildMinimaxPayload(req GenerateRequest, attached []minimaxAttachImage) minimaxImageRequest {
	payload := minimaxImageRequest{
		Model:                 req.Model,
		Prompt:                req.Prompt,
		Images:                attached,
		N:                     req.N,
		OutputFormat:          req.OutputFormat,
		ResponseFormat:        req.ResponseFormat,
		Stream:                req.Stream,
		DisablePromptEnhanced: req.DisablePromptEnhanced,
	}
	if req.Size != "auto" {
		payload.Size = req.Size
	} else {
		payload.AspectRatio = req.AspectRatio
		payload.Area = req.Area
	}
	return payload
}

func prepareAttachImages(paths []string) ([]minimaxAttachImage, error) {
	out := make([]minimaxAttachImage, 0, len(paths))
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			return nil, errors.New("--attach value cannot be empty")
		}
		if isDirectImageRef(p) {
			out = append(out, minimaxAttachImage{ImageURL: p})
			continue
		}

		expanded, err := expandHomePath(p)
		if err != nil {
			return nil, fmt.Errorf("attach %s: %w", p, err)
		}
		data, err := os.ReadFile(expanded)
		if err != nil {
			return nil, fmt.Errorf("attach %s: %w", p, err)
		}

		srcFmt, err := DetectFormat(data)
		if err != nil {
			return nil, fmt.Errorf("attach %s: %w", p, err)
		}

		encodedBytes := data
		mimeFmt := srcFmt
		if srcFmt != FORMAT_JPEG && srcFmt != FORMAT_PNG && srcFmt != FORMAT_WEBP {
			// MiniMax 編輯端點接受常見網頁影像格式；將 HEIC/AVIF/TIFF/GIF/SVG 轉成 PNG。
			meta := parseHeader(srcFmt, data)
			converted, _, _, _, _, cerr := vipsConvertWithLibvips(data, srcFmt, meta, ConvertRequest{
				Target:     FORMAT_PNG,
				AutoRotate: true,
				FirstFrame: true,
			})
			if cerr != nil {
				return nil, fmt.Errorf("attach %s: convert %s to png: %w", p, srcFmt, cerr)
			}
			encodedBytes = converted
			mimeFmt = FORMAT_PNG
		}

		dataURI := fmt.Sprintf("data:%s;base64,%s", mimeFmt.MIME(), base64.StdEncoding.EncodeToString(encodedBytes))
		out = append(out, minimaxAttachImage{ImageURL: dataURI})
	}
	return out, nil
}

func isDirectImageRef(s string) bool {
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "data:") ||
		strings.HasPrefix(lower, "mm_file://")
}

func expandHomePath(p string) (string, error) {
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if p == "~" {
		return home, nil
	}
	return filepath.Join(home, p[2:]), nil
}

func sendMinimaxRequest(ctx context.Context, client *http.Client, endpointURL, apiKey string, payload []byte, stream bool) (minimaxImageResponse, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpointURL, bytes.NewReader(payload))
	if err != nil {
		return minimaxImageResponse{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	httpReq.Header.Set("Content-Type", "application/json")
	if stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return minimaxImageResponse{}, fmt.Errorf("minimax request failed: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return minimaxImageResponse{}, formatMinimaxHTTPError(resp.StatusCode, body)
	}

	if stream && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return parseMinimaxSSE(resp.Body)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return minimaxImageResponse{}, fmt.Errorf("read minimax response: %w", err)
	}

	var parsed minimaxImageResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return minimaxImageResponse{}, fmt.Errorf("decode minimax response: %w", err)
	}
	if parsed.Error != nil && parsed.Error.Message != "" {
		return minimaxImageResponse{}, errors.New(parsed.Error.String())
	}
	if parsed.BaseResp != nil && parsed.BaseResp.StatusCode != 0 {
		return minimaxImageResponse{}, fmt.Errorf("minimax error %d: %s", parsed.BaseResp.StatusCode, parsed.BaseResp.StatusMsg)
	}
	if len(parsed.Data) == 0 {
		return minimaxImageResponse{}, errors.New("minimax returned no images")
	}
	return parsed, nil
}

func formatMinimaxHTTPError(status int, body []byte) error {
	var errResp minimaxImageResponse
	if json.Unmarshal(body, &errResp) == nil {
		if errResp.Error != nil && errResp.Error.Message != "" {
			return fmt.Errorf("http %d: %s", status, errResp.Error.String())
		}
		if errResp.BaseResp != nil && errResp.BaseResp.StatusCode != 0 {
			return fmt.Errorf("http %d: minimax error %d: %s", status, errResp.BaseResp.StatusCode, errResp.BaseResp.StatusMsg)
		}
	}
	msg := strings.TrimSpace(string(body))
	if msg == "" {
		return fmt.Errorf("http %d from minimax", status)
	}
	if len(msg) > 512 {
		msg = msg[:512] + "..."
	}
	return fmt.Errorf("http %d from minimax: %s", status, msg)
}

func parseMinimaxSSE(r io.Reader) (minimaxImageResponse, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	var out minimaxImageResponse
	var eventName string
	var dataLines []string

	flush := func() error {
		if len(dataLines) == 0 {
			eventName = ""
			return nil
		}
		raw := strings.TrimSpace(strings.Join(dataLines, "\n"))
		eventNamePrev := eventName
		eventName = ""
		dataLines = nil

		if raw == "" || raw == "[DONE]" {
			return nil
		}

		var ev minimaxStreamEvent
		if err := json.Unmarshal([]byte(raw), &ev); err != nil {
			return fmt.Errorf("decode stream event: %w", err)
		}

		evType := ev.Type
		if evType == "" {
			evType = eventNamePrev
		}
		if evType == "error" || (evType == "" && ev.Error != nil && ev.Error.Message != "") {
			if ev.Error != nil {
				return errors.New(ev.Error.String())
			}
			return errors.New("minimax stream error")
		}

		if ev.OutputFormat != "" {
			out.OutputFormat = ev.OutputFormat
		}
		if ev.RequestID != "" {
			out.RequestID = ev.RequestID
		}
		if len(ev.Usage) > 0 {
			out.Usage = ev.Usage
		}
		if len(ev.Data) > 0 {
			out.Data = append(out.Data, ev.Data...)
			return nil
		}
		if ev.URL != "" || ev.B64JSON != "" || ev.Error != nil {
			out.Data = append(out.Data, minimaxImageItem{
				Index:         ev.Index,
				URL:           ev.URL,
				B64JSON:       ev.B64JSON,
				Size:          ev.Size,
				RevisedPrompt: ev.RevisedPrompt,
				Error:         ev.Error,
			})
		}
		return nil
	}

	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			if err := flush(); err != nil {
				return minimaxImageResponse{}, err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			eventName = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := scanner.Err(); err != nil {
		return minimaxImageResponse{}, fmt.Errorf("read stream: %w", err)
	}
	if err := flush(); err != nil {
		return minimaxImageResponse{}, err
	}
	if len(out.Data) == 0 {
		return minimaxImageResponse{}, errors.New("minimax stream returned no images")
	}
	return out, nil
}

func fetchImagePayload(ctx context.Context, client *http.Client, item minimaxImageItem) ([]byte, error) {
	if item.B64JSON != "" {
		raw := item.B64JSON
		if idx := strings.Index(raw, ","); idx > 0 && strings.HasPrefix(strings.ToLower(raw[:idx]), "data:") {
			raw = raw[idx+1:]
		}
		b, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return nil, fmt.Errorf("decode b64_json: %w", err)
		}
		return b, nil
	}
	if item.URL == "" {
		return nil, errors.New("empty image payload (neither url nor b64_json)")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, item.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("build download request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download image: %w", err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("download image: http %d", resp.StatusCode)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read downloaded image: %w", err)
	}
	return data, nil
}

func isDirOutput(output string) bool {
	if output == "" {
		return true
	}
	if strings.HasSuffix(output, "/") || strings.HasSuffix(output, string(filepath.Separator)) {
		return true
	}
	info, err := os.Stat(output)
	return err == nil && info.IsDir()
}

func isExplicitFileOutput(output string) bool {
	if output == "" {
		return false
	}
	return !isDirOutput(output)
}

func resolveGenerateDests(output string, count int, ext string, overwrite bool, now time.Time) ([]string, error) {
	if count <= 0 {
		return nil, nil
	}
	if ext == "" {
		ext = ".jpg"
	}

	if output != "" && !isDirOutput(output) {
		if count > 1 {
			return nil, errors.New("--output must be a directory when multiple images are generated")
		}
		if !overwrite {
			if _, err := os.Stat(output); err == nil {
				return nil, fmt.Errorf("%s already exists (use --overwrite)", output)
			}
		}
		return []string{output}, nil
	}

	dir := output
	if dir == "" {
		dir = "."
	}
	stamp := now.Format("20060102-150405")
	dests := make([]string, count)
	for i := 0; i < count; i++ {
		if count == 1 {
			dests[i] = uniqueGenPath(dir, "gen-"+stamp, ext, overwrite)
		} else {
			dests[i] = uniqueGenPath(dir, fmt.Sprintf("gen-%s-%d", stamp, i+1), ext, overwrite)
		}
	}
	return dests, nil
}

func uniqueGenPath(dir, stem, ext string, overwrite bool) string {
	candidate := filepath.Join(dir, stem+ext)
	if overwrite {
		return candidate
	}
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	for n := 1; ; n++ {
		next := filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, n, ext))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
}
