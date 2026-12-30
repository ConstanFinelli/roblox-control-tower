---
name: ui-assets
description: Fase 3A-UI del harness v2. Genera y gestiona sets de arte UI 2D (marcos, botones, badges, thumbnails 16:9) mediante ForgeGUI MCP, registrando estados generated/imported/verified en UIAssetCatalog.luau y actualizando .agents/state.json.
---

# Skill: `/ui-assets` (Pipeline de Arte UI 2D con ForgeGUI MCP)

**Agente ejecutor:** `ui-dev` (auditoría posterior obligatoria por `mobile-ui-dev` en Fase 3B).

1. **Lectura previa y verificación sin costo:**
   - Lee `.agents/rules/forgegui-assets.md`, `docs/gdd.md` y la sección **Art Bible** de `docs/specs/map-layout.md` (paleta de colores y `StyleLock`).
   - Verifica la conexión `ForgeGUI` llamando a `library_search` con una consulta simple (0 créditos). Si falla con `401` o el servidor no está listado, detente e informa al usuario para reconfigurar su `forgegui_api_key` local sin inventar assets.

2. **Manifiesto de UI (`docs/specs/ui-asset-manifest.md`):**
   - Lista solo piezas 2D que no convenga resolver con `UICorner` + `UIStroke` + `UIGradient` nativos de Roblox ni con renders 3D de `blender-3d-artist`.
   - Columnas obligatorias: `UIKey | Type (Panel|Button|Badge|Icon2D|Thumbnail16x9) | AspectRatio | SliceCenter? | ReferenceStyle | Status (generated|imported|verified) | JobId | AssetId`.

3. **Búsqueda y Generación Coherente (con Imagen de Referencia):**
   - Ejecuta `library_search` para reutilizar piezas base cuando encajen con la paleta.
   - Para piezas nuevas, genera primero **1 panel/botón ancla** usando la estructura de prompt: *sujeto + uso en pantalla + paleta cerrada de la Art Bible + dirección de estilo + restricciones ("clean alpha background, centered, no baked text")*.
   - Usa esa primera pieza aprobada como **imagen de referencia** para el resto del set (botones, marcos, badges) para evitar estilos mezclados.
   - Exporta en PNG con transparencia a `assets/exports/ui/<UIKey>.png` (y thumbnails 16:9 a `assets/exports/marketing/<UIKey>.png`).

4. **Integración en Luau (`UIAssetCatalog.luau`) y Limpieza de Importación:**
   - Registra cada pieza en `src/ReplicatedStorage/Assets/UIAssetCatalog.luau` (`--!strict`, `table.freeze`) separando `LocalPath`, `JobId`, `AssetId` (`""` hasta que se importe a Roblox) y `Status` (`"generated" | "imported" | "verified"`).
   - **Prohibido** dejar URLs externas de ForgeGUI en `ImageLabel.Image` o `ImageButton.Image`.
   - Si se importa una pantalla troceada vía plugin de ForgeGUI en Studio, auditar inmediatamente **`ZIndex` y `ZIndexBehavior = Enum.ZIndexBehavior.Sibling`** (evitar botones de cierre ocultos detrás de frames padre), reemplazar textos horneados por `TextLabel` localizables y aplicar `ScaleType = Slice` (`SliceCenter`) en paneles/botones escalables.

5. **Subida por Lote a Roblox vía `open_cloud_invoke` (Opcional, v2.2):**
   - Lee `.agents/rules/open-cloud-mcp.md`, verifica `list_roblox_studios` / `get_studio_state` y confirma el lote de PNG (`assets/exports/ui/*.png`, máx. `5` archivos / `20 MB` por llamada) y su `creator` (`groupId` o `userId`) antes de subir (los uploads son permanentes).
   - Llama a `open_cloud_invoke(method="POST", endpoint="/assets/v1/assets", ...)` usando **siempre `assetType: "Image"`** (nunca `"Decal"`).
   - Haz polling en `GET /assets/v1/operations/{operationId}` hasta `done == true`, registra el `rbxassetid://<id>` real en `UIAssetCatalog.luau` y actualiza `Status` de `"generated"` a `"imported"`.

## Actualización Obligatoria de `.agents/state.json` (Harness v2.2)
Al finalizar, actualiza `.agents/state.json` vía CLI atómica (nunca editando el JSON a mano), reemplazando `<pass|pending_import|fail>` según el estado de importación en Roblox:

```bash
lune run .agents/scripts/state.luau batch --skill=/ui-assets checks.ui_assets=<pass|pending_import|fail> artifacts.ui_asset_manifest=docs/specs/ui-asset-manifest.md
```