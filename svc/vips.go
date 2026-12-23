package svc

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/cshum/vipsgen/v2/vips"
)

var vipsOnce sync.Once

func ensureVips() {
	vipsOnce.Do(func() {
		vips.SetLogging(nil, vips.LogLevelError)
		vips.Startup(nil)
	})
}

// ShutdownVips 釋放 libvips 資源，只應於 CLI 程序結束時呼叫。
func ShutdownVips() {
	vips.Shutdown()
}

// vipsInspectBuffer 使用 libvips 讀取影像標頭資訊（支援 HEIC / AVIF 等）。
func vipsInspectBuffer(path string, data []byte, fileBytes int64) (Info, error) {
	ensureVips()
	img, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{
		FailOn: vips.FailOnError,
	})
	if err != nil {
		return Info{}, err
	}
	defer img.Close()

	f := formatFromVipsImage(img, data)
	if f == "" {
		return Info{}, fmt.Errorf("unrecognised vips image format %q", img.Format())
	}

	w := img.Width()
	h := img.PageHeight()
	if h <= 0 {
		h = img.Height()
	}
	frames := img.Pages()
	if frames <= 0 {
		frames = 1
	}

	var progressive bool
	if f == FORMAT_JPEG {
		progressive = parseJPEGHeader(data).Progressive
	}

	info := Info{
		Path:        path,
		Format:      f,
		MIME:        f.MIME(),
		Decodable:   true,
		ExtFormat:   FormatFromExt(path),
		Width:       w,
		Height:      h,
		Pixels:      w * h,
		Ratio:       aspectRatio(w, h),
		ColorModel:  vipsColorModel(img),
		BitDepth:    vipsBitDepth(img),
		HasAlpha:    img.HasAlpha(),
		Orientation: img.Orientation(),
		Frames:      frames,
		Progressive: progressive,
		Bytes:       fileBytes,
	}
	info.Mismatch = info.ExtFormat != "" && info.ExtFormat != f
	return info, nil
}

func formatFromVipsImage(img *vips.Image, data []byte) Format {
	switch img.Format() {
	case vips.ImageTypeJpeg, vips.ImageTypeUhdr:
		return FORMAT_JPEG
	case vips.ImageTypePng:
		return FORMAT_PNG
	case vips.ImageTypeWebp:
		return FORMAT_WEBP
	case vips.ImageTypeGif:
		return FORMAT_GIF
	case vips.ImageTypeTiff:
		return FORMAT_TIFF
	case vips.ImageTypeAvif:
		return FORMAT_AVIF
	case vips.ImageTypeSvg:
		return FORMAT_SVG
	case vips.ImageTypeHeif:
		if f := SniffUndecodable(data); f != "" {
			return f
		}
		return FORMAT_HEIC
	default:
		return SniffUndecodable(data)
	}
}

func vipsColorModel(img *vips.Image) string {
	switch img.Interpretation() {
	case vips.InterpretationBW, vips.InterpretationGrey16:
		return "Gray"
	case vips.InterpretationCmyk:
		return "CMYK"
	case vips.InterpretationSrgb, vips.InterpretationRgb, vips.InterpretationRgb16, vips.InterpretationScrgb:
		if img.HasAlpha() {
			return "RGBA"
		}
		return "RGB"
	default:
		if img.HasAlpha() {
			return "RGBA"
		}
		return "RGB"
	}
}

func vipsBitDepth(img *vips.Image) int {
	switch img.BandFormat() {
	case vips.BandFormatUshort, vips.BandFormatShort:
		return 16
	case vips.BandFormatUint, vips.BandFormatInt, vips.BandFormatFloat:
		return 32
	default:
		return 8
	}
}

// vipsDetectFormat 透過 libvips 偵測單一影像緩衝區的實際格式。
func vipsDetectFormat(data []byte) (Format, error) {
	ensureVips()
	img, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{FailOn: vips.FailOnError})
	if err != nil {
		return "", err
	}
	defer img.Close()
	f := formatFromVipsImage(img, data)
	if f == "" {
		return "", fmt.Errorf("unrecognised format")
	}
	return f, nil
}

// vipsConvertWithLibvips 使用 cshum/vipsgen 執行解碼、EXIF 轉正、縮放與編碼。
func vipsConvertWithLibvips(data []byte, sourceFormat Format, meta headerMeta, req ConvertRequest) (encoded []byte, outW, outH, outFrames, srcFrames int, err error) {
	ensureVips()

	animate := req.animates(sourceFormat, meta)
	nPages := 0
	if animate {
		nPages = -1
	}

	img, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{
		N:      nPages,
		FailOn: vips.FailOnError,
	})
	if err != nil {
		return nil, 0, 0, 0, 0, fmt.Errorf("vips load %s: %w", sourceFormat, err)
	}
	defer img.Close()

	srcFrames = meta.Frames
	if img.Pages() > srcFrames {
		srcFrames = img.Pages()
	}
	if srcFrames <= 0 {
		srcFrames = 1
	}

	if !animate {
		if img.Pages() > 1 {
			_ = img.SetPages(1)
		}
		if req.AutoRotate && img.Orientation() > 1 {
			if err := img.Autorot(nil); err != nil {
				return nil, 0, 0, 0, 0, fmt.Errorf("vips autorot: %w", err)
			}
		}
		if err := vipsCropSingleFrame(img, req.Crop); err != nil {
			return nil, 0, 0, 0, 0, err
		}
		if err := vipsResizeSingleFrame(img, req.Resize); err != nil {
			return nil, 0, 0, 0, 0, err
		}
		outW = img.Width()
		outH = img.Height()
		outFrames = 1
	} else {
		if err := vipsTransformMultiPage(img, req.Resize, req.Crop); err != nil {
			return nil, 0, 0, 0, 0, err
		}
		outW = img.Width()
		outH = img.PageHeight()
		outFrames = img.Pages()
	}

	if req.Target == FORMAT_JPEG && img.HasAlpha() {
		if err := img.Flatten(&vips.FlattenOptions{Background: []float64{255, 255, 255}}); err != nil {
			return nil, 0, 0, 0, 0, fmt.Errorf("vips flatten alpha: %w", err)
		}
	}

	keep := vips.KeepAll
	hasSourceExif := len(meta.Exif) > 0 || img.Orientation() > 0 || len(img.Exif()) > 0
	if !req.PreserveExif || !hasSourceExif {
		// 清掉 EXIF / GPS / 相機資訊（或避免無 EXIF 的來源被憑空補上 Orientation=1），
		// 同時保留 ICC 以維持螢幕顯色一致。
		if err := img.RemoveExif(); err != nil {
			return nil, 0, 0, 0, 0, fmt.Errorf("vips strip exif: %w", err)
		}
		keep = vips.KeepIcc
	}

	if err := req.Target.ValidateDimensions(outW, outH); err != nil {
		return nil, 0, 0, 0, 0, err
	}

	encoded, err = vipsEncodeBuffer(img, req.Target, req.Encode, keep)
	if err != nil {
		return nil, 0, 0, 0, 0, err
	}
	return encoded, outW, outH, outFrames, srcFrames, nil
}

func vipsResizeSingleFrame(img *vips.Image, spec ResizeSpec) error {
	if !spec.Requested() {
		return nil
	}
	w, h := img.Width(), img.Height()
	if w <= 0 || h <= 0 {
		return nil
	}

	if spec.Mode == MODE_EXACT {
		if !spec.Upscale && spec.Width >= w && spec.Height >= h {
			return nil
		}
		return img.ThumbnailImage(spec.Width, &vips.ThumbnailImageOptions{
			Height: spec.Height,
			Size:   vips.SizeForce,
		})
	}

	factor := scaleFactor(w, h, spec)
	if !spec.Upscale && factor >= 1 {
		factor = 1
	}
	dstW := maxInt(1, int(math.Round(float64(w)*factor)))
	dstH := maxInt(1, int(math.Round(float64(h)*factor)))

	if dstW != w || dstH != h {
		if err := img.ThumbnailImage(dstW, &vips.ThumbnailImageOptions{
			Height: dstH,
			Size:   vips.SizeForce,
		}); err != nil {
			return fmt.Errorf("vips resize: %w", err)
		}
	}

	if spec.Mode == MODE_COVER {
		cropW := minInt(spec.Width, img.Width())
		cropH := minInt(spec.Height, img.Height())
		if cropW < img.Width() || cropH < img.Height() {
			left := maxInt(0, (img.Width()-cropW)/2)
			top := maxInt(0, (img.Height()-cropH)/2)
			if err := img.ExtractArea(left, top, cropW, cropH); err != nil {
				return fmt.Errorf("vips cover crop: %w", err)
			}
		}
	}
	return nil
}

func vipsCropSingleFrame(img *vips.Image, spec CropSpec) error {
	if !spec.Requested() {
		return nil
	}
	if err := spec.BoundsFor(img.Width(), img.Height()); err != nil {
		return err
	}
	if err := img.ExtractArea(spec.X, spec.Y, spec.Width, spec.Height); err != nil {
		return fmt.Errorf("vips crop: %w", err)
	}
	return nil
}

func vipsTransformMultiPage(img *vips.Image, spec ResizeSpec, crop CropSpec) error {
	if !spec.Requested() && !crop.Requested() {
		return nil
	}
	pages := img.Pages()
	pageH := img.PageHeight()
	if pages <= 1 || pageH <= 0 {
		if err := vipsCropSingleFrame(img, crop); err != nil {
			return err
		}
		return vipsResizeSingleFrame(img, spec)
	}
	srcW := img.Width()

	src, err := img.Copy(nil)
	if err != nil {
		return fmt.Errorf("vips copy multipage: %w", err)
	}
	defer src.Close()

	if err := img.ExtractArea(0, 0, srcW, pageH); err != nil {
		return fmt.Errorf("vips extract frame 0: %w", err)
	}
	if err := vipsCropSingleFrame(img, crop); err != nil {
		return err
	}
	if err := vipsResizeSingleFrame(img, spec); err != nil {
		return err
	}

	for page := 1; page < pages; page++ {
		frame, err := src.Copy(nil)
		if err != nil {
			return fmt.Errorf("vips copy frame %d: %w", page, err)
		}
		if err := frame.ExtractArea(0, page*pageH, srcW, pageH); err != nil {
			frame.Close()
			return fmt.Errorf("vips extract frame %d: %w", page, err)
		}
		if err := vipsCropSingleFrame(frame, crop); err != nil {
			frame.Close()
			return err
		}
		if err := vipsResizeSingleFrame(frame, spec); err != nil {
			frame.Close()
			return err
		}
		if err := img.Join(frame, vips.DirectionVertical, nil); err != nil {
			frame.Close()
			return fmt.Errorf("vips join frame %d: %w", page, err)
		}
		frame.Close()
	}

	if err := img.SetPageHeight(img.Height() / pages); err != nil {
		return fmt.Errorf("vips set page height: %w", err)
	}
	if err := img.SetPages(pages); err != nil {
		return fmt.Errorf("vips set pages: %w", err)
	}
	return nil
}

func vipsEncodeBuffer(img *vips.Image, f Format, opt EncodeOptions, keep vips.Keep) ([]byte, error) {
	q := opt.Quality
	if q <= 0 || q > 100 {
		q = QUALITY_DEFAULT
	}

	switch f {
	case FORMAT_JPEG:
		opts := vips.DefaultJpegsaveBufferOptions()
		opts.Q = q
		opts.Keep = vips.Ptr(keep)
		return img.JpegsaveBuffer(opts)

	case FORMAT_PNG:
		opts := vips.DefaultPngsaveBufferOptions()
		comp := 6
		if opt.Compression > 0 && opt.Compression <= 9 {
			comp = opt.Compression
		} else if opt.Compression == 0 && opt.CompressionSet {
			comp = 0
		}
		opts.Compression = vips.Ptr(comp)
		opts.Keep = vips.Ptr(keep)
		return img.PngsaveBuffer(opts)

	case FORMAT_WEBP:
		effort := opt.Method
		if effort <= 0 || effort > 6 {
			effort = WEBP_METHOD_DEFAULT
		}
		opts := vips.DefaultWebpsaveBufferOptions()
		opts.Q = vips.Ptr(q)
		opts.Lossless = opt.Lossless
		opts.Effort = vips.Ptr(effort)
		opts.Keep = vips.Ptr(keep)
		return img.WebpsaveBuffer(opts)

	case FORMAT_HEIC, FORMAT_AVIF:
		effort := opt.Method
		if effort <= 0 || effort > 9 {
			effort = 4
		}
		opts := vips.DefaultHeifsaveBufferOptions()
		opts.Q = q
		opts.Lossless = opt.Lossless
		opts.Effort = vips.Ptr(effort)
		opts.Keep = vips.Ptr(keep)
		if vipsBitDepth(img) <= 8 {
			opts.Bitdepth = 8
		}
		if f == FORMAT_AVIF {
			opts.Compression = vips.HeifCompressionAv1
		} else {
			opts.Compression = vips.HeifCompressionHevc
		}
		return img.HeifsaveBuffer(opts)

	case FORMAT_TIFF:
		opts := vips.DefaultTiffsaveBufferOptions()
		opts.Q = q
		opts.Lossless = opt.Lossless
		opts.Compression = vips.TiffCompressionDeflate
		opts.Keep = vips.Ptr(keep)
		return img.TiffsaveBuffer(opts)

	default:
		return nil, fmt.Errorf("unsupported target format %q", f)
	}
}

// vipsEncodeRawImage 將 Go image.Image 透過 libvips 編碼為目標格式（供測試與 codec 共用）。
func vipsEncodeRawImage(src image.Image, f Format, opt EncodeOptions) ([]byte, error) {
	ensureVips()
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			nrgba.SetNRGBA(x, y, c)
		}
	}

	img, err := vips.NewImageFromMemory(nrgba.Pix, w, h, 4)
	if err != nil {
		return nil, err
	}
	defer img.Close()

	if f == FORMAT_JPEG && img.HasAlpha() {
		if err := img.Flatten(&vips.FlattenOptions{Background: []float64{255, 255, 255}}); err != nil {
			return nil, err
		}
	}
	return vipsEncodeBuffer(img, f, opt, vips.KeepNone)
}

// vipsDecodeRawImage 將緩衝區透過 libvips 解碼為 Go image.Image。
func vipsDecodeRawImage(data []byte) (image.Image, Format, error) {
	ensureVips()
	img, err := vips.NewImageFromBuffer(data, &vips.LoadOptions{FailOn: vips.FailOnError})
	if err != nil {
		return nil, "", err
	}
	defer img.Close()

	f := formatFromVipsImage(img, data)
	w, h := img.Width(), img.PageHeight()
	if h <= 0 {
		h = img.Height()
	}

	// 確保轉成 8-bit sRGB RGBA/RGB 供 WriteToMemory 讀取。
	if img.Interpretation() != vips.InterpretationSrgb {
		if err := img.Colourspace(vips.InterpretationSrgb, nil); err != nil {
			return nil, "", err
		}
	}
	if img.BandFormat() != vips.BandFormatUchar {
		if err := img.Cast(vips.BandFormatUchar, nil); err != nil {
			return nil, "", err
		}
	}

	raw, err := img.WriteToMemory()
	if err != nil {
		return nil, "", err
	}
	bands := img.Bands()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := (y*w + x) * bands
			switch {
			case bands >= 4:
				out.SetNRGBA(x, y, color.NRGBA{raw[off], raw[off+1], raw[off+2], raw[off+3]})
			case bands == 3:
				out.SetNRGBA(x, y, color.NRGBA{raw[off], raw[off+1], raw[off+2], 255})
			case bands == 2:
				out.SetNRGBA(x, y, color.NRGBA{raw[off], raw[off], raw[off], raw[off+1]})
			case bands == 1:
				out.SetNRGBA(x, y, color.NRGBA{raw[off], raw[off], raw[off], 255})
			}
		}
	}
	return out, f, nil
}
