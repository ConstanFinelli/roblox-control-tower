---
name: storefront-kit
description: Prepara y valida el paquete comercial de Roblox (docs/specs/storefront-brief.md, ícono 512x512, thumbnails 16:9 y creatividades en assets/exports/marketing/), ejecutando stage-storefront.luau y actualizando .agents/state.json.
---

# Skill: `/storefront-kit` (Empaquetado Comercial y Descubrimiento en Roblox)

**Agente ejecutor:** `ui-dev` (coordina con `blender-3d-artist` cuando se requieran renders 3D fieles del juego y con `game-director` para posicionamiento/título).

1. **Lectura previa y skills de referencia:**
   - Lee `.agents/rules/storefront-kit.md`, `.agents/rules/forgegui-assets.md`, `docs/gdd.md` y la sección **Art Bible** de `docs/specs/map-layout.md`.
   - Resuelve `references.roblox_brain` en `.agents/config.yaml` y carga `design/roblox-growth/SKILL.md` si existe en el equipo. Declara al inicio qué reglas/skills cargaste.

2. **Brief comercial (`docs/specs/storefront-brief.md`):**
   - Redacta o actualiza el brief con:
     - **Título candidato** (y verificación de que no colisiona con un juego grande existente) + variantes cortas.
     - **Descripción** fiel a las mecánicas actuales y **anuncio de actualización** (`≤ 60` caracteres si aplica).
     - **Tabla de assets de tienda:** `Key | Type (Icon|HomeThumbnail|DetailThumbnail|AdCreative|Trailer) | File | AspectRatio | Hypothesis / Segment | Status (planned|generated|staged|uploaded)`.
     - **Plan de medición:** `QPTR` para el pool de Home (`2–5` thumbnails activos), bounce (`< 60 s` / `61–180 s`) y notas de A/B test (`14–60` días si se usa Roblox Experiments).

3. **Generación y Staging de Assets (`assets/exports/marketing/`):**
   - Reutiliza renders 3D reales del juego (`blender-3d-artist`) y/o genera composiciones 2D con `ForgeGUI` siguiendo la paleta y `StyleLock` de la Art Bible (sin texto crítico en el borde inferior de los thumbnails).
   - Guarda los archivos locales en `assets/exports/marketing/` usando prefijos claros:
     - `icon_*.png` → `512×512` (1:1), `< 3 MB`.
     - `thumb_*.png` → `1920×1080` (16:9), `< 3 MB` (`2–5` activos recomendados).
     - `ad_*.png` → `1920×1080` (16:9), `< 3 MB` (máx. `10` por campaña).
   - Si alguna pieza se cataloga en `src/ReplicatedStorage/Assets/UIAssetCatalog.luau`, no dejes URLs externas temporales.

4. **Validación determinística (`stage-storefront.luau`):**
   - Ejecuta el validador para verificar el brief, dimensiones PNG, tamaño de archivo y conteos recomendados:

```bash
lune run .agents/skills/storefront-kit/scripts/stage-storefront.luau
```

   - Si reporta `ERROR`, corrige los archivos o documenta qué piezas faltan antes de cerrar. Recuerda que subir los assets a Creator Hub o iniciar campañas de Ads requiere aprobación humana explícita.

5. **Subida y Sincronización de Storefront vía `open_cloud_invoke` (Opcional, v2.2):**
   - Solo tras `stage-storefront.luau` en verde y **aprobación explícita del lote** (ver `.agents/rules/open-cloud-mcp.md`):
     - Verifica `list_roblox_studios` / `get_studio_state` y el `universe_id` / `creator` destino.
     - Sube ícono (`512×512`) y los `2–5` thumbnails Home (`1920×1080`) con `POST /assets/v1/assets` (`assetType: "Image"`, polling en `GET /assets/v1/operations/{operationId}`).
     - Actualiza la configuración **activa** en Thumbnail Personalization API (sin crear una configuración nueva para **no resetear métricas QPTR**).

## Actualización Obligatoria de `.agents/state.json` (Harness v2.2)
Al finalizar, actualiza `.agents/state.json` vía CLI atómica (nunca editando el JSON a mano), reemplazando `<pass|pending_assets|fail>` según el resultado de `stage-storefront.luau`:

```bash
lune run .agents/scripts/state.luau batch --skill=/storefront-kit checks.storefront_kit=<pass|pending_assets|fail> artifacts.storefront_brief=docs/specs/storefront-brief.md
```
