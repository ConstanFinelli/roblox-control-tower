-- inject_map.luau
-- Lune script for build_mode = "map-injection":
-- Takes a Studio-authored base.rbxl (containing 3D terrain, lighting, models)
-- and injects ReplicatedStorage, ServerScriptService, StarterPlayer, StarterGui
-- from a Rojo-compiled code .rbxl without overwriting Studio geometry.

local fs = require("@lune/fs")
local process = require("@lune/process")
local roblox = require("@lune/roblox")

local basePath = process.args[1] or "base.rbxl"
local codePath = process.args[2] or "build/code-only.rbxl"
local outPath = process.args[3] or "build/release.rbxl"

local basePlace = roblox.deserializePlace(fs.readFile(basePath))
local codePlace = roblox.deserializePlace(fs.readFile(codePath))

local CODE_SERVICES = {
	"ReplicatedStorage",
	"ServerScriptService",
	"StarterPlayer",
	"StarterGui",
}

for _, serviceName in ipairs(CODE_SERVICES) do
	local srcService = codePlace:GetService(serviceName)
	local dstService = basePlace:GetService(serviceName)

	for _, existing in ipairs(dstService:GetChildren()) do
		existing:Destroy()
	end
	for _, child in ipairs(srcService:GetChildren()) do
		child:Clone().Parent = dstService
	end
end

fs.writeFile(outPath, roblox.serializePlace(basePlace))
print(string.format("[inject_map] Wrote %s from %s + %s", outPath, basePath, codePath))
