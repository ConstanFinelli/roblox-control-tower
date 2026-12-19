--!strict
-- .agents/skills/playtest/scripts/playtest-smoke.luau
-- Smoke test automatizado de Playtest en Roblox Studio vía execute_luau (Harness v2.0)
-- No va en src/: el agente lee este script y lo ejecuta durante start_stop_play activo.

local Lighting = game:GetService("Lighting")
local LogService = game:GetService("LogService")
local Players = game:GetService("Players")
local RunService = game:GetService("RunService")
local Stats = game:GetService("Stats")
local Workspace = game:GetService("Workspace")

type SmokeIssue = {
	severity: "ERROR" | "WARN",
	code: string,
	detail: string,
}

local CONFIG = {
	SAMPLE_SECONDS = 5,
	CHARACTER_WAIT_SECONDS = 4,
	MEMORY_WARN_MB = 300,
	MEMORY_ERROR_MB = 450,
	FRAME_P95_WARN_MS = 22,
	FRAME_SPIKE_WARN_MS = 60,
	LARGE_MAP_PART_THRESHOLD = 1500,
	MAX_LOG_ITEMS = 15,
	HIGHLIGHT_WARN = 20,
	HIGHLIGHT_ERROR = 28,
	HOT_EMITTER_RATE_WARN = 120,
	ANIMATOR_TRACKS_WARN = 12,
}

local function sanitizeCell(text: string): string
	local oneLine = string.gsub(text, "[\r\n|]+", " ")
	if #oneLine > 160 then
		return string.sub(oneLine, 1, 157) .. "..."
	end
	return oneLine
end

local function runPlaytestSmoke()
	local issues: { SmokeIssue } = {}

	local function addIssue(severity: "ERROR" | "WARN", code: string, detail: string)
		table.insert(issues, {
			severity = severity,
			code = code,
			detail = detail,
		})
	end

	if not RunService:IsRunning() then
		addIssue("ERROR", "PLAYTEST_NOT_RUNNING", "El Place no está en modo Playtest activo (ejecutar start_stop_play primero).")
		print("# Playtest Smoke Report (Harness v2.0)\n\n- **Resultado (`checks.playtest_mcp`):** `fail`\n- `[ERROR]` `PLAYTEST_NOT_RUNNING`: Ejecutar en Playtest activo.")
		return
	end

	local contextLabel = if RunService:IsClient() then "Client" elseif RunService:IsServer() then "Server" else "Studio"

	-- 1. Recolección de errores y warnings en consola (histórico + ventana en vivo)
	local seenErrors: { [string]: boolean } = {}
	local seenWarnings: { [string]: boolean } = {}
	local runtimeErrors: { string } = {}
	local runtimeWarnings: { string } = {}

	local function recordLog(msg: string, msgType: Enum.MessageType)
		if msgType == Enum.MessageType.MessageError then
			if not seenErrors[msg] then
				seenErrors[msg] = true
				table.insert(runtimeErrors, msg)
			end
		elseif msgType == Enum.MessageType.MessageWarning then
			if not seenWarnings[msg] then
				seenWarnings[msg] = true
				table.insert(runtimeWarnings, msg)
			end
		end
	end

	local okHist, history = pcall(function()
		return LogService:GetLogHistory()
	end)
	if okHist and type(history) == "table" then
		for _, entry in ipairs(history) do
			recordLog(tostring(entry.message or ""), entry.messageType)
		end
	end

	local logConn = LogService.MessageOut:Connect(function(message, messageType)
		recordLog(message, messageType)
	end)

	-- 2. Muestreo de Heartbeat (frame times) durante SAMPLE_SECONDS
	local frameMsSamples: { number } = {}
	local hbConn = RunService.Heartbeat:Connect(function(dt)
		table.insert(frameMsSamples, dt * 1000)
	end)

	task.wait(CONFIG.SAMPLE_SECONDS)

	hbConn:Disconnect()
	logConn:Disconnect()

	-- Evaluar errores de runtime (cero tolerancia)
	if #runtimeErrors > 0 then
		addIssue("ERROR", "RUNTIME_CONSOLE_ERRORS", string.format("%d errores únicos en consola durante el playtest.", #runtimeErrors))
	end
	if #runtimeWarnings > 0 then
		addIssue("WARN", "RUNTIME_CONSOLE_WARNINGS", string.format("%d warnings únicos en consola.", #runtimeWarnings))
	end

	-- Calcular métricas de frame time
	local avgMs, p95Ms, maxMs = 0, 0, 0
	if #frameMsSamples > 0 then
		local sum = 0
		for _, ms in ipairs(frameMsSamples) do
			sum += ms
			if ms > maxMs then
				maxMs = ms
			end
		end
		avgMs = sum / #frameMsSamples
		table.sort(frameMsSamples)
		local p95Idx = math.max(1, math.ceil(#frameMsSamples * 0.95))
		p95Ms = frameMsSamples[p95Idx]

		if p95Ms > CONFIG.FRAME_P95_WARN_MS then
			addIssue("WARN", "HIGH_FRAME_TIME_P95", string.format("Frame time p95 = %.1f ms (objetivo <= %d ms para ~60 FPS).", p95Ms, CONFIG.FRAME_P95_WARN_MS))
		end
		if maxMs > CONFIG.FRAME_SPIKE_WARN_MS then
			addIssue("WARN", "FRAME_SPIKE_DETECTED", string.format("Pico máximo de frame = %.1f ms (posible stutter/GC o creación masiva).", maxMs))
		end
	end

	-- 3. Telemetría de memoria e instancias
	local totalMemMb = -1
	local okMem, memVal = pcall(function()
		return Stats:GetTotalMemoryUsageMb()
	end)
	if okMem and type(memVal) == "number" then
		totalMemMb = memVal
		if totalMemMb > CONFIG.MEMORY_ERROR_MB then
			addIssue("ERROR", "MEMORY_BUDGET_EXCEEDED", string.format("Memoria total %.1f MB excede presupuesto móvil duro (%d MB).", totalMemMb, CONFIG.MEMORY_ERROR_MB))
		elseif totalMemMb > CONFIG.MEMORY_WARN_MB then
			addIssue("WARN", "MEMORY_BUDGET_HIGH", string.format("Memoria total %.1f MB supera umbral de advertencia (%d MB).", totalMemMb, CONFIG.MEMORY_WARN_MB))
		end
	end

	local instanceCount = -1
	local okInst, instVal = pcall(function()
		return Stats.InstanceCount
	end)
	if okInst and type(instVal) == "number" then
		instanceCount = instVal
	end

	-- 4. Estabilidad de Player / Character / Spawn sobre suelo firme
	local player: Player? = Players.LocalPlayer or Players:GetPlayers()[1]
	local playerSummary = "ningún jugador conectado"
	if player == nil then
		addIssue("WARN", "NO_ACTIVE_PLAYER", "No se detectó jugador activo en Players durante el muestreo.")
	else
		local char = player.Character
		local deadline = os.clock() + CONFIG.CHARACTER_WAIT_SECONDS
		while char == nil and os.clock() < deadline do
			task.wait(0.2)
			char = player.Character
		end

		if char == nil then
			addIssue("ERROR", "CHARACTER_SPAWN_FAILED", string.format("El jugador '%s' no spawneó Character tras %ds.", player.Name, CONFIG.CHARACTER_WAIT_SECONDS))
			playerSummary = player.Name .. " (sin Character)"
		else
			local hrp = char:FindFirstChild("HumanoidRootPart")
			local hum = char:FindFirstChildOfClass("Humanoid")
			if not (hrp and hrp:IsA("BasePart")) or hum == nil then
				addIssue("ERROR", "CHARACTER_MISSING_PARTS", "Character no tiene HumanoidRootPart o Humanoid.")
				playerSummary = player.Name .. " (incompleto)"
			else
				playerSummary = string.format("%s @ (%.1f, %.1f, %.1f) HP=%.0f", player.Name, hrp.Position.X, hrp.Position.Y, hrp.Position.Z, hum.Health)
				if hum.Health <= 0 or hum:GetState() == Enum.HumanoidStateType.Dead then
					addIssue("ERROR", "PLAYER_DEAD_ON_SPAWN", "El avatar murió inmediatamente tras spawnear.")
				end
				if hrp.Position.Y <= (Workspace.FallenPartsDestroyHeight + 25) then
					addIssue("ERROR", "PLAYER_FALLING_VOID", string.format("Avatar cerca del vacío (Y=%.1f).", hrp.Position.Y))
				end

				local params = RaycastParams.new()
				params.FilterType = Enum.RaycastFilterType.Exclude
				params.FilterDescendantsInstances = { char }
				local hit = Workspace:Raycast(hrp.Position, Vector3.new(0, -30, 0), params)
				if hit == nil then
					addIssue("ERROR", "NO_GROUND_BELOW_PLAYER", "No se detectó suelo firme en 30 studs debajo del avatar.")
				end
			end
		end
	end

	-- 5. Configuración de Streaming, Atmósfera y Game Feel (VFX / Animaciones)
	local partCount = 0
	local activeHighlights = 0
	local hotEmitters = 0
	local vfxCastShadows = 0
	local maxAnimatorTracks = 0
	local seenShadowParts: { [BasePart]: boolean } = {}

	for _, desc in ipairs(Workspace:GetDescendants()) do
		if desc:IsA("BasePart") then
			partCount += 1
		elseif desc:IsA("Highlight") and desc.Enabled then
			activeHighlights += 1
		elseif desc:IsA("ParticleEmitter") then
			if desc.Enabled and desc.Rate > CONFIG.HOT_EMITTER_RATE_WARN then
				hotEmitters += 1
			end
			local host: Instance? = desc.Parent
			if host and host:IsA("Attachment") then
				host = host.Parent
			end
			if host and host:IsA("BasePart") and host.Transparency >= 0.99 and host.CastShadow and not seenShadowParts[host] then
				seenShadowParts[host] = true
				vfxCastShadows += 1
			end
		elseif desc:IsA("Animator") then
			local trackCount = #desc:GetPlayingAnimationTracks()
			if trackCount > maxAnimatorTracks then
				maxAnimatorTracks = trackCount
			end
		end
	end

	if partCount > CONFIG.LARGE_MAP_PART_THRESHOLD and not Workspace.StreamingEnabled then
		addIssue("WARN", "STREAMING_DISABLED_LARGE_MAP", string.format("Workspace tiene %d BaseParts con StreamingEnabled = false.", partCount))
	end
	if Lighting:FindFirstChildOfClass("Atmosphere") == nil then
		addIssue("WARN", "MISSING_ATMOSPHERE", "Lighting no tiene instancia Atmosphere.")
	end

	if activeHighlights > CONFIG.HIGHLIGHT_ERROR then
		addIssue("ERROR", "HIGHLIGHT_LIMIT_CRITICAL", string.format("%d Highlights activos en Workspace (límite duro del motor: 31).", activeHighlights))
	elseif activeHighlights > CONFIG.HIGHLIGHT_WARN then
		addIssue("WARN", "HIGHLIGHT_LIMIT_HIGH", string.format("%d Highlights activos en Workspace (recomendado <= %d para evitar descarte silencioso).", activeHighlights, CONFIG.HIGHLIGHT_WARN))
	end
	if hotEmitters > 0 then
		addIssue("WARN", "HIGH_RATE_PARTICLE_EMITTERS", string.format("%d ParticleEmitters activos con Rate > %d (preferir pooling + :Emit()).", hotEmitters, CONFIG.HOT_EMITTER_RATE_WARN))
	end
	if vfxCastShadows > 0 then
		addIssue("WARN", "VFX_PARTS_CAST_SHADOW", string.format("%d partes contenedoras de VFX invisibles tienen CastShadow = true.", vfxCastShadows))
	end
	if maxAnimatorTracks > CONFIG.ANIMATOR_TRACKS_WARN then
		addIssue("WARN", "ANIMATOR_TRACK_LEAK_RISK", string.format("Un Animator tiene %d tracks reproduciéndose en simultáneo (revisar caché y Stop()).", maxAnimatorTracks))
	end

	-- 6. Reporte Markdown
	local errorCount = 0
	local warnCount = 0
	for _, iss in ipairs(issues) do
		if iss.severity == "ERROR" then
			errorCount += 1
		else
			warnCount += 1
		end
	end

	local status = if errorCount == 0 then "pass" else "fail"
	local lines = {
		"# Playtest Smoke Telemetry (Harness v2.1)",
		"",
		string.format("- **Resultado automático (`checks.playtest_mcp`):** `%s`", status),
		string.format("- **Contexto:** `%s` | **Ventana:** `%ds` | **Jugador:** `%s`", contextLabel, CONFIG.SAMPLE_SECONDS, playerSummary),
		string.format("- **Frame Time:** `avg=%.1f ms` (~`%.0f FPS`) | `p95=%.1f ms` | `max=%.1f ms` (%d muestras)", avgMs, if avgMs > 0 then 1000 / avgMs else 0, p95Ms, maxMs, #frameMsSamples),
		string.format("- **Memoria Total:** `%.1f MB` | **Instancias:** `%d` | **Workspace BaseParts:** `%d` | **StreamingEnabled:** `%s`", totalMemMb, instanceCount, partCount, tostring(Workspace.StreamingEnabled)),
		string.format("- **VFX & Animaciones:** `Highlights=%d/31` | `HotEmitters(>%d)=%d` | `VFXCastShadow=%d` | `MaxPlayingTracks=%d`", activeHighlights, CONFIG.HOT_EMITTER_RATE_WARN, hotEmitters, vfxCastShadows, maxAnimatorTracks),
		string.format("- **Errores bloqueantes:** `%d` | **Advertencias:** `%d`", errorCount, warnCount),
		"",
	}

	if #issues > 0 then
		table.insert(lines, "## Hallazgos")
		table.insert(lines, "")
		table.insert(lines, "| Severidad | Código | Detalle |")
		table.insert(lines, "| :--- | :--- | :--- |")
		for _, iss in ipairs(issues) do
			table.insert(lines, string.format("| `%s` | `%s` | %s |", iss.severity, iss.code, sanitizeCell(iss.detail)))
		end
		table.insert(lines, "")
	end

	if #runtimeErrors > 0 then
		table.insert(lines, "## Errores de Consola Capturados")
		table.insert(lines, "")
		for i = 1, math.min(CONFIG.MAX_LOG_ITEMS, #runtimeErrors) do
			table.insert(lines, string.format("- `%s`", sanitizeCell(runtimeErrors[i])))
		end
		table.insert(lines, "")
	end

	if #runtimeWarnings > 0 then
		table.insert(lines, "## Warnings de Consola Capturados")
		table.insert(lines, "")
		for i = 1, math.min(CONFIG.MAX_LOG_ITEMS, #runtimeWarnings) do
			table.insert(lines, string.format("- `%s`", sanitizeCell(runtimeWarnings[i])))
		end
		table.insert(lines, "")
	end

	print(table.concat(lines, "\n"))
end

runPlaytestSmoke()