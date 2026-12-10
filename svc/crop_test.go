package svc

import (
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCropSpecValidate(t *testing.T) {
	if err := (CropSpec{}).Validate(); err != nil {
		t.Fatalf("empty CropSpec should be valid: %v", err)
	}
	if err := (CropSpec{X: 10, Y: 20, Width: 30, Height: 40}).Validate(); err != nil {
		t.Fatalf("positive CropSpec should be valid: %v", err)
	}

	cases := []CropSpec{
		{X: -1, Y: 0, Width: 10, Height: 10},
		{X: 0, Y: -1, Width: 10, Height: 10},
		{X: 0, Y: 0, Width: 0, Height: 10},
		{X: 0, Y: 0, Width: 10, Height: 0},
		{X: 10, Y: 10, Width: 0, Height: 0},
	}
	for _, c := range cases {
		if err := c.Validate(); err == nil {
			t.Errorf("expected error for invalid CropSpec %+v", c)
		}
	}
}

func TestCropExactRegionAndPixels(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "quad.png")

	// 40x40 image: top-left red, top-right green, bottom-left blue, bottom-right yellow.
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	for y := 0; y < 40; y++ {
		for x := 0; x < 40; x++ {
			var c color.NRGBA
			switch {
			case x < 20 && y < 20:
				c = color.NRGBA{255, 0, 0, 255}
			case x >= 20 && y < 20:
				c = color.NRGBA{0, 255, 0, 255}
			case x < 20 && y >= 20:
				c = color.NRGBA{0, 0, 255, 255}
			default:
				c = color.NRGBA{255, 255, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	// Crop bottom-right quadrant (20,20)+16x12 and infer webp from -o extension.
	dest := filepath.Join(dir, "out.webp")
	results, errs := Convert([]string{src}, ConvertRequest{
		Crop:   CropSpec{X: 20, Y: 20, Width: 16, Height: 12},
		Encode: EncodeOptions{Lossless: true},
		Output: dest,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	r := results[0]
	if r.Format != FORMAT_WEBP || r.Width != 16 || r.Height != 12 {
		t.Fatalf("unexpected result: %+v", r)
	}

	// Also crop to PNG to verify exact pixel color of the bottom-right yellow quadrant.
	pngDest := filepath.Join(dir, "out.png")
	_, errs = Convert([]string{src}, ConvertRequest{
		Crop:   CropSpec{X: 20, Y: 20, Width: 16, Height: 12},
		Output: pngDest,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected png crop errors: %v", errs)
	}
	pf, err := os.Open(pngDest)
	if err != nil {
		t.Fatal(err)
	}
	defer pf.Close()
	decoded, err := png.Decode(pf)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != 16 || decoded.Bounds().Dy() != 12 {
		t.Fatalf("decoded bounds = %v, want 16x12", decoded.Bounds())
	}
	got := color.NRGBAModel.Convert(decoded.At(0, 0)).(color.NRGBA)
	if got.R != 255 || got.G != 255 || got.B != 0 {
		t.Errorf("cropped pixel (0,0) = %+v, want yellow (255,255,0)", got)
	}
}

func TestCropOutOfBoundsFails(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "small.png")
	img := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	dest := filepath.Join(dir, "out.png")
	_, errs := Convert([]string{src}, ConvertRequest{
		Crop:   CropSpec{X: 10, Y: 10, Width: 15, Height: 10},
		Output: dest,
	})
	if len(errs) == 0 || !strings.Contains(errs[0].Error(), "exceeds image dimensions") {
		t.Fatalf("expected bounds error, got: %v", errs)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Errorf("dest file %s should not exist after failed crop", dest)
	}
}

func TestCropAnimatedGIFToWebP(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "anim.gif")

	pal := color.Palette{color.Black, color.White}
	g := &gif.GIF{
		Image: []*image.Paletted{
			image.NewPaletted(image.Rect(0, 0, 32, 32), pal),
			image.NewPaletted(image.Rect(0, 0, 32, 32), pal),
		},
		Delay: []int{10, 10},
	}
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := gif.EncodeAll(f, g); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()

	dest := filepath.Join(dir, "anim.webp")
	results, errs := Convert([]string{src}, ConvertRequest{
		Target: FORMAT_WEBP,
		Crop:   CropSpec{X: 4, Y: 4, Width: 16, Height: 12},
		Output: dest,
	})
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Width != 16 || results[0].Height != 12 || results[0].Frames != 2 {
		t.Errorf("unexpected animated crop result: %+v", results[0])
	}
}
