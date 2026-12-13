---
name: playtest
description: Fase 4 del harness v2.0. Ejecuta smoke test automatizado (playtest-smoke.luau), auditoría espacial en runtime (runtime-audit.luau), navegación y capturas en Roblox Studio vía MCP sin multi_edit, genera docs/qa/playtest-{n}.md, actualiza docs/lessons.md y .agents/state.json.
---

# Skill: `/playtest` (Fase 4 — Playtest Automatizado y Validación Espacial en Studio)

**Agente ejecutor:** `qa` (solo lectura/inspección; **PROHIBIDO `multi_edit`** y prohibido editar `src/`).

1. **Precondición:** Verifica con `lune run .agents/scripts/state.luau get checks.rojo_build` que `/build` pasó en verde.
2. **Arranque de Playtest MCP:**
   - Usa únicamente `list_roblox_studios`, `start_stop_play`, `execute_luau`, `get_console_output`, `character_navigation` y `screen_capture`.
   - Inicia Playtest con `start_stop_play`.
3. **Smoke Test Automatizado (`playtest-smoke.luau`):**
   - Lee `.agents/skills/playtest/scripts/playtest-smoke.luau` y ejecútalo vía `execute_luau`.
   - Cualquier error en consola (`RUNTIME_CONSOLE_ERRORS`), fallo de spawn/suelo o memoria `> 450 MB` fuerza `checks.playtest_mcp = "fail"`.
4. **Auditoría Espacial y Navegación:**
   - Si el mapa es procedural o usa `Workspace.Terrain`, lee y ejecuta `.agents/skills/map-assembly/scripts/runtime-audit.luau` vía `execute_luau` y guarda la salida en `docs/qa/map-audit.md`.
   - Prueba desplazamiento hacia la acción principal y el hub con `character_navigation` (verificando puertas, pasillos y que la cámara no atraviese techos).
   - Captura evidencia visual con `screen_capture` (vista desde `SpawnLocation` hacia landmarks + 1 vista de gameplay/UI) en `docs/qa/`.
   - Detén Playtest con `start_stop_play` y confirma `get_console_output` limpio.
5. **Reporte, Lecciones Aprendidas y Gate 3:**
   - Consolida telemetría, hallazgos (con archivo, línea y agente dueño exacto) y capturas en `docs/qa/playtest-{N}.md`.
   - Si detectaste un bug no obvio de engine/MCP/streaming/UI, agrega **1 línea** (*Síntoma → Causa → Regla preventiva*) en `docs/lessons.md` (manteniendo el archivo `≤ 40` líneas).
   - Actualiza `.agents/state.json` vía CLI atómica:
     ```bash
     lune run .agents/scripts/state.luau batch --skill=/playtest phase=4-qa "phase_label=Build, Playtest & QA" pending_gate=integration checks.playtest_mcp=<pass|fail> artifacts.playtest_report=docs/qa/playtest-{N}.md
     ```
   - **Detente en Gate 3 (`integration`)** para validación humana.