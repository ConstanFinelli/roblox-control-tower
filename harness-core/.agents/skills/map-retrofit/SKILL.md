---
name: map-retrofit
description: Skill de mejora quirúrgica para proyectos existentes (Harness v2). Audita un mapa ya construido en modo legacy, fija una Art Bible retroactiva, actualiza Lighting/Atmosphere, solicita solo los assets de mayor impacto visual (80/20) y aplica set dressing no destructivo, actualizando .agents/state.json.
---

# Skill: `/map-retrofit` (Auditoría y Mejora Quirúrgica de Mapas Existentes)

**Agente ejecutor:** `map-designer` (delega solo piezas nuevas/reemplazo a `blender-3d-artist` vía `/asset-pipeline`).
**Precondición:** Ninguna en `state.json` — no requiere `MapBlueprint.luau` ni `Catalog.luau`.

## Regla de Oro (No Destructiva)
**PROHIBIDO** demoler el mapa actual, reescribir desde cero generadores funcionales o desplazar spawners, checkpoints, hitboxes o colliders de gameplay que ya funcionen, salvo pedido explícito del usuario. Toda intervención prioriza el **80/20 de impacto visual y ergonomía**.

---

## Flujo de Ejecución

1. **Auditoría Línea Base (Solo Lectura):**
   - Lee `.agents/rules/level-design-and-3d.md` y el código existente en `src/ServerScriptService/World/` o `src/ReplicatedStorage/Modules/World/` (si existe).
   - Ejecuta el validador en modo legacy/auto:
     - **Mapa en `.rbxl` (Lune):**
       ```bash
       rojo build -o build.rbxl
       lune run .agents/skills/map-assembly/scripts/validate-map.luau build.rbxl --legacy --out=docs/qa/map-audit.md
       ```
     - **Mapa procedural en runtime o editado en Studio (MCP `Roblox_Studio`):** corre `.agents/skills/map-assembly/scripts/runtime-audit.luau` en Playtest y guarda la salida en `docs/qa/map-audit.md`.
   - Inspecciona el estado actual de `Lighting` (`Technology`, `ClockTime`, `Atmosphere`, `Sky`, `PostEffects`), `Workspace.StreamingEnabled`, proporción de primitivas `Part` vs `MeshPart`, muros continuos pelados y falta de landmarks.

2. **Plan de Mejora 80/20 + Art Bible Retroactiva (`docs/qa/map-upgrade-plan.md`):**
   - Lista los **Top 5 problemas de mayor impacto** detectados en la auditoría y ordena las mejoras sin romper el gameplay:
     1. **Correcciones técnicas bloqueantes:** `Anchored = false`, `PreciseConvexDecomposition`, `LOW_HEADROOM` y props flotando reales.
     2. **Art Bible retroactiva (máx. 12 líneas):** fija `StyleLock` (`StylizedLowPoly` | `StudsClassic` | `SemiRealisticPBR`), 3 colores dominantes + 1 acento de gameplay y valores concretos de `Lighting`, `Atmosphere`, `BloomEffect` y `ColorCorrectionEffect`.
     3. **Upgrade de materiales/superficies:** uso de `MaterialVariant` o ajuste de paleta en suelos/muros para eliminar el look "plástico por defecto".
     4. **Ritmo arquitectónico y verticalidad:** romper muros lisos > `16–24 studs` (pilastras, arcos, marcos, luminarias) y añadir **1–2 Landmarks verticales** visibles desde el spawn.
     5. **Set dressing en clusters:** poblar bordes y esquinas con clusters impares (`1 grande + 1 mediano + 2–3 chicos`, `CanCollide = false`, `CastShadow = false`) preservando `≥ 60%` de suelo transitable despejado.

3. **Manifiesto Quirúrgico de Assets (`docs/specs/asset-manifest-retrofit.md`):**
   - Limita el pedido a **5–8 assets de alto impacto máximo** (no remodelar todo el mapa): 1–2 landmarks, 2–3 piezas de ritmo arquitectónico (pilares, arcos, farolas) y 3–4 props/follaje para clusters.
   - Usa el mismo formato de columnas de `asset-manifest.md` (`Method`: `BmeshModular` | `GeometryNodes` | `ExternalOrganic` + `StyleLock`).
   - Detente aquí si el usuario aún no ejecutó `/asset-pipeline` para esas piezas, o continúa directo con los pasos 4 y 5 si las mejoras no requieren mallas nuevas todavía.

4. **Intervención In-Place y Etiquetado Gradual:**
   - Implementa o actualiza `src/ReplicatedStorage/Modules/World/AtmospherePreset.luau` (aplicando la Art Bible retroactiva de forma segura al inicio sin pisar scripts existentes).
   - Corrige todos los `ERROR` bloqueantes del Paso 1 e integra los nuevos props/set dressing en los bordes y muros pelados (si el mapa es procedural, mediante un módulo aditivo `MapRetrofitDecorator.luau` para no ensuciar el generador original).
   - Etiqueta gradualmente con `CollectionService` las piezas clave (`MapRoot`, `PrimaryAction`, `HubShop`, `MicroProp`, `Foliage`, `Wall`, `Ceiling`, `IntentionalFloating`) para migrar el mapa hacia auditoría estricta.

5. **Re-Auditoría y Cierre de Gate:**
   - Vuelve a ejecutar `validate-map.luau` (con `--strict` si ya se etiquetaron las piezas base, o en modo `auto`) / `runtime-audit.luau` y sobreescribe `docs/qa/map-audit.md`.
   - El gate **DEBE fallar** (`checks.map_retrofit = "fail"`) si persisten errores bloqueantes (`ERROR > 0`) o si siguen activos `MISSING_ATMOSPHERE` y `NO_POST_PROCESSING`.

## Actualización Obligatoria de `.agents/state.json` (Harness v2.0)
Al finalizar, actualiza `.agents/state.json` vía CLI atómica (nunca editando el JSON a mano), reemplazando `<pass|fail>` según la re-auditoría del Paso 5:

```bash
lune run .agents/scripts/state.luau batch --skill=/map-retrofit "phase_label=Retrofit & Mejora de Mapa Existente" checks.map_retrofit=<pass|fail> checks.map_audit=<pass|fail> artifacts.map_upgrade_plan=docs/qa/map-upgrade-plan.md artifacts.map_audit=docs/qa/map-audit.md
```