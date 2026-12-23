package svc

import (
	"fmt"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cshum/vipsgen/v2/vips"
)

const (
	// COLLAGE_LONG_EDGE 是未指定畫布尺寸時, 較長邊的預設像素.
	COLLAGE_LONG_EDGE = 1920
	// COLLAGE_MAX_IMAGES 是單次拼貼的來源與格子上限.
	COLLAGE_MAX_IMAGES = 64
)

// CellFit 決定每張來源如何放進格子.
type CellFit string

const (
	CELL_COVER CellFit = "cover"
	CELL_FIT   CellFit = "fit"
)

// CollageSpec 是拼貼的版面參數.
type CollageSpec struct {
	Arrangement string
	RatioW      int
	RatioH      int
	Width       int
	Height      int
	Gap         int
	Margin      int
	Background  color.NRGBA
	Cell        CellFit
}

// CollageLayout 是算完的格子與畫布.
type CollageLayout struct {
	Cols    int
	Rows    int
	CanvasW int
	CanvasH int
	CellW   int
	CellH   int
	Gap     int
	Margin  int
}

// CollageRequest 是一次 collage 執行的完整參數.
type CollageRequest struct {
	Spec       CollageSpec
	Sources    []string
	Target     Format
	Encode     EncodeOptions
	AutoRotate bool
	Overwrite  bool
	Output     string
}

// CollageResult 是拼貼輸出, 供 CLI 呈現與測試斷言.
type CollageResult struct {
	Sources []string `json:"sources"`
	Dest    string   `json:"dest"`
	Format  Format   `json:"format"`
	Width   int      `json:"width"`
	Height  int      `json:"height"`
	Bytes   int64    `json:"bytes"`
	Columns int      `json:"columns"`
	Rows    int      `json:"rows"`
	Cell    string   `json:"cell"`
}

// ParseCellFit 解析格子填法. 空字串為 cover.
func ParseCellFit(s string) (CellFit, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", string(CELL_COVER):
		return CELL_COVER, nil
	case string(CELL_FIT):
		return CELL_FIT, nil
	default:
		return "", fmt.Errorf("unsupported cell fit %q (want cover or fit)", s)
	}
}

// ParseRatio 解析畫布長寬比 W:H. 空字串表示不指定.
func ParseRatio(s string) (int, int, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "auto" {
		return 0, 0, nil
	}
	parts := strings.Split(s, ":")
	if len(parts) != 2 {
		return 0, 0, fmt.Errorf("invalid ratio %q (want W:H such as 16:9)", s)
	}
	w, errW := strconv.Atoi(strings.TrimSpace(parts[0]))
	h, errH := strconv.Atoi(strings.TrimSpace(parts[1]))
	if errW != nil || errH != nil || w < 1 || h < 1 {
		return 0, 0, fmt.Errorf("invalid ratio %q (want positive integers W:H)", s)
	}
	if w > 100 || h > 100 {
		return 0, 0, fmt.Errorf("invalid ratio %q (each side must be <= 100)", s)
	}
	return w, h, nil
}

// ParseBackground 解析 #RGB, #RRGGBB 或 #RRGGBBAA. 空字串為白色. 必須不透明.
func ParseBackground(s string) (color.NRGBA, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, nil
	}
	if !strings.HasPrefix(s, "#") {
		return color.NRGBA{}, fmt.Errorf("invalid background %q (want #RGB, #RRGGBB or #RRGGBBAA)", s)
	}
	hex := s[1:]
	var r, g, b, a uint8
	a = 255
	switch len(hex) {
	case 3:
		vals, err := parseHexPairs(doubleNibbles(hex))
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("invalid background %q", s)
		}
		r, g, b = vals[0], vals[1], vals[2]
	case 6:
		vals, err := parseHexPairs(hex)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("invalid background %q", s)
		}
		r, g, b = vals[0], vals[1], vals[2]
	case 8:
		vals, err := parseHexPairs(hex)
		if err != nil {
			return color.NRGBA{}, fmt.Errorf("invalid background %q", s)
		}
		r, g, b, a = vals[0], vals[1], vals[2], vals[3]
	default:
		return color.NRGBA{}, fmt.Errorf("invalid background %q (want #RGB, #RRGGBB or #RRGGBBAA)", s)
	}
	if a != 255 {
		return color.NRGBA{}, fmt.Errorf("background must be opaque (got #%s)", hex)
	}
	return color.NRGBA{R: r, G: g, B: b, A: a}, nil
}

func doubleNibbles(hex string) string {
	var b strings.Builder
	for _, c := range hex {
		b.WriteRune(c)
		b.WriteRune(c)
	}
	return b.String()
}

func parseHexPairs(hex string) ([]uint8, error) {
	if len(hex)%2 != 0 {
		return nil, fmt.Errorf("odd hex length")
	}
	out := make([]uint8, len(hex)/2)
	for i := 0; i < len(out); i++ {
		v, err := strconv.ParseUint(hex[i*2:i*2+2], 16, 8)
		if err != nil {
			return nil, err
		}
		out[i] = uint8(v)
	}
	return out, nil
}

// ParseArrangement 決定欄與列. 空字串為 grid.
// CxR (例如 3x2) 是欄數 x 列數, 由左至右, 再由上至下.
func ParseArrangement(n int, spec string) (int, int, error) {
	if n < 2 {
		return 0, 0, fmt.Errorf("collage needs at least 2 images (got %d)", n)
	}
	if n > COLLAGE_MAX_IMAGES {
		return 0, 0, fmt.Errorf("collage accepts at most %d images (got %d)", COLLAGE_MAX_IMAGES, n)
	}
	spec = strings.ToLower(strings.TrimSpace(spec))
	if spec == "" {
		spec = "grid"
	}

	var cols, rows int
	switch spec {
	case "grid":
		cols = int(math.Ceil(math.Sqrt(float64(n))))
		rows = int(math.Ceil(float64(n) / float64(cols)))
	case "horizontal":
		cols, rows = n, 1
	case "vertical":
		cols, rows = 1, n
	default:
		parts := strings.Split(spec, "x")
		if len(parts) != 2 {
			return 0, 0, fmt.Errorf("unsupported arrangement %q (want grid, horizontal, vertical, or CxR such as 3x2)", spec)
		}
		var errC, errR error
		cols, errC = strconv.Atoi(parts[0])
		rows, errR = strconv.Atoi(parts[1])
		if errC != nil || errR != nil {
			return 0, 0, fmt.Errorf("unsupported arrangement %q (want grid, horizontal, vertical, or CxR such as 3x2)", spec)
		}
	}
	if cols < 1 || rows < 1 {
		return 0, 0, fmt.Errorf("arrangement columns and rows must be >= 1 (got %dx%d)", cols, rows)
	}
	if cols > COLLAGE_MAX_IMAGES || rows > COLLAGE_MAX_IMAGES || cols*rows > COLLAGE_MAX_IMAGES {
		return 0, 0, fmt.Errorf("arrangement %dx%d exceeds %d cells", cols, rows, COLLAGE_MAX_IMAGES)
	}
	if cols*rows < n {
		return 0, 0, fmt.Errorf("arrangement %dx%d holds %d images, got %d", cols, rows, cols*rows, n)
	}
	return cols, rows, nil
}

// LayoutCollage 依來源張數與版面參數算出畫布與格子尺寸.
func LayoutCollage(n int, spec CollageSpec) (CollageLayout, error) {
	if spec.Gap < 0 || spec.Margin < 0 {
		return CollageLayout{}, fmt.Errorf("gap and margin must be >= 0 (got gap %d, margin %d)", spec.Gap, spec.Margin)
	}
	if spec.Width < 0 || spec.Height < 0 {
		return CollageLayout{}, fmt.Errorf("canvas width and height must be >= 0 (got %dx%d)", spec.Width, spec.Height)
	}
	cols, rows, err := ParseArrangement(n, spec.Arrangement)
	if err != nil {
		return CollageLayout{}, err
	}
	if _, err := ParseCellFit(string(spec.Cell)); err != nil {
		return CollageLayout{}, err
	}

	width, height := spec.Width, spec.Height
	rw, rh := spec.RatioW, spec.RatioH
	if (rw == 0) != (rh == 0) {
		return CollageLayout{}, fmt.Errorf("ratio width and height must both be set")
	}
	if rw > 0 && width > 0 && height > 0 && !ratiosClose(width, height, rw, rh) {
		return CollageLayout{}, fmt.Errorf("canvas %dx%d does not match ratio %d:%d", width, height, rw, rh)
	}

	squareFromWidth := false
	squareFromHeight := false
	switch {
	case width > 0 && height > 0:
	case width > 0 && rw > 0:
		height = scaleByRatio(width, rh, rw)
	case height > 0 && rw > 0:
		width = scaleByRatio(height, rw, rh)
	case width > 0:
		squareFromWidth = true
	case height > 0:
		squareFromHeight = true
	case rw > 0:
		if rw >= rh {
			width = COLLAGE_LONG_EDGE
			height = scaleByRatio(width, rh, rw)
		} else {
			height = COLLAGE_LONG_EDGE
			width = scaleByRatio(height, rw, rh)
		}
	default:
		width = COLLAGE_LONG_EDGE
		squareFromWidth = true
	}

	var cellW, cellH int
	switch {
	case squareFromWidth:
		cellW, height, err = squareCells(width, cols, rows, spec.Gap, spec.Margin)
		cellH = cellW
	case squareFromHeight:
		cellH, width, err = squareCells(height, rows, cols, spec.Gap, spec.Margin)
		cellW = cellH
	default:
		cellW, cellH, err = cellsForCanvas(width, height, cols, rows, spec.Gap, spec.Margin)
	}
	if err != nil {
		return CollageLayout{}, err
	}
	if width < 1 || height < 1 {
		return CollageLayout{}, fmt.Errorf("canvas is too small for the arrangement")
	}

	return CollageLayout{
		Cols:    cols,
		Rows:    rows,
		CanvasW: width,
		CanvasH: height,
		CellW:   cellW,
		CellH:   cellH,
		Gap:     spec.Gap,
		Margin:  spec.Margin,
	}, nil
}

// squareCells 依 primary 邊算出正方形格子. 回傳 (格子邊長, 另一邊的畫布長度).
func squareCells(edge, primary, secondary, gap, margin int) (cell, cross int, err error) {
	avail := edge - 2*margin - gap*(primary-1)
	if primary > 0 {
		cell = avail / primary
	}
	if cell < 1 {
		return 0, 0, fmt.Errorf("canvas is too small for the arrangement")
	}
	cross = secondary*cell + gap*(secondary-1) + 2*margin
	return cell, cross, nil
}

func cellsForCanvas(width, height, cols, rows, gap, margin int) (int, int, error) {
	availW := width - 2*margin - gap*(cols-1)
	availH := height - 2*margin - gap*(rows-1)
	cellW, cellH := 0, 0
	if cols > 0 {
		cellW = availW / cols
	}
	if rows > 0 {
		cellH = availH / rows
	}
	if cellW < 1 || cellH < 1 {
		return 0, 0, fmt.Errorf("canvas %dx%d is too small for %dx%d with gap %d and margin %d", width, height, cols, rows, gap, margin)
	}
	return cellW, cellH, nil
}

func scaleByRatio(base, num, den int) int {
	if base <= 0 || num <= 0 || den <= 0 {
		return 0
	}
	v := int(math.Round(float64(base) * float64(num) / float64(den)))
	if v < 1 {
		return 1
	}
	return v
}

func ratiosClose(w, h, rw, rh int) bool {
	expect := scaleByRatio(w, rh, rw)
	d := expect - h
	if d < 0 {
		d = -d
	}
	return d <= 1
}

// Collage 把多張影像排成一張圖並原子寫入 Output.
func Collage(req CollageRequest) (CollageResult, error) {
	if strings.TrimSpace(req.Output) == "" {
		return CollageResult{}, fmt.Errorf("output path is required")
	}
	if st, err := os.Stat(req.Output); err == nil && st.IsDir() {
		return CollageResult{}, fmt.Errorf("output must be a file, got directory %s", req.Output)
	}
	if !req.Overwrite {
		if _, err := os.Stat(req.Output); err == nil {
			return CollageResult{}, fmt.Errorf("%s already exists (use --overwrite)", req.Output)
		}
	}
	if err := rejectOutputAmongSources(req.Output, req.Sources); err != nil {
		return CollageResult{}, err
	}

	target := req.Target
	if target == "" {
		var err error
		target, err = ParseTargetFormat(filepath.Ext(req.Output))
		if err != nil {
			return CollageResult{}, fmt.Errorf("specify -f or an output file with an image extension")
		}
	}
	if !target.Encodable() {
		return CollageResult{}, fmt.Errorf("unsupported target format %q", target)
	}

	layout, err := LayoutCollage(len(req.Sources), req.Spec)
	if err != nil {
		return CollageResult{}, err
	}
	if err := target.ValidateDimensions(layout.CanvasW, layout.CanvasH); err != nil {
		return CollageResult{}, err
	}

	bg, err := ParseBackground(formatNRGBA(req.Spec.Background))
	if err != nil {
		return CollageResult{}, err
	}
	cell, err := ParseCellFit(string(req.Spec.Cell))
	if err != nil {
		return CollageResult{}, err
	}
	req.Spec.Cell = cell
	bgPx := []float64{float64(bg.R), float64(bg.G), float64(bg.B)}

	ensureVips()
	tiles, err := buildCollageTiles(req.Sources, layout, req.Spec.Cell, req.AutoRotate, bgPx)
	if err != nil {
		return CollageResult{}, err
	}
	defer closeImages(tiles)

	joined, err := vips.NewArrayjoin(tiles, &vips.ArrayjoinOptions{
		Across:     layout.Cols,
		Shim:       layout.Gap,
		Background: bgPx,
		Hspacing:   layout.Gap,
		Vspacing:   layout.Gap,
		Halign:     vips.AlignCentre,
		Valign:     vips.AlignCentre,
	})
	if err != nil {
		return CollageResult{}, fmt.Errorf("vips arrayjoin: %w", err)
	}
	defer joined.Close()

	if layout.Margin > 0 || joined.Width() != layout.CanvasW || joined.Height() != layout.CanvasH {
		if err := joined.Embed(layout.Margin, layout.Margin, layout.CanvasW, layout.CanvasH, &vips.EmbedOptions{Background: bgPx}); err != nil {
			return CollageResult{}, fmt.Errorf("vips embed canvas: %w", err)
		}
	}
	if err := joined.RemoveExif(); err != nil {
		return CollageResult{}, fmt.Errorf("vips strip exif: %w", err)
	}

	encoded, err := vipsEncodeBuffer(joined, target, req.Encode, vips.KeepNone)
	if err != nil {
		return CollageResult{}, err
	}
	if err := writeAtomically(req.Output, encoded); err != nil {
		return CollageResult{}, err
	}

	return CollageResult{
		Sources: append([]string(nil), req.Sources...),
		Dest:    req.Output,
		Format:  target,
		Width:   layout.CanvasW,
		Height:  layout.CanvasH,
		Bytes:   int64(len(encoded)),
		Columns: layout.Cols,
		Rows:    layout.Rows,
		Cell:    string(req.Spec.Cell),
	}, nil
}

func formatNRGBA(c color.NRGBA) string {
	if c.A == 0 && c.R == 0 && c.G == 0 && c.B == 0 {
		return ""
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func rejectOutputAmongSources(output string, sources []string) error {
	outAbs, err := filepath.Abs(output)
	if err != nil {
		return err
	}
	for _, src := range sources {
		inAbs, err := filepath.Abs(src)
		if err != nil {
			return err
		}
		if inAbs == outAbs {
			return fmt.Errorf("output must not be one of the inputs (%s)", src)
		}
	}
	return nil
}

func buildCollageTiles(sources []string, layout CollageLayout, fit CellFit, autoRotate bool, bg []float64) ([]*vips.Image, error) {
	tiles := make([]*vips.Image, 0, layout.Cols*layout.Rows)
	for _, src := range sources {
		tile, err := loadCollageTile(src, layout.CellW, layout.CellH, fit, autoRotate, bg)
		if err != nil {
			closeImages(tiles)
			return nil, fmt.Errorf("%s: %w", src, err)
		}
		tiles = append(tiles, tile)
	}
	for len(tiles) < layout.Cols*layout.Rows {
		blank, err := newSolid(layout.CellW, layout.CellH, bg)
		if err != nil {
			closeImages(tiles)
			return nil, err
		}
		tiles = append(tiles, blank)
	}
	return tiles, nil
}

func loadCollageTile(path string, cellW, cellH int, fit CellFit, autoRotate bool, bg []float64) (*vips.Image, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.IsDir() {
		return nil, fmt.Errorf("is a directory; pass image files")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	img, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{FailOn: vips.FailOnError})
	if err != nil {
		return nil, fmt.Errorf("vips load: %w", err)
	}
	if err := prepareCollageFrame(img, autoRotate); err != nil {
		img.Close()
		return nil, err
	}
	if err := ensureOpaqueRGB(img, bg); err != nil {
		img.Close()
		return nil, err
	}
	if err := fitCell(img, cellW, cellH, fit, bg); err != nil {
		img.Close()
		return nil, err
	}
	return img, nil
}

func prepareCollageFrame(img *vips.Image, autoRotate bool) error {
	if img.Pages() > 1 {
		pageH := img.PageHeight()
		if pageH <= 0 || pageH > img.Height() {
			pageH = img.Height()
		}
		if err := img.ExtractArea(0, 0, img.Width(), pageH); err != nil {
			return fmt.Errorf("vips first frame: %w", err)
		}
		if err := img.SetPages(1); err != nil {
			return fmt.Errorf("vips set pages: %w", err)
		}
	}
	if autoRotate && img.Orientation() > 1 {
		if err := img.Autorot(nil); err != nil {
			return fmt.Errorf("vips autorot: %w", err)
		}
	}
	return nil
}

func ensureOpaqueRGB(img *vips.Image, bg []float64) error {
	if img.HasAlpha() {
		if err := img.Flatten(&vips.FlattenOptions{Background: bg}); err != nil {
			return fmt.Errorf("vips flatten: %w", err)
		}
	}
	if img.Bands() != 3 || img.Interpretation() != vips.InterpretationSrgb {
		if err := img.Colourspace(vips.InterpretationSrgb, nil); err != nil {
			return fmt.Errorf("vips colourspace: %w", err)
		}
	}
	if img.Bands() != 3 {
		return fmt.Errorf("expected 3-band image, got %d", img.Bands())
	}
	return nil
}

func fitCell(img *vips.Image, cellW, cellH int, fit CellFit, bg []float64) error {
	opts := &vips.ThumbnailImageOptions{
		Height:   cellH,
		Size:     vips.SizeBoth,
		NoRotate: true,
	}
	if fit == CELL_COVER {
		opts.Crop = vips.InterestingCentre
	}
	if err := img.ThumbnailImage(cellW, opts); err != nil {
		return fmt.Errorf("vips thumbnail: %w", err)
	}
	if fit == CELL_COVER || img.Width() > cellW || img.Height() > cellH {
		return forceCellSize(img, cellW, cellH, bg)
	}
	left := (cellW - img.Width()) / 2
	top := (cellH - img.Height()) / 2
	if left == 0 && top == 0 && img.Width() == cellW && img.Height() == cellH {
		return nil
	}
	if err := img.Embed(left, top, cellW, cellH, &vips.EmbedOptions{Background: bg}); err != nil {
		return fmt.Errorf("vips embed cell: %w", err)
	}
	return nil
}

func forceCellSize(img *vips.Image, cellW, cellH int, bg []float64) error {
	if img.Width() == cellW && img.Height() == cellH {
		return nil
	}
	if img.Width() >= cellW && img.Height() >= cellH {
		left := (img.Width() - cellW) / 2
		top := (img.Height() - cellH) / 2
		if err := img.ExtractArea(left, top, cellW, cellH); err != nil {
			return fmt.Errorf("vips cell crop: %w", err)
		}
		return nil
	}
	left := 0
	top := 0
	if cellW > img.Width() {
		left = (cellW - img.Width()) / 2
	}
	if cellH > img.Height() {
		top = (cellH - img.Height()) / 2
	}
	if err := img.Embed(left, top, cellW, cellH, &vips.EmbedOptions{Background: bg}); err != nil {
		return fmt.Errorf("vips embed cell: %w", err)
	}
	return nil
}

func newSolid(w, h int, bg []float64) (*vips.Image, error) {
	img, err := vips.NewBlack(w, h, &vips.BlackOptions{Bands: 3})
	if err != nil {
		return nil, fmt.Errorf("vips black: %w", err)
	}
	if err := img.DrawRect(bg, 0, 0, w, h, &vips.DrawRectOptions{Fill: true}); err != nil {
		img.Close()
		return nil, fmt.Errorf("vips draw: %w", err)
	}
	if err := img.Colourspace(vips.InterpretationSrgb, nil); err != nil {
		img.Close()
		return nil, fmt.Errorf("vips colourspace: %w", err)
	}
	return img, nil
}

func closeImages(imgs []*vips.Image) {
	for _, img := range imgs {
		if img != nil {
			img.Close()
		}
	}
}
