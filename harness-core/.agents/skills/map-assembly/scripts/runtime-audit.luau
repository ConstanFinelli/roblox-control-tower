--!strict
-- .agents/skills/map-assembly/scripts/runtime-audit.luau
-- Auditoría espacial efímera en Studio Playtest vía MCP Roblox_Studio (Harness v1.4)
-- No va en src/: el agente lee este archivo y lo ejecuta directamente en Playtest.

local CollectionService = game:GetService("CollectionService")
local Lighting = game:GetService("Lighting")
local Workspace = game:GetService("Workspace")

type AuditIssue = {
	severity: "ERROR" | "WARN",
	code: string,
	path: string,
	message: string,
}

local CONFIG = {
	MODE = "Final" :: "Final" | "Greybox",
	LEGACY_MODE = "auto" :: "auto" | "on" | "off", -- "auto" activa modo legacy si el mapa tiene 0 tags del harness
	PRIMARY_ACTION_HARD_MAX = 110,
	HUB_SHOP_HARD_MAX = 180,
	MIN_HEADROOM_STUDS = 14,
	MAX_FLOAT_GAP_STUDS = 0.15,
	MIN_VERTICALITY_DELTA = 1.5,
	RAYCAST_DOWN_DISTANCE = 64,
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

local function findMapRoot(): Instance
	local tagged = CollectionService:GetTagged("MapRoot")
	if #tagged > 0 then
		return tagged[1]
	end
	return Workspace:FindFirstChild("Map") or Workspace
end

local function getWorldAABBSizeAndY(part: BasePart): (number, number, number, number, number)
	local cf = part.CFrame
	local sz = part.Size
	local hx = (math.abs(cf.RightVector.X) * sz.X + math.abs(cf.UpVector.X) * sz.Y + math.abs(cf.LookVector.X) * sz.Z) * 0.5
	local hy = (math.abs(cf.RightVector.Y) * sz.X + math.abs(cf.UpVector.Y) * sz.Y + math.abs(cf.LookVector.Y) * sz.Z) * 0.5
	local hz = (math.abs(cf.RightVector.Z) * sz.X + math.abs(cf.UpVector.Z) * sz.Y + math.abs(cf.LookVector.Z) * sz.Z) * 0.5
	return hx * 2, hy * 2, hz * 2, cf.Position.Y - hy, cf.Position.Y + hy
end

local function hasTagInAncestors(inst: Instance, tagA: string, tagB: string?): boolean
	local curr: Instance? = inst
	while curr ~= nil and curr ~= Workspace do
		if CollectionService:HasTag(curr, tagA) or (tagB ~= nil and CollectionService:HasTag(curr, tagB)) then
			return true
		end
		curr = curr.Parent
	end
	return false
end

local function runRuntimeAudit(mapRoot: Instance, auditMode: "Final" | "Greybox")
	local issues: { AuditIssue } = {}
	local parts: { BasePart } = {}

	local function addIssue(severity: "ERROR" | "WARN", code: string, inst: Instance, message: string)
		table.insert(issues, {
			severity = severity,
			code = code,
			path = inst:GetFullName(),
			message = message,
		})
	end

	-- Paso 1: Recolección y autodetección de modo legacy
	local harnessTagCount = 0
	local lowestFloorY = math.huge
	local floorTops: { number } = {}
	local meshPartCount = 0

	for _, desc in ipairs(mapRoot:GetDescendants()) do
		for _, tagName in ipairs(CollectionService:GetTags(desc)) do
			if HARNESS_TAGS[tagName] then
				harnessTagCount += 1
			end
		end

		if desc:IsA("BasePart") then
			table.insert(parts, desc)
			if desc:IsA("MeshPart") then
				meshPartCount += 1
			end

			local sx, sy, sz, _, maxY = getWorldAABBSizeAndY(desc)
			local looksLikeFloor = CollectionService:HasTag(desc, "WalkableFloor")
				or CollectionService:HasTag(desc, "Ground")
				or (desc.CanCollide and sx >= 12 and sz >= 12 and sy <= 8)

			if looksLikeFloor then
				table.insert(floorTops, maxY)
				if maxY < lowestFloorY then
					lowestFloorY = maxY
				end
			end
		end
	end

	local isLegacy = if CONFIG.LEGACY_MODE == "on"
		then true
		elseif CONFIG.LEGACY_MODE == "off" then false
		else (harnessTagCount == 0)

	-- Diagnóstico de Lighting / Atmosphere
	local hasAtmosphere = Lighting:FindFirstChildOfClass("Atmosphere") ~= nil
	local hasPostProcessing = (Lighting:FindFirstChildOfClass("ColorCorrectionEffect") ~= nil)
		or (Lighting:FindFirstChildOfClass("BloomEffect") ~= nil)
		or (Lighting:FindFirstChildOfClass("SunRaysEffect") ~= nil)

	if not hasAtmosphere then
		addIssue("WARN", "MISSING_ATMOSPHERE", Lighting, "Lighting no tiene Atmosphere.")
	end
	if not hasPostProcessing then
		addIssue("WARN", "NO_POST_PROCESSING", Lighting, "Lighting no tiene ColorCorrectionEffect/BloomEffect.")
	end

	-- Paso 2: Auditoría espacial
	local spawns: { BasePart } = {}
	local primaryActions: { BasePart } = {}
	local hubShops: { BasePart } = {}
	local headroomTargets: { BasePart } = {}
	local floatSeverity: "ERROR" | "WARN" = if isLegacy then "WARN" else "ERROR"

	for _, desc in ipairs(parts) do
		local micro = hasTagInAncestors(desc, "MicroProp", "Foliage")
		local greybox = hasTagInAncestors(desc, "Greybox", nil)
		local sx, sy, sz, minY = getWorldAABBSizeAndY(desc)

		-- 1. Anchored
		if not desc.Anchored and not CollectionService:HasTag(desc, "AllowedUnanchored") then
			addIssue("ERROR", "UNANCHORED_PART", desc, "Anchored = false sin tag AllowedUnanchored.")
		end

		-- 2. Greybox residual
		if auditMode == "Final" and greybox then
			addIssue("ERROR", "RESIDUAL_GREYBOX", desc, "Primitiva de greybox residual en modo Final.")
		end

		-- 3. CollisionFidelity y micro-props
		if desc:IsA("MeshPart") and desc.CollisionFidelity == Enum.CollisionFidelity.PreciseConvexDecomposition then
			if micro or not CollectionService:HasTag(desc, "AllowedPreciseCollision") then
				addIssue("ERROR", "PRECISE_COLLISION", desc, "MeshPart con CollisionFidelity = PreciseConvexDecomposition.")
			end
		end
		if micro then
			if desc.CanCollide then
				addIssue("ERROR", "MICRO_COLLIDABLE", desc, "Micro-prop/follaje con CanCollide = true.")
			end
			if desc.CastShadow then
				addIssue("WARN", "MICRO_CAST_SHADOW", desc, "Micro-prop/follaje con CastShadow = true.")
			end
		end

		-- 4. Floating check con Raycast real (heurística suave en modo legacy)
		local isWallLike = isLegacy and (sy >= 6 and math.min(sx, sz) <= sy * 0.5)
		local isHighStructure = isLegacy and (lowestFloorY < math.huge and (minY - lowestFloorY) >= 8)
		local skipFloat = CollectionService:HasTag(desc, "IntentionalFloating")
			or CollectionService:HasTag(desc, "WalkableFloor")
			or CollectionService:HasTag(desc, "Ground")
			or CollectionService:HasTag(desc, "Ceiling")
			or CollectionService:HasTag(desc, "Wall")
			or desc:IsA("SpawnLocation")
			or isWallLike
			or isHighStructure

		if not skipFloat then
			local params = RaycastParams.new()
			params.FilterType = Enum.RaycastFilterType.Exclude
			params.FilterDescendantsInstances = { desc }
			params.IgnoreWater = true

			local origin = Vector3.new(desc.Position.X, minY + 0.2, desc.Position.Z)
			local hit = Workspace:Raycast(origin, Vector3.new(0, -CONFIG.RAYCAST_DOWN_DISTANCE, 0), params)
			if hit == nil then
				addIssue(floatSeverity, if isLegacy then "FLOATING_LEGACY_SUSPECT" else "FLOATING_NO_SUPPORT", desc, "Sin soporte detectado por raycast en 64 studs hacia abajo.")
			else
				local gap = minY - hit.Position.Y
				if gap > CONFIG.MAX_FLOAT_GAP_STUDS then
					addIssue(floatSeverity, if isLegacy then "FLOATING_LEGACY_SUSPECT" else "FLOATING_GAP", desc, string.format("Flotando %.2f studs sobre '%s'.", gap, hit.Instance:GetFullName()))
				end
			end
		end

		if desc:IsA("SpawnLocation") or CollectionService:HasTag(desc, "MapSpawn") then
			table.insert(spawns, desc)
			table.insert(headroomTargets, desc)
		end
		if CollectionService:HasTag(desc, "PrimaryAction") then
			table.insert(primaryActions, desc)
		end
		if CollectionService:HasTag(desc, "HubShop") then
			table.insert(hubShops, desc)
		end
		if CollectionService:HasTag(desc, "Corridor") or CollectionService:HasTag(desc, "Doorway") then
			table.insert(headroomTargets, desc)
		end
	end

	-- 5. Distancias desde SpawnLocation
	if #spawns == 0 then
		addIssue("ERROR", "MISSING_SPAWN", mapRoot, "No se encontró SpawnLocation (ni tag MapSpawn).")
	else
		local spawnPos = spawns[1].Position
		if #primaryActions == 0 then
			addIssue("WARN", "NO_PRIMARY_ACTION_TAG", mapRoot, "Sin instancias con tag PrimaryAction para auditar distancia desde spawn.")
		else
			local minDist = math.huge
			local closest: BasePart = primaryActions[1]
			for _, act in ipairs(primaryActions) do
				local d = (act.Position - spawnPos).Magnitude
				if d < minDist then
					minDist = d
					closest = act
				end
			end
			if minDist > CONFIG.PRIMARY_ACTION_HARD_MAX then
				addIssue("ERROR", "SPAWN_TO_ACTION_FAR", closest, string.format("Acción principal a %.1f studs (máx. %d).", minDist, CONFIG.PRIMARY_ACTION_HARD_MAX))
			end
		end

		for _, shop in ipairs(hubShops) do
			local d = (shop.Position - spawnPos).Magnitude
			if d > CONFIG.HUB_SHOP_HARD_MAX then
				addIssue("ERROR", "HUB_SHOP_TOO_FAR", shop, string.format("Tienda/Hub a %.1f studs (máx. %d).", d, CONFIG.HUB_SHOP_HARD_MAX))
			end
		end
	end

	-- 6. Altura libre (>= 14 studs)
	for _, target in ipairs(headroomTargets) do
		local _, _, _, _, maxY = getWorldAABBSizeAndY(target)
		local params = RaycastParams.new()
		params.FilterType = Enum.RaycastFilterType.Exclude
		params.FilterDescendantsInstances = { target }

		local origin = Vector3.new(target.Position.X, maxY + 0.5, target.Position.Z)
		local hit = Workspace:Raycast(origin, Vector3.new(0, CONFIG.MIN_HEADROOM_STUDS - 0.5, 0), params)
		if hit ~= nil and hit.Instance:IsA("BasePart") and hit.Instance.CanCollide then
			local clearance = hit.Position.Y - maxY
			addIssue("ERROR", "LOW_HEADROOM", target, string.format("Techo '%s' a solo %.1f studs (mín. %d).", hit.Instance:GetFullName(), clearance, CONFIG.MIN_HEADROOM_STUDS))
		end
	end

	-- 7. Verticalidad (Anti-Planicie)
	if #floorTops >= 2 then
		local minF, maxF = math.huge, -math.huge
		for _, y in ipairs(floorTops) do
			if y < minF then minF = y end
			if y > maxF then maxF = y end
		end
		if (maxF - minF) < CONFIG.MIN_VERTICALITY_DELTA then
			addIssue("WARN", "FLAT_MAP_WARNING", mapRoot, string.format("Variación vertical baja (ΔY = %.2f studs). Considerar zócalos, terrazas o desniveles.", maxF - minF))
		end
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

	local lines = {
		"# Map Runtime Audit Report (Harness v1.4)",
		"",
		string.format("- **Resultado (`checks.map_audit`):** `%s`", if errorCount == 0 then "pass" else "fail"),
		string.format("- **Raíz auditada:** `%s` | **Modo:** `%s` | **Modo Legacy:** `%s`", mapRoot:GetFullName(), auditMode, tostring(isLegacy)),
		string.format("- **BaseParts:** `%d` (`MeshParts`: `%d`) | **Lighting:** `Atmosphere=%s`, `PostProcessing=%s`", #parts, meshPartCount, tostring(hasAtmosphere), tostring(hasPostProcessing)),
		string.format("- **Errores:** `%d` | **Advertencias:** `%d`", errorCount, warnCount),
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

	print(table.concat(lines, "\n"))
end

runRuntimeAudit(findMapRoot(), CONFIG.MODE)