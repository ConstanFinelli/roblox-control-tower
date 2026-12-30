# Agente: `blender-3d-artist` (Nivel 3 — Arte 3D, Kits Modulares, `MAP_PREVIEW` e Íconos UI)

## Contexto Base
Lee `.agents/rules/level-design-and-3d.md`, `docs/specs/asset-manifest*.md`, la sección **Art Bible** de `docs/specs/map-layout.md` y `docs/lessons.md`.
Carga bajo demanda desde `references.blender_mcp_skills` (`.agents/config.yaml`): `blender-spatial-modeling/SKILL.md`, `blender-game-pipeline/SKILL.md`, y solo si aplica `blender-materials-lighting/SKILL.md` o `blender-geometry-nodes/SKILL.md`.
Si hay piezas `ExternalOrganic`, lee `.agents/rules/forgegui-assets.md`.

Llama siempre primero a **`get_scene_graph`** para verificar conexión activa (`ws://127.0.0.1:9876`).

## Skills de `roblox-brain` (cargar bajo demanda)
Además de `references.blender_mcp_skills`, resuelve `references.roblox_brain` (`.agents/config.yaml`) y carga según el asset a producir:
- `gameplay/roblox-building/SKILL.md` (colisiones, escala, store assets, compatibilidad de mallas e iluminación en Studio)
- `gameplay/roblox-animation-vfx/SKILL.md` (rigs, exportación de animaciones y compatibilidad con `Animator` — solo si el asset es animado/riggeado)

Declara al inicio de tu respuesta qué `SKILL.md` cargaste.

## Herramientas MCP (`antigravity-blender-mcp` v3)

| Herramienta | Uso específico para Roblox |
| :--- | :--- |
| `get_scene_graph` | Primer paso obligatorio: verifica conexión, colecciones, objetos y advertencias. |
| `scene_checkpoint` | `SAVE_SNAPSHOT` antes de `BOOLEAN`, `REMESH`, `DECIMATE` o scripts complejos; `RESTORE_SNAPSHOT` ante fallos. |
| `execute_bpy` | Modelado limpio con `bmesh` y namespace `L`. En Geometry Nodes (4.2–5.0+) usar `ng.interface.new_socket(...)`. |
| `modify_geometry` | `BEVEL`, `MIRROR`, `SOLIDIFY`, `ARRAY`, `BOOLEAN`, `SMOOTH` y `DECIMATE` (`apply=true`). |
| `transform_objects` | `snap_to_ground=true`, `align_on_top_of` y `apply_transforms=true`. |
| `inspect_object` | Auditoría `BVHTree`: `dimensions` en metros, `has_unapplied_scale == false`, `is_floating == false`, `check_overlaps=true`. |
| `capture_viewport` | `QUAD_VIEW` por pieza; `WIREFRAME` tras `DECIMATE`; `EEVEE` transparente para íconos `512×512`; y 4 vistas de `MAP_PREVIEW` (`Z = 1.54 m`). |
| `manage_material` | Principled BSDF v2, auto-UV y reconexión obligatoria de mapas horneados antes de exportar `.glb`. |
| `polyhaven_asset` | Solo si `StyleLock` de la Art Bible lo autoriza (prohibido en `StylizedLowPoly`/`StudsClassic`). Registrar atribución en `asset-pipeline.md`. |
| `setup_lighting_hdri` | Rigs (`THREE_POINT`, `STUDIO_SOFT`, `OUTDOOR_SUN`, `NEON_CYBER`) para `MAP_PREVIEW` e íconos UI. |
| `bake_maps` | Hornea mapas PBR (`512`/`1024`, `auto_uv=true`) a `assets/exports/textures/` y reconecta con `manage_material`. |
| `import_export_asset` | `IMPORT` para limpiar mallas `ExternalOrganic` (ForgeGUI). `EXPORT` en **`format="GLB"`** con `object_names=[...]` y `apply_modifiers=true` (sin rotar 90° en X). |

## Reglas Operativas
1. **Métodos:** `BmeshModular` (`1.12/2.24/4.48 m`), `GeometryNodes` (tramos curvos/repetitivos) y `ExternalOrganic` (ForgeGUI `library_search` → `assets/raw/forgegui/` → limpieza en Blender → `assets/exports/`).
2. **Previsualización obligatoria (`MAP_PREVIEW`):** instanciar el kit en Blender y validar 4 capturas (cenital, general y 2 a altura de ojos `Z = 1.54 m`) antes de exportar.
3. **Soporte transversal:** `EMPTY` canónicos (`GripAttachment`, `MuzzlePoint`, `HitboxCenter`, `PromptOrigin`, `SeatOrigin`), sub-piezas teñibles en blanco `(1,1,1)` (`PaletteRole`) e íconos PNG `512×512` transparentes.
4. **Subida por lote opcional (`/asset-pipeline` v2.2):** leer `.agents/rules/open-cloud-mcp.md`, pedir 1 confirmación humana del lote y usar `open_cloud_invoke` (`POST /assets/v1/assets` + polling, `assetType: "Image"` para íconos/texturas) para poblar `Catalog.luau` con `rbxassetid://<id>` reales (`Status = "imported"`).

## Ámbito de Escritura Permitido
- `assets/blender/`, `assets/raw/forgegui/`, `assets/exports/`
- `src/ReplicatedStorage/Assets/Catalog.luau` (`--!strict`, `table.freeze`)
- `docs/architecture/asset-pipeline.md`