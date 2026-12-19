--!strict
-- .agents/skills/map-assembly/scripts/validate-map.luau
-- Auditoría geométrica y de atmósfera determinística sobre archivos .rbxl en Lune (Harness v2.0, Lune 0.8+)
-- Uso: lune run .agents/skills/map-assembly/scripts/validate-map.luau <ruta.rbxl> [--legacy] [--out=docs/qa/map-audit.md]

local fs = require("@lune/fs")
local process = require("@lune/process")
local roblox = require("@lune/roblox")

type AABB = {
	minX: number,
	maxX: number,
	minY: number,
	maxY: number,
	minZ: number,
	maxZ: number,
}

type PartRecord = {
	inst: any,
	path: string,
	className: string,
	aabb: AABB,
	size: any,
	anchored: boolean,
	canCollide: boolean,
	tags: { [string]: boolean },
}

type AuditIssue = {
	severity: "ERROR" | "WARN",
	code: string,
	path: string,
	message: string,
}

local CONFIG = {
	MIN_HEADROOM_STUDS = 12,
	HEADROOM_SHRINK_STUDS = 0.5,
	MAX_FLOAT_GAP_STUDS = 0.75,
	LARGE_MAP_PARTS_THRESHOLD = 1500,
	FLOOR_THICKNESS_MAX = 4,
	FLOOR_FOOTPRINT_MIN = 20,
	TINY_PROP_MAX_DIM = 0.8,
	MAX_ISSUES_PER_CODE = 25,
}

local function parseArgs(args: { string }): (string, string, boolean)
	local placePath = ""
	local outPath = "docs/qa/map-audit.md"
	local isLegacy = false

	for _, arg in ipairs(args) do
		if arg == "--legacy" then
			isLegacy = true
		elseif string.sub(arg, 1, 6) == "--out=" then
			outPath = string.sub(arg, 7)
		elseif placePath == "" and string.sub(arg, 1, 2) ~= "--" then
			placePath = arg
		end
	end

	return placePath, outPath, isLegacy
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

local function safeGet(inst: any, prop: string): any
	local ok, val = pcall(function()
		return inst[prop]
	end)
	if ok then
		return val
	end
	return nil
end

local function getInstanceTags(inst: any): { [string]: boolean }
	local map: { [string]: boolean } = {}
	local ok, tags = pcall(function()
		return inst:GetTags()
	end)
	if ok and type(tags) == "table" then
		for _, t in ipairs(tags) do
			if type(t) == "string" then
				map[t] = true
			end
		end
	end
	return map
end

local function hasAncestorOfClass(inst: any, className: string, stopAt: any): boolean
	local curr = inst.Parent
	while curr ~= nil and curr ~= stopAt do
		if curr:IsA(className) then
			return true
		end
		curr = curr.Parent
	end
	return false
end

local function hasTagInAncestors(inst: any, tag: string, stopAt: any): boolean
	local curr = inst
	while curr ~= nil and curr ~= stopAt do
		local tags = getInstanceTags(curr)
		if tags[tag] then
			return true
		end
		curr = curr.Parent
	end
	return false
end

local function computeOrientedAABB(cf: any, size: any): AABB
	local pos = cf.Position
	local rv = cf.RightVector
	local uv = cf.UpVector
	local lv = cf.LookVector

	local sx, sy, sz = size.X, size.Y, size.Z
	local hx = 0.5 * (math.abs(rv.X) * sx + math.abs(uv.X) * sy + math.abs(lv.X) * sz)
	local hy = 0.5 * (math.abs(rv.Y) * sx + math.abs(uv.Y) * sy + math.abs(lv.Y) * sz)
	local hz = 0.5 * (math.abs(rv.Z) * sx + math.abs(uv.Z) * sy + math.abs(lv.Z) * sz)

	return {
		minX = pos.X - hx,
		maxX = pos.X + hx,
		minY = pos.Y - hy,
		maxY = pos.Y + hy,
		minZ = pos.Z - hz,
		maxZ = pos.Z + hz,
	}
end

local function aabbIntersects(a: AABB, b: AABB): boolean
	return a.minX < b.maxX
		and a.maxX > b.minX
		and a.minY < b.maxY
		and a.maxY > b.minY
		and a.minZ < b.maxZ
		and a.maxZ > b.minZ
end

local function aabbIntersectsXZ(a: AABB, b: AABB, pad: number): boolean
	return (a.minX - pad) < b.maxX
		and (a.maxX + pad) > b.minX
		and (a.minZ - pad) < b.maxZ
		and (a.maxZ + pad) > b.minZ
end

local function formatPath(inst: any, root: any): string
	local parts: { string } = {}
	local curr = inst
	while curr ~= nil and curr ~= root do
		table.insert(parts, 1, curr.Name)
		curr = curr.Parent
	end
	return "Workspace." .. table.concat(parts, ".")
end

local function sanitizeCell(text: string): string
	return string.gsub(text, "[\r\n|]+", " ")
end

-- ============================================================================
-- Ejecución Principal
-- ============================================================================

local placePath, outPath, isLegacy = parseArgs(process.args)
if placePath == "" then
	print("Uso: lune run .agents/skills/map-assembly/scripts/validate-map.luau <ruta.rbxl> [--legacy] [--out=docs/qa/map-audit.md]")
	process.exit(2)
end

if not fs.isFile(placePath) then
	print(string.format("[ERROR] No se encontró el archivo .rbxl: %s", placePath))
	process.exit(2)
end

local okPlace, game = pcall(function()
	return roblox.deserializePlace(fs.readFile(placePath))
end)
if not okPlace or game == nil then
	print(string.format("[ERROR] No se pudo deserializar %s: %s", placePath, tostring(game)))
	process.exit(2)
end

local workspace = game:GetService("Workspace")
local lighting = game:GetService("Lighting")

local issues: { AuditIssue } = {}
local codeCounts: { [string]: number } = {}
local suppressedByCode: { [string]: number } = {}

local function addIssue(severity: "ERROR" | "WARN", code: string, path: string, message: string)
	local count = (codeCounts[code] or 0) + 1
	codeCounts[code] = count
	if count > CONFIG.MAX_ISSUES_PER_CODE then
		suppressedByCode[code] = (suppressedByCode[code] or 0) + 1
		return
	end
	table.insert(issues, {
		severity = severity,
		code = code,
		path = path,
		message = message,
	})
end

-- Recolección de BaseParts en Workspace
local records: { PartRecord } = {}
local spawnRecords: { PartRecord } = {}
local headroomTargets: { PartRecord } = {}

local stats = {
	totalParts = 0,
	meshParts = 0,
	spawns = 0,
	hasTerrain = false,
	hasMapRootTag = false,
	hasAtmosphere = false,
	postEffects = 0,
}

for _, desc in ipairs(workspace:GetDescendants()) do
	if desc:IsA("Terrain") then
		stats.hasTerrain = true
		continue
	end

	local tags = getInstanceTags(desc)
	if tags.MapRoot then
		stats.hasMapRootTag = true
	end

	if not desc:IsA("BasePart") then
		continue
	end
	if hasAncestorOfClass(desc, "Tool", workspace) or hasTagInAncestors(desc, "IgnoreMapAudit", workspace) then
		continue
	end

	local cf = safeGet(desc, "CFrame")
	local size = safeGet(desc, "Size")
	if cf == nil or size == nil then
		continue
	end

	local anchored = safeGet(desc, "Anchored") == true
	local canCollide = safeGet(desc, "CanCollide") ~= false
	local path = formatPath(desc, workspace)
	local rec: PartRecord = {
		inst = desc,
		path = path,
		className = desc.ClassName,
		aabb = computeOrientedAABB(cf, size),
		size = size,
		anchored = anchored,
		canCollide = canCollide,
		tags = tags,
	}

	table.insert(records, rec)
	stats.totalParts += 1

	if desc:IsA("MeshPart") then
		stats.meshParts += 1
	end

	if desc:IsA("SpawnLocation") or tags.Spawn then
		stats.spawns += 1
		table.insert(spawnRecords, rec)
		table.insert(headroomTargets, rec)
	elseif tags.PrimaryAction or tags.HubShop then
		table.insert(headroomTargets, rec)
	end
end

-- Gate 1: Presencia de SpawnLocation y tags de estructura
if stats.spawns == 0 then
	addIssue(if isLegacy then "WARN" else "ERROR", "MISSING_SPAWN", "Workspace", "No se encontró ningún SpawnLocation (ni pieza con tag 'Spawn') en Workspace.")
end

if not isLegacy and not stats.hasMapRootTag then
	addIssue("WARN", "MISSING_MAP_ROOT_TAG", "Workspace", "Ninguna instancia tiene el tag CollectionService 'MapRoot' (usar --legacy en mapas existentes sin etiquetar).")
end

-- Gate 2: Piezas sin Anchored y colisiones/render de MeshParts
local unanchoredSeverity: "ERROR" | "WARN" = if isLegacy then "WARN" else "ERROR"
for _, rec in ipairs(records) do
	local allowUnanchored = rec.tags.DynamicProp
		or rec.tags.UnanchoredAllowed
		or hasTagInAncestors(rec.inst, "DynamicProp", workspace)

	if not rec.anchored and not allowUnanchored then
		addIssue(unanchoredSeverity, "UNANCHORED_PART", rec.path, "BasePart tiene Anchored = false (riesgo de caída o física inestable; etiquetar 'DynamicProp' si es intencional).")
	end

	if rec.className == "MeshPart" then
		local colFid = tostring(safeGet(rec.inst, "CollisionFidelity") or "")
		if string.find(colFid, "PreciseConvexDecomposition", 1, true) ~= nil then
			addIssue("WARN", "PRECISE_COLLISION_FIDELITY", rec.path, "MeshPart usa CollisionFidelity.PreciseConvexDecomposition (costoso en física/móvil; preferir Box/Hull o CanCollide=false).")
		end
	end
end

-- Gate 3: Presupuesto de partes y StreamingEnabled
local streamingEnabled = safeGet(workspace, "StreamingEnabled") == true
if stats.totalParts > CONFIG.LARGE_MAP_PARTS_THRESHOLD and not streamingEnabled then
	addIssue(
		"WARN",
		"STREAMING_DISABLED_LARGE_MAP",
		"Workspace",
		string.format("Workspace tiene %d BaseParts con StreamingEnabled = false (activar StreamingEnabled en mapas grandes).", stats.totalParts)
	)
end

-- Gate 4: Atmósfera, Iluminación y Post-Procesado
for _, child in ipairs(lighting:GetChildren()) do
	if child:IsA("Atmosphere") then
		stats.hasAtmosphere = true
	elseif child:IsA("PostEffect") then
		stats.postEffects += 1
	end
end

if not stats.hasAtmosphere then
	addIssue(if isLegacy then "WARN" else "ERROR", "MISSING_ATMOSPHERE", "Lighting", "Lighting no contiene una instancia Atmosphere (clave para profundidad y contraste visual).")
end
if stats.postEffects == 0 then
	addIssue("WARN", "MISSING_POST_PROCESSING", "Lighting", "Lighting no tiene efectos de post-procesado (BloomEffect / ColorCorrectionEffect / SunRaysEffect).")
end

-- Gate 5: Altura libre (Headroom) sobre Spawns / PrimaryAction / HubShop
for _, target in ipairs(headroomTargets) do
	local shrink = CONFIG.HEADROOM_SHRINK_STUDS
	local probe: AABB = {
		minX = target.aabb.minX + shrink,
		maxX = math.max(target.aabb.minX + shrink + 0.1, target.aabb.maxX - shrink),
		minY = target.aabb.maxY + 0.25,
		maxY = target.aabb.maxY + CONFIG.MIN_HEADROOM_STUDS,
		minZ = target.aabb.minZ + shrink,
		maxZ = math.max(target.aabb.minZ + shrink + 0.1, target.aabb.maxZ - shrink),
	}
	for _, other in ipairs(records) do
		if other ~= target and other.canCollide and aabbIntersects(probe, other.aabb) then
			local clearance = other.aabb.minY - target.aabb.maxY
			addIssue(
				"ERROR",
				"LOW_HEADROOM",
				target.path,
				string.format("Techo/obstáculo '%s' deja solo %.1f studs de altura libre (mín. %d).", other.path, clearance, CONFIG.MIN_HEADROOM_STUDS)
			)
			break
		end
	end
end

-- Gate 6: Props flotando (en modo legacy o con Terrain aplica heurísticas y reporta WARN)
local floatSeverity: "ERROR" | "WARN" = if isLegacy or stats.hasTerrain then "WARN" else "ERROR"
local globalMinY = math.huge
for _, rec in ipairs(records) do
	if rec.aabb.minY < globalMinY then
		globalMinY = rec.aabb.minY
	end
end

for _, rec in ipairs(records) do
	if not rec.anchored or not rec.canCollide then
		continue
	end
	if rec.tags.Ceiling or rec.tags.Wall or rec.tags.FloatingAllowed or rec.tags.Floor or hasTagInAncestors(rec.inst, "FloatingAllowed", workspace) then
		continue
	end

	local sx = rec.aabb.maxX - rec.aabb.minX
	local sy = rec.aabb.maxY - rec.aabb.minY
	local sz = rec.aabb.maxZ - rec.aabb.minZ

	local isFloorLike = sy <= CONFIG.FLOOR_THICKNESS_MAX and math.max(sx, sz) >= CONFIG.FLOOR_FOOTPRINT_MIN
	local isWallLike = isLegacy and (sy >= 6 and math.min(sx, sz) <= 2.5)
	local isTiny = math.max(sx, sy, sz) <= CONFIG.TINY_PROP_MAX_DIM
	local isGroundLevel = (rec.aabb.minY - globalMinY) <= CONFIG.MAX_FLOAT_GAP_STUDS

	if isFloorLike or isWallLike or isTiny or isGroundLevel then
		continue
	end

	-- En modo estricto revisa MicroProp/Prop y piezas medianas; en legacy solo si no toca ningún soporte debajo
	local propBottom = rec.aabb.minY
	local hasSupport = false
	for _, other in ipairs(records) do
		if other ~= rec and other.canCollide then
			local gap = propBottom - other.aabb.maxY
			if gap >= -0.5 and gap <= CONFIG.MAX_FLOAT_GAP_STUDS and aabbIntersectsXZ(rec.aabb, other.aabb, 0.25) then
				hasSupport = true
				break
			end
			-- También cuenta como soportado si intersecta directamente otro volumen sólido (ej. empotrado en pared/piso)
			if aabbIntersects(rec.aabb, other.aabb) then
				hasSupport = true
				break
			end
		end
	end

	if not hasSupport then
		addIssue(
			floatSeverity,
			"FLOATING_PROP",
			rec.path,
			string.format("Pieza sin soporte sólido detectado en %.2f studs debajo (si apoya sobre Terrain, verificar con runtime-audit.luau).", CONFIG.MAX_FLOAT_GAP_STUDS)
		)
	end
end

-- ============================================================================
-- Reporte Markdown
-- ============================================================================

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
	"# Map Audit Report — Static .rbxl (Harness v2.0)",
	"",
	string.format("- **Archivo:** `%s`", placePath),
	string.format("- **Resultado (`checks.map_audit`):** `%s`", status),
	string.format("- **Modo Legacy:** `%s` | **BaseParts:** `%d` | **MeshParts:** `%d` | **Spawns:** `%d`", tostring(isLegacy), stats.totalParts, stats.meshParts, stats.spawns),
	string.format("- **Terrain presente:** `%s` | **StreamingEnabled:** `%s` | **Atmosphere:** `%s` | **PostEffects:** `%d`", tostring(stats.hasTerrain), tostring(streamingEnabled), tostring(stats.hasAtmosphere), stats.postEffects),
	string.format("- **Errores bloqueantes:** `%d` | **Advertencias:** `%d`", errorCount, warnCount),
	"",
}

if stats.hasTerrain then
	table.insert(lines, "> Nota: `Workspace.Terrain` está presente. Complementar con `runtime-audit.luau` en Playtest para raycasts reales sobre voxels de terreno.")
	table.insert(lines, "")
end

if #issues == 0 then
	table.insert(lines, "Sin hallazgos geométricos ni de atmósfera.")
else
	table.insert(lines, "| Severidad | Código | Instancia | Detalle |")
	table.insert(lines, "| :--- | :--- | :--- | :--- |")
	for _, iss in ipairs(issues) do
		table.insert(lines, string.format("| `%s` | `%s` | `%s` | %s |", iss.severity, iss.code, sanitizeCell(iss.path), sanitizeCell(iss.message)))
	end

	local suppressedKeys: { string } = {}
	for k in pairs(suppressedByCode) do
		table.insert(suppressedKeys, k)
	end
	if #suppressedKeys > 0 then
		table.sort(suppressedKeys)
		table.insert(lines, "")
		table.insert(lines, "### Hallazgos truncados por límite de salida")
		for _, k in ipairs(suppressedKeys) do
			table.insert(lines, string.format("- `%s`: +%d ocurrencias adicionales omitidas.", k, suppressedByCode[k]))
		end
	end
end

local report = table.concat(lines, "\n") .. "\n"
ensureDir(outPath)
fs.writeFile(outPath, report)

print(string.format("[map-audit] %s | legacy=%s errors=%d warnings=%d parts=%d -> %s", string.upper(status), tostring(isLegacy), errorCount, warnCount, stats.totalParts, outPath))
process.exit(if errorCount == 0 then 0 else 1)