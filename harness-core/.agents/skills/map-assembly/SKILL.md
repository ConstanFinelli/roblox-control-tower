---
name: map-assembly
description: Fase 3A-bis del harness v1.4. Ensambla el mapa final reemplazando el greybox con los assets de Catalog.luau, aplica set dressing en clusters, configura Lighting/Atmosphere y ejecuta la auditoría espacial determinística, actualizando .agents/state.json.
---

# Skill: `/map-assembly` (Ensamblaje Final, Set Dressing, Atmósfera y Auditoría Espacial)

**Precondición:** `checks.map_design == "pass"` y `checks.asset_budget == "pass"` en `.agents/state.json`. Si faltan assets en `Catalog.luau`, detente y reporta las `AssetKey` faltantes antes de ensamblar.

1. **Lectura previa:**
   - Lee `.agents/rules/level-design-and-3d.md`, `docs/specs/map-layout.md`, `src/ReplicatedStorage/Modules/World/MapBlueprint.luau` y `src/ReplicatedStorage/Assets/Catalog.luau`.

2. **Reemplazo de Greybox → Geometría Final (Capa Macro + Meso):**
   - Actualiza `src/ServerScriptService/World/MapBuilder.luau` (modo `"Final"`) para instanciar cada entrada de `MapBlueprint.luau` resolviendo su `AssetKey` desde `Catalog.luau` (con fallback explícito y warning en consola si falta un asset).
   - Aplica propiedades obligatorias por categoría desde `Catalog.luau`: `Anchored = true`, `CollisionFidelity` (`Box`/`Hull`), colisionadores invisibles simples en estructuras huecas transitables y teñido en runtime de `TintableParts` según `PaletteRole` / `ClubPaletteRole`.
   - Asegura el `PivotTo` exacto sobre la grilla (`4/8/16 studs`) para evitar micro-grietas y *Z-fighting*.

3. **Pase de Set Dressing y Composición (Capa Micro):**
   - Pobla los bordes, transiciones de suelo y puntos de interés en `MapBlueprint.luau` usando **clusters impares** (`1 prop grande + 1 mediano + 2–3 chicos`) con variación controlada de rotación en `Y` y escala (`±10%–15%`) para romper repetición mecánica.
   - Fuerza `CanCollide = false`, `CanQuery = false`, `CanTouch = false` y `CastShadow = false` en micro-props y follaje, preservando `≥ 60%` de suelo transitable despejado en áreas de flujo/combate.
   - Verifica que ninguna pared o recta > `16–24 studs` quede lisa sin elementos de ritmo (pilastras, cartelería, marcos, luminarias o vegetación perimetral).

4. **Atmósfera, Iluminación y Post-Procesado:**
   - Implementa/actualiza `src/ReplicatedStorage/Modules/World/AtmospherePreset.luau` aplicando exactamente los valores de la **Art Bible** (`Lighting`, `Atmosphere`, `Sky`, `BloomEffect`, `ColorCorrectionEffect`, `SunRaysEffect` si aplica).
   - Verifica contraste de lectura: el jugador debe distinguir en `< 1 s` el suelo caminable, los interactuables (color acento) y las zonas de peligro.
5. **Validación Espacial Determinística (Gate Obligatorio de `map_audit`):**
   - Ejecuta el validador automatizado desde esta skill según el tipo de mapa y registra el reporte en `docs/qa/map-audit.md`:
     - **Mapas estáticos / empaquetados en `.rbxl` (Lune CLI):**
       ```bash
       rojo build -o build.rbxl
       lune run .agents/skills/map-assembly/scripts/validate-map.luau build.rbxl --mode=Final --out=docs/qa/map-audit.md
       ```
     - **Mapas procedurales en runtime o con `Workspace.Terrain` (Studio Playtest vía MCP `Roblox_Studio`):** lee `.agents/skills/map-assembly/scripts/runtime-audit.luau`, ejecútalo de forma efímera durante el playtest (sin escribir en `src/` ni modificar el Place) y guarda su salida Markdown en `docs/qa/map-audit.md`.
   - El gate **DEBE fallar** (`checks.map_audit = "fail"`) si el validador devuelve código de salida `1` o `passed == false` por cualquiera de estos casos:
     1. Alguna pieza estructural o decorativa con `Anchored == false` (sin tag `AllowedUnanchored`).
     2. Algún prop o módulo flotando (`> 0.15 studs` sobre su soporte por proyección AABB o raycast `-Y`, sin tag `IntentionalFloating`).
     3. Algún prop decorativo o follaje (`MicroProp` / `Foliage`) con `CollisionFidelity == PreciseConvexDecomposition` o `CanCollide == true`.
     4. Distancias reales desde `SpawnLocation` fuera de rango (`> 110 studs` a `PrimaryAction` o `> 180 studs` a `HubShop`).
     5. Altura libre sobre `SpawnLocation`, pasillos (`Corridor`) o puertas (`Doorway`) `< 14 studs`.
     6. Presencia de primitivas con tag `Greybox` residuales en modo `"Final"`.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.4)
Preserva campos existentes y actualiza:
- `harness_version`: `"1.4"`
- `phase`: `"3a-execution"`
- `phase_label`: `"Ensamblaje Final & Auditoría de Mapa"`
- `checks.map_assembly`: `"pass"` | `"fail"`
- `checks.map_audit`: `"pass"` | `"fail"` (exclusivamente a partir del resultado del Paso 5)
- `artifacts.map_audit`: `"docs/qa/map-audit.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/map-assembly"`