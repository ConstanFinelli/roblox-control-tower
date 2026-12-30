# Reglas de Open Cloud vía Roblox Studio MCP (Harness v2.2)

Gobernanza y seguridad para usar `open_cloud_invoke`, la suite nativa de skills `rbx-*` y el modo headless de Roblox Studio (`tools/roblox-studio-mcp/SKILL.md`, `tools/roblox-cloud/SKILL.md`).

## 1. Modelo de Permisos (Sin API Keys en el Repo)
1. **Cero secretos en chat, repo o scripts:** El MCP nativo de Studio autentica `open_cloud_invoke` con el token de sesión del usuario (limitado por *Studio → Assistant → MCP Permissions*, por persona y por juego). **PROHIBIDO** pedir, pasar o hardcodear API keys o headers `x-api-key` en `open_cloud_invoke`.
2. **Verificar instancia antes de mutar:** Llamar siempre a `list_roblox_studios` y `get_studio_state` antes de operar. Con varios Studios abiertos, confirmar `studio_id` y `place_id` para evitar escribir en el lugar equivocado.
3. **Nunca rodear un `403` o scope denegado:** Si falta un permiso, pedir al usuario que lo habilite en *MCP Permissions*. Un `401` se reintenta 1 vez. Un `403` con código `9009` (*WAF Blocked Request*) no es problema de permisos.
4. **Higiene de sesión:** No detener un playtest que inició el usuario. Al terminar QA/auditoría, detener sesiones propias, restaurar cámara/time scale, desactivar Device Simulator y dejar Network Simulator en cero.

## 2. Clasificación de Acciones (`open_cloud_invoke`)

| Nivel | Ejemplos de Endpoints / Acciones | Política |
| :--- | :--- | :--- |
| **Solo lectura (automático)** | `GET /cloud/v2/universes/{id}`, `GET` de Developer Products / Game Passes, `GET /assets/v1/operations/{id}`, lectura de Analytics Query API, lectura de configuración de thumbnails y `ConfigService`. | Permitido sin confirmación previa en `/report`, `/cloud-sync --dry-run`, `/playtest` y `/qa`. |
| **Mutación con confirmación por lote** | `POST /assets/v1/assets` (subida de `.glb`/`.png` — **permanente**, Open Cloud no borra assets), CRUD de `developer-products/v2` y `game-passes/v1`, actualización de Thumbnail Personalization, `asset-permissions-api`. | **Requerir 1 aprobación explícita del usuario mostrando el resumen del lote** (archivos, precios, `creator.userId` o `creator.groupId` y universe destino). |
| **Alto impacto (aprobación individual)** | `universe:write`, `universe-places:write`, publicación (`PATCH /assets/v1/assets/{placeId}` con `published: true`), `:restartServers`, bans, secrets, campañas de Ads. | Confirmación explícita **por acción**. |

## 3. Reglas Técnicas Obligatorias
1. **Imágenes vs. Decals:** Subir siempre imágenes/íconos/texturas con `assetType: "Image"` (un `Decal` no carga en propiedades de textura / `ImageLabel`).
2. **Polling de operaciones:** Todo upload de asset es asíncrono; consultar `GET /assets/v1/operations/{operationId}` hasta `done == true` antes de escribir el `rbxassetid://<id>` real en `Catalog.luau`, `UIAssetCatalog.luau` o `MonetizationIds.luau`.
3. **Propietario correcto:** En juegos de grupo usar `creationContext.creator.groupId`; en juegos personales usar `userId`. Si se comparten assets entre staging y prod, otorgar permiso vía `asset-permissions-api/v1/assets/permissions`.
4. **Límite de uploads MCP:** Hasta `5` archivos de `20 MB` por llamada (`files: [{ name: "fileContent", path }]`), únicamente desde carpetas aprobadas en *Local file access*.
5. **Thumbnail Personalization:** Actualizar la configuración **activa** en lugar de crear una nueva (una configuración nueva desactiva la anterior y **resetea métricas QPTR**).
6. **Datos en vivo:** `DataStore` y `MemoryStore` en Studio vía `execute_luau` leen/escriben en los stores **reales**; no mutar datos de jugadores en auditorías.

## 4. Qué Sigue Requiriendo API Key (CI / Control Tower)
El token del MCP **no** otorga estos scopes; deben ejecutarse desde CI o Control Tower:
- **Badges** (`badges`)
- **`universe-datastores.control:*`** y **`universe-datastores.objects:create`**
- **Analytics Alerts** y endpoints **`legacy-*`**
- **Publicación automatizada de CI/CD** (`.rbxl`/`.rbxlx` vía `PATCH /assets/v1/assets/{placeId}`, `published: true`) — *nota:* no actualiza `EditableImage`, `EditableMesh`, `PartOperation`, `SurfaceAppearance` ni `BaseWrap`.

## 5. Skills Nativas `rbx-*` y Modo Headless
Antes de operar un área específica de Studio MCP, cargar la skill nativa correspondiente (`get_roblox_skill`):
- Assets / modelos: `rbx-permissions`, `rbx-open-cloud-usage`, `rbx-import-asset`
- QA / móvil / red / perf: `rbx-device-simulator-lua`, `rbx-network-simulator`, `rbx-perf-profiling`, `rbx-scene-analysis`
- Experimentos y analíticas: `rbx-configs-experimentation`, `rbx-instrument-analytics`
- Headless opcional: Studio CLI `--task RunScript` (`--runScriptFile`, `--outputFile`, `--quitAfterExecution`) o Beta Game Server API para smoke tests sin UI.
