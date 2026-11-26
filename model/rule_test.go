package model

import (
	"path/filepath"
	"testing"

	"github.com/bizshuk/img/svc"
)

func boolPtr(b bool) *bool { return &b }

func TestRuleResolveAndConvertDefaults(t *testing.T) {
	r := Rule{
		Name:      "heic-4k",
		SourceDir: "~/Pictures",
		FromTypes: []string{"heic", "jpg"},
		ToType:    "webp",
		Resize: ResizeRule{
			Width: 3840,
		},
	}

	spec, err := r.ResolveAndConvert(Defaults{Quality: 82, WebpMethod: 4, ResizeMode: "fit"})
	if err != nil {
		t.Fatalf("ResolveAndConvert: %v", err)
	}

	if spec.Pattern != "*" {
		t.Errorf("pattern = %q, want *", spec.Pattern)
	}
	if !spec.RetainOriginal {
		t.Error("retain_original should default to true")
	}
	if !spec.Request.AutoRotate || !spec.Request.PreserveExif {
		t.Error("auto_rotate and preserve_exif should default to true")
	}
	if spec.Request.Encode.Quality != 82 || spec.Request.Encode.Method != 4 {
		t.Errorf("encode defaults = %+v", spec.Request.Encode)
	}
	if spec.Request.Target != svc.FORMAT_WEBP {
		t.Errorf("target = %q, want webp", spec.Request.Target)
	}
}

func TestRuleValidationRejectsInvalidConfigs(t *testing.T) {
	defaults := Defaults{Quality: 82, WebpMethod: 4, ResizeMode: "fit"}
	dir := t.TempDir()

	cases := []struct {
		name string
		rule Rule
	}{
		{"missing name", Rule{SourceDir: dir, ToType: "webp"}},
		{"missing source_dir", Rule{Name: "r", ToType: "webp"}},
		{"unsupported target gif", Rule{Name: "r", SourceDir: dir, ToType: "gif"}},
		{"negative min_bytes", Rule{Name: "r", SourceDir: dir, ToType: "webp", MinBytes: -1}},
		{"lossless jpeg", Rule{Name: "r", SourceDir: dir, ToType: "jpg", FormatOptions: FormatRule{Lossless: true}}},
		{"webp effort > 6", Rule{Name: "r", SourceDir: dir, ToType: "webp", FormatOptions: FormatRule{Effort: 8}}},
		{"recursive archive inside source", Rule{
			Name: "r", SourceDir: dir, Recursive: true, ToType: "webp",
			ArchiveDir: filepath.Join(dir, "archive"), RetainOriginal: boolPtr(false),
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.rule.ResolveAndConvert(defaults); err == nil {
				t.Errorf("expected error for %s", tc.name)
			}
		})
	}
}
