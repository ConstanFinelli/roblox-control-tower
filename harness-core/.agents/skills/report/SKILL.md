---
name: report
description: Fase 5 del harness v1.2. Cierra la iteración con director generando docs/reports/iteration-{n}.md, actualizando backlog.md y .agents/state.json.
---

# Skill: `/report` (Fase 5 — Cierre de Iteración)

1. `director` consolida lo completado, métricas de QA, riesgos y próximos pasos en `docs/reports/iteration-{N}.md`.
2. Actualiza `docs/backlog.md` marcando tareas completadas.
3. **Detente en Gate 4 (`monetization`)** para revisar ritmo, balance y precios antes de la siguiente iteración.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.2)
Al finalizar, actualiza `.agents/state.json` estableciendo:
- `phase`: `"5-report"`
- `phase_label`: `"Cierre de Iteración"`
- `pending_gate`: `"monetization"`
- `artifacts.iteration_report`: `"docs/reports/iteration-{N}.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/report"`
