---
name: build
description: Fase 3/4 del harness v2.0. Ejecuta pipeline determinístico completo (freeze-lock, check-code-health, check-security, unit tests en Lune, stylua, selene opcional, luau-lsp, rojo build y validate-map), genera docs/qa/build-report.md y actualiza .agents/state.json vía CLI.
---

# Skill: `/build` (Fase 3/4 — Pipeline Determinístico de Calidad, Seguridad y Rojo Build)

**Agente ejecutor:** `qa` o `tech-lead`.

Ejecuta los gates en orden y registra el resultado de cada comando en `docs/qa/build-report.md`. Si algún gate bloqueante falla, detén la promoción a `/playtest` y reporta el archivo, línea y agente dueño exacto.

1. **Integridad Criptográfica de Contratos (`/freeze`):**
   ```bash
   lune run .agents/skills/freeze/scripts/freeze-lock.luau verify
   ```
   *(Usar `--allow-unfrozen` únicamente en proyectos legacy antes de su primer `/freeze`.)*

2. **Salud de Código, `--!strict` y Presupuesto de Líneas (`300` WARN / `450` ERROR):**
   ```bash
   lune run .agents/skills/build/scripts/check-code-health.luau --src=src --out=docs/qa/code-health.md
   ```
   *(Usar `--legacy` solo si se audita un proyecto existente antes de pasar `/refactor-audit`.)*

3. **Auditoría de Seguridad, Remotes y Monetización:**
   ```bash
   lune run .agents/skills/build/scripts/check-security.luau --src=src --out=docs/qa/security-audit.md
   ```

4. **Unit Tests en Lune (`tests/**/*.spec.luau`):**
   ```bash
   lune run .agents/skills/build/scripts/run-tests.luau --dir=tests --out=docs/qa/test-report.md
   ```
   *(Usar `--allow-empty` solo en proyectos legacy que aún no tienen carpeta `tests/`.)*

5. **Formato, Linting, Tipado y Compilación Rojo:**
   - `stylua --check src`
   - Si existe `selene.toml` en la raíz: `selene src` (si no existe, registrar `checks.selene=skipped`).
   - `rojo sourcemap default.project.json -o sourcemap.json`
   - `luau-lsp analyze --sourcemap=sourcemap.json src`
   - `rojo build default.project.json -o build.rbxl`

6. **Auditoría Espacial del `.rbxl` y Manifiestos Opcionales:**
   - Si el mapa se empaqueta en build:
     ```bash
     lune run .agents/skills/map-assembly/scripts/validate-map.luau build.rbxl --out=docs/qa/map-audit.md
     ```
   - Si existe `docs/specs/monetization-manifest.yaml`:
     ```bash
     lune run .agents/skills/cloud-sync/scripts/check-monetization-manifest.luau --out=docs/qa/cloud-sync-report.md
     ```
   - *Headless opcional (CI / sin UI de Studio):* para correr `playtest-smoke.luau` sin ventana interactiva, podés usar Studio CLI (`--task RunScript --runScriptFile ... --outputFile ... --quitAfterExecution`) o la Beta Game Server API (ver `.agents/rules/open-cloud-mcp.md`).

7. **Informe Consolidado y Telemetría Atómica:**
   - Consolida los resultados y enlaza `code-health.md`, `security-audit.md`, `test-report.md` y `map-audit.md` en `docs/qa/build-report.md`.
   - Actualiza `.agents/state.json` en una sola llamada atómica:
     ```bash
     lune run .agents/scripts/state.luau batch --skill=/build phase=4-qa "phase_label=Build, Playtest & QA" checks.contracts_integrity=<pass|fail> checks.code_health=<pass|fail> checks.security_audit=<pass|fail> checks.unit_tests=<pass|fail> checks.stylua=<pass|fail> checks.selene=<pass|fail|skipped> checks.luau_lsp=<pass|fail> checks.rojo_build=<pass|fail> artifacts.build_report=docs/qa/build-report.md artifacts.code_health=docs/qa/code-health.md artifacts.security_audit=docs/qa/security-audit.md artifacts.test_report=docs/qa/test-report.md
     ```