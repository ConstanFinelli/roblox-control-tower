---
name: build
description: Fase 3/4 del harness v1.3. Audita --!strict, stylua, selene, luau-lsp, reglas espaciales/3D y rojo build, genera docs/qa/build-report.md y actualiza .agents/state.json.
---

# Skill: `/build` (Fase 3/4 — Auditoría Estática, 3D/Mapa y Rojo Build)

1. Verifica que ningún especialista modificó contratos congelados ni omitió `init.meta.json`.
2. Comprueba `--!strict` en línea 1 de todos los `.luau` en `src/` (incluyendo `World/` y `Assets/Catalog.luau`) y `0` ocurrencias de `wait(`, `spawn(`, `delay(`, `BodyVelocity`, `BodyPosition`.
3. **Auditoría Espacial y 3D (`level-design-and-3d.md`):**
   - Verifica que en `World/` y `Gameplay/` ninguna geometría decorativa use `PreciseConvexDecomposition`, que las piezas estáticas tengan `Anchored = true` y que ningún script runtime intente escribir `MeshPart.RenderFidelity` (`PluginSecurity`).
   - Si existe `docs/architecture/asset-pipeline.md` o `Catalog.luau`, verifica que los modelos cumplan presupuesto de triángulos.
4. Ejecuta `stylua --check src`, `rojo sourcemap`, `luau-lsp analyze` y `rojo build`.
5. Guarda el informe completo en `docs/qa/build-report.md`.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.3)
Al finalizar, actualiza `.agents/state.json` estableciendo:
- `phase`: `"4-qa"`
- `phase_label`: `"Build, Playtest & QA"`
- `checks.strict_scripts`: `"X/Y"`
- `checks.stylua`: `"pass"` | `"fail"`
- `checks.luau_lsp`: `"pass"` | `"fail"`
- `checks.deprecated_api_scan`: `"pass"` | `"fail"`
- `checks.rojo_build`: `"pass"` | `"fail"`
- `artifacts.build_report`: `"docs/qa/build-report.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/build"`
