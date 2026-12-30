--!strict
-- .agents/scripts/state.luau
-- CLI atómica para leer/actualizar .agents/state.json (Harness v2.0, Lune 0.8+)
-- Uso:
--   lune run .agents/scripts/state.luau init [--state=.agents/state.json]
--   lune run .agents/scripts/state.luau get <ruta.clave>
--   lune run .agents/scripts/state.luau set <ruta.clave> <valor> [--skill=/build]
--   lune run .agents/scripts/state.luau batch [--skill=/build] clave1=val1 clave2=val2 ...
--   lune run .agents/scripts/state.luau show
--   lune run .agents/scripts/state.luau heartbeat [--project=<id>] [--agent=<rol>] [--skill=/build] [--status=running|blocked|completed|failed] [--milestone="..."] [--summary="..."] [--url=http://localhost:8090]

local datetime = require("@lune/datetime")
local fs = require("@lune/fs")
local net = require("@lune/net")
local process = require("@lune/process")
local serde = require("@lune/serde")

local DEFAULT_STATE_PATH = ".agents/state.json"

local function ensureDir(filePath: string)
	local segments = string.split(filePath, "/")
	if #segments <= 1 then
		return
	end
	local acc = ""
	for i = 1, #segments - 1 do
		acc = if acc == "" then segments[i] else (acc .. "/" .. segments[i])
		if acc ~= "" and not fs.isDir(acc) then
			fs.writeDir(acc)
		end
	end
end

local function detectHarnessVersion(): string
	local candidates = { ".agents/VERSION", "VERSION", "harness-core/VERSION" }
	for _, path in ipairs(candidates) do
		if fs.isFile(path) then
			local raw = string.gsub(fs.readFile(path), "^%s*(.-)%s*$", "%1")
			if raw ~= "" then
				return raw
			end
		end
	end
	return "2.0.0"
end

local function loadState(statePath: string): { [string]: any }
	if not fs.isFile(statePath) then
		return {
			harness_version = detectHarnessVersion(),
			checks = {},
			artifacts = {},
		}
	end
	local ok, decoded = pcall(function()
		return serde.decode("json", fs.readFile(statePath))
	end)
	if not ok or type(decoded) ~= "table" then
		print(string.format("[ERROR] JSON inválido en %s", statePath))
		process.exit(2)
	end
	return decoded :: { [string]: any }
end

local function saveState(statePath: string, state: { [string]: any })
	ensureDir(statePath)
	state.harness_version = detectHarnessVersion()
	state.updated_at = datetime.now():toIsoDate()
	local encoded = serde.encode("json", state, true)
	fs.writeFile(statePath, encoded .. "\n")
end

local function parseTypedValue(raw: string): any
	if raw == "null" or raw == "nil" then
		return nil
	elseif raw == "true" then
		return true
	elseif raw == "false" then
		return false
	end

	local num = tonumber(raw)
	if num ~= nil and tostring(num) == raw then
		return num
	end

	local first = string.sub(raw, 1, 1)
	if first == "{" or first == "[" then
		local ok, decoded = pcall(function()
			return serde.decode("json", raw)
		end)
		if ok then
			return decoded
		end
	end

	return raw
end

local function getByPath(tbl: { [string]: any }, dotPath: string): any
	local curr: any = tbl
	for _, key in ipairs(string.split(dotPath, ".")) do
		if type(curr) ~= "table" then
			return nil
		end
		curr = curr[key]
	end
	return curr
end

local function setByPath(tbl: { [string]: any }, dotPath: string, value: any)
	local keys = string.split(dotPath, ".")
	local curr: { [string]: any } = tbl
	for i = 1, #keys - 1 do
		local k = keys[i]
		if type(curr[k]) ~= "table" then
			curr[k] = {}
		end
		curr = curr[k]
	end
	curr[keys[#keys]] = value
end

-- ============================================================================
-- CLI
-- ============================================================================

local args = process.args
local cmd = args[1]
if cmd == nil then
	print("Uso: lune run .agents/scripts/state.luau <init|get|set|batch|show> [opciones]")
	process.exit(2)
end

local statePath = DEFAULT_STATE_PATH
local skillName: string? = nil
local flags: { [string]: string } = {}
local positional: { string } = {}

for i = 2, #args do
	local arg = args[i]
	if string.sub(arg, 1, 8) == "--state=" then
		statePath = string.sub(arg, 9)
	elseif string.sub(arg, 1, 8) == "--skill=" then
		skillName = string.sub(arg, 9)
		flags.skill = skillName :: string
	elseif string.sub(arg, 1, 2) == "--" then
		local eq = string.find(arg, "=", 1, true)
		if eq ~= nil then
			local k = string.sub(arg, 3, eq - 1)
			local v = string.sub(arg, eq + 1)
			flags[k] = v
		else
			flags[string.sub(arg, 3)] = "true"
		end
	else
		table.insert(positional, arg)
	end
end

local function sendHeartbeat(
	projectId: string,
	agentRole: string,
	skill: string,
	iteration: number,
	milestone: string,
	status: string,
	summary: string,
	baseURL: string
): boolean
	if projectId == "" then
		return false
	end
	local convId = process.env.ANTIGRAVITY_CONVERSATION_ID or ""
	local payload = serde.encode("json", {
		project_id = projectId,
		agent_role = agentRole,
		skill = skill,
		iteration = iteration,
		milestone = milestone,
		status = status,
		summary = summary,
		conversation_id = convId,
	})
	local url = string.gsub(baseURL, "/+$", "") .. "/api/agents/heartbeat"
	local ok, res = pcall(function()
		return net.request({
			url = url,
			method = "POST",
			headers = { ["Content-Type"] = "application/json" },
			body = payload,
		})
	end)
	return ok and res ~= nil and res.ok
end

if cmd == "init" then
	local state = loadState(statePath)
	saveState(statePath, state)
	print(string.format("[state] inicializado %s (v%s)", statePath, tostring(state.harness_version)))
elseif cmd == "show" then
	local state = loadState(statePath)
	print(serde.encode("json", state, true))
elseif cmd == "get" then
	local keyPath = positional[1]
	if keyPath == nil then
		print("[ERROR] Falta <ruta.clave>")
		process.exit(2)
	end
	local state = loadState(statePath)
	local val = getByPath(state, keyPath)
	if val == nil then
		print("null")
	elseif type(val) == "table" then
		print(serde.encode("json", val, true))
	else
		print(tostring(val))
	end
elseif cmd == "set" then
	local keyPath, rawVal = positional[1], positional[2]
	if keyPath == nil or rawVal == nil then
		print("[ERROR] Uso: set <ruta.clave> <valor>")
		process.exit(2)
	end
	local state = loadState(statePath)
	setByPath(state, keyPath, parseTypedValue(rawVal))
	if skillName ~= nil then
		state.updated_by_skill = skillName
	end
	saveState(statePath, state)
	print(string.format("[state] %s = %s", keyPath, rawVal))
elseif cmd == "batch" then
	local state = loadState(statePath)
	local count = 0
	for _, pair in ipairs(positional) do
		local eq = string.find(pair, "=", 1, true)
		if eq ~= nil then
			local k = string.sub(pair, 1, eq - 1)
			local v = string.sub(pair, eq + 1)
			setByPath(state, k, parseTypedValue(v))
			count += 1
		end
	end
	if skillName ~= nil then
		state.updated_by_skill = skillName
	end
	saveState(statePath, state)
	print(string.format("[state] actualizadas %d claves en %s", count, statePath))
	-- Reporte automático no bloqueante a Control Tower si existe project_id
	local projId = flags.project or (if type(state.project_id) == "string" then state.project_id else "")
	if projId ~= "" and skillName ~= nil then
		local baseURL = flags.url or process.env.CONTROL_TOWER_URL or "http://localhost:8090"
		local iter = if type(state.iteration) == "number" then state.iteration else 1
		local status = flags.status or "completed"
		if type(state.pending_gate) == "string" and state.pending_gate ~= "" then
			status = "blocked"
		end
		sendHeartbeat(projId, flags.agent or "", skillName :: string, iter, flags.milestone or "", status, flags.summary or ("Actualizó " .. tostring(count) .. " claves"), baseURL)
	end
elseif cmd == "heartbeat" then
	local state = loadState(statePath)
	local projId = flags.project or (if type(state.project_id) == "string" then state.project_id else "")
	local baseURL = flags.url or process.env.CONTROL_TOWER_URL or "http://localhost:8090"
	local iter = tonumber(flags.iteration or "") or (if type(state.iteration) == "number" then state.iteration else 1)
	local status = flags.status or "running"
	local ok = sendHeartbeat(
		projId,
		flags.agent or "",
		flags.skill or (skillName or ""),
		iter,
		flags.milestone or "",
		status,
		flags.summary or "",
		baseURL
	)
	if ok then
		print(string.format("[heartbeat] %s -> %s (%s)", projId, status, baseURL))
	else
		print(string.format("[heartbeat] omitido (Control Tower no disponible en %s)", baseURL))
	end
else
	print(string.format("[ERROR] Subcomando desconocido: %s", cmd))
	process.exit(2)
end