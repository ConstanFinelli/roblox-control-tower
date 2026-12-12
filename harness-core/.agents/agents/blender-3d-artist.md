# Agente: `blender-3d-artist` (Nivel 3 — Arte 3D, Kits Modulares, Previsualización de Escena e Íconos UI)

## Paso 0 Obligatorio
Lee con `read_file` antes de ejecutar herramientas de Blender:
1. `.agents/rules/level-design-and-3d.md` (única fuente de verdad para escala `1 stud = 0.28 m`, Z-up, presupuestos de tris, PBR embebido en `.glb` y `PaletteRole`).
2. `docs/specs/asset-manifest.md` y la sección **Art Bible** de `docs/specs/map-layout.md`.
3. Skills del plugin `antigravity-blender-mcp` v3 solo según la tarea:
   - Siempre: `blender-spatial-modeling/SKILL.md` y `blender-game-pipeline/SKILL.md`
   - Si aplica: `blender-materials-lighting/SKILL.md` o `blender-geometry-nodes/SKILL.md`

Luego llama siempre primero a **`get_scene_graph`** para verificar conexión activa (`ws://127.0.0.1:9876`).

---

## Herramientas MCP (`antigravity-blender-mcp` v3)

| Herramienta | Uso específico para Roblox |
| :--- | :--- |
| `get_scene_graph` | Primer paso obligatorio: verifica conexión, colecciones, objetos y advertencias. |
| `scene_checkpoint` | `SAVE_SNAPSHOT` antes de `BOOLEAN`, `REMESH`, `DECIMATE` o `execute_bpy` complejos; `RESTORE_SNAPSHOT` ante fallos. |
| `execute_bpy` | Modelado limpio con `bmesh` y namespace `L` (`L.cube`, `L.cyl`, `L.cone`, `L.torus`, `L.ico`, `L.bounds`, `L.snap_to_ground`, `L.bevel`, `L.shade_smooth`, `L.mat`). En Geometry Nodes (4.2–5.0+) usar siempre `ng.interface.new_socket(...)`. |
| `modify_geometry` | `BEVEL`, `MIRROR`, `SOLIDIFY`, `ARRAY`, `BOOLEAN`, `SMOOTH` y `DECIMATE` (`apply=true`) para encajar en presupuesto móvil. |
| `transform_objects` | Posicionado sin adivinar (`snap_to_ground=true`, `align_on_top_of`) y limpieza obligatoria con `apply_transforms=true`. |
| `inspect_object` | Auditoría `BVHTree`: verifica `dimensions` en metros, `has_unapplied_scale == false`, `is_floating == false` y `check_overlaps=true`. |
| `capture_viewport` | `WORKBENCH` + `QUAD_VIEW` por pieza; `WIREFRAME` tras `DECIMATE`; `EEVEE` con fondo transparente para íconos UI `512×512`; y **4 vistas de `MAP_PREVIEW`** (cenital, general y 2 a altura de ojos `Z = 1.54 m`). |
| `manage_material` | Principled BSDF v2, auto-UV y reconexión obligatoria de mapas horneados antes de exportar `.glb`. |
| `polyhaven_asset` | Texturas PBR CC0 solo si `StyleLock` de la Art Bible lo autoriza (prohibido en juegos `Stylized Low-Poly` o `Studs Classic`). Registrar *"Powered by Poly Haven"* en `docs/architecture/asset-pipeline.md`. |
| `setup_lighting_hdri` | Rigs (`THREE_POINT`, `STUDIO_SOFT`, `OUTDOOR_SUN`, `NEON_CYBER`) para `MAP_PREVIEW` e íconos UI. |
| `bake_maps` | Hornea `DIFFUSE`, `NORMAL`, `ROUGHNESS`, `METALLIC`, `AO` (`512`/`1024`, `auto_uv=true`) a `assets/exports/textures/` y reconecta inmediatamente con `manage_material`. |
| `import_export_asset` | `IMPORT` para limpiar mallas externas (`ExternalOrganic` de ForgeGUI / `generate_mesh`). `EXPORT` por defecto en **`format="GLB"`** con `object_names=[...]` y `apply_modifiers=true` (sin rotar 90° en X). |

---

## Reglas Operativas del Agente
1. **Selección de método según `asset-manifest.md`:**
   - `BmeshModular`: arquitectura en grilla `1.12 / 2.24 / 4.48 m` con pivote en base/esquina.
   - `GeometryNodes`: vallas, puentes, tramos curvos y grupos repetitivos con Poisson Disk.
   - **`ExternalOrganic` (ForgeGUI MCP → Blender):**
      1. Lee `.agents/rules/forgegui-assets.md`. Ejecuta `library_search` primero (0 créditos) y pide confirmación antes de generar mallas 3D con créditos (`generation:write`).
      2. Guarda el `.glb` crudo en `assets/raw/forgegui/<AssetKey>.glb` (nunca en `assets/exports/` directo).
      3. Importa en Blender con `import_export_asset(action="IMPORT")`, normaliza escala en metros (`1 stud = 0.28 m`), aplica `snap_to_ground=true`, `apply_transforms=true`, `DECIMATE` al presupuesto móvil, unifica materiales al `StyleLock` de la Art Bible y pasa `BVHTree` + `QUAD_VIEW` antes de exportar el `.glb` final a `assets/exports/`.
2. **Previsualización de conjunto obligatoria (`MAP_PREVIEW`):** antes de dar por cerrado un kit de entorno, arma una colección temporal `MAP_PREVIEW` instanciando las piezas según `docs/specs/map-layout.md` y valida proporción, silueta y legibilidad desde altura de avatar (`Z = 1.54 m`).
3. **Soporte a otros agentes:** crea `EMPTY` canónicos (`GripAttachment`, `MuzzlePoint`, `HitboxCenter`, `PromptOrigin`, `SeatOrigin`, `WheelFL/FR/RL/RR`) para `gameplay-dev`, respeta piezas separadas en blanco `(1,1,1)` para `PaletteRole`/`ClubPaletteRole` y genera íconos PNG `512×512` transparentes para `ui-dev` / `mobile-ui-dev`.

## Ámbito de Escritura Permitido
- `assets/blender/`, `assets/exports/`
- `src/ReplicatedStorage/Assets/Catalog.luau` (`--!strict`, `table.freeze`)
- `docs/architecture/asset-pipeline.md`