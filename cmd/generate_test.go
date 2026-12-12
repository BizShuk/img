package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/bizshuk/img/svc"
)

func TestGenerateCommandJSONAndInferredFormat(t *testing.T) {
	dir := t.TempDir()
	pngData, err := os.ReadFile(seedPNG(t, dir, "seed.png", 20, 12))
	if err != nil {
		t.Fatal(err)
	}

	var gotPath string
	var gotReq map[string]any
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/generations":
			gotPath = r.URL.Path
			if err := json.NewDecoder(r.Body).Decode(&gotReq); err != nil {
				t.Fatal(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":    "cmd-req-1",
				"output_format": "png",
				"data": []map[string]any{
					{"url": srv.URL + "/out.png"},
				},
			})
		case "/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outFile := filepath.Join(dir, "generated.png")
	out, err := run(t, GenerateCmd,
		"--prompt", "a sunset cat",
		"--base-url", srv.URL,
		"--api-key", "test-key",
		"-o", outFile,
		"--json",
	)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if gotPath != "/v1/images/generations" {
		t.Errorf("path = %q, want /v1/images/generations", gotPath)
	}
	if gotReq["output_format"] != "png" {
		t.Errorf("output_format = %v, want png inferred from -o", gotReq["output_format"])
	}
	if gotReq["model"] != svc.DEFAULT_MINIMAX_MODEL || gotReq["area"] != "1K" || gotReq["aspect_ratio"] != "auto" {
		t.Errorf("unexpected defaults: %+v", gotReq)
	}

	var report svc.GenerateReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, out)
	}
	if len(report.Images) != 1 || report.Images[0].Path != outFile {
		t.Errorf("unexpected report: %+v", report)
	}
}

func TestGenerateCommandMultipleAttach(t *testing.T) {
	dir := t.TempDir()
	a := seedPNG(t, dir, "a.png", 16, 16)
	b := seedPNG(t, dir, "b.png", 16, 16)
	pngData, err := os.ReadFile(a)
	if err != nil {
		t.Fatal(err)
	}

	var gotPath string
	var gotImages int
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/images/edits":
			gotPath = r.URL.Path
			var body struct {
				Images []map[string]string `json:"images"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			gotImages = len(body.Images)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"output_format": "png",
				"data": []map[string]any{
					{"url": srv.URL + "/edited.png"},
				},
			})
		case "/edited.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outFile := filepath.Join(dir, "edited.png")
	_, err = run(t, GenerateCmd,
		"--prompt", "combine",
		"--attach", a,
		"--attach", b,
		"--base-url", srv.URL,
		"--api-key", "test-key",
		"-o", outFile,
	)
	if err != nil {
		t.Fatalf("generate edit: %v", err)
	}
	if gotPath != "/v1/images/edits" || gotImages != 2 {
		t.Errorf("path=%q images=%d, want /v1/images/edits with 2 images", gotPath, gotImages)
	}
}

func TestGenerateCommandRejectsConflictingFlags(t *testing.T) {
	if _, err := run(t, GenerateCmd, "--prompt", "x", "--api-key", "k", "--size", "1024x1024", "--area", "2K"); err == nil {
		t.Error("expected error when combining --size with --area")
	}
}

func TestGenerateCommandRewriteFlow(t *testing.T) {
	dir := t.TempDir()
	pngData, err := os.ReadFile(seedPNG(t, dir, "seed.png", 20, 12))
	if err != nil {
		t.Fatal(err)
	}

	var gotChatReq map[string]any
	var gotImageReq map[string]any
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/chat/completions":
			if err := json.NewDecoder(r.Body).Decode(&gotChatReq); err != nil {
				t.Fatal(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":    "cmd-chat-1",
				"model": "MiniMax-M2.7",
				"choices": []map[string]any{
					{
						"message": map[string]any{
							"content": `{"expanded_caption":"Rain-slicked Taipei street cafe at dawn.","aspect_ratio":"16:9"}`,
						},
					},
				},
			})
		case "/v1/images/generations":
			if err := json.NewDecoder(r.Body).Decode(&gotImageReq); err != nil {
				t.Fatal(err)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":    "cmd-img-1",
				"output_format": "png",
				"data":          []map[string]any{{"url": srv.URL + "/out.png"}},
			})
		case "/out.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	outFile := filepath.Join(dir, "rewritten.png")
	out, err := run(t, GenerateCmd,
		"--prompt", "清晨台北咖啡店",
		"--rewrite",
		"--chat-effort", "high",
		"--base-url", srv.URL,
		"--api-key", "test-key",
		"-o", outFile,
		"--json",
	)
	if err != nil {
		t.Fatalf("generate --rewrite: %v", err)
	}
	if gotChatReq["model"] != svc.DEFAULT_MINIMAX_CHAT_MODEL || gotChatReq["reasoning_effort"] != "high" || gotChatReq["reasoning_split"] != true {
		t.Errorf("unexpected chat request: %+v", gotChatReq)
	}
	if gotImageReq["area"] != "1K" || gotImageReq["aspect_ratio"] != "16:9" || gotImageReq["disable_prompt_enhanced"] != true {
		t.Errorf("unexpected image request: %+v", gotImageReq)
	}

	var report svc.GenerateReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("invalid json output: %v\n%s", err, out)
	}
	if report.Rewrite == nil || report.Rewrite.ExpandedCaption != "Rain-slicked Taipei street cafe at dawn." {
		t.Errorf("unexpected report.Rewrite: %+v", report.Rewrite)
	}
}
