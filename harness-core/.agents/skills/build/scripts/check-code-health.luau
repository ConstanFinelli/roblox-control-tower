--!strict
-- .agents/skills/build/scripts/check-code-health.luau
-- Validador determinístico de salud, escalabilidad y rendimiento Luau (Harness v1.4, Lune 0.8+)
-- Uso: lune run .agents/skills/build/scripts/check-code-health.luau [--src=src] [--out=docs/qa/code-health.md] [--warn=300] [--max=450] [--legacy]

local fs = require("@lune/fs")
local process = require("@lune/process")

type Issue = {
	severity: "ERROR" | "WARN",
	code: string,
	file: string,
	line: number,
	message: string,
}

type FileMetric = {
	path: string,
	totalLines: number,
	codeLines: number,
	isDataFile: boolean,
	hasStrict: boolean,
	maxFnLines: number,
	maxFnName: string,
}

local DATA_FILE_EXACT: { [string]: boolean } = {
	["Types.luau"] = true,
	["DataSchema.luau"] = true,
	["Catalog.luau"] = true,
	["UIAssetCatalog.luau"] = true,
	["MapBlueprint.luau"] = true,
	["SoundCatalog.luau"] = true,
	["AnimationCatalog.luau"] = true,
	["MonetizationIds.luau"] = true,
}

local DATA_WARN_LINES = 800
local MAX_FUNCTION_LINES = 90
local FRAME_LOOKAHEAD_LINES = 35

-- ============================================================================
-- CLI Args
-- ============================================================================

local function parseArgs(args: { string }): (string, string, number, number, boolean)
	local srcDir = "src"
	local outPath = "docs/qa/code-health.md"
	local warnLines = 300
	local maxLines = 450
	local isLegacy = false

	for _, arg in ipairs(args) do
		if arg == "--legacy" then
			isLegacy = true
		elseif string.sub(arg, 1, 6) == "--src=" then
			srcDir = string.sub(arg, 7)
		elseif string.sub(arg, 1, 6) == "--out=" then
			outPath = string.sub(arg, 7)
		elseif string.sub(arg, 1, 7) == "--warn=" then
			warnLines = tonumber(string.sub(arg, 8)) or warnLines
		elseif string.sub(arg, 1, 6) == "--max=" then
			maxLines = tonumber(string.sub(arg, 7)) or maxLines
		end
	end

	return srcDir, outPath, warnLines, maxLines, isLegacy
end

-- ============================================================================
-- Utilidades de Archivos & Preprocesado de Comentarios/Strings
-- ============================================================================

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

local function collectLuauFiles(dir: string, out: { string })
	if not fs.isDir(dir) then
		return
	end
	local entries = fs.readDir(dir)
	table.sort(entries)
	for _, entry in ipairs(entries) do
		local fullPath = dir .. "/" .. entry
		if fs.isDir(fullPath) then
			collectLuauFiles(fullPath, out)
		elseif fs.isFile(fullPath) and string.sub(entry, -5) == ".luau" then
			table.insert(out, fullPath)
		end
	end
end

local function isDataDeclarativeFile(path: string): boolean
	local segments = string.split(path, "/")
	local fileName = segments[#segments] or path
	if DATA_FILE_EXACT[fileName] then
		return true
	end
	if string.sub(fileName, -11) == "Config.luau" or string.sub(fileName, -9) == "Data.luau" then
		return true
	end
	for _, seg in ipairs(segments) do
		if seg == "Config" or seg == "Data" then
			return true
		end
	end
	return false
end

-- Elimina comentarios (-- y --[[ ]]) y vacía contenido de literales string preservando saltos de línea
local function sanitizeSourceLines(source: string): { string }
	local normalized = string.gsub(source, "\r\n", "\n")
	local n = #normalized
	local out = table.create(n)
	local i = 1

	local function matchLongBracket(pos: number): number?
		if string.sub(normalized, pos, pos) ~= "[" then
			return nil
		end
		local j = pos + 1
		while j <= n and string.sub(normalized, j, j) == "=" do
			j += 1
		end
		if j <= n and string.sub(normalized, j, j) == "[" then
			return j - pos - 1
		end
		return nil
	end

	while i <= n do
		local ch = string.sub(normalized, i, i)
		local nextCh = string.sub(normalized, i + 1, i + 1)

		-- Comentarios
		if ch == "-" and nextCh == "-" then
			local eqCount = matchLongBracket(i + 2)
			if eqCount ~= nil then
				local closePat = "]" .. string.rep("=", eqCount) .. "]"
				i += 4 + eqCount
				while i <= n do
					if string.sub(normalized, i, i + #closePat - 1) == closePat then
						i += #closePat
						break
					end
					if string.sub(normalized, i, i) == "\n" then
						table.insert(out, "\n")
					end
					i += 1
				end
			else
				i += 2
				while i <= n and string.sub(normalized, i, i) ~= "\n" do
					i += 1
				end
			end
		-- Strings largos [[ ... ]]
		elseif ch == "[" and matchLongBracket(i) ~= nil then
			local eqCount = matchLongBracket(i) :: number
			local closePat = "]" .. string.rep("=", eqCount) .. "]"
			table.insert(out, '""')
			i += 2 + eqCount
			while i <= n do
				if string.sub(normalized, i, i + #closePat - 1) == closePat then
					i += #closePat
					break
				end
				if string.sub(normalized, i, i) == "\n" then
					table.insert(out, "\n")
				end
				i += 1
			end
		-- Strings cortos "..." o '...'
		elseif ch == '"' or ch == "'" then
			local quote = ch
			table.insert(out, quote)
			i += 1
			while i <= n do
				local c = string.sub(normalized, i, i)
				if c == "\\" then
					i += 2
				elseif c == quote then
					table.insert(out, quote)
					i += 1
					break
				elseif c == "\n" then
					table.insert(out, "\n")
					i += 1
					break
				else
					i += 1
				end
			end
		else
			table.insert(out, ch)
			i += 1
		end
	end

	return string.split(table.concat(out), "\n")
end

local VFX_CLASSES = { "ParticleEmitter", "Beam", "Trail", "Highlight" }

local function checkVfxAnimAndNet(
	relPath: string,
	rawLines: { string },
	sanitizedLines: { string },
	issues: { Issue }
)
	local function addIssue(severity: "ERROR" | "WARN", code: string, lineNum: number, message: string)
		table.insert(issues, {
			severity = severity,
			code = code,
			file = relPath,
			line = lineNum,
			message = message,
		})
	end

	local isServer = string.find(relPath, "ServerScriptService/", 1, true) ~= nil
	local isCatalog = string.find(relPath, "Catalog%.luau$") ~= nil
	local inRunLoopDepth = 0

	for lineNum, sanitized in ipairs(sanitizedLines) do
		local hasCode = string.match(sanitized, "%S") ~= nil
		local lowerSanitized = string.lower(sanitized)
		local rawNoComment = string.gsub(rawLines[lineNum] or "", "%-%-.*$", "")

		-- 1. Humanoid:LoadAnimation deprecado (chequeado sobre sanitized para ignorar strings/comentarios)
		if string.find(lowerSanitized, "humanoid:loadanimation%s*%(") then
			addIssue(
				"ERROR",
				"DEPRECATED_LOAD_ANIMATION",
				lineNum,
				"Usar Animator:LoadAnimation() y cachear el AnimationTrack en lugar de Humanoid:LoadAnimation()."
			)
		end

		-- 2. VFX creados en el servidor (sobre rawNoComment solo si la línea tiene código real)
		if isServer and hasCode then
			for _, cls in ipairs(VFX_CLASSES) do
				if string.find(rawNoComment, 'Instance%.new%s*%(%s*["\']' .. cls .. '["\']') then
					addIssue(
						"ERROR",
						"SERVER_SIDE_VFX",
						lineNum,
						string.format("Prohibido instanciar %s en ServerScriptService/; replicar señal liviana al cliente.", cls)
					)
				end
			end
		end

		-- 3. FireAllClients dentro de Heartbeat/Stepped/PreSimulation
		if
			string.find(sanitized, "Heartbeat%s*:%s*Connect")
			or string.find(sanitized, "Stepped%s*:%s*Connect")
			or string.find(sanitized, "PreSimulation%s*:%s*Connect")
		then
			inRunLoopDepth = 1
		elseif inRunLoopDepth > 0 then
			if string.find(sanitized, ":FireAllClients%s*%(") then
				addIssue(
					"WARN",
					"HEARTBEAT_FIREALLCLIENTS",
					lineNum,
					"FireAllClients dentro de loop de frame; usar batching (10-20 Hz) + UnreliableRemoteEvent o buffer."
				)
			end
			if string.match(sanitized, "^%s*end%)") then
				inRunLoopDepth = 0
			end
		end

		-- 4. Asset IDs hardcodeados fuera de Assets/*Catalog.luau
		if not isCatalog and hasCode and string.find(rawNoComment, "rbxassetid://%d+") then
			addIssue(
				"WARN",
				"HARDCODED_ASSET_ID",
				lineNum,
				"Centralizar rbxassetid:// en src/ReplicatedStorage/Assets/*Catalog.luau."
			)
		end
	end
end

-- Heurística ligera de longitud máxima de funciones top-level / métodos
local function estimateMaxFunctionLength(codeLines: { string }): (number, string, number)
	local maxLen = 0
	local maxName = ""
	local maxStartLine = 0

	local inFn = false
	local fnStart = 0
	local fnName = ""
	local depth = 0

	for idx, rawLine in ipairs(codeLines) do
		local padded = " " .. rawLine .. " "

		if not inFn then
			local matchedName = string.match(rawLine, "^%s*local%s+function%s+([%w_%.%:]+)%s*%(")
				or string.match(rawLine, "^%s*function%s+([%w_%.%:]+)%s*%(")
			if matchedName ~= nil then
				inFn = true
				fnStart = idx
				fnName = matchedName
				depth = 0
			end
		end

		if inFn then
			for _ in string.gmatch(padded, "[^%w_]function[^%w_]") do
				depth += 1
			end
			for _ in string.gmatch(padded, "[^%w_]then[^%w_]") do
				depth += 1
			end
			for _ in string.gmatch(padded, "[^%w_]do[^%w_]") do
				depth += 1
			end
			for _ in string.gmatch(padded, "[^%w_]end[^%w_]") do
				depth -= 1
			end

			if depth <= 0 then
				local len = idx - fnStart + 1
				if len > maxLen then
					maxLen = len
					maxName = fnName
					maxStartLine = fnStart
				end
				inFn = false
			end
		end
	end

	return maxLen, maxName, maxStartLine
end

-- ============================================================================
-- Auditoría por Archivo
-- ============================================================================

local function auditFile(
	path: string,
	warnLines: number,
	maxLines: number,
	isLegacy: boolean,
	issues: { Issue }
): FileMetric
	local function addIssue(severity: "ERROR" | "WARN", code: string, lineNum: number, message: string)
		table.insert(issues, {
			severity = severity,
			code = code,
			file = path,
			line = lineNum,
			message = message,
		})
	end

	local source = fs.readFile(path)
	local normalized = string.gsub(source, "\r\n", "\n")
	local rawLines = string.split(normalized, "\n")
	local sanitizedLines = sanitizeSourceLines(normalized)

	local totalLines = #rawLines
	local nonEmptyCodeLines = 0
	for _, ln in ipairs(sanitizedLines) do
		if string.match(ln, "%S") ~= nil then
			nonEmptyCodeLines += 1
		end
	end

	local firstLine = rawLines[1] or ""
	local hasStrict = string.match(firstLine, "^%-%-!strict%s*$") ~= nil
	local isDataFile = isDataDeclarativeFile(path)

	-- 1. --!strict obligatorio
	if not hasStrict then
		addIssue("ERROR", "MISSING_STRICT", 1, "Falta '--!strict' en la línea 1.")
	end

	-- 2. Presupuesto de líneas
	if isDataFile then
		if totalLines > DATA_WARN_LINES then
			addIssue("WARN", "LARGE_DATA_FILE", totalLines, string.format("Archivo declarativo muy grande (%d líneas > %d). Considerar dividir por dominio.", totalLines, DATA_WARN_LINES))
		end
	else
		if totalLines > maxLines then
			addIssue(
				if isLegacy then "WARN" else "ERROR",
				"FILE_TOO_LARGE",
				totalLines,
				string.format("Archivo excede el tope de escalabilidad (%d líneas > %d). Dividir con /refactor-audit.", totalLines, maxLines)
			)
		elseif totalLines > warnLines then
			addIssue("WARN", "FILE_GROWING_LARGE", totalLines, string.format("Archivo acercándose al límite (%d líneas > %d). Planificar extracción de submódulos.", totalLines, warnLines))
		end
	end

	-- 3. Longitud máxima de función
	local maxFnLines, maxFnName, maxFnLine = estimateMaxFunctionLength(sanitizedLines)
	if not isDataFile and maxFnLines > MAX_FUNCTION_LINES then
		addIssue("WARN", "LONG_FUNCTION", maxFnLine, string.format("Función '%s' tiene ~%d líneas (recomendado <= %d).", maxFnName, maxFnLines, MAX_FUNCTION_LINES))
	end

	-- 4. Escaneo línea a línea de APIs deprecadas, seguridad API y rendimiento
	local hasFrameConnect = false
	local firstFrameLine = 0
	local hasCleanupPattern = false

	for idx, codeLine in ipairs(sanitizedLines) do
		local padded = " " .. codeLine .. " "

		if
			string.find(padded, ":Disconnect%s*%(")
			or string.find(padded, "Trove")
			or string.find(padded, "Janitor")
			or string.find(padded, "Maid")
			or string.find(padded, "cleanup")
		then
			hasCleanupPattern = true
		end

		-- APIs deprecadas
		if string.find(padded, "[^%w_%.%:]wait%s*%(") then
			addIssue("ERROR", "DEPRECATED_WAIT", idx, "Uso de wait() deprecado (usar task.wait()).")
		end
		if string.find(padded, "[^%w_%.%:]spawn%s*%(") then
			addIssue("ERROR", "DEPRECATED_SPAWN", idx, "Uso de spawn() deprecado (usar task.spawn()).")
		end
		if string.find(padded, "[^%w_%.%:]delay%s*%(") then
			addIssue("ERROR", "DEPRECATED_DELAY", idx, "Uso de delay() deprecado (usar task.delay()).")
		end
		if string.find(padded, "BodyVelocity") or string.find(padded, "BodyPosition") or string.find(padded, "LoadLibrary") then
			addIssue("ERROR", "DEPRECATED_INSTANCE_API", idx, "Uso de BodyVelocity/BodyPosition/LoadLibrary prohibido.")
		end

		-- Estado global oculto
		if string.find(padded, "[^%w_%.%:]_G[^%w_]") or string.find(padded, "[^%w_%.%:]shared%s*[%.%[]") then
			addIssue("ERROR", "GLOBAL_STATE", idx, "Uso de _G o shared prohibido (usar módulos require explícitos).")
		end

		-- PluginSecurity / 3D runtime
		if string.find(padded, "%.RenderFidelity%s*=") then
			addIssue("ERROR", "RENDER_FIDELITY_RUNTIME", idx, "Escritura de MeshPart.RenderFidelity en runtime (propiedad PluginSecurity).")
		end
		if string.find(padded, "PreciseConvexDecomposition") then
			addIssue("WARN", "PRECISE_COLLISION_CODE", idx, "Referencia a PreciseConvexDecomposition en código (verificar que no se aplique a props decorativos).")
		end

		-- Higiene en loops por frame
		if
			string.find(padded, "%.Heartbeat%s*:%s*Connect")
			or string.find(padded, "%.RenderStepped%s*:%s*Connect")
			or string.find(padded, "%.Stepped%s*:%s*Connect")
		then
			if not hasFrameConnect then
				hasFrameConnect = true
				firstFrameLine = idx
			end
			local limit = math.min(#sanitizedLines, idx + FRAME_LOOKAHEAD_LINES)
			for j = idx, limit do
				local inner = sanitizedLines[j]
				if string.find(inner, ":GetDescendants%s*%(") then
					addIssue("WARN", "GET_DESCENDANTS_IN_FRAME", j, "Llamada a GetDescendants() dentro de callback de frame (cachear instancias).")
					break
				end
				if string.find(inner, "Instance%.new%s*%(") then
					addIssue("WARN", "INSTANCE_NEW_IN_FRAME", j, "Instance.new() dentro de callback de frame (considerar pooling/caché).")
					break
				end
			end
		end
	end

	if hasFrameConnect and not hasCleanupPattern then
		addIssue("WARN", "UNMANAGED_FRAME_CONNECTION", firstFrameLine, "Conexión a RunService sin patrón visible de :Disconnect() / Trove / Janitor / cleanup().")
	end

	checkVfxAnimAndNet(path, rawLines, sanitizedLines, issues)

	return {
		path = path,
		totalLines = totalLines,
		codeLines = nonEmptyCodeLines,
		isDataFile = isDataFile,
		hasStrict = hasStrict,
		maxFnLines = maxFnLines,
		maxFnName = maxFnName,
	}
end

-- ============================================================================
-- Ejecución y Reporte Markdown
-- ============================================================================

local srcDir, outPath, warnLines, maxLines, isLegacy = parseArgs(process.args)

if not fs.isDir(srcDir) then
	print(string.format("[ERROR] No se encontró el directorio fuente: %s", srcDir))
	process.exit(2)
end

local files: { string } = {}
collectLuauFiles(srcDir, files)

local issues: { Issue } = {}
local metrics: { FileMetric } = {}
local strictCount = 0

for _, filePath in ipairs(files) do
	local metric = auditFile(filePath, warnLines, maxLines, isLegacy, issues)
	if metric.hasStrict then
		strictCount += 1
	end
	table.insert(metrics, metric)
end

local errorCount = 0
local warnCount = 0
local deprecatedErrorCount = 0

for _, iss in ipairs(issues) do
	if iss.severity == "ERROR" then
		errorCount += 1
		if
			iss.code == "DEPRECATED_WAIT"
			or iss.code == "DEPRECATED_SPAWN"
			or iss.code == "DEPRECATED_DELAY"
			or iss.code == "DEPRECATED_INSTANCE_API"
			or iss.code == "DEPRECATED_LOAD_ANIMATION"
		then
			deprecatedErrorCount += 1
		end
	else
		warnCount += 1
	end
end

table.sort(metrics, function(a, b)
	return a.totalLines > b.totalLines
end)

local status = if errorCount == 0 then "pass" else "fail"
local lines: { string } = {
	"# Code Health & Scalability Report (Harness v1.4)",
	"",
	string.format("- **Resultado (`checks.code_health`):** `%s`", status),
	string.format("- **Modo Legacy:** `%s` | **Umbrales:** `WARN > %d` / `ERROR > %d` líneas", tostring(isLegacy), warnLines, maxLines),
	string.format("- **Archivos `.luau`:** `%d` | **`--!strict` (`checks.strict_scripts`):** `%d/%d`", #files, strictCount, #files),
	string.format("- **APIs deprecadas (`checks.deprecated_api_scan`):** `%s` (`%d` hallazgos)", if deprecatedErrorCount == 0 then "pass" else "fail", deprecatedErrorCount),
	string.format("- **Errores bloqueantes:** `%d` | **Advertencias:** `%d`", errorCount, warnCount),
	"",
	"## Top 10 Archivos Más Grandes (Candidatos a `/refactor-audit`)",
	"",
	"| Archivo | Líneas Totales | Líneas Código | Tipo | Función Más Larga | Estado |",
	"| :--- | ---: | ---: | :--- | :--- | :--- |",
}

local topN = math.min(10, #metrics)
for i = 1, topN do
	local m = metrics[i]
	local kind = if m.isDataFile then "Declarativo" else "Lógica"
	local fnInfo = if m.maxFnLines > 0 then string.format("`%s` (~%d)", m.maxFnName, m.maxFnLines) else "-"
	local state = if m.isDataFile
		then (if m.totalLines > DATA_WARN_LINES then "WARN" else "OK")
		elseif m.totalLines > maxLines then (if isLegacy then "WARN (legacy)" else "FAIL")
		elseif m.totalLines > warnLines then "WARN"
		else "OK"
	table.insert(lines, string.format("| `%s` | %d | %d | %s | %s | `%s` |", m.path, m.totalLines, m.codeLines, kind, fnInfo, state))
end

table.insert(lines, "")
table.insert(lines, "## Hallazgos Detallados")
table.insert(lines, "")

if #issues == 0 then
	table.insert(lines, "Sin hallazgos. Todos los archivos cumplen `--!strict`, límites de tamaño e higiene de rendimiento.")
else
	table.insert(lines, "| Severidad | Código | Archivo:Línea | Detalle |")
	table.insert(lines, "| :--- | :--- | :--- | :--- |")
	for _, iss in ipairs(issues) do
		table.insert(lines, string.format("| `%s` | `%s` | `%s:%d` | %s |", iss.severity, iss.code, iss.file, iss.line, iss.message))
	end
end

ensureDir(outPath)
fs.writeFile(outPath, table.concat(lines, "\n") .. "\n")

print(
	string.format(
		"[code-health] %s | legacy=%s strict=%d/%d errors=%d warnings=%d -> %s",
		string.upper(status),
		tostring(isLegacy),
		strictCount,
		#files,
		errorCount,
		warnCount,
		outPath
	)
)
process.exit(if errorCount == 0 then 0 else 1)