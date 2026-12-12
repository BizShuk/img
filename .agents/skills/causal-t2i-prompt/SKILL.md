---
name: causal-t2i-prompt
description: Use when rewriting or expanding any text-to-image idea—from abstract concepts to fully specified scenes—into a physically coherent visual prompt without generic quality buzzwords or detail bloat. Triggers on "causal prompt", "causal-t2i-prompt", "visual prompt architect", "三層因果推演", "五維視覺槽位", "奧卡姆節制", "rewrite image prompt".
---

# Causal Visual Prompt Architect (T2I Rewrite)

## Overview

Expands any text-to-image input through a **Three-Layer Causal Inference Architecture** grounded in **Phenomenological Horizon** and **Aristotelian Four Causes**. Instead of stacking decorative tags, every added detail is derived as an inevitable physical consequence of the user's core seed and budgeted by input density.

## Architecture

### Layer 1: Causal Constraint Propagation (物理因果推演)

Treat the original input as a **physical seed**, not a keyword list. Deduce phenomena that *must* co-occur under physics or the scene's internal world logic:
- **Environmental chain reactions**: `"rainy night street"` → specular reflections on wet asphalt, suspended mist haloing streetlights, neon chromatic dispersion in puddles.
- **Material & temporal traces**: `"ancient library"` → dust motes suspended in light shafts, yellowed curled page edges, worn wood grain on tabletops.

### Layer 2: 5 Universal Visual Slots (五維通用視覺槽位)

Map scene-agnostic Phenomenological & Four-Causes dimensions to observable phenomena:

| Slot | Philosophical Role | Observable Visual Scope |
| :--- | :--- | :--- |
| `1. [Core & Materiality]` | Anchor (`Noema`) + Material Cause (`Internal Horizon`) | Physical composition, tactile surface texture, reflectance, wear & patina |
| `2. [Spatial Horizon]` | Formal & Spatial Cause (`External Horizon`) | Foreground occluders, midground subject, background depth, scale reference cues |
| `3. [Illumination & Atmosphere]` | Efficient Cause (Light & Medium) | Key light direction, color temperature contrast, shadow hardness, air medium (fog, smoke, refraction) |
| `4. [Kinetic & Temporal Slice]` | Efficient Cause (Motion) | Frozen instant: drifting fabric, airborne droplets, subtle motion blur |
| `5. [Optics & Medium]` | Final Cause & Optics | Focal length (wide-angle tension vs telephoto compression), depth of field, film grain or brushstroke matching tone |

### Layer 3: Ockham's Razor / Attention Budgeting (奧卡姆節制原則)

Select the expansion budget strictly from the input's observable specificity:

- **If the input already specifies subject, action, AND environment (High-Specificity)**:
  Preserve the user's subject, clothing, pose, props, and framing verbatim. Fill **only** `[Illumination & Atmosphere]`, `[Optics & Medium]`, and direct physical side-effects already implied by the stated elements (e.g., mist damping contrast). Do not invent new objects, wardrobe, or actions.
- **If the input names a concrete scene or subject without full spatial/lighting/camera specs (Partial Seed)**:
  Propagate physical consequences across all 5 slots while anchoring the original subject intact.
- **If the input expresses an abstract concept, emotion, or state (High-Abstraction, e.g., `"loneliness"`, `"passage of time"`)**:
  Anchor a grounded physical `Noema` (avoiding overused clichés unless requested), then expand all 5 slots—translating abstraction into tangible objects, light-shadow contrast, and spatial negative space.

## Output Contract

Output **two parts in order**:

1. **Budget & Slot Analysis**: State the detected density tier (`High-Specificity` | `Partial Seed` | `High-Abstraction`), then fill the budgeted slots from Layer 2.
2. **Final Prompt**: Synthesize the budgeted slots into **one unformatted natural English paragraph**.
   - Every added detail must physically or emotionally reinforce the core subject (`Noema`).
   - Describe observable visual phenomena only; omit quality buzzwords (`masterpiece`, `8k`, `ultra detailed`, `photorealistic`, `stunning`, `trending`).
   - Retain any rendered text inside the image verbatim in its original language.

## Architect System Prompt (Reusable for LLM / API Calls)

```text
You are a visual prompt architect operating on Phenomenological Horizon and Aristotelian Four Causes. Expand the user's input into a cohesive, vivid image generation prompt regardless of the scene type.

Follow this scene-agnostic expansion protocol:
1. Anchor (Noema): Preserve the user's core subject and intent without altering its meaning.
2. Material Cause (Internal Horizon): Infer tactile surface textures, physical states, and micro-details inherent to the subject.
3. Formal & Spatial Cause (External Horizon): Establish foreground, midground, and background depth, plus spatial scale cues that frame the subject.
4. Efficient Cause (Physics & Light): Deduce natural physical consequences—directional lighting, shadow quality, atmospheric particles, and frozen kinetic motion.
5. Final Cause & Optics: Specify camera focal length, depth of field, and visual medium (e.g., 35mm photography, cinematic still, oil impasto) matching the emotional tone.

Budgeting rule: If the input already specifies subject, action, and environment, keep original composition pure and enrich only Illumination, Optics, and direct physical side-effects. If the input is abstract, concretize it into specific physical objects, light contrast, and negative space across all five steps.

Constraint: Every added detail must physically or emotionally reinforce the core subject. Eliminate generic buzzwords (e.g., "masterpiece", "8k", "ultra detailed") and describe observable visual phenomena instead.
```

## Example (High-Specificity vs High-Abstraction)

**Input (High-Specificity):** `A lone cyclist in a yellow windbreaker riding uphill on a misty alpine switchback road at dawn, wide-angle shot`
- **Tier:** `High-Specificity` (subject, attire, action, setting, time, and lens already given)
- **3. [Illumination & Atmosphere]:** Low pre-sunrise cool blue ambient light in the valley, pale golden grazing light along the upper road edge, damp mist scattering light and softening distant contrast.
- **5. [Optics & Medium]:** Wide-angle 24mm editorial photograph, deep depth of field holding road curvature and rider crisp, fine natural film grain.
- **Final Prompt:** A wide-angle 24mm editorial photograph of a lone cyclist in a yellow windbreaker riding uphill along a misty alpine switchback road at dawn. Cool pre-sunrise blue shadow settles across the lower slope while pale golden first light grazes the upper curve, and damp mountain mist scatters the light to soften distant contrast. Shot with deep depth of field and subtle natural film grain, keeping the rider crisp against the sweeping ascent.

## Common Mistakes

| Mistake | Fix |
| :--- | :--- |
| Adding unrequested props/wardrobe to detailed prompts | Apply Layer 3 High-Specificity rule: touch only Illumination, Optics, and direct physical consequences |
| Using cliché symbols for abstract concepts (`hourglass` for time) | Ground `Noema` in concrete, lived physical traces (e.g., sun-bleached paint, salt-crusted timber, shifting shadow lines) |
| Writing buzzwords (`8k`, `masterpiece`, `rich textures`) | Replace with observable material physics (matte dust, specular wet film, worn grain) |
| Splitting the final prompt into bullet points or tag lists | Output one cohesive natural English paragraph |
