---
name: commit
description: Fase 4B del harness v2.0. Crea commits atómicos locales en Conventional Commits (sin git push ni comandos destructivos) tras validar build/playtest, actualizando .agents/state.json vía CLI.
---

# Skill: `/commit` (Fase 4B — Commits Atómicos Locales)

1. Verifica con `git status` y `lune run .agents/scripts/state.luau show` que `checks.rojo_build == "pass"` y (si hubo cambios de runtime) `checks.playtest_mcp == "pass"`.
2. Revisa `git diff --cached` para confirmar que no se suben secretos, archivos `.rbxl` temporales no deseados ni `.DS_Store`.
3. Agrupa los cambios en commits atómicos siguiendo Conventional Commits (`feat:`, `fix:`, `refactor:`, `test:`, `docs:`, `chore:`).
4. **Reglas no negociables:** **PROHIBIDO** ejecutar `git push`, `git reset --hard` o `git push --force` sin autorización explícita del humano; prohibido editar código en `src/` durante esta skill.
5. Actualiza `.agents/state.json` vía CLI atómica:
   ```bash
   lune run .agents/scripts/state.luau batch --skill=/commit phase=4b-commit "phase_label=Commits Atómicos" pending_gate=push-approval
   ```