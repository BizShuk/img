package svc

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
)

// Format 是本工具認得的影像格式。
type Format string

const (
	FORMAT_JPEG Format = "jpeg"
	FORMAT_PNG  Format = "png"
	FORMAT_WEBP Format = "webp"
	FORMAT_GIF  Format = "gif"
	FORMAT_TIFF Format = "tiff"
	FORMAT_HEIC Format = "heic"
	FORMAT_AVIF Format = "avif"
	FORMAT_SVG  Format = "svg"
)

// FormatMaxDim 記錄各輸出格式的最大單邊像素上限 (0 表示無容器硬上限)。
const (
	WEBP_MAX_DIM = 16383
	JPEG_MAX_DIM = 65535
)

// EncodableFormats 是 convert / run 的合法目標格式。
var EncodableFormats = []Format{
	FORMAT_JPEG,
	FORMAT_PNG,
	FORMAT_WEBP,
	FORMAT_HEIC,
	FORMAT_AVIF,
	FORMAT_TIFF,
}

// DecodableFormats 是能讀進來的格式。svg 只當來源，光柵化後再編碼。
var DecodableFormats = []Format{
	FORMAT_JPEG,
	FORMAT_PNG,
	FORMAT_WEBP,
	FORMAT_GIF,
	FORMAT_TIFF,
	FORMAT_HEIC,
	FORMAT_AVIF,
	FORMAT_SVG,
}

// formatNames 是使用者輸入與格式的對應。副檔名與格式名共用同一張表。
var formatNames = map[string]Format{
	"jpg":  FORMAT_JPEG,
	"jpeg": FORMAT_JPEG,
	"png":  FORMAT_PNG,
	"webp": FORMAT_WEBP,
	"gif":  FORMAT_GIF,
	"tif":  FORMAT_TIFF,
	"tiff": FORMAT_TIFF,
	"heic": FORMAT_HEIC,
	"heif": FORMAT_HEIC,
	"avif": FORMAT_AVIF,
	"svg":  FORMAT_SVG,
}

// ParseFormat 把格式名或副檔名正規化成 Format。
func ParseFormat(s string) (Format, error) {
	key := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(s), "."))
	if f, ok := formatNames[key]; ok {
		return f, nil
	}
	return "", fmt.Errorf("unrecognised format %q", s)
}

// ParseTargetFormat 解析 convert / rule 的目標格式，只接受能寫出來的格式。
func ParseTargetFormat(s string) (Format, error) {
	f, err := ParseFormat(s)
	if err != nil || !f.Encodable() {
		return "", fmt.Errorf("unsupported target format %q (want one of jpg, png, webp, heic, avif, tiff)", s)
	}
	return f, nil
}

// Encodable 回報這個格式能不能作為轉換輸出。
func (f Format) Encodable() bool {
	switch f {
	case FORMAT_JPEG, FORMAT_PNG, FORMAT_WEBP, FORMAT_HEIC, FORMAT_AVIF, FORMAT_TIFF:
		return true
	default:
		return false
	}
}

// Decodable 回報這個格式能不能讀進來。
func (f Format) Decodable() bool {
	switch f {
	case FORMAT_JPEG, FORMAT_PNG, FORMAT_WEBP, FORMAT_GIF, FORMAT_TIFF, FORMAT_HEIC, FORMAT_AVIF, FORMAT_SVG:
		return true
	default:
		return false
	}
}

// ValidateDimensions 檢查輸出尺寸是否落在目標格式允許的像素範圍內。
func (f Format) ValidateDimensions(w, h int) error {
	if w <= 0 || h <= 0 {
		return fmt.Errorf("invalid image dimensions %dx%d", w, h)
	}
	switch f {
	case FORMAT_WEBP:
		if w > WEBP_MAX_DIM || h > WEBP_MAX_DIM {
			return fmt.Errorf("webp dimensions %dx%d exceed %dpx limit", w, h, WEBP_MAX_DIM)
		}
	case FORMAT_JPEG:
		if w > JPEG_MAX_DIM || h > JPEG_MAX_DIM {
			return fmt.Errorf("jpeg dimensions %dx%d exceed %dpx limit", w, h, JPEG_MAX_DIM)
		}
	}
	return nil
}

// Ext 回傳該格式的慣用副檔名（含點）。
func (f Format) Ext() string {
	switch f {
	case FORMAT_JPEG:
		return ".jpg"
	case FORMAT_TIFF:
		return ".tif"
	case "":
		return ""
	default:
		return "." + string(f)
	}
}

// MIME 回傳該格式的 media type。
func (f Format) MIME() string {
	switch f {
	case FORMAT_JPEG:
		return "image/jpeg"
	case FORMAT_PNG:
		return "image/png"
	case FORMAT_WEBP:
		return "image/webp"
	case FORMAT_GIF:
		return "image/gif"
	case FORMAT_TIFF:
		return "image/tiff"
	case FORMAT_HEIC:
		return "image/heic"
	case FORMAT_AVIF:
		return "image/avif"
	case FORMAT_SVG:
		return "image/svg+xml"
	default:
		return "application/octet-stream"
	}
}

// FormatFromExt 由副檔名猜測格式，只用於偵測「副檔名與實際內容不符」，
// 絕不用於決定如何解碼。無法辨識時回傳空字串。
func FormatFromExt(path string) Format {
	f, err := ParseFormat(filepath.Ext(path))
	if err != nil {
		return ""
	}
	return f
}

// heicBrands 與 avifBrands 是 ISO BMFF 的品牌識別碼。同一個容器可以宣告
// 多個相容品牌，因此 major brand 與相容清單都要比對。
var (
	heicBrands = map[string]bool{
		"heic": true, "heix": true, "heim": true, "heis": true,
		"hevc": true, "hevx": true, "mif1": true, "msf1": true,
	}
	avifBrands = map[string]bool{"avif": true, "avis": true}
)

// SniffUndecodable 從 ISO BMFF ftyp box 區分 HEIC 與 AVIF。
func SniffUndecodable(data []byte) Format {
	if len(data) < 16 || !bytes.Equal(data[4:8], []byte("ftyp")) {
		return ""
	}

	size := int(data[0])<<24 | int(data[1])<<16 | int(data[2])<<8 | int(data[3])
	if size < 16 || size > len(data) {
		size = len(data)
	}

	brands := []string{string(data[8:12])}
	for i := 16; i+4 <= size; i += 4 {
		brands = append(brands, string(data[i:i+4]))
	}

	for _, b := range brands {
		if avifBrands[b] {
			return FORMAT_AVIF
		}
	}
	for _, b := range brands {
		if heicBrands[b] {
			return FORMAT_HEIC
		}
	}
	return ""
}
