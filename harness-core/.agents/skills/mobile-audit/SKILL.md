---
name: mobile-audit
description: Fase 3B del harness v2.2. Ejecuta auditoría determinística de ergonomía táctil, safe areas, texto, presupuesto de ViewportFrames y assets de ForgeGUI vía ui-mobile-audit.luau + Device Simulator en Studio, generando docs/qa/mobile-ui-audit.md y actualizando .agents/state.json.
---

# Skill: `/mobile-audit` (Fase 3B — Auditoría Determinística de UI Móvil)

**Agente ejecutor:** `ui-dev` (auditoría de cierre) o `qa` (en modo solo lectura).

1. **Verificación Estática Rápida (`UIAssetCatalog.luau`):**
   - Si existe `src/ReplicatedStorage/Assets/UIAssetCatalog.luau`, verifica que no queden URLs externas ni assets críticos con `Status == "generated"` sin importar antes del release.
2. **Auditoría en Vivo en Roblox Studio (`ui-mobile-audit.luau`):**
   - Lee `.agents/rules/open-cloud-mcp.md`. Verifica `list_roblox_studios` y `get_studio_state` (no detengas un playtest abierto por el usuario).
   - Carga `get_roblox_skill("rbx-device-simulator-lua")` para activar emulación móvil (`667×375` o viewport compacto) **antes** de iniciar Play.
   - Inicia sesión Playtest en Studio (`start_stop_play` vía MCP `Roblox_Studio`, sin usar `multi_edit`).
   - Lee `.agents/skills/mobile-audit/scripts/ui-mobile-audit.luau` y ejecútalo en el cliente vía `execute_luau`.
   - Opcional: valida taps reales con `user_mouse_input` (confirmando hit-target + safe area) y toma 1 captura con `screen_capture` (no juzgues elementos ocultos si Studio estaba minimizado o sin renderizar).
   - Al cerrar, desactiva Device Simulator (persiste entre playtests si no se limpia) y detén solo la sesión iniciada por el agente.
3. **Criterios de Gate (`checks.mobile_audit`):**
   - El gate **DEBE fallar** (`fail`) si el script reporta `ERROR > 0`:
     - Botones interactivos `< 44×44 px` (`TOUCH_TARGET_TOO_SMALL`).
     - Elementos recortados fuera del `ViewportSize` (`UI_CLIPPED_OUTSIDE_VIEWPORT`).
     - Textos truncados (`TEXT_TRUNCATED`).
     - URLs externas de ForgeGUI sin importar (`EXTERNAL_IMAGE_URL`).
     - `> 8` `ViewportFrame`s simultáneos (`EXCESSIVE_VIEWPORT_FRAMES`).
4. **Reporte y Telemetría Atómica:**
   - Guarda la salida completa en `docs/qa/mobile-ui-audit.md`.
   - Actualiza `.agents/state.json` con la CLI atómica (nunca editando JSON a mano):
     ```bash
     lune run .agents/scripts/state.luau batch --skill=/mobile-audit phase=3b-mobile-audit "phase_label=Auditoría Móvil" checks.mobile_audit=<pass|fail> artifacts.mobile_audit=docs/qa/mobile-ui-audit.md
     ```