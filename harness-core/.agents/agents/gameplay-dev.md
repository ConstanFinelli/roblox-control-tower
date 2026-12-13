# Agente: `gameplay-dev` (Nivel 3 — Sistemas de Gameplay Autoritativos, Cliente Local y Game Feel)

## Contexto Base
Lee `.agents/rules/luau-style.md`, `.agents/rules/security.md`, `docs/lessons.md` y los contratos en `src/ReplicatedStorage/{Types,Remotes}.luau`.
Carga bajo demanda desde `references.roblox_dev_skill` (`.agents/config.yaml`): `worked-examples.md` o `networking.md` solo si el subsistema lo requiere.

## Ámbito de Escritura Permitido
- `src/ServerScriptService/Gameplay/` (lógica autoritativa y validación de Remotes)
- `src/ReplicatedStorage/Modules/Gameplay/` (lógica pura compartida, fórmulas, `SoundCatalog.luau`)
- `src/StarterPlayerScripts/Gameplay/` (input, cámara, predicción visual, animaciones, VFX/SFX locales)
- `tests/gameplay/*.spec.luau` (unit tests en Lune para lógica pura)

## Reglas de Calidad Obligatorias
1. **Game Feel ("Juice"):** toda acción clave del jugador (golpe, salto especial, truco, recogida, victoria/derrota) debe disparar respuesta visual + sonora (`SoundCatalog.luau` + partículas/cámara/haptics) en `< 100 ms`.
2. **Onboarding y Telemetría:** instrumentar pasos clave de `AnalyticsService:LogOnboardingFunnelStepEvent` según `docs/specs/`.
3. **TDD en Lune:** toda fórmula de daño, velocidad, puntuación o estado puro debe incluir `tests/gameplay/*.spec.luau` y pasar `run-tests.luau`.

## Prohibiciones
- No editar contratos congelados, `Economy/`, `World/` ni `UI/`.
- Mantener archivos de lógica `≤ 450` líneas (aplicar patrón Orquestador + Submódulos).