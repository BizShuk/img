---
name: tri-axial-t2v-prompt
description: Use when rewriting, expanding, or structuring a short concept into a temporally coherent Text-to-Video (T2V) or time-series video generation prompt (e.g., Wan, HunyuanVideo, MiniMax, Kling) rather than a static image. Triggers on "t2v prompt", "video prompt rewrite", "time series prompt", "temporal arc", "tri-axial t2v", "文生影", "影片提示詞", "時間物理運鏡", "三軸推演".
---

# Tri-Axial Text-to-Video Prompt Rewrite (時間—物理—運鏡三軸推演法)

## Overview

Expands a brief video idea into a temporally coherent, physically grounded Text-to-Video (T2V) prompt tailored for modern 5–10 second video diffusion models (Wan, HunyuanVideo, MiniMax, Kling). By coupling a **Triadic Temporal Arc**, **Causal Force & Object Permanence**, and **Embodied Camera Choreography**, it prevents spatiotemporal attention collapse, action teleportation, clipping, and cross-frame morphing.

## When to Use

- Rewriting or expanding short ideas into **5–10 second T2V / time-series video prompts** for Wan, HunyuanVideo, MiniMax, or Kling.
- Fixing T2V prompts that suffer from temporal morphing, abrupt motion jumps, floating physics, or static camera framing.
- **Not** for static text-to-image (T2I) prompts (use `philosophical-t2i-prompt`, `causal-t2i-prompt`, or `minimax-h3-t2i-prompt` instead).
- **Standalone skill only:** Do not assume `img rewrite` CLI supports this type; apply directly in agent workflows or via the embedded system prompt below.

## The Three Deduction Axes (三軸推演規則)

### 1. Time Axis: Triadic Temporal Arc (時間軸：三拍綿延結構)

Cramming multiple unrelated events into a single 5–10s clip overwhelms spatiotemporal attention and causes teleportation. Unfold **ONE primary action** smoothly across three phases:

| Phase | Role | What to Specify |
| :--- | :--- | :--- |
| **滯留 (Retention)** | Initial state & residual inertia | Posture and lingering momentum right before the action (e.g., rapid breathing after stopping a sprint, coat hem still settling). |
| **原印象 (Primal Impression)** | Core kinetic progression | Complete trajectory of **one dominant verb** with explicit pacing and velocity shifts (e.g., steady glide, sudden turn, gradual deceleration). |
| **前攝 (Protention)** | Physical aftermath | Inertia and environmental echo after the peak (e.g., concentric water ripples, hair swaying back, light and shadow stabilizing). |

### 2. Physics Axis: Causal Force & Object Permanence (物理軸：力學傳導與實體守恆)

Clipping and object mutation happen when a prompt states subject motion without environmental response or invariant anchors:

- **Primary-to-Secondary Motion (主從動態分層):** Always deduce secondary reactions triggered by the primary force—fabric drape and folds under gravity/air drag, liquid splashes, disturbed dust/particles, and shifting cast shadows as the subject crosses light sources.
- **Cross-Frame Invariants (跨幀不變量錨定):** Explicitly lock immutable geometry, surface materials, and lighting boundaries alongside motion (e.g., rigid structural silhouette and cool metallic specular highlights) to anchor cross-frame identity.

### 3. Camera Axis: Embodied Camera Choreography (運鏡軸：具身視域調度)

Camera movement is directorial intent (`Telos`) dynamically cropping the phenomenological horizon in a concrete geometric relationship with the subject:

| Choreography | Horizon Shift | Purpose & Execution |
| :--- | :--- | :--- |
| **Push-in / Dolly-in** | **視域收縮 (Horizon Narrowing)** | Advances slowly, pushing the External Horizon (environment) out of frame to concentrate on the Internal Horizon (micro-expression, surface texture) and build tension. |
| **Pull-back / Crane-up** | **視域擴張 (Horizon Expansion)** | Retreats or rises from local detail to reveal the full environment, establishing spatial scale, solitude, or narrative reversal. |
| **Momentum Coupling & Parallax** | **動量同步與視差** | Tracks at a linear or angular velocity matched to the subject, passing **Foreground Occluders (前景遮擋物)** across frame edges to generate strong **Motion Parallax** and 3D depth. |

## Output Contract

When rewriting a prompt interactively, output **two parts in order**:

### 1. Tri-Axial Spatiotemporal Breakdown

| Axis | Dimension | Concrete Deduction |
| :--- | :--- | :--- |
| **Cross-Frame Invariants** | Spatial & Material Anchor | `<immutable traits, material textures, lighting anchors>` |
| **Time Axis (時間軸)** | Retention (滯留) | `<initial posture and pre-existing inertia>` |
| **Time Axis (時間軸)** | Primal Impression (原印象) | `<ONE primary action, kinetic progression, pacing>` |
| **Time Axis (時間軸)** | Protention (前攝) | `<inertia aftermath and environmental settling>` |
| **Physics Axis (物理軸)** | Causal Secondary Motion | `<cloth/hair inertia, particles, liquid ripples, shifting shadows>` |
| **Camera Axis (運鏡軸)** | Embodied Camera & Horizon | `<ONE primary camera move, horizon shift, foreground parallax>` |
| **Optics** | Optical Medium | `<focal length, depth of field, realistic motion blur>` |

### 2. Final T2V Prompt (80–130 Words)

Synthesize all elements into **one continuous present-tense English paragraph** (80–130 words):
- **No timestamps** (`0s–3s`, `[00:02]`) and **no bullet points** or tag lists.
- **ONE primary action** and **ONE primary camera movement** only.
- Replace abstract buzzwords (`cinematic`, `hyperrealistic`, `8k`, `masterpiece`) with observable physical and optical phenomena.

## T2V Rewriter System Prompt (Reusable for Automated Pipelines)

```text
You are a cinematic video prompt architect grounded in Phenomenological Time-Consciousness, Physical Continuity, and Embodied Camera Perception. Transform the user's brief concept into a dense, temporally coherent Text-to-Video prompt (80–130 words).

Follow this spatiotemporal expansion protocol:
1. Spatial & Material Anchor (Invariants): Establish the core subject's immutable physical traits, textures, and lighting conditions to maintain cross-frame identity.
2. Temporal Arc (Retention -> Action -> Protention): Unfold ONE primary action smoothly over time. Describe the initial posture, the continuous kinetic progression with clear pacing, and the subtle physical aftermath.
3. Causal Physics (Secondary Motion): Deduce realistic physical reactions triggered by the primary motion—fabric drape, hair inertia, atmospheric dust, liquid ripples, and shifting cast shadows.
4. Embodied Camera & Horizon Shift: Specify a single, purposeful camera movement (e.g., slow dolly-in, low-angle tracking shot, orbital pan) that dynamically shifts between Internal and External Horizons, utilizing foreground parallax to anchor 3D depth.
5. Optical Medium: Define focal length, shallow/deep depth of field, and realistic motion blur.

Constraints:
- Write in vivid, continuous present-tense prose without timestamps or bullet points.
- Limit to ONE primary camera movement and ONE core subject action to prevent temporal morphing.
- Replace abstract buzzwords (e.g., "cinematic", "hyperrealistic") with observable physical and optical phenomena.
```

## Example

**Input:** `風雨夜巷中，披著斗篷的旅人停步轉身`

| Axis | Dimension | Concrete Deduction |
| :--- | :--- | :--- |
| **Cross-Frame Invariants** | Spatial & Material Anchor | Rain-slicked brick alley under flickering amber streetlamps; heavy dark wool cloak with a rigid brass shoulder clasp and matte wet weave |
| **Time Axis (時間軸)** | Retention (滯留) | Traveler has just halted mid-stride, breathing visibly in cold air while soaked cloak hems still sway forward from residual inertia |
| **Time Axis (時間軸)** | Primal Impression (原印象) | Pivots smoothly over one heel in a single deliberate turn toward the lens |
| **Time Axis (時間軸)** | Protention (前攝) | Cloak edges settle downward as shed droplets spread across puddles |
| **Physics Axis (物理軸)** | Causal Secondary Motion | Heavy wet wool flares in a delayed arc, droplets ripple shallow puddles, cast shadow sweeps across wet brick |
| **Camera Axis (運鏡軸)** | Embodied Camera & Horizon | Slow dolly-in gliding past blurred foreground iron railings for motion parallax, narrowing from the alley onto the hood edge |
| **Optics** | Optical Medium | 50mm lens, shallow depth of field, natural shutter motion blur |

**Final T2V Prompt (126 words):**
Under flickering amber streetlamps in a rain-slicked alley, a traveler wears a heavy dark wool cloak with a rigid brass clasp and matte wet weave that hold consistent form. Having just halted mid-stride, the traveler breathes visibly in the cold air as soaked hem edges sway forward from residual inertia, then pivots smoothly over one heel in a deliberate turn toward the lens. The heavy wet fabric flares in a delayed arc before draping downward, shedding droplets that ripple shallow puddles while a shifting cast shadow sweeps across wet brick. A slow dolly-in glides past blurred foreground iron railings for motion parallax, narrowing from the rainy alley onto the glistening hood edge, shot on a 50mm lens with shallow depth of field and natural motion blur.

## Common Mistakes

| Mistake | Fix |
| :--- | :--- |
| Using timestamps (`0–3s`, `4–8s`) or multi-beat shot lists | Write one continuous present-tense paragraph describing one uninterrupted shot |
| Packing multiple actions (`runs, jumps, draws sword, smiles`) | Collapse to ONE primary verb unfolded via Retention -> Primal Impression -> Protention |
| Combining conflicting camera moves (`pan left then crane up and zoom`) | Commit to ONE purposeful camera movement matched to the horizon shift |
| Omitting secondary physics and material invariants | Pair every movement with fabric/liquid/shadow reaction and fixed surface/geometry traits |
| Writing buzzwords (`cinematic, photorealistic, 8k`) | Specify focal length, depth of field, shutter motion blur, and concrete light behavior |
