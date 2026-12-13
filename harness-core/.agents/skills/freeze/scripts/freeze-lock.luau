--!strict
-- .agents/skills/freeze/scripts/freeze-lock.luau
-- Sellado y verificación SHA-256 de contratos congelados (Harness v2.0, Lune 0.8+)
-- Uso:
--   lune run .agents/skills/freeze/scripts/freeze-lock.luau lock [--state=.agents/state.json]
--   lune run .agents/skills/freeze/scripts/freeze-lock.luau verify [--state=.agents/state.json] [--allow-unfrozen]

local datetime = require("@lune/datetime")
local fs = require("@lune/fs")
local process = require("@lune/process")
local serde = require("@lune/serde")

local REQUIRED_CONTRACTS = {
	"src/ReplicatedStorage/Types.luau",
	"src/ReplicatedStorage/Remotes.luau",
	"src/ReplicatedStorage/DataSchema.luau",
}

local OPTIONAL_CONTRACTS = {
	"src/ServerScriptService/Bootstrap.server.luau",
	"src/StarterPlayerScripts/Bootstrap.client.luau",
	"default.project.json",
	"docs/architecture/interfaces.md",
}

-- ============================================================================
-- SHA-256 puro en Luau (sin dependencias externas)
-- ============================================================================

local SHA256_K = {
	0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
	0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
	0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
	0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
	0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
	0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
	0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
	0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
}

local function sha256Hex(msg: string): string
	local band, bxor, bnot, rrotate, rshift = bit32.band, bit32.bxor, bit32.bnot, bit32.rrotate, bit32.rshift
	local len = #msg
	local bitLen = len * 8
	local zeroCount = (56 - ((len + 1) % 64)) % 64

	local hi = math.floor(bitLen / 4294967296)
	local lo = bitLen % 4294967296
	local lenBytes = string.char(
		bit32.extract(hi, 24, 8),
		bit32.extract(hi, 16, 8),
		bit32.extract(hi, 8, 8),
		bit32.extract(hi, 0, 8),
		bit32.extract(lo, 24, 8),
		bit32.extract(lo, 16, 8),
		bit32.extract(lo, 8, 8),
		bit32.extract(lo, 0, 8)
	)

	local padded = msg .. "\x80" .. string.rep("\0", zeroCount) .. lenBytes

	local h0, h1, h2, h3 = 0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a
	local h4, h5, h6, h7 = 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19
	local w = table.create(64, 0)

	for chunkStart = 1, #padded, 64 do
		for i = 1, 16 do
			local off = chunkStart + (i - 1) * 4
			local b1, b2, b3, b4 = string.byte(padded, off, off + 3)
			w[i] = b1 * 16777216 + b2 * 65536 + b3 * 256 + b4
		end
		for i = 17, 64 do
			local s0 = bxor(rrotate(w[i - 15], 7), rrotate(w[i - 15], 18), rshift(w[i - 15], 3))
			local s1 = bxor(rrotate(w[i - 2], 17), rrotate(w[i - 2], 19), rshift(w[i - 2], 10))
			w[i] = band(w[i - 16] + s0 + w[i - 7] + s1, 0xFFFFFFFF)
		end

		local a, b, c, d, e, f, g, h = h0, h1, h2, h3, h4, h5, h6, h7
		for i = 1, 64 do
			local S1 = bxor(rrotate(e, 6), rrotate(e, 11), rrotate(e, 25))
			local ch = bxor(band(e, f), band(bnot(e), g))
			local temp1 = band(h + S1 + ch + SHA256_K[i] + w[i], 0xFFFFFFFF)
			local S0 = bxor(rrotate(a, 2), rrotate(a, 13), rrotate(a, 22))
			local maj = bxor(band(a, b), band(a, c), band(b, c))
			local temp2 = band(S0 + maj, 0xFFFFFFFF)

			h = g
			g = f
			f = e
			e = band(d + temp1, 0xFFFFFFFF)
			d = c
			c = b
			b = a
			a = band(temp1 + temp2, 0xFFFFFFFF)
		end

		h0 = band(h0 + a, 0xFFFFFFFF)
		h1 = band(h1 + b, 0xFFFFFFFF)
		h2 = band(h2 + c, 0xFFFFFFFF)
		h3 = band(h3 + d, 0xFFFFFFFF)
		h4 = band(h4 + e, 0xFFFFFFFF)
		h5 = band(h5 + f, 0xFFFFFFFF)
		h6 = band(h6 + g, 0xFFFFFFFF)
		h7 = band(h7 + h, 0xFFFFFFFF)
	end

	return string.format("%08x%08x%08x%08x%08x%08x%08x%08x", h0, h1, h2, h3, h4, h5, h6, h7)
end

local function hashNormalizedFile(path: string): string
	local normalized = string.gsub(fs.readFile(path), "\r\n", "\n")
	return sha256Hex(normalized)
end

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

local function loadState(statePath: string): { [string]: any }
	if not fs.isFile(statePath) then
		return { checks = {}, artifacts = {} }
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
	state.updated_at = datetime.now():toIsoDate()
	fs.writeFile(statePath, serde.encode("json", state, true) .. "\n")
end

-- ============================================================================
-- Comandos: lock / verify
-- ============================================================================

local args = process.args
local cmd = args[1]
local statePath = ".agents/state.json"
local allowUnfrozen = false

for i = 2, #args do
	local arg = args[i]
	if string.sub(arg, 1, 8) == "--state=" then
		statePath = string.sub(arg, 9)
	elseif arg == "--allow-unfrozen" then
		allowUnfrozen = true
	end
end

if cmd == "lock" then
	local missing: { string } = {}
	local nonStrict: { string } = {}
	local hashes: { [string]: string } = {}

	for _, path in ipairs(REQUIRED_CONTRACTS) do
		if not fs.isFile(path) then
			table.insert(missing, path)
		else
			local raw = string.gsub(fs.readFile(path), "\r\n", "\n")
			local firstLine = string.split(raw, "\n")[1] or ""
			if string.match(firstLine, "^%-%-!strict%s*$") == nil then
				table.insert(nonStrict, path)
			end
			hashes[path] = sha256Hex(raw)
		end
	end

	for _, path in ipairs(OPTIONAL_CONTRACTS) do
		if fs.isFile(path) then
			local raw = string.gsub(fs.readFile(path), "\r\n", "\n")
			if string.sub(path, -5) == ".luau" then
				local firstLine = string.split(raw, "\n")[1] or ""
				if string.match(firstLine, "^%-%-!strict%s*$") == nil then
					table.insert(nonStrict, path)
				end
			end
			hashes[path] = sha256Hex(raw)
		end
	end

	if #missing > 0 then
		print("[freeze-lock] FAIL — Faltan contratos obligatorios:")
		for _, m in ipairs(missing) do
			print("  - " .. m)
		end
		process.exit(1)
	end

	if #nonStrict > 0 then
		print("[freeze-lock] FAIL — Contratos .luau sin '--!strict' en línea 1:")
		for _, ns in ipairs(nonStrict) do
			print("  - " .. ns)
		end
		process.exit(1)
	end

	-- Extraer SCHEMA_VERSION de DataSchema.luau si está declarado
	local schemaRaw = fs.readFile("src/ReplicatedStorage/DataSchema.luau")
	local schemaVerStr = string.match(schemaRaw, "SCHEMA_VERSION%s*=%s*(%d+)")
	local schemaVersion = if schemaVerStr ~= nil then tonumber(schemaVerStr) else nil

	local state = loadState(statePath)
	state.contracts_frozen = true
	state.contract_hashes = hashes
	if schemaVersion ~= nil then
		state.schema_version = schemaVersion
	end
	if type(state.checks) ~= "table" then
		state.checks = {}
	end
	state.checks.contracts_integrity = "pass"
	state.updated_by_skill = "/freeze"
	saveState(statePath, state)

	local lockedCount = 0
	for _ in pairs(hashes) do
		lockedCount += 1
	end
	print(string.format("[freeze-lock] LOCKED %d archivos (SCHEMA_VERSION=%s) -> %s", lockedCount, tostring(schemaVersion or "n/a"), statePath))
	process.exit(0)
elseif cmd == "verify" then
	local state = loadState(statePath)
	local hashes = state.contract_hashes
	if state.contracts_frozen ~= true or type(hashes) ~= "table" then
		if allowUnfrozen then
			print("[freeze-lock] WARN — Contratos aún no congelados (--allow-unfrozen activo).")
			process.exit(0)
		end
		print("[freeze-lock] FAIL — No existe sellado de contratos en " .. statePath .. ". Ejecuta '/freeze' primero.")
		process.exit(1)
	end

	local drifts: { string } = {}
	local verifiedCount = 0
	for path, expectedHash in pairs(hashes :: { [string]: string }) do
		if not fs.isFile(path) then
			table.insert(drifts, string.format("ELIMINADO: %s", path))
		else
			local actualHash = hashNormalizedFile(path)
			if actualHash ~= expectedHash then
				table.insert(drifts, string.format("MODIFICADO: %s (esperado %s..., actual %s...)", path, string.sub(expectedHash, 1, 12), string.sub(actualHash, 1, 12)))
			else
				verifiedCount += 1
			end
		end
	end

	if type(state.checks) ~= "table" then
		state.checks = {}
	end

	if #drifts > 0 then
		state.checks.contracts_integrity = "fail"
		saveState(statePath, state)
		print("[freeze-lock] FAIL — Violación de contratos congelados:")
		for _, d in ipairs(drifts) do
			print("  - " .. d)
		end
		process.exit(1)
	end

	state.checks.contracts_integrity = "pass"
	saveState(statePath, state)
	print(string.format("[freeze-lock] PASS — %d contratos íntegros sin modificaciones.", verifiedCount))
	process.exit(0)
else
	print("Uso: lune run .agents/skills/freeze/scripts/freeze-lock.luau <lock|verify> [--state=.agents/state.json] [--allow-unfrozen]")
	process.exit(2)
end