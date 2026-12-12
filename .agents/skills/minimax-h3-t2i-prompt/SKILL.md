---
name: minimax-h3-t2i-prompt
description: Use when expanding, rewriting, or clarifying a short text-only image request into a detailed prompt for MiniMax-H3-Image or img generate without reference images. Triggers on "expand image prompt", "rewrite prompt for MiniMax-H3", "擴寫生圖 prompt", "改寫圖片提示詞", "純文字生圖擴寫", "MiniMax-H3-Image prompt".
metadata:
  source: https://github.com/pytraveler/minimax-h3-prompt-rewriter-comfyui
  status: experimental
---

# MiniMax-H3 Text-to-Image Prompt Expansion

## Overview

Expands a short text-only image request (any language) into a structured English prompt and integer aspect ratio matching MiniMax-H3-Image expectations.

**Root Source Reference:** <https://github.com/pytraveler/minimax-h3-prompt-rewriter-comfyui>
- Prompt contract & canvas math: `minimax_h3_rewriter/image_prompt.py` (`SYSTEM_PROMPT`, `request_parts`, `read_expansion`, `read_ratio`, `canvas`, `MAX_PROMPT`)
- API JSON schema: `minimax_h3_rewriter/image_api_writer.py`
- Server-side endpoint: `minimax_h3_rewriter/image_context_ir.py` (`/v1/h3_image_context_ir`)
- P-H3 upsampler format: `minimax_h3_rewriter/ph3_prompt.py`

## When to Use

- Text-to-image requests with **zero reference images** (`<= 32,000` input characters).
- **Not** for image editing (`--attach` or `<Picture N>`), which requires the upstream `EDIT_RULES` path.

## Output Contract

Return a JSON object containing only these two fields (no extra commentary or headings):

```json
{
  "expanded_caption": "<one unformatted English paragraph>",
  "aspect_ratio": "<integer W:H>"
}
```

- **`expanded_caption`**: One unformatted natural English paragraph (no headings, lists, or markdown). Clarify visible details, spatial relationships, framing, lighting, colors, and materials without altering intent. Retain the **exact wording and original language** of any text rendered inside the image.
- **`aspect_ratio`**: Single integer `W:H` (`1 <= W, H <= 300`, within `1:3` to `3:1`). Keep a user-specified ratio; choose one fitting ratio when `auto`.

## Canvas Math & `img generate` Handoff

From `image_prompt.py` (`AREA_SIDES` = `1K`: 1024, `2K`: 2048, `4K`: 4096):
- `width = round(side * sqrt(W / H) / 32) * 32`, `height = round(side * sqrt(H / W) / 32) * 32`
- Explicit canvas bounds: edges divisible by `32`, pixels `655,360` to `20,000,000`, ratio `1:3` to `3:1`.

When calling `img generate`, pass the expanded caption with `--disable-prompt-enhanced` (which requires explicit `--aspect-ratio` or `--size`) to avoid double-rewriting:

```bash
img generate -p "<expanded_caption>" --aspect-ratio <W:H> --disable-prompt-enhanced
```

## Upstream T2I Methods Reference

| Upstream Path | Input Shape | Output |
| :--- | :--- | :--- |
| Local CLIP / API Writer / Local GGUF (`image_prompt.py`) | `SYSTEM_PROMPT` + `Target aspect ratio` + JSON-escaped `User instruction` | JSON `{expanded_caption, aspect_ratio}` |
| MiniMax Context IR (`image_context_ir.py`) | `POST /v1/h3_image_context_ir` with `{"model":"MiniMax-H3-Image","prompt":"..."}` | JSON `{revised_prompt, aspect_ratio}` |
| P-H3 Prompt Writer (`ph3_prompt.py`) | `Aspect ratio: <ratio>\nRequest: <prompt>` | Plain English caption |

## Example

**Input:** `Rainy neon ramen stall at night with sign "夜鳴", 16:9`

**Output:**

```json
{
  "expanded_caption": "At night during a steady downpour, a small wooden street ramen stall glows warmly beneath a corrugated metal awning on a rain-slicked city sidewalk. A weathered hanging lantern and glowing acrylic signboard above the counter clearly display the characters \"夜鳴\" in bold dark lettering. Steam rises from simmering broth pots behind a curtained noren doorway, illuminating damp stools, wet pavement reflections, and passing silhouettes under cool cyan and magenta neon signs in the background, shot at eye level in a cinematic 35mm night photograph.",
  "aspect_ratio": "16:9"
}
```

## Common Mistakes

| Mistake | Fix |
| :--- | :--- |
| Non-English caption or bulleted list | Write one unformatted English paragraph only |
| Translating in-image text | Keep rendered text verbatim in its original language |
| Suggesting multiple ratios (`3:4` or `16:9`) | Pick one integer `W:H` ratio (`1:3` to `3:1`) |
| `--disable-prompt-enhanced` without `--aspect-ratio` | Always include `--aspect-ratio <W:H>` or `--size` |
