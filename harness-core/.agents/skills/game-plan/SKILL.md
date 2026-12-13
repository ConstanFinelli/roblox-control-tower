---
name: game-plan
description: Fase 1 del harness v2.0. Planifica la iteración con game-director (GDD, onboarding de 60s, eventos de AnalyticsService, specs y plan), actualizando .agents/state.json vía CLI sin bajar harness_version.
---

# Skill: `/game-plan` (Fase 1 — Planificación, Onboarding y Specs)

**Agente ejecutor:** `game-director`.

1. Lee `docs/gdd.md`, `docs/backlog.md`, `docs/lessons.md` y el estado actual (`lune run .agents/scripts/state.luau show`) para identificar la iteración `N`.
2. Redacta o actualiza las especificaciones en `docs/specs/` incluyendo obligatoriamente:
   - **Onboarding de Primeros 60 Segundos:** secuencia exacta de los 5 primeros pasos del jugador al entrar (acción principal visible y alcanzable en `< 6 s`).
   - **Telemetría (`AnalyticsService`):** pasos del funnel de onboarding y fuentes/sumideros de economía a registrar.
   - **Checklist de Game Feel:** acciones clave que requieren feedback visual + sonoro (`< 100 ms`).
3. Genera `docs/plans/iteration-{N}.md` con alcance, entregables por agente, criterios de aceptación y specs de tests unitarios requeridos en `tests/`.
4. Actualiza `.agents/state.json` vía CLI atómica (preserva `VERSION` automáticamente):
   ```bash
   lune run .agents/scripts/state.luau batch --skill=/game-plan iteration={N} phase=1-planning "phase_label=Planificación" pending_gate=planning contracts_frozen=false artifacts.plan=docs/plans/iteration-{N}.md
   ```
5. **Detente en Gate 1 (`planning`)** esperando aprobación humana.