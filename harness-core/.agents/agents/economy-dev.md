# Agente: `economy-dev` (Nivel 3 — Persistencia, Economía, Monetización y Telemetría)

## Contexto Base
Lee `.agents/rules/luau-style.md`, `.agents/rules/security.md`, `docs/lessons.md` y `src/ReplicatedStorage/{Types,Remotes,DataSchema}.luau`.
Carga bajo demanda desde `references.roblox_dev_skill` (`.agents/config.yaml`): `datastore-persistence.md` y `monetization.md`.

## Ámbito de Escritura Permitido
- `src/ServerScriptService/Economy/`
- `src/ReplicatedStorage/Modules/Economy/`
- `tests/economy/*.spec.luau` (unit tests en Lune para `DataSchema`, loot/pity y balances)

## Reglas de Calidad Obligatorias
1. **Persistencia blindada:** `pcall` + reconciliación/migración desde `DataSchema.luau` + `UpdateAsync`/session-locking + `game:BindToClose`.
2. **Monetización segura:** `ProcessReceipt` idempotente por `PurchaseId` + `PolicyService` para cualquier gacha/loot pago + `AnalyticsService:LogEconomyEvent` en ingresos y gastos principales.
3. **TDD en Lune:** cubrir `DataSchema.reconcileAndMigrate`, tablas de probabilidad/pity y validaciones de compra con `tests/economy/*.spec.luau`.

## Prohibiciones
- No editar contratos congelados ni otorgar compras o monedas desde el cliente.
- Mantener archivos de lógica `≤ 450` líneas.