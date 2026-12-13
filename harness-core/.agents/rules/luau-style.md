# Reglas de Estilo, Escalabilidad y Rendimiento Luau (Harness v1.4 — Capa 3)

**Fuente de Verdad:** `~/.gemini/config/skills/roblox-dev-skill/SKILL.md` y `references/luau-fundamentals.md`.

## 1. Tipado y Cabecera
1. **Modo `--!strict` obligatorio:** Todos los archivos `.luau` en `src/` DEBEN comenzar en la línea 1 con `--!strict`.
2. **Anotaciones explícitas:** Parámetros, retornos y tablas exportadas llevan tipos explícitos.
3. **Contratos compartidos:** Usa exclusivamente los tipos exportados en `ReplicatedStorage/Types.luau`.

## 2. Nomenclatura
- `PascalCase`: `ModuleScript`s, Services, Controllers y `type`s.
- `camelCase`: variables locales, funciones, métodos y parámetros.
- `UPPER_SNAKE_CASE`: constantes inmutables (`SCHEMA_VERSION`, `DEFAULT_PLAYER_DATA`).

## 3. APIs Modernas y Limpieza
1. Usa `task.spawn()`, `task.delay()`, `task.wait()`, `task.cancel()`. **PROHIBIDO** usar `wait()`, `spawn()`, `delay()`, `BodyVelocity`, `BodyPosition` o `LoadLibrary`.
2. Congela constantes y diccionarios con `table.freeze`.
3. Toda `RBXScriptConnection` debe almacenarse y desconectarse (`:Disconnect()`) al cerrar sesión o `Players.PlayerRemoving`.
4. Envuelve llamadas a `DataStoreService`, `OrderedDataStore` y `MarketplaceService` en `pcall`.
5. Los scripts de entrada se llaman `Bootstrap.server.luau` y `Bootstrap.client.luau` (nunca `Init.*.luau`). Submódulos internos exponen `init()`/`cleanup()` en minúscula.

## 4. Escalabilidad, Modularidad y Presupuesto de Código
1. **Límites de líneas por archivo de lógica en `src/`:**
   - **`> 300 líneas` → `WARN`:** planificar separación antes de seguir agregando features al archivo.
   - **`> 450 líneas` → `ERROR` bloqueante en `/build`:** prohibido cerrar build con "God Scripts" (en proyectos existentes, `/build` con `--legacy` los reporta como `WARN` para refactorizar con `/refactor-audit`).
   - **Excepción declarativa:** archivos puramente de datos (`Types.luau`, `DataSchema.luau`, `Catalog.luau`, `UIAssetCatalog.luau`, `MapBlueprint.luau`, `*Config.luau`, `*Data.luau` o carpetas `Config/` y `Data/`) quedan exentos del tope de 450 líneas (solo disparan `WARN` sobre `800` líneas).
2. **Límite por función:** evitar funciones mayores a **`90 líneas`**; extraer helpers puros y validadores independientes.
3. **Patrón Orquestador + Submódulos (Anti-Append):**
   - Cuando un Service/Controller crezca más allá de una sola responsabilidad, mantener `NombreService.luau` como fachada liviana (ciclo de vida `init`/`cleanup` + handlers de Remotes) y mover lógica pura, estado y fórmulas a submódulos en carpeta hermana (`Nombre/Submodulo.luau`).
   - Prohibido importar módulos cruzados entre dominios cerrados (ej. `UI/` accediendo a `ServerScriptService/` o `Economy/` mutando estado interno de `Gameplay/` fuera de contratos).

## 5. Higiene de Rendimiento en Runtime
1. **Cero estado global oculto:** **PROHIBIDO** usar `_G` o `shared[...]`. Compartir estado únicamente mediante módulos `require` explícitos.
2. **Loops por frame limpios (`Heartbeat` / `RenderStepped` / `Stepped`):**
   - Prohibido llamar a `GetDescendants()`, `FindFirstChild(..., true)` o crear instancias masivas con `Instance.new()` dentro de callbacks de frame (usar pooling, caché o eventos).
   - Toda suscripción a eventos de `RunService` debe tener mecanismo explícito de desconexión (`:Disconnect()`, `Trove`, `Janitor` o `cleanup()`).
3. **Event-driven antes que polling:** evitar bucles `while task.wait(...)` cuando exista un evento de señal (`Changed`, `GetPropertyChangedSignal`, `AttributeChanged`, `CollectionService:GetInstanceAddedSignal`).