package svc

import (
	"fmt"
	"path/filepath"
	"strings"

	sdkconfig "github.com/bizshuk/gosdk/v2/config"
	"github.com/bizshuk/img/model"
)

// ResolveRule 展開路徑、驗證所有欄位並把設定檔規則轉成 RuleSpec。
func ResolveRule(r model.Rule, d model.Defaults) (RuleSpec, error) {
	if strings.TrimSpace(r.Name) == "" {
		return RuleSpec{}, fmt.Errorf("rule name is required")
	}
	if strings.TrimSpace(r.SourceDir) == "" {
		return RuleSpec{}, fmt.Errorf("rule %q: source_dir is required", r.Name)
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
		return RuleSpec{}, fmt.Errorf("rule %q: min_bytes must be >= 0", r.Name)
	}
	if r.MinWidth < 0 || r.MinHeight < 0 {
		return RuleSpec{}, fmt.Errorf("rule %q: min_width/min_height must be >= 0", r.Name)
	}

	fromTypes := make([]Format, 0, len(r.FromTypes))
	for _, raw := range r.FromTypes {
		f, err := ParseFormat(raw)
		if err != nil {
			return RuleSpec{}, fmt.Errorf("rule %q: from_types: %w", r.Name, err)
		}
		if !f.Decodable() {
			return RuleSpec{}, fmt.Errorf("rule %q: from_types format %q is not decodable", r.Name, raw)
		}
		fromTypes = append(fromTypes, f)
	}

	toType, err := ParseTargetFormat(r.ToType)
	if err != nil {
		return RuleSpec{}, fmt.Errorf("rule %q: to_type: %w", r.Name, err)
	}

	modeName := strings.TrimSpace(r.Resize.Mode)
	if modeName == "" {
		modeName = d.ResizeMode
	}
	if modeName == "" {
		modeName = string(MODE_FIT)
	}
	mode, err := ParseMode(modeName)
	if err != nil {
		return RuleSpec{}, fmt.Errorf("rule %q: %w", r.Name, err)
	}

	resizeSpec := ResizeSpec{
		Width:   r.Resize.Width,
		Height:  r.Resize.Height,
		Scale:   r.Resize.Scale,
		Mode:    mode,
		Upscale: r.Resize.AllowUpscale,
	}
	if err := resizeSpec.Validate(); err != nil {
		return RuleSpec{}, fmt.Errorf("rule %q: %w", r.Name, err)
	}

	if r.FormatOptions.Quality < 0 || r.FormatOptions.Quality > 100 {
		return RuleSpec{}, fmt.Errorf("rule %q: quality must be between 0 and 100", r.Name)
	}
	quality := r.FormatOptions.Quality
	if quality == 0 {
		quality = d.Quality
	}
	if r.FormatOptions.Lossless && toType != FORMAT_WEBP && toType != FORMAT_HEIC && toType != FORMAT_AVIF && toType != FORMAT_TIFF {
		return RuleSpec{}, fmt.Errorf("rule %q: lossless is not supported for %s", r.Name, toType)
	}

	effort := r.FormatOptions.Effort
	if effort < 0 || effort > 9 {
		return RuleSpec{}, fmt.Errorf("rule %q: effort must be between 0 and 9", r.Name)
	}
	if effort == 0 && toType == FORMAT_WEBP {
		effort = d.WebpMethod
	}
	if effort > 6 && toType == FORMAT_WEBP {
		return RuleSpec{}, fmt.Errorf("rule %q: webp effort must be between 0 and 6", r.Name)
	}

	comp := 6
	compSet := false
	if r.FormatOptions.Compression != nil {
		if *r.FormatOptions.Compression < 0 || *r.FormatOptions.Compression > 9 {
			return RuleSpec{}, fmt.Errorf("rule %q: png compression must be between 0 and 9", r.Name)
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
		return RuleSpec{}, fmt.Errorf("rule %q: archive_dir %s cannot be inside recursive source_dir %s", r.Name, archiveDir, srcDir)
	}

	pattern := strings.TrimSpace(r.Pattern)
	if pattern == "" {
		pattern = "*"
	}

	return RuleSpec{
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
		Request: ConvertRequest{
			Target: toType,
			Resize: resizeSpec,
			Encode: EncodeOptions{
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
