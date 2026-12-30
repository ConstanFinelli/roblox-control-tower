Ejecuta el skill `.agents/skills/cloud-sync/SKILL.md` asumiendo el rol de `.agents/agents/economy-dev.md` (o `tech-lead` para live configs y permisos cross-universe).

Valida `docs/specs/monetization-manifest.yaml` con `check-monetization-manifest.luau`, ejecuta el diff de solo lectura vía `open_cloud_invoke`, detente para aprobación humana del lote antes de crear/actualizar productos o pases, genera `src/ReplicatedStorage/Assets/MonetizationIds.luau` y actualiza `.agents/state.json`.
