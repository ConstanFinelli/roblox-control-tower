--!strict
-- .agents/skills/mobile-audit/scripts/ui-mobile-audit.luau
-- Auditoría determinística de UI Móvil en Roblox Studio vía execute_luau (Harness v2.0)
-- No va en src/: el agente lee este script y lo ejecuta durante Playtest (preferentemente con emulador móvil activo).

local CollectionService = game:GetService("CollectionService")
local Players = game:GetService("Players")
local RunService = game:GetService("RunService")
local StarterGui = game:GetService("StarterGui")
local Workspace = game:GetService("Workspace")

type AuditIssue = {
	severity: "ERROR" | "WARN",
	code: string,
	path: string,
	message: string,
}

local CONFIG = {
	MIN_TOUCH_PX = 44,
	CLIP_TOLERANCE_PX = 4,
	TOPBAR_HEIGHT_PX = 58,
	THUMBSTICK_ZONE_PX = 150,
	JUMP_ZONE_PX = 140,
	MOBILE_WIDTH_THRESHOLD = 1024,
	MIN_READABLE_TEXT_SIZE = 12,
	MAX_VIEWPORT_FRAMES_WARN = 4,
	MAX_VIEWPORT_FRAMES_ERROR = 8,
	MAX_VISIBLE_GUI_WARN = 300,
	RAW_OFFSET_WARN_PX = 320,
}

local function resolveTargetGuiContainer(): (Instance, string, boolean)
	local localPlayer = Players.LocalPlayer
	if localPlayer ~= nil then
		local pg = localPlayer:FindFirstChildOfClass("PlayerGui")
		if pg ~= nil then
			return pg, "PlayerGui (" .. localPlayer.Name .. ")", true
		end
	end

	local allPlayers = Players:GetPlayers()
	if #allPlayers > 0 then
		local pg = allPlayers[1]:FindFirstChildOfClass("PlayerGui")
		if pg ~= nil then
			return pg, "PlayerGui (" .. allPlayers[1].Name .. ")", true
		end
	end

	return StarterGui, "StarterGui (fallback Edit mode — AbsoluteSize no disponible)", false
end

local function isRenderedVisible(obj: GuiObject, rootScreenGui: ScreenGui): boolean
	if not obj.Visible then
		return false
	end
	local curr: Instance? = obj.Parent
	while curr ~= nil and curr ~= rootScreenGui do
		if curr:IsA("GuiObject") and not curr.Visible then
			return false
		end
		curr = curr.Parent
	end
	return true
end

local function isInsideScrollingFrame(obj: GuiObject, rootScreenGui: ScreenGui): boolean
	local curr: Instance? = obj.Parent
	while curr ~= nil and curr ~= rootScreenGui do
		if curr:IsA("ScrollingFrame") then
			return true
		end
		curr = curr.Parent
	end
	return false
end

local function hasTagInAncestors(inst: Instance, tag: string, stopAt: Instance): boolean
	local curr: Instance? = inst
	while curr ~= nil and curr ~= stopAt do
		if CollectionService:HasTag(curr, tag) then
			return true
		end
		curr = curr.Parent
	end
	return false
end

local function runMobileUiAudit()
	local issues: { AuditIssue } = {}

	local function addIssue(severity: "ERROR" | "WARN", code: string, inst: Instance, message: string)
		table.insert(issues, {
			severity = severity,
			code = code,
			path = inst:GetFullName(),
			message = message,
		})
	end

	local container, containerLabel, hasLivePlayerGui = resolveTargetGuiContainer()
	local camera = Workspace.CurrentCamera
	local viewport = if camera ~= nil then camera.ViewportSize else Vector2.zero
	local canMeasureGeometry = hasLivePlayerGui and RunService:IsRunning() and viewport.X > 1 and viewport.Y > 1

	if not canMeasureGeometry then
		addIssue(
			"WARN",
			"NO_LIVE_VIEWPORT",
			container,
			"Auditoría corrida fuera de Playtest cliente con viewport activo; solo se auditan propiedades estáticas (para validar 44x44 px y clipping, correr en Playtest cliente)."
		)
	end

	local screenGuisCount = 0
	local visibleObjectsCount = 0
	local buttonsChecked = 0
	local visibleViewportFrames = 0

	for _, child in ipairs(container:GetChildren()) do
		if child:IsA("ScreenGui") and child.Enabled then
			-- Ignorar GUIs internos comunes de plugins/chat si están marcados
			if CollectionService:HasTag(child, "IgnoreMobileAudit") then
				continue
			end
			screenGuisCount += 1

			-- 1. ZIndexBehavior recomendado (evita botones tapados al importar ForgeGUI)
			if child.ZIndexBehavior ~= Enum.ZIndexBehavior.Sibling then
				addIssue("WARN", "GLOBAL_ZINDEX_BEHAVIOR", child, "ScreenGui usa ZIndexBehavior.Global (recomendado Sibling para evitar oclusión de botones).")
			end

			local ignoresTopbar = child.IgnoreGuiInset or child.ScreenInsets == Enum.ScreenInsets.None

			for _, desc in ipairs(child:GetDescendants()) do
				if not desc:IsA("GuiObject") then
					continue
				end
				if not isRenderedVisible(desc, child) then
					continue
				end

				visibleObjectsCount += 1

				-- 2. Presupuesto de ViewportFrames en móvil
				if desc:IsA("ViewportFrame") then
					visibleViewportFrames += 1
				end

				-- 3. URLs externas sin importar en ImageLabel / ImageButton (ForgeGUI)
				if desc:IsA("ImageLabel") or desc:IsA("ImageButton") then
					local img = desc.Image
					if string.sub(img, 1, 7) == "http://" or string.sub(img, 1, 8) == "https://" then
						addIssue("ERROR", "EXTERNAL_IMAGE_URL", desc, "Image usa URL externa en lugar de rbxassetid:// verificado.")
					end
				end

				-- 4. Escalado responsivo en contenedores raíz
				if desc.Parent == child and desc.Size.X.Scale == 0 and desc.Size.X.Offset > CONFIG.RAW_OFFSET_WARN_PX then
					local hasScale = desc:FindFirstChildOfClass("UIScale") ~= nil
						or child:FindFirstChildOfClass("UIScale") ~= nil
						or desc:FindFirstChildOfClass("UIAspectRatioConstraint") ~= nil
					if not hasScale then
						addIssue("WARN", "RAW_PIXEL_ROOT_FRAME", desc, string.format("Contenedor raíz usa Offset fijo (%d px) sin Scale ni UIScale.", desc.Size.X.Offset))
					end
				end

				-- 5. Chequeos geométricos en vivo (requieren Playtest con viewport real)
				if canMeasureGeometry then
					local absPos = desc.AbsolutePosition
					local absSize = desc.AbsoluteSize
					local inScroll = isInsideScrollingFrame(desc, child)

					-- 5A. Tamaño táctil mínimo 44x44 px en botones interactivos
					if desc:IsA("GuiButton") and desc.Active and not hasTagInAncestors(desc, "NonTouchDecorative", child) then
						buttonsChecked += 1
						if absSize.X < CONFIG.MIN_TOUCH_PX or absSize.Y < CONFIG.MIN_TOUCH_PX then
							addIssue(
								"ERROR",
								"TOUCH_TARGET_TOO_SMALL",
								desc,
								string.format("Botón mide %.0fx%.0f px (mínimo táctil móvil: %dx%d px).", absSize.X, absSize.Y, CONFIG.MIN_TOUCH_PX, CONFIG.MIN_TOUCH_PX)
							)
						end

						-- 5B. Solapamiento con Topbar si ignora safe area
						if ignoresTopbar and absPos.Y < CONFIG.TOPBAR_HEIGHT_PX and not hasTagInAncestors(desc, "TopbarAware", child) then
							addIssue(
								"WARN",
								"TOPBAR_OVERLAP",
								desc,
								string.format("Botón en Y=%.0f px dentro de la zona Topbar (< %d px) con IgnoreGuiInset activo.", absPos.Y, CONFIG.TOPBAR_HEIGHT_PX)
							)
						end

						-- 5C. Solapamiento con controles táctiles estándar de Roblox en pantallas móviles
						if viewport.X <= CONFIG.MOBILE_WIDTH_THRESHOLD and not hasTagInAncestors(desc, "TouchControlAware", child) then
							local rightEdge = absPos.X + absSize.X
							local bottomEdge = absPos.Y + absSize.Y
							local hitsThumbstick = absPos.X < CONFIG.THUMBSTICK_ZONE_PX and bottomEdge > (viewport.Y - CONFIG.THUMBSTICK_ZONE_PX)
							local hitsJump = rightEdge > (viewport.X - CONFIG.JUMP_ZONE_PX) and bottomEdge > (viewport.Y - CONFIG.JUMP_ZONE_PX)
							if hitsThumbstick or hitsJump then
								addIssue(
									"WARN",
									"TOUCH_CONTROL_OVERLAP",
									desc,
									string.format("Botón en (%.0f, %.0f) invade zona de %s móvil.", absPos.X, absPos.Y, if hitsThumbstick then "thumbstick" else "botón de salto")
								)
							end
						end
					end

					-- 5D. Clipping fuera del ViewportSize (excluye contenido dentro de ScrollingFrame)
					if not inScroll and (desc:IsA("GuiButton") or desc:IsA("TextLabel")) and absSize.X > 0 and absSize.Y > 0 then
						local tol = CONFIG.CLIP_TOLERANCE_PX
						local clipped = absPos.X < -tol
							or absPos.Y < -tol
							or (absPos.X + absSize.X) > (viewport.X + tol)
							or (absPos.Y + absSize.Y) > (viewport.Y + tol)
						if clipped then
							addIssue(
								"ERROR",
								"UI_CLIPPED_OUTSIDE_VIEWPORT",
								desc,
								string.format(
									"Elemento se corta fuera del viewport %.0fx%.0f (rect: %.0f,%.0f -> %.0f,%.0f).",
									viewport.X,
									viewport.Y,
									absPos.X,
									absPos.Y,
									absPos.X + absSize.X,
									absPos.Y + absSize.Y
								)
							)
						end
					end

					-- 5E. Texto truncado o ilegible en móvil
					if (desc:IsA("TextLabel") or desc:IsA("TextButton")) and desc.Text ~= "" then
						if not desc.TextFits and desc.TextTruncate == Enum.TextTruncate.None then
							addIssue("ERROR", "TEXT_TRUNCATED", desc, "Texto no entra en el contenedor (TextFits == false sin TextTruncate ni TextScaled).")
						elseif not desc.TextScaled and desc.TextSize < CONFIG.MIN_READABLE_TEXT_SIZE then
							addIssue("WARN", "TEXT_TOO_SMALL", desc, string.format("TextSize = %d (< %d px mínimo legible en móvil).", desc.TextSize, CONFIG.MIN_READABLE_TEXT_SIZE))
						end
					end
				end
			end
		end
	end

	-- 6. Presupuesto global de render móvil
	if visibleViewportFrames > CONFIG.MAX_VIEWPORT_FRAMES_ERROR then
		addIssue(
			"ERROR",
			"EXCESSIVE_VIEWPORT_FRAMES",
			container,
			string.format("%d ViewportFrames visibles simultáneos (máx. %d). Reemplazar por íconos PNG 512x512 de blender-3d-artist.", visibleViewportFrames, CONFIG.MAX_VIEWPORT_FRAMES_ERROR)
		)
	elseif visibleViewportFrames > CONFIG.MAX_VIEWPORT_FRAMES_WARN then
		addIssue(
			"WARN",
			"HIGH_VIEWPORT_FRAMES",
			container,
			string.format("%d ViewportFrames visibles simultáneos (recomendado <= %d en móvil).", visibleViewportFrames, CONFIG.MAX_VIEWPORT_FRAMES_WARN)
		)
	end

	if visibleObjectsCount > CONFIG.MAX_VISIBLE_GUI_WARN then
		addIssue("WARN", "EXCESSIVE_UI_ELEMENTS", container, string.format("%d GuiObjects visibles simultáneos (recomendado <= %d).", visibleObjectsCount, CONFIG.MAX_VISIBLE_GUI_WARN))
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
	local lines = {
		"# Mobile UI Audit Report (Harness v2.0)",
		"",
		string.format("- **Resultado (`checks.mobile_audit`):** `%s`", status),
		string.format("- **Contenedor:** `%s` | **Viewport:** `%.0fx%.0f`", containerLabel, viewport.X, viewport.Y),
		string.format("- **ScreenGuis activos:** `%d` | **GuiObjects visibles:** `%d` | **Botones auditados:** `%d` | **ViewportFrames:** `%d`", screenGuisCount, visibleObjectsCount, buttonsChecked, visibleViewportFrames),
		string.format("- **Errores bloqueantes:** `%d` | **Advertencias:** `%d`", errorCount, warnCount),
		"",
	}

	if #issues == 0 then
		table.insert(lines, "Sin hallazgos. Ergonomía táctil, safe areas, textos y presupuesto móvil en verde.")
	else
		table.insert(lines, "| Severidad | Código | Instancia | Detalle |")
		table.insert(lines, "| :--- | :--- | :--- | :--- |")
		for _, iss in ipairs(issues) do
			table.insert(lines, string.format("| `%s` | `%s` | `%s` | %s |", iss.severity, iss.code, iss.path, iss.message))
		end
	end

	print(table.concat(lines, "\n"))
end

runMobileUiAudit()