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

## 4. Reglas de Exportación desde Blender (MCP de Blender)

Todo modelo generado o editado mediante el **MCP de Blender** antes de exportarse a `assets/exports/` (`.fbx` o `.glb`) DEBE cumplir:
1. **Aplicar Transformaciones (`apply_transforms`):** Ubicación en pivote lógico (base-centro para props, esquina de grilla para kits modulares), Rotación `(0, 0, 0)` y **Escala exactamente `(1.0, 1.0, 1.0)`**.
2. **Orientación y Ejes:** Sistema **`-Z Forward`, `Y Up`** al exportar `.fbx` para coincidir con el sistema de coordenadas de Roblox.
3. **Limpieza Topológica:** Eliminar caras internas invisibles, vértices duplicados (*Merge by Distance*), verificar normales hacia afuera (*Recalculate Outside*) y respetar el presupuesto de triángulos de la tabla anterior.
4. **Materiales y Texturas (`SurfaceAppearance` PBR):**
   - Preferir **paletas de color / Vertex Colors / Atlas compartidos (`512×512` o `1024×1024`)** para props repetitivos (minimiza memoria de texturas en móviles de 2–3 GB RAM).
   - Reservar mapas PBR completos (`ColorMap`, `MetalnessMap`, `RoughnessMap`, `NormalMap` a `1024×1024`, máx `2048×2048` en hero assets) solo para piezas protagonistas.
5. **Puntos de Anclaje para Gameplay:** Si el modelo es un arma, vehículo, mascota o estación interactiva, incluir objetos vacíos (*Empties* / `Attachment`s) con nombres canónicos (`GripAttachment`, `MuzzlePoint`, `PromptOrigin`, `SeatOrigin`) documentados en `src/ReplicatedStorage/Assets/Catalog.luau`.
