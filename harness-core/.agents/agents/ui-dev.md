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

## Integración ForgeGUI MCP (Arte UI 2D)
- Antes de generar arte 2D, lee `.agents/rules/forgegui-assets.md` y ejecuta `/ui-assets`.
- Prefiere `UICorner`/`UIStroke`/`UIGradient` para layouts simples y reserva ForgeGUI para marcos estilizados, botones ilustrados, badges, íconos 2D y thumbnails 16:9.
- Ámbito adicional permitido: `docs/specs/ui-asset-manifest.md`, `assets/exports/ui/`, `assets/exports/marketing/` y `src/ReplicatedStorage/Assets/UIAssetCatalog.luau`.
- No mezcles íconos 2D generados con renders de modelos 3D (`assets/exports/icons/` sigue siendo dominio de `blender-3d-artist`).