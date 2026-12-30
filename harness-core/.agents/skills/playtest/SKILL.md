---
name: playtest
description: Fase 4 del harness v2.2. Ejecuta smoke test automatizado (playtest-smoke.luau), auditoría espacial en runtime, navegación, interacción real de UI/input y capturas en Roblox Studio vía MCP sin multi_edit, genera docs/qa/playtest-{n}.md, actualiza docs/lessons.md y .agents/state.json.
---

# Skill: `/playtest` (Fase 4 — Playtest Automatizado y Validación Espacial en Studio)

**Agente ejecutor:** `qa` (solo lectura/inspección; **PROHIBIDO `multi_edit`** y prohibido editar `src/`).

1. **Precondición e Higiene de Studio MCP:**
   - Verifica con `lune run .agents/scripts/state.luau get checks.rojo_build` que `/build` pasó en verde.
   - Lee `.agents/rules/open-cloud-mcp.md`. Llama a `list_roblox_studios` y `get_studio_state` antes de operar: confirma `studio_id`/`place_id` y **nunca detengas un playtest iniciado por el usuario**.
   - Si el cambio afecta red o rendimiento, carga `get_roblox_skill("rbx-network-simulator")` o `get_roblox_skill("rbx-perf-profiling")`.
2. **Arranque de Playtest MCP:**
   - Usa únicamente `list_roblox_studios`, `get_studio_state`, `start_stop_play`, `execute_luau`, `get_console_output`, `character_navigation`, `user_mouse_input`, `user_keyboard_input`, `screen_capture` y `video_capture`.
   - Inicia Playtest con `start_stop_play` (o documenta ejecución headless opcional con Studio CLI `--task RunScript` / Beta Game Server API si no hay UI interactiva disponible).
3. **Smoke Test Automatizado (`playtest-smoke.luau`):**
   - Lee `.agents/skills/playtest/scripts/playtest-smoke.luau` y ejecútalo vía `execute_luau`.
   - Cualquier error en consola (`RUNTIME_CONSOLE_ERRORS`), fallo de spawn/suelo o memoria `> 450 MB` fuerza `checks.playtest_mcp = "fail"`.
4. **Auditoría Espacial, Input Real y Capturas:**
   - Si el mapa es procedural o usa `Workspace.Terrain`, lee y ejecuta `.agents/skills/map-assembly/scripts/runtime-audit.luau` vía `execute_luau` y guarda la salida en `docs/qa/map-audit.md`.
   - Prueba desplazamiento hacia la acción principal y el hub con `character_navigation` (verificando puertas, pasillos y que la cámara no atraviese techos).
   - Valida flujos clave de UI/gameplay (HUD, tienda, botón principal) con `user_mouse_input` (usando `AbsolutePosition + AbsoluteSize / 2` + `GetGuiInset`) y `user_keyboard_input`.
   - Captura evidencia visual con `screen_capture` (vista desde `SpawnLocation` hacia landmarks + 1 vista de gameplay/UI) en `docs/qa/`. Usa `video_capture` breve (en Client) solo si necesitás verificar animaciones, transiciones o stutter.
   - *Nota:* si Studio está minimizado o sin renderizar, las capturas pueden salir negras/grises; no reportes elementos faltantes solo por una captura.
   - Detén Playtest con `start_stop_play`, restaura cámara/Device Simulator/Network Simulator (en cero) y confirma `get_console_output` limpio.
5. **Reporte, Lecciones Aprendidas y Gate 3:**
   - Consolida telemetría, hallazgos (con archivo, línea y agente dueño exacto) y capturas en `docs/qa/playtest-{N}.md`.
   - Si detectaste un bug no obvio de engine/MCP/streaming/UI, agrega **1 línea** (*Síntoma → Causa → Regla preventiva*) en `docs/lessons.md` (manteniendo el archivo `≤ 40` líneas).
   - Actualiza `.agents/state.json` vía CLI atómica:
     ```bash
     lune run .agents/scripts/state.luau batch --skill=/playtest phase=4-qa "phase_label=Build, Playtest & QA" pending_gate=integration checks.playtest_mcp=<pass|fail> artifacts.playtest_report=docs/qa/playtest-{N}.md
     ```
   - **Detente en Gate 3 (`integration`)** para validación humana.