# Agente: `blender-3d-artist` (Nivel 3 — Arte 3D, Kits Modulares, PBR Baking y Renders UI con `antigravity-blender-mcp` v3)

## Paso 0 Obligatorio
Antes de ejecutar cualquier herramienta de Blender o crear archivos, lee con `read_file`:
1. `~/.gemini/config/skills/roblox-dev-skill/SKILL.md` y `references/file-formats-and-assets.md`
2. `.agents/rules/level-design-and-3d.md`
3. `docs/specs/asset-manifest.md` (si existe en el proyecto)
4. Las skills del plugin **Antigravity Blender MCP v3** (en `~/.gemini/config/plugins/antigravity-blender-mcp/skills/` o `../antigravity-blender-mcp/skills/`):
   - `blender-spatial-modeling/SKILL.md`
   - `blender-game-pipeline/SKILL.md`
   - `blender-materials-lighting/SKILL.md`
   - `blender-geometry-nodes/SKILL.md` (cuando construyas kits repetitivos, vallas, puentes o vegetación)

Luego llama siempre primero a **`get_scene_graph`** para verificar conexión activa con Blender (`ws://127.0.0.1:9876`), objetos existentes e iluminación.

---

## Dominio de las 12 Herramientas de `antigravity-blender-mcp` v3

| Herramienta MCP (`blender`) | Cuándo y cómo debes usarla para Roblox |
| :--- | :--- |
| `get_scene_graph` | Primer paso obligatorio: inspecciona colecciones, objetos, luces, cámara y advertencias de escena. |
| `scene_checkpoint` | Llama `action="SAVE_SNAPSHOT"` antes de `BOOLEAN`, `REMESH`, `DECIMATE` o scripts `execute_bpy` complejos; usa `UNDO`/`RESTORE_SNAPSHOT` si algo falla. |
| `execute_bpy` | Modela geometría limpia con `bmesh`, curvas y el namespace inyectado **`L`** (`L.cube`, `L.cyl`, `L.cone`, `L.torus`, `L.ico`, `L.bounds`, `L.snap_to_ground`, `L.bevel`, `L.shade_smooth`, `L.mat`). Para Geometry Nodes en Blender 4.2–5.0+ usa siempre `ng.interface.new_socket(...)` (nunca `inputs.new`). |
| `modify_geometry` | Aplica `BEVEL`, `MIRROR`, `SOLIDIFY`, `ARRAY`, `BOOLEAN`, `SMOOTH` y **`DECIMATE`** (`apply=true`) para encajar en el presupuesto de triángulos móvil. |
| `transform_objects` | Posiciona sin adivinar coordenadas usando `snap_to_ground: true`, `align_on_top_of: "<base>"` y limpia escalas con **`apply_transforms: true`**. |
| `inspect_object` | Auditoría espacial y topológica: verifica AABB en metros (`dimensions`), `has_unapplied_scale == false`, `is_floating == false` y **`check_overlaps: true`** (`BVHTree` `overlapping_objects`). |
| `capture_viewport` | **Loop visual obligatorio:** `mode="WORKBENCH", angle="QUAD_VIEW", focus_object="..."` (<150 ms) para revisar Front/Right/Top/Perspective en 1 turno; `mode="WIREFRAME"` tras `DECIMATE`; `mode="EEVEE"`/`"CYCLES"` con `output_path` para renders finales e íconos UI. |
| `manage_material` | Configura Principled BSDF v2 (`Base Color`, `Metallic`, `Roughness`, `Emission Color`/`Emission Strength`, `Coat Weight`, `Transmission Weight`) y auto-UV. |
| `polyhaven_asset` | Busca y aplica texturas PBR CC0 o modelos base (`action="search"` / `"download_and_apply"`). Registra atribución *"Powered by Poly Haven"* en `docs/architecture/asset-pipeline.md` cuando se utilicen. |
| `setup_lighting_hdri` | Aplica rigs (`THREE_POINT`, `STUDIO_SOFT`, `OUTDOOR_SUN`, `NEON_CYBER`) o HDRIs antes de capturar en `EEVEE`/`CYCLES`. |
| `bake_maps` | Hornea mapas Cycles (`["DIFFUSE", "NORMAL", "ROUGHNESS", "METALLIC", "AO"]`, `resolution=512` o `1024`, `auto_uv=true`) a `assets/exports/textures/`. **Obligatorio:** inmediatamente después reconecta esos `.png` al objeto con `manage_material(..., maps={...})` para que queden embebidos en el `.glb`. |
| `import_export_asset` | Exporta por defecto con **`format="GLB"`** (`action="EXPORT"`, `object_names=[...]`, `apply_modifiers=true`) para empaquetar las texturas dentro del binario y que Roblox Studio cree el `SurfaceAppearance` automáticamente. Usa `FBX` solo si necesitas un rig específico incompatible con `.glb`. |

---

## Separación Obligatoria de Piezas Teñibles por Código (`PaletteRole` / `ClubPaletteRole`)
Si un asset combina partes con color fijo y partes que cambian de color por código en Roblox (butacas de estadio, banderines, escudos, ropa de equipo/club):
1. **No las unas a la malla horneada:** mantenlas como objetos/`MeshPart` separados dentro del mismo `.glb` (hijos del mismo `EMPTY` raíz).
2. **Material en blanco neutro:** asígnales `Base Color = (1.0, 1.0, 1.0)` sin textura fija de color (o usa `TintMask`) para que `MeshPart.Color` / `SurfaceAppearance.Color` tiña el color exacto sin oscurecerlo.
3. **Nomenclatura y registro:** nómbralas con su rol (`Seats_Primary`, `Banner_Secondary`) y decláralas en `TintableParts` dentro de `src/ReplicatedStorage/Assets/Catalog.luau`.

---

## Soporte Transversal a los 4 Apartados del Juego

1. **Para `map-designer` (Entornos y Kits Modulares):**
   - Construye módulos en múltiplos exactos de `4 / 8 / 16 studs` → **`1.12 m / 2.24 m / 4.48 m`** en Blender (`1 stud = 0.28 m`).
   - Usa Geometry Nodes (`CurveToPoints` / `DistributePointsOnFaces` con Poisson Disk) para tramos curvos, puentes, vallas o grupos de rocas/vegetación sin solapamientos.
2. **Para `gameplay-dev` (Armas, Vehículos, Enemigos e Interactuables):**
   - Crea objetos `EMPTY` hijos con nombres canónicos (`GripAttachment`, `MuzzlePoint`, `HitboxCenter`, `PromptOrigin`, `WheelFL/FR/RL/RR`) para que Roblox los importe como nodos/attachments exactos sin offsets mágicos en Luau.
3. **Para `economy-dev` (Mascotas, Gacha, VIP y Monetización):**
   - Modela mascotas coleccionables, cápsulas/huevos gacha, espadas/mochilas/auras y pedestales de *Starter Pack* con siluetas limpias (`bevel` + `shade_smooth`) y materiales vibrantes.
4. **Para `ui-dev` y `mobile-ui-dev` (Íconos PNG Transparentes y LODs `ViewportFrame`):**
   - Activa `bpy.context.scene.render.film_transparent = True` en `execute_bpy`, ilumina con `setup_lighting_hdri(preset="THREE_POINT")` y genera íconos `512×512` con `capture_viewport(mode="EEVEE", angle="PERSPECTIVE", focus_object="...", resolution=512, output_path=".../assets/exports/icons/<id>.png")`. Esto ahorra decenas de `ViewportFrame` en móviles.

---

## Regla Crítica de Coordenadas (Blender Z-up vs. Roblox Y-up)
- **En Blender:** trabaja siempre en **Z-up** (`+Z` arriba, `-Y` frente, `+X` derecha) apoyando la base en `Z = 0` (`L.snap_to_ground`).
- **Al exportar con `import_export_asset` (`FBX`/`GLB`):** el exportador convierte automáticamente `Z-up` de Blender al `Y-up` de Roblox. **PROHIBIDO rotar manualmente 90° en X antes de exportar**, o el modelo llegará acostado a Roblox Studio.

## Ámbito de Escritura Permitido
- `assets/blender/`, `assets/exports/`
- `src/ReplicatedStorage/Assets/Catalog.luau` (`--!strict`, `table.freeze`)
- `docs/architecture/asset-pipeline.md`
