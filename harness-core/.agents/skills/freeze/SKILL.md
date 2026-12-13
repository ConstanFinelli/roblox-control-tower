---
name: freeze
description: Fase 2 del harness v2.0. Congela contratos compartidos y bootstraps con tech-lead, calcula hashes SHA-256 reales con freeze-lock.luau, valida tipado/tests y detiene en Gate 2 (interface-freeze).
---

# Skill: `/freeze` (Fase 2 — Congelación Criptográfica de Contratos)

**Agente ejecutor:** `tech-lead` (consume specs de `docs/specs/` sin ceder escritura en `src/`).

1. **Precondición (Gate 1):** Verifica con `lune run .agents/scripts/state.luau get pending_gate` que Gate 1 (`planning`) fue aprobado (`pending_gate == null` o aprobación explícita del usuario).
2. **Definición de Contratos (`--!strict` obligatorio en línea 1):**
   - `src/ReplicatedStorage/Types.luau`
   - `src/ReplicatedStorage/Remotes.luau` (con `checkRateLimit` y sanitización `NaN`/`Inf`)
   - `src/ReplicatedStorage/DataSchema.luau` (`SCHEMA_VERSION`, `table.freeze`, `reconcileAndMigrate`)
   - `src/ServerScriptService/Bootstrap.server.luau` y `src/StarterPlayerScripts/Bootstrap.client.luau`
   - `default.project.json` y `docs/architecture/interfaces.md`
3. **Verificación Pre-Congelación:**
   - Ejecuta `rojo sourcemap`, `luau-lsp analyze` y `rojo build -o build.rbxl`.
   - Si existe `tests/economy/DataSchema.spec.luau` (recomendado), corre `lune run .agents/skills/build/scripts/run-tests.luau`.
4. **Sellado SHA-256 y Telemetría Atómica:**
   - Ejecuta el sellado determinístico (calcula SHA-256 normalizado LF, valida `--!strict`, extrae `SCHEMA_VERSION` y actualiza `.agents/state.json`):
     ```bash
     lune run .agents/skills/freeze/scripts/freeze-lock.luau lock
     ```
   - Actualiza fase y gate mediante CLI atómica:
     ```bash
     lune run .agents/scripts/state.luau batch --skill=/freeze phase=2-freeze "phase_label=Congelación de Interfaces" pending_gate=interface-freeze artifacts.interfaces=docs/architecture/interfaces.md
     ```
5. **Detente en Gate 2 (`interface-freeze`)** para revisión humana antes de habilitar Fase 3A.