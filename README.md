# img — 圖片格式轉換、規則批次處理與檢視 CLI

`img` 基於 `libvips` (`cshum/vipsgen`)，在 `heic` / `avif` / `webp` / `jpg` / `png` / `tiff` 之間轉換影像並調整尺寸，也可把 `svg` 光柵化後轉出，支援透過 `settings.json` 的 `rules[]` 進行資料夾與格式/大小篩選的自動化批次轉檔（含每日輪替 30 天的轉換紀錄），也可檢視影像檔頭，或解碼像素回報亮度與主色。

## 為什麼存在 (Why)

日常處理相機 `HEIC`、截圖 `PNG` 與網頁 `WebP`/`AVIF` 時，需要同時兼顧單次命令列轉檔、給 AI agent 消費的穩定 JSON 屬性檢查，以及可排程執行的資料夾批次規則與保留原檔/轉換日誌管理。

## 支援的格式 (Formats)

| 格式 | 讀 | 寫 | 說明 |
| :--- | :---: | :---: | :--- |
| `jpg` / `jpeg` | ✅ | ✅ | 含透明通道時自動壓白底；APP1 EXIF 超過 64 KB 時自動精簡保留核心欄位 |
| `png` | ✅ | ✅ | 支援無損 compression (0-9) 與 `eXIf` chunk |
| `webp` | ✅ | ✅ | 支援 lossy / lossless / 動畫保留；單邊上限 16383 px |
| `heic` / `heif` | ✅ | ✅ | 透過 libvips / libheif 解碼與 HEVC 編碼，支援自動轉正與 EXIF |
| `avif` | ✅ | ✅ | 透過 libvips / libheif 解碼與 AV1 編碼 |
| `tiff` / `tif` | ✅ | ✅ | 支援 Deflate / lossless 編碼 |
| `gif` | ✅ | — | 含動畫；轉成 `webp` 時整段動畫都會保留 |
| `svg` | ✅ | — | 向量圖，經 librsvg 依 `width` / `height` 光柵化後轉出；不能當輸出格式 |

## 八個子命令 (Commands)

### `img analyze` — 檢視影像屬性

```bash
img analyze photo.heic
img analyze ./pics/*.png --json
```

回報：格式（由實際內容判定，副檔名不符時標示 `mismatch`）、寬 x 高、總像素數、長寬比、color model、位元深度、透明通道、EXIF orientation、動畫張數與檔案大小。只讀檔頭，不解碼像素。

### `img content` — 解碼像素，回報亮度與主色

```bash
img content photo.jpg
img content ./pics/*.png --colors 3 --json
```

解碼後回報平均亮度（`0` 到 `1`，Rec. 709）與主色（`#rrggbb` 與占比）。長邊超過 64 px 時以格點取樣。動畫只解第一格。完全透明的像素不計入。

### `img convert` — 單次或目錄轉檔

```bash
img convert photo.heic -f webp                      # 就地轉檔，輸出到原檔旁
img convert ./pics -f webp -w 3840 -H 2160 -o out/  # 批次縮圖至 4K 框內
img convert hero.png -f webp --lossless -o hero.webp
img convert photo.heic -f jpg --delete-original     # 轉檔成功後刪除原檔
```

`-q` / `--quality` 只適用 `webp`、`jpg`、`heic`、`avif`、`tiff`。目標是 `png` 時若帶了 `-q`，命令會拒絕並結束；PNG 使用 compression `0-9`（預設 `6`，由規則的 `format_options.compression` 設定）。未帶 `-q` 的 PNG 轉檔仍使用該預設。

### `img crop` — 矩形區域裁切

```bash
img crop photo.jpg --x 100 --y 50 -w 800 -H 600 -o cropped.jpg
img crop ./pics -w 512 -H 512 -f webp -o out/
img crop photo.png -w 256 -H 256 --overwrite
```

依 `--x`、`--y`（預設 `0`）與 `-w` / `--width`、`-H` / `--height`（必填）裁切指定矩形區域，並支援 `-f`、`-o`、`-q`、`--lossless`、`--no-auto-rotate`、`--strip-exif`、`--first-frame`、`--overwrite`、`--delete-original` 與 `--json`。未指定 `-f` 時沿用來源格式（或依單一輸出檔 `-o` 副檔名推斷）。

### `img collage` — 多張圖排成一張

```bash
img collage a.jpg b.jpg c.jpg -o board.webp --arrangement grid --ratio 16:9 -w 1920
img collage a.png b.png -o row.png --arrangement horizontal -w 1600 -H 800 --gap 12
img collage ./*.jpg -o page.jpg --arrangement 3x2 --cell fit --background '#111111'
```

至少兩張來源, 順序由左至右再由上至下. `--arrangement` 為 `grid` (預設), `horizontal`, `vertical`, 或 `CxR` (欄 x 列). `--ratio` 是畫布 `W:H`. 只給一邊時用比例補另一邊; 尺寸與比例都沒給時, 長邊為 `1920` 且每格是正方形. `--cell cover` (預設) 填滿格子並置中裁切, `fit` 整張放進格子. `--gap` 與 `--margin` 用 `--background` (預設 `#ffffff`, 必須不透明). 空格也用背景色. `-o` 必須是單檔; 未給 `-f` 時依副檔名決定格式. 動畫只取第一格. 來源檔一律保留.

### `img run` — 規則驅動批次轉檔

讀取 `~/.config/img/settings.json` 中的 `rules[]`，依序比對資料夾、檔名 glob pattern、來源格式 (`from_types`)、檔案大小下限 (`min_bytes`) 與像素門檻 (`min_width` / `min_height`) 執行轉換：

```bash
img config default              # 產生或合併 ~/.config/img/settings.json
img run --dry-run               # 演練匹配結果，不寫檔也不刪原檔
img run                         # 執行所有 enabled 規則
img run --rule heic-4k-webp     # 僅執行指定規則
```

每筆處理結果會以 JSONL 寫入 `~/.config/img/logs/convert-YYYY-MM-DD.jsonl`，記錄來源與目的路徑、格式、大小、尺寸與原檔處置 (`original_retained` / `original_action`)，並依 `log_retention_days`（預設 `30` 天）自動輪替清理過期紀錄。

### `img generate` — MiniMax 影像生成與參考圖編輯

讀取 `MINIMAX_API_KEY`（`~/.config/img/.env` 或環境變數），呼叫 MiniMax Image API 生成新影像；未帶 `--attach` 時呼叫 `/v1/images/generations`，帶 1–16 張 `--attach` 時呼叫 `/v1/images/edits`（支援本地檔案、URL、data URI 與 `mm_file://`）：

```bash
img generate --prompt "Sunset over Taipei 101"
img generate -p "Combine the character with the cyberpunk street" --attach char.png --attach bg.heic --aspect-ratio 16:9 -o out.png
```

支援選項包含 `--model`（預設 `MiniMax-H3-Image`）、`--n`（`1`）、`--size`（`auto`）、`--aspect-ratio`（`auto`）、`--area`（`1K`, 可用設定 `minimax_image_area` 改預設; 長寬比預設 `auto` 由內容決定）、`--output-format`（`jpeg`）、`--response-format`（`url`）、`--stream`、`--disable-prompt-enhanced`、`--rewrite`（透過 MiniMax Chat Completions 先擴寫純文字生圖提示詞並自動停用後端重複強化，搭配 `--chat-base-url` / `--chat-model` / `--chat-effort` / `--chat-temperature` / `--chat-max-tokens` / `--chat-timeout` / `--chat-reasoning-split`）、`--output` 與 `--overwrite`。

### `img rewrite` — MiniMax Chat 提示詞擴寫

透過 MiniMax Chat Completions（`/v1/chat/completions`）將簡短生圖請求擴寫為結構化提示詞：

```bash
img rewrite --type minimax-h3-t2i-prompt -p "清晨台北街頭復古咖啡店" --json
img rewrite --type philosophical-t2i-prompt -p "雨夜中的古老銅製懷錶"
img rewrite "清晨台北街頭復古咖啡店"    # 未給 --type 時在終端機互動選擇
```

目前支援類型：`minimax-h3-t2i-prompt`（輸出單段英文 `expanded_caption` 與 `1:3`–`3:1` 整數 `aspect_ratio`）與 `philosophical-t2i-prompt`（先輸出現象學／四因說／圖地關係三維哲學拆解表，再輸出單段英文 `expanded_caption`），共用 `~/.config/img/settings.json` 中的 `minimax_chat_*` 參數與 `MINIMAX_API_KEY`。

## 尺寸調整的三種語意 (Resize Semantics)

只給 `width` 或 `height` 時依原比例算出另一邊。兩邊都給時由 `mode` 決定：

| 模式 | 行為 | 輸出尺寸 |
| :--- | :--- | :--- |
| `fit`（預設） | 等比縮到完全落在框內 | 至多等於框，比例不變 |
| `cover` | 等比縮到填滿框，超出的部分置中裁掉 | 正好等於框，比例不變 |
| `exact` | 直接拉伸到指定尺寸 | 正好等於框，允許變形 |

`scale` 按倍率縮放，不能與 `width` / `height` 併用。預設不放大（`allow_upscale: false`）。

## 設定 (Configuration)

以 `img config default` 落下 `~/.config/img/settings.json`。頂層設定鍵：

| 鍵 | 預設 | 作用 |
| :--- | :--- | :--- |
| `quality` | `82` | 預設有損壓縮品質 (1-100)；不適用 `png` |
| `webp_method` | `4` | 預設 WebP 壓縮強度 (0-6) |
| `resize_mode` | `fit` | 預設縮放模式 (`fit` / `cover` / `exact`) |
| `minimax_image_base_url` | `https://api.minimax.io` | MiniMax Image API 位址 |
| `minimax_image_model` | `MiniMax-H3-Image` | `img generate` 預設模型 |
| `minimax_image_area` | `1K` | `img generate` 預設解析度等級 (`1K` / `2K` / `4K`) |
| `minimax_rewrite` | `false` | `img generate` 無 `--attach` 時預設先透過 MiniMax Chat 改寫 prompt |
| `minimax_chat_base_url` | `https://api.minimax.io` | MiniMax Chat API 位址 |
| `minimax_chat_model` | `MiniMax-M2.7` | Prompt 改寫預設模型 |
| `minimax_chat_effort` | `medium` | 推理深度 (`low` / `medium` / `high` / `xhigh` / `max`；空字串省略) |
| `minimax_chat_temperature` | `0.7` | 改寫採樣溫度 (`-1` 省略，或 `0`–`2`) |
| `minimax_chat_max_tokens` | `4096` | 改寫最大輸出 token 預算 |
| `minimax_chat_timeout_seconds` | `180` | 改寫請求逾時秒數 |
| `minimax_chat_reasoning_split` | `true` | 分離 `reasoning_content` 與最終 JSON 內容 |
| `log_level` | `info` | slog 輸出等級 |
| `log_format` | `text` | slog 格式 (`text` / `json`) |
| `log_retention_days` | `30` | 轉檔紀錄保留天數 |
| `rules` | `[...]` | 批次轉檔規則陣列 |

## 安裝 (Installation)

需先安裝系統函式庫 `libvips`：

```bash
brew install vips
npm run install
```

技術脈絡、套件結構與關鍵決策見 [AGENTS.md](AGENTS.md)。
