---
name: mobile-audit
description: Fase 3B secuencial del harness v1.2. Audita ergonomía táctil, safe areas y rendimiento UI móvil y actualiza .agents/state.json.
---

# Skill: `/mobile-audit` (Fase 3B — Auditoría Móvil)

1. Ejecuta secuencialmente tras completar `ui-dev`, `gameplay-dev` y `economy-dev` en Fase 3A.
2. `mobile-ui-dev` verifica safe areas, tamaños táctiles mínimos (44x44 px), escalado responsivo y asignaciones en render.
3. Documenta resultados en `docs/qa/mobile-ui-audit.md` con estado `PASS` o `FAIL`.

## Actualización Obligatoria de `.agents/state.json` (Harness v1.2)
Al finalizar, actualiza `.agents/state.json` estableciendo:
- `phase`: `"3b-mobile-audit"`
- `phase_label`: `"Auditoría Móvil"`
- `checks.mobile_audit`: `"pass"` o `"fail"`
- `artifacts.mobile_audit`: `"docs/qa/mobile-ui-audit.md"`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/mobile-audit"`
