dofile("data/scripts/lib/mod_settings.lua")

local mod_id = "noita_shock_plus" -- must match the name of the mod folder
mod_settings_version = 1

local KEY_ESCAPE = 41
local KEY_LSHIFT = 225
local KEY_RSHIFT = 229

-- key code -> name, from the list that comes with the game
local key_names = {}
for name, code in (ModTextFileGetContent("data/scripts/debug/keycodes.lua") or ""):gmatch("Key_(%S+)%s*=%s*(%d+)") do
	key_names[tonumber(code)] = name:upper()
end

local waiting_for_key = false

local function pressed_key()
	for code in pairs(key_names) do
		-- Shift is reserved, Shift + the key turns the shocks back on
		if code ~= 0 and code ~= KEY_LSHIFT and code ~= KEY_RSHIFT and InputIsKeyJustDown(code) then
			return code
		end
	end
end

local function key_ui(_, gui, _, im_id, setting)
	local id = mod_id .. "." .. setting.id
	local code = tonumber(ModSettingGetNextValue(id)) or setting.value_default
	if waiting_for_key then
		local new_code = pressed_key()
		if new_code ~= nil then
			waiting_for_key = false
			if new_code ~= KEY_ESCAPE then
				code = new_code
				ModSettingSetNextValue(id, code, false)
			end
		end
	end
	local value = waiting_for_key and "press a key..." or key_names[code] or ("key " .. code)
	local clicked, right_clicked = GuiButton(gui, im_id, mod_setting_group_x_offset, 0, setting.ui_name .. ": [" .. value .. "]")
	GuiTooltip(gui, setting.ui_description, "Click, then press a key. Right-click to reset.")
	if clicked then
		waiting_for_key = not waiting_for_key
	elseif right_clicked then
		waiting_for_key = false
		ModSettingSetNextValue(id, setting.value_default, false)
	end
end

local function toggle(id, name, description, default)
	return { id = id, ui_name = name, ui_description = description, value_default = default, scope = MOD_SETTING_SCOPE_RUNTIME }
end

local function slider(id, name, description, default, low, high, format, multiplier)
	return {
		id = id, ui_name = name, ui_description = description, value_default = default,
		value_min = low, value_max = high, value_display_multiplier = multiplier or 1,
		value_display_formatting = format, scope = MOD_SETTING_SCOPE_RUNTIME,
	}
end

local function group(id, name, description, settings)
	return { category_id = id, ui_name = name, ui_description = description, settings = settings }
end

mod_settings = {
	{
		id = "estop_key",
		ui_name = "Emergency stop key",
		ui_description = "Stops all shocks at once. Shift + this key turns them back on.",
		value_default = 65, -- F8
		ui_fn = key_ui,
		scope = MOD_SETTING_SCOPE_RUNTIME,
	},
	toggle("use_page", "Use the settings on this page", "Off: the program takes outputs, limits and effects from config.json instead.\nThe stop key and the display options always come from this page.", true),
	group("pishock", "PiShock", "Put the API key and shocker ID in config.json", {
		toggle("pishock", "Send to PiShock", "Needs a PiShock with V3 firmware", false),
		slider("pishock_max", "Strongest shock", "Reached at very low health and on death", 25, 1, 100, " $0%"),
	}),
	group("openshock", "OpenShock", "Put the API token and shocker IDs in config.json", {
		toggle("openshock", "Send to OpenShock", "Works with openshock.app and your own server", false),
		slider("openshock_max", "Strongest shock", "Reached at very low health and on death", 25, 1, 100, " $0%"),
	}),
	group("effects", "Effects", "What happens when you get hurt", {
		{
			id = "operation", ui_name = "Hits and death", ui_description = "What the shocker does",
			value_default = "shock", values = { { "shock", "Shock" }, { "vibrate", "Vibrate" }, { "beep", "Beep" } },
			scope = MOD_SETTING_SCOPE_RUNTIME,
		},
		toggle("late", "Stay weak until health is low", "Off: strength rises evenly as you lose health", false),
		slider("max_ms", "Longest shock", "A hit that takes all your health would last 2 seconds", 2000, 300, 5000, " $0 ms"),
		slider("cooldown_ms", "Pause after a shock", "Hits during the pause are merged into one", 1000, 0, 5000, " $0 ms"),
		toggle("fire", "Fire effect", "Short weak shocks with vibration in between while you burn", true),
		slider("fire_shock", "Fire shock strength", "", 5, 1, 25, " $0%"),
		toggle("death", "Death shock", "One shock at full strength when you die", true),
		slider("death_ms", "Death shock length", "Limited by the longest shock above", 1000, 300, 5000, " $0 ms"),
	}),
	group("display", "Display", "For you and your viewers", {
		toggle("icons", "Show icons", "A small icon while the shocker is shocking or vibrating", true),
		toggle("preview", "Preview", "Keeps the icons (and the vignette, if it is on) visible, to set up your stream.\nNothing is sent to the shocker.", false),
		toggle("vignette", "White vignette", "The edges of the screen turn white during a shock", false),
		slider("vignette_strength", "Vignette strength", "", 60, 10, 100, " $0%"),
	}),
	toggle("autostart", "Start the program with the game", "Only in the GitHub version, with unsafe mods allowed", true),
}

function ModSettingsUpdate(init_scope)
	mod_settings_update(mod_id, mod_settings, init_scope)
end

function ModSettingsGuiCount()
	return mod_settings_gui_count(mod_id, mod_settings)
end

function ModSettingsGui(gui, in_main_menu)
	mod_settings_gui(mod_id, mod_settings, gui, in_main_menu)
end
