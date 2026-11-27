---
name: game-plan
description: Fase 1 del harness v1.2. Planifica la iteración con director y design-lead generando specs y plan, y actualiza .agents/state.json.
---

# Skill: `/game-plan` (Fase 1 — Planificación)

1. Lee `docs/gdd.md` y `docs/backlog.md` para identificar la siguiente iteración `N`.
2. Con `design-lead`, redacta las especificaciones técnicas en `docs/specs/`.
3. Con `director`, genera `docs/plans/iteration-{N}.md` con alcance, entregables por ámbito y criterios de aceptación.
4. **Detente en Gate 1 (`planning`)** esperando aprobación humana.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.2)
Al finalizar, actualiza `.agents/state.json` preservando campos existentes y estableciendo:
- `harness_version`: `"1.2"`
- `iteration`: `{N}`
- `phase`: `"1-planning"`
- `phase_label`: `"Planificación"`
- `pending_gate`: `"planning"`
- `contracts_frozen`: `false`
- `artifacts.plan`: `"docs/plans/iteration-{N}.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/game-plan"`
