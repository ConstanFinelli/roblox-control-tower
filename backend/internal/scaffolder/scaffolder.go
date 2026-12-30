package scaffolder

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"roblox-control-tower/backend/internal/harnesssync"
	"roblox-control-tower/backend/internal/models"
)

var reValidSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// ScaffoldGame creates a complete Rojo 7.7+ + Harness v1.2 repository under rootDir/req.Slug.
func ScaffoldGame(rootDir, coreDir, ciDir string, req models.ScaffoldRequest) (models.ScaffoldResult, error) {
	slug := strings.TrimSpace(strings.ToLower(req.Slug))
	if !reValidSlug.MatchString(slug) {
		return models.ScaffoldResult{}, errors.New("slug inválido: usa minúsculas, números, guiones o guión bajo (ej. sky-forge)")
	}
	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = toPascalCase(slug)
	}
	genre := strings.TrimSpace(req.Genre)
	if genre == "" {
		genre = "Roblox Experience"
	}
	buildMode := req.BuildMode
	if buildMode != "map-injection" {
		buildMode = "code-only"
	}

	targetDir := filepath.Join(rootDir, slug)
	if _, err := os.Stat(targetDir); err == nil {
		return models.ScaffoldResult{}, fmt.Errorf("el directorio %s ya existe", targetDir)
	}

	pascalName := toPascalCase(slug)
	coreVersion := harnesssync.ReadCoreVersion(coreDir)
	res := models.ScaffoldResult{
		ProjectID:       slug,
		LocalPath:       targetDir,
		RojoBuildStatus: "skipped",
	}

	writeRel := func(rel string, content []byte) error {
		full := filepath.Join(targetDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(full, content, 0o644); err != nil {
			return err
		}
		res.FilesCreated = append(res.FilesCreated, rel)
		return nil
	}

	// 1. Copy syncable core files (.agents/* and root AGENTS.md) from harness-core
	coreFiles, err := harnesssync.ListCoreSyncFiles(coreDir)
	if err != nil {
		return res, fmt.Errorf("list harness-core files: %w", err)
	}
	for _, rel := range coreFiles {
		raw, err := os.ReadFile(filepath.Join(coreDir, filepath.FromSlash(rel)))
		if err != nil {
			return res, err
		}
		if err := writeRel(rel, raw); err != nil {
			return res, err
		}
	}

	// 2. Write .agents/VERSION and initialize docs/lessons.md (AGENTS.md ya viene del Paso 1)
	if err := writeRel(".agents/VERSION", []byte(coreVersion+"\n")); err != nil {
		return res, err
	}
	lessonsContent := []byte("# Lessons Learned\n\n> Memoria viva del proyecto. Leer antes de editar `src/` y registrar aquí cada bug o trampa resuelta.\n\n## Registro\n")
	if tmplLessons, err := os.ReadFile(filepath.Join(coreDir, "templates", "lessons.md.tmpl")); err == nil && len(bytes.TrimSpace(tmplLessons)) > 0 {
		lessonsContent = tmplLessons
	}
	if err := writeRel("docs/lessons.md", lessonsContent); err != nil {
		return res, err
	}

	// 3. .agents/config.yaml & .agents/state.json (v2.1)
	cfgYAML := fmt.Sprintf(`version: "%s"
build_mode: "%s"

project:
  name: "%s"
  display_name: "%s"
  genre: "%s"
  harness_version: "%s"
  rojo_project: "default.project.json"
  build_output: "build/%s.rbxlx"

references:
  roblox_brain: "${ROBLOX_BRAIN_DIR:-~/.gemini/config/skills/roblox-brain/skills}"
  roblox_dev_skill: "${ROBLOX_DEV_SKILL_DIR:-~/.gemini/config/skills/roblox-dev-skill}"
  blender_mcp_skills: "${BLENDER_MCP_SKILLS_DIR:-~/.gemini/config/plugins/antigravity-blender-mcp/skills}"

mcp:
  roblox_studio: true
  blender: true
  forgegui: false

budgets:
  code_warn_lines: 300
  code_max_lines: 450
  mobile_memory_max_mb: 450

documents:
  gdd: "docs/gdd.md"
  backlog: "docs/backlog.md"
  interfaces: "docs/architecture/interfaces.md"
  lessons: "docs/lessons.md"

roblox:
  universe_id: ""
  staging_place_id: ""
  prod_place_id: ""
`, coreVersion, buildMode, pascalName, displayName, genre, coreVersion, pascalName)
	if err := writeRel(".agents/config.yaml", []byte(cfgYAML)); err != nil {
		return res, err
	}

	stateJSON, err := json.MarshalIndent(map[string]any{
		"project_id":       slug,
		"project_name":     displayName,
		"harness_version":  coreVersion,
		"iteration":        1,
		"phase":            "1-planning",
		"phase_label":      "Planificación",
		"pending_gate":     "planning",
		"contracts_frozen": false,
		"schema_version":   1,
		"roblox": map[string]string{
			"universe_id":      "",
			"staging_place_id": "",
			"prod_place_id":    "",
		},
		"checks": map[string]string{
			"strict_scripts":      "6/6",
			"stylua":              "pending",
			"luau_lsp":            "pending",
			"code_health":         "pending",
			"security_audit":      "pending",
			"unit_tests":          "pending",
			"deprecated_api_scan": "pending",
			"rojo_build":          "pending",
			"map_audit":           "pending",
			"asset_budget":        "pending",
			"mobile_audit":        "pending",
			"playtest_mcp":        "pending",
		},
		"artifacts": map[string]any{
			"plan":             "docs/plans/iteration-1.md",
			"interfaces":       "docs/architecture/interfaces.md",
			"lessons":          "docs/lessons.md",
			"map_layout":       nil,
			"asset_manifest":   nil,
			"asset_pipeline":   nil,
			"storefront_brief": nil,
			"build_report":     nil,
			"mobile_audit":     nil,
			"playtest_report":  nil,
			"iteration_report": nil,
		},
		"updated_at":       time.Now().UTC().Format(time.RFC3339),
		"updated_by_skill": "/scaffold",
	}, "", "  ")
	if err != nil {
		return res, err
	}
	if err := writeRel(".agents/state.json", append(stateJSON, '\n')); err != nil {
		return res, err
	}

	// 4. default.project.json (Trampas 2 & 5 resueltas por construcción)
	projectJSON, err := json.MarshalIndent(map[string]any{
		"name": pascalName,
		"tree": map[string]any{
			"$className": "DataModel",
			"Workspace": map[string]any{
				"$className":              "Workspace",
				"$ignoreUnknownInstances": true,
				"Baseplate": map[string]any{
					"$className": "Part",
					"$properties": map[string]any{
						"Anchored": true,
						"Size":     []int{256, 4, 256},
						"Position": []int{0, -2, 0},
					},
				},
				"SpawnLocation": map[string]any{
					"$className": "SpawnLocation",
					"$properties": map[string]any{
						"Anchored": true,
						"Size":     []int{12, 1, 12},
						"Position": []int{0, 1, 0},
					},
				},
			},
			"ReplicatedStorage": map[string]any{
				"$className":              "ReplicatedStorage",
				"$ignoreUnknownInstances": true,
				"$path":                   "src/ReplicatedStorage",
			},
			"ServerScriptService": map[string]any{
				"$className":              "ServerScriptService",
				"$ignoreUnknownInstances": true,
				"$path":                   "src/ServerScriptService",
			},
			"StarterPlayer": map[string]any{
				"$className": "StarterPlayer",
				"StarterPlayerScripts": map[string]any{
					"$className":              "StarterPlayerScripts",
					"$ignoreUnknownInstances": true,
					"$path":                   "src/StarterPlayerScripts",
				},
			},
			"StarterGui": map[string]any{
				"$className":              "StarterGui",
				"$ignoreUnknownInstances": true,
				"$path":                   "src/StarterGui",
			},
		},
	}, "", "  ")
	if err != nil {
		return res, err
	}
	if err := writeRel("default.project.json", append(projectJSON, '\n')); err != nil {
		return res, err
	}

	// 5. .gitignore, rokit.toml, stylua.toml & selene.toml
	if err := writeRel(".gitignore", []byte("/build/\n*.rbxl\n*.rbxlx\nsourcemap.json\n.DS_Store\n")); err != nil {
		return res, err
	}
	rokitTOML := `[tools]
rojo = "rojo-rbx/rojo@7.7.1"
stylua = "JohnnyMorganz/stylua@2.0.2"
selene = "Kampfkarren/selene@0.28.0"
luau-lsp = "JohnnyMorganz/luau-lsp@1.38.0"
lune = "lune-org/lune@0.8.9"
`
	if err := writeRel("rokit.toml", []byte(rokitTOML)); err != nil {
		return res, err
	}
	styluaTOML := `column_width = 120
line_endings = "Unix"
indent_type = "Tabs"
indent_width = 4
quote_style = "AutoPreferDouble"
call_parentheses = "Always"
`
	if err := writeRel("stylua.toml", []byte(styluaTOML)); err != nil {
		return res, err
	}
	seleneContent := []byte("std = \"roblox\"\n\n[lints]\nglobal_usage = \"deny\"\nunused_variable = \"warn\"\nshadowing = \"warn\"\n")
	if tmplSelene, err := os.ReadFile(filepath.Join(coreDir, "templates", "selene.toml.tmpl")); err == nil && len(bytes.TrimSpace(tmplSelene)) > 0 {
		seleneContent = tmplSelene
	}
	if err := writeRel("selene.toml", seleneContent); err != nil {
		return res, err
	}

	// 6. init.meta.json in scope folders (Trampa 3)
	metaJSON := []byte("{\n  \"ignoreUnknownInstances\": true\n}\n")
	metaFolders := []string{
		"src/ServerScriptService/Gameplay/init.meta.json",
		"src/ServerScriptService/Economy/init.meta.json",
		"src/ServerScriptService/World/init.meta.json",
		"src/StarterPlayerScripts/Gameplay/init.meta.json",
		"src/StarterPlayerScripts/World/init.meta.json",
		"src/StarterPlayerScripts/VFX/init.meta.json",
		"src/StarterPlayerScripts/UI/init.meta.json",
		"src/StarterGui/init.meta.json",
		"src/ReplicatedStorage/Modules/Gameplay/init.meta.json",
		"src/ReplicatedStorage/Modules/Economy/init.meta.json",
		"src/ReplicatedStorage/Modules/World/init.meta.json",
		"src/ReplicatedStorage/Modules/UI/init.meta.json",
	}
	for _, mf := range metaFolders {
		if err := writeRel(mf, metaJSON); err != nil {
			return res, err
		}
	}

	if err := writeRel("assets/blender/.gitkeep", []byte("")); err != nil {
		return res, err
	}
	if err := writeRel("assets/exports/.gitkeep", []byte("")); err != nil {
		return res, err
	}
	if err := writeRel("assets/exports/ui/.gitkeep", []byte("")); err != nil {
		return res, err
	}
	if err := writeRel("assets/exports/marketing/.gitkeep", []byte("")); err != nil {
		return res, err
	}

	if err := writeRel("src/ReplicatedStorage/Assets/Catalog.luau", []byte(`--!strict
-- Catalog.luau — Registro congelado de modelos 3D, escalas en studs y puntos de anclaje (Blender MCP → Roblox).

export type AssetCategory =
	"ModularKit"
	| "HeroLandmark"
	| "Prop"
	| "GameplayInteractive"
	| "CosmeticEconomy"
	| "UIViewport"

export type AssetEntry = {
	AssetId: string,
	IconAssetId: string?,
	Category: AssetCategory,
	SizeStuds: Vector3,
	MaxTriangles: number,
	CollisionFidelity: "Box" | "Hull",
	Attachments: { string },
	TintableParts: { [string]: string }?, -- ej. { Seats_Primary = "Primary", Banner_Secondary = "Secondary" } (MeshParts blancos teñibles por PaletteRole / ClubPaletteRole)
}

local Catalog: { [string]: AssetEntry } = table.freeze({})

return Catalog
`)); err != nil {
		return res, err
	}

	// 7. Frozen contract skeletons & Bootstraps (Trampa 1)
	if err := writeRel("src/ReplicatedStorage/Types.luau", []byte(`--!strict
-- Types.luau — Contratos compartidos del juego.

export type PlayerData = {
	SchemaVersion: number,
	Coins: number,
}

return {}
`)); err != nil {
		return res, err
	}

	if err := writeRel("src/ReplicatedStorage/Remotes.luau", []byte(fmt.Sprintf(`--!strict
-- Remotes.luau — Eventos remotos canónicos y rate limiter.

local ReplicatedStorage = game:GetService("ReplicatedStorage")
local RunService = game:GetService("RunService")

local FOLDER_NAME = "%sRemotes"

local Remotes = {}

Remotes.Names = table.freeze({
	RequestAction = "RequestAction",
})

local lastCalls: { [Player]: { [string]: number } } = {}

function Remotes.initServerRemotes(): Folder
	assert(RunService:IsServer(), "initServerRemotes solo puede llamarse en el servidor")
	local existing = ReplicatedStorage:FindFirstChild(FOLDER_NAME)
	local folder: Folder
	if existing and existing:IsA("Folder") then
		folder = existing
	else
		folder = Instance.new("Folder")
		folder.Name = FOLDER_NAME
		folder.Parent = ReplicatedStorage
	end

	for _, remoteName in Remotes.Names do
		if not folder:FindFirstChild(remoteName) then
			local ev = Instance.new("RemoteEvent")
			ev.Name = remoteName
			ev.Parent = folder
		end
	end
	return folder
end

function Remotes.getEvent(name: string): RemoteEvent
	local folder = ReplicatedStorage:WaitForChild(FOLDER_NAME, 10) :: Folder
	return folder:WaitForChild(name, 10) :: RemoteEvent
end

function Remotes.checkRateLimit(player: Player, remoteName: string, cooldownSeconds: number?): boolean
	local cooldown = cooldownSeconds or 0.15
	local now = os.clock()
	local perPlayer = lastCalls[player]
	if not perPlayer then
		perPlayer = {}
		lastCalls[player] = perPlayer
	end
	local last = perPlayer[remoteName] or 0
	if now - last < cooldown then
		return false
	end
	perPlayer[remoteName] = now
	return true
end

return Remotes
`, pascalName))); err != nil {
		return res, err
	}

	if err := writeRel("src/ReplicatedStorage/DataSchema.luau", []byte(`--!strict
-- DataSchema.luau — Esquema PlayerData y migración segura.

local Types = require(script.Parent.Types)

local DataSchema = {}

DataSchema.SCHEMA_VERSION = 1

DataSchema.DEFAULT_PLAYER_DATA = table.freeze({
	SchemaVersion = DataSchema.SCHEMA_VERSION,
	Coins = 0,
}) :: Types.PlayerData

function DataSchema.createDefaultData(): Types.PlayerData
	return {
		SchemaVersion = DataSchema.SCHEMA_VERSION,
		Coins = 0,
	}
end

function DataSchema.reconcileAndMigrate(rawData: { [string]: unknown }?): Types.PlayerData
	local data = DataSchema.createDefaultData()
	if type(rawData) ~= "table" then
		return data
	end
	if type(rawData.Coins) == "number" and rawData.Coins == rawData.Coins and rawData.Coins >= 0 then
		data.Coins = math.floor(rawData.Coins)
	end
	return data
end

return DataSchema
`)); err != nil {
		return res, err
	}

	if err := writeRel("src/ServerScriptService/Bootstrap.server.luau", []byte(`--!strict
-- Bootstrap.server.luau — Cargador determinista de servicios del servidor.

local ReplicatedStorage = game:GetService("ReplicatedStorage")
local ServerScriptService = game:GetService("ServerScriptService")

local Remotes = require(ReplicatedStorage:WaitForChild("Remotes"))

type ServiceModule = {
	Init: (() -> ())?,
	Start: (() -> ())?,
}

local function loadServicesFromFolder(folder: Instance?): { ServiceModule }
	local loaded: { ServiceModule } = {}
	if not folder then
		return loaded
	end
	for _, child in folder:GetChildren() do
		if child:IsA("ModuleScript") then
			local ok, result = pcall(require, child)
			if ok and type(result) == "table" then
				table.insert(loaded, result :: ServiceModule)
			else
				warn("[Server Bootstrap] Error cargando módulo:", child:GetFullName(), result)
			end
		end
	end
	return loaded
end

Remotes.initServerRemotes()

local allServices: { ServiceModule } = {}
for _, s in loadServicesFromFolder(ServerScriptService:FindFirstChild("Economy")) do
	table.insert(allServices, s)
end
for _, s in loadServicesFromFolder(ServerScriptService:FindFirstChild("World")) do
	table.insert(allServices, s)
end
for _, s in loadServicesFromFolder(ServerScriptService:FindFirstChild("Gameplay")) do
	table.insert(allServices, s)
end

for _, service in allServices do
	if type(service.Init) == "function" then
		local ok, err = pcall(service.Init)
		if not ok then
			warn("[Server Bootstrap] Fallo en Init():", err)
		end
	end
end

for _, service in allServices do
	if type(service.Start) == "function" then
		task.spawn(service.Start)
	end
end
`)); err != nil {
		return res, err
	}

	if err := writeRel("src/StarterPlayerScripts/Bootstrap.client.luau", []byte(`--!strict
-- Bootstrap.client.luau — Cargador de controladores del cliente.

local ReplicatedStorage = game:GetService("ReplicatedStorage")
local StarterPlayerScripts = script.Parent

type ControllerModule = {
	Init: (() -> ())?,
	Start: (() -> ())?,
}

local function loadControllers(folder: Instance?): { ControllerModule }
	local loaded: { ControllerModule } = {}
	if not folder then
		return loaded
	end
	for _, child in folder:GetChildren() do
		if child:IsA("ModuleScript") then
			local ok, result = pcall(require, child)
			if ok and type(result) == "table" then
				table.insert(loaded, result :: ControllerModule)
			else
				warn("[Client Bootstrap] Error cargando módulo:", child:GetFullName(), result)
			end
		end
	end
	return loaded
end

local allControllers: { ControllerModule } = {}
local modules = ReplicatedStorage:FindFirstChild("Modules")
if modules then
	for _, c in loadControllers(modules:FindFirstChild("World")) do
		table.insert(allControllers, c)
	end
	for _, c in loadControllers(modules:FindFirstChild("Gameplay")) do
		table.insert(allControllers, c)
	end
end
for _, c in loadControllers(StarterPlayerScripts:FindFirstChild("UI")) do
	table.insert(allControllers, c)
end

for _, controller in allControllers do
	if type(controller.Init) == "function" then
		local ok, err = pcall(controller.Init)
		if not ok then
			warn("[Client Bootstrap] Fallo en Init():", err)
		end
	end
end

for _, controller in allControllers do
	if type(controller.Start) == "function" then
		task.spawn(controller.Start)
	end
end
`)); err != nil {
		return res, err
	}

	// 8. Initial docs
	if err := writeRel("docs/gdd.md", []byte(fmt.Sprintf("# %s — Game Design Document\n\n**Género:** %s\n\n## Core Loop\n- Micro-bucle (2–5s):\n- Meta-bucle (5–10m):\n- Bucle social (10–30m):\n", displayName, genre))); err != nil {
		return res, err
	}
	if err := writeRel("docs/backlog.md", []byte(fmt.Sprintf("# Backlog — %s\n\n## Iteración 1\n- [ ] Completar `/game-plan` y definir MVP en `docs/plans/iteration-1.md`\n- [ ] Congelar contratos en `/freeze`\n", displayName))); err != nil {
		return res, err
	}
	if err := writeRel("docs/plans/iteration-1.md", []byte(fmt.Sprintf("# Plan de Iteración 1 — %s\n\nPendiente de completar mediante `/game-plan`.\n", displayName))); err != nil {
		return res, err
	}
	if err := writeRel("docs/architecture/interfaces.md", []byte(fmt.Sprintf("# Contratos Congelados — %s\n\nDocumento base generado por el Scaffolder. Actualizar durante `/freeze`.\n", displayName))); err != nil {
		return res, err
	}

	// 9. CI/CD templates
	if req.IncludeCI && ciDir != "" {
		if callerBytes, err := os.ReadFile(filepath.Join(ciDir, "caller-workflow.yml.tmpl")); err == nil {
			if err := writeRel(".github/workflows/ci-cd.yml", callerBytes); err != nil {
				return res, err
			}
		}
		if buildMode == "map-injection" {
			if injectBytes, err := os.ReadFile(filepath.Join(ciDir, "scripts", "inject_map.luau")); err == nil {
				if err := writeRel("scripts/inject_map.luau", injectBytes); err != nil {
					return res, err
				}
			}
		}
	}

	// 10. Optional Rojo build verification
	if req.RunRojoBuild {
		if rojoBin, err := exec.LookPath("rojo"); err == nil {
			_ = os.MkdirAll(filepath.Join(targetDir, "build"), 0o755)
			outFile := filepath.Join("build", pascalName+".rbxlx")
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			cmd := exec.CommandContext(ctx, rojoBin, "build", "default.project.json", "-o", outFile)
			cmd.Dir = targetDir
			var combined bytes.Buffer
			cmd.Stdout = &combined
			cmd.Stderr = &combined
			runErr := cmd.Run()
			cancel()

			res.RojoBuildOutput = strings.TrimSpace(combined.String())
			if runErr != nil {
				res.RojoBuildStatus = "fail"
				if res.RojoBuildOutput == "" {
					res.RojoBuildOutput = runErr.Error()
				}
			} else {
				res.RojoBuildStatus = "pass"
				if res.RojoBuildOutput == "" {
					res.RojoBuildOutput = "Compiled " + outFile
				}
			}
		}
	}

	// 11. Optional local Git init (never pushes)
	if req.InitGit {
		if err := initLocalGitRepo(targetDir, coreVersion); err == nil {
			res.GitInitialized = true
		}
	}

	return res, nil
}

func initLocalGitRepo(dir, coreVersion string) error {
	steps := [][]string{
		{"init", "-b", "main"},
		{"add", "."},
		{"commit", "-m", fmt.Sprintf("chore: initial scaffold from Roblox Control Tower (harness v%s)", coreVersion)},
	}
	for _, args := range steps {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		cmd := exec.CommandContext(ctx, "git", args...)
		cmd.Dir = dir
		err := cmd.Run()
		cancel()
		if err != nil {
			// Fallback if git init -b main is unsupported
			if args[0] == "init" {
				ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
				cmd2 := exec.CommandContext(ctx2, "git", "init")
				cmd2.Dir = dir
				err2 := cmd2.Run()
				cancel2()
				if err2 != nil {
					return err2
				}
				continue
			}
			return err
		}
	}
	return nil
}

func toPascalCase(slug string) string {
	parts := strings.FieldsFunc(slug, func(r rune) bool {
		return r == '-' || r == '_'
	})
	var b strings.Builder
	for _, p := range parts {
		if p == "" {
			continue
		}
		b.WriteString(strings.ToUpper(p[:1]))
		if len(p) > 1 {
			b.WriteString(p[1:])
		}
	}
	if b.Len() == 0 {
		return "RobloxGame"
	}
	return b.String()
}
