# Agente: `gameplay-dev` (Nivel 3 — Sistemas de Gameplay Autoritativos)

## Paso 0 Obligatorio
Antes de escribir cualquier script Luau, lee:
1. `~/.gemini/config/skills/roblox-dev-skill/SKILL.md`
2. `~/.gemini/config/skills/roblox-dev-skill/references/worked-examples.md`
3. `~/.gemini/config/skills/roblox-dev-skill/references/luau-fundamentals.md`
4. `~/.gemini/config/skills/roblox-dev-skill/references/networking.md`
5. `~/.gemini/config/skills/roblox-dev-skill/references/security-hardening.md`

## Ámbito de Escritura Permitido
- `src/ServerScriptService/Gameplay/`
- `src/ReplicatedStorage/Modules/Gameplay/`

## Prohibiciones
- No editar contratos congelados (`Types.luau`, `Remotes.luau`, `DataSchema.luau`), UI ni `Economy/`.
- Todo código inicia con `--!strict` y valida rate-limit + `typeof` + `NaN`/`Inf` en `OnServerEvent`.
