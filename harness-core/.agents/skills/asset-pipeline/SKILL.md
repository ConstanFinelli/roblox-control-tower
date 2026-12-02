---
name: asset-pipeline
description: Fase 3A del harness v1.3. Opera antigravity-blender-mcp v3 (QUAD_VIEW, BVHTree, Geometry Nodes, Poly Haven CC0, Cycles bake_maps e import_export_asset) para producir kits 3D, props, cosméticos e íconos UI 2D para Roblox, actualizando .agents/state.json.
---

# Skill: `/asset-pipeline` (Producción 3D con `antigravity-blender-mcp` v3 → Roblox)

1. **Paso 0 y Conexión WS (`ws://127.0.0.1:9876`):**
   - Lee `.agents/rules/level-design-and-3d.md`, `~/.gemini/config/skills/roblox-dev-skill/references/file-formats-and-assets.md`, `docs/specs/asset-manifest.md` y las skills de `antigravity-blender-mcp` (`blender-spatial-modeling`, `blender-game-pipeline`, `blender-materials-lighting`, `blender-geometry-nodes`).
   - Ejecuta **`get_scene_graph`** para verificar conexión y guarda un snapshot inicial con **`scene_checkpoint(action="SAVE_SNAPSHOT", name="pre_asset_pipeline")`**.

2. **Modelado Espacial en Metros (Z-up en Blender, `1 stud = 0.28 m`):**
   - **Map Design:** Construye kits modulares (`1.12 m / 2.24 m / 4.48 m` = `4 / 8 / 16 studs`), *Hero Landmarks* y arreglos paramétricos con Geometry Nodes (`ng.interface.new_socket`).
   - **Gameplay:** Modela armas, vehículos, trampas o enemigos con hijos `EMPTY` nombrados (`GripAttachment`, `MuzzlePoint`, `HitboxCenter`, `PromptOrigin`).
   - **Economy:** Modela mascotas, cápsulas gacha, cosméticos VIP y pedestales usando `execute_bpy` (`bmesh` + `L.bevel` + `L.shade_smooth` + `L.mat`) y `modify_geometry`.

3. **Auditoría `BVHTree` + Loop Visual Multimodal (`QUAD_VIEW`):**
   - Ejecuta `transform_objects(..., snap_to_ground=true, apply_transforms=true)`.
   - Si el conteo supera el presupuesto móvil, optimiza con `modify_geometry(operation="DECIMATE", apply=true)` y revisa la malla con `capture_viewport(mode="WIREFRAME", focus_object="...")`.
   - Llama **`inspect_object(object_name="...", check_overlaps=true)`** y confirma `has_unapplied_scale == false`, `is_floating == false` y triángulos dentro del rango permitido (`≤ 600` micro-props, `≤ 1,500` modulares, `≤ 5,000` hero).
   - Llama **`capture_viewport(mode="WORKBENCH", angle="QUAD_VIEW", focus_object="...")`** y corrige cualquier desproporción o interpenetración vista en Front/Right/Top/Perspective.

4. **Texturizado PBR (`SurfaceAppearance`) y Renders 2D para UI:**
   - Para materiales PBR complejos o de `polyhaven_asset`, hornea con **`bake_maps(object_name="...", bake_types=["DIFFUSE", "NORMAL", "ROUGHNESS", "METALLIC"], output_dir=".../assets/exports/textures", resolution=1024, auto_uv=true)`**.
   - Para íconos 2D de tienda/inventario (`ui-dev` / `mobile-ui-dev`), activa transparencia de film (`scene.render.film_transparent = True`), ilumina con `setup_lighting_hdri(preset="THREE_POINT")` y renderiza con **`capture_viewport(mode="EEVEE", angle="PERSPECTIVE", focus_object="...", resolution=512, output_path=".../assets/exports/icons/<AssetKey>.png")`**.

5. **Exportación Selectiva y Catálogo `--!strict`:**
   - Exporta cada pieza con **`import_export_asset(action="EXPORT", format="FBX", file_path=".../assets/exports/<AssetKey>.fbx", object_names=[...], apply_modifiers=true)`** (sin rotar 90° manualmente; el exportador convierte Z-up a Y-up de Roblox).
   - Registra dimensiones, `CollisionFidelity`, `Attachment`s y `AssetId`s en `src/ReplicatedStorage/Assets/Catalog.luau` (`table.freeze`) y el resumen de triángulos/texturas en `docs/architecture/asset-pipeline.md`.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.3)
Al finalizar, actualiza `.agents/state.json` preservando campos existentes y estableciendo:
- `harness_version`: `"1.3"`
- `checks.asset_budget`: `"pass"` | `"fail"`
- `artifacts.asset_pipeline`: `"docs/architecture/asset-pipeline.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/asset-pipeline"`
