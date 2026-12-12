# Reglas de Level Design, Métricas Espaciales y Pipeline 3D Blender → Roblox (Harness v1.3 — Capa 3)

**Fuentes de Verdad:** `~/.gemini/config/skills/roblox-dev-skill/references/file-formats-and-assets.md`, `references/performance-optimization.md` y estándares oficiales de Roblox Creator Docs.

---

## 1. Métricas Espaciales y Escala en Roblox (`Studs` vs. `Metros`)

1. **Conversión Oficial:**
   - **`1 Stud = 0.28 metros`** (`28 cm`) · **`1 metro ≈ 3.571 Studs`**.
   - **Avatar Estándar R15:** `~5.5 – 6.0 studs` de alto (`~1.54 – 1.68 m`), `~4 studs` de ancho de hombros.
2. **Dimensiones Ergonómicas Mínimas (Evitar Claustrofobia y Colisión de Cámara):**
   - **Salto vertical estándar (`JumpHeight = 7.2`):** diseño seguro de plataformas hasta **`6.0 studs`** de desnivel vertical y **`10 – 12 studs`** de salto horizontal sin sprint.
   - **Puertas y Arcos de Paso:** mínimo **`6 studs` ancho × `9 studs` alto** (recomendado **`8 × 11 studs`** en zonas multijugador para que la cámara en 3.ª persona no atraviese el dintel).
   - **Pasillos Interiores:** mínimo **`8 studs`** (1 jugador) y **`14 – 20 studs`** (tráfico multijugador / hubs). Techos interiores a **`≥ 14 – 18 studs`** de altura para evitar que la cámara choque al saltar.
   - **Escaleras y Rampas:** escalones de **`≤ 1.0 stud`** de alto × **`≥ 1.5 studs`** de profundidad; rampas caminables **`≤ 35° – 40°`**.
3. **Grilla Modular Estricta (Grid Snapping):**
   - Toda pieza arquitectónica modular (pisos, muros, techos, tramos de pista) debe medir múltiplos exactos de **`4`, `8` o `16 studs`** con pivote alineado a esquina o centro-base para evitar micro-grietas (*seams*) y *Z-fighting*.

---

## 2. Principios de Diseño Espacial y Composición de Mapas

1. **Greyboxing / Blockout Primero (Antes del Arte 3D):**
   - Prohibido modelar mallas detalladas antes de validar distancias, tiempos de recorrido y saltos con primitivas (`Part`, `WedgePart`, `Cylinder`).
   - **Código de color semántico en Blockout:**
     - Gris medio: suelo/estructura caminable.
     - Naranja: cobertura, obstáculo o barrera de gameplay.
     - Azul/Cian: punto interactuable, tienda, portal o *prompt*.
     - Verde: zona segura / *Spawn* / área social.
     - Rojo: peligro, límite o *killzone*.
2. **Sightlines (Líneas de Visión), Landmarks y Flujo:**
   - **Landmarks ("Weenies"):** Todo Hub o mapa abierto debe tener entre **1 y 3 hitos verticales distintivos** visibles desde el `SpawnLocation` para orientar al jugador sin depender solo de flechas UI.
   - **Control de Sightlines y Oclusión:** Romper rectas largas cada **`150 – 250 studs`** mediante curvas, desniveles, arcos o edificios. Esto guía la atención visual y permite que `Workspace.StreamingEnabled` descargue geometría lejana en móviles.
   - **Regla de los 3 Planos:** Componer vistas clave con *Foreground* (marco cercano/vegetación), *Midground* (zona jugable despejada, al menos **60% de espacio libre** de obstáculos pequeños para buena fluidez de movimiento) y *Background* (siluetas lejanas de bajo costo con `CanCollide = false`).
   - **Zonificación de Ritmo:** Alternar zonas de **Acción/Riesgo** (lectura visual limpia, alto contraste en objetivos/peligros) con zonas de **Descanso/Social/Monetización** (buena iluminación cálida, showcases de mascotas/skins y acceso claro a tiendas a `< 8 segundos` del spawn).
3. **Art Bible Obligatoria y Bloqueo de Estilo (StyleLock)**: Todo mapa declara un único estilo    (StylizedLowPoly | StudsClassic | SemiRealisticPBR). Prohibido mezclar texturas PBR fotorrealistas de polyhaven_asset sobre mapas estilizados o de materiales planos.
   - **Regla Anti-Planicie y Ritmo Arquitectónico**: Todo nivel debe tener al menos 2–3 niveles de elevación y ninguna superficie/muro continuo mayor a 16–24 studs sin quiebre visual (pilastra, marco, viga, cambio de material o luminaria). El set dressing se agrupa en clusters impares (1 grande + 1 mediano + 2–3 chicos) en los bordes, nunca disperso al azar sobre zonas de flujo.
---

## 3. Presupuestos de Geometría y Propiedades Críticas en Roblox

| Categoría de Modelo | Presupuesto de Triángulos (Tris) | `CollisionFidelity` Obligatoria | `RenderFidelity` | Física (`CanCollide` / `CanQuery` / `CanTouch`) |
| :--- | :--- | :--- | :--- | :--- |
| **Micro-props / Decoración / Follaje** | `50 – 600` tris | `Box` | `Performance` o `Automatic` | `false` / `false` / `false` (`CastShadow = false`) |
| **Props Medianos / Kit Modular** | `300 – 1,500` tris | `Box` (muros/cajas) o `Hull` (rocas) | `Automatic` | `true` / según gameplay / `false` |
| **Hero Assets / Landmarks / Vehículos** | `1,500 – 5,000` tris | `Hull` o `Box` + colisionadores invisibles | `Automatic` | `true` en partes invisibles simples |
| **Personajes / Jefes / Rigs Especiales** | `3,000 – 8,000` tris (máx. duro Roblox: `20,000`/malla) | `Box` | `Automatic` | Controlado por `Humanoid` / Hitbox servidor |
| **Modelos para `ViewportFrame` (UI 3D)** | `150 – 1,000` tris | `Box` | `Automatic` | `false` / `false` / `false` |

- **Regla de Oro de Colisiones:** **PROHIBIDO** dejar `CollisionFidelity = Default` o `PreciseConvexDecomposition` en props decorativos, árboles o fachadas. Si el jugador debe entrar a una estructura hueca compleja (túnel, cueva, edificio), desactiva `CanCollide` en la malla visual y usa `Part`s invisibles (`Transparency = 1`, `Anchored = true`) como colisionadores exactos y baratos.
- **Nota de Seguridad de API (Engine 0.740+):** `MeshPart.CollisionFidelity` es escribible por script (`PluginOrOpenCloud` en contenedores sandbox), pero **`MeshPart.RenderFidelity` sigue siendo `PluginSecurity`** (no intentar asignarlo desde scripts de runtime en `src/`; configurarlo en importación/Studio o script de Lune).

---

## 4. Reglas de Exportación desde Blender (`antigravity-blender-mcp` v3)

Todo modelo generado o editado mediante **`antigravity-blender-mcp` v3** antes de exportarse a `assets/exports/` (`.fbx` o `.glb`) DEBE cumplir:
1. **Sistema de Ejes (Z-up en Blender → Y-up automático en Roblox):**
   - Dentro de Blender (`execute_bpy`, `transform_objects`, `inspect_object`), trabaja en **Z-up** (`+Z` arriba, `-Y` frente, `+X` derecha) y en **metros** (`1 stud = 0.28 m` → módulos de `1.12 m`, `2.24 m`, `4.48 m`), apoyando la base en `Z = 0` (`L.snap_to_ground` / `snap_to_ground=true`).
   - Al exportar con `import_export_asset(action="EXPORT", format="FBX"|"GLB")`, Blender convierte automáticamente `Z-up` al `Y-up` de Roblox. **PROHIBIDO rotar manualmente 90° en X antes de exportar.**
2. **Verificación Espacial (`BVHTree`) y Visual (`QUAD_VIEW`) Obligatoria:**
   - Ejecutar `transform_objects(..., apply_transforms=true)` y verificar con `inspect_object(..., check_overlaps=true)` que `has_unapplied_scale == false`, `is_floating == false` y `overlapping_objects` no tenga interpenetraciones indeseadas.
   - Ejecutar `capture_viewport(mode="WORKBENCH", angle="QUAD_VIEW", focus_object="...")` para validar simultáneamente vistas Front, Right, Top y Perspective (y `mode="WIREFRAME"` tras `modify_geometry(operation="DECIMATE")`).
3. **Materiales PBR, Textura Embebida en `.glb` → `SurfaceAppearance` Automático:**
   - **Formato por defecto: `.glb` (`format="GLB"`).** A diferencia de `FBX` (que en el exportador local no incrusta texturas por defecto), `.glb` empaqueta automáticamente todas las texturas conectadas al `Principled BSDF` para que Roblox Studio genere el `SurfaceAppearance` con los colores exactos al importar.
   - **Paso puente obligatorio tras hornear:** Después de ejecutar `bake_maps(bake_types=["DIFFUSE", "NORMAL", "ROUGHNESS", "METALLIC"], resolution=512|1024, auto_uv=true)` (o generar una paleta UV), **siempre conectar los mapas resultantes al material del objeto con `manage_material(object_name=..., maps={diffuse, normal, roughness, metallic})`** antes de llamar a `import_export_asset(action="EXPORT", format="GLB", ...)`. Si se usan recursos de `polyhaven_asset`, registrar atribución *"Powered by Poly Haven"*.
4. **Piezas Teñibles por Código (`PaletteRole` / `ClubPaletteRole`):**
   - Toda pieza que deba cambiar de color en tiempo de ejecución según el club, equipo o skin del jugador (butacas, banderines, pancartas, detalles de equipamiento) **DEBE mantenerse como objeto / `MeshPart` separado en blanco neutro `(1.0, 1.0, 1.0)`** sin textura fija de color horneada (o usando `TintMask` si lleva detalle PBR), con nombre claro (`*_Primary`, `*_Secondary`, `*_Accent`) y su rol registrado en `Catalog.luau` para teñirlo desde Luau.
5. **Exportación Selectiva y Puntos de Anclaje (`EMPTY` → `Attachment`):**
   - Pasar siempre `object_names=[...]` en `import_export_asset` para excluir luces/cámaras de estudio.
   - Incluir objetos `EMPTY` hijos con nombres canónicos (`GripAttachment`, `MuzzlePoint`, `HitboxCenter`, `PromptOrigin`, `SeatOrigin`) documentados en `src/ReplicatedStorage/Assets/Catalog.luau`.
