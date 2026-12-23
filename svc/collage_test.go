package svc

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestParseArrangement(t *testing.T) {
	cols, rows, err := ParseArrangement(3, "grid")
	if err != nil || cols != 2 || rows != 2 {
		t.Fatalf("grid 3 = %dx%d err=%v, want 2x2", cols, rows, err)
	}
	cols, rows, err = ParseArrangement(2, "horizontal")
	if err != nil || cols != 2 || rows != 1 {
		t.Fatalf("horizontal = %dx%d err=%v", cols, rows, err)
	}
	cols, rows, err = ParseArrangement(5, "2x2")
	if err == nil {
		t.Fatal("2x2 should reject 5 images")
	}
	if _, _, err := ParseArrangement(1, "grid"); err == nil {
		t.Fatal("one image should be rejected")
	}
}

func TestLayoutRatioAndSquareCells(t *testing.T) {
	white := color.NRGBA{255, 255, 255, 255}
	layout, err := LayoutCollage(2, CollageSpec{
		Arrangement: "horizontal",
		Width:       200,
		Height:      100,
		Background:  white,
		Cell:        CELL_COVER,
	})
	if err != nil {
		t.Fatal(err)
	}
	if layout.CanvasW != 200 || layout.CanvasH != 100 || layout.CellW != 100 || layout.CellH != 100 || layout.Cols != 2 {
		t.Fatalf("unexpected layout: %+v", layout)
	}

	layout, err = LayoutCollage(4, CollageSpec{
		Arrangement: "grid",
		RatioW:      16,
		RatioH:      9,
		Width:       1600,
		Background:  white,
		Cell:        CELL_COVER,
	})
	if err != nil {
		t.Fatal(err)
	}
	if layout.CanvasW != 1600 || layout.CanvasH != 900 || layout.Cols != 2 || layout.Rows != 2 {
		t.Fatalf("unexpected ratio layout: %+v", layout)
	}

	_, err = LayoutCollage(2, CollageSpec{
		Width:      1600,
		Height:     1000,
		RatioW:     16,
		RatioH:     9,
		Background: white,
		Cell:       CELL_COVER,
	})
	if err == nil {
		t.Fatal("mismatched ratio should fail")
	}

	layout, err = LayoutCollage(2, CollageSpec{
		Arrangement: "horizontal",
		Width:       30,
		Height:      10,
		Gap:         10,
		Background:  white,
		Cell:        CELL_COVER,
	})
	if err != nil {
		t.Fatal(err)
	}
	if layout.CellW != 10 || layout.CellH != 10 || layout.CanvasW != 30 {
		t.Fatalf("unexpected gap layout: %+v", layout)
	}
}

func TestCollageHorizontalPixels(t *testing.T) {
	dir := t.TempDir()
	red := writeSolidPNG(t, dir, "red.png", 20, 20, color.NRGBA{255, 0, 0, 255})
	blue := writeSolidPNG(t, dir, "blue.png", 20, 20, color.NRGBA{0, 0, 255, 255})
	dest := filepath.Join(dir, "out.png")

	res, err := Collage(CollageRequest{
		Sources: []string{red, blue},
		Output:  dest,
		Spec: CollageSpec{
			Arrangement: "horizontal",
			Width:       40,
			Height:      20,
			Background:  color.NRGBA{255, 255, 255, 255},
			Cell:        CELL_COVER,
		},
		AutoRotate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 40 || res.Height != 20 || res.Columns != 2 || res.Rows != 1 {
		t.Fatalf("unexpected result: %+v", res)
	}
	img := decodePNG(t, dest)
	assertNear(t, img, 0, 10, color.NRGBA{255, 0, 0, 255})
	assertNear(t, img, 30, 10, color.NRGBA{0, 0, 255, 255})
}

func TestCollageGapAndEmptyCell(t *testing.T) {
	dir := t.TempDir()
	red := writeSolidPNG(t, dir, "red.png", 10, 10, color.NRGBA{255, 0, 0, 255})
	green := writeSolidPNG(t, dir, "green.png", 10, 10, color.NRGBA{0, 255, 0, 255})
	blue := writeSolidPNG(t, dir, "blue.png", 10, 10, color.NRGBA{0, 0, 255, 255})
	dest := filepath.Join(dir, "grid.png")

	_, err := Collage(CollageRequest{
		Sources: []string{red, green, blue},
		Output:  dest,
		Spec: CollageSpec{
			Arrangement: "2x2",
			Width:       20,
			Height:      20,
			Background:  color.NRGBA{255, 255, 255, 255},
			Cell:        CELL_COVER,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, dest)
	assertNear(t, img, 0, 0, color.NRGBA{255, 0, 0, 255})
	assertNear(t, img, 15, 0, color.NRGBA{0, 255, 0, 255})
	assertNear(t, img, 0, 15, color.NRGBA{0, 0, 255, 255})
	assertNear(t, img, 15, 15, color.NRGBA{255, 255, 255, 255})

	gapDest := filepath.Join(dir, "gap.png")
	_, err = Collage(CollageRequest{
		Sources: []string{red, blue},
		Output:  gapDest,
		Spec: CollageSpec{
			Arrangement: "horizontal",
			Width:       30,
			Height:      10,
			Gap:         10,
			Background:  color.NRGBA{255, 255, 255, 255},
			Cell:        CELL_COVER,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	gap := decodePNG(t, gapDest)
	assertNear(t, gap, 0, 5, color.NRGBA{255, 0, 0, 255})
	assertNear(t, gap, 15, 5, color.NRGBA{255, 255, 255, 255})
	assertNear(t, gap, 25, 5, color.NRGBA{0, 0, 255, 255})
}

func TestCollageFitLetterbox(t *testing.T) {
	dir := t.TempDir()
	red := writeSolidPNG(t, dir, "red.png", 10, 10, color.NRGBA{255, 0, 0, 255})
	blue := writeSolidPNG(t, dir, "blue.png", 10, 10, color.NRGBA{0, 0, 255, 255})
	dest := filepath.Join(dir, "fit.png")
	_, err := Collage(CollageRequest{
		Sources: []string{red, blue},
		Output:  dest,
		Spec: CollageSpec{
			Arrangement: "horizontal",
			Width:       80,
			Height:      20,
			Background:  color.NRGBA{255, 255, 255, 255},
			Cell:        CELL_FIT,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	img := decodePNG(t, dest)
	assertNear(t, img, 0, 10, color.NRGBA{255, 255, 255, 255})
	assertNear(t, img, 20, 10, color.NRGBA{255, 0, 0, 255})
}

func TestCollageRefusesExistingOutput(t *testing.T) {
	dir := t.TempDir()
	a := writeSolidPNG(t, dir, "a.png", 8, 8, color.NRGBA{1, 2, 3, 255})
	b := writeSolidPNG(t, dir, "b.png", 8, 8, color.NRGBA{4, 5, 6, 255})
	dest := filepath.Join(dir, "out.png")
	if err := os.WriteFile(dest, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Collage(CollageRequest{
		Sources: []string{a, b},
		Output:  dest,
		Spec: CollageSpec{
			Arrangement: "horizontal",
			Width:       16,
			Height:      8,
			Background:  color.NRGBA{255, 255, 255, 255},
			Cell:        CELL_COVER,
		},
	})
	if err == nil {
		t.Fatal("existing output should be rejected")
	}
}

func writeSolidPNG(t *testing.T, dir, name string, w, h int, c color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatal(err)
	}
	f.Close()
	return path
}

func decodePNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func assertNear(t *testing.T, img image.Image, x, y int, want color.NRGBA) {
	t.Helper()
	got := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	if absInt(int(got.R)-int(want.R)) > 2 || absInt(int(got.G)-int(want.G)) > 2 || absInt(int(got.B)-int(want.B)) > 2 {
		t.Errorf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
