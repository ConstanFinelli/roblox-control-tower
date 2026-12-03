# Guía General y Blueprint: Creación de un Harness Multi-Agente de IA para Juegos de Roblox

**Versión:** 1.3 (Actualizada con `map-designer`, `blender-3d-artist` y pipeline 3D MCP `Blender` → Roblox)  
**Stack Objetivo:** Roblox Studio + Rojo 7.7+ + Luau (`--!strict`) + `roblox-dev-skill` + Servidores MCP `Roblox_Studio` y `Blender`  
**Compatibilidad de Entorno:** Google Antigravity (y adaptable a cualquier entorno de agentes con soporte de `.agents/` y subagentes)

---

## Índice

1. [Propósito de esta Guía](#1-propósito-de-esta-guía)
2. [Principios de Diseño del Harness para Roblox](#2-principios-de-diseño-del-harness-para-roblox)
3. [Arquitectura del Equipo de Agentes (3 Niveles)](#3-arquitectura-del-equipo-de-agentes-3-niveles)
4. [Cómo Garantizar el Uso Obligatorio de `roblox-dev-skill` (4 Capas)](#4-cómo-garantizar-el-uso-obligatorio-de-roblox-dev-skill-4-capas)
5. [Estructura Estándar de Archivos (Rojo + `.agents/`)](#5-estructura-estándar-de-archivos-rojo--agents)
6. [Trampas Comunes de Rojo y MCP (y cómo evitarlas)](#6-trampas-comunes-de-rojo-y-mcp-y-cómo-evitarlas)
7. [El Patrón de "Interfaces Congeladas" para Trabajo en Paralelo](#7-el-patrón-de-interfaces-congeladas-para-trabajo-en-paralelo)
8. [Flujo de Trabajo en 5 Fases y Puertas de Calidad Humanas](#8-flujo-de-trabajo-en-5-fases-y-puertas-de-calidad-humanas)
9. [Plantillas Reutilizables (Copy-Paste para un Nuevo Juego)](#9-plantillas-reutilizables-copy-paste-para-un-nuevo-juego)
10. [Checklist Paso a Paso para Inicializar un Proyecto Nuevo](#10-checklist-paso-a-paso-para-inicializar-un-proyecto-nuevo)
11. [Adaptación Específica Implementada en MUTA-RUN](#11-adaptación-específica-implementada-en-muta-run)
12. [Diseño Espacial de Mapas y Ecosistema 3D con MCP de Blender (v1.3)](#12-diseño-espacial-de-mapas-y-ecosistema-3d-con-mcp-de-blender-v13)

---

## 1. Propósito de esta Guía

Cuando se desarrolla un juego de Roblox asistido por IA, usar un único agente generalista suele fallar a medida que el proyecto crece:
- **Colisiones de código:** el agente modifica tipos compartidos y rompe scripts de cliente y servidor al mismo tiempo.
- **Inseguridad cliente-servidor:** sin una separación estricta de responsabilidades, es fácil que la lógica de economía o gameplay termine en `LocalScripts` o en `RemoteEvents` vulnerables a exploits.
- **Desincronización con Roblox Studio:** mezclar ediciones en archivos locales (Rojo) con ediciones directas en Studio (MCP `multi_edit`) sobrescribe trabajo.
- **Alucinaciones de API de Roblox:** si los agentes no consultan explícitamente `roblox-dev-skill`, usan APIs deprecadas (`wait()`, `spawn()`, `BodyVelocity`) o inventan propiedades.

Esta guía documenta una **arquitectura probada de Harness Multi-Agente** que convierte un Documento de Diseño de Juego (GDD) en un estudio de desarrollo coordinado por IA, con ejecución paralela segura, compilación verificable por Rojo y puertas de decisión humanas.

---

## 2. Principios de Diseño del Harness para Roblox

1. **Un solo dueño por archivo o directorio (Ámbitos Estrictos):**
   Ningún agente de programación puede editar archivos fuera de su carpeta asignada. Esto permite lanzar 3 subagentes en paralelo (`gameplay-dev`, `ui-dev`, `economy-dev`) con **cero conflictos de merge**.
2. **Contratos primero, código después (`/freeze`):**
   Antes de escribir lógica de negocio, el `tech-lead` congela en `src/ReplicatedStorage/` los tipos (`Types.luau`), eventos de red (`Remotes.luau`) y esquema de persistencia (`DataSchema.luau`).
3. **El Sistema de Archivos (`src/`) + Rojo es la única fuente de verdad:**
   El código nunca se edita directamente dentro de Roblox Studio. Todo vive en Git bajo `src/`, se valida con `rojo build` y se sincroniza hacia Studio con `rojo serve`.
4. **El Servidor es la única autoridad:**
   El cliente (`StarterPlayerScripts`, `StarterGui`) solo renderiza estado y emite intenciones de input. Toda mutación de monedas, inventario, daño, recompensas o compras ocurre en `ServerScriptService`.
5. **Supervisión humana en las puertas críticas (Human Gates):**
   La IA planifica, programa y audita, pero el humano aprueba: (a) el plan de iteración, (b) los contratos congelados, (c) la sensación de juego en el playtest de Studio y (d) la monetización/probabilidades.

---

## 3. Arquitectura del Equipo de Agentes (3 Niveles)

```mermaid
flowchart TD
    Human["👤 Humano (Product Owner)"] <-->|"Aprueba Gates"| Director["Nivel 1: director<br/>(Planificación, Backlog, Reportes)"]
    Director --> DesignLead["Nivel 2: design-lead<br/>(Specs, Balance, Monetización)"]
    Director --> TechLead["Nivel 2: tech-lead<br/>(Rojo, Contratos Congelados, Seguridad)"]
    DesignLead <-->|"Co-definen Types.luau"| TechLead
    TechLead -->|"Interfaces Congeladas (/freeze)"| MapDesigner["Nivel 3: map-designer<br/>(World/, Blockout, Sightlines & Asset Manifest)"]
    MapDesigner -->|"asset-manifest.md"| BlenderArtist["Nivel 3: blender-3d-artist<br/>(MCP Blender: Modular Kits, Props, Rigs & Renders UI)"]
    TechLead -->|"Interfaces Congeladas (/freeze)"| GameplayDev["Nivel 3: gameplay-dev<br/>(ServerScriptService/Gameplay)"]
    TechLead -->|"Interfaces Congeladas (/freeze)"| EconomyDev["Nivel 3: economy-dev<br/>(ServerScriptService/Economy)"]
    TechLead -->|"Interfaces Congeladas (/freeze)"| UiDev["Nivel 3: ui-dev<br/>(StarterPlayerScripts/UI)"]
    BlenderArtist -.->|"Attachments, Cosméticos & Íconos PNG"| GameplayDev & EconomyDev & UiDev
    MapDesigner & GameplayDev & UiDev -->|"Fase 3B: /mobile-audit"| MobileUiDev["Nivel 3: mobile-ui-dev<br/>(UIResponsiveMath + Pulido Touch)"]
    EconomyDev & MobileUiDev -->|"rojo build + Auditoría"| QA["Nivel 3: qa<br/>(Playtest MCP Studio + Seguridad)"]
    QA -->|"Checks Verdes (/commit)"| GitKeeper["Nivel 3: git-keeper<br/>(Control de Cambios y Commits Atómicos)"]
    GitKeeper -->|"Hashes + Informe"| Director
```

| Nivel | Agente | Modelo Recomendado | Ámbito de Escritura Permitido | Qué NO puede hacer |
|---|---|---|---|---|
| **1** | `director` | Alto razonamiento (`pro` / Opus) | `docs/plans/`, `docs/reports/`, `docs/backlog.md` | No escribe código Luau ni salta puertas humanas. |
| **2** | `design-lead` | Medio-Alto (`pro` / Sonnet) | `docs/specs/`, `docs/architecture/`, `src/ReplicatedStorage/Types.luau` | No implementa servicios ni controladores. |
| **2** | `tech-lead` | Medio-Alto (`pro` / Sonnet) | `default.project.json`, `src/ReplicatedStorage/`, `Bootstrap.*.luau`, `docs/architecture/` | No implementa features de especialistas durante la Fase 3. |
| **3** | `map-designer` | Medio-Alto (`pro` / Sonnet) | `docs/specs/map-layout.md`, `docs/specs/asset-manifest.md`, `src/ServerScriptService/World/`, `src/ReplicatedStorage/Modules/World/` | No modela en alta fidelidad sin blockout previo, no toca contratos congelados, UI ni `Economy/`. |
| **3** | `blender-3d-artist` | Código/3D (`inherit` / Sonnet) | `assets/blender/`, `assets/exports/`, `src/ReplicatedStorage/Assets/Catalog.luau`, `docs/architecture/asset-pipeline.md` (+ MCP `Blender`) | No edita lógica de servidor/UI ni exporta mallas sin aplicar transformaciones `(1,1,1)` o fuera de presupuesto de tris. |
| **3** | `gameplay-dev` | Código (`inherit` / Sonnet) | `src/ServerScriptService/Gameplay/`, `src/ReplicatedStorage/Modules/Gameplay/` | No toca contratos congelados, UI ni DataStores. |
| **3** | `ui-dev` | Rápido (`flash` / Haiku) | `src/StarterPlayerScripts/UI/`, `src/StarterGui/` | No escribe lógica autoritativa ni toca el servidor. |
| **3** | `mobile-ui-dev` | Rápido (`flash` / Haiku) | `UIResponsiveMath.luau`, `test_responsive.luau`, `docs/qa/mobile-ui-*.md` (+ pase secuencial Fase 3B en controladores UI) | No edita en paralelo a `ui-dev`/`gameplay-dev` ni toca lógica autoritativa del servidor. |
| **3** | `economy-dev` | Código (`inherit` / Sonnet) | `src/ServerScriptService/Economy/`, `src/ReplicatedStorage/Modules/Economy/` | No modifica contratos congelados ni otorga compras en cliente. |
| **3** | `qa` | Rápido (`flash` / Haiku) | `docs/qa/` | No corrige bugs directamente en `src/` ni usa `multi_edit` en Studio. |
| **3** | `git-keeper` | Rápido (`flash` / Haiku) | Solo operaciones Git no destructivas (`/commit`) | No edita código en `src/`, no hace `push` sin permiso ni usa `--force`/`reset --hard`. |

*(Si el juego requiere sistemas muy específicos de audio/VFX o construcción de mundos 3D, puedes añadir un 5.º especialista en el Nivel 3 como `vfx-audio-dev` con ámbito en `src/ReplicatedStorage/Assets/`).*

---

## 4. Cómo Garantizar el Uso Obligatorio de `roblox-dev-skill` (4 Capas)

Un problema frecuente al delegar en subagentes es que olviden activar la skill de Roblox. Para garantizar al 100% su cumplimiento, debes inyectarla en **4 capas simultáneas**:

### Capa 1: `AGENTS.md` en la raíz del repositorio (Siempre en contexto)
En plataformas como Antigravity, el archivo `AGENTS.md` en la raíz se inyecta automáticamente como una regla de sistema (`<RULE>`) en cada turno. Su primera línea debe obligar a usar `~/.gemini/config/skills/roblox-dev-skill/SKILL.md`.

### Capa 2: "Paso 0 Obligatorio" con rutas exactas en cada `.agents/agents/*.md`
Cuando se lanza un subagente con `invoke_subagent`, su contexto está aislado. Por eso, el archivo de definición de cada agente debe incluir un **Paso 0 Obligatorio** con las rutas exactas a los archivos `references/` de `roblox-dev-skill` que su rol necesita leer con `read_file`:

| Rol | Archivos de `~/.gemini/config/skills/roblox-dev-skill/references/` que DEBE leer en su Paso 0 |
|---|---|
| `design-lead` | `luau-fundamentals.md`, `monetization.md`, `ui-systems.md` |
| `tech-lead` | `project-structure.md`, `luau-fundamentals.md`, `networking.md`, `security-hardening.md`, `datastore-persistence.md` |
| `map-designer` | `performance-optimization.md`, `file-formats-and-assets.md`, `agent-safety.md` + `.agents/rules/level-design-and-3d.md` |
| `blender-3d-artist` | `file-formats-and-assets.md`, `performance-optimization.md` + `.agents/rules/level-design-and-3d.md` |
| `gameplay-dev` | `worked-examples.md`, `luau-fundamentals.md`, `networking.md`, `security-hardening.md` |
| `ui-dev` | `ui-systems.md`, `luau-fundamentals.md`, `performance-optimization.md` |
| `mobile-ui-dev` | `ui-systems.md`, `luau-fundamentals.md`, `performance-optimization.md` |
| `economy-dev` | `datastore-persistence.md`, `monetization.md`, `security-hardening.md` |
| `qa` | `agent-safety.md`, `mcp-integration.md`, `security-hardening.md` |

### Capa 3: Reglas locales en `.agents/rules/`
Crear `.agents/rules/luau-style.md` y `.agents/rules/security.md` que destilen las reglas no negociables de la skill (`--!strict`, `task.*`, `table.freeze`, validación de `RemoteEvent`, rate-limiting) y declaren a `roblox-dev-skill` como fuente de verdad ante cualquier duda.

### Capa 4: Verificación en los Skills de Fase (`/freeze`, `/build`, `/playtest`)
Las skills operativas en `.agents/skills/` auditan que ningún archivo `.luau` pase a QA sin `--!strict`, sin desconexión de eventos o sin validación en el servidor.

---

## 5. Estructura Estándar de Archivos (Rojo + `.agents/`)

```text
<NombreDelProyecto>/
├── AGENTS.md                        # Regla maestra auto-descubierta por el IDE/Agente
├── default.project.json             # Manifiesto de Rojo 7.7+
├── .gitignore                       # Ignora build/, *.rbxlx, sourcemap.json
├── .agents/
│   ├── config.yaml                  # Configuración declarativa del harness y KPIs
│   ├── agents/                      # Definiciones de roles y Paso 0 de cada subagente
│   │   ├── director.md
│   │   ├── design-lead.md
│   │   ├── tech-lead.md
│   │   ├── gameplay-dev.md
│   │   ├── ui-dev.md
│   │   ├── mobile-ui-dev.md
│   │   ├── economy-dev.md
│   │   ├── qa.md
│   │   └── git-keeper.md
│   ├── commands/                    # Contratos documentales de cada comando
│   │   ├── plan.md
│   │   ├── freeze.md
│   │   ├── mobile-audit.md
│   │   ├── build.md
│   │   ├── playtest.md
│   │   ├── commit.md
│   │   └── report.md
│   ├── skills/                      # Skills nativas ejecutables (/mutarun-plan, /freeze, etc.)
│   │   ├── mutarun-plan/SKILL.md
│   │   ├── game-plan/SKILL.md
│   │   ├── freeze/SKILL.md
│   │   ├── mobile-audit/SKILL.md
│   │   ├── build/SKILL.md
│   │   ├── playtest/SKILL.md
│   │   ├── commit/SKILL.md
│   │   └── report/SKILL.md
│   └── rules/
│       ├── luau-style.md
│       └── security.md
├── src/
│   ├── ReplicatedStorage/
│   │   ├── Types.luau               # 🔒 CONGELADO: Tipos exportados (--!strict)
│   │   ├── Remotes.luau             # 🔒 CONGELADO: Eventos remotos + rate-limiter
│   │   ├── DataSchema.luau          # 🔒 CONGELADO: Esquema PlayerData + migración
│   │   └── Modules/
│   │       ├── Gameplay/init.meta.json
│   │       └── Economy/init.meta.json
│   ├── ServerScriptService/
│   │   ├── Bootstrap.server.luau    # 🔒 CONGELADO: Cargador determinista de servicios
│   │   ├── Gameplay/init.meta.json  # Ámbito exclusivo de gameplay-dev
│   │   └── Economy/init.meta.json   # Ámbito exclusivo de economy-dev
│   ├── StarterPlayerScripts/
│   │   ├── Bootstrap.client.luau    # 🔒 CONGELADO: Cargador de controladores cliente
│   │   └── UI/init.meta.json        # Ámbito exclusivo de ui-dev
│   └── StarterGui/
│       └── init.meta.json           # Ámbito exclusivo de ui-dev
└── docs/
    ├── gdd.md                       # Documento de Diseño y Monetización del juego
    ├── backlog.md                   # Estado de épicas e iteraciones
    ├── architecture/interfaces.md   # Documentación de contratos congelados
    ├── specs/                       # Especificaciones técnicas de design-lead
    ├── plans/                       # Planes por iteración (iteration-1.md, ...)
    ├── qa/                          # Reportes de build y playtest
    └── reports/                     # Cierres de iteración
```

---

## 6. Trampas Comunes de Rojo y MCP (y cómo evitarlas)

Durante la puesta en marcha de proyectos con Rojo 7.7+ y el servidor MCP de Roblox Studio, existen **7 errores técnicos clásicos** que este harness previene por diseño:

### Trampa 1: Nombrar el script de arranque `Init.server.luau` o `Init.client.luau`
- **Qué ocurre:** En Rojo, cualquier archivo llamado `init.server.luau` (insensible a mayúsculas en macOS/Windows: `Init.server.luau`) convierte a su carpeta padre (`src/ServerScriptService`) en un `Script`. Como `default.project.json` ya define `$className: "ServerScriptService"`, `rojo build` falla con:
  `ClassName for Instance "ServerScriptService" was specified in both the project file and from the filesystem (as "Script")`.
- **Solución:** Nombra siempre los scripts de entrada `Bootstrap.server.luau` y `Bootstrap.client.luau`.

### Trampa 2: Colocar `StarterPlayerScripts` en la raíz del `DataModel` en `default.project.json`
- **Qué ocurre:** En el `DataModel` de Roblox, `StarterPlayerScripts` no es un servicio raíz, sino un hijo de `StarterPlayer`.
- **Solución:** Anídalo siempre dentro de `StarterPlayer` en `default.project.json`:
  ```json
  "StarterPlayer": {
    "$className": "StarterPlayer",
    "StarterPlayerScripts": {
      "$className": "StarterPlayerScripts",
      "$ignoreUnknownInstances": true,
      "$path": "src/StarterPlayerScripts"
    }
  }
  ```

### Trampa 3: Carpetas vacías que Rojo ignora
- **Qué ocurre:** Git no versiona carpetas vacías y Rojo puede omitir directorios sin scripts, provocando que `ServerScriptService:FindFirstChild("Gameplay")` devuelva `nil` en la primera compilación.
- **Solución:** Coloca un archivo `init.meta.json` con `{"ignoreUnknownInstances": true}` dentro de cada subcarpeta de ámbito (`Gameplay/`, `Economy/`, `UI/`, `StarterGui/`).

### Trampa 4: Conflicto entre Rojo y la herramienta MCP `multi_edit` en Studio
- **Qué ocurre:** Si un agente usa `multi_edit` del servidor MCP `Roblox_Studio` para editar un script dentro de Studio mientras Rojo gestiona el proyecto, el cambio no queda en Git o es sobrescrito por Rojo.
- **Solución:** Regla estricta en `AGENTS.md` y `qa.md`: **prohibido usar `multi_edit` de MCP**. El MCP de Studio se usa para **inspeccionar y probar** (`list_roblox_studios`, `get_studio_state`, `search_game_tree`, `start_stop_play`, `get_console_output`, `execute_luau`, `screen_capture`), mientras que toda edición de código se hace en `src/`.

### Trampa 5: `rojo build` sin `Baseplate` ni `SpawnLocation` en `Workspace` (personaje cae al vacío)
- **Qué ocurre:** Cuando se genera un archivo `.rbxlx` desde cero con `rojo build` y `default.project.json` no declara `Workspace.Baseplate` ni `Workspace.SpawnLocation`, el mundo 3D queda vacío. Al presionar *Play*, el avatar cae al vacío (`FallenPartsDestroyHeight`), muere y se reinicia en bucle impidiendo probar la UI.
- **Solución:** Incluir siempre `Baseplate` y `SpawnLocation` (`Anchored = true`) dentro de `Workspace` en `default.project.json` y un helper defensivo en `Bootstrap.server.luau`.

### Trampa 6: Submódulos en `Modules/Gameplay` con `Init`/`Start` en mayúscula y límite de `200` registros Luau
- **Qué ocurre:** `Bootstrap.client.luau` detecta y ejecuta automáticamente cualquier `ModuleScript` bajo `ReplicatedStorage.Modules.Gameplay` que exponga `Init` o `Start` en mayúscula. Además, si un controlador monolítico crece demasiado, el compilador de Luau arroja `Out of local registers (exceeded limit 200)`.
- **Solución:** Extraer submódulos de render o pooling (`SegmentPoolRenderer.luau`, `RunnerVisualsRenderer.luau`) exponiendo únicamente `init`/`cleanup` en minúscula (nunca `Init`/`Start`), para que sean inicializados de forma explícita por su controlador padre sin auto-arranque indebido.

### Trampa 7: `execute_luau` en MCP corre en identidad Plugin (VM separada del Cliente)
- **Qué ocurre:** Durante un playtest, `execute_luau` (`datamodel_type: "Client"`) se ejecuta con privilegio de Plugin y al llamar `require(...)` sobre un `ModuleScript` carga una copia independiente de la VM del `LocalScript` real, por lo que sus variables locales parecen vacías. Asimismo, acceder a `ReplicatedStorage.Remotes:WaitForChild("Events")` falla si la carpeta real creada por `Remotes.initServerRemotes()` es `MutaRunRemotes`.
- **Solución:** Exponer la telemetría observable en **atributos** sobre instancias compartidas (`Workspace.MutaRunTreadmill` y `Players.LocalPlayer`), e invocar siempre los remotes mediante `require(ReplicatedStorage:WaitForChild("Remotes", 5))` con `Remotes.getEvent(...)` y `Remotes.getFunction(...)`.

---

## 7. El Patrón de "Interfaces Congeladas" para Trabajo en Paralelo

Para que `gameplay-dev`, `ui-dev` y `economy-dev` trabajen al mismo tiempo sin pisarse ni inventar nombres de eventos distintos, la **Fase 2 (`/freeze`)** congela tres archivos en `src/ReplicatedStorage/`:

1. **`Types.luau`**:
   - Define con `export type` todas las estructuras de datos que cruzan entre módulos o por la red.
   - Permite que el analizador estático (`--!strict`) detecte errores antes de abrir Studio.
2. **`Remotes.luau`**:
   - Contiene una tabla congelada `Remotes.Names` con los nombres canónicos de todos los `RemoteEvent` y `RemoteFunction`.
   - Expone `Remotes.getEvent(name)` y `Remotes.getFunction(name)` (el servidor los crea al arrancar con `Remotes.initServerRemotes()`; el cliente los espera con `WaitForChild`).
   - Incluye `Remotes.checkRateLimit(player, remoteName)` para que todo servicio del servidor aplique anti-exploit en una sola línea.
3. **`DataSchema.luau`**:
   - Define `SCHEMA_VERSION`, `DEFAULT_PLAYER_DATA` (con `table.freeze`), `createDefaultData()` (clonación profunda) y `reconcileAndMigrate(rawData)`.

---

## 8. Flujo de Trabajo en 5 Fases y Puertas de Calidad Humanas

| Fase | Comando / Skill | Quién actúa | Qué produce | Puerta Humana (Gate) |
|---|---|---|---|---|
| **1. Planificación** | `/<juego>-plan` | `director` + `design-lead` | `docs/specs/*.md` y `docs/plans/iteration-{n}.md` | **Gate 1 (`planning`)**: El humano aprueba el alcance y criterios de aceptación. |
| **2. Congelación** | `/freeze` | `tech-lead` | `Types.luau`, `Remotes.luau`, `DataSchema.luau`, `docs/architecture/interfaces.md` | **Gate 2 (`interface-freeze`)**: El humano revisa los contratos; quedan bloqueados para Nivel 3. |
| **3. Ejecución Paralela (3A + 3B)** | Subagentes (`invoke_subagent`) + `/mobile-audit` | `economy-dev`, `gameplay-dev`, `ui-dev` → `mobile-ui-dev` | Módulos `.luau` en carpetas aisladas + pase de ergonomía táctil/móvil (`docs/qa/mobile-ui-audit.md`). | Cada especialista verifica su ámbito; `mobile-ui-dev` actúa secuencialmente en 3B sin conflictos de merge. |
| **4. Build, QA y Commit** | `/build`, `/playtest` y `/commit` | `tech-lead` + `qa` → `git-keeper` | `build/<Juego>.rbxlx`, `docs/qa/build-report.md`, `docs/qa/playtest-{n}.md` + commits atómicos verificados. | **Gate 3 (`integration`)**: Validación en Roblox Studio (vía MCP o manual) antes de cerrar commits. |
| **5. Cierre** | `/report` | `director` | `docs/reports/iteration-{n}.md` y `docs/backlog.md` actualizado | **Gate 4 (`monetization`/feeling)**: Ajustes de ritmo, economía y precios antes de la siguiente iteración. |

> **Nota sobre comandos en Antigravity:** Como `/plan` es un comando reservado nativo en Antigravity, nombra la skill de planificación con el prefijo del proyecto (ej. `/ecoforge-plan` o `/game-plan`), manteniendo `/freeze`, `/build`, `/playtest` y `/report`.

---

## 9. Plantillas Reutilizables (Copy-Paste para un Nuevo Juego)

### 9.1 Plantilla de `default.project.json`

```json
{
  "name": "NombreDeTuJuego",
  "tree": {
    "$className": "DataModel",
    "ReplicatedStorage": {
      "$className": "ReplicatedStorage",
      "$ignoreUnknownInstances": true,
      "$path": "src/ReplicatedStorage"
    },
    "ServerScriptService": {
      "$className": "ServerScriptService",
      "$ignoreUnknownInstances": true,
      "$path": "src/ServerScriptService"
    },
    "StarterPlayer": {
      "$className": "StarterPlayer",
      "StarterPlayerScripts": {
        "$className": "StarterPlayerScripts",
        "$ignoreUnknownInstances": true,
        "$path": "src/StarterPlayerScripts"
      }
    },
    "StarterGui": {
      "$className": "StarterGui",
      "$ignoreUnknownInstances": true,
      "$path": "src/StarterGui"
    }
  }
}
```

### 9.2 Plantilla de Cargador del Servidor (`src/ServerScriptService/Bootstrap.server.luau`)

```luau
--!strict
-- Bootstrap.server.luau
-- Inicializa Remotes primero, luego servicios de Economy y finalmente Gameplay.

local ReplicatedStorage = game:GetService("ReplicatedStorage")
local ServerScriptService = game:GetService("ServerScriptService")

local Remotes = require(ReplicatedStorage:WaitForChild("Remotes"))

type ServiceModule = {
	Init: (() -> ())?,
	Start: (() -> ())?,
}

local function loadServicesFromFolder(folder: Instance?): { ServiceModule }
	local loaded: { ServiceModule } = {}
	if not folder then
		return loaded
	end
	for _, child in folder:GetChildren() do
		if child:IsA("ModuleScript") then
			local ok, result = pcall(require, child)
			if ok and type(result) == "table" then
				table.insert(loaded, result :: ServiceModule)
			else
				warn("[Server Bootstrap] Error cargando módulo:", child:GetFullName(), result)
			end
		end
	end
	return loaded
end

Remotes.initServerRemotes()

local allServices: { ServiceModule } = {}
for _, s in loadServicesFromFolder(ServerScriptService:FindFirstChild("Economy")) do
	table.insert(allServices, s)
end
for _, s in loadServicesFromFolder(ServerScriptService:FindFirstChild("Gameplay")) do
	table.insert(allServices, s)
end

for _, service in allServices do
	if type(service.Init) == "function" then
		local ok, err = pcall(service.Init)
		if not ok then
			warn("[Server Bootstrap] Fallo en Init():", err)
		end
	end
end

for _, service in allServices do
	if type(service.Start) == "function" then
		task.spawn(service.Start)
	end
end
```

### 9.3 Plantilla de Validación Segura de un Remote en Servidor (`gameplay-dev` / `economy-dev`)

```luau
--!strict
local ReplicatedStorage = game:GetService("ReplicatedStorage")
local Remotes = require(ReplicatedStorage.Remotes)

local actionEvent = Remotes.getEvent("NombreDelEvento")

actionEvent.OnServerEvent:Connect(function(player: Player, rawSlotIndex: unknown)
	-- 1. Rate Limit obligatorio
	if not Remotes.checkRateLimit(player, "NombreDelEvento") then
		return
	end

	-- 2. Validación de tipo estricto
	if typeof(rawSlotIndex) ~= "number" then
		return
	end

	-- 3. Validación contra NaN, infinito y rango permitido
	if rawSlotIndex ~= rawSlotIndex or rawSlotIndex < 1 or rawSlotIndex > 10 or rawSlotIndex % 1 ~= 0 then
		return
	end

	-- 4. Validación de estado/propiedad en el servidor y ejecución autoritativa
	-- ...
end)
```

---

## 10. Checklist Paso a Paso para Inicializar un Proyecto Nuevo

Cuando quieras arrancar un nuevo juego de Roblox con este mismo sistema:

1. **Preparar el documento de visión (`docs/gdd.md` o `docs/idea_negocio.md`)**:
   - Define el micro-bucle (2–5s), el meta-bucle (5–10m), el bucle social (10–30m) y la escalera de monetización (Entry, Standard, Premium, Elite).
2. **Verificar herramientas instaladas**:
   - Ejecutar `rojo --version` (7.7+) y verificar que `~/.gemini/config/skills/roblox-dev-skill/SKILL.md` exista en el entorno.
3. **Crear la estructura del Harness (`.agents/` y `AGENTS.md`)**:
   - Copiar `.agents/agents/`, `.agents/commands/`, `.agents/skills/`, `.agents/rules/` y `.agents/config.yaml`, ajustando el nombre del proyecto.
   - Colocar `AGENTS.md` en la raíz del proyecto para activar las reglas globales desde el minuto cero.
4. **Inicializar la arquitectura Rojo (`default.project.json` y `src/`)**:
   - Crear `Bootstrap.server.luau`, `Bootstrap.client.luau`, `Types.luau`, `Remotes.luau`, `DataSchema.luau` y los `init.meta.json` de cada subcarpeta.
   - Ejecutar `rojo build default.project.json -o build/<Juego>.rbxlx` para confirmar que la base compila con código `0`.
5. **Ejecutar la Iteración 1**:
   - Invocar la Fase 1 (`/ecoforge-plan` o `/game-plan`) para que `director` y `design-lead` generen `docs/plans/iteration-1.md`.
   - Aprobar el plan y continuar con `/freeze` → Ejecución Paralela → `/build` → `/playtest` → `/report`.

---

## 11. Adaptación Específica Implementada en MUTA-RUN

En **MUTA-RUN**, el harness está instanciado en [`.agents/`](../.agents/) y [`AGENTS.md`](../AGENTS.md) sobre un árbol **Rojo 7.7+** (`21/21` scripts `--!strict`) optimizado para un *Endless Runner* de 3 carriles con arquitectura **Treadmill World**:

1. **Contratos Congelados (`/freeze`):**
   - `Types.luau` → [`src/ReplicatedStorage/Types.luau`](../src/ReplicatedStorage/Types.luau) (`export type` compartidos incluyendo `ObstacleSpec`, `SegmentPoolTelemetry`, `RunnerAnimState`, `RunnerVisualTelemetry` y `RunnerControllerContract`).
   - `Remotes.luau` → [`src/ReplicatedStorage/Remotes.luau`](../src/ReplicatedStorage/Remotes.luau) (`20` `RemoteEvent` + `3` `RemoteFunction` bajo `ReplicatedStorage/MutaRunRemotes`, con `Remotes.checkRateLimit` e `isFiniteNumber`/`isFiniteInRange`).
   - `DataSchema.luau` → [`src/ReplicatedStorage/DataSchema.luau`](../src/ReplicatedStorage/DataSchema.luau) (`SCHEMA_VERSION = 1`, `DEFAULT_PLAYER_DATA` sellado con `table.freeze` y `reconcileAndMigrate`).
   - Cargadores Deterministas → [`src/ServerScriptService/Bootstrap.server.luau`](../src/ServerScriptService/Bootstrap.server.luau) y [`src/StarterPlayerScripts/Bootstrap.client.luau`](../src/StarterPlayerScripts/Bootstrap.client.luau).

2. **Arquitectura Treadmill World y Submódulos Visuales (`0` asignaciones en `RenderStepped`):**
   - El corredor permanece anclado cerca de `(0, 0, 0)` mientras el pool de pista se recicla en el eje `Z` a `60 FPS`.
   - Los submódulos [`SegmentPoolRenderer.luau`](../src/ReplicatedStorage/Modules/Gameplay/SegmentPoolRenderer.luau) (`GU_Coin`, `GU_Fence`, `CoreRing_*`, `ObstacleAccent_*`) y [`RunnerVisualsRenderer.luau`](../src/ReplicatedStorage/Modules/Gameplay/RunnerVisualsRenderer.luau) (skins `MutantExpressionPass`, animación procedural y VFX) pre-asignan todas sus piezas en `init()` y exponen solo `init`/`cleanup` en minúscula.

3. **Skills Ejecutables del Proyecto (`.agents/skills/`):**
   - [`/mutarun-plan`](../.agents/skills/mutarun-plan/SKILL.md) y [`/game-plan`](../.agents/skills/game-plan/SKILL.md): Fase 1 (Planificación con `director` + `design-lead` hasta **Gate 1**).
   - [`/freeze`](../.agents/skills/freeze/SKILL.md): Fase 2 (Congelación de interfaces con `tech-lead` hasta **Gate 2**).
   - [`/mobile-audit`](../.agents/skills/mobile-audit/SKILL.md): Fase 3B secuencial (Auditoría de ergonomía táctil, *safe areas* y rendimiento UI móvil con `mobile-ui-dev` → `docs/qa/mobile-ui-audit.md`).
   - [`/build`](../.agents/skills/build/SKILL.md): Fase 3/4 (`stylua --check src`, `rojo sourcemap`, `luau-lsp analyze`, escaneo de APIs deprecadas/`RenderStepped` y `rojo build default.project.json -o build/MutaRun.rbxlx` → [`docs/qa/build-report.md`](qa/build-report.md)).
   - [`/playtest`](../.agents/skills/playtest/SKILL.md): Fase 4 (Playtest en vivo en Roblox Studio vía MCP `Roblox_Studio` sin `multi_edit`, validando `60 FPS`, controles, `WeeklySeed`, anti-cheat y captura `screen_capture` hasta **Gate 3**).
   - [`/commit`](../.agents/skills/commit/SKILL.md): Fase 4B / cierre (Commits atómicos locales con `git-keeper` en Conventional Commits, sin `git push`).
   - [`/report`](../.agents/skills/report/SKILL.md): Fase 5 (Cierre de iteración en `docs/reports/` y actualización de [`docs/backlog.md`](backlog.md) hasta **Gate 4**).

---

## 12. Diseño Espacial de Mapas y Ecosistema 3D con MCP de Blender (v1.3)

A partir de **Harness v1.3**, el estudio incorpora una cadena completa de **Level Design + Producción 3D asistida por IA** gobernada por [`.agents/rules/level-design-and-3d.md`](../harness-core/.agents/rules/level-design-and-3d.md), evitando los dos errores más caros en juegos 3D de Roblox: *mapas desproporcionados/vacíos* y *modelos importados que destruyen los FPS en móviles*.

### 12.1 Principios Espaciales de `map-designer` (`/map-design`)

1. **Métricas Humanas y de Cámara en Studs (`1 stud = 0.28 m` / `1 m ≈ 3.571 studs`):**
   - Avatar R15 estándar: `~5.5 – 6.0 studs` de alto.
   - Puertas y arcos: mínimo `6×9 studs` (`8×11 studs` recomendado en zonas multijugador para que la cámara en 3.ª persona no rebote contra el marco).
   - Pasillos interiores: `8 studs` (individual) a `14–20 studs` (tráfico multijugador), con techos `≥ 14–18 studs`.
   - Saltos sin potenciadores: desnivel vertical seguro `≤ 6 studs` y distancia horizontal `10–12 studs`.
2. **Tiempos de Recorrido y Zonificación (`WalkSpeed = 16 studs/s`):**
   - Desde `SpawnLocation`, la acción principal (portal/cola/pista) se ubica a **`3–6 segundos`** (`48–96 studs`) al frente; tiendas, gacha y leaderboards a **`5–10 segundos`** en un abanico visual limpio de `90°`.
   - Al menos **`60%–70%` de suelo despejado** en áreas de circulación/combate, agrupando decoración densa en islas perimetrales (`CanCollide = false`).
3. **Sightlines, Landmarks ("Weenies") y Streaming:**
   - Todo mapa define **1–3 hitos verticales** visibles desde el spawn como brújula natural, y corta líneas de visión rectas cada **`150–250 studs`** (curvas, desniveles, arcos) para reducir draw calls simultáneos y favorecer `Workspace.StreamingEnabled`.
4. **Greyboxing Semántico + Manifiesto Modular (`Kit-First`):**
   - Antes de pedir arte final, `map-designer` valida el volumen con primitivas coloreadas semánticamente y redacta `docs/specs/asset-manifest.md` descomponiendo el mundo en piezas modulares encastrables en grilla de **`4 / 8 / 16 studs`**.

### 12.2 Cómo `blender-3d-artist` (MCP de Blender) Potencia a Todo el Estudio (`/asset-pipeline`)

El servidor **MCP de Blender** no solo sirve para hacer edificios del mapa; actúa como una fábrica transversal de assets para **4 subagentes distintos** manteniendo cero conflictos de archivos gracias a `src/ReplicatedStorage/Assets/Catalog.luau`:

| Subagente Cliente | Qué le entrega `blender-3d-artist` desde Blender MCP | Impacto Técnico y de Producto |
| :--- | :--- | :--- |
| **`map-designer`** | Kits modulares (`Walls`, `Floors`, `Ramps`, `Trim` en grilla `4/8/16 studs`), *Hero Landmarks*, rocas y follaje low-poly (`CollisionFidelity = Box/Hull`). | Mapas cohesivos sin huecos (*seams*), reutilización de mallas (*instancing*) y `60 FPS` estables. |
| **`gameplay-dev`** | Armas, vehículos, enemigos, trampas e interactuables con *Empties/Attachments* canónicos (`GripAttachment`, `MuzzlePoint`, `HitboxCenter`, `PromptOrigin`). | Cero offsets mágicos hardcodeados en Luau; rayos, efectos y agarres calzan al milímetro en el primer build. |
| **`economy-dev`** | Mascotas coleccionables, huevos/cápsulas gacha, auras rígidas, mochilas/espadas VIP y pedestales de *Starter Pack* / Game Passes. | Aumenta drásticamente el deseo visual y la conversión de monetización sin depender de assets genéricos del Toolbox. |
| **`ui-dev` / `mobile-ui-dev`** | Renders `.png` `512×512` con fondo transparente e iluminación de estudio (Cycles/Eevee) + variantes LOD `< 1,000 tris` para `ViewportFrame`. | Reemplaza decenas de `ViewportFrame` costosos en inventarios/tiendas móviles por íconos 2D nítidos con costo de GPU casi nulo. |

### 12.3 Integración Exacta con `antigravity-blender-mcp` v3 (12 Tools)

El agente `blender-3d-artist` está calibrado específicamente sobre las herramientas de **`antigravity-blender-mcp` v3** (`ws://127.0.0.1:9876`, Blender 4.2 – 5.0+):

1. **Coordenadas sin errores (Z-up en Blender → Y-up en Roblox):** En Blender (`execute_bpy`, `transform_objects`, `inspect_object`) se modela siempre en **Z-up** y **metros** (`1 stud = 0.28 m` → módulos de `1.12 m / 2.24 m / 4.48 m`) descansando sobre `Z = 0` (`L.snap_to_ground`). Al llamar `import_export_asset(action="EXPORT", format="FBX"|"GLB", object_names=[...])`, el exportador convierte automáticamente `Z-up` al `Y-up` de Roblox (prohibido rotar 90° manualmente antes de exportar).
2. **Loop Multimodal `QUAD_VIEW` + `BVHTree`:** Todo asset pasa por `transform_objects(apply_transforms=true)`, auditoría espacial `inspect_object(check_overlaps=true)` (`has_unapplied_scale == false`, `is_floating == false`, colisiones `BVHTree`), decimate controlado `modify_geometry(operation="DECIMATE")` y verificación visual 2×2 en un turno con `capture_viewport(mode="WORKBENCH", angle="QUAD_VIEW")`.
3. **Textura Embebida en `.glb` → `SurfaceAppearance` Automático y Sub-mallas Teñibles:**
   - Con `polyhaven_asset` + `bake_maps(bake_types=["DIFFUSE", "NORMAL", "ROUGHNESS", "METALLIC"], auto_uv=true)` se hornean los 4 canales PBR y **se reconectan obligatoriamente al material con `manage_material(..., maps={...})`** antes de exportar en **`format="GLB"`**. Así las texturas viajan empaquetadas dentro del `.glb` y Roblox Studio crea automáticamente el `SurfaceAppearance` con los colores exactos al importar.
   - Las piezas que cambian de color en runtime según el club/equipo/skin del jugador (butacas, banderines, etc.) se mantienen como **`MeshPart` separados en blanco neutro `(1, 1, 1)`** sin textura fija y registrados en `Catalog.luau` (`TintableParts`) para teñirlos desde código con `PaletteRole` / `ClubPaletteRole`.
   - Para UI móvil, `setup_lighting_hdri(preset="THREE_POINT")` + `capture_viewport(mode="EEVEE", output_path=...)` con `film_transparent = True` genera íconos `.png` `512×512`.
4. **Física y LODs en Roblox:** Prohibido `PreciseConvexDecomposition` en decoración; usar `Box`/`Hull` o colisionadores invisibles simples, y recordar que `MeshPart.RenderFidelity` es `PluginSecurity` (se configura al importar/Studio, nunca desde scripts de runtime).


