--!strict
-- scripts/validate-map.luau
-- Validador espacial determinístico para Harness v1.4 (Lune 0.8+)
-- Uso: lune run scripts/validate-map build.rbxl [--mode=Final|Greybox] [--root=Map] [--out=docs/qa/map-audit.md]

local fs = require("@lune/fs")
local process = require("@lune/process")
local roblox = require("@lune/roblox")

type AABB = {
	minX: number,
	minY: number,
	minZ: number,
	maxX: number,
	maxY: number,
	maxZ: number,
}

type PartRecord = {
	instance: any,
	path: string,
	className: string,
	aabb: AABB,
	anchored: boolean,
	canCollide: boolean,
	castShadow: boolean,
	collisionFidelity: string?,
	tags: { [string]: boolean },
}

type Issue = {
	code: string,
	severity: "ERROR" | "WARN",
	path: string,
	message: string,
}

local CONFIG = {
	PRIMARY_ACTION_IDEAL_MIN = 48,
	PRIMARY_ACTION_IDEAL_MAX = 96,
	PRIMARY_ACTION_HARD_MAX = 110,

	HUB_SHOP_IDEAL_MIN = 80,
	HUB_SHOP_IDEAL_MAX = 160,
	HUB_SHOP_HARD_MAX = 180,

	MIN_HEADROOM_STUDS = 14,
	MAX_FLOAT_GAP_STUDS = 0.15,
	MIN_VERTICALITY_DELTA = 1.5,
	DUPLICATE_CENTER_EPS = 0.05,
	DUPLICATE_SIZE_EPS = 0.05,
}

-- ============================================================================
-- CLI Args
-- ============================================================================

local function parseArgs(args: { string }): (string, string, string?, string)
	local placePath = ""
	local mode = "Final"
	local rootName: string? = nil
	local outPath = "docs/qa/map-audit.md"

	for _, arg in ipairs(args) do
		if string.sub(arg, 1, 7) == "--mode=" then
			mode = string.sub(arg, 8)
		elseif string.sub(arg, 1, 7) == "--root=" then
			rootName = string.sub(arg, 8)
		elseif string.sub(arg, 1, 6) == "--out=" then
			outPath = string.sub(arg, 7)
		elseif string.sub(arg, 1, 2) ~= "--" and placePath == "" then
			placePath = arg
		end
	end

	if placePath == "" then
		print("Uso: lune run scripts/validate-map <archivo.rbxl> [--mode=Final|Greybox] [--root=Map] [--out=docs/qa/map-audit.md]")
		process.exit(2)
	end

	return placePath, mode, rootName, outPath
end

-- ============================================================================
-- Utilidades DOM & Geometría (OBB -> AABB)
-- ============================================================================

local BASE_PART_CLASSES: { [string]: boolean } = {
	Part = true,
	MeshPart = true,
	WedgePart = true,
	CornerWedgePart = true,
	TrussPart = true,
	UnionOperation = true,
	SpawnLocation = true,
	Seat = true,
	VehicleSeat = true,
}

local function getFullPath(inst: any): string
	local parts = {}
	local curr = inst
	while curr ~= nil and curr.ClassName ~= "DataModel" do
		table.insert(parts, 1, curr.Name)
		curr = curr.Parent
	end
	return table.concat(parts, ".")
end

local function readTagSet(inst: any): { [string]: boolean }
	local set: { [string]: boolean } = {}
	local ok, tags = pcall(function()
		return inst:GetTags()
	end)
	if ok and type(tags) == "table" then
		for _, tag in ipairs(tags) do
			set[tag] = true
		end
	end
	return set
end

local function computeWorldAABB(part: any): AABB
	local cf = part.CFrame
	local sz = part.Size
	local pos = cf.Position
	local rv = cf.RightVector
	local uv = cf.UpVector
	local lv = cf.LookVector

	local hx = (math.abs(rv.X) * sz.X + math.abs(uv.X) * sz.Y + math.abs(lv.X) * sz.Z) * 0.5
	local hy = (math.abs(rv.Y) * sz.X + math.abs(uv.Y) * sz.Y + math.abs(lv.Y) * sz.Z) * 0.5
	local hz = (math.abs(rv.Z) * sz.X + math.abs(uv.Z) * sz.Y + math.abs(lv.Z) * sz.Z) * 0.5

	return {
		minX = pos.X - hx,
		minY = pos.Y - hy,
		minZ = pos.Z - hz,
		maxX = pos.X + hx,
		maxY = pos.Y + hy,
		maxZ = pos.Z + hz,
	}
end

local function aabbCenter(a: AABB): (number, number, number)
	return (a.minX + a.maxX) * 0.5, (a.minY + a.maxY) * 0.5, (a.minZ + a.maxZ) * 0.5
end

local function aabbIntersects(a: AABB, b: AABB): boolean
	return a.minX < b.maxX
		and a.maxX > b.minX
		and a.minY < b.maxY
		and a.maxY > b.minY
		and a.minZ < b.maxZ
		and a.maxZ > b.minZ
end

local function xzOverlaps(a: AABB, b: AABB, margin: number): boolean
	return (a.minX + margin) < (b.maxX - margin)
		and (a.maxX - margin) > (b.minX + margin)
		and (a.minZ + margin) < (b.maxZ - margin)
		and (a.maxZ - margin) > (b.minZ + margin)
end

local function distance3D(ax: number, ay: number, az: number, bx: number, by: number, bz: number): number
	local dx, dy, dz = ax - bx, ay - by, az - bz
	return math.sqrt(dx * dx + dy * dy + dz * dz)
end

local function hasAncestorTagOrName(inst: any, targetTag: string, namePattern: string): boolean
	local curr = inst
	while curr ~= nil and curr.ClassName ~= "Workspace" and curr.ClassName ~= "DataModel" do
		local tags = readTagSet(curr)
		if tags[targetTag] then
			return true
		end
		if string.find(string.lower(curr.Name), namePattern, 1, true) ~= nil then
			return true
		end
		curr = curr.Parent
	end
	return false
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

-- ============================================================================
-- Recolección y Auditoría
-- ============================================================================

local function findMapRoot(workspace: any, rootName: string?): any
	if rootName ~= nil then
		local named = workspace:FindFirstChild(rootName)
		if named ~= nil then
			return named
		end
	end
	for _, child in ipairs(workspace:GetChildren()) do
		local tags = readTagSet(child)
		if tags.MapRoot then
			return child
		end
	end
	return workspace:FindFirstChild("Map") or workspace
end

local function collectParts(root: any): { PartRecord }
	local records: { PartRecord } = {}
	for _, desc in ipairs(root:GetDescendants()) do
		if BASE_PART_CLASSES[desc.ClassName] then
			local fidelityName: string? = nil
			if desc.ClassName == "MeshPart" then
				local ok, fid = pcall(function()
					return desc.CollisionFidelity
				end)
				if ok and fid ~= nil then
					fidelityName = if type(fid) == "userdata" or type(fid) == "table" then fid.Name or tostring(fid) else tostring(fid)
				end
			end

			table.insert(records, {
				instance = desc,
				path = getFullPath(desc),
				className = desc.ClassName,
				aabb = computeWorldAABB(desc),
				anchored = desc.Anchored == true,
				canCollide = desc.CanCollide == true,
				castShadow = desc.CastShadow ~= false,
				collisionFidelity = fidelityName,
				tags = readTagSet(desc),
			})
		end
	end
	return records
end

local function runAudit(records: { PartRecord }, mode: string): ({ Issue }, { [string]: any })
	local issues: { Issue } = {}

	local function addIssue(severity: "ERROR" | "WARN", code: string, path: string, message: string)
		table.insert(issues, {
			code = code,
			severity = severity,
			path = path,
			message = message,
		})
	end

	local spawns: { PartRecord } = {}
	local primaryActions: { PartRecord } = {}
	local hubShops: { PartRecord } = {}
	local headroomTargets: { PartRecord } = {}
	local floorTops: { number } = {}
	local lowestFloorY = math.huge

	for _, rec in ipairs(records) do
		local isMicro = rec.tags.MicroProp
			or rec.tags.Foliage
			or hasAncestorTagOrName(rec.instance, "MicroProp", "micro")
			or hasAncestorTagOrName(rec.instance, "Foliage", "foliage")

		local isGreybox = rec.tags.Greybox
			or hasAncestorTagOrName(rec.instance, "Greybox", "greybox")
			or hasAncestorTagOrName(rec.instance, "Greybox", "blockout")

		-- Gate 1: Anchored obligatorio
		if not rec.anchored and not rec.tags.AllowedUnanchored then
			addIssue("ERROR", "UNANCHORED_PART", rec.path, "Pieza con Anchored = false (sin tag AllowedUnanchored).")
		end

		-- Gate 2: Greybox residual en modo Final
		if mode == "Final" and isGreybox then
			addIssue("ERROR", "RESIDUAL_GREYBOX", rec.path, "Primitiva de greybox residual presente en modo Final.")
		end

		-- Gate 3: CollisionFidelity y física en Micro-props / Decoración
		if rec.collisionFidelity == "PreciseConvexDecomposition" then
			if isMicro or not rec.tags.AllowedPreciseCollision then
				addIssue("ERROR", "PRECISE_COLLISION", rec.path, "MeshPart con CollisionFidelity = PreciseConvexDecomposition (usar Box o Hull).")
			end
		end
		if isMicro then
			if rec.canCollide then
				addIssue("ERROR", "MICRO_COLLIDABLE", rec.path, "Micro-prop/follaje con CanCollide = true.")
			end
			if rec.castShadow then
				addIssue("WARN", "MICRO_CAST_SHADOW", rec.path, "Micro-prop/follaje con CastShadow = true (recomendado false en móvil).")
			end
		end

		-- Clasificación para gates espaciales
		if rec.className == "SpawnLocation" or rec.tags.MapSpawn then
			table.insert(spawns, rec)
			table.insert(headroomTargets, rec)
		end
		if rec.tags.PrimaryAction then
			table.insert(primaryActions, rec)
		end
		if rec.tags.HubShop then
			table.insert(hubShops, rec)
		end
		if rec.tags.Corridor or rec.tags.Doorway then
			table.insert(headroomTargets, rec)
		end

		-- Detección de suelos para elevación y soporte base
		local sx = rec.aabb.maxX - rec.aabb.minX
		local sy = rec.aabb.maxY - rec.aabb.minY
		local sz = rec.aabb.maxZ - rec.aabb.minZ
		local looksLikeFloor = rec.tags.WalkableFloor
			or rec.tags.Ground
			or (rec.canCollide and sx >= 12 and sz >= 12 and sy <= 8)

		if looksLikeFloor then
			table.insert(floorTops, rec.aabb.maxY)
			if rec.aabb.maxY < lowestFloorY then
				lowestFloorY = rec.aabb.maxY
			end
		end
	end

	-- Gate 4: Distancias desde SpawnLocation
	if #spawns == 0 then
		addIssue("ERROR", "MISSING_SPAWN", "Workspace", "No se encontró ningún SpawnLocation (ni tag MapSpawn).")
	else
		local spawn = spawns[1]
		local sx, sy, sz = aabbCenter(spawn.aabb)

		if #primaryActions == 0 then
			addIssue("WARN", "NO_PRIMARY_ACTION_TAG", "Map", "No hay instancias etiquetadas con PrimaryAction para auditar tiempo de recorrido.")
		else
			local minDist = math.huge
			local closestPath = ""
			for _, act in ipairs(primaryActions) do
				local ax, ay, az = aabbCenter(act.aabb)
				local d = distance3D(sx, sy, sz, ax, ay, az)
				if d < minDist then
					minDist = d
					closestPath = act.path
				end
			end
			if minDist > CONFIG.PRIMARY_ACTION_HARD_MAX then
				addIssue("ERROR", "SPAWN_TO_ACTION_FAR", closestPath, string.format("Acción principal demasiado lejos del spawn: %.1f studs (máx. duro %d).", minDist, CONFIG.PRIMARY_ACTION_HARD_MAX))
			elseif minDist < CONFIG.PRIMARY_ACTION_IDEAL_MIN or minDist > CONFIG.PRIMARY_ACTION_IDEAL_MAX then
				addIssue("WARN", "SPAWN_TO_ACTION_SUBOPTIMAL", closestPath, string.format("Acción principal a %.1f studs del spawn (ideal %d–%d studs).", minDist, CONFIG.PRIMARY_ACTION_IDEAL_MIN, CONFIG.PRIMARY_ACTION_IDEAL_MAX))
			end
		end

		for _, shop in ipairs(hubShops) do
			local ax, ay, az = aabbCenter(shop.aabb)
			local d = distance3D(sx, sy, sz, ax, ay, az)
			if d > CONFIG.HUB_SHOP_HARD_MAX then
				addIssue("ERROR", "HUB_SHOP_TOO_FAR", shop.path, string.format("Tienda/Hub a %.1f studs del spawn (máx. duro %d).", d, CONFIG.HUB_SHOP_HARD_MAX))
			elseif d > CONFIG.HUB_SHOP_IDEAL_MAX then
				addIssue("WARN", "HUB_SHOP_SUBOPTIMAL", shop.path, string.format("Tienda/Hub a %.1f studs del spawn (ideal %d–%d studs).", d, CONFIG.HUB_SHOP_IDEAL_MIN, CONFIG.HUB_SHOP_IDEAL_MAX))
			end
		end
	end

	-- Gate 5: Altura libre (Headroom >= 14 studs sobre Spawn, Corridors y Doorways)
	for _, target in ipairs(headroomTargets) do
		local shrink = 0.5
		local probe: AABB = {
			minX = target.aabb.minX + shrink,
			maxX = math.max(target.aabb.minX + shrink + 0.1, target.aabb.maxX - shrink),
			minY = target.aabb.maxY + 0.5,
			maxY = target.aabb.maxY + CONFIG.MIN_HEADROOM_STUDS,
			minZ = target.aabb.minZ + shrink,
			maxZ = math.max(target.aabb.minZ + shrink + 0.1, target.aabb.maxZ - shrink),
		}
		for _, other in ipairs(records) do
			if other ~= target and other.canCollide and aabbIntersects(probe, other.aabb) then
				local clearance = other.aabb.minY - target.aabb.maxY
				addIssue("ERROR", "LOW_HEADROOM", target.path, string.format("Techo/obstáculo '%s' deja solo %.1f studs de altura libre (mín. %d).", other.path, clearance, CONFIG.MIN_HEADROOM_STUDS))
				break
			end
		end
	end

	-- Gate 6: Props flotando (soporte AABB inferior > 0.15 studs)
	for _, rec in ipairs(records) do
		local skipFloat = rec.tags.IntentionalFloating
			or rec.tags.WalkableFloor
			or rec.tags.Ground
			or rec.tags.Ceiling
			or rec.tags.Wall
			or rec.className == "SpawnLocation"

		if not skipFloat then
			local highestSupport = -math.huge
			for _, cand in ipairs(records) do
				if cand ~= rec and cand.aabb.maxY <= (rec.aabb.minY + 0.25) then
					if xzOverlaps(rec.aabb, cand.aabb, 0.0) then
						if cand.aabb.maxY > highestSupport then
							highestSupport = cand.aabb.maxY
						end
					end
				end
			end

			if highestSupport == -math.huge then
				if lowestFloorY < math.huge and (rec.aabb.minY - lowestFloorY) > CONFIG.MAX_FLOAT_GAP_STUDS then
					addIssue("ERROR", "FLOATING_NO_SUPPORT", rec.path, string.format("Objeto sin soporte debajo a %.2f studs sobre el piso base.", rec.aabb.minY - lowestFloorY))
				end
			else
				local gap = rec.aabb.minY - highestSupport
				if gap > CONFIG.MAX_FLOAT_GAP_STUDS then
					addIssue("ERROR", "FLOATING_GAP", rec.path, string.format("Objeto flotando %.2f studs sobre su soporte más cercano (máx. %.2f).", gap, CONFIG.MAX_FLOAT_GAP_STUDS))
				end
			end
		end
	end

	-- Gate 7: Duplicados exactos / Z-fighting obvio + Verticalidad (Anti-Planicie)
	for i = 1, #records do
		local a = records[i]
		local acx, acy, acz = aabbCenter(a.aabb)
		local asx, asy, asz = a.aabb.maxX - a.aabb.minX, a.aabb.maxY - a.aabb.minY, a.aabb.maxZ - a.aabb.minZ
		for j = i + 1, #records do
			local b = records[j]
			local bcx, bcy, bcz = aabbCenter(b.aabb)
			if
				math.abs(acx - bcx) <= CONFIG.DUPLICATE_CENTER_EPS
				and math.abs(acy - bcy) <= CONFIG.DUPLICATE_CENTER_EPS
				and math.abs(acz - bcz) <= CONFIG.DUPLICATE_CENTER_EPS
			then
				local bsx, bsy, bsz = b.aabb.maxX - b.aabb.minX, b.aabb.maxY - b.aabb.minY, b.aabb.maxZ - b.aabb.minZ
				if
					math.abs(asx - bsx) <= CONFIG.DUPLICATE_SIZE_EPS
					and math.abs(asy - bsy) <= CONFIG.DUPLICATE_SIZE_EPS
					and math.abs(asz - bsz) <= CONFIG.DUPLICATE_SIZE_EPS
				then
					addIssue("WARN", "Z_FIGHTING_DUPLICATE", a.path, string.format("Solapamiento idéntico con '%s' (posible Z-fighting o doble spawn).", b.path))
				end
			end
		end
	end

	if #floorTops >= 2 then
		local minF, maxF = math.huge, -math.huge
		for _, y in ipairs(floorTops) do
			if y < minF then minF = y end
			if y > maxF then maxF = y end
		end
		if (maxF - minF) < CONFIG.MIN_VERTICALITY_DELTA then
			addIssue("WARN", "FLAT_MAP_WARNING", "Map", string.format("Variación vertical de pisos muy baja (ΔY = %.2f studs). Agregar desniveles, zócalos o terrazas.", maxF - minF))
		end
	end

	local stats = {
		totalParts = #records,
		spawns = #spawns,
		primaryActions = #primaryActions,
		hubShops = #hubShops,
		mode = mode,
	}

	return issues, stats
end

-- ============================================================================
-- Reporte Markdown & Salida
-- ============================================================================

local function buildMarkdownReport(placePath: string, issues: { Issue }, stats: { [string]: any }): (string, number, number)
	local errorCount = 0
	local warnCount = 0
	for _, iss in ipairs(issues) do
		if iss.severity == "ERROR" then
			errorCount += 1
		else
			warnCount += 1
		end
	end

	local status = if errorCount == 0 then "PASS" else "FAIL"
	local lines: { string } = {
		"# Map Spatial Audit Report (Harness v1.4)",
		"",
		string.format("- **Resultado (`checks.map_audit`):** `%s`", string.lower(status)),
		string.format("- **Archivo auditado:** `%s`", placePath),
		string.format("- **Modo:** `%s`", stats.mode),
		string.format("- **BaseParts analizadas:** `%d` | **Spawns:** `%d` | **PrimaryAction:** `%d` | **HubShops:** `%d`", stats.totalParts, stats.spawns, stats.primaryActions, stats.hubShops),
		string.format("- **Errores bloqueantes:** `%d` | **Advertencias:** `%d`", errorCount, warnCount),
		"",
	}

	if #issues == 0 then
		table.insert(lines, "Sin hallazgos. Todas las métricas espaciales y de colisión pasaron correctamente.")
	else
		table.insert(lines, "| Severidad | Código | Instancia | Detalle |")
		table.insert(lines, "| :--- | :--- | :--- | :--- |")
		for _, iss in ipairs(issues) do
			table.insert(lines, string.format("| `%s` | `%s` | `%s` | %s |", iss.severity, iss.code, iss.path, iss.message))
		end
	end

	return table.concat(lines, "\n") .. "\n", errorCount, warnCount
end

local placePath, mode, rootName, outPath = parseArgs(process.args)

if not fs.isFile(placePath) then
	print(string.format("[ERROR] No se encontró el archivo: %s", placePath))
	process.exit(2)
end

local game = roblox.deserializePlace(fs.readFile(placePath))
local workspace = game:GetService("Workspace")
local root = findMapRoot(workspace, rootName)
local records = collectParts(root)
local issues, stats = runAudit(records, mode)
local report, errorCount, warnCount = buildMarkdownReport(placePath, issues, stats)

ensureDir(outPath)
fs.writeFile(outPath, report)

print(string.format("[map-audit] %s | errors=%d warnings=%d parts=%d -> %s", if errorCount == 0 then "PASS" else "FAIL", errorCount, warnCount, stats.totalParts, outPath))
process.exit(if errorCount == 0 then 0 else 1)