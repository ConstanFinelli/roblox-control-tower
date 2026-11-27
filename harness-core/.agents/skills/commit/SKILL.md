---
name: commit
description: Fase 4B del harness v1.2. Crea commits atómicos locales con git-keeper (sin git push) y actualiza .agents/state.json.
---

# Skill: `/commit` (Fase 4B — Commits Atómicos Locales)

1. Verifica que `build-report.md` y `playtest-{N}.md` están en `PASS`.
2. `git-keeper` agrupa los cambios en commits atómicos siguiendo Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`).
3. **Nunca ejecutar `git push` automáticamente.**

## Actualización Obligatoria de `.agents/state.json` (Harness v1.2)
Al finalizar, actualiza `.agents/state.json` estableciendo:
- `phase`: `"4b-commit"`
- `phase_label`: `"Commits Atómicos"`
- `pending_gate`: `"push-approval"` (si hay commits locales listos para promover) o `null`
- `updated_at`: timestamp ISO-8601 UTC actual
- `updated_by_skill`: `"/commit"`
