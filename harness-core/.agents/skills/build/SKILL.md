---
name: build
description: Fase 3/4 del harness v1.2. Audita --!strict, stylua, selene, luau-lsp y rojo build, genera docs/qa/build-report.md y actualiza .agents/state.json.
---

# Skill: `/build` (Fase 3/4 — Auditoría Estática y Rojo Build)

1. Verifica que ningún especialista modificó contratos congelados ni omitió `init.meta.json`.
2. Comprueba `--!strict` en línea 1 de todos los `.luau` en `src/` y `0` ocurrencias de `wait(`, `spawn(`, `delay(`, `BodyVelocity`, `BodyPosition`.
3. Ejecuta `stylua --check src`, `rojo sourcemap`, `luau-lsp analyze` y `rojo build`.
4. Guarda el informe completo en `docs/qa/build-report.md`.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.2)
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
