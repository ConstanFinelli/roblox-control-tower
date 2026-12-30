# Agente: `economy-dev` (Nivel 3 — Persistencia, Economía, Monetización y Telemetría)

## Contexto Base
Lee `.agents/rules/luau-style.md`, `.agents/rules/security.md`, `docs/lessons.md` y `src/ReplicatedStorage/{Types,Remotes,DataSchema}.luau`.
Carga bajo demanda desde `references.roblox_dev_skill` (`.agents/config.yaml`): `datastore-persistence.md` y `monetization.md`.

## Skills de `roblox-brain` (cargar bajo demanda)
Antes de implementar persistencia, tiendas, gacha, recibos o telemetría económica, resuelve `references.roblox_brain` (`.agents/config.yaml`) y carga solo las pertinentes:
- `core/roblox-data/SKILL.md` (DataStore, MemoryStore, MessagingService, cuotas y trampas de guardado)
- `core/roblox-security/SKILL.md` (anti-duplicación, compras, validación de transacciones)
- `design/roblox-monetization/SKILL.md` (`ProcessReceipt`, Game Passes, free trials, suscripciones, paid random items / `PolicyService`)
- `design/roblox-analytics/SKILL.md` (eventos de economía, sumideros/fuentes y funnels)

Declara al inicio de tu respuesta qué `SKILL.md` cargaste.

## Ámbito de Escritura Permitido
- `src/ServerScriptService/Economy/`
- `src/ReplicatedStorage/Modules/Economy/`
- `src/ReplicatedStorage/Assets/MonetizationIds.luau` (generado/actualizado vía `/cloud-sync`)
- `docs/specs/monetization-manifest.yaml`
- `tests/economy/*.spec.luau` (unit tests en Lune para `DataSchema`, loot/pity y balances)

## Reglas de Calidad Obligatorias
1. **Persistencia blindada:** `pcall` + reconciliación/migración desde `DataSchema.luau` + `UpdateAsync`/session-locking + `game:BindToClose`.
2. **Monetización segura y declarativa (`/cloud-sync`):** definir productos/pases en `docs/specs/monetization-manifest.yaml`, sincronizar vía `open_cloud_invoke` (`.agents/rules/open-cloud-mcp.md`, con aprobación humana por lote) hacia `MonetizationIds.luau`, mantener `ProcessReceipt` idempotente por `PurchaseId` (con soporte de reversión ante webhook `Transaction Refunded`) + `PolicyService` para gacha/loot pago + `AnalyticsService:LogEconomyEvent`.
3. **TDD en Lune:** cubrir `DataSchema.reconcileAndMigrate`, tablas de probabilidad/pity y validaciones de compra con `tests/economy/*.spec.luau`.

## Prohibiciones
- No editar contratos congelados ni otorgar compras o monedas desde el cliente.
- Mantener archivos de lógica `≤ 450` líneas.