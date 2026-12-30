---
name: asset-pipeline
description: Fase 3A del harness v1.4. Produce kits 3D, props orgánicos limpios, previsualización de escena MAP_PREVIEW en Blender e íconos UI 512x512 con antigravity-blender-mcp v3, actualizando .agents/state.json.
---

# Skill: `/asset-pipeline` (Producción 3D, `MAP_PREVIEW` y Exportación `.glb`)

1. **Conexión y Snapshot:**
   - Lee `.agents/rules/level-design-and-3d.md`, `docs/specs/asset-manifest.md` y la sección **Art Bible** de `docs/specs/map-layout.md`.
   - Llama a `get_scene_graph` y guarda snapshot con `scene_checkpoint(action="SAVE_SNAPSHOT", name="pre_asset_pipeline")`.

2. **Producción por `Method` (en metros, Z-up, `1 stud = 0.28 m`):**
   - **`BmeshModular`:** modela piezas en múltiplos `1.12 / 2.24 / 4.48 m` con pivote en esquina/base y `EMPTY` canónicos.
   - **`GeometryNodes`:** genera tramos curvos, puentes, vallas y vegetación repetitiva (`ng.interface.new_socket`).
   - **`ExternalOrganic` (ForgeGUI MCP → Blender):**
         1. Lee `.agents/rules/forgegui-assets.md`. Ejecuta `library_search` primero (0 créditos) y pide confirmación antes de generar mallas 3D con créditos (`generation:write`).
         2. Guarda el `.glb` crudo en `assets/raw/forgegui/<AssetKey>.glb` (nunca en `assets/exports/` directo).
         3. Importa en Blender con `import_export_asset(action="IMPORT")`, normaliza escala en metros (`1 stud = 0.28 m`), aplica `snap_to_ground=true`, `apply_transforms=true`, `DECIMATE` al presupuesto móvil, unifica materiales al `StyleLock` de la Art Bible y pasa `BVHTree` + `QUAD_VIEW` antes de exportar el `.glb` final a `assets/exports/`.
   - Respeta `PaletteRole` / `ClubPaletteRole` (piezas teñibles separadas en blanco puro `(1,1,1)`).

3. **Auditoría Individual (`BVHTree` + `QUAD_VIEW`):**
   - Para cada asset: `transform_objects(..., snap_to_ground=true, apply_transforms=true)`, `inspect_object(..., check_overlaps=true)` (`has_unapplied_scale == false`, `is_floating == false`, tris dentro de rango) y `capture_viewport(mode="WORKBENCH", angle="QUAD_VIEW", focus_object="...")` (`WIREFRAME` si se aplicó `DECIMATE`).

4. **Previsualización de Conjunto Obligatoria (`MAP_PREVIEW`):**
   - Antes de exportar los kits de entorno, crea la colección temporal `MAP_PREVIEW` en Blender e instancia los módulos principales siguiendo los `Zones` y `Placements` de `docs/specs/map-layout.md` / `MapBlueprint.luau`.
   - Ilumina con `setup_lighting_hdri` acorde a la Art Bible y saca **4 capturas obligatorias** con `capture_viewport(mode="EEVEE")`:
     1. Vista cenital (`TOP`) para validar proporciones, densidad y suelo libre (`≥ 60%`).
     2. Perspectiva general (`3/4`) para verificar silueta y verticalidad.
     3. Cámara a altura de ojos de avatar (`Z = 1.54 m`) desde el `SpawnLocation` mirando al landmark principal.
     4. Cámara a altura de ojos (`Z = 1.54 m`) en el Hub/zona de gameplay clave para detectar muros vacíos o escalas rotas.
   - Si alguna captura muestra vacíos, paredes peladas o choque de estilo, corrige las piezas **antes de exportar** y borra `MAP_PREVIEW` al finalizar.

5. **Horneado PBR, Íconos UI y Exportación `.glb`:**
   - Piezas de color fijo: `bake_maps(...)` → reconexión obligatoria con `manage_material(..., maps={...})` → `import_export_asset(action="EXPORT", format="GLB", object_names=[...], apply_modifiers=true)` (sin rotar 90° en X).
   - Íconos UI (`UIIcon512 = true`): `film_transparent = True`, `setup_lighting_hdri(preset="THREE_POINT")` y `capture_viewport(mode="EEVEE", angle="PERSPECTIVE", resolution=512, output_path=".../assets/exports/icons/<AssetKey>.png")`.
   - Actualiza `src/ReplicatedStorage/Assets/Catalog.luau` (`--!strict`, `table.freeze`) y `docs/architecture/asset-pipeline.md` (con atribución *"Powered by Poly Haven"* solo si se usó).

6. **Subida por Lote a Roblox vía `open_cloud_invoke` (Opcional, v2.2):**
   - Lee `.agents/rules/open-cloud-mcp.md` y carga `get_roblox_skill("rbx-import-asset")` y `get_roblox_skill("rbx-open-cloud-usage")`.
   - Verifica `list_roblox_studios` / `get_studio_state` (`studio_id` y `place_id` correctos) y que el juego esté publicado.
   - **Gate de confirmación (uploads permanentes):** lista en una tabla los `.glb` y PNG de `assets/exports/` (máx. `5` archivos / `20 MB` por llamada) y el `creator` (`groupId` o `userId`), y pide **1 confirmación por lote** antes de llamar a `open_cloud_invoke(method="POST", endpoint="/assets/v1/assets", ...)`.
   - Subir íconos/texturas con `assetType: "Image"` (nunca `"Decal"`). Haz polling en `GET /assets/v1/operations/{operationId}` hasta `done == true`.
   - Escribe el `rbxassetid://<id>` real en `src/ReplicatedStorage/Assets/Catalog.luau` y cambia `Status` a `"imported"`. Si el asset se comparte entre staging y prod, documenta o solicita `asset-permissions-api`.

## Actualización Obligatoria de `.agents/state.json` (Harness v2.2)
Al finalizar, actualiza `.agents/state.json` vía CLI atómica (nunca editando el JSON a mano), reemplazando `<pass|fail>` según el resultado:

```bash
lune run .agents/scripts/state.luau batch --skill=/asset-pipeline checks.asset_budget=<pass|fail> checks.map_preview_blender=<pass|fail> artifacts.asset_pipeline=docs/architecture/asset-pipeline.md
```