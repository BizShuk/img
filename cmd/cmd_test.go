package cmd

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizshuk/img/config"
	"github.com/bizshuk/img/svc"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// TestMain 只放設定預設值，不呼叫 config.Default —— 那會在使用者的
// ~/.config/img/ 落下檔案，測試不該有這種副作用。
func TestMain(m *testing.M) {
	viper.SetDefault(config.KEY_QUALITY, 82)
	viper.SetDefault(config.KEY_WEBP_METHOD, 4)
	viper.SetDefault(config.KEY_RESIZE_MODE, "fit")
	os.Exit(m.Run())
}

// run 從根命令執行一個子命令，回傳 stdout 內容。cobra 的子命令一律經由
// 根命令解析，旗標又綁在套件層變數上，因此每次執行前先把旗標歸零，
// 否則前一個測試設過的值會滲進來。
func run(t *testing.T, sub *cobra.Command, args ...string) (string, error) {
	t.Helper()
	out, _, err := runWithIO(t, sub, nil, args...)
	return out, err
}

func runWithInput(t *testing.T, sub *cobra.Command, input string, args ...string) (string, string, error) {
	t.Helper()
	return runWithIO(t, sub, strings.NewReader(input), args...)
}

func runWithIO(t *testing.T, sub *cobra.Command, in *strings.Reader, args ...string) (string, string, error) {
	t.Helper()
	for _, c := range []*cobra.Command{AnalyzeCmd, ContentCmd, ConvertCmd, CropCmd, CollageCmd, RunCmd, GenerateCmd, RewriteCmd} {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			if sv, ok := f.Value.(pflag.SliceValue); ok {
				_ = sv.Replace(nil)
			} else {
				_ = f.Value.Set(f.DefValue)
			}
			f.Changed = false
		})
	}

	var out, errOut bytes.Buffer
	if in != nil {
		RootCmd.SetIn(in)
		defer RootCmd.SetIn(os.Stdin)
	}
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&errOut)
	RootCmd.SetArgs(append([]string{sub.Name()}, args...))
	err := RootCmd.Execute()
	return out.String(), errOut.String(), err
}

func seedPNG(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			m.Set(x, y, color.NRGBA{uint8(x % 256), uint8(y % 256), 128, 255})
		}
	}

	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, m); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAnalyzeJSONIsMachineReadable(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 64, 48)

	out, err := run(t, AnalyzeCmd, src, "--json")
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	var infos []svc.Info
	if err := json.Unmarshal([]byte(out), &infos); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if len(infos) != 1 {
		t.Fatalf("got %d entries, want 1", len(infos))
	}
	if infos[0].Width != 64 || infos[0].Height != 48 || infos[0].Format != svc.FORMAT_PNG {
		t.Errorf("unexpected info: %+v", infos[0])
	}
}

func TestAnalyzeTableListsEveryFile(t *testing.T) {
	dir := t.TempDir()
	a := seedPNG(t, dir, "a.png", 10, 10)
	b := seedPNG(t, dir, "b.png", 20, 20)

	out, err := run(t, AnalyzeCmd, a, b)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if strings.Count(out, "format    png") != 2 {
		t.Errorf("expected two entries, got:\n%s", out)
	}
}

func TestAnalyzeFailsWhenNothingCouldBeRead(t *testing.T) {
	if _, err := run(t, AnalyzeCmd, filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Error("analyze should fail when no file could be inspected")
	}
}

func TestConvertWritesIntoADirectory(t *testing.T) {
	dir := t.TempDir()
	seedPNG(t, dir, "a.png", 64, 48)
	seedPNG(t, dir, "b.png", 64, 48)
	out := filepath.Join(dir, "converted")

	if _, err := run(t, ConvertCmd, dir, "-f", "webp", "-o", out, "-w", "32"); err != nil {
		t.Fatalf("convert: %v", err)
	}

	for _, name := range []string{"a.webp", "b.webp"} {
		info, err := svc.Inspect(filepath.Join(out, name))
		if err != nil {
			t.Fatalf("inspect %s: %v", name, err)
		}
		if info.Width != 32 || info.Format != svc.FORMAT_WEBP {
			t.Errorf("%s = %dx%d %s, want 32 wide webp", name, info.Width, info.Height, info.Format)
		}
	}
}

func TestContentJSONReportsBrightness(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 8, 8)

	out, err := run(t, ContentCmd, src, "--json", "--colors", "3")
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	var reports []svc.ContentReport
	if err := json.Unmarshal([]byte(out), &reports); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if len(reports) != 1 || reports[0].Width != 8 || len(reports[0].Colors) == 0 {
		t.Fatalf("unexpected report: %+v", reports)
	}
	if reports[0].Brightness <= 0 || reports[0].Brightness > 1 {
		t.Errorf("brightness %v is outside 0-1", reports[0].Brightness)
	}
}

func TestAnalyzeDoesNotReportPixelContent(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 8, 8)

	out, err := run(t, AnalyzeCmd, src, "--json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "brightness") || strings.Contains(out, "\"colors\"") {
		t.Fatalf("analyze should stay header-only:\n%s", out)
	}
}

func TestConvertRejectsQualityForPNG(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 16, 16)
	dest := filepath.Join(dir, "out.png")

	_, err := run(t, ConvertCmd, src, "-f", "png", "-q", "80", "-o", dest)
	if err == nil || !strings.Contains(err.Error(), "--quality does not apply to png") {
		t.Fatalf("expected png quality rejection, got %v", err)
	}
	if _, statErr := os.Stat(dest); !os.IsNotExist(statErr) {
		t.Fatal("png convert with -q should not write an output")
	}

	if _, err := run(t, ConvertCmd, src, "-f", "png", "-o", dest); err != nil {
		t.Fatalf("png convert without -q should still run: %v", err)
	}
}

func TestConvertRejectsInvalidFlagCombinations(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 16, 16)

	cases := []struct {
		name string
		args []string
	}{
		{"unknown format", []string{src, "-f", "gif"}},
		{"lossless outside webp", []string{src, "-f", "jpg", "--lossless"}},
		{"scale with width", []string{src, "-f", "png", "--scale", "0.5", "-w", "10"}},
		{"cover without both sides", []string{src, "-f", "png", "--mode", "cover", "-w", "10"}},
		{"unknown mode", []string{src, "-f", "png", "--mode", "squish"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := run(t, ConvertCmd, tc.args...); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestConvertFallsBackToConfiguredQuality(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 64, 48)

	viper.Set(config.KEY_QUALITY, 10)
	defer viper.Set(config.KEY_QUALITY, 82)

	if _, err := run(t, ConvertCmd, src, "-f", "jpg", "-o", filepath.Join(dir, "low.jpg")); err != nil {
		t.Fatalf("convert: %v", err)
	}
	if _, err := run(t, ConvertCmd, src, "-f", "jpg", "-q", "95", "-o", filepath.Join(dir, "high.jpg")); err != nil {
		t.Fatalf("convert: %v", err)
	}

	low, err := os.Stat(filepath.Join(dir, "low.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	high, err := os.Stat(filepath.Join(dir, "high.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	if low.Size() >= high.Size() {
		t.Errorf("quality 10 produced %d bytes, quality 95 produced %d; the configured default was ignored", low.Size(), high.Size())
	}
}

// analyze 對解不開的格式仍要講出格式名，而不是整批失敗。
func TestAnalyzeNamesUndecodableFormats(t *testing.T) {
	dir := t.TempDir()
	heic := filepath.Join(dir, "photo.heic")
	// 只有 ftyp box 的 ISO BMFF 檔頭：足以辨識，不足以解碼。
	if err := os.WriteFile(heic, []byte("\x00\x00\x00\x14ftypheic\x00\x00\x00\x00mif1"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, AnalyzeCmd, heic, "--json")
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}

	var infos []svc.Info
	if err := json.Unmarshal([]byte(out), &infos); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out)
	}
	if len(infos) != 1 || infos[0].Format != svc.FORMAT_HEIC || infos[0].Decodable {
		t.Fatalf("unexpected info: %+v", infos)
	}

	table, err := run(t, AnalyzeCmd, heic)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	if !strings.Contains(table, "format    heic") || !strings.Contains(table, "note") {
		t.Errorf("table output should name the format and explain the gap:\n%s", table)
	}
}

// convert 的 -f 只收能寫出來的格式；gif 只能當來源。
func TestConvertRejectsNonEncodableTargets(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 16, 16)

	for _, target := range []string{"gif", "bmp"} {
		t.Run(target, func(t *testing.T) {
			if _, err := run(t, ConvertCmd, src, "-f", target); err == nil {
				t.Errorf("-f %s should be rejected", target)
			}
		})
	}
}

// --strip-exif 是發佈前清掉 GPS 與相機資訊的開關，預設保留。
func TestConvertStripExifFlag(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 32, 32)

	kept := filepath.Join(dir, "kept.jpg")
	if _, err := run(t, ConvertCmd, src, "-f", "jpg", "-o", kept); err != nil {
		t.Fatalf("convert: %v", err)
	}
	stripped := filepath.Join(dir, "stripped.jpg")
	if _, err := run(t, ConvertCmd, src, "-f", "jpg", "--strip-exif", "-o", stripped); err != nil {
		t.Fatalf("convert: %v", err)
	}

	// 來源是沒有 EXIF 的 PNG，兩邊都不該憑空生出中繼資料。
	for _, path := range []string{kept, stripped} {
		info, err := svc.Inspect(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Orientation != svc.ORIENTATION_NONE {
			t.Errorf("%s gained an orientation tag out of nowhere", filepath.Base(path))
		}
	}
}

// 動畫轉檔的張數要出現在輸出裡，使用者才看得出有沒有掉幀。
func TestConvertReportsFrameCounts(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "anim.gif")
	if err := os.WriteFile(src, seedAnimatedGIF(t), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, ConvertCmd, src, "-f", "webp", "-o", filepath.Join(dir, "out.webp"))
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if !strings.Contains(out, "3/3 frames") {
		t.Errorf("output should report the frame count:\n%s", out)
	}

	flat := filepath.Join(dir, "flat.webp")
	out, err = run(t, ConvertCmd, src, "-f", "webp", "--first-frame", "-o", flat)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	if !strings.Contains(out, "1/3 frames") {
		t.Errorf("--first-frame should report 1/3:\n%s", out)
	}

	info, err := svc.Inspect(flat)
	if err != nil {
		t.Fatal(err)
	}
	if info.Frames != 1 {
		t.Errorf("--first-frame output has %d frames, want 1", info.Frames)
	}
}

// seedAnimatedGIF 造一段三格、含局部畫格的 GIF。
func seedAnimatedGIF(t *testing.T) []byte {
	t.Helper()
	palette := color.Palette{
		color.NRGBA{0, 0, 0, 0},
		color.NRGBA{0, 0, 255, 255},
		color.NRGBA{255, 0, 0, 255},
	}
	fill := func(r image.Rectangle, idx uint8) *image.Paletted {
		p := image.NewPaletted(r, palette)
		for i := range p.Pix {
			p.Pix[i] = idx
		}
		return p
	}

	g := &gif.GIF{
		Image:    []*image.Paletted{fill(image.Rect(0, 0, 8, 4), 1), fill(image.Rect(0, 0, 2, 2), 2), fill(image.Rect(4, 0, 6, 2), 2)},
		Delay:    []int{10, 10, 10},
		Disposal: []byte{gif.DisposalNone, gif.DisposalNone, gif.DisposalNone},
		Config:   image.Config{ColorModel: palette, Width: 8, Height: 4},
	}

	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, g); err != nil {
		t.Fatalf("encode gif: %v", err)
	}
	return buf.Bytes()
}

func TestCropRequiresWidthAndHeight(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 64, 48)

	if _, err := run(t, CropCmd, src, "-w", "10"); err == nil {
		t.Error("crop should fail when --height is missing")
	}
	if _, err := run(t, CropCmd, src, "-H", "10"); err == nil {
		t.Error("crop should fail when --width is missing")
	}
}

func TestCropWritesRegionAndJSON(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 64, 48)
	dest := filepath.Join(dir, "cropped.webp")

	out, err := run(t, CropCmd, src, "--x", "10", "--y", "8", "-w", "32", "-H", "24", "-o", dest, "--json")
	if err != nil {
		t.Fatalf("crop: %v", err)
	}

	var results []svc.Result
	if err := json.Unmarshal([]byte(out), &results); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if len(results) != 1 {
		t.Fatalf("got %d results, want 1", len(results))
	}
	if results[0].Width != 32 || results[0].Height != 24 || results[0].Format != svc.FORMAT_WEBP {
		t.Errorf("unexpected crop result: %+v", results[0])
	}
}

func TestCollageWritesGridJSON(t *testing.T) {
	dir := t.TempDir()
	a := seedPNG(t, dir, "a.png", 16, 16)
	b := seedPNG(t, dir, "b.png", 16, 16)
	dest := filepath.Join(dir, "out.png")

	if _, err := run(t, CollageCmd, a); err == nil {
		t.Fatal("collage should reject a single image")
	}

	out, err := run(t, CollageCmd, a, b, "--arrangement", "horizontal", "-w", "32", "-H", "16", "-o", dest, "--json")
	if err != nil {
		t.Fatalf("collage: %v", err)
	}
	var res svc.CollageResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out)
	}
	if res.Width != 32 || res.Height != 16 || res.Columns != 2 || res.Rows != 1 || res.Format != svc.FORMAT_PNG {
		t.Fatalf("unexpected collage result: %+v", res)
	}
}

func TestCropInPlaceRequiresOverwrite(t *testing.T) {
	dir := t.TempDir()
	src := seedPNG(t, dir, "a.png", 64, 48)

	if _, err := run(t, CropCmd, src, "-w", "16", "-H", "16"); err == nil {
		t.Error("in-place crop without --overwrite should fail")
	}
	if _, err := run(t, CropCmd, src, "-w", "16", "-H", "16", "--overwrite"); err != nil {
		t.Fatalf("in-place crop with --overwrite failed: %v", err)
	}

	info, err := svc.Inspect(src)
	if err != nil {
		t.Fatal(err)
	}
	if info.Width != 16 || info.Height != 16 {
		t.Errorf("in-place cropped dimensions = %dx%d, want 16x16", info.Width, info.Height)
	}
}
