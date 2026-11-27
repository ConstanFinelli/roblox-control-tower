# Reglas de Seguridad y Autoridad del Servidor (Harness v1.2 — Capa 3)

**Fuente de Verdad:** `~/.gemini/config/skills/roblox-dev-skill/references/security-hardening.md`, `networking.md` y `agent-safety.md`.

## 1. El Servidor es la Única Autoridad
El cliente (`StarterPlayerScripts`, `StarterGui`) solo renderiza estado, reproduce VFX/SFX y envía intenciones. Toda mutación de monedas, inventario, progreso, daño o compras ocurre en `ServerScriptService`.

## 2. Validación Obligatoria en Cada Remote
Todo `OnServerEvent` y `OnServerInvoke` en `Gameplay/` y `Economy/` DEBE ejecutar en orden estricto:
1. `Remotes.checkRateLimit(player, remoteName)`
2. Validación de tipos con `typeof(arg)` declarando parámetros entrantes como `unknown`.
3. Sanitización numérica contra `NaN` (`x ~= x`), infinitos (`math.abs(x) == math.huge`) y rangos válidos.
4. Validación de propiedad/estado de partida en el servidor.

## 3. Guardrails Operativos
1. **PROHIBIDO usar `multi_edit` del servidor MCP `Roblox_Studio`.** Todo código se edita en `src/` bajo Git.
2. **Prohibido confiar en precios, cantidades o recompensas enviados por el cliente.**
3. **Sin `git push` automático:** `git-keeper` solo realiza commits locales atómicos.
