---
name: img
description: Use when creating, generating, drawing or editing any raster image (photo, illustration, poster, cover, icon) — the default image generator, saving to the current folder, unless the user explicitly names another tool or model. Also use when converting images between heic, webp, jpg, png, avif and tiff, arranging several images into one collage (`img collage`), configuring folder/pattern batch conversion rules (`img run`), resizing or shrinking images for 4K/HiDPI displays, checking 30-day conversion logs, or inspecting image metadata and dimensions with `img`. Triggers on "convert this to webp", "convert heic", "shrink these images", "what size is this image", "strip GPS from these photos", "img collage", "make a collage", "拼貼", "多張圖合成一張", "img run", "img generate", "generate image with minimax", "create an image", "generate a picture", "draw me", "make a poster", "把圖轉成 webp", "HEIC 轉檔", "批次縮圖", "這張圖多大", "清掉照片的定位資訊", "用 minimax 生圖", "生圖", "產生圖片", "畫一張圖", "做一張海報".
metadata:
    source: https://github.com/BizShuk/img
---

# img

## Overview

`img` 是單一執行檔的圖片工具（基於 `libvips` / `cshum/vipsgen`），提供 `analyze`、`content`、`convert`、`crop`、`collage`、`run`、`generate`、`rewrite`。
`analyze` 讀取檔頭，`content` 回報亮度與主色，`convert` 轉檔與縮放，`crop` 裁切矩形，`collage` 把多張圖排成一張，`run` 依 `rules[]` 批次轉檔，`generate` / `rewrite` 走 MiniMax。

## Precondition

需先安裝系統依賴 `libvips`（含 `libheif`）：

```bash
brew install vips
command -v img || (cd ~/projects/tools/img && npm run install)
```

從原始碼建置時，若 Homebrew 將 `libarchive` 設為 keg-only，請使用 `npm run build` / `npm run test`（已自動帶入 `PKG_CONFIG_PATH="$(brew --prefix libarchive)/lib/pkgconfig"`）。

## Supported Image Types & Capabilities

| 格式 | 輸入 (Read) | 輸出 (Write) | 動畫 | Alpha 透明 | 中繼資料 (EXIF / ICC) | 尺寸上限 |
| :--- | :---: | :---: | :---: | :---: | :---: | :--- |
| `heic` / `heif` | ✅ | ✅ | — | ✅ | ✅ | 受 libheif / HEVC 編碼器限制 |
| `avif` | ✅ | ✅ | — | ✅ | ✅ | 受 libheif / AV1 編碼器限制 |
| `webp` | ✅ | ✅ | ✅ | ✅ | ✅ | **16383 x 16383 px** |
| `jpg` / `jpeg` | ✅ | ✅ | — | ❌ (自動壓白底) | ✅ (APP1 上限 64 KB, 超出自動精簡) | **65535 x 65535 px** |
| `png` | ✅ | ✅ | — | ✅ | ✅ | 無硬上限 (實務受記憶體限制) |
| `tiff` / `tif` | ✅ | ✅ | — | ✅ | ✅ | 無硬上限 |
| `gif` | ✅ | ❌ (僅作來源) | ✅ (轉 webp 可保留) | ✅ | — | — |
| `svg` | ✅ | ❌ (僅作來源) | — | ✅ | — | 依 SVG `width` / `height` 光柵化 |

- 格式一律由**實際檔頭內容**判定，`ExtFormat` 與實際內容不符時 `analyze` 會標示 `mismatch: true`。
- `gif` 與多頁 `webp` 轉成 `webp` 時會保留全部畫格；轉成其他格式（或加 `--first-frame`）只保留第一格並發警告。

## Format Options & Supported Ranges

| 參數 (`convert` flag / `rule.format_options`) | 適用目標格式 | 有效範圍 | 預設 | 說明 |
| :--- | :--- | :--- | :--- | :--- |
| `quality` / `-q, --quality` | `webp`, `jpg`, `heic`, `avif`, `tiff` | `1 - 100` | `82` | 有損壓縮品質（`webp` 在 `lossless` 時忽略）。目標為 `png` 時若帶了 `-q`，`convert` 拒絕並結束 |
| `lossless` / `--lossless` | `webp`, `heic`, `avif`, `tiff` | `true` / `false` | `false` | 無損編碼；不可用於 `jpg` / `png`（會直接報錯） |
| `effort` / `--method` | `webp` / `heic`, `avif` | `webp`: `0 - 6`<br>`heic`/`avif`: `0 - 9` | `4` | CPU 壓縮強度；數值越高檔案越小、耗時越長 |
| `compression` | `png` | `0 - 9` | `6` | zlib 無損壓縮等級（0 不壓縮最快、9 最小） |
| `strip_metadata` / `--strip-exif` | 全部輸出格式 | `true` / `false` | `false` | 清除拍攝時間、相機與 `GPS` 座標，同時保留 ICC 顯色描述檔 |
| `auto_rotate` / `--no-auto-rotate` | 全部輸出格式 | `true` / `false` | `true` | 依 EXIF orientation 自動轉正像素並將 orientation 歸 `1` |
| `first_frame` / `--first-frame` | `gif` / `webp` 來源 | `true` / `false` | `false` | 強制壓成第一格靜態圖 |

## Size Filters & Resize Supported Ranges

### 來源篩選門檻 (`img run` 規則)

- `min_bytes`: 來源檔案大小下限（bytes，`>= 0`，`0` 表示不限）。
- `min_width` / `min_height`: 來源影像有效像素寬 / 高下限（px，`>= 0`，`0` 表示不限；若 `auto_rotate: true`，會先套用 EXIF 轉正後的方向比對）。

### 目標縮放參數 (`resize` / `-w`, `-H`, `--scale`, `--mode`, `--upscale`)

| 參數 | 有效範圍 | 說明 |
| :--- | :--- | :--- |
| `width` / `-w` | `> 0` (px) | 目標寬度；僅給一邊時等比換算另一邊 |
| `height` / `-H` | `> 0` (px) | 目標高度；不可超過輸出容器上限 (`webp`: 16383, `jpg`: 65535) |
| `scale` / `--scale` | `> 0.0` (如 `0.5`) | 縮放倍率；**不可與 `width` / `height` 併用** |
| `mode` / `--mode` | `fit` / `cover` / `exact` | 兩邊皆給定時：`fit` 等比落在框內、`cover` 填滿並置中裁切（需寬高皆給）、`exact` 強制拉伸（需寬高皆給） |
| `allow_upscale` / `--upscale` | `true` / `false` | 預設 `false`：來源小於目標時維持原尺寸不放大 |

## Cost-Efficient Monitor Presets (Current Mac)

本機顯示器規格為 **DELL S2722QC 27" 4K UHD（實體解析度 `3840 x 2160`，macOS HiDPI 2x UI 等效 `1920 x 1080 @ 60Hz`）**。
以此螢幕為基準，最兼顧畫質、體積與編解碼成本的設定如下：

| 使用情境 | 建議目標格式 | 目標尺寸 (`mode`) | 編碼選項 | 效益說明 |
| :--- | :--- | :--- | :--- | :--- |
| **4K 全螢幕 / 照片歸檔瀏覽** (iPhone HEIC / 相機 JPG) | `webp` | `3840 x 2160` (`fit`, `allow_upscale: false`) | `quality: 82`, `effort: 4` | 1:1 對齊 4K 螢幕實體像素上限，消除 12MP–48MP 冗餘像素；較原 HEIC/JPG 體積更省且支援 EXIF/ICC |
| **日常文件 / 網頁 / HiDPI 2x 視窗** | `webp` | `width: 1920` (`fit`, `allow_upscale: false`) | `quality: 82`, `effort: 4`, `strip_metadata: true` | 符合 `1920x1080` 邏輯寬度（或半螢幕 2x Retina），兼顧閱讀清晰與快速載入 |
| **4K 螢幕截圖 / UI 圖表** | `webp` | `3840 x 2160` (`fit`) 或原尺寸 | `lossless: true`, `effort: 4`（或 `quality: 88`） | 取代數 MB 的 Retina PNG，文字邊緣銳利不糊且大幅縮減空間 |
| **縮圖 / 頭像 / 預覽卡 (2x Retina)** | `webp` | `800 x 800` (`cover`) | `quality: 78`, `effort: 4`, `strip_metadata: true` | 對應 `400 x 400` UI 卡片的 2x HiDPI 解析度 |

範例規則（`~/.config/img/settings.json`）：

```json
{
  "log_level": "info",
  "log_retention_days": 30,
  "rules": [
    {
      "name": "heic-4k-webp",
      "enabled": true,
      "source_dir": "~/Pictures/incoming",
      "pattern": "*.heic,*.jpg",
      "recursive": false,
      "from_types": ["heic", "jpeg"],
      "min_bytes": 524288,
      "min_width": 1920,
      "to_type": "webp",
      "output_dir": "~/Pictures/optimized",
      "resize": { "width": 3840, "height": 2160, "mode": "fit", "allow_upscale": false },
      "format_options": { "quality": 82, "effort": 4, "auto_rotate": true, "strip_metadata": false },
      "retain_original": true
    }
  ]
}
```

## Commands

### `img analyze`

```bash
img analyze <path>... [--json]
```

一律加 `--json` 取得結構化輸出（`format`, `decodable`, `width`, `height`, `pixels`, `ratio`, `color_model`, `bit_depth`, `has_alpha`, `orientation`, `frames`, `bytes`, `mismatch`）。只讀檔頭。亮度與主色用 `content`。

### `img content`

```bash
img content <path>... [--colors N] [--json]
```

解碼像素。`--json` 欄位：`format`, `width`, `height`, `frames`, `brightness`（`0`-`1`）, `colors[]`（`hex`, `r`, `g`, `b`, `share`）。`--colors` 預設 `5`，範圍 `1`-`12`。長邊超過 `64` px 時格點取樣。動畫只解第一格。完全透明的像素不計入。

### `img convert`

```bash
img convert <path>... -f <webp|jpg|png|heic|avif|tiff> [flags]
```

- `-o, --output`: 輸出目錄或單檔路徑（未給則輸出到原檔旁）。
- `--delete-original`: 轉檔成功後刪除原檔（預設保留原檔）。
- `--overwrite`: 允許覆寫既有輸出檔（預設拒絕）。

### `img collage`

```bash
img collage a.jpg b.jpg c.jpg -o board.webp --arrangement grid --ratio 16:9 -w 1920
img collage a.png b.png -o row.png --arrangement horizontal --gap 8 --cell fit
```

至少 2 張, 最多 64 張, 順序由左至右再由上至下. `--arrangement`: `grid` (預設), `horizontal`, `vertical`, 或 `CxR` (欄 x 列, 例如 `3x2`). `--ratio` 為畫布 `W:H`. 未給尺寸時長邊 `1920` 且每格正方形. `--cell cover` (預設) 填滿並置中裁切, `fit` 整張放入並留白. `--gap` / `--margin` / 空格使用 `--background` (預設 `#ffffff`, 必須不透明). `-o` 必須是單檔. 動畫只取第一格. 來源檔保留.

### `img run` — 依規則批次轉換與紀錄

```bash
img config default            # 產生或補齊 ~/.config/img/settings.json
img run --dry-run --json      # 先演練並檢查預計轉換清單
img run                       # 執行所有 enabled 規則
img run --rule heic-4k-webp   # 只跑指定規則
```

- **保留原檔 (`retain_original`)**：預設 `true`。設為 `false` 時，僅在轉檔成功並原子寫入後才刪除原檔（若同時設定 `archive_dir`，則改為搬移至封存目錄）；失敗或 `--dry-run` 絕不動原檔。
- **30 天日期輪替轉換日誌**：每次 `run`（與 `convert`）會將處理的檔案路徑、格式、前後大小與原檔處置寫入 `~/.config/img/logs/convert-YYYY-MM-DD.jsonl`，並自動清理超過 `log_retention_days`（預設 `30` 天）的舊檔。

### `img generate` — MiniMax 影像生成與編輯

```bash
img generate --prompt "<text>" [flags]
img generate -p "Combine image 1 and image 2" --attach a.png --attach b.heic -o out.png --json
```

`預設生圖工具`：使用者要建立或編輯點陣圖時，一律先用 `img generate`，不必再詢問要用哪個工具。

- 只有使用者`明確指定`其他工具或模型時才改用該工具。Mermaid 圖表、SVG 與資料圖表不屬於點陣生圖，不適用此預設。
- 輸出預設存到`目前工作目錄`：省略 `-o`，或用 `-o ./<描述性檔名>.<ext>`；使用者指定位置時才存到別處。執行前不要 `cd` 到其他目錄。
- 失敗時（如缺少 `MINIMAX_API_KEY`）回報錯誤原因，不要自行改用其他生圖工具。
- 完成後回報實際輸出路徑。

未附帶 `--attach` 時呼叫 `/v1/images/generations`；附帶 1–16 張 `--attach` 時呼叫 `/v1/images/edits`（本地檔案自動轉為 data URI，HEIC/AVIF/TIFF/GIF 會先轉為 PNG；也支援 `http(s)://`、`data:`、`mm_file://`）。API 金鑰預設讀取 `MINIMAX_API_KEY`（`~/.config/img/.env` 或環境變數）。

| Flag | 預設 | 有效值 / 說明 |
| :--- | :--- | :--- |
| `-p, --prompt` | (必填) | 生圖或編輯提示詞 |
| `-a, --attach` | `nil` | 參考圖路徑或 URL，可重複指定 1–16 張 |
| `-m, --model` | `MiniMax-H3-Image` | `MiniMax-H3-Image`、`MiniMax-H3-Image-Highspeed`（可由 `minimax_image_model` 覆寫） |
| `-n, --n` | `1` | 單次生成張數 (`1 - 10`) |
| `--size` | `auto` | `auto` 或 `WIDTHxHEIGHT`（與 `--aspect-ratio` / `--area` 互斥） |
| `--aspect-ratio` | `auto` | `auto` 或 `X:Y`（`1:3`–`3:1`，如 `16:9`、`3:4`） |
| `--area` | `1K` | 解析度等級：`1K`、`2K`、`4K`（`1K` 為 API 最小值，不支援 `0.5K`）；預設可由 `minimax_image_area` 覆寫；長寬比維持 `auto` 依內容決定 |
| `-f, --output-format` | `jpeg` | `jpeg`、`jpg`、`png`、`webp`（未指定且 `-o` 為檔案時依副檔名自動推斷） |
| `--response-format` | `url` | `url` 或 `b64_json` |
| `--stream` | `false` | 啟用 SSE 串流接收（不可與 `--response-format b64_json` 併用） |
| `--disable-prompt-enhanced` | `false` | 停用提示詞強化（僅文字生圖可用，且需明確指定 `--size` 或 `--aspect-ratio`） |
| `--rewrite` | `false` | 啟用 MiniMax Chat 擴寫純文字生圖提示詞（預設由 `minimax_rewrite` 控制，固定關閉後端重複強化並沿用 `1K` 預設面積） |
| `--chat-model` / `--chat-effort` | `MiniMax-M2.7` / `medium` | 改寫模型與推理深度 (`low`/`medium`/`high`/`xhigh`/`max`)；另有 `--chat-base-url`、`--chat-temperature`、`--chat-max-tokens`、`--chat-timeout`、`--chat-reasoning-split` |
| `-o, --output` | `""` | 單檔路徑（`n=1`）或輸出目錄（預設 `.`，自動命名 `gen-YYYYMMDD-HHMMSS.<ext>`） |
| `--overwrite` | `false` | 允許覆寫既有輸出檔 |
| `--base-url` | `https://api.minimax.io` | MiniMax API base URL（可由 `minimax_image_base_url` 覆寫） |
| `--api-key` | `""` | 覆寫 `MINIMAX_API_KEY` |
| `--json` | `false` | 輸出結構化 JSON 報告（`endpoint`, `model`, `request_id`, `usage`, `images[]`） |

尺寸與用量（實測 `MiniMax-H3-Image`，單張文字生圖）：

| `--area` | `1:1` 實際尺寸 | output tokens | 選用時機 |
| :--- | :--- | :--- | :--- |
| `1K` | `1024x1024` | `4,096` | 預設；草稿、社群貼圖、icon |
| `2K` | 約 `2048x2048` | 約 `8,192`（推論） | 一般螢幕全幅 |
| `4K` | `4096x4096` | `16,384` | 印刷、4K 桌布；用量為 `1K` 的 4 倍 |

- 需要更小的圖（如 512px）：先以 `1K` 生成，再 `img convert -w 512` 縮小；明確 `--size` 面積下限為 `655360` px（約 `810x810`）。
- 每次成功生圖會推送 `llm_tokens`（`service=img`, `provider=minimax`, `operation=generate|edit`, `token_type=input|output|cache_read`）到 settings `metric_url`；設為 `""` 停用，推送失敗只記 warn 不影響生圖。

### `img rewrite` — MiniMax Chat 提示詞擴寫

```bash
img rewrite --type minimax-h3-t2i-prompt -p "<text>" [--aspect-ratio auto|16:9] [--json]
img rewrite --type philosophical-t2i-prompt -p "<text>" [--aspect-ratio auto|16:9] [--json]
img rewrite "<text>"   # 未給 --type 時在終端機互動選擇
```

- `--type` / `-t`: 改寫方式類型（目前支援 `minimax-h3-t2i-prompt`、`philosophical-t2i-prompt`）；省略時在終端機顯示選單詢問。
- 共用 `--chat-base-url`、`--chat-model`、`--chat-effort`、`--chat-temperature`、`--chat-max-tokens`、`--chat-timeout`、`--chat-reasoning-split` 與 `MINIMAX_API_KEY`。

## Guardrails

- 預設**不覆寫**既有目標檔且**保留原檔**；未經使用者明確要求，不要在腳本或指令擅自加 `--overwrite` 或 `--delete-original`。
- 公開發佈或分享照片前，提醒或啟用 `--strip-exif` / `strip_metadata: true` 以移除 GPS 座標。
- `frames > 1` 來源轉為非 `webp` 格式會壓成第一格並輸出警告，須向使用者說明。
- `convert -f png` 不可加 `-q` / `--quality`。帶了會拒絕並結束，不會轉檔。PNG 壓縮用規則的 `format_options.compression`（`0`-`9`，預設 `6`）。
- `img generate` 使用 `--size WIDTHxHEIGHT` 時不可同時指定 `--aspect-ratio` 或 `--area`；`--stream` 不可與 `--response-format b64_json` 併用。
