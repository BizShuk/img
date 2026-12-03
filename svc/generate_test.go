package svc

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/image/tiff"
)

func encodeTestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, color.NRGBA{uint8(x % 256), uint8(y % 256), 200, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, m); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGenerateValidation(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "exists.jpg")
	if err := os.WriteFile(existing, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		req  GenerateRequest
	}{
		{"missing api key", GenerateRequest{Prompt: "cat"}},
		{"empty prompt", GenerateRequest{APIKey: "k", Prompt: "   "}},
		{"n too high", GenerateRequest{APIKey: "k", Prompt: "cat", N: 11}},
		{"too many attachments", GenerateRequest{APIKey: "k", Prompt: "cat", Attach: make([]string, 17)}},
		{"bad area", GenerateRequest{APIKey: "k", Prompt: "cat", Area: "8K"}},
		{"bad size", GenerateRequest{APIKey: "k", Prompt: "cat", Size: "1024"}},
		{"size zero dim", GenerateRequest{APIKey: "k", Prompt: "cat", Size: "0x100"}},
		{"size plus aspect ratio", GenerateRequest{APIKey: "k", Prompt: "cat", Size: "1024x1024", AspectRatio: "16:9"}},
		{"size plus explicit area", GenerateRequest{APIKey: "k", Prompt: "cat", Size: "1024x1024", Area: "2K", AreaExplicit: true}},
		{"bad aspect ratio range", GenerateRequest{APIKey: "k", Prompt: "cat", AspectRatio: "1:4"}},
		{"bad aspect ratio format", GenerateRequest{APIKey: "k", Prompt: "cat", AspectRatio: "wide"}},
		{"bad output format", GenerateRequest{APIKey: "k", Prompt: "cat", OutputFormat: "bmp"}},
		{"bad response format", GenerateRequest{APIKey: "k", Prompt: "cat", ResponseFormat: "base64"}},
		{"stream with b64_json", GenerateRequest{APIKey: "k", Prompt: "cat", Stream: true, ResponseFormat: "b64_json"}},
		{"disable prompt enhanced with attach", GenerateRequest{APIKey: "k", Prompt: "cat", Attach: []string{"a.png"}, DisablePromptEnhanced: true, Size: "1024x1024"}},
		{"disable prompt enhanced with auto size", GenerateRequest{APIKey: "k", Prompt: "cat", DisablePromptEnhanced: true}},
		{"n>1 with file output", GenerateRequest{APIKey: "k", Prompt: "cat", N: 2, Output: filepath.Join(dir, "out.jpg")}},
		{"existing file without overwrite", GenerateRequest{APIKey: "k", Prompt: "cat", Output: existing}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.req.Validate(); err == nil {
				t.Errorf("expected validation error for %s", tc.name)
			}
		})
	}
}

func TestGenerateTextToImageURL(t *testing.T) {
	pngBytes := encodeTestPNG(t, 24, 16)
	var gotAuth string
	var gotPath string
	var gotBody map[string]any

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			gotAuth = r.Header.Get("Authorization")
			gotPath = r.URL.Path
			if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
				t.Fatal(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":    "req-123",
				"output_format": "png",
				"data": []map[string]any{
					{
						"url":            srv.URL + "/dl/1.png",
						"size":           "24x16",
						"revised_prompt": "expanded cat prompt",
					},
				},
			})
		case "/dl/1.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outPath := filepath.Join(t.TempDir(), "cat.png")
	report, errs := Generate(context.Background(), GenerateRequest{
		APIKey:       "secret-key",
		BaseURL:      srv.URL,
		Prompt:       "an orange cat",
		OutputFormat: "png",
		Output:       outPath,
		HTTPClient:   srv.Client(),
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if gotAuth != "Bearer secret-key" {
		t.Errorf("Authorization = %q, want Bearer secret-key", gotAuth)
	}
	if gotPath != "/v1/images/generations" {
		t.Errorf("path = %q, want /v1/images/generations", gotPath)
	}
	if gotBody["model"] != DEFAULT_MINIMAX_MODEL || gotBody["aspect_ratio"] != "auto" || gotBody["area"] != "4K" {
		t.Errorf("unexpected payload defaults: %+v", gotBody)
	}
	if _, hasSize := gotBody["size"]; hasSize {
		t.Errorf("auto size should not emit explicit size field: %+v", gotBody)
	}
	if report.RequestID != "req-123" || len(report.Images) != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	img := report.Images[0]
	if img.Path != outPath || img.Width != 24 || img.Height != 16 || img.Format != FORMAT_PNG {
		t.Errorf("unexpected generated image metadata: %+v", img)
	}
	if img.RevisedPrompt != "expanded cat prompt" {
		t.Errorf("revised_prompt = %q, want expanded cat prompt", img.RevisedPrompt)
	}
}

func TestGenerateEditsWithMultipleAttachments(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "ref1.png")
	if err := os.WriteFile(pngPath, encodeTestPNG(t, 12, 12), 0o644); err != nil {
		t.Fatal(err)
	}

	// TIFF 應被自動轉為 PNG data URI。
	tifPath := filepath.Join(dir, "ref2.tif")
	var tifBuf bytes.Buffer
	m := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	if err := tiff.Encode(&tifBuf, m, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tifPath, tifBuf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	outBytes := encodeTestPNG(t, 32, 32)
	var gotPath string
	var gotBody minimaxImageRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"output_format": "png",
			"data": []map[string]any{
				{"b64_json": base64.StdEncoding.EncodeToString(outBytes)},
			},
		})
	}))
	defer srv.Close()

	outDir := filepath.Join(dir, "out")
	fixedNow := func() time.Time { return time.Date(2026, 12, 3, 21, 10, 0, 0, time.UTC) }

	report, errs := Generate(context.Background(), GenerateRequest{
		APIKey:         "secret-key",
		BaseURL:        srv.URL,
		Model:          "MiniMax-H3-Image-Highspeed",
		Prompt:         "blend image 1 and image 2",
		Attach:         []string{pngPath, tifPath, "https://example.com/ref3.jpg"},
		Size:           "1024x1024",
		OutputFormat:   "png",
		ResponseFormat: "b64_json",
		Output:         outDir + "/",
		HTTPClient:     srv.Client(),
		Now:            fixedNow,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if gotPath != "/v1/images/edits" {
		t.Errorf("path = %q, want /v1/images/edits", gotPath)
	}
	if gotBody.Size != "1024x1024" || gotBody.AspectRatio != "" || gotBody.Area != "" {
		t.Errorf("explicit size should omit aspect_ratio/area, got %+v", gotBody)
	}
	if len(gotBody.Images) != 3 {
		t.Fatalf("got %d attached images, want 3", len(gotBody.Images))
	}
	if !strings.HasPrefix(gotBody.Images[0].ImageURL, "data:image/png;base64,") {
		t.Errorf("attachment 0 should be png data URI, got %.40s", gotBody.Images[0].ImageURL)
	}
	if !strings.HasPrefix(gotBody.Images[1].ImageURL, "data:image/png;base64,") {
		t.Errorf("tiff attachment 1 should transcode to png data URI, got %.40s", gotBody.Images[1].ImageURL)
	}
	if gotBody.Images[2].ImageURL != "https://example.com/ref3.jpg" {
		t.Errorf("attachment 2 URL mismatch: %q", gotBody.Images[2].ImageURL)
	}
	if len(report.Images) != 1 || filepath.Base(report.Images[0].Path) != "gen-20261203-211000.png" {
		t.Errorf("unexpected output report: %+v", report)
	}
}

func TestGenerateStreamSSEAndPartialFailure(t *testing.T) {
	pngBytes := encodeTestPNG(t, 16, 16)
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "event: image_generation.partial_succeeded\n")
			fmt.Fprintf(w, "data: {\"type\":\"image_generation.partial_succeeded\",\"index\":1,\"url\":\"%s/img1.png\"}\n\n", srv.URL)
			fmt.Fprintf(w, "event: image_generation.partial_succeeded\n")
			fmt.Fprintf(w, "data: {\"type\":\"image_generation.partial_succeeded\",\"index\":2,\"error\":{\"code\":\"1027\",\"message\":\"safety\"}}\n\n")
			fmt.Fprintf(w, "event: image_generation.completed\n")
			fmt.Fprintf(w, "data: {\"type\":\"image_generation.completed\",\"request_id\":\"req-sse\",\"output_format\":\"png\",\"usage\":{\"generated_images\":1}}\n\n")
		case "/img1.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outDir := t.TempDir()
	report, errs := Generate(context.Background(), GenerateRequest{
		APIKey:       "k",
		BaseURL:      srv.URL,
		Prompt:       "two cats",
		N:            2,
		OutputFormat: "png",
		Stream:       true,
		Output:       outDir,
		HTTPClient:   srv.Client(),
	})
	if len(report.Images) != 1 {
		t.Fatalf("got %d saved images, want 1", len(report.Images))
	}
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "1027") {
		t.Fatalf("expected 1 safety error, got %v", errs)
	}
	if report.RequestID != "req-sse" {
		t.Errorf("request_id = %q, want req-sse", report.RequestID)
	}
}

func TestGenerateHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"1004","message":"not authorized"}}`))
	}))
	defer srv.Close()

	_, errs := Generate(context.Background(), GenerateRequest{
		APIKey:     "bad",
		BaseURL:    srv.URL,
		Prompt:     "cat",
		HTTPClient: srv.Client(),
	})
	if len(errs) == 0 || !strings.Contains(errs[0].Error(), "1004") {
		t.Fatalf("expected 1004 error, got %v", errs)
	}
}
