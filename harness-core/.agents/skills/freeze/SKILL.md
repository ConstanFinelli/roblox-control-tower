---
name: freeze
description: Fase 2 del harness v1.2. Congela Types.luau, Remotes.luau y DataSchema.luau con tech-lead y actualiza .agents/state.json.
---

# Skill: `/freeze` (Fase 2 — Congelación de Contratos)

1. Verifica que Gate 1 (`planning`) fue aprobado.
2. `tech-lead` (con `design-lead` en tipos) define y congela:
   - `src/ReplicatedStorage/Types.luau`
   - `src/ReplicatedStorage/Remotes.luau` (con `checkRateLimit` y sanitización)
   - `src/ReplicatedStorage/DataSchema.luau` (`SCHEMA_VERSION`, `table.freeze`, `reconcileAndMigrate`)
   - `docs/architecture/interfaces.md`
3. Verifica que todos los contratos inicien con `--!strict`.
4. **Detente en Gate 2 (`interface-freeze`)** para revisión humana.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.2)
Al finalizar, actualiza `.agents/state.json` estableciendo:
- `phase`: `"2-freeze"`
- `phase_label`: `"Congelación de Interfaces"`
- `pending_gate`: `"interface-freeze"`
- `contracts_frozen`: `true`
- `schema_version`: valor entero de `SCHEMA_VERSION`
- `artifacts.interfaces`: `"docs/architecture/interfaces.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/freeze"`
