---
name: refactor-audit
description: Skill de escalabilidad y refactorización modular (Harness v2). Ejecuta check-code-health.luau, identifica archivos sobredimensionados y anti-patrones de rendimiento, y los divide en Orquestador + Submódulos sin romper contratos congelados ni comportamiento, actualizando .agents/state.json.
---

# Skill: `/refactor-audit` (Refactorización Modular y Optimización de Código)

**Agente ejecutor:** `tech-lead`.

## Regla de Oro (Zero Behavior Change)
**PROHIBIDO** cambiar reglas de gameplay, balance, nombres de Remotes, `DataSchema.luau` o firmas públicas de módulos consumidos por otros dominios. Toda refactorización debe preservar comportamiento idéntico y compilar limpio con `rojo build` y `luau-lsp`.

---

## Flujo de Ejecución

1. **Diagnóstico Línea Base:**
   - Lee `.agents/rules/luau-style.md` y `.agents/rules/security.md`.
   - Ejecuta el escáner determinístico:
     ```bash
     lune run .agents/skills/build/scripts/check-code-health.luau --src=src --out=docs/qa/code-health.md --legacy
     ```
   - Inspecciona el **Top 10 Archivos Más Grandes** y la tabla de hallazgos (`FILE_TOO_LARGE`, `LONG_FUNCTION`, `GLOBAL_STATE`, `UNMANAGED_FRAME_CONNECTION`, `GET_DESCENDANTS_IN_FRAME`, `INSTANCE_NEW_IN_FRAME`).

2. **Plan Quirúrgico (`docs/qa/refactor-plan.md`):**
   - Selecciona un lote acotado (**máximo 2–3 archivos por pasada** para evitar diffs riesgosos) empezando por los archivos de lógica más grandes o con mayor acoplamiento.
   - Para cada archivo objetivo define el desglose exacto bajo el patrón **Orquestador + Submódulos**:
     - `NombreService.luau` (`≤ 250` líneas): ciclo de vida (`init`/`cleanup`), validación de Remotes y delegación.
     - `Nombre/Config.luau` (constantes `table.freeze` si mezcla datos con lógica).
     - `Nombre/<Responsabilidad>.luau` (`≤ 250` líneas cada uno): lógica pura, cálculos, estado o efectos desacoplados.
   - Confirma que la estructura Rojo (`default.project.json` o `init.luau` si se convierte un módulo en carpeta) mantenga las mismas rutas de `require` para los llamadores externos.

3. **Refactorización Estructural + Higiene de Rendimiento:**
   - Aplica la división definida en `docs/qa/refactor-plan.md` respetando `--!strict` y tipos explícitos en todos los submódulos nuevos.
   - Aprovecha la pasada para corregir en los archivos tocados cualquier `ERROR`/`WARN` de rendimiento (`_G`/`shared`, APIs deprecadas, conexiones a `RunService` sin `:Disconnect()`/`cleanup()`, `GetDescendants()` en loops de frame).

4. **Verificación Estricta:**
   - Corre el escáner **sin `--legacy`** sobre los archivos intervenidos (o todo `src/` si el proyecto ya está limpio):
     ```bash
     lune run .agents/skills/build/scripts/check-code-health.luau --src=src --out=docs/qa/code-health.md
     ```
   - Verifica `stylua --check src`, `rojo sourcemap`, `luau-lsp analyze` y `rojo build -o build.rbxl`.
   - Si cualquier check de compilación o tipado falla, corrige antes de cerrar la skill.

## Actualización Obligatoria de `.agents/state.json` (Harness v2.0)
Al finalizar, actualiza `.agents/state.json` vía CLI atómica (nunca editando el JSON a mano), reemplazando `<pass|fail>` según la verificación del Paso 4:

```bash
lune run .agents/scripts/state.luau batch --skill=/refactor-audit checks.code_health=<pass|fail> checks.luau_lsp=<pass|fail> checks.rojo_build=<pass|fail> artifacts.code_health=docs/qa/code-health.md artifacts.refactor_plan=docs/qa/refactor-plan.md
```