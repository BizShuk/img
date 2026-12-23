# 術語表 (Terminology)

本檔是 `img` 領域名詞的單一定義來源。程式碼、文件與 skill 用到這些詞時，
一律以此處的定義為準。

## 格式與容器 (Formats and Containers)

| 詞 | 定義 |
| :--- | :--- |
| `Format` | 本工具認得的影像格式：`jpeg`、`png`、`webp`、`gif`、`tiff`、`heic`、`avif`、`svg` |
| `encodable` | 能作為 `convert -f` 或 `rule.to_type` 輸出的格式：`jpeg`、`png`、`webp`、`heic`、`avif`、`tiff` |
| `decodable` | 能讀進來的格式：上列全部（`gif` 與 `svg` 只當來源） |
| `ftyp` | ISO BMFF（HEIC / AVIF）的第一個 box，帶 major brand 與相容品牌清單，用來區分 `heic` 與 `avif` |
| `mismatch` | 副檔名指涉的格式與實際內容判定的格式不一致 |
| `container` | 包住壓縮影像資料的檔案結構。PNG 是 chunk 串列，WebP 是 RIFF，JPEG 是 marker 串列，HEIC/AVIF 是 ISO BMFF |
| `eXIf` | PNG 存放 EXIF 的 chunk 名稱 |

## 影像屬性 (Image Properties)

| 詞 | 定義 |
| :--- | :--- |
| `pixels` | 寬乘高的總像素數，不是檔案大小 |
| `color model` | 像素的色彩表示法：`RGBA`、`NRGBA`、`RGB`、`YCbCr`、`Gray`、`Palette` 等 |
| `bit depth` | 每個色彩通道的位元數 |
| `alpha` | 透明通道。轉 JPEG 時會先壓到白底 |
| `orientation` | EXIF tag `0x0112`，值 1-8。1 為正立，5-8 會交換長寬。`0` 表示檔案未帶此資訊 |
| `frames` | 動畫張數。靜態圖為 `1` |
| `brightness` | 解碼像素的 Rec. 709 相對亮度平均值，範圍 `0` 到 `1`。完全透明的像素不計入。由 `content` 回報，`analyze` 不算 |
| `dominant color` | 解碼後取樣像素量化出的主色，以 `#rrggbb` 與占比表示。由 `content` 回報 |

## 尺寸調整 (Resize)

| 詞 | 定義 |
| :--- | :--- |
| `fit` | 等比縮放到完全落在目標框內。輸出至多等於框，比例不變 |
| `cover` | 等比縮放到填滿目標框，超出的部分置中裁掉。輸出正好等於框，比例不變 |
| `exact` | 直接拉伸到指定尺寸。輸出正好等於框，允許變形 |
| `scale` | 按倍率縮放，與 `width` / `height` 互斥 |
| `allow_upscale` | 把小於目標的來源放大。預設為 `false`，需明確啟用 |
| `flatten` | 把帶 alpha 的影像疊到不透明白底上。轉 JPEG 時必做 |

## 拼貼 (Collage)

| 詞 | 定義 |
| :--- | :--- |
| `collage` | 把多張影像依順序排成一張圖 |
| `arrangement` | 格子的欄與列: `grid` (接近正方形), `horizontal` (一列), `vertical` (一行), 或 `CxR` (欄 x 列) |
| `ratio` | 畫布長寬比 `W:H`, 例如 `16:9` |
| `cell` | 單張來源在格子裡的放法: `cover` 填滿並置中裁切, `fit` 整張放進格子並留白 |
| `gap` | 格子之間的像素間距 |
| `margin` | 格子外側到畫布邊緣的像素 |

## 規則與日誌 (Rules and Audit Logs)

| 詞 | 定義 |
| :--- | :--- |
| `rule` | `settings.json` 中 `rules[]` 的單一自動化轉檔設定 |
| `retain_original` | 轉檔成功後是否保留來源檔案（預設 `true`；`false` 則刪除或搬移至 `archive_dir`） |
| `audit log` | 寫入 `~/.config/img/logs/convert-YYYY-MM-DD.jsonl` 的單檔轉檔路徑紀錄，預設最多保留 30 天 |
