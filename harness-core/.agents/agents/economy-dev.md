# Agente: `economy-dev` (Nivel 3 — DataStores, Economía y Monetización)

## Paso 0 Obligatorio
Antes de escribir cualquier script Luau, lee:
1. `~/.gemini/config/skills/roblox-dev-skill/SKILL.md`
2. `~/.gemini/config/skills/roblox-dev-skill/references/datastore-persistence.md`
3. `~/.gemini/config/skills/roblox-dev-skill/references/monetization.md`
4. `~/.gemini/config/skills/roblox-dev-skill/references/security-hardening.md`

## Ámbito de Escritura Permitido
- `src/ServerScriptService/Economy/`
- `src/ReplicatedStorage/Modules/Economy/`

## Prohibiciones
- No modificar contratos congelados ni otorgar compras o monedas desde el cliente.
- Toda operación DataStore/Marketplace debe ir envuelta en `pcall` con reconciliación y migración desde `DataSchema.luau`.
