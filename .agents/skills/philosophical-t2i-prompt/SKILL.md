---
name: philosophical-t2i-prompt
description: Use when rewriting, expanding, or enriching a short text-only image prompt into a physically grounded, visually cohesive text-to-image prompt for any image generator. Triggers on "philosophical prompt rewrite", "triadic prompt", "phenomenology prompt", "figure-ground prompt", "four causes prompt", "三維哲學擴寫", "哲學改寫 prompt", "現象學擴寫", "四因說擴寫", "圖地關係擴寫".
---

# Philosophical Text-to-Image Prompt Rewrite

## Overview

Expands an underspecified text-only image idea through three complementary philosophical lenses—**Husserl's Intentionality & Horizon**, **Aristotle's Four Causes**, and **Gestalt Figure-Ground**—to eliminate floating subjects, flat textures, and missing lighting logic.

**Output order is fixed:** output the **3-Dimension Philosophical Breakdown Table** first, followed immediately by the **Final Single-Paragraph English Prompt**.

## When to Use

- Expanding short, abstract, or under-described text-to-image ideas for any T2I model (MiniMax-H3-Image, Flux, Midjourney, Imagen, SDXL).
- Fixing prompts that produce plastic textures, disconnected backgrounds, or weak subject separation.
- **Not** for image-to-image editing with reference images (`--attach`).

## The Three Completion Lenses

| Lens | Elements | Completion Logic |
| :--- | :--- | :--- |
| **Phenomenology** *(Husserl)* | **Noema** (焦點核心)<br>**Internal Horizon** (內視域)<br>**External Horizon** (外視域) | Anchor the core subject & action (Noema), fill in micro-textures & structural parts implied by the subject (Internal), and extend ambient light, spatial bounds & off-frame continuity (External). |
| **Four Causes** *(Aristotle)* | **Matter** (質料)<br>**Form** (形式)<br>**Force** (動力)<br>**Telos** (目的) | Expand across four physical dimensions: surface materiality & wear (Matter), geometry, framing & camera angle (Form), directional light, gravity, wind or motion (Force), and narrative medium or aesthetic genre (Telos). |
| **Figure-Ground** *(Gestalt)* | **Figure** (圖 / 主體)<br>**Ground** (地 / 背景場域)<br>**Separation** (邊界分離) | Derive background tonal/color contrast from the subject's palette and luminance, then specify depth-of-field falloff, atmospheric haze, or rim lighting to cleanly separate silhouette from ground. |

## Output Contract

Every rewrite MUST produce two parts in this exact order:

### 1. 3-Dimension Philosophical Breakdown Table

Fill every row concretely without altering the user's original intent:

| 哲學維度 | 核心要素 | 畫面補全展開 |
| :--- | :--- | :--- |
| 現象學 (Intentionality & Horizon) | 焦點核心 (Noema) | `<core subject, pose, or event>` |
| 現象學 (Intentionality & Horizon) | 內視域 (Internal Horizon) | `<micro-textures, construction, subtle surface details>` |
| 現象學 (Intentionality & Horizon) | 外視域 (External Horizon) | `<surrounding light, spatial boundaries, off-frame hints>` |
| 亞里斯多德四因說 (Four Causes) | 質料 (Matter) | `<physical materials, wear, patina, tactile properties>` |
| 亞里斯多德四因說 (Four Causes) | 形式 (Form) | `<composition, lens/angle, proportions, spatial order>` |
| 亞里斯多德四因說 (Four Causes) | 動力 (Force) | `<light direction/intensity, motion, gravity, wind, steam>` |
| 亞里斯多德四因說 (Four Causes) | 目的 (Telos) | `<medium, genre, visual mood, narrative purpose>` |
| 格式塔圖地關係 (Figure-Ground) | 圖 (Figure) | `<subject luminance, key colors, focal edge character>` |
| 格式塔圖地關係 (Figure-Ground) | 地 (Ground) | `<contrasting background layers, complementary tone/hue>` |
| 格式塔圖地關係 (Figure-Ground) | 邊界分離 (Separation) | `<rim light, shallow DoF bokeh, atmospheric separation>` |

### 2. Final Single-Paragraph English Prompt

Synthesize all 10 elements into **one unformatted natural English paragraph** (no headings, bullet lists, or tag soup).
- Retain the **exact wording and original language** of any text rendered inside the image.
- Keep physical logic unified—never bolt on contradictory lighting or mediums.

## CLI Usage (`img rewrite`)

This framework is wired into `img` as a built-in rewrite type:

```bash
img rewrite --type philosophical-t2i-prompt -p "雨夜中的古老銅製懷錶"
img rewrite --type philosophical-t2i-prompt -p "雨夜中的古老銅製懷錶" --json
```

When passing the resulting `expanded_caption` to `img generate`, disable backend double-rewriting:

```bash
img generate -p "<expanded_caption>" --aspect-ratio <W:H> --disable-prompt-enhanced
```

## Example

**Input:** `雨夜中的古老銅製懷錶`

| 哲學維度 | 核心要素 | 畫面補全展開 |
| :--- | :--- | :--- |
| 現象學 (Intentionality & Horizon) | 焦點核心 (Noema) | 停放在潮濕石階上的敞開式古老銅製懷錶 |
| 現象學 (Intentionality & Horizon) | 內視域 (Internal Horizon) | 琺瑯錶盤的細微冰裂紋、藍鋼指針、鉸鏈磨損痕與齒輪微光 |
| 現象學 (Intentionality & Horizon) | 外視域 (External Horizon) | 雨絲斜落、積水倒映街燈暖暈、畫外延伸的濕冷石板巷弄 |
| 亞里斯多德四因說 (Four Causes) | 質料 (Matter) | 氧化青銅錶殼、凝結水珠的玻璃錶蓋、粗糙吸水的深色花崗岩 |
| 亞里斯多德四因說 (Four Causes) | 形式 (Form) | 微距低角度三分法構圖、85mm 鏡頭淺景深、斜向引導線 |
| 亞里斯多德四因說 (Four Causes) | 動力 (Force) | 雨滴撞擊水窪濺起的微觀水花、遠處側逆暖光穿過雨霧的折射 |
| 亞里斯多德四因說 (Four Causes) | 目的 (Telos) | 寫實電影感 35mm 靜物攝影，傳達時間凝固與雨夜孤寂感 |
| 格式塔圖地關係 (Figure-Ground) | 圖 (Figure) | 暖黃銅與象牙白錶盤形成中高明度暖色焦點 |
| 格式塔圖地關係 (Figure-Ground) | 地 (Ground) | 深藍灰調的濕暗石階與失焦冷色雨夜背景場域 |
| 格式塔圖地關係 (Figure-Ground) | 邊界分離 (Separation) | 沿著錶殼金屬邊緣勾勒的琥珀色輪廓光與 f/1.8 背景散景虛化 |

**Final Prompt:**
An open antique brass pocket watch rests on rain-slicked dark granite steps at night, captured in a low-angle 85mm macro 35mm film still. Up close, the oxidized bronze casing shows fine patina and worn hinges, while fine hairline crazing crosses the ivory enamel dial beneath blued-steel hands and water droplets beading on the domed glass. Driving rain streaks diagonally through the air, sending tiny splashes across a shallow puddle that reflects the warm amber glow of an out-of-frame streetlamp down a wet cobblestone alley. Set against a deep cool slate-blue background with soft f/1.8 bokeh, the warm metallic watch stands out sharply with a crisp golden rim light tracing its bezel and open lid, evoking quiet temporal stillness.

## Common Mistakes

| Mistake | Fix |
| :--- | :--- |
| Skipping table rows or merging Force/Telos | Always complete all 10 elements before writing the paragraph |
| Writing the final prompt as comma-separated tags (`8k, masterpiece`) | Write one cohesive, natural English paragraph |
| Letting background match subject brightness and hue | Explicitly invert luminance or color temperature in Ground + add Rim Light/DoF |
| Translating text inside the image | Preserve rendered sign/label text verbatim in its original language |
