package model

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
