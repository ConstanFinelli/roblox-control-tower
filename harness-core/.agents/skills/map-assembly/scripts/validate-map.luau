--!strict
-- .agents/skills/map-assembly/scripts/validate-map.luau
-- Validador espacial determinístico para Harness v1.4 (Lune 0.8+)
-- Uso: lune run .agents/skills/map-assembly/scripts/validate-map.luau build.rbxl [--mode=Final|Greybox] [--legacy|--strict] [--root=Map] [--out=docs/qa/map-audit.md]

local fs = require("@lune/fs")
local process = require("@lune/process")
local roblox = require("@lune/roblox")

type LegacyMode = "auto" | "on" | "off"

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

type LightingSummary = {
	hasAtmosphere: boolean,
	hasPostProcessing: boolean,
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

local HARNESS_TAGS: { [string]: boolean } = {
	MapRoot = true,
	WalkableFloor = true,
	Ground = true,
	Wall = true,
	Ceiling = true,
	PrimaryAction = true,
	HubShop = true,
	MicroProp = true,
	Foliage = true,
	IntentionalFloating = true,
}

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

-- ============================================================================
-- CLI Args
-- ============================================================================

local function parseArgs(args: { string }): (string, string, string?, string, LegacyMode)
	local placePath = ""
	local mode = "Final"
	local rootName: string? = nil
	local outPath = "docs/qa/map-audit.md"
	local legacyMode: LegacyMode = "auto"

	for _, arg in ipairs(args) do
		if arg == "--legacy" then
			legacyMode = "on"
		elseif arg == "--strict" then
			legacyMode = "off"
		elseif string.sub(arg, 1, 7) == "--mode=" then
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
		print("Uso: lune run .agents/skills/map-assembly/scripts/validate-map.luau <archivo.rbxl> [--mode=Final|Greybox] [--legacy|--strict] [--root=Map] [--out=docs/qa/map-audit.md]")
		process.exit(2)
	end

	return placePath, mode, rootName, outPath, legacyMode
end

-- ============================================================================
-- Utilidades DOM & Geometría
-- ============================================================================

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

local function xzOverlaps(a: AABB, b: AABB): boolean
	return a.minX < b.maxX and a.maxX > b.minX and a.minZ < b.maxZ and a.maxZ > b.minZ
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

local function inspectLighting(game: any): LightingSummary
	local summary: LightingSummary = {
		hasAtmosphere = false,
		hasPostProcessing = false,
	}
	local ok, lighting = pcall(function()
		return game:GetService("Lighting")
	end)
	if not ok or lighting == nil then
		return summary
	end
	for _, child in ipairs(lighting:GetChildren()) do
		if child.ClassName == "Atmosphere" then
			summary.hasAtmosphere = true
		elseif child.ClassName == "ColorCorrectionEffect" or child.ClassName == "BloomEffect" or child.ClassName == "SunRaysEffect" then
			summary.hasPostProcessing = true
		end
	end
	return summary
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
		if readTagSet(child).MapRoot then
			return child
		end
	end
	return workspace:FindFirstChild("Map") or workspace
end

local function collectParts(root: any): ({ PartRecord }, number)
	local records: { PartRecord } = {}
	local harnessTagCount = 0

	for _, desc in ipairs(root:GetDescendants()) do
		local tags = readTagSet(desc)
		for tagName in pairs(tags) do
			if HARNESS_TAGS[tagName] then
				harnessTagCount += 1
			end
		end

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
				tags = tags,
			})
		end
	end

	return records, harnessTagCount
end

local function runAudit(records: { PartRecord }, mode: string, isLegacy: boolean, lighting: LightingSummary): ({ Issue }, { [string]: any })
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
	local meshPartCount = 0

	-- Diagnóstico rápido de Atmósfera (clave para /map-retrofit)
	if not lighting.hasAtmosphere then
		addIssue("WARN", "MISSING_ATMOSPHERE", "Lighting", "Lighting no tiene un objeto Atmosphere (el mapa pierde profundidad atmosférica).")
	end
	if not lighting.hasPostProcessing then
		addIssue("WARN", "NO_POST_PROCESSING", "Lighting", "Lighting no tiene ColorCorrectionEffect/BloomEffect.")
	end

	for _, rec in ipairs(records) do
		if rec.className == "MeshPart" then
			meshPartCount += 1
		end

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

		-- Gate 3: CollisionFidelity y física en Micro-props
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
			addIssue("WARN", "NO_PRIMARY_ACTION_TAG", "Map", "No hay instancias etiquetadas con PrimaryAction para auditar distancia desde spawn.")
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

	-- Gate 5: Altura libre (Headroom >= 14 studs)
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

	-- Gate 6: Props flotando (en modo legacy aplica heurísticas y reporta WARN)
	local floatSeverity: "ERROR" | "WARN" = if isLegacy then "WARN" else "ERROR"
	for _, rec in ipairs(records) do
		local sx = rec.aabb.maxX - rec.aabb.minX
		local sy = rec.aabb.maxY - rec.aabb.minY
		local sz = rec.aabb.maxZ - rec.aabb.minZ

		local isWallLike = isLegacy and (sy >= 6 and math.min(sx,