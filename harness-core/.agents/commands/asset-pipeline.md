# Comando `/asset-pipeline` (Fase 3A — Producción 3D y Renders UI con MCP de Blender)
`blender-3d-artist` usa el servidor MCP de Blender para modelar, limpiar topología/escala/pivotes y exportar `.fbx`/`.glb` + renders 2D transparentes según `docs/specs/asset-manifest.md`, registrando metadatos en `src/ReplicatedStorage/Assets/Catalog.luau` y actualizando `.agents/state.json`.
