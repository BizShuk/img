package svc

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func writePNG(t *testing.T, dir, name string, img image.Image) string {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestContentSolidRed(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			m.SetNRGBA(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	path := writePNG(t, t.TempDir(), "red.png", m)

	report, err := Content(path, CONTENT_COLORS_DEFAULT)
	if err != nil {
		t.Fatal(err)
	}
	if report.Brightness != 0.2126 {
		t.Errorf("brightness = %v, want 0.2126", report.Brightness)
	}
	if len(report.Colors) != 1 || report.Colors[0].Hex != "#ff0000" || report.Colors[0].Share != 1 {
		t.Errorf("colors = %+v, want a single #ff0000", report.Colors)
	}
	if report.Width != 8 || report.Height != 8 || report.Frames != 1 || report.Format != FORMAT_PNG {
		t.Errorf("unexpected report: %+v", report)
	}
}

func TestContentSkipsTransparentPixels(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	m.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 255})
	m.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, A: 0})
	path := writePNG(t, t.TempDir(), "alpha.png", m)

	report, err := Content(path, 5)
	if err != nil {
		t.Fatal(err)
	}
	if report.Brightness != 0.2126 {
		t.Errorf("brightness = %v, want the opaque red only", report.Brightness)
	}
	if len(report.Colors) != 1 || report.Colors[0].Hex != "#ff0000" {
		t.Errorf("colors = %+v, want only #ff0000", report.Colors)
	}
}

func TestContentEmptyWhenFullyTransparent(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	path := writePNG(t, t.TempDir(), "clear.png", m)

	report, err := Content(path, 5)
	if err != nil {
		t.Fatal(err)
	}
	if report.Brightness != 0 || len(report.Colors) != 0 {
		t.Errorf("fully transparent image should have no color signal: %+v", report)
	}
}

func TestContentSplitsBlackAndWhite(t *testing.T) {
	m := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := 0; y < 2; y++ {
		m.SetNRGBA(0, y, color.NRGBA{A: 255})
		m.SetNRGBA(1, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}
	path := writePNG(t, t.TempDir(), "split.png", m)

	report, err := Content(path, 5)
	if err != nil {
		t.Fatal(err)
	}
	if report.Brightness != 0.5 {
		t.Errorf("brightness = %v, want 0.5", report.Brightness)
	}
	if len(report.Colors) != 2 || report.Colors[0].Share != 0.5 || report.Colors[1].Share != 0.5 {
		t.Fatalf("colors = %+v, want two equal shares", report.Colors)
	}
	if report.Colors[0].Hex != "#000000" || report.Colors[1].Hex != "#ffffff" {
		t.Errorf("tie should sort by hex, got %s then %s", report.Colors[0].Hex, report.Colors[1].Hex)
	}
}

func TestContentRejectsBadColorCount(t *testing.T) {
	path := writePNG(t, t.TempDir(), "a.png", image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	if _, err := Content(path, 0); err == nil {
		t.Fatal("expected an error for colors=0")
	}
}
