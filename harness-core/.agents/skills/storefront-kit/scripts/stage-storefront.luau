--!strict
-- .agents/skills/storefront-kit/scripts/stage-storefront.luau
-- Validador y manifest de staging para el paquete comercial de Roblox (Harness v2.1, Lune 0.8+)
-- Uso: lune run .agents/skills/storefront-kit/scripts/stage-storefront.luau [--brief=docs/specs/storefront-brief.md] [--dir=assets/exports/marketing] [--out=docs/qa/storefront-report.md]

local fs = require("@lune/fs")
local process = require("@lune/process")

type AssetEntry = {
	name: string,
	path: string,
	kind: "icon" | "thumb" | "ad" | "other",
	width: number?,
	height: number?,
	sizeBytes: number,
	status: "PASS" | "WARN" | "ERROR",
	notes: string,
}

local MAX_BYTES = 3 * 1024 * 1024 -- 3 MB (límite oficial thumbnails Home)
local MAX_AD_CREATIVES = 10
local MIN_HOME_THUMBS = 2
local MAX_HOME_THUMBS = 5
local PNG_SIGNATURE = "\137PNG\r\n\26\n"

local function parseArgs(args: { string }): (string, string, string)
	local briefPath = "docs/specs/storefront-brief.md"
	local assetsDir = "assets/exports/marketing"
	local outPath = "docs/qa/storefront-report.md"

	for _, arg in ipairs(args) do
		if string.sub(arg, 1, 8) == "--brief=" then
			briefPath = string.sub(arg, 9)
		elseif string.sub(arg, 1, 6) == "--dir=" then
			assetsDir = string.sub(arg, 7)
		elseif string.sub(arg, 1, 6) == "--out=" then
			outPath = string.sub(arg, 7)
		end
	end

	return briefPath, assetsDir, outPath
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

local function readU32BE(data: string, offset: number): number
	local b1, b2, b3, b4 = string.byte(data, offset, offset + 3)
	return ((b1 * 256 + b2) * 256 + b3) * 256 + b4
end

local function readPngDimensions(raw: string): (number?, number?)
	if #raw < 24 then
		return nil, nil
	end
	if string.sub(raw, 1, 8) ~= PNG_SIGNATURE then
		return nil, nil
	end
	if string.sub(raw, 13, 16) ~= "IHDR" then
		return nil, nil
	end
	return readU32BE(raw, 17), readU32BE(raw, 21)
end

local function classifyAsset(fileName: string): "icon" | "thumb" | "ad" | "other"
	local lower = string.lower(fileName)
	if string.sub(lower, 1, 5) == "icon_" or lower == "icon.png" then
		return "icon"
	elseif string.sub(lower, 1, 6) == "thumb_" or string.sub(lower, 1, 10) == "thumbnail_" then
		return "thumb"
	elseif string.sub(lower, 1, 3) == "ad_" then
		return "ad"
	end
	return "other"
end

local function isApprox16x9(w: number, h: number): boolean
	if h == 0 then
		return false
	end
	return math.abs((w / h) - (16 / 9)) <= 0.02
end

local function formatKB(bytes: number): string
	return string.format("%.1f KB", bytes / 1024)
end

local function inspectPng(fileName: string, fullPath: string): AssetEntry
	local raw = fs.readFile(fullPath)
	local sizeBytes = #raw
	local kind = classifyAsset(fileName)
	local w, h = readPngDimensions(raw)
	local notes: { string } = {}
	local status: "PASS" | "WARN" | "ERROR" = "PASS"

	if w == nil or h == nil then
		return {
			name = fileName,
			path = fullPath,
			kind = kind,
			width = nil,
			height = nil,
			sizeBytes = sizeBytes,
			status = "ERROR",
			notes = "Cabecera PNG/IHDR inválida",
		}
	end

	if sizeBytes > MAX_BYTES then
		status = "ERROR"
		table.insert(notes, string.format("Supera límite de 3 MB (%s)", formatKB(sizeBytes)))
	end

	if kind == "icon" then
		if w ~= h then
			status = "ERROR"
			table.insert(notes, string.format("Ícono debe ser 1:1 (actual %dx%d)", w, h))
		elseif w ~= 512 then
			if status == "PASS" then
				status = "WARN"
			end
			table.insert(notes, string.format("Recomendado 512x512 (actual %dx%d)", w, h))
		end
	elseif kind == "thumb" or kind == "ad" then
		if not isApprox16x9(w, h) then
			status = "ERROR"
			table.insert(notes, string.format("Debe ser 16:9 (actual %dx%d)", w, h))
		elseif w ~= 1920 or h ~= 1080 then
			if status == "PASS" then
				status = "WARN"
			end
			table.insert(notes, string.format("Recomendado 1920x1080 (actual %dx%d)", w, h))
		end
	else
		if status == "PASS" then
			status = "WARN"
		end
		table.insert(notes, "Prefijo no estándar (usa icon_, thumb_ o ad_)")
	end

	return {
		name = fileName,
		path = fullPath,
		kind = kind,
		width = w,
		height = h,
		sizeBytes = sizeBytes,
		status = status,
		notes = if #notes > 0 then table.concat(notes, "; ") else "OK",
	}
end

local function main()
	local briefPath, assetsDir, outPath = parseArgs(process.args)
	local errors = 0
	local warnings = 0
	local entries: { AssetEntry } = {}
	local findings: { string } = {}

	local briefExists = fs.isFile(briefPath)
	if not briefExists then
		errors += 1
		table.insert(findings, string.format("ERROR: Falta `%s`", briefPath))
	end

	local dirExists = fs.isDir(assetsDir)
	local iconCount = 0
	local thumbCount = 0
	local adCount = 0

	if not dirExists then
		warnings += 1
		table.insert(findings, string.format("WARN: No existe el directorio `%s`", assetsDir))
	else
		local dirItems = fs.readDir(assetsDir)
		table.sort(dirItems)
		for _, item in ipairs(dirItems) do
			local fullPath = assetsDir .. "/" .. item
			if fs.isFile(fullPath) and string.lower(string.sub(item, -4)) == ".png" then
				local entry = inspectPng(item, fullPath)
				table.insert(entries, entry)
				if entry.kind == "icon" then
					iconCount += 1
				elseif entry.kind == "thumb" then
					thumbCount += 1
				elseif entry.kind == "ad" then
					adCount += 1
				end
				if entry.status == "ERROR" then
					errors += 1
				elseif entry.status == "WARN" then
					warnings += 1
				end
			end
		end
	end

	if iconCount == 0 then
		warnings += 1
		table.insert(findings, "WARN: No se encontró ningún ícono (`icon_*.png`, 512x512)")
	end
	if thumbCount < MIN_HOME_THUMBS then
		warnings += 1
		table.insert(findings, string.format("WARN: Thumbnails Home = %d (recomendado %d–%d activos)", thumbCount, MIN_HOME_THUMBS, MAX_HOME_THUMBS))
	elseif thumbCount > MAX_HOME_THUMBS then
		warnings += 1
		table.insert(findings, string.format("WARN: Thumbnails Home = %d (Home acepta máx. %d activos por pool)", thumbCount, MAX_HOME_THUMBS))
	end
	if adCount > MAX_AD_CREATIVES then
		warnings += 1
		table.insert(findings, string.format("WARN: Creatividades de anuncios = %d (máx. %d por campaña)", adCount, MAX_AD_CREATIVES))
	end

	local lines: { string } = {
		"# Storefront Staging Report",
		"",
		string.format("- Brief: `%s` (%s)", briefPath, if briefExists then "OK" else "FALTA"),
		string.format("- Directorio de marketing: `%s` (%s)", assetsDir, if dirExists then "OK" else "FALTA"),
		string.format("- Resumen: **%d errores**, **%d advertencias** (`icons=%d`, `thumbs=%d`, `ads=%d`)", errors, warnings, iconCount, thumbCount, adCount),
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

	table.insert(lines, "## Assets PNG detectados")
	table.insert(lines, "")
	if #entries == 0 then
		table.insert(lines, "_Sin archivos PNG en el directorio de marketing._")
	else
		table.insert(lines, "| Archivo | Tipo | Dimensiones | Tamaño | Estado | Notas |")
		table.insert(lines, "| :--- | :--- | :--- | ---: | :---: | :--- |")
		for _, e in ipairs(entries) do
			local dims = if e.width ~= nil and e.height ~= nil then string.format("%dx%d", e.width, e.height) else "-"
			table.insert(lines, string.format("| `%s` | `%s` | %s | %s | %s | %s |", e.name, e.kind, dims, formatKB(e.sizeBytes), e.status, e.notes))
		end
	end

	ensureDir(outPath)
	fs.writeFile(outPath, table.concat(lines, "\n") .. "\n")

	print(string.format("[storefront] %d errores, %d advertencias -> %s", errors, warnings, outPath))
	if errors > 0 then
		process.exit(1)
	end
end

main()
