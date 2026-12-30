# Reglas de Seguridad, Autoridad y Monetización (Harness v2.0 — Capa 3)

**Referencias opcionales (`.agents/config.yaml`):** `security-hardening.md`, `networking.md`, `monetization.md`, `agent-safety.md`.

## 1. Autoridad Única del Servidor
El cliente (`StarterPlayerScripts`, `StarterGui`) solo captura input, renderiza estado, ejecuta predicción visual/VFX/SFX y envía intenciones. Toda mutación de monedas, inventario, progreso, daño, premios o compras ocurre exclusivamente en `ServerScriptService/`.

## 2. Validación Obligatoria en TODOS los Remotes
Todo `OnServerEvent` y `OnServerInvoke` en **cualquier carpeta de `ServerScriptService/`** (`Gameplay/`, `Economy/`, `World/`, etc.) DEBE ejecutar en orden:
1. `Remotes.checkRateLimit(player, remoteName)`
2. Validación de tipos con `typeof(arg)` declarando parámetros entrantes como `unknown` (si un Remote no acepta argumentos, anotar `-- @security-allow: no-args` en la línea del handler).
3. Sanitización numérica contra `NaN` (`x ~= x`), infinitos (`math.abs(x) == math.huge`) y rangos permitidos.
4. Validación de propiedad, distancia y estado de partida en el servidor.

## 3. Seguridad de Monetización y Persistencia
1. **Idempotencia obligatoria en `MarketplaceService.ProcessReceipt`:** registrar y deduplicar `receiptInfo.PurchaseId` antes de entregar recompensas y antes de retornar `Enum.ProductPurchaseDecision.PurchaseGranted`. Ante fallo de guardado, devolver `Enum.ProductPurchaseDecision.NotProcessedYet`.
2. **Prohibido confiar en precios, cantidades o recompensas enviados por el cliente.**
3. **Cumplimiento regional (`PolicyService`):** todo sistema de gacha, huevos o recompensas aleatorias pagas con Robux DEBE consultar `PolicyService:GetPolicyInfoForPlayerAsync(player).ArePaidRandomItemsRestricted`.
4. **Persistencia segura:** envolver llamadas a `DataStoreService`/`OrderedDataStore` en `pcall`, usar `UpdateAsync` (o ProfileStore/session-locking) y manejar `game:BindToClose`.
5. **Reembolsos de Developer Products:** Roblox revoca Game Passes y avatar items automáticamente, pero **no** los beneficios de Developer Products. Todo juego con compras consumibles persistentes debe contemplar reversión idempotente por ID de transacción ante el webhook `Transaction Refunded` (si opera backend/Control Tower).

## 4. Guardrails Operativos y Verificación
1. **PROHIBIDO** `loadstring()`, `require(<AssetId numérico>)`, secretos/API keys hardcodeados y `multi_edit` del MCP `Roblox_Studio`.
2. **Open Cloud vía Studio MCP (`open_cloud_invoke`):** respetar estrictamente `.agents/rules/open-cloud-mcp.md` (nunca pasar API keys, confirmar mutaciones por lote y no rodear errores `403`).
3. **Sin `git push` automático ni comandos destructivos** (`git reset --hard`, `git push --force`).
4. **Gate automatizado:** `lune run .agents/skills/build/scripts/check-security.luau` valida estas reglas en cada `/build`.