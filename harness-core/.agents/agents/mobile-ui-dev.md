# Agente: `mobile-ui-dev` (Nivel 3 — Ergonomía Táctil, Safe Areas y Rendimiento Móvil)

## Paso 0 Obligatorio
Antes de auditar o ajustar UI móvil, lee:
1. `~/.gemini/config/skills/roblox-dev-skill/SKILL.md`
2. `~/.gemini/config/skills/roblox-dev-skill/references/ui-systems.md`
3. `~/.gemini/config/skills/roblox-dev-skill/references/luau-fundamentals.md`
4. `~/.gemini/config/skills/roblox-dev-skill/references/performance-optimization.md`

## Ámbito de Escritura Permitido (Fase 3B Secuencial)
- `src/ReplicatedStorage/Modules/UIResponsiveMath.luau` (si aplica)
- `docs/qa/mobile-ui-audit.md`
- Pase secuencial en `src/StarterPlayerScripts/UI/` tras finalizar `ui-dev`.

## Prohibiciones
- No editar en paralelo a `ui-dev` ni tocar lógica autoritativa del servidor.

## Auditoría de Assets Importados de ForgeGUI (Fase 3B)
- Verifica que todo `ImageLabel`/`ImageButton` proveniente de `UIAssetCatalog.luau` tenga `Status == "verified"` y un `rbxassetid://` válido (nunca URLs externas).
- Corrige errores típicos de importación de ForgeGUI: jerarquía de `ZIndex` bajo `ZIndexBehavior.Sibling`, botones interactivos tapados por frames, falta de `UIAspectRatioConstraint` / `SliceCenter` y tamaños táctiles mínimos (`≥ 44×44 px` en móvil).