---
name: asset-pipeline
description: Fase 3A del harness v1.3. Opera el servidor MCP de Blender para crear kits modulares 3D, props de gameplay, cosméticos de economía y renders 2D de UI cumpliendo presupuestos de Roblox, y actualiza .agents/state.json.
---

# Skill: `/asset-pipeline` (Producción 3D y Renders con MCP de Blender → Roblox)

1. **Detección e Inspección:**
   - Lee `.agents/rules/level-design-and-3d.md`, `~/.gemini/config/skills/roblox-dev-skill/references/file-formats-and-assets.md` y `docs/specs/asset-manifest.md`.
   - Detecta las herramientas disponibles del **servidor MCP de Blender** activo en el entorno.
2. **Construcción y Soporte Multi-Área en Blender:**
   - **Map Design:** Modela piezas modulares encastrables en grilla (`4/8/16 studs` → múltiplos de `1.12 m / 2.24 m / 4.48 m`), *Hero Landmarks* y props ambientales.
   - **Gameplay:** Añade *Empties* / puntos de anclaje (`GripAttachment`, `MuzzlePoint`, `HitboxCenter`, `PromptOrigin`) para evitar offsets mágicos en Luau.
   - **Economy / Live-Ops:** Modela mascotas, huevos/cápsulas gacha, cosméticos VIP y pedestales de tienda con siluetas atractivas y bajo conteo poligonal.
   - **UI / Mobile:** Renderiza íconos 2D `.png` transparentes (`512×512`, iluminación de 3 puntos) en `assets/exports/icons/` para evitar abuso de `ViewportFrame` en móviles, o genera variantes LOD `< 1,000 tris`.
3. **Auditoría Técnica en Blender Antes de Exportar:**
   - Verificar conversión `1 stud = 0.28 m`, pivote en base/esquina de grilla, `Apply All Transforms` (`Scale = (1, 1, 1)`, `Rotation = (0, 0, 0)`), normales hacia afuera y caras internas eliminadas.
   - Confirmar que ninguna malla supere su presupuesto de triángulos (`≤ 600` micro-props, `≤ 1,500` modulares, `≤ 5,000` hero assets; límite duro Roblox: `20,000` tris).
   - Exportar `.fbx` (`-Z Forward`, `Y Up`) o `.glb` en `assets/exports/`.
4. **Registro en Catálogo Luau y Documentación:**
   - Actualizar `src/ReplicatedStorage/Assets/Catalog.luau` (`--!strict`, sellado con `table.freeze`) con dimensiones, `AssetId` (si ya fue subido vía Studio Importer u Open Cloud Assets API), `CollisionFidelity` y lista de `Attachment`s.
   - Documentar el resumen de conteo de triángulos y texturas en `docs/architecture/asset-pipeline.md`.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.3)
Al finalizar, actualiza `.agents/state.json` preservando campos existentes y estableciendo:
- `harness_version`: `"1.3"`
- `checks.asset_budget`: `"pass"` (si todos los modelos cumplen escala, transforms y presupuesto de tris) o `"fail"`
- `artifacts.asset_pipeline`: `"docs/architecture/asset-pipeline.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/asset-pipeline"`
