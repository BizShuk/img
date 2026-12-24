# img — 技術脈絡 (Technical Context)

本檔記錄套件結構、外部相依選型理由與實作慣例。功能說明、支援格式表與 CLI 用法由 [README.md](README.md) 單一擁有。

## 目錄結構 (Directory Layout)

```tree
img/
├── main.go                              # config.Default() -> defer svc.ShutdownVips() -> cmd.Execute()
├── cmd/                                 # cobra 命令層：旗標解析、設定讀取、輸出排版
│   ├── root.go                          # RootCmd，掛載 ConfigCmd、AnalyzeCmd、ContentCmd、ConvertCmd、CropCmd、CollageCmd、RunCmd、GenerateCmd、RewriteCmd
│   ├── analyze.go                       # analyze 子命令（只讀檔頭）
│   ├── collage.go                       # collage 子命令（多圖排成一張）
│   ├── content.go                       # content 子命令（解碼像素：亮度與主色）
│   ├── convert.go                       # convert 子命令
│   ├── generate.go                      # generate 子命令（MiniMax 影像生成與編輯）
│   ├── rewrite.go                       # rewrite 子命令（MiniMax Chat 提示詞擴寫與類型選擇）
│   ├── run.go                           # run 子命令（讀 rules[] 交給 svc.RunRules）
│   └── format.go                        # humanBytes / humanCount
├── config/
│   ├── config.go                        # gosdk config.Default、LogsDir()、slog 初始化
│   └── example/                         # settings.example.json 與 .env.example（`config default` 的 seed）
├── model/
│   └── rule.go                          # Rule / ResizeRule / FormatRule 設定模型
├── svc/                                 # 領域邏輯，不 import cobra 或 viper
│   ├── format.go                        # Format 列舉、能力判定、容器尺寸上限、ftyp 嗅探
│   ├── vips.go                          # cshum/vipsgen 封裝（inspect / resize / encode / decode）
│   ├── codec.go                         # DetectFormat / Decode / Encode
│   ├── meta.go                          # 容器檔頭走訪（JPEG/PNG/WebP/GIF/TIFF）
│   ├── animation.go                     # GIF disposal 合成與 WebP 動畫讀寫
│   ├── exif.go / exifembed.go / exifcompact.go # TIFF IFD 就地校正、JPEG APP1 精簡與容器嵌入
│   ├── resize.go                        # ResizeSpec 幾何比例計算與驗證
│   ├── analyze.go                       # Inspect 與 InspectAll（檔頭）
│   ├── collage.go                       # Collage（多圖排成一張）
│   ├── content.go                       # Content 與 ContentAll（解碼後的亮度與主色）
│   ├── convert.go                       # Convert / ConvertFile、原子寫入、輸入展開
│   ├── generate.go                      # Generate（MiniMax Image API 生成與編輯）
│   ├── rewrite.go                       # RewritePrompt（MiniMax Chat 提示詞擴寫）
│   ├── rule.go                          # ResolveRule：設定檔規則的驗證與轉換
│   ├── runner.go                        # 規則掃描、篩選、retain_original / archive_dir 處置
│   └── auditlog.go                      # 每日 convert-YYYY-MM-DD.jsonl 寫入與 30 天輪替清理
├── skills/img/SKILL.md                  # AI agent 使用與顯示器最佳化參考
└── docs/                                # terminology、memory
```

相依方向：`cmd -> model -> svc`，`cmd -> config`。`svc` 不依賴 `cobra`、`viper` 或 `model`。

## 外部相依 (Dependencies)

| 套件 | 用途 | 說明 |
| :--- | :--- | :--- |
| `github.com/bizshuk/gosdk` | 設定載入、`config` 子命令、`GetAppLogsDir` | 家族慣例；設定與日誌位於 `~/.config/img/` |
| `github.com/cshum/vipsgen/v2/vips` | 影像編解碼與縮放 | GObject introspection 產生的 libvips 8.18 綁定，支援 HEIC/AVIF/WebP/JPEG/PNG/TIFF/GIF |
| `golang.org/x/image` | TIFF 測試輔助解碼 | — |
| `spf13/cobra` + `spf13/viper` | CLI 與設定 | gosdk 基礎相依 |

## 關鍵設計細節 (Key Implementation Notes)

- **macOS pkg-config (`libarchive`)**：Homebrew 的 `libarchive` 為 keg-only，編譯時需帶入 `PKG_CONFIG_PATH="$(brew --prefix libarchive)/lib/pkgconfig"`（已寫入 `package.json` 的 `dev` / `test` / `build` / `install` / `lint` scripts）。
- **`vipsgen` `LoadOptions.N` 陷阱**：`jpegload_buffer` 與 `pngload_buffer` 不認得 `n` 屬性；只有多畫格動畫路徑（`animate == true`）才設定 `N: -1`，單張載入保持 `N: 0`（讓 `OptionString()` 省略該參數）。載入多格來源而只取單張時，呼叫 `SetPages(1)` 避免將標頭原始頁數當成輸出畫格數。
- **`vipsgen` `Default*Options()`**：`Bitdepth`、`Q`、`Effort` 等非指標欄位若傳 `0` 會被 `vipsgen` 視為顯式設定零值；建立儲存選項一律從 `vips.Default*Options()` 複製後再覆寫。
- **無 EXIF 來源保護**：來源不含 EXIF 時呼叫 `img.RemoveExif()` 並以 `KeepIcc` 儲存，避免 `libvips` 在 `KeepAll` 下自動補寫 `Orientation=1`。
- **原子寫入與 `retain_original`**：所有輸出先寫入同目錄暫存檔並 `os.Rename`，成功後才執行原檔刪除或搬移至 `archive_dir`；失敗或 `--dry-run` 絕不變動原檔。
- **日誌輪替**：`AuditLogger` 依當地日期寫入 `<config_dir>/logs/convert-YYYY-MM-DD.jsonl`，於每次寫入新日期檔時清除超過 `log_retention_days`（預設 30 天）的舊檔。

## 開發指南 (Development Guide)

```bash
npm run lint     # gofmt -l . && go vet ./...
npm run test     # go test -race ./...
npm run build    # bin/img
npm run install  # go install .
```
