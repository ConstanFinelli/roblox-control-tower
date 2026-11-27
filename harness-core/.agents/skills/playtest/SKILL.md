---
name: playtest
description: Fase 4 del harness v1.2. Ejecuta playtest en Roblox Studio vía MCP sin multi_edit, genera docs/qa/playtest-{n}.md y actualiza .agents/state.json.
---

# Skill: `/playtest` (Fase 4 — Playtest MCP en Studio)

1. Verifica que `/build` haya pasado en verde.
2. Con `qa`, usa únicamente herramientas de inspección/ejecución del MCP `Roblox_Studio` (`list_roblox_studios`, `start_stop_play`, `get_console_output`, `execute_luau`, `screen_capture`). **PROHIBIDO `multi_edit`.**
3. Guarda capturas en `docs/qa/` y el informe en `docs/qa/playtest-{N}.md`.
4. **Detente en Gate 3 (`integration`)** para validación humana.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.2)
Al finalizar, actualiza `.agents/state.json` estableciendo:
- `phase`: `"4-qa"`
- `phase_label`: `"Build, Playtest & QA"`
- `pending_gate`: `"integration"`
- `checks.playtest_mcp`: `"pass"` | `"fail"`
- `artifacts.playtest_report`: `"docs/qa/playtest-{N}.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/playtest"`
