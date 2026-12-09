package svc

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"sort"
)

const (
	// CONTENT_COLORS_DEFAULT 是未指定時回報的主色數量。
	CONTENT_COLORS_DEFAULT = 5
	// CONTENT_COLORS_MAX 是單次可要求的主色上限。
	CONTENT_COLORS_MAX = 12
	// CONTENT_SAMPLE_EDGE 是取樣格點的長邊上限。超過時以步進取樣，
	// 仍是解碼後的像素，不是檔頭。
	CONTENT_SAMPLE_EDGE = 64
)

// Rec. 709 相對亮度係數。brightness 是加權後的平均值，範圍 0 到 1。
const (
	lumaR = 0.2126
	lumaG = 0.7152
	lumaB = 0.0722
)

// ColorShare 是一個主色與其在取樣像素中的占比。
type ColorShare struct {
	Hex   string  `json:"hex"`
	R     int     `json:"r"`
	G     int     `json:"g"`
	B     int     `json:"b"`
	Share float64 `json:"share"`
}

// ContentReport 是 content 對單一檔案的解碼報告。
// 動畫只解第一格；完全透明的像素不計入亮度與主色。
type ContentReport struct {
	Path       string       `json:"path"`
	Format     Format       `json:"format"`
	Width      int          `json:"width"`
	Height     int          `json:"height"`
	Frames     int          `json:"frames"`
	Brightness float64      `json:"brightness"`
	Colors     []ColorShare `json:"colors"`
}

// Content 解碼影像並回報平均亮度與主色。colors 是要回報的主色數。
func Content(path string, colors int) (ContentReport, error) {
	if colors < 1 || colors > CONTENT_COLORS_MAX {
		return ContentReport{}, fmt.Errorf("colors must be between 1 and %d", CONTENT_COLORS_MAX)
	}

	stat, err := os.Stat(path)
	if err != nil {
		return ContentReport{}, err
	}
	if stat.IsDir() {
		return ContentReport{}, fmt.Errorf("%s is a directory", path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return ContentReport{}, err
	}

	img, format, err := Decode(data)
	if err != nil {
		return ContentReport{}, err
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	brightness, shares := measurePixels(img, colors)

	frames := parseHeader(format, data).Frames
	if frames <= 0 {
		frames = 1
	}

	return ContentReport{
		Path:       path,
		Format:     format,
		Width:      w,
		Height:     h,
		Frames:     frames,
		Brightness: brightness,
		Colors:     shares,
	}, nil
}

// ContentAll 逐一解碼多個路徑。單一檔案失敗不中斷其餘檔案。
func ContentAll(paths []string, colors int) ([]ContentReport, []error) {
	reports := make([]ContentReport, 0, len(paths))
	var errs []error
	for _, p := range paths {
		report, err := Content(p, colors)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(p), err))
			continue
		}
		reports = append(reports, report)
	}
	return reports, errs
}

// measurePixels 以格點取樣計算亮度與主色。透明像素的權重為 0。
func measurePixels(img image.Image, colors int) (float64, []ColorShare) {
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	step := sampleStep(w, h)

	var sumY, sumW float64
	buckets := map[uint16]*colorAcc{}

	for y := bounds.Min.Y; y < bounds.Max.Y; y += step {
		for x := bounds.Min.X; x < bounds.Max.X; x += step {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			if c.A == 0 {
				continue
			}
			weight := float64(c.A) / 255
			sumY += (lumaR*float64(c.R) + lumaG*float64(c.G) + lumaB*float64(c.B)) * weight
			sumW += weight

			key := uint16(c.R>>4)<<8 | uint16(c.G>>4)<<4 | uint16(c.B>>4)
			acc := buckets[key]
			if acc == nil {
				acc = &colorAcc{}
				buckets[key] = acc
			}
			acc.w += weight
			acc.r += float64(c.R) * weight
			acc.g += float64(c.G) * weight
			acc.b += float64(c.B) * weight
		}
	}

	if sumW == 0 {
		return 0, []ColorShare{}
	}

	list := make([]colorAcc, 0, len(buckets))
	for _, acc := range buckets {
		acc.hex = hexColor(acc.r/acc.w, acc.g/acc.w, acc.b/acc.w)
		list = append(list, *acc)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].w != list[j].w {
			return list[i].w > list[j].w
		}
		return list[i].hex < list[j].hex
	})
	if len(list) > colors {
		list = list[:colors]
	}

	shares := make([]ColorShare, 0, len(list))
	for _, acc := range list {
		r := channelByte(acc.r / acc.w)
		g := channelByte(acc.g / acc.w)
		b := channelByte(acc.b / acc.w)
		shares = append(shares, ColorShare{
			Hex:   acc.hex,
			R:     int(r),
			G:     int(g),
			B:     int(b),
			Share: round4(acc.w / sumW),
		})
	}
	return round4((sumY / sumW) / 255), shares
}

type colorAcc struct {
	w, r, g, b float64
	hex        string
}

func sampleStep(w, h int) int {
	long := w
	if h > long {
		long = h
	}
	if long <= CONTENT_SAMPLE_EDGE {
		return 1
	}
	step := long / CONTENT_SAMPLE_EDGE
	if step < 1 {
		return 1
	}
	return step
}

func channelByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func hexColor(r, g, b float64) string {
	return fmt.Sprintf("#%02x%02x%02x", channelByte(r), channelByte(g), channelByte(b))
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
