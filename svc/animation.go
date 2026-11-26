package svc

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"io"

	"github.com/cshum/vipsgen/v2/vips"
)

// DELAY_DEFAULT_MS 是畫格沒有指定顯示時間時採用的值。
const DELAY_DEFAULT_MS = 100

// GIF_MIN_DELAY_HUNDREDTHS 之下的延遲一律當成「未指定」。
const GIF_MIN_DELAY_HUNDREDTHS = 2

// Animation 是一組已合成為完整畫布的畫格。
type Animation struct {
	Frames []image.Image
	Delays []int // 每格顯示時間，毫秒
	Loops  int   // 0 表示無限循環
}

// Animatable 回報這個格式的動畫讀得出來：gif 與 webp。
func (f Format) Animatable() bool {
	return f == FORMAT_GIF || f == FORMAT_WEBP
}

// DecodeAnimation 解出所有畫格。
func DecodeAnimation(data []byte, f Format) (*Animation, error) {
	switch f {
	case FORMAT_WEBP:
		return decodeWebPAnimation(data)
	case FORMAT_GIF:
		return decodeGIFAnimation(data)
	default:
		return nil, fmt.Errorf("cannot read %s as an animation", f)
	}
}

// EncodeAnimation 寫出動畫。所有畫格必須同尺寸。
func EncodeAnimation(w io.Writer, a *Animation, f Format, opt EncodeOptions) error {
	if f != FORMAT_WEBP {
		return fmt.Errorf("%s cannot hold an animation", f)
	}
	if a == nil || len(a.Frames) == 0 {
		return fmt.Errorf("no frames to encode")
	}

	ensureVips()

	var stacked *vips.Image
	for i, frame := range a.Frames {
		b := frame.Bounds()
		fw, fh := b.Dx(), b.Dy()
		nrgba := image.NewNRGBA(image.Rect(0, 0, fw, fh))
		for y := 0; y < fh; y++ {
			for x := 0; x < fw; x++ {
				c := color.NRGBAModel.Convert(frame.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
				nrgba.SetNRGBA(x, y, c)
			}
		}
		vframe, err := vips.NewImageFromMemory(nrgba.Pix, fw, fh, 4)
		if err != nil {
			if stacked != nil {
				stacked.Close()
			}
			return err
		}
		if i == 0 {
			stacked = vframe
			continue
		}
		if err := stacked.Join(vframe, vips.DirectionVertical, nil); err != nil {
			vframe.Close()
			stacked.Close()
			return err
		}
		vframe.Close()
	}
	defer stacked.Close()

	pageH := a.Frames[0].Bounds().Dy()
	if err := stacked.SetPageHeight(pageH); err != nil {
		return err
	}
	if err := stacked.SetPages(len(a.Frames)); err != nil {
		return err
	}
	if len(a.Delays) == len(a.Frames) {
		if err := stacked.SetArrayInt("delay", a.Delays); err != nil {
			return err
		}
	}
	stacked.SetLoop(a.Loops)

	buf, err := vipsEncodeBuffer(stacked, FORMAT_WEBP, opt, vips.KeepNone)
	if err != nil {
		return err
	}
	_, err = w.Write(buf)
	return err
}

// Transform 對每一格套用同一個轉換，回傳新的 Animation。
func (a *Animation) Transform(fn func(image.Image) image.Image) *Animation {
	out := &Animation{
		Frames: make([]image.Image, len(a.Frames)),
		Delays: a.Delays,
		Loops:  a.Loops,
	}
	for i, frame := range a.Frames {
		out.Frames[i] = fn(frame)
	}
	return out
}

// Bounds 回傳第一格的範圍，代表整段動畫的畫布尺寸。
func (a *Animation) Bounds() image.Rectangle {
	if len(a.Frames) == 0 {
		return image.Rectangle{}
	}
	return a.Frames[0].Bounds()
}

func decodeWebPAnimation(data []byte) (*Animation, error) {
	ensureVips()
	img, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{N: -1, FailOn: vips.FailOnError})
	if err != nil {
		return nil, fmt.Errorf("decode webp animation: %w", err)
	}
	defer img.Close()

	pages := img.Pages()
	if pages <= 0 {
		pages = 1
	}
	pageH := img.PageHeight()
	if pageH <= 0 {
		pageH = img.Height()
	}
	w := img.Width()

	if img.Interpretation() != vips.InterpretationSrgb {
		if err := img.Colourspace(vips.InterpretationSrgb, nil); err != nil {
			return nil, fmt.Errorf("decode webp colorspace: %w", err)
		}
	}
	if img.BandFormat() != vips.BandFormatUchar {
		if err := img.Cast(vips.BandFormatUchar, nil); err != nil {
			return nil, fmt.Errorf("decode webp bandformat: %w", err)
		}
	}

	raw, err := img.WriteToMemory()
	if err != nil {
		return nil, fmt.Errorf("decode webp memory: %w", err)
	}
	bands := img.Bands()

	delays, _ := img.PageDelay()
	anim := &Animation{
		Frames: make([]image.Image, 0, pages),
		Delays: make([]int, pages),
		Loops:  img.Loop(),
	}

	frameStride := w * pageH * bands
	for p := 0; p < pages; p++ {
		frame := image.NewNRGBA(image.Rect(0, 0, w, pageH))
		base := p * frameStride
		for y := 0; y < pageH; y++ {
			for x := 0; x < w; x++ {
				off := base + (y*w+x)*bands
				if off+bands > len(raw) {
					continue
				}
				switch {
				case bands >= 4:
					frame.SetNRGBA(x, y, color.NRGBA{raw[off], raw[off+1], raw[off+2], raw[off+3]})
				case bands == 3:
					frame.SetNRGBA(x, y, color.NRGBA{raw[off], raw[off+1], raw[off+2], 255})
				}
			}
		}
		anim.Frames = append(anim.Frames, frame)
		if p < len(delays) && delays[p] > 0 {
			anim.Delays[p] = delays[p]
		} else {
			anim.Delays[p] = DELAY_DEFAULT_MS
		}
	}
	return anim, nil
}

// decodeGIFAnimation 依 disposal 規則把局部畫格疊成完整畫布。
func decodeGIFAnimation(data []byte) (*Animation, error) {
	g, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode gif animation: %w", err)
	}
	if len(g.Image) == 0 {
		return nil, fmt.Errorf("gif has no frames")
	}

	rect := image.Rect(0, 0, g.Config.Width, g.Config.Height)
	if rect.Empty() {
		for _, frame := range g.Image {
			rect = rect.Union(frame.Bounds())
		}
	}

	canvas := image.NewNRGBA(rect)
	anim := &Animation{Loops: g.LoopCount}

	for i, frame := range g.Image {
		disposal := byte(0)
		if i < len(g.Disposal) {
			disposal = g.Disposal[i]
		}

		var saved *image.NRGBA
		if disposal == gif.DisposalPrevious {
			saved = image.NewNRGBA(rect)
			copy(saved.Pix, canvas.Pix)
		}

		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)

		snapshot := image.NewNRGBA(rect)
		copy(snapshot.Pix, canvas.Pix)
		anim.Frames = append(anim.Frames, snapshot)
		anim.Delays = append(anim.Delays, gifDelayMillis(g.Delay, i))

		switch disposal {
		case gif.DisposalBackground:
			draw.Draw(canvas, frame.Bounds(), image.Transparent, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			copy(canvas.Pix, saved.Pix)
		}
	}
	return anim, nil
}

func gifDelayMillis(delays []int, i int) int {
	if i >= len(delays) || delays[i] < GIF_MIN_DELAY_HUNDREDTHS {
		return DELAY_DEFAULT_MS
	}
	return delays[i] * 10
}
