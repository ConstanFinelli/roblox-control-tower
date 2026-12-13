--!strict
-- .agents/skills/build/scripts/run-tests.luau
-- Runner determinístico de Unit Tests en Lune (< 1s, sin Studio) — Harness v2.0
-- Uso: lune run .agents/skills/build/scripts/run-tests.luau [--dir=tests] [--out=docs/qa/test-report.md] [--allow-empty]

local fs = require("@lune/fs")
local luau = require("@lune/luau")
local process = require("@lune/process")
local roblox = require("@lune/roblox")
local task = require("@lune/task")

type TestFailure = {
	file: string,
	suite: string,
	name: string,
	err: string,
}

local function parseArgs(args: { string }): (string, string, boolean)
	local testDir = "tests"
	local outPath = "docs/qa/test-report.md"
	local allowEmpty = false

	for _, arg in ipairs(args) do
		if arg == "--allow-empty" then
			allowEmpty = true
		elseif string.sub(arg, 1, 6) == "--dir=" then
			testDir = string.sub(arg, 7)
		elseif string.sub(arg, 1, 6) == "--out=" then
			outPath = string.sub(arg, 7)
		end
	end

	return testDir, outPath, allowEmpty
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

local function collectSpecFiles(dir: string, out: { string })
	if not fs.isDir(dir) then
		return
	end
	local entries = fs.readDir(dir)
	table.sort(entries)
	for _, entry in ipairs(entries) do
		local fullPath = dir .. "/" .. entry
		if fs.isDir(fullPath) then
			collectSpecFiles(fullPath, out)
		elseif fs.isFile(fullPath) and string.sub(entry, -10) == ".spec.luau" then
			table.insert(out, fullPath)
		end
	end
end

-- ============================================================================
-- Expect DSL + Deep Equal
-- ============================================================================

local function deepEqual(a: any, b: any): boolean
	if a == b then
		return true
	end
	if type(a) ~= "table" or type(b) ~= "table" then
		return false
	end
	for k, v in pairs(a) do
		if not deepEqual(v, b[k]) then
			return false
		end
	end
	for k in pairs(b) do
		if a[k] == nil then
			return false
		end
	end
	return true
end

local function makeMatcher(actual: any, inverted: boolean)
	local function check(cond: boolean, msg: string)
		local passed = if inverted then (not cond) else cond
		if not passed then
			error((if inverted then "[NOT] " else "") .. msg, 3)
		end
	end

	local m: { [string]: any } = {}

	function m.toBe(expected: any)
		check(actual == expected, string.format("Esperado %s, recibido %s", tostring(expected), tostring(actual)))
	end

	function m.toEqual(expected: any)
		check(deepEqual(actual, expected), string.format("Tablas/valores no son iguales (esperado %s, recibido %s)", tostring(expected), tostring(actual)))
	end

	function m.toBeCloseTo(expected: number, tolerance: number?)
		local eps = tolerance or 1e-4
		local ok = type(actual) == "number" and math.abs(actual - expected) <= eps
		check(ok, string.format("Esperado %s ± %g, recibido %s", tostring(expected), eps, tostring(actual)))
	end

	function m.toBeTruthy()
		check(actual ~= nil and actual ~= false, string.format("Esperado valor truthy, recibido %s", tostring(actual)))
	end

	function m.toBeFalsy()
		check(actual == nil or actual == false, string.format("Esperado valor falsy, recibido %s", tostring(actual)))
	end

	function m.toBeNil()
		check(actual == nil, string.format("Esperado nil, recibido %s", tostring(actual)))
	end

	function m.toBeGreaterThan(n: number)
		check(type(actual) == "number" and actual > n, string.format("Esperado > %s, recibido %s", tostring(n), tostring(actual)))
	end

	function m.toBeLessThan(n: number)
		check(type(actual) == "number" and actual < n, string.format("Esperado < %s, recibido %s", tostring(n), tostring(actual)))
	end

	function m.toContain(item: any)
		local found = false
		if type(actual) == "string" and type(item) == "string" then
			found = string.find(actual, item, 1, true) ~= nil
		elseif type(actual) == "table" then
			for _, v in pairs(actual) do
				if deepEqual(v, item) then
					found = true
					break
				end
			end
		end
		check(found, string.format("Esperado que contenga %s", tostring(item)))
	end

	function m.toThrow(pattern: string?)
		if type(actual) ~= "function" then
			error("expect(fn).toThrow() requiere una función", 2)
		end
		local ok, err = pcall(actual)
		local threw = not ok
		if threw and pattern ~= nil then
			threw = string.find(tostring(err), pattern, 1, true) ~= nil
		end
		check(threw, string.format("Esperado que lance error%s, pero no ocurrió (err=%s)", if pattern then (" con '" .. pattern .. "'") else "", tostring(err)))
	end

	if not inverted then
		m.never = makeMatcher(actual, true)
	end

	return m
end

-- ============================================================================
-- Cargador de Módulos Luau con Datatypes de Roblox
-- ============================================================================

local moduleCache: { [string]: any } = {}

local function createRobloxEnv(extra: { [string]: any }?): { [string]: any }
	local env: { [string]: any } = {
		-- Datatypes & utilidades Roblox desde @lune/roblox
		Vector2 = roblox.Vector2,
		Vector3 = roblox.Vector3,
		CFrame = roblox.CFrame,
		Color3 = roblox.Color3,
		UDim = roblox.UDim,
		UDim2 = roblox.UDim2,
		Rect = roblox.Rect,
		Enum = roblox.Enum,
		Instance = roblox.Instance,
		BrickColor = roblox.BrickColor,
		NumberRange = roblox.NumberRange,
		ColorSequence = roblox.ColorSequence,
		NumberSequence = roblox.NumberSequence,
		task = task,
	}

	if extra ~= nil then
		for k, v in pairs(extra) do
			env[k] = v
		end
	end

	return setmetatable(env, { __index = _G }) :: any
end

local function loadModule(relPath: string, mocks: { [string]: any }?, bypassCache: boolean?): any
	if not bypassCache and mocks == nil and moduleCache[relPath] ~= nil then
		return moduleCache[relPath]
	end
	if not fs.isFile(relPath) then
		error("loadModule: no existe el archivo " .. relPath, 2)
	end
	local source = fs.readFile(relPath)
	local bytecode = luau.compile(source)
	local env = createRobloxEnv(mocks)
	env.loadModule = loadModule
	local chunk = luau.load(bytecode, {
		debugName = "@" .. relPath,
		environment = env,
	})
	local result = chunk()
	if mocks == nil then
		moduleCache[relPath] = result
	end
	return result
end

-- ============================================================================
-- Ejecución de Specs
-- ============================================================================

local testDir, outPath, allowEmpty = parseArgs(process.args)
local specFiles: { string } = {}
collectSpecFiles(testDir, specFiles)

if #specFiles == 0 then
	local status = if allowEmpty then "pass" else "fail"
	ensureDir(outPath)
	fs.writeFile(
		outPath,
		string.format(
			"# Unit Test Report (Harness v2.0)\n\n- **Resultado (`checks.unit_tests`):** `%s`\n- **Specs encontrados en `%s/`:** `0`\n",
			status,
			testDir
		)
	)
	print(string.format("[tests] %s — 0 archivos *.spec.luau en %s/", string.upper(status), testDir))
	process.exit(if allowEmpty then 0 else 1)
end

local totalPassed = 0
local totalFailed = 0
local failures: { TestFailure } = {}
local startedAt = os.clock()

for _, specPath in ipairs(specFiles) do
	local suiteStack: { string } = {}
	local beforeHooks: { () -> () } = {}
	local afterHooks: { () -> () } = {}

	local function currentSuite(): string
		return if #suiteStack == 0 then "(root)" else table.concat(suiteStack, " > ")
	end

	local env = createRobloxEnv({
		loadModule = loadModule,
		expect = function(val: any)
			return makeMatcher(val, false)
		end,
		beforeEach = function(fn: () -> ())
			table.insert(beforeHooks, fn)
		end,
		afterEach = function(fn: () -> ())
			table.insert(afterHooks, fn)
		end,
		describe = function(name: string, fn: () -> ())
			local prevBefore = #beforeHooks
			local prevAfter = #afterHooks
			table.insert(suiteStack, name)
			local ok, err = pcall(fn)
			if not ok then
				totalFailed += 1
				table.insert(failures, {
					file = specPath,
					suite = currentSuite(),
					name = "(describe setup)",
					err = tostring(err),
				})
			end
			table.remove(suiteStack)
			while #beforeHooks > prevBefore do
				table.remove(beforeHooks)
			end
			while #afterHooks > prevAfter do
				table.remove(afterHooks)
			end
		end,
		it = function(name: string, fn: () -> ())
			local ok, err = pcall(function()
				for _, hook in ipairs(beforeHooks) do
					hook()
				end
				fn()
				for _, hook in ipairs(afterHooks) do
					hook()
				end
			end)
			if ok then
				totalPassed += 1
			else
				totalFailed += 1
				table.insert(failures, {
					file = specPath,
					suite = currentSuite(),
					name = name,
					err = tostring(err),
				})
			end
		end,
	})

	local okLoad, errLoad = pcall(function()
		local bytecode = luau.compile(fs.readFile(specPath))
		local chunk = luau.load(bytecode, {
			debugName = "@" .. specPath,
			environment = env,
		})
		chunk()
	end)

	if not okLoad then
		totalFailed += 1
		table.insert(failures, {
			file = specPath,
			suite = "(compile/load)",
			name = specPath,
			err = tostring(errLoad),
		})
	end
end

local elapsedMs = (os.clock() - startedAt) * 1000
local status = if totalFailed == 0 then "pass" else "fail"

local lines: { string } = {
	"# Unit Test Report (Harness v2.0)",
	"",
	string.format("- **Resultado (`checks.unit_tests`):** `%s`", status),
	string.format("- **Specs:** `%d` | **Pasaron:** `%d` | **Fallaron:** `%d` | **Duración:** `%.1f ms`", #specFiles, totalPassed, totalFailed, elapsedMs),
	"",
}

if #failures == 0 then
	table.insert(lines, "Todos los tests unitarios pasaron en verde.")
else
	table.insert(lines, "| Archivo | Suite | Caso | Error |")
	table.insert(lines, "| :--- | :--- | :--- | :--- |")
	for _, f in ipairs(failures) do
		local cleanErr = string.gsub(f.err, "\n", " ")
		table.insert(lines, string.format("| `%s` | %s | %s | `%s` |", f.file, f.suite, f.name, cleanErr))
	end
end

ensureDir(outPath)
fs.writeFile(outPath, table.concat(lines, "\n") .. "\n")

print(string.format("[tests] %s | %d passed, %d failed (%.1f ms) -> %s", string.upper(status), totalPassed, totalFailed, elapsedMs, outPath))
process.exit(if totalFailed == 0 then 0 else 1)