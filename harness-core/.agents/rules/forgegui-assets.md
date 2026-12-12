# Reglas de Integración ForgeGUI / ForgeMCP (Harness v1.4)

## 1. Frontera Estricta de Uso (ForgeGUI vs. Blender MCP)

| Tipo de Asset | Proveedor Obligatorio | Regla |
| :--- | :--- | :--- |
| **UI 2D (paneles, botones, marcos, badges, thumbnails 16:9)** | **ForgeGUI (`mcp@forgegui`)** | Propiedad de `ui-dev` (`/ui-assets`). Usar siempre imagen de referencia de la Art Bible para mantener coherencia visual. |
| **Íconos de objetos 3D propios del juego** | **`antigravity-blender-mcp` v3** | Render EEVEE `512×512` con `film_transparent = True` (0 créditos externos y fidelidad 1:1 con el modelo 3D). |
| **Kits modulares (`4/8/16 studs`), arquitectura y mapas** | **`antigravity-blender-mcp` v3** | **PROHIBIDO** usar ForgeGUI para geometría modular o layout de niveles. |
| **Mallas orgánicas (`ExternalOrganic`: árboles, rocas, estatuas, mascotas)** | **ForgeGUI → Blender MCP** | ForgeGUI solo produce el `.glb` crudo en `assets/raw/forgegui/`; **prohibido importar directo a Roblox** sin pasar por `blender-3d-artist` (`DECIMATE`, `snap_to_ground`, `StyleLock`, `BVHTree`). |

---

## 2. Seguridad de Credenciales y Conexión MCP
1. **Dos servidores independientes:** `ForgeGUI` (`mcp@forgegui`) y `Roblox_Studio` son conexiones MCP separadas; nunca asumir que ForgeGUI escribe directo en el Place sin paso de importación verificado.
2. **Cero secretos en el repo:** **PROHIBIDO** escribir la `forgegui_api_key` en chat, argumentos CLI, `.agents/`, `docs/`, `src/` o commits. La key se configura exclusivamente a nivel cliente MCP local (`Profile → MCP API keys` con expiración).
3. **Principio de mínimo privilegio por scope:**
   - Usar `library:read` por defecto para búsqueda gratuita (`library_search`).
   - Usar `generation:write` solo cuando el usuario autorice consumir créditos.

---

## 3. Control de Créditos, Privacidad y Ciclo de Vida
1. **Buscar antes de generar (`library_search` primero):** antes de gastar créditos, buscar assets reutilizables en la biblioteca de ForgeGUI.
2. **Gate de costo en 3D:** las generaciones 3D consumen más créditos (y suelen requerir plan pago). El agente **DEBE** listar los `AssetKey` marcados como `ExternalOrganic` y pedir confirmación antes de disparar generaciones 3D.
3. **Privacidad en plan gratuito:** advertir al usuario si trabaja en tier gratuito (las generaciones gratuitas pueden entrar al catálogo público de ForgeGUI si no se desactiva la opción en la cuenta).
4. **Una URL no es un Roblox Asset ID:** registrar y distinguir siempre los tres estados en los catálogos (`UIAssetCatalog.luau` / `Catalog.luau`):
   - `generated`: tiene `job_id` y archivo local en `assets/raw/forgegui/` o `assets/exports/ui/`.
   - `imported`: subido a Roblox y con `rbxassetid://<id>` real verificado.
   - `verified`: inspeccionado en Edit/Playtest (sin blur, 9-slice correcto y `ZIndex` validado).