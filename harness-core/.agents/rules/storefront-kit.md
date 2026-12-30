# Reglas de Storefront Packaging (Harness v2.1)

Criterios oficiales de empaquetado comercial y descubrimiento en Roblox (alineados con `roblox-brain/skills/design/roblox-growth/SKILL.md` y `.agents/rules/forgegui-assets.md`).

## 1. Especificaciones de Assets de Tienda

| Asset | Ubicación | Formato y Dimensiones | Límite / Regla |
| :--- | :--- | :--- | :--- |
| **Ícono de Experiencia** | `assets/exports/marketing/icon_*.png` | PNG `512×512` (1:1) | `< 3 MB`. Lectura clara en miniatura móvil (`≤ 64 px`). |
| **Thumbnails de Home / Personalización** | `assets/exports/marketing/thumb_*.png` | PNG `1920×1080` (16:9) | `2–5` activos (`< 3 MB` c/u). Pool separado de los de la página de detalle. |
| **Creatividades de Anuncios** | `assets/exports/marketing/ad_*.png` | PNG `1920×1080` (16:9) | Hasta `10` imágenes por campaña (`< 3 MB` c/u). |
| **Video Trailer (opcional)** | Referenciado en `docs/specs/storefront-brief.md` | Gameplay auténtico | Máx. `3` uploads/mes (rechazos cuentan). Xbox/PS/VR no muestran video. |

## 2. Composición y Precisión (Discovery Content Quality)
1. **Zona segura inferior:** Mantener texto crítico, logos y rostros lejos del **borde inferior** de los thumbnails (el contador de jugadores lo tapa).
2. **Cero promesas falsas ni clones:** Título, ícono y thumbnails deben reflejar mecánicas y arte reales del juego actual. Los metadatos engañosos o casi-copias reducen exposición en Home y pueden bloquear campañas de Ads.
3. **Verificación de nombre:** Documentar la búsqueda de candidatos de título en Roblox para evitar colisiones exactas con juegos grandes.
4. **Propiedad visual coherente:** Seguir la paleta y `StyleLock` de la Art Bible (`docs/specs/map-layout.md`). Renders 3D fieles con `antigravity-blender-mcp` v3 (`blender-3d-artist`) y composición/piezas 2D con `ForgeGUI` (`ui-dev`).

## 3. Experimentos, Métricas y Publicación
1. **Pool de Home vs. Página de Detalle:** Los thumbnails de Home se configuran en la pestaña *Home Page* (o Thumbnail Personalization API) y se evalúan por **QPTR** (Qualified Play Through Rate), nunca solo por clics si el rebote (`< 60 s` / `61–180 s`) empeora.
2. **No corones un ganador temprano:** Dejar `2–5` thumbnails activos y evitar reiniciar configuración (crear una configuración nueva resetea estadísticas; actualizar la activa las conserva). Esperar la ventana completa en Roblox Experiments (`14–60` días).
3. **Gate humano antes de publicar:** Este skill solo prepara `docs/specs/storefront-brief.md` y valida archivos locales en `assets/exports/marketing/`. Subir imágenes, cambiar títulos/descripciones o lanzar anuncios en Creator Hub requiere aprobación explícita del usuario.
4. **Sin URLs externas en el repo:** Ninguna URL temporal de ForgeGUI o CDN externo puede quedar como asset final en `UIAssetCatalog.luau` ni en `src/`.

## 4. Publicación de Videos Promocionales vía Control Tower (`/promo-publish`)
1. **API local sin secretos:** Para publicar o programar trailers/Shorts en **YouTube** o **TikTok**, interactuar únicamente con la API local de Control Tower (`http://localhost:8090/api/social/*`, ver `.agents/skills/promo-publish/SKILL.md`). Nunca almacenar tokens OAuth en el repo del juego.
2. **Borrador por defecto:** Salvo aprobación explícita del usuario indicando cuenta destino, red, título y fecha/hora, crear las publicaciones en modo `"draft"` para revisión en la pestaña **Social / Promo**.
3. **Convención de archivos:** Exportar los videos promocionales editados a `assets/exports/marketing/` (`.mp4`/`.mov`/`.webm`) para que Control Tower los consuma directamente sin duplicar archivos.
