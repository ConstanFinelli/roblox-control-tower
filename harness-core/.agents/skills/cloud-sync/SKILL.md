---
name: cloud-sync
description: Sincroniza de forma declarativa monetización (Dev Products v2, Game Passes v1), live configs (ConfigService) y permisos cross-universe vía open_cloud_invoke sin API keys en el repo, actualizando MonetizationIds.luau y .agents/state.json.
---

# Skill: `/cloud-sync` (Sincronización Declarativa con Open Cloud MCP)

**Agente ejecutor:** `economy-dev` (monetización) o `tech-lead` (configs y permisos cross-universe).

> **Precondición:** Leer `.agents/rules/open-cloud-mcp.md`, `.agents/rules/security.md` y `.agents/config.yaml` (`roblox.universe_id`). Cargar `get_roblox_skill("rbx-permissions")` y `get_roblox_skill("rbx-open-cloud-usage")` antes de mutar recursos.

1. **Verificación de entorno Studio MCP:**
   - Llama a `list_roblox_studios` y `get_studio_state`. Confirma `studio_id` y `place_id` (staging vs. prod).
   - Si el lugar no está publicado o falta `roblox.universe_id`, detente y deja constancia sin inventar IDs.

2. **Validación local del manifiesto de monetización:**
   - Si existe `docs/specs/monetization-manifest.yaml`, ejecuta:
     ```bash
     lune run .agents/skills/cloud-sync/scripts/check-monetization-manifest.luau
     ```
   - Si no existe, créalo (con `game-director`/`economy-dev`) siguiendo el formato clave-valor:
     - `universe_id`: `<id>` (opcional, sobrescribe `.agents/config.yaml` si se indica)
     - Lista `items:` con `key`, `kind` (`DevProduct` | `GamePass`), `name`, `price`, `description`, `icon_path` (opcional), `is_for_sale` (`true`|`false`), `id` (se completa tras sync).
   - Corrige cualquier `ERROR` reportado por el validador antes de contactar Open Cloud.

3. **Diff de Solo Lectura (sin mutar):**
   - Consulta con `open_cloud_invoke` (solo `GET`):
     - Developer Products: `GET /developer-products/v2/universes/{universeId}/developer-products/creator` (verifica endpoint exacto con `http_get` si la spec cambió).
     - Game Passes: `GET /game-passes/v1/universes/{universeId}/game-passes`.
     - Live Configs (`ConfigService`): si el proyecto usa claves live, compáralas contra los defaults en `src/` (recordar: una clave live con el mismo nombre **pisa** el default de código en `GetValue("x") or DEFAULT`).
     - Permisos cross-universe (solo si se comparten assets entre staging/prod): inspeccionar qué `AssetId` requieren `asset-permissions-api`.
   - Presenta un **resumen de diff** (`create`, `update`, `unchanged`, `drift`) en Markdown.

4. **Gate de Aprobación Humana (por lote):**
   - **Detente y pide confirmación explícita** antes de ejecutar cualquier `POST`/`PATCH` de Developer Products, Game Passes o `asset-permissions-api`.
   - Recuerda en el resumen si algún producto/pase cambia de precio o sale a la venta.

5. **Aplicación y Generación de `MonetizationIds.luau`:**
   - Tras la aprobación, ejecuta los `POST`/`PATCH` aprobados con `open_cloud_invoke` (usando `bodyEncoding: "multipart"` cuando el endpoint lo requiera — p. ej. `game-passes/v1` / `developer-products`).
   - Escribe los IDs reales devueltos en `src/ReplicatedStorage/Assets/MonetizationIds.luau` (`--!strict`, `table.freeze`) y actualiza `id` en `docs/specs/monetization-manifest.yaml`.
   - Recuerda que en el servidor `ProcessReceipt` debe seguir siendo idempotente por `PurchaseId` y contemplar reversión ante webhook **Transaction Refunded** (`open-cloud-mcp.md` / `security.md`).

6. **Verificación Post-Sync y Telemetría Atómica:**
   - Re-ejecuta `check-monetization-manifest.luau` para confirmar `0` errores y estado `synced`.
   - Actualiza `.agents/state.json` vía CLI atómica (nunca editando JSON a mano):
     ```bash
     lune run .agents/scripts/state.luau batch --skill=/cloud-sync checks.cloud_sync=<pass|dry_run|pending_approval|fail> artifacts.monetization_manifest=docs/specs/monetization-manifest.yaml
     ```
