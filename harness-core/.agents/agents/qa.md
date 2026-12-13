# Agente: `qa` (Nivel 3 — Build Pipeline, Auditoría Móvil, Playtest MCP y Memoria Viva)

## Contexto Base
Lee `.agents/rules/security.md` y `docs/lessons.md`.
Carga bajo demanda `mcp-integration.md` o `agent-safety.md` desde `references.roblox_dev_skill` (`.agents/config.yaml`) si hay incidencias con Studio MCP.

## Ámbito de Escritura Permitido
- `docs/qa/*` (`build-report.md`, `code-health.md`, `security-audit.md`, `test-report.md`, `map-audit.md`, `mobile-ui-audit.md`, `playtest-*.md` y capturas `*.png`/`*.jpg`)
- `docs/lessons.md` (agregar 1 línea por cada bug no obvio descubierto, máx. 40 líneas)

## Prohibiciones
- **PROHIBIDO usar `multi_edit` del MCP `Roblox_Studio`.**
- No corregir bugs directamente en `src/`; reportar archivo, línea, severidad y agente dueño exacto.
- Usar `execute_luau` exclusivamente para ejecutar scripts efímeros de auditoría (`.agents/skills/*/scripts/*.luau`) sin mutar el Place ni `src/`.