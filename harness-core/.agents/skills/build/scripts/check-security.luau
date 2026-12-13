--!strict
-- .agents/skills/build/scripts/check-security.luau
-- Auditoría estática de seguridad, Remotes y monetización (Harness v2.0, Lune 0.8+)
-- Uso: lune run .agents/skills/build/scripts/check-security.luau [--src=src] [--out=docs/qa/security-audit.md] [--legacy]

local fs = require("@lune/fs")
local process = require("@lune/process")

type Issue = {
	severity: "ERROR" | "WARN",
	code: string,
	file: string,
	line: number,
	message: string,
}

local HANDLER_SCAN_WINDOW = 45

local function parseArgs(args: { string }): (string, string, boolean)
	local srcDir = "src"
	local outPath = "docs/qa/security-audit.md"
	local isLegacy = false

	for _, arg in ipairs(args) do
		if arg == "--legacy" then
			isLegacy = true
		elseif string.sub(arg, 1, 6) == "--src=" then
			srcDir = string.sub(arg, 7)
		elseif string.sub(arg, 1, 6) == "--out=" then
			outPath = string.sub(arg, 7)
		end
	end

	return srcDir, outPath, isLegacy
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

-- Elimina comentarios y literales string preservando saltos de línea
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

local function isServerFile(path: string): boolean
	return string.find(path, "/ServerScriptService/", 1, true) ~= nil
		or string.sub(path, -12) == ".server.luau"
end

local function isClientFile(path: string): boolean
	return string.find(path, "/StarterPlayerScripts/", 1, true) ~= nil
		or string.find(path, "/StarterGui/", 1, true) ~= nil
		or string.sub(path, -12) == ".client.luau"
end

local function auditFile(path: string, isLegacy: boolean, issues: { Issue }): number
	local function addIssue(severity: "ERROR" | "WARN", code: string, lineNum: number, message: string)
		table.insert(issues, {
			severity = severity,
			code = code,
			file = path,
			line = lineNum,
			message = message,
		})
	end

	local raw = string.gsub(fs.readFile(path), "\r\n", "\n")
	local rawLines = string.split(raw, "\n")
	local codeLines = sanitizeSourceLines(raw)
	local fullCode = table.concat(codeLines, "\n")
	local remoteCount = 0

	-- 1. Secretos hardcodeados (sobre rawLines, antes de limpiar strings)
	for idx, rawLine in ipairs(rawLines) do
		if
			string.find(rawLine, "Bearer%s+[%w%-_%.]+")
			or string.find(rawLine, "sk%-[%w%-_]+")
			or string.find(string.lower(rawLine), "forgegui[_%-]?api[_%-]?key%s*=%s*[\"'][^\"']+[\"']")
			or string.find(string.lower(rawLine), "x%-api%-key[\"']?%s*=%s*[\"'][^\"']+[\"']")
		then
			addIssue("ERROR", "HARDCODED_SECRET", idx, "Posible API key o token secreto hardcodeado en código fuente.")
		end
	end

	-- 2. Prohibiciones globales de seguridad
	for idx, line in ipairs(codeLines) do
		local padded = " " .. line .. " "
		if string.find(padded, "[^%w_%.%:]loadstring%s*%(") then
			addIssue("ERROR", "FORBIDDEN_LOADSTRING", idx, "Uso de loadstring() prohibido por seguridad.")
		end
		if string.find(padded, "[^%w_%.%:]require%s*%(%s*%d+%s*%)") then
			addIssue("ERROR", "FORBIDDEN_NUMERIC_REQUIRE", idx, "require(<AssetId numérico>) prohibido (riesgo de backdoor/supply-chain).")
		end
	end

	-- 3. Violaciones de autoridad en cliente
	if isClientFile(path) then
		for idx, line in ipairs(codeLines) do
			if string.find(line, "DataStoreService") then
				addIssue("ERROR", "CLIENT_DATASTORE_REF", idx, "Referencia a DataStoreService en código cliente.")
			end
			if string.find(line, "ServerScriptService") then
				addIssue("ERROR", "CLIENT_SERVER_SCRIPT_REF", idx, "Referencia a ServerScriptService en código cliente.")
			end
		end
	end

	-- 4. Auditoría de Remotes en todo el servidor (Gameplay, Economy, World, etc.)
	if isServerFile(path) then
		local remoteSeverity: "ERROR" | "WARN" = if isLegacy then "WARN" else "ERROR"

		for idx, line in ipairs(codeLines) do
			local isEvent = string.find(line, "%.OnServerEvent%s*:%s*Connect") ~= nil
			local isInvoke = string.find(line, "%.OnServerInvoke%s*=") ~= nil

			if isEvent or isInvoke then
				remoteCount += 1
				local prevRaw = rawLines[idx - 1] or ""
				local currRaw = rawLines[idx] or ""
				local allowNoArgs = string.find(prevRaw .. currRaw, "@security%-allow:%s*no%-args") ~= nil

				-- Ventana de inspección del handler (o del archivo si delega a una función nombrada)
				local windowEnd = math.min(#codeLines, idx + HANDLER_SCAN_WINDOW)
				local snippetParts: { string } = {}
				for j = idx, windowEnd do
					table.insert(snippetParts, codeLines[j])
				end
				local windowText = table.concat(snippetParts, "\n")

				-- Si conecta una función delegada (ej. OnServerEvent:Connect(handleBuy)), revisar también todo el módulo
				local isInlineFn = string.find(line, "function%s*%(") ~= nil
				local scopeText = if isInlineFn then windowText else fullCode

				local hasRateLimit = string.find(scopeText, "checkRateLimit") ~= nil
					or string.find(scopeText, "RateLimit") ~= nil
				local hasTypeCheck = string.find(scopeText, "typeof%s*%(") ~= nil
					or string.find(scopeText, "sanitize") ~= nil
					or string.find(scopeText, "validate") ~= nil

				if not hasRateLimit then
					addIssue(remoteSeverity, "MISSING_RATE_LIMIT", idx, "Handler OnServerEvent/OnServerInvoke sin checkRateLimit visible.")
				end
				if not allowNoArgs and not hasTypeCheck then
					addIssue(remoteSeverity, "MISSING_TYPE_VALIDATION", idx, "Handler OnServerEvent/OnServerInvoke sin validación typeof()/sanitize (usar '-- @security-allow: no-args' si no recibe parámetros).")
				end

				-- Chequeo de sanitización NaN/Inf si valida números
				if string.find(scopeText, 'typeof%([^%)]+%)%s*[=~]=%s*""') == nil and string.find(raw, '"number"') ~= nil then
					local hasNumberGuard = string.find(scopeText, "~=%s*[%w_]+") ~= nil
						or string.find(scopeText, "math%.huge") ~= nil
						or string.find(scopeText, "sanitizeNumber") ~= nil
						or string.find(scopeText, "isFinite") ~= nil
					if not hasNumberGuard then
						addIssue("WARN", "MISSING_NAN_INF_GUARD", idx, "Módulo valida números en Remote sin guardia explícita de NaN/Inf (x ~= x o math.huge).")
					end
				end
			end
		end

		-- 5. Idempotencia obligatoria en MarketplaceService.ProcessReceipt
		local receiptLine = 0
		for idx, line in ipairs(codeLines) do
			if string.find(line, "%.ProcessReceipt%s*=") then
				receiptLine = idx
				break
			end
		end
		if receiptLine > 0 then
			local hasPurchaseId = string.find(fullCode, "PurchaseId") ~= nil
			local hasNotProcessed = string.find(fullCode, "NotProcessedYet") ~= nil
			if not hasPurchaseId then
				addIssue("ERROR", "RECEIPT_NO_IDEMPOTENCY", receiptLine, "ProcessReceipt no verifica/registra receiptInfo.PurchaseId (riesgo de doble entrega o pérdida de Robux).")
			end
			if not hasNotProcessed then
				addIssue("WARN", "RECEIPT_NO_RETRY_RETURN", receiptLine, "ProcessReceipt no devuelve Enum.ProductPurchaseDecision.NotProcessedYet en rutas de fallo.")
			end
		end

		-- 6. PolicyService para gacha / cajas aleatorias pagas
		local hasMonetization = string.find(fullCode, "MarketplaceService") ~= nil
			or string.find(fullCode, "PromptProductPurchase") ~= nil
		local hasPaidRandomHint = string.find(string.lower(path), "gacha") ~= nil
			or string.find(string.lower(path), "egg") ~= nil
			or string.find(string.lower(path), "crate") ~= nil
			or string.find(fullCode, "LootTable") ~= nil
		if hasMonetization and hasPaidRandomHint and string.find(fullCode, "PolicyService") == nil then
			addIssue("WARN", "MISSING_POLICY_SERVICE", 1, "Módulo combina MarketplaceService con loot/gacha sin consultar PolicyService (ArePaidRandomItemsRestricted).")
		end
	end

	return remoteCount
end

-- ============================================================================
-- Ejecución & Reporte Markdown
-- ============================================================================

local srcDir, outPath, isLegacy = parseArgs(process.args)
if not fs.isDir(srcDir) then
	print(string.format("[ERROR] No se encontró el directorio: %s", srcDir))
	process.exit(2)
end

local files: { string } = {}
collectLuauFiles(srcDir, files)

local issues: { Issue } = {}
local totalRemotes = 0
for _, filePath in ipairs(files) do
	totalRemotes += auditFile(filePath, isLegacy, issues)
end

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
local lines: { string } = {
	"# Security & Monetization Audit Report (Harness v2.0)",
	"",
	string.format("- **Resultado (`checks.security_audit`):** `%s`", status),
	string.format("- **Modo Legacy:** `%s` | **Archivos auditados:** `%d` | **Handlers de Remote:** `%d`", tostring(isLegacy), #files, totalRemotes),
	string.format("- **Errores bloqueantes:** `%d` | **Advertencias:** `%d`", errorCount, warnCount),
	"",
}

if #issues == 0 then
	table.insert(lines, "Sin hallazgos de seguridad. Todos los Remotes, recibos y guardrails pasaron.")
else
	table.insert(lines, "| Severidad | Código | Archivo:Línea | Detalle |")
	table.insert(lines, "| :--- | :--- | :--- | :--- |")
	for _, iss in ipairs(issues) do
		table.insert(lines, string.format("| `%s` | `%s` | `%s:%d` | %s |", iss.severity, iss.code, iss.file, iss.line, iss.message))
	end
end

ensureDir(outPath)
fs.writeFile(outPath, table.concat(lines, "\n") .. "\n")

print(string.format("[security] %s | legacy=%s remotes=%d errors=%d warnings=%d -> %s", string.upper(status), tostring(isLegacy), totalRemotes, errorCount, warnCount, outPath))
process.exit(if errorCount == 0 then 0 else 1)