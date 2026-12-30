---
name: promo-publish
description: Publica o programa videos promocionales (trailers, Shorts, clips de TikTok) desde el repo del juego directamente mediante la API local de Roblox Control Tower (YouTube Data API v3 y TikTok Content Posting API), usando modo borrador por defecto y confirmación humana antes de publicar.
---

# Skill: `/promo-publish` (Publicación de Videos Promo vía Roblox Control Tower)

**Agente ejecutor:** `ui-dev` o `game-director` (tras exportar o editar el video en `assets/exports/marketing/`).

> **Regla de seguridad:** Nunca pidas, leas ni guardes tokens OAuth de YouTube o TikTok en el repo. Todas las credenciales viven cifradas dentro de Roblox Control Tower (`CONTROL_TOWER_URL`, por defecto `http://localhost:8090`).

1. **Verificar Control Tower y cuentas conectadas:**
   - Consulta el estado y los `account_id` disponibles:
     ```bash
     CT_URL="${CONTROL_TOWER_URL:-http://localhost:8090}"
     curl -fsS "$CT_URL/api/social/status"
     ```
   - Si el servidor no responde, indícale al usuario iniciar `./start.sh` en `roblox-control-tower`.
   - Si no hay cuentas conectadas para la red deseada (`youtube` o `tiktok`), pide al usuario conectar su canal en la pestaña **Social / Promo** de Control Tower y detente.

2. **Preparar el archivo de video y miniatura:**
   - **Ruta preferida (sin duplicar archivos):** guardar el video final (`.mp4`, `.mov`, `.webm`) y la miniatura opcional (`.png`/`.jpg` `1280×720` o `1920×1080`, `< 2 MB` para YouTube) dentro de `assets/exports/marketing/` del proyecto y pasar su **ruta absoluta** en `media_path` / `thumbnail_path`.
   - Verifica qué archivos ya detecta Control Tower para el proyecto:
     ```bash
     curl -fsS "$CT_URL/api/social/projects/<project_id>/media"
     ```
   - Si el video está fuera de `assets/exports/marketing/`, súbelo primero al almacenamiento local de Control Tower:
     ```bash
     curl -fsS -X POST "$CT_URL/api/social/media?kind=video" -F "file=@/ruta/al/video.mp4"
     ```

3. **Validar metadatos antes de enviar:**
   - **YouTube:** `title` `≤ 100` caracteres, `description` `≤ 5000` caracteres, `category_id: "20"` (Gaming), `made_for_kids` explícito. Para Shorts: formato vertical `9:16` (`≤ 60 s`) e incluir `#shorts` en título/descripción.
   - **TikTok:** `title` + `description` + `tags` se combinan en el caption (`≤ 2200` caracteres). Recordar que si la app TikTok no está auditada, Direct Post queda en `SELF_ONLY`; usar `tiktok_inbox` para enviar al borrador de la app móvil.
   - **Fechas programadas (`scheduled_at`):** formato **RFC3339 UTC** (ej. `"2026-12-31T18:00:00Z"`), al menos 2 minutos en el futuro.

4. **Gate de Seguridad (Borrador por defecto vs. Publicación confirmada):**
   - **Sin confirmación explícita del usuario:** usar siempre `"publish_mode": "draft"`. El video queda listo para revisión visual en la pestaña **Social / Promo** de Control Tower.
   - **Con confirmación explícita del usuario** (mostrando cuenta destino, plataforma, título, archivo, visibilidad y fecha/hora local):
     - YouTube programado nativo (`publishAt`): `"publish_mode": "youtube_native_schedule"`, `"privacy_status": "private"`, `"scheduled_at": "<RFC3339>"`.
     - YouTube inmediato: `"publish_mode": "publish_now"`, `"privacy_status": "<public|unlisted|private>"`.
     - TikTok borrador en app (inmediato o programado por worker local): `"publish_mode": "tiktok_inbox"` (con o sin `"scheduled_at"`).
     - TikTok Direct Post programado por worker local: `"publish_mode": "worker_schedule"`, `"scheduled_at": "<RFC3339>"`, `"privacy_status": "<public|friends|followers|private>"`.
     - TikTok Direct Post inmediato: `"publish_mode": "publish_now"`.

   Ejemplo de creación:
   ```bash
   curl -fsS -X POST "$CT_URL/api/social/posts" \
     -H "Content-Type: application/json" \
     -d '{
       "project_id": "<project_id>",
       "account_id": 1,
       "title": "Nuevo mapa secreto en <Juego> #roblox #shorts",
       "description": "Probá la actualización hoy...",
       "tags": ["roblox", "gaming", "shorts"],
       "category_id": "20",
       "privacy_status": "private",
       "made_for_kids": false,
       "publish_mode": "draft",
       "media_path": "/ruta/absoluta/assets/exports/marketing/trailer.mp4",
       "thumbnail_path": "/ruta/absoluta/assets/exports/marketing/thumb_1.png",
       "scheduled_at": "2026-12-31T18:00:00Z"
     }'
   ```

5. **Confirmar estado y actualizar telemetría:**
   - Para disparar o reintentar un borrador ya aprobado: `POST $CT_URL/api/social/posts/<post_id>/publish`.
   - Consulta `GET $CT_URL/api/social/posts?project_id=<project_id>` para verificar `status` (`draft`, `scheduled`, `uploading`, `published`, `failed`) y reportar al usuario el link `remote_url` o cualquier `error_message`.
   - Actualiza `.agents/state.json` vía CLI atómica:
     ```bash
     lune run .agents/scripts/state.luau batch --skill=/promo-publish checks.promo_publish=<draft|scheduled|published|fail>
     ```
