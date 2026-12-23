package svc

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"

	_ "golang.org/x/image/tiff"
	_ "image/gif"
)

// QUALITY_DEFAULT 在呼叫端沒給品質時使用。
const QUALITY_DEFAULT = 75

// WEBP_METHOD_DEFAULT 是 WebP / HEIC 的預設壓縮努力值。
const WEBP_METHOD_DEFAULT = 4

// EncodeOptions 是輸出端的編碼參數。
type EncodeOptions struct {
	Quality        int
	Lossless       bool
	Method         int
	Compression    int
	CompressionSet bool
}

// DetectFormat 只讀檔頭判斷格式。
func DetectFormat(data []byte) (Format, error) {
	_, name, err := image.DecodeConfig(bytes.NewReader(data))
	if err == nil {
		return Format(name), nil
	}
	if f, verr := vipsDetectFormat(data); verr == nil {
		return f, nil
	}
	if f := SniffUndecodable(data); f != "" {
		return f, fmt.Errorf("%s is recognised but cannot be decoded", f)
	}
	return "", fmt.Errorf("decode failed: %w", err)
}

// Decode 解出影像本體（支援 jpeg/png/webp/gif/tiff/heic/avif/svg）。
func Decode(data []byte) (image.Image, Format, error) {
	img, name, err := image.Decode(bytes.NewReader(data))
	if err == nil {
		return img, Format(name), nil
	}
	vimg, vf, verr := vipsDecodeRawImage(data)
	if verr == nil {
		return vimg, vf, nil
	}
	if f := SniffUndecodable(data); f != "" {
		return nil, f, fmt.Errorf("%s decode failed: %w", f, verr)
	}
	return nil, "", fmt.Errorf("decode failed: %w", err)
}

// Encode 依目標格式寫出影像（委派給 libvips）。
func Encode(w io.Writer, img image.Image, f Format, opt EncodeOptions) error {
	if !f.Encodable() {
		return fmt.Errorf("unsupported target format %q", f)
	}
	buf, err := vipsEncodeRawImage(img, f, opt)
	if err != nil {
		return err
	}
	_, err = w.Write(buf)
	return err
}

// FlattenAlpha 把影像疊在指定底色上。已經不透明的影像原樣回傳。
func FlattenAlpha(src image.Image, bg color.Color) image.Image {
	if opaque, ok := src.(interface{ Opaque() bool }); ok && opaque.Opaque() {
		return src
	}
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	return dst
}
