# Harness Multi-Agente de Desarrollo en Roblox

**Identidad del Proyecto:** Lee `.agents/config.yaml` (`project`, `build_mode`, `references`, `mcp`, `budgets`, `documents`) y `.agents/VERSION` antes de operar.
**Stack:** Roblox Studio + Rojo 7.7+ + Luau (`--!strict`) + Lune + MCP `Roblox_Studio` + MCP `Blender` + MCP `ForgeGUI` (según `.agents/config.yaml`).
**Memoria Viva y Overrides:** Lee `docs/lessons.md` antes de editar `src/`. Si existe `.agents/project-overrides.md`, aplícalo sobre estas reglas generales.

> **REGLA MAESTRA OBLIGATORIA (Capa 1 — Jerarquía de Verdad y Carga de Skills):**
> Antes de diseñar, planificar, escribir, revisar o auditar código Luau o interactuar con Roblox Studio, resuelve las rutas en `.agents/config.yaml` (`references.roblox_brain` y `references.roblox_dev_skill`) y carga **únicamente** los `SKILL.md` pertinentes a la tarea actual (ej. `core/roblox-networking`, `gameplay/roblox-animation-vfx`, `gameplay/roblox-ui`, `design/roblox-growth`).
>
> **Orden estricto de precedencia ante conflictos:**
> 1. **`.agents/rules/`, `.agents/project-overrides.md` y `AGENTS.md` (Harness):** verdad absoluta en arquitectura del repo, ownership de carpetas, gates, seguridad del proyecto y flujo Rojo-first (**prohibido `multi_edit`**; todo código vive en `src/`).
> 2. **`roblox-brain` (`references.roblox_brain`):** fuente de verdad para APIs de Roblox, límites de plataforma, defaults móviles/consola y trampas del motor (siempre priorizar sobre memoria propia).
> 3. **`roblox-dev-skill` (`references.roblox_dev_skill` y sus `references/`):** referencia complementaria cuando el tema no esté cubierto por los puntos 1 y 2.
>
> **Verificación obligatoria:** al inicio de cada respuesta técnica, declara explícitamente qué archivos `SKILL.md` / reglas cargaste. Si una ruta externa no existe en la máquina actual, continúa usando `.agents/rules/` y deja constancia en una línea.

---

## 1. Reglas No Negociables

1. **Fuente única de verdad:** Todo código vive en `src/` bajo Git y se compila con `rojo build` / `rojo serve`. **PROHIBIDO usar `multi_edit` del MCP `Roblox_Studio`.**
2. **Ámbitos estrictos:** Cada agente edita únicamente sus rutas permitidas. Las reglas técnicas viven en `.agents/rules/` (`luau-style.md`, `security.md`, `level-design-and-3d.md`, `forgegui-assets.md`, `storefront-kit.md`, `open-cloud-mcp.md`) y las referencias externas se cargan **bajo demanda** vía `.agents/config.yaml`.
3. **Contratos sellados (`/freeze`) y Mapas validados (`/map-design` → `/map-assembly` o `/map-retrofit`):** `Types.luau`, `Remotes.luau`, `DataSchema.luau`, `Bootstrap.*.luau` y `default.project.json` quedan sellados por SHA-256 tras Gate 2 (`freeze-lock.luau`). Ningún mapa se da por cerrado sin `checks.map_audit == "pass"`.
4. **Autoridad del Servidor y Seguridad Determinística:** Todo `OnServerEvent` / `OnServerInvoke` en `ServerScriptService/` valida `checkRateLimit`, `typeof()`, `NaN`/`Inf` y estado de servidor (`check-security.luau`). `ProcessReceipt` es idempotente por `PurchaseId`. Para `open_cloud_invoke` (Open Cloud vía Studio MCP sin API keys), cumplir estrictamente `.agents/rules/open-cloud-mcp.md`.
5. **Escalabilidad, Tests, VFX y Rendimiento:** Archivos de lógica `≤ 450` líneas, sin `Humanoid:LoadAnimation`, sin VFX en `ServerScriptService/` y con `rbxassetid://` centralizados en `Assets/*Catalog.luau` (`check-code-health.luau`); lógica pura cubierta por unit tests en Lune (`tests/**/*.spec.luau`), presupuesto de triángulos/móvil (`budgets` en `.agents/config.yaml`), control de `Highlight`/partículas en runtime (`playtest-smoke.luau`) y Game Feel (`SoundCatalog.luau`, `AnimationCatalog.luau` + feedback `< 100 ms`).
6. **Telemetría Atómica v2.4:** Ningún agente edita `.agents/state.json` manualmente; toda actualización de fase, gate o check se ejecuta vía `lune run .agents/scripts/state.luau` al cerrar cualquier skill (`/game-plan`, `/freeze`, `/map-design`, `/asset-pipeline`, `/map-assembly`, `/map-retrofit`, `/ui-assets`, `/storefront-kit`, `/promo-publish`, `/cloud-sync`, `/mobile-audit`, `/refactor-audit`, `/build`, `/playtest`, `/commit`, `/report`). Al iniciar tareas largas, reportar estado vivo (no bloqueante) con `lune run .agents/scripts/state.luau heartbeat --agent=<rol> --skill=/<skill> --status=running --summary="..."`.

---

## 2. Equipo de Agentes (8 Roles, 3 Niveles)

| Nivel | Agente | Ámbito Permitido |
| :---: | :--- | :--- |
| 1 | `game-director` | `docs/gdd.md`, `docs/backlog.md`, `docs/specs/`, `docs/plans/`, `docs/reports/` (nunca toca `src/`) |
| 2 | `tech-lead` | `default.project.json`, `rokit.toml`, `Types.luau`, `Remotes.luau`, `DataSchema.luau`, `Bootstrap.*.luau`, `docs/architecture/`, `/refactor-audit`, `/cloud-sync` (configs/permisos) |
| 3 | `gameplay-dev` | `src/ServerScriptService/Gameplay/`, `src/ReplicatedStorage/Modules/Gameplay/`, `src/StarterPlayerScripts/Gameplay/`, `src/StarterPlayerScripts/VFX/`, `src/ReplicatedStorage/Assets/SoundCatalog.luau`, `src/ReplicatedStorage/Assets/AnimationCatalog.luau`, `tests/gameplay/` |
| 3 | `economy-dev` | `src/ServerScriptService/Economy/`, `src/ReplicatedStorage/Modules/Economy/`, `src/ReplicatedStorage/Assets/MonetizationIds.luau`, `docs/specs/monetization-manifest.yaml`, `tests/economy/` |
| 3 | `map-designer` | `docs/specs/map-layout.md`, `docs/specs/asset-manifest*.md`, `docs/qa/map-upgrade-plan.md`, `src/ReplicatedStorage/Modules/World/`, `src/ServerScriptService/World/`, `src/StarterPlayerScripts/World/` |
| 3 | `blender-3d-artist` | `assets/blender/`, `assets/raw/forgegui/`, `assets/exports/`, `src/ReplicatedStorage/Assets/Catalog.luau`, `docs/architecture/asset-pipeline.md` + MCP `Blender` / `ForgeGUI` (`ExternalOrganic`) |
| 3 | `ui-dev` | `src/StarterPlayerScripts/UI/`, `src/StarterGui/`, `src/ReplicatedStorage/Modules/UI/`, `src/ReplicatedStorage/Assets/UIAssetCatalog.luau`, `docs/specs/ui-asset-manifest.md`, `docs/specs/storefront-brief.md`, `docs/qa/mobile-ui-audit.md`, `assets/exports/ui/`, `assets/exports/marketing/` + MCP `ForgeGUI` (UI 2D) |
| 3 | `qa` | `docs/qa/`, `docs/lessons.md` + Lune validators + MCP `Roblox_Studio` (solo lectura / `execute_luau` efímero) |

*Nota: Las operaciones Git locales atómicas se ejecutan con la skill `/commit` (sin `git push` automático).*