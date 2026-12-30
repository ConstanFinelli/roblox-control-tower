---
name: report
description: Fase 5 del harness v2.2. Cierra la iteración con game-director consolidando checks locales y métricas reales de Open Cloud Analytics (solo lectura vía open_cloud_invoke), generando docs/reports/iteration-{n}.md, actualizando docs/backlog.md y .agents/state.json.
---

# Skill: `/report` (Fase 5 — Cierre de Iteración y Retroalimentación)

**Agente ejecutor:** `game-director`.

1. **Telemetría Real de Open Cloud (solo lectura, opcional si el juego está publicado):**
   - Lee `.agents/config.yaml` (`roblox.universe_id`) y `.agents/rules/open-cloud-mcp.md`.
   - Si `roblox.universe_id` está definido y hay conexión a Studio MCP, consulta vía `open_cloud_invoke` (solo `GET`/`POST` de consulta analítica, **sin mutaciones**): retención **D1 / D7**, bounce de primera sesión (`< 60 s` / `61–180 s`), **QPTR** de thumbnails Home y embudos de onboarding (`design/roblox-analytics/SKILL.md`, `design/roblox-growth/SKILL.md`).
   - Si no hay `universe_id` o falta permiso, déjalo explícitamente anotado como *"métricas live no disponibles"* sin inventar datos.
2. Consolida lo completado, estado de checks (`build-report.md`, `code-health.md`, `security-audit.md`, `test-report.md`, `map-audit.md`, `mobile-ui-audit.md`, `playtest-{N}.md`, `cloud-sync-report.md`, `storefront-report.md`), métricas live (si existen), riesgos y próximos pasos en `docs/reports/iteration-{N}.md`.
3. Actualiza `docs/backlog.md` marcando tareas completadas y priorizando deuda o hipótesis de crecimiento basadas en datos reales.
4. Revisa `docs/lessons.md`: verifica que se mantenga `≤ 40` líneas y propone mover patrones repetidos a `.agents/rules/`.
5. Actualiza `.agents/state.json` vía CLI atómica:
   ```bash
   lune run .agents/scripts/state.luau batch --skill=/report phase=5-report "phase_label=Cierre de Iteración" pending_gate=monetization artifacts.iteration_report=docs/reports/iteration-{N}.md
   ```
6. **Detente en Gate 4 (`monetization`)** para revisión humana de ritmo, balance y monetización antes de la siguiente iteración.