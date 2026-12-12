---
name: map-design
description: Fase 2B del harness v1.4. Define Art Bible espacial, layout en 3 capas, manifiesto modular 3D y MapBlueprint.luau + greybox jugable, actualizando .agents/state.json.
---

# Skill: `/map-design` (Arquitectura Espacial, Art Bible, Manifiesto y Greybox)

1. **Lectura previa:** Lee `docs/gdd.md`, `docs/plans/iteration-{N}.md` y `.agents/rules/level-design-and-3d.md`.
2. **Diseñar `docs/specs/map-layout.md` con 4 bloques obligatorios:**
   - **Art Bible Cerrada (máx. 12 líneas):**
     - `StyleLock`: `StylizedLowPoly` | `StudsClassic` | `SemiRealisticPBR` (si no es `SemiRealisticPBR`, prohibir `polyhaven_asset`).
     - Paleta cerrada: 3 colores dominantes de entorno + 1 color de acento reservado a objetivos/interactuables.
     - Preset de `Lighting` / `Atmosphere` / `PostEffects`: valores exactos de `ClockTime`, `Brightness`, `Ambient`, `OutdoorAmbient`, `Atmosphere.Density/Offset/Color/Decay`, `Bloom` y `ColorCorrection`.
   - **Zonificación y Ergonomía:** Spawn/Safe Zone, Hub Social/Monetización y Arena/Circuito con dimensiones en **studs** (`WalkSpeed = 16 studs/s`), verificando métricas de `level-design-and-3d.md` (acción principal `48–96 studs`, tiendas `80–160 studs`, suelo libre `≥ 60%`).
   - **Verticalidad, Sightlines y Ritmo (Anti-Planicie):**
     - Mínimo **2–3 niveles de elevación** (zócalos, terrazas, rampas o terreno; prohibido un plano único en `Y = 0`).
     - **1–3 Landmarks verticales** visibles desde el spawn y quiebres de sightline cada `150–250 studs`.
     - Regla anti-muro pelado: ninguna fachada o pared continua > `16–24 studs` sin quiebre de ritmo (pilastra, viga, marco, cambio de material o luminaria).
   - **Plan de 3 Capas:** separar explícitamente **Macro** (masa, relieve, landmarks), **Meso** (kits modulares, bordes, pisos, escaleras) y **Micro** (clusters impares de props `1 grande + 1 mediano + 2–3 chicos` con `CanCollide = false`).
3. **Generar `docs/specs/asset-manifest.md` (Kit-First):**
   - Tabla obligatoria con columnas:
     `AssetKey | Category | Method | StyleLock | SizeStuds | SizeMeters | Pivot | MaxTris | CollisionFidelity | TintableParts | Attachments | UIIcon512`
   - Valores válidos de `Method`: `BmeshModular` | `GeometryNodes` | `ExternalOrganic` (para vegetación, rocas orgánicas, estatuas o mascotas generadas externamente y limpiadas en Blender).
4. **Implementar `MapBlueprint.luau` + Greybox Semántico (`--!strict`):**
   - Crea `src/ReplicatedStorage/Modules/World/MapBlueprint.luau` (`table.freeze`) como fuente declarativa única de colocación:
     - `Zones`: límites AABB, elevación base y tipo (`Safe` | `Hub` | `Gameplay` | `Hazard`).
     - `Placements`: lista de `{ Id, AssetKey, Zone, Layer ("Macro"|"Meso"|"Micro"), CFrame, SizeStuds, PaletteRole?, Tags? }`.
     - `Atmosphere`: tabla con el preset de la Art Bible.
   - Implementa en `src/ServerScriptService/World/MapBuilder.luau` el modo `"Greybox"` que lee `MapBlueprint.luau` y genera primitivas ancladas con el código de color semántico de `level-design-and-3d.md` (preparado para que `/map-assembly` cambie el modo a `"Final"` sin reescribir coordenadas).

## Actualización Obligatoria de `.agents/state.json` (Harness v1.4)
Preserva campos existentes y actualiza:
- `harness_version`: `"1.4"`
- `phase`: `"2b-map-design"`
- `phase_label`: `"Diseño de Mapa, Art Bible & Greybox"`
- `checks.map_design`: `"pass"` | `"fail"` (cubre spec + `MapBlueprint.luau` + greybox; NO marca `map_audit` todavía)
- `checks.map_audit`: `"pending"`
- `artifacts.map_layout`: `"docs/specs/map-layout.md"`
- `artifacts.asset_manifest`: `"docs/specs/asset-manifest.md"`
- `artifacts.map_blueprint`: `"src/ReplicatedStorage/Modules/World/MapBlueprint.luau"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/map-design"`