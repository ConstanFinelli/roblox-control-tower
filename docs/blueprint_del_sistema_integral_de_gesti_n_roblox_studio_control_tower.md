# Blueprint del Proyecto: Roblox Studio Control Tower (Dev Hub Multi-Juego)

**Versión del Documento:** 1.0 (Kickoff)  
**Norma Base Compatible:** Harness Multi-Agente de Roblox v1.1+ (`guia_harness_roblox.md`)  
**Enfoque Principal:** Automatización del ciclo de desarrollo, seguimiento centralizado multi-juego, gobierno del harness y puente a CI/CD + Roblox Open Cloud.

---

## Índice

1. [Visión y Objetivos del Sistema](#1-visión-y-objetivos-del-sistema)
2. [Alineación con el Harness Multi-Agente (v1.1)](#2-alineación-con-el-harness-multi-agente-v11)
3. [Arquitectura General: Local-First + Puente a la Nube](#3-arquitectura-general-local-first--puente-a-la-nube)
4. [Extensión Recomendada de la Norma (Harness v1.2)](#4-extensión-recomendada-de-la-norma-harness-v12)
5. [Módulos Funcionales del Sistema](#5-módulos-funcionales-del-sistema)
6. [Estandarización de CI/CD y Despliegue a Roblox Open Cloud](#6-estandarización-de-cicd-y-despliegue-a-roblox-open-cloud)
7. [Stack Tecnológico y Modelo de Datos](#7-stack-tecnológico-y-modelo-de-datos)
8. [Seguridad, Restricciones Técnicas y Guardrails](#8-seguridad-restricciones-técnicas-y-guardrails)
9. [Hoja de Ruta de Implementación (Fases)](#9-hoja-de-ruta-de-implementación-fases)
10. [Checklist de Arranque (Día 1)](#10-checklist-de-arranque-día-1)

---

## 1. Visión y Objetivos del Sistema

Al operar varios juegos de Roblox en paralelo asistidos por un equipo de agentes de IA, el cuello de botella deja de ser la escritura de código Luau y pasa a ser la **coordinación operativa**: saber en qué fase está cada proyecto, qué puertas humanas están esperando aprobación, qué repositorios quedaron desactualizados respecto al harness y qué versión corre en *Staging* frente a *Producción*.

El **Roblox Studio Control Tower** nace para resolver cuatro objetivos concretos sin duplicar carga administrativa:

1. **Seguimiento automático (Zero Manual Entry):** Leer directamente el estado de cada repositorio (`.agents/`, `docs/`, `src/` y `git`) para reconstruir el progreso de todos los juegos en una sola cabina de control.
2. **Gestión centralizada de Puertas Humanas (*Gate Inbox*):** Unificar las aprobaciones críticas (`planning`, `interface-freeze`, `integration`, `monetization` y autorización de `git push`) en una bandeja única.
3. **Gobierno y replicación del Harness:** Mantener sincronizados los agentes, reglas y skills entre todos los proyectos y crear juegos nuevos en segundos evitando las trampas clásicas de Rojo y MCP.
4. **Automatización del ciclo de releases y futura telemetría:** Conectar el cierre de cada iteración local con pipelines reutilizables de GitHub Actions, publicación en Roblox Open Cloud y, en una etapa posterior, analíticas y Live-Ops consolidados.

---

## 2. Alineación con el Harness Multi-Agente (v1.1)

El sistema no impone una metodología nueva; **capitaliza la estructura uniforme** que ya existe en todos los juegos bajo `guia_harness_roblox.md`:

| Artefacto en cada repositorio | Información que extrae el Control Tower |
| :--- | :--- |
| `.agents/config.yaml` | Identidad del juego, versión del harness, configuración de KPIs y mapeo de `UniverseId`/`PlaceIds`. |
| `.agents/state.json` *(nuevo en v1.2)* | Estado estructurado de la iteración actual, fase activa, gate bloqueante y último resultado de checks. |
| `docs/backlog.md` y `docs/plans/iteration-{n}.md` | Progreso de épicas, alcance de la iteración activa y entregable de **Gate 1 (`planning`)**. |
| `src/ReplicatedStorage/{Types,Remotes,DataSchema}.luau` + `docs/architecture/interfaces.md` | Estado de contratos congelados (**Gate 2: `interface-freeze`**), `SCHEMA_VERSION` y conteo de remotes. |
| `docs/qa/build-report.md` y `docs/qa/mobile-ui-audit.md` | Semáforo de Fase 3B/4 (`stylua`, `luau-lsp`, cobertura `--!strict`, auditoría móvil y `rojo build`). |
| `docs/qa/playtest-{n}.md` + capturas | Evidencia de `/playtest` vía MCP (`Roblox_Studio`) y `screen_capture` para **Gate 3 (`integration`)**. |
| Estado de Git local (`git-keeper`) + `docs/reports/iteration-{n}.md` | Commits atómicos en Conventional Commits pendientes de `push` y cierre de iteración (**Gate 4**). |

---

## 3. Arquitectura General: Local-First + Puente a la Nube

Dos reglas del harness definen la arquitectura:
- `git-keeper` ejecuta commits atómicos **solo en local** (sin `git push` automático).
- `/playtest` se ejecuta contra **Roblox Studio local** mediante el servidor MCP (prohibido `multi_edit`).

Por este motivo, un panel 100% en la nube quedaría ciego durante todo el desarrollo activo. La arquitectura elegida es **híbrida (Local-First + Cloud Bridge)**:

```mermaid
flowchart LR
    subgraph Local["Entorno Local (Estación de Desarrollo)"]
        Repos["Repositorios de Juegos<br/>(.agents/, src/, docs/, .git)"]
        Core["roblox-harness-core<br/>(Plantilla Maestra)"]
        Daemon["Hub Backend & File Watcher<br/>(Go o Python + SQLite/Postgres)"]
        UI["Control Tower Web UI<br/>(React + TypeScript en localhost)"]

        Repos <-->|"Watcher + Lectura/Scaffolding"| Daemon
        Core -->|"Template Sync / Diff"| Daemon
        Daemon <-->|"REST API + WebSockets"| UI
    end

    subgraph Cloud["Puente a la Nube (Al promover / Cron)"]
        GHA["GitHub Actions<br/>(Workflows Reutilizables)"]
        OpenCloud["Roblox Open Cloud<br/>(Assets, Analytics, Live-Ops)"]

        Daemon -->|"git push / workflow_dispatch<br/>(Solo tras aprobación humana)"| GHA
        GHA -->|"rojo build + deploy Staging/Prod"| OpenCloud
        OpenCloud -->|"Polling de métricas y revisionId"| Daemon
    end
```

---

## 4. Extensión Recomendada de la Norma (Harness v1.2)

Para que el Control Tower sea robusto y no dependa de parsear texto libre en Markdown con expresiones regulares, se proponen **dos incorporaciones mínimas** a tu estándar actual.

### 4.1 Archivo de Estado Estructurado (`.agents/state.json`)

Cada skill ejecutable (`/game-plan`, `/freeze`, `/mobile-audit`, `/build`, `/playtest`, `/commit`, `/report`) actualizará este archivo al finalizar su ejecución.

```json
{
  "project_id": "muta-run",
  "project_name": "MUTA-RUN",
  "harness_version": "1.2",
  "iteration": 2,
  "phase": "4-qa",
  "phase_label": "Build, Playtest & QA",
  "pending_gate": "integration",
  "contracts_frozen": true,
  "schema_version": 1,
  "roblox": {
    "universe_id": "0000000000",
    "staging_place_id": "1111111111",
    "prod_place_id": "2222222222"
  },
  "checks": {
    "strict_scripts": "21/21",
    "stylua": "pass",
    "luau_lsp": "pass",
    "deprecated_api_scan": "pass",
    "rojo_build": "pass",
    "mobile_audit": "pass",
    "playtest_mcp": "pass"
  },
  "artifacts": {
    "plan": "docs/plans/iteration-2.md",
    "interfaces": "docs/architecture/interfaces.md",
    "build_report": "docs/qa/build-report.md",
    "mobile_audit": "docs/qa/mobile-ui-audit.md",
    "playtest_report": "docs/qa/playtest-2.md",
    "iteration_report": null
  },
  "updated_at": "2026-11-26T20:45:00Z",
  "updated_by_skill": "/playtest"
}
```

**Valores canónicos sugeridos:**
- `phase`: `"1-planning" | "2-freeze" | "3a-execution" | "3b-mobile-audit" | "4-qa" | "4b-commit" | "5-report" | "idle"`
- `pending_gate`: `"planning" | "interface-freeze" | "integration" | "monetization" | "push-approval" | null`
- Estados de `checks`: `"pass" | "fail" | "pending" | "skipped"`

### 4.2 Repositorio Maestro del Harness (`roblox-harness-core`)

Separar los archivos **compartidos** (sincronizables automáticamente) de los **específicos de cada juego** (protegidos contra sobrescritura):

- **Sincronizables desde `roblox-harness-core`:**
  - `.agents/agents/*.md`
  - `.agents/commands/*.md`
  - `.agents/skills/*/SKILL.md` (excepto la skill de planificación con prefijo propio si existiera, aunque se recomienda estandarizar `/game-plan`)
  - `.agents/rules/*.md`
  - `AGENTS.md` (generado desde plantilla con variables del juego)
- **Protegidos (nunca sobrescritos por sync):**
  - `.agents/config.yaml` y `.agents/state.json`
  - `default.project.json`
  - `src/**` y `docs/**`

---

## 5. Módulos Funcionales del Sistema

### Módulo 1: Dashboard Multi-Juego (Control Tower)
Vista panorámica de toda la cartera de juegos con tarjetas de salud en tiempo real:
- Nombre del juego, versión del harness instalada (con alerta visual si está desactualizada frente a `roblox-harness-core`).
- Iteración actual y barra visual de las 5 fases (`Plan` → `Freeze` → `Exec/Mobile` → `QA/Commit` → `Report`).
- Semáforo técnico (`--!strict`, `stylua`, `luau-lsp`, `mobile-audit`, `rojo build`, `playtest`).
- Estado de Git local (rama actual, archivos sin commitear, cantidad de commits de `git-keeper` pendientes de `git push`).
- *Drift* de entornos: versión en Staging vs. Producción (`v0.14.2` vs. `v0.13.0`) y commits de diferencia.

### Módulo 2: Bandeja de Puertas Humanas (*Gate Inbox*)
Cola unificada de acciones que requieren decisión del Product Owner para desbloquear iteraciones:
- **Gate 1 (`planning`):** Vista previa de `docs/plans/iteration-{n}.md` y `docs/specs/`.
- **Gate 2 (`interface-freeze`):** Visor de `docs/architecture/interfaces.md` y diff de `Types.luau`, `Remotes.luau` y `DataSchema.luau`.
- **Gate 3 (`integration`):** Resumen consolidado de `build-report.md`, `mobile-ui-audit.md`, `playtest-{n}.md` y galería de imágenes `screen_capture` tomadas en Studio.
- **Gate 4 (`monetization` / cierre):** Revisión de `docs/reports/iteration-{n}.md` y actualización de `docs/backlog.md`.
- **Autorización de Release:** Botón explícito para ejecutar `git push` (respetando la regla de no-push automático de `git-keeper`) y promover el build a Staging o Producción.

### Módulo 3: Gobierno del Harness y Scaffolder de Juegos
- **Template Sync:** Compara el hash/versión de `.agents/` de cada juego contra `roblox-harness-core`, muestra un diff claro y aplica la actualización creando una rama o commit limpio.
- **New Game Scaffolder:** Automatiza en un solo flujo el checklist de inicialización de `guia_harness_roblox.md`, previniendo por construcción las 7 trampas conocidas:
  - Genera `default.project.json` con `StarterPlayer.StarterPlayerScripts` correctamente anidado y con `Workspace.Baseplate` + `Workspace.SpawnLocation` (`Anchored = true`).
  - Crea `Bootstrap.server.luau` y `Bootstrap.client.luau` (evitando el conflicto de `Init.*`).
  - Genera `init.meta.json` (`{"ignoreUnknownInstances": true}`) en `Gameplay/`, `Economy/`, `UI/` y `StarterGui/`.
  - Crea `rokit.toml`, `AGENTS.md`, `.agents/config.yaml`, `.agents/state.json` y el esqueleto de `Types.luau`, `Remotes.luau` y `DataSchema.luau`.
  - Ejecuta `rojo build` de verificación inicial y registra el proyecto automáticamente en el Hub.

### Módulo 4: Explorador de Contexto y Documentación Viva
Permite consultar `docs/gdd.md`, `docs/backlog.md`, `docs/architecture/interfaces.md` e historial de reportes de cualquier juego desde una sola interfaz web sin tener que cambiar de workspace en el IDE.

### Módulo 5: Analíticas y Live-Ops Multi-Juego *(Fase Posterior)*
- **Analíticas consolidadas:** Cron job en backend que consulta la **Open Cloud Analytics Query API**, maneja el *polling* asincrónico de respuestas `202 Accepted` y guarda snapshots diarios en base de datos (DAU, retención D1/D7, ingresos, desgloses).
- **Telemetría de gameplay (opcional):** Endpoint receptor de eventos agrupados por lotes (*batching* cada 30–60s desde `HttpService` en los servidores de juego).
- **Consola Live-Ops:** Broadcast global vía **MessagingService API**, inspección/edición segura de **DataStores v2**, gestión de eventos/experimentos (A/B de miniaturas) y moderación vía **User Restrictions API**.

---

## 6. Estandarización de CI/CD y Despliegue a Roblox Open Cloud

Para garantizar que lo validado en local se comporte igual en la nube, cada repositorio compartirá un `rokit.toml` y llamará a un **Workflow Reutilizable** alojado en un repositorio central (por ejemplo, `roblox-ci-templates`).

### 6.1 Toolchain Estándar (`rokit.toml`)
- `rojo` (7.7+): compilación y generación de `sourcemap.json`.
- `luau-lsp`: verificación de tipado `--!strict` con definiciones de API de Roblox.
- `stylua`: verificación de formato consistente.
- `selene`: linting estático y detección de errores lógicos.
- `lune`: ejecución de scripts auxiliares de build (inyección de mapas) y pruebas unitarias fuera de Studio.
- `rbxcloud` (o script dedicado en Go/Python): publicación hacia Open Cloud con manejo de *polling*.

### 6.2 Flujo de Pipelines en GitHub Actions
1. **CI (en cada `push` o PR a `dev`/`main`):**
   - Instala toolchain desde `rokit.toml`.
   - Corre `stylua --check src`, `selene src/`, `rojo sourcemap`, `luau-lsp analyze`, escaneo de APIs deprecadas y `rojo build`.
2. **CD a Staging (merge a `dev` o `workflow_dispatch`):**
   - Compila el `.rbxl` final y lo sube al `staging_place_id` mediante la **Open Cloud Assets API** (`PATCH https://apis.roblox.com/assets/v1/assets/{placeId}` con `published: true`), haciendo *polling* a `operations/{operationId}` hasta confirmar el `revisionId`.
3. **CD a Producción (tag `vX.Y.Z` o botón "Promover" desde el Hub):**
   - Publica el build verificado al `prod_place_id`, genera changelog automático a partir de los Conventional Commits de `git-keeper` y registra el despliegue en el Hub.

### 6.3 Estrategia para Mapas y Assets 3D (Sin pisar Studio)
Dado que el código vive en Git pero mapas/escenarios pueden editarse en Studio —y la API de publicación no actualiza ciertas instancias específicas (`EditableImage`, `EditableMesh`, `PartOperation`, `SurfaceAppearance`, `BaseWrap`)—, se soportan dos estrategias declarables en `.agents/config.yaml`:
- **Modo `code-only` / Procedural (como MUTA-RUN):** `rojo build` genera el 100% del place desde `default.project.json` y `src/`.
- **Modo `map-injection` (Lune):** Un script de Lune toma un `base.rbxl` versionado (o descargado de Studio) e inyecta únicamente `ReplicatedStorage`, `ServerScriptService`, `StarterPlayer` y `StarterGui` compilados por Rojo sin alterar geometría ni iluminación.

---

## 7. Stack Tecnológico y Modelo de Datos

### 7.1 Stack Recomendado
- **Backend / Daemon Local:** **Go** (binario único liviano, excelente concurrencia para `fsnotify`, comandos Git y *polling* de APIs) o **Python (FastAPI + Watchdog)**.
- **Base de Datos:** **SQLite** (cero infraestructura para el MVP local-first) con migración sencilla a **PostgreSQL en Docker** si se escala a analíticas históricas pesadas o acceso remoto.
- **Frontend:** **React + TypeScript + Vite + Tailwind CSS**, con actualización en tiempo real vía WebSockets/SSE cada vez que un agente escribe en `.agents/state.json` o `docs/qa/`.

### 7.2 Esquema Lógico de Base de Datos

```sql
-- Proyectos registrados en el workspace local
CREATE TABLE projects (
    id TEXT PRIMARY KEY,               -- ej: "muta-run"
    name TEXT NOT NULL,
    local_path TEXT NOT NULL UNIQUE,
    git_remote_url TEXT,
    harness_version TEXT,
    roblox_universe_id TEXT,
    staging_place_id TEXT,
    prod_place_id TEXT,
    build_mode TEXT DEFAULT 'code-only', -- 'code-only' | 'map-injection'
    last_scanned_at DATETIME
);

-- Snapshots del estado de desarrollo por proyecto (alimentado desde .agents/state.json y git)
CREATE TABLE project_states (
    project_id TEXT PRIMARY KEY REFERENCES projects(id),
    iteration INTEGER NOT NULL,
    phase TEXT NOT NULL,
    pending_gate TEXT,
    contracts_frozen BOOLEAN DEFAULT FALSE,
    schema_version INTEGER,
    checks_json TEXT NOT NULL,         -- JSON con resultados de stylua, luau-lsp, rojo, mobile, playtest
    git_branch TEXT,
    git_dirty BOOLEAN DEFAULT FALSE,
    unpushed_commits INTEGER DEFAULT 0,
    updated_at DATETIME NOT NULL
);

-- Historial de decisiones en Puertas Humanas (auditoría de aprobaciones)
CREATE TABLE gate_events (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL REFERENCES projects(id),
    iteration INTEGER NOT NULL,
    gate_name TEXT NOT NULL,           -- 'planning' | 'interface-freeze' | 'integration' | 'monetization'
    status TEXT NOT NULL,              -- 'pending' | 'approved' | 'rejected'
    notes TEXT,
    decided_at DATETIME
);

-- Registro de despliegues a Roblox Open Cloud (Staging / Producción)
CREATE TABLE deployments (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL REFERENCES projects(id),
    environment TEXT NOT NULL,         -- 'staging' | 'production'
    version_tag TEXT,
    git_commit_sha TEXT NOT NULL,
    roblox_revision_id TEXT,
    status TEXT NOT NULL,              -- 'running' | 'success' | 'failed'
    triggered_at DATETIME NOT NULL,
    finished_at DATETIME
);

-- Cache diario de métricas de Open Cloud Analytics (Fase 3)
CREATE TABLE analytics_daily (
    project_id TEXT NOT NULL REFERENCES projects(id),
    metric_date DATE NOT NULL,
    dau INTEGER,
    retention_d1 REAL,
    retention_d7 REAL,
    revenue_robux INTEGER,
    raw_payload_json TEXT,
    PRIMARY KEY (project_id, metric_date)
);
```

---

## 8. Seguridad, Restricciones Técnicas y Guardrails

1. **Solo Open Cloud API Keys u OAuth 2.0:** Queda estrictamente prohibido el uso de cookies `.ROBLOSECURITY`. Las API Keys deben separarse por entorno y principio de mínimo privilegio (una llave solo lectura para analíticas, otra para despliegues a Staging y otra restringida para Producción).
2. **Respeto a los límites del Harness:** El Hub nunca edita directamente scripts en `src/` ni ejecuta `multi_edit` en Roblox Studio; las modificaciones de código siempre pasan por los agentes de Nivel 2/3 o por el desarrollador en Git.
3. **Sin `git push` silenciosos:** En coherencia con las reglas de `git-keeper`, ninguna acción automática del daemon puede hacer `push` o desplegar a Producción sin confirmación explícita del usuario desde la UI o CLI.
4. **Caché obligatorio para analíticas:** Nunca consultar la Open Cloud Analytics Query API directamente desde la carga del navegador; siempre resolver mediante jobs en segundo plano con *polling* y persistencia local para evitar *rate limits*.
5. **Cuota de `HttpService` en servidores de juego:** Si se implementa telemetría propia, agrupar eventos en lotes cada 30–60 segundos para respetar el límite de 500 peticiones/minuto por servidor.

---

## 9. Hoja de Ruta de Implementación (Fases)

| Fase | Nombre | Entregables Clave | Valor Inmediato |
| :--- | :--- | :--- | :--- |
| **Fase 0** | **Preparación del Harness v1.2** | Especificación formal de `.agents/state.json`, actualización de los 7 skills para emitir estado y creación del repo `roblox-harness-core`. | Todos tus juegos comienzan a producir telemetría de desarrollo estructurada. |
| **Fase 1** | **Control Tower Local-First (MVP)** | Daemon con File Watcher + SQLite + Dashboard React/TS con tarjetas de salud por juego, estado Git y **Gate Inbox** interactivo. | Visibilidad total de todos tus proyectos y aprobaciones desde una sola pantalla. |
| **Fase 2** | **Scaffolder, Sync y CI/CD Reutilizable** | Generador de nuevos juegos, sincronizador de `roblox-harness-core`, workflow reutilizable de GitHub Actions y botón de deploy a Open Cloud (Staging/Prod). | Cero trabajo manual al crear juegos, actualizar el harness o publicar versiones. |
| **Fase 3** | **Analíticas y Live-Ops** | Worker de Open Cloud Analytics Query API con gráficas multi-juego, consola de MessagingService, visor seguro de DataStores y cruce con campañas. | Operación comercial completa de todo tu estudio desde el mismo sistema. |

---

## 10. Checklist de Arranque (Día 1)

Para poner el proyecto en marcha sin caer en sobreingeniería, el orden recomendado de ejecución es:

- [ ] **1. Definir el stack del Hub:** Elegir si el backend/daemon se implementará en **Go** o **Python (FastAPI)** y confirmar SQLite para la Fase 1.
- [ ] **2. Crear `roblox-harness-core` (v1.2):** Extraer `.agents/` de tu proyecto de referencia (MUTA-RUN), generalizar nombres específicos del juego y agregar la instrucción de escritura de `.agents/state.json` al final de cada skill.
- [ ] **3. Validar `state.json` en un juego real:** Probar el flujo de actualización en MUTA-RUN y verificar que los campos reflejan con exactitud la fase, los checks y el gate pendiente.
- [ ] **4. Inicializar el repositorio `roblox-control-tower`:** Armar la estructura `backend/` (escáner de carpeta raíz de proyectos + endpoints REST/WS) y `frontend/` (React + TypeScript).
- [ ] **5. Construir la primera vista vertical:** Listado de proyectos detectados automáticamente + detalle de una tarjeta con su **Gate Inbox** leyendo los Markdown y `screen_capture` locales.