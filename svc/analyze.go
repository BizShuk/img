package svc

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"os"
	"path/filepath"
)

// Info 是 analyze 對單一檔案的完整報告。
type Info struct {
	Path        string `json:"path"`
	Format      Format `json:"format"`
	MIME        string `json:"mime"`
	Decodable   bool   `json:"decodable"`
	ExtFormat   Format `json:"ext_format,omitempty"`
	Mismatch    bool   `json:"mismatch"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	Pixels      int    `json:"pixels"`
	Ratio       string `json:"ratio"`
	ColorModel  string `json:"color_model"`
	BitDepth    int    `json:"bit_depth"`
	HasAlpha    bool   `json:"has_alpha"`
	Orientation int    `json:"orientation"`
	Frames      int    `json:"frames"`
	Progressive bool   `json:"progressive,omitempty"`
	Bytes       int64  `json:"bytes"`
}

// Inspect 讀取檔案並回報其影像屬性。格式一律以內容判定，
// 副檔名只用來標示 Mismatch。
func Inspect(path string) (Info, error) {
	stat, err := os.Stat(path)
	if err != nil {
		return Info{}, err
	}
	if stat.IsDir() {
		return Info{}, fmt.Errorf("%s is a directory", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return Info{}, err
	}

	cfg, name, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		if info, verr := vipsInspectBuffer(path, data, stat.Size()); verr == nil {
			return info, nil
		}
		if f := SniffUndecodable(data); f != "" {
			return undecodableInfo(path, f, stat.Size()), nil
		}
		return Info{}, fmt.Errorf("unrecognised image format (%w)", err)
	}

	format := Format(name)
	meta := parseHeader(format, data)

	info := Info{
		Path:        path,
		Format:      format,
		MIME:        format.MIME(),
		Decodable:   true,
		ExtFormat:   FormatFromExt(path),
		Width:       cfg.Width,
		Height:      cfg.Height,
		Pixels:      cfg.Width * cfg.Height,
		Ratio:       aspectRatio(cfg.Width, cfg.Height),
		ColorModel:  colorModelName(cfg.ColorModel),
		BitDepth:    meta.BitDepth,
		HasAlpha:    meta.HasAlpha,
		Orientation: meta.Orientation,
		Frames:      meta.Frames,
		Progressive: meta.Progressive,
		Bytes:       stat.Size(),
	}
	info.Mismatch = info.ExtFormat != "" && info.ExtFormat != format
	return info, nil
}

// undecodableInfo 組出一份「只知道格式」的報告（如無像素資料的 ftyp stub）。
func undecodableInfo(path string, f Format, size int64) Info {
	info := Info{
		Path:      path,
		Format:    f,
		MIME:      f.MIME(),
		Decodable: false,
		ExtFormat: FormatFromExt(path),
		Bytes:     size,
	}
	info.Mismatch = info.ExtFormat != "" && info.ExtFormat != f
	return info
}

// InspectAll 逐一檢視多個路徑，回傳成功的報告與失敗的錯誤。
// 單一檔案失敗不中斷其餘檔案。
func InspectAll(paths []string) ([]Info, []error) {
	infos := make([]Info, 0, len(paths))
	var errs []error
	for _, p := range paths {
		info, err := Inspect(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(p), err))
			continue
		}
		infos = append(infos, info)
	}
	return infos, errs
}

func colorModelName(m color.Model) string {
	switch m {
	case color.RGBAModel:
		return "RGBA"
	case color.RGBA64Model:
		return "RGBA64"
	case color.NRGBAModel:
		return "NRGBA"
	case color.NRGBA64Model:
		return "NRGBA64"
	case color.AlphaModel, color.Alpha16Model:
		return "Alpha"
	case color.GrayModel:
		return "Gray"
	case color.Gray16Model:
		return "Gray16"
	case color.CMYKModel:
		return "CMYK"
	case color.YCbCrModel:
		return "YCbCr"
	case color.NYCbCrAModel:
		return "NYCbCrA"
	}
	if _, ok := m.(color.Palette); ok {
		return "Palette"
	}
	return "unknown"
}

func aspectRatio(w, h int) string {
	if w <= 0 || h <= 0 {
		return ""
	}
	g := gcd(w, h)
	rw, rh := w/g, h/g
	if rw > 32 || rh > 32 {
		return fmt.Sprintf("%.2f:1", float64(w)/float64(h))
	}
	return fmt.Sprintf("%d:%d", rw, rh)
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
