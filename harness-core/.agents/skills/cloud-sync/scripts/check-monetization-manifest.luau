--!strict
-- .agents/skills/cloud-sync/scripts/check-monetization-manifest.luau
-- Validador determinístico del manifiesto declarativo de monetización (Harness v2.2, Lune 0.8+)
-- Uso: lune run .agents/skills/cloud-sync/scripts/check-monetization-manifest.luau [--manifest=docs/specs/monetization-manifest.yaml] [--ids=src/ReplicatedStorage/Assets/MonetizationIds.luau] [--out=docs/qa/cloud-sync-report.md]

local fs = require("@lune/fs")
local process = require("@lune/process")

type ManifestItem = {
	key: string,
	kind: string,
	name: string,
	price: number?,
	isForSale: boolean?,
	iconPath: string?,
	id: string?,
	line: number,
}

local function parseArgs(args: { string }): (string, string, string)
	local manifestPath = "docs/specs/monetization-manifest.yaml"
	local idsPath = "src/ReplicatedStorage/Assets/MonetizationIds.luau"
	local outPath = "docs/qa/cloud-sync-report.md"

	for _, arg in ipairs(args) do
		if string.sub(arg, 1, 11) == "--manifest=" then
			manifestPath = string.sub(arg, 12)
		elseif string.sub(arg, 1, 6) == "--ids=" then
			idsPath = string.sub(arg, 7)
		elseif string.sub(arg, 1, 6) == "--out=" then
			outPath = string.sub(arg, 7)
		end
	end

	return manifestPath, idsPath, outPath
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

local function trim(s: string): string
	return (string.gsub(s, "^%s*(.-)%s*$", "%1"))
end

local function unquote(s: string): string
	local t = trim(s)
	if (#t >= 2) and ((string.sub(t, 1, 1) == '"' and string.sub(t, -1) == '"') or (string.sub(t, 1, 1) == "'" and string.sub(t, -1) == "'")) then
		return string.sub(t, 2, -2)
	end
	return t
end

local function parseManifest(raw: string): ({ ManifestItem }, { string })
	local items: { ManifestItem } = {}
	local findings: { string } = {}
	local current: ManifestItem? = nil

	local function flush()
		if current ~= nil then
			table.insert(items, current)
			current = nil
		end
	end

	local lines = string.split(string.gsub(raw, "\r\n", "\n"), "\n")
	for idx, rawLine in ipairs(lines) do
		local noComment = string.gsub(rawLine, "#.*$", "")
		local trimmed = trim(noComment)
		if trimmed ~= "" then
			if string.find(string.lower(rawLine), "x%-api%-key") or string.find(string.lower(rawLine), "api_key%s*:") then
				table.insert(findings, string.format("ERROR: Posible secreto/API key detectada en línea %d", idx))
			end

			local itemStart = string.match(trimmed, "^%-%s*(.+)$")
			if itemStart ~= nil then
				flush()
				current = {
					key = "",
					kind = "",
					name = "",
					price = nil,
					isForSale = nil,
					iconPath = nil,
					id = nil,
					line = idx,
				}
				trimmed = itemStart
			end

			if current ~= nil then
				local k, v = string.match(trimmed, "^([%w_]+):%s*(.*)$")
				if k ~= nil then
					local val = unquote(v)
					if k == "key" then
						current.key = val
					elseif k == "kind" then
						current.kind = val
					elseif k == "name" then
						current.name = val
					elseif k == "price" then
						current.price = tonumber(val)
					elseif k == "is_for_sale" then
						if val == "true" then
							current.isForSale = true
						elseif val == "false" then
							current.isForSale = false
						end
					elseif k == "icon_path" and val ~= "" then
						current.iconPath = val
					elseif k == "id" and val ~= "" and val ~= "null" then
						current.id = val
					end
				end
			end
		end
	end
	flush()

	return items, findings
end

local function parseMonetizationIds(raw: string): { [string]: string }
	local map: { [string]: string } = {}
	for key, num in string.gmatch(raw, "([%w_]+)%s*=%s*(%d+)") do
		map[key] = num
	end
	for key, num in string.gmatch(raw, '%["([%w_]+)"%]%s*=%s*(%d+)') do
		map[key] = num
	end
	return map
end

local function main()
	local manifestPath, idsPath, outPath = parseArgs(process.args)
	local errors = 0
	local warnings = 0
	local findings: { string } = {}
	local items: { ManifestItem } = {}

	local manifestExists = fs.isFile(manifestPath)
	if not manifestExists then
		errors += 1
		table.insert(findings, string.format("ERROR: Falta `%s`", manifestPath))
	else
		local parsed, parseFindings = parseManifest(fs.readFile(manifestPath))
		items = parsed
		for _, f in ipairs(parseFindings) do
			table.insert(findings, f)
			if string.sub(f, 1, 5) == "ERROR" then
				errors += 1
			else
				warnings += 1
			end
		end
	end

	local idsExists = fs.isFile(idsPath)
	local luauIds: { [string]: string } = {}
	if idsExists then
		luauIds = parseMonetizationIds(fs.readFile(idsPath))
	end

	local seenKeys: { [string]: boolean } = {}
	local syncedCount = 0
	local pendingCount = 0
	local driftCount = 0
	local rows: { string } = {}

	for _, item in ipairs(items) do
		local status = "SYNCED"
		local note = "OK"

		if item.key == "" then
			errors += 1
			status = "ERROR"
			note = "Falta `key`"
		elseif seenKeys[item.key] then
			errors += 1
			status = "ERROR"
			note = "Clave duplicada"
		else
			seenKeys[item.key] = true
		end

		if item.kind ~= "DevProduct" and item.kind ~= "GamePass" then
			errors += 1
			status = "ERROR"
			note = string.format("`kind` inválido: `%s` (usa DevProduct o GamePass)", item.kind)
		end
		if item.name == "" then
			errors += 1
			status = "ERROR"
			note = "Falta `name`"
		end
		if item.price == nil or item.price < 0 or math.floor(item.price) ~= item.price then
			errors += 1
			status = "ERROR"
			note = "`price` debe ser entero >= 0"
		end
		if item.iconPath ~= nil and not fs.isFile(item.iconPath) then
			warnings += 1
			if status ~= "ERROR" then
				status = "WARN"
			end
			note = string.format("No existe icon_path `%s`", item.iconPath)
		end

		if status ~= "ERROR" then
			local manifestId = item.id
			local codeId = luauIds[item.key]
			if manifestId == nil or manifestId == "0" then
				pendingCount += 1
				warnings += 1
				status = "PENDING"
				note = "Sin ID real (ejecutar /cloud-sync)"
			elseif string.match(manifestId, "^%d+$") == nil then
				errors += 1
				status = "ERROR"
				note = string.format("ID no numérico: `%s`", manifestId)
			elseif idsExists and codeId ~= manifestId then
				driftCount += 1
				warnings += 1
				status = "DRIFT"
				note = string.format("MonetizationIds=%s vs manifest=%s", tostring(codeId), manifestId)
			else
				syncedCount += 1
			end
		end

		table.insert(
			rows,
			string.format(
				"| `%s` | `%s` | %s | %s | `%s` | `%s` | %s |",
				if item.key ~= "" then item.key else "-",
				if item.kind ~= "" then item.kind else "-",
				if item.price ~= nil then tostring(item.price) else "-",
				if item.id ~= nil then item.id else "-",
				if item.key ~= "" and luauIds[item.key] ~= nil then luauIds[item.key] else "-",
				status,
				note
			)
		)
	end

	if manifestExists and #items == 0 then
		warnings += 1
		table.insert(findings, "WARN: El manifiesto no contiene items bajo `items:`")
	end

	local lines: { string } = {
		"# Cloud Sync — Monetization Manifest Report",
		"",
		string.format("- Manifiesto: `%s` (%s)", manifestPath, if manifestExists then "OK" else "FALTA"),
		string.format("- Catálogo Luau: `%s` (%s)", idsPath, if idsExists then "OK" else "No creado aún"),
		string.format(
			"- Resumen: **%d errores**, **%d advertencias** (`synced=%d`, `pending=%d`, `drift=%d`)",
			errors,
			warnings,
			syncedCount,
			pendingCount,
			driftCount
		),
		"",
	}

	if #findings > 0 then
		table.insert(lines, "## Hallazgos")
		table.insert(lines, "")
		for _, f in ipairs(findings) do
			table.insert(lines, "- " .. f)
		end
		table.insert(lines, "")
	end

	table.insert(lines, "## Items de Monetización")
	table.insert(lines, "")
	if #rows == 0 then
		table.insert(lines, "_Sin items declarados._")
	else
		table.insert(lines, "| Key | Kind | Price | Manifest ID | Luau ID | Estado | Notas |")
		table.insert(lines, "| :--- | :--- | ---: | ---: | ---: | :---: | :--- |")
		for _, r in ipairs(rows) do
			table.insert(lines, r)
		end
	end

	ensureDir(outPath)
	fs.writeFile(outPath, table.concat(lines, "\n") .. "\n")

	print(string.format("[cloud-sync] %d errores, %d advertencias -> %s", errors, warnings, outPath))
	if errors > 0 then
		process.exit(1)
	end
end

main()
