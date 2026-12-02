---
name: map-design
description: Fase 2B/3A del harness v1.3. Diseña la arquitectura espacial del mapa, sightlines, tiempos de recorrido, blockout/greybox y el manifiesto modular de modelos 3D, actualizando .agents/state.json.
---

# Skill: `/map-design` (Diseño Espacial, Greyboxing y Manifiesto de Modelos)

1. **Lectura previa obligatoria:** Lee `docs/gdd.md`, `docs/plans/iteration-{N}.md`, `.agents/rules/level-design-and-3d.md` y `~/.gemini/config/skills/roblox-dev-skill/references/performance-optimization.md`.
2. **Diseño de Layout Espacial (`docs/specs/map-layout.md`):**
   - Define zonas (Spawn/Safe Zone, Hub Social/Monetización, Arena/Circuito/Biomas) con dimensiones exactas en **studs** (`1 stud = 0.28 m`) y tiempos de recorrido a `WalkSpeed = 16 studs/s`.
   - Verifica métricas ergonómicas: puertas `≥ 8×11 studs` (mín. `6×9`), pasillos multijugador `14–20 studs`, techos `≥ 14–18 studs`, desniveles de salto estándar `≤ 6 studs`, proporción de suelo despejado `≥ 60%`.
   - Traza **Sightlines y Oclusión** (quiebres visuales cada `150–250 studs` para favorecer `StreamingEnabled`) y ubica **1–3 Landmarks ("Weenies")** visibles desde el spawn.
   - Define atmósfera e iluminación (`Lighting`, `Atmosphere`, contraste visual entre suelo caminable, interactuables y peligros).
3. **Manifiesto de Modelos (`docs/specs/asset-manifest.md`):**
   - Descompón el mapa bajo enfoque **Kit-First (Modular)** en grilla de `4 / 8 / 16 studs`.
   - Para cada modelo requerido especifica: `AssetKey`, categoría (`ModularKit` | `HeroLandmark` | `Prop` | `GameplayInteractive` | `CosmeticEconomy` | `UIViewport`), dimensiones en studs y metros, ubicación del pivote, presupuesto máximo de triángulos, `CollisionFidelity` (`Box` / `Hull`) y `Attachment`s requeridos.
4. **Blockout / Greybox Inicial:**
   - Si el juego es `code-only` / procedural, implementa o actualiza el generador de greybox semántico (`--!strict`) en `src/ReplicatedStorage/Modules/World/` o `src/ServerScriptService/World/` usando primitivas ancladas (`Anchored = true`) con colores de lectura clara antes de reemplazar por mallas finales.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.3)
Al finalizar, actualiza `.agents/state.json` preservando campos existentes y estableciendo:
- `harness_version`: `"1.3"`
- `phase`: `"2b-map-design"` (si precede a la ejecución 3A) o mantiene `"3a-execution"`
- `phase_label`: `"Diseño de Mapa & Blockout"`
- `checks.map_audit`: `"pass"` (si cumple métricas en studs, sightlines y manifiesto modular) o `"fail"`
- `artifacts.map_layout`: `"docs/specs/map-layout.md"`
- `artifacts.asset_manifest`: `"docs/specs/asset-manifest.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/map-design"`
