package svc

import (
	"errors"
	"fmt"
	"image"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ConvertRequest 是一次 convert 執行的完整參數。
type ConvertRequest struct {
	Target     Format
	Crop       CropSpec
	Resize     ResizeSpec
	Encode     EncodeOptions
	AutoRotate bool
	// PreserveExif 把來源的 EXIF 區塊帶進輸出檔，關掉即等同於清除中繼資料。
	PreserveExif bool
	// FirstFrame 強制只轉第一格。
	FirstFrame bool
	Overwrite  bool
	// Output 是使用者給的 -o。空字串表示輸出到原檔旁邊。
	Output string
}

// Result 是單一檔案的轉換結果，供 CLI 呈現與測試斷言。
type Result struct {
	Source       string `json:"source"`
	Dest         string `json:"dest"`
	Format       Format `json:"format"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	Bytes        int64  `json:"bytes"`
	SourceBytes  int64  `json:"source_bytes"`
	Exif         bool   `json:"exif"`
	ExifReduced  bool   `json:"exif_reduced"`
	Frames       int    `json:"frames"`
	SourceFrames int    `json:"source_frames"`
	SourceFormat Format `json:"source_format,omitempty"`
	SourceWidth  int    `json:"source_width,omitempty"`
	SourceHeight int    `json:"source_height,omitempty"`
}

func isImageExt(ext string) bool {
	_, ok := formatNames[strings.ToLower(strings.TrimPrefix(ext, "."))]
	return ok
}

// Convert 逐一轉換輸入路徑（檔案或目錄）。單一檔案失敗不中斷其餘檔案。
func Convert(inputs []string, req ConvertRequest) ([]Result, []error) {
	sources, errs := ExpandInputs(inputs)
	if len(sources) == 0 {
		return nil, errs
	}

	if req.Target == "" && req.Output != "" && !isDirTarget(req.Output) && len(sources) == 1 {
		target, err := ParseTargetFormat(filepath.Ext(req.Output))
		if err != nil {
			return nil, append(errs, err)
		}
		req.Target = target
	}

	dests, err := resolveDests(sources, req)
	if err != nil {
		return nil, append(errs, err)
	}

	results := make([]Result, 0, len(sources))
	for i, src := range sources {
		res, err := ConvertFile(src, dests[i], req)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", src, err))
			continue
		}
		results = append(results, res)
	}
	return results, errs
}

// ConvertFile 執行單一檔案的轉換管線：偵測 -> 解碼 -> 轉正 -> 縮放 -> 編碼 -> 原子寫入。
func ConvertFile(src, dest string, req ConvertRequest) (Result, error) {
	stat, err := os.Stat(src)
	if err != nil {
		return Result{}, err
	}

	if !req.Overwrite {
		if _, err := os.Stat(dest); err == nil {
			return Result{}, fmt.Errorf("%s already exists (use --overwrite)", dest)
		}
	}

	data, err := os.ReadFile(src)
	if err != nil {
		return Result{}, err
	}

	sourceFormat, err := DetectFormat(data)
	if err != nil {
		return Result{}, err
	}

	if req.Target == "" {
		if !sourceFormat.Encodable() {
			return Result{}, fmt.Errorf("unsupported target format %q (specify -f to convert)", sourceFormat)
		}
		req.Target = sourceFormat
	}

	srcInfo, _ := Inspect(src)
	meta := parseHeader(sourceFormat, data)
	rotated := req.AutoRotate && (meta.Orientation > 1 || srcInfo.Orientation > 1)

	encoded, outW, outH, frames, srcFrames, err := vipsConvertWithLibvips(data, sourceFormat, meta, req)
	if err != nil {
		// 若 JPEG EXIF 超過 64KB APP1 上限導致 libvips 寫入失敗，退回只保留核心 EXIF 重試。
		if len(meta.Exif) > 0 && req.PreserveExif && req.Target == FORMAT_JPEG {
			strippedReq := req
			strippedReq.PreserveExif = false
			if baseEncoded, bw, bh, bf, bsf, berr := vipsConvertWithLibvips(data, sourceFormat, meta, strippedReq); berr == nil {
				if withExif, reduced, aerr := attachExif(baseEncoded, req.Target, meta.Exif, image.Rect(0, 0, bw, bh), rotated); aerr == nil {
					encoded, outW, outH, frames, srcFrames = withExif, bw, bh, bf, bsf
					err = nil
					if reduced {
						slog.Info("exif reduced to fit the container",
							"source", src, "dest", dest, "target", string(req.Target),
							"dropped", "maker note, embedded thumbnail")
					}
					return commitConvertResult(src, dest, stat.Size(), sourceFormat, srcInfo, req, encoded, outW, outH, frames, srcFrames, true, reduced)
				}
			}
		}
		return Result{}, err
	}

	if srcFrames > 1 && frames == 1 && !req.FirstFrame {
		slog.Warn("animation flattened to a single frame",
			"source", src, "dest", dest, "target", string(req.Target),
			"source_frames", srcFrames, "reason", flattenReason(req, sourceFormat))
	}

	// 確保 EXIF 中的尺寸與 orientation 與輸出完全一致，並視需要精簡過大的 MakerNote。
	carriedExif, reducedExif := false, false
	if req.PreserveExif && len(meta.Exif) > 0 && (req.Target == FORMAT_JPEG || req.Target == FORMAT_PNG || req.Target == FORMAT_WEBP) {
		withExif, reduced, aerr := attachExif(encoded, req.Target, meta.Exif, image.Rect(0, 0, outW, outH), rotated)
		if aerr != nil {
			slog.Warn("exif not carried over",
				"source", src, "dest", dest, "target", string(req.Target), "reason", aerr)
		} else {
			encoded, carriedExif, reducedExif = withExif, true, reduced
			if reduced {
				slog.Info("exif reduced to fit the container",
					"source", src, "dest", dest, "target", string(req.Target),
					"dropped", "maker note, embedded thumbnail")
			}
		}
	} else if req.PreserveExif && (len(meta.Exif) > 0 || srcInfo.Orientation > 0) {
		carriedExif = true
	}

	return commitConvertResult(src, dest, stat.Size(), sourceFormat, srcInfo, req, encoded, outW, outH, frames, srcFrames, carriedExif, reducedExif)
}

func commitConvertResult(
	src, dest string,
	sourceBytes int64,
	sourceFormat Format,
	srcInfo Info,
	req ConvertRequest,
	encoded []byte,
	outW, outH, frames, srcFrames int,
	carriedExif, reducedExif bool,
) (Result, error) {
	if err := writeAtomically(dest, encoded); err != nil {
		return Result{}, err
	}

	return Result{
		Source:       src,
		Dest:         dest,
		Format:       req.Target,
		Width:        outW,
		Height:       outH,
		Bytes:        int64(len(encoded)),
		SourceBytes:  sourceBytes,
		Exif:         carriedExif,
		ExifReduced:  reducedExif,
		Frames:       frames,
		SourceFrames: srcFrames,
		SourceFormat: sourceFormat,
		SourceWidth:  srcInfo.Width,
		SourceHeight: srcInfo.Height,
	}, nil
}

func attachExif(encoded []byte, target Format, source []byte, bounds image.Rectangle, rotated bool) ([]byte, bool, error) {
	w, h := bounds.Dx(), bounds.Dy()

	block := RetargetExif(source, w, h, rotated)
	out, err := EmbedExif(encoded, target, block, w, h)
	if err == nil {
		return out, false, nil
	}
	if !errors.Is(err, ErrExifTooLarge) {
		return nil, false, err
	}

	compact := CompactExif(block)
	if len(compact) >= len(block) {
		return nil, false, err
	}
	out, retryErr := EmbedExif(encoded, target, compact, w, h)
	if retryErr != nil {
		return nil, false, retryErr
	}
	return out, true, nil
}

func (r ConvertRequest) animates(source Format, meta headerMeta) bool {
	return !r.FirstFrame && meta.Frames > 1 && source.Animatable() && r.Target == FORMAT_WEBP
}

func flattenReason(r ConvertRequest, source Format) string {
	switch {
	case !source.Animatable():
		return string(source) + " animations cannot be read"
	case r.Target != FORMAT_WEBP:
		return string(r.Target) + " cannot hold an animation"
	default:
		return "unknown"
	}
}

func writeAtomically(dest string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(dest), ".img-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

// ExpandInputs 把使用者給的路徑展開成檔案清單。目錄只掃該層，不遞迴。
func ExpandInputs(inputs []string) ([]string, []error) {
	var files []string
	var errs []error

	for _, in := range inputs {
		stat, err := os.Stat(in)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if !stat.IsDir() {
			files = append(files, in)
			continue
		}

		entries, err := os.ReadDir(in)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		found := 0
		for _, e := range entries {
			if e.IsDir() || !isImageExt(filepath.Ext(e.Name())) {
				continue
			}
			files = append(files, filepath.Join(in, e.Name()))
			found++
		}
		if found == 0 {
			errs = append(errs, fmt.Errorf("%s: no image files found", in))
		}
	}

	sort.Strings(files)
	return files, errs
}

func resolveDests(sources []string, req ConvertRequest) ([]string, error) {
	dests := make([]string, len(sources))

	extFor := func(src string) string {
		if req.Target != "" {
			return req.Target.Ext()
		}
		return filepath.Ext(src)
	}

	if req.Output == "" {
		for i, src := range sources {
			dests[i] = replaceExt(src, extFor(src))
		}
		return dests, nil
	}

	if isDirTarget(req.Output) {
		for i, src := range sources {
			dests[i] = filepath.Join(req.Output, replaceExt(filepath.Base(src), extFor(src)))
		}
		return dests, nil
	}

	if len(sources) > 1 {
		return nil, fmt.Errorf("-o %s names a single file but %d inputs were given; pass a directory instead", req.Output, len(sources))
	}
	dests[0] = req.Output
	return dests, nil
}

func isDirTarget(output string) bool {
	if strings.HasSuffix(output, string(os.PathSeparator)) {
		return true
	}
	if stat, err := os.Stat(output); err == nil {
		return stat.IsDir()
	}
	return !isImageExt(filepath.Ext(output))
}

func replaceExt(path, ext string) string {
	return strings.TrimSuffix(path, filepath.Ext(path)) + ext
}
