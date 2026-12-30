Ejecuta el skill `.agents/skills/promo-publish/SKILL.md` asumiendo el rol de `.agents/agents/ui-dev.md` (o `game-director`).

Consulta las cuentas conectadas en Roblox Control Tower (`http://localhost:8090/api/social/status`), crea el borrador (`publish_mode: "draft"`) o —solo tras confirmación explícita del usuario— sube/programa el video promocional de `assets/exports/marketing/` en YouTube (`publishAt` nativo) o TikTok (`tiktok_inbox` / `worker_schedule` / `publish_now`), verifica el resultado y actualiza `.agents/state.json`.
