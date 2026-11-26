package model

import (
	"fmt"
	"path/filepath"
	"strings"

	sdkconfig "github.com/bizshuk/gosdk/config"
	"github.com/bizshuk/img/svc"
)

// Rule 定義 settings.json 中單一自動轉檔規則。
type Rule struct {
	Name           string     `mapstructure:"name" json:"name"`
	Enabled        *bool      `mapstructure:"enabled" json:"enabled"`
	SourceDir      string     `mapstructure:"source_dir" json:"source_dir"`
	Pattern        string     `mapstructure:"pattern" json:"pattern"`
	Recursive      bool       `mapstructure:"recursive" json:"recursive"`
	FromTypes      []string   `mapstructure:"from_types" json:"from_types"`
	MinBytes       int64      `mapstructure:"min_bytes" json:"min_bytes"`
	MinWidth       int        `mapstructure:"min_width" json:"min_width"`
	MinHeight      int        `mapstructure:"min_height" json:"min_height"`
	ToType         string     `mapstructure:"to_type" json:"to_type"`
	OutputDir      string     `mapstructure:"output_dir" json:"output_dir"`
	Resize         ResizeRule `mapstructure:"resize" json:"resize"`
	FormatOptions  FormatRule `mapstructure:"format_options" json:"format_options"`
	RetainOriginal *bool      `mapstructure:"retain_original" json:"retain_original"`
	ArchiveDir     string     `mapstructure:"archive_dir" json:"archive_dir"`
	Overwrite      bool       `mapstructure:"overwrite" json:"overwrite"`
}

// ResizeRule 描述規則內的目標尺寸設定。
type ResizeRule struct {
	Width        int     `mapstructure:"width" json:"width"`
	Height       int     `mapstructure:"height" json:"height"`
	Scale        float64 `mapstructure:"scale" json:"scale"`
	Mode         string  `mapstructure:"mode" json:"mode"`
	AllowUpscale bool    `mapstructure:"allow_upscale" json:"allow_upscale"`
}

// FormatRule 描述輸出編碼參數與中繼資料行為。
type FormatRule struct {
	Quality       int   `mapstructure:"quality" json:"quality"`
	Lossless      bool  `mapstructure:"lossless" json:"lossless"`
	Effort        int   `mapstructure:"effort" json:"effort"`
	Compression   *int  `mapstructure:"compression" json:"compression"`
	StripMetadata bool  `mapstructure:"strip_metadata" json:"strip_metadata"`
	AutoRotate    *bool `mapstructure:"auto_rotate" json:"auto_rotate"`
	FirstFrame    bool  `mapstructure:"first_frame" json:"first_frame"`
}

// Defaults 為規則補齊的全域設定預設值。
type Defaults struct {
	Quality    int
	WebpMethod int
	ResizeMode string
}

// IsEnabled 回報規則是否啟用（未設定時預設為 true）。
func (r Rule) IsEnabled() bool {
	if r.Enabled == nil {
		return true
	}
	return *r.Enabled
}

// ResolveAndConvert 展開路徑、驗證所有欄位並轉成 svc.RuleSpec。
func (r Rule) ResolveAndConvert(d Defaults) (svc.RuleSpec, error) {
	if strings.TrimSpace(r.Name) == "" {
		return svc.RuleSpec{}, fmt.Errorf("rule name is required")
	}
	if strings.TrimSpace(r.SourceDir) == "" {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: source_dir is required", r.Name)
	}
	srcDir := filepath.Clean(sdkconfig.ExpandHome(strings.TrimSpace(r.SourceDir)))

	outDir := strings.TrimSpace(r.OutputDir)
	if outDir != "" {
		outDir = filepath.Clean(sdkconfig.ExpandHome(outDir))
	}
	archiveDir := strings.TrimSpace(r.ArchiveDir)
	if archiveDir != "" {
		archiveDir = filepath.Clean(sdkconfig.ExpandHome(archiveDir))
	}

	if r.MinBytes < 0 {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: min_bytes must be >= 0", r.Name)
	}
	if r.MinWidth < 0 || r.MinHeight < 0 {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: min_width/min_height must be >= 0", r.Name)
	}

	fromTypes := make([]svc.Format, 0, len(r.FromTypes))
	for _, raw := range r.FromTypes {
		f, err := svc.ParseFormat(raw)
		if err != nil {
			return svc.RuleSpec{}, fmt.Errorf("rule %q: from_types: %w", r.Name, err)
		}
		if !f.Decodable() {
			return svc.RuleSpec{}, fmt.Errorf("rule %q: from_types format %q is not decodable", r.Name, raw)
		}
		fromTypes = append(fromTypes, f)
	}

	toType, err := svc.ParseTargetFormat(r.ToType)
	if err != nil {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: to_type: %w", r.Name, err)
	}

	modeName := strings.TrimSpace(r.Resize.Mode)
	if modeName == "" {
		modeName = d.ResizeMode
	}
	if modeName == "" {
		modeName = string(svc.MODE_FIT)
	}
	mode, err := svc.ParseMode(modeName)
	if err != nil {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: %w", r.Name, err)
	}

	resizeSpec := svc.ResizeSpec{
		Width:   r.Resize.Width,
		Height:  r.Resize.Height,
		Scale:   r.Resize.Scale,
		Mode:    mode,
		Upscale: r.Resize.AllowUpscale,
	}
	if err := resizeSpec.Validate(); err != nil {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: %w", r.Name, err)
	}

	if r.FormatOptions.Quality < 0 || r.FormatOptions.Quality > 100 {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: quality must be between 0 and 100", r.Name)
	}
	quality := r.FormatOptions.Quality
	if quality == 0 {
		quality = d.Quality
	}
	if r.FormatOptions.Lossless && toType != svc.FORMAT_WEBP && toType != svc.FORMAT_HEIC && toType != svc.FORMAT_AVIF && toType != svc.FORMAT_TIFF {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: lossless is not supported for %s", r.Name, toType)
	}

	effort := r.FormatOptions.Effort
	if effort < 0 || effort > 9 {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: effort must be between 0 and 9", r.Name)
	}
	if effort == 0 && toType == svc.FORMAT_WEBP {
		effort = d.WebpMethod
	}
	if effort > 6 && toType == svc.FORMAT_WEBP {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: webp effort must be between 0 and 6", r.Name)
	}

	comp := 6
	compSet := false
	if r.FormatOptions.Compression != nil {
		if *r.FormatOptions.Compression < 0 || *r.FormatOptions.Compression > 9 {
			return svc.RuleSpec{}, fmt.Errorf("rule %q: png compression must be between 0 and 9", r.Name)
		}
		comp = *r.FormatOptions.Compression
		compSet = true
	}

	autoRotate := true
	if r.FormatOptions.AutoRotate != nil {
		autoRotate = *r.FormatOptions.AutoRotate
	}

	retainOriginal := true
	if r.RetainOriginal != nil {
		retainOriginal = *r.RetainOriginal
	}

	if archiveDir != "" && r.Recursive && isWithinDir(archiveDir, srcDir) {
		return svc.RuleSpec{}, fmt.Errorf("rule %q: archive_dir %s cannot be inside recursive source_dir %s", r.Name, archiveDir, srcDir)
	}

	pattern := strings.TrimSpace(r.Pattern)
	if pattern == "" {
		pattern = "*"
	}

	return svc.RuleSpec{
		Name:           r.Name,
		SourceDir:      srcDir,
		Pattern:        pattern,
		Recursive:      r.Recursive,
		FromTypes:      fromTypes,
		MinBytes:       r.MinBytes,
		MinWidth:       r.MinWidth,
		MinHeight:      r.MinHeight,
		OutputDir:      outDir,
		RetainOriginal: retainOriginal,
		ArchiveDir:     archiveDir,
		Request: svc.ConvertRequest{
			Target: toType,
			Resize: resizeSpec,
			Encode: svc.EncodeOptions{
				Quality:        quality,
				Lossless:       r.FormatOptions.Lossless,
				Method:         effort,
				Compression:    comp,
				CompressionSet: compSet,
			},
			AutoRotate:   autoRotate,
			PreserveExif: !r.FormatOptions.StripMetadata,
			FirstFrame:   r.FormatOptions.FirstFrame,
			Overwrite:    r.Overwrite,
		},
	}, nil
}

func isWithinDir(target, root string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != "..")
}
