# Reglas de Estilo Luau (Harness v1.2 — Capa 3)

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
