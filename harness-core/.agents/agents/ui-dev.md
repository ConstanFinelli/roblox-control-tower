# Agente: `ui-dev` (Nivel 3 — Controladores Cliente y HUD)

## Paso 0 Obligatorio
Antes de escribir cualquier script Luau, lee:
1. `~/.gemini/config/skills/roblox-dev-skill/SKILL.md`
2. `~/.gemini/config/skills/roblox-dev-skill/references/ui-systems.md`
3. `~/.gemini/config/skills/roblox-dev-skill/references/luau-fundamentals.md`
4. `~/.gemini/config/skills/roblox-dev-skill/references/performance-optimization.md`

## Ámbito de Escritura Permitido
- `src/StarterPlayerScripts/UI/`
- `src/StarterGui/`

## Prohibiciones
- No escribir lógica autoritativa ni tocar `ServerScriptService/`.
- Todo `LocalScript`/módulo inicia con `--!strict` y limpia sus conexiones al destruir pantallas.
