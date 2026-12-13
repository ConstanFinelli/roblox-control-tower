---
name: report
description: Fase 5 del harness v2.0. Cierra la iteración con game-director generando docs/reports/iteration-{n}.md, actualizando docs/backlog.md, curando docs/lessons.md y actualizando .agents/state.json vía CLI.
---

# Skill: `/report` (Fase 5 — Cierre de Iteración y Retroalimentación)

**Agente ejecutor:** `game-director`.

1. Consolida lo completado, estado de checks (`build-report.md`, `code-health.md`, `security-audit.md`, `test-report.md`, `map-audit.md`, `mobile-ui-audit.md`, `playtest-{N}.md`), riesgos y próximos pasos en `docs/reports/iteration-{N}.md`.
2. Actualiza `docs/backlog.md` marcando tareas completadas y priorizando deuda detectada.
3. Revisa `docs/lessons.md`: verifica que se mantenga `≤ 40` líneas y propone mover patrones repetidos a `.agents/rules/`.
4. Actualiza `.agents/state.json` vía CLI atómica:
   ```bash
   lune run .agents/scripts/state.luau batch --skill=/report phase=5-report "phase_label=Cierre de Iteración" pending_gate=monetization artifacts.iteration_report=docs/reports/iteration-{N}.md
   ```
5. **Detente en Gate 4 (`monetization`)** para revisión humana de ritmo, balance y monetización antes de la siguiente iteración.