-- Noita Shock Plus
-- Based on Noita Shock Mod by caesarakalaeii, https://github.com/caesarakalaeii/noita_shock_mod
--
-- The mod tells the program what happens by creating persistent flags, which Noita keeps as
-- files. The names are described in program/flags.go.

dofile_once("data/scripts/lib/utilities.lua")

local MOD = "noita_shock_plus"
local FILES = "mods/" .. MOD .. "/files/"

local HIT_MS = 2000 -- length of a hit that takes all health
local HIT_SLOTS = 8 -- hits the program has not read yet
local BEAT_FRAMES = 10 -- the heartbeat changes this often
local RESUME_FRAMES = 90 -- the stop key has to rest this long before shocks can be turned on
local REPEAT_FRAMES = 60 -- another Shift + key right after turning shocks on is ignored
local STATUS_FRAMES = 240 -- how long the stop and resume messages are shown
local BURN_HIT_MS = 100 -- smaller hits count as burn damage while burning
local KEY_LSHIFT = 225
local KEY_RSHIFT = 229

local OPERATIONS = { shock = 0, vibrate = 1, beep = 2 }

local settings = {}
local config_flag = nil
local frames = 0

local beat, beat_flag = 0, nil
local hit_slot, hit_flags = 0, {}

local old_hp = nil
local player_lost = true
local player_dead = true -- no death shock until a living player has been seen

local stopped = HasFlagPersistent("nsp_estop") -- an emergency stop stays on, even after a restart
local quiet_frames = 1000
local resumed_frames = 1000
local status_frames = 1000

local gui = nil
local shock_active, vibrate_active = false, false
local expected = { shock = 0, vibrate = 0, free = 0 } -- frame numbers, see ExpectHit
local shock_icon, vibrate_icon, vignette = 0, 0, 0

local key_names = {}
for name, code in (ModTextFileGetContent("data/scripts/debug/keycodes.lua") or ""):gmatch("Key_(%S+)%s*=%s*(%d+)") do
	key_names[tonumber(code)] = name:upper()
end

-------------------------------------------------------------------------------
-- Settings

local function Setting(id, default)
	local value = ModSettingGet(MOD .. "." .. id)
	if value == nil then
		return default
	end
	return value
end

local function Whole(id, default)
	return math.floor((tonumber(Setting(id, default)) or default) + 0.5)
end

local function Bit(value)
	return value and 1 or 0
end

local function ReadSettings()
	settings.estop_key = Whole("estop_key", 65)
	settings.late = Setting("late", false)
	settings.death = Setting("death", true)
	settings.death_ms = Whole("death_ms", 1000)
	settings.icons = Setting("icons", true)
	settings.preview = Setting("preview", false)
	settings.output_on = Setting("use_page", true) and (Setting("pishock", false) or Setting("openshock", false))
	settings.operation = Setting("operation", "shock")
	settings.fire = Setting("fire", true)
	settings.max_ms = Whole("max_ms", 2000)
	settings.cooldown_ms = Whole("cooldown_ms", 1000)
	settings.vignette = Setting("vignette", false)
	settings.vignette_strength = Whole("vignette_strength", 60) / 100

	local flag = "nsp_cfg_" .. table.concat({
		Bit(Setting("use_page", true)),
		Bit(Setting("pishock", false)), Whole("pishock_max", 25),
		Bit(Setting("openshock", false)), Whole("openshock_max", 25),
		OPERATIONS[Setting("operation", "shock")] or 0,
		Bit(Setting("fire", true)), Whole("fire_shock", 5),
		Whole("max_ms", 2000), Whole("cooldown_ms", 1000),
	}, "_")
	if flag == config_flag then
		return
	end
	-- the name is remembered, so that one from an earlier session can be removed
	local old = config_flag or ModSettingGet(MOD .. ".config_flag")
	RemoveFlagPersistent(flag)
	AddFlagPersistent(flag)
	if old ~= nil and old ~= flag then
		RemoveFlagPersistent(old)
	end
	config_flag = flag
	ModSettingSet(MOD .. ".config_flag", flag)
end

-------------------------------------------------------------------------------
-- Talking to the program

-- If this stops changing, the program knows that Noita has frozen, crashed or closed.
local function Heartbeat(burning)
	local flag_end = "_" .. Bit(burning)
	local changed = beat_flag ~= nil and beat_flag:sub(-2) ~= flag_end
	if beat_flag ~= nil and not changed and frames % BEAT_FRAMES ~= 0 then
		return
	end
	local old = beat_flag
	beat = beat % 9 + 1
	beat_flag = "nsp_alive_" .. beat .. flag_end
	AddFlagPersistent(beat_flag)
	if old ~= nil then
		RemoveFlagPersistent(old)
	end
end

-- The folder with the flags. Only known if unsafe mods are allowed. This is also right in Proton.
local flag_folder = nil
if type(io) == "table" and type(os) == "table" and os.getenv ~= nil then
	local user = os.getenv("USERPROFILE")
	if user ~= nil then
		flag_folder = user .. "\\AppData\\LocalLow\\Nolla_Games_Noita\\save00\\persistent\\flags\\"
	end
end

-- HasFlagPersistent may not notice a flag that the program has created, so look at the file.
local function ProgramFlag(name)
	if flag_folder ~= nil then
		local file = io.open(flag_folder .. name, "rb")
		if file ~= nil then
			file:close()
			return true
		end
		return false
	end
	return HasFlagPersistent(name)
end

-- Safe mode cannot read files. There the icons show what the program should be doing.
local function ExpectHit(ms, burning)
	if flag_folder ~= nil or not settings.output_on or expected[settings.operation] == nil then
		return
	end
	if burning and settings.fire and ms < BURN_HIT_MS then
		return
	end
	local start = math.max(frames, expected.free)
	local stop = start + math.ceil(math.min(ms, settings.max_ms) * 0.06)
	expected[settings.operation] = stop
	expected.start = start
	expected.free = stop + math.ceil(settings.cooldown_ms * 0.06)
end

local function Expected(name, burning)
	if flag_folder ~= nil then
		return false
	end
	if frames < expected[name] and frames >= (expected.start or 0) then
		return true
	end
	local hit_running = frames < math.max(expected.shock, expected.vibrate) and frames >= (expected.start or 0)
	if burning and settings.fire and settings.output_on and settings.operation ~= "beep" and not hit_running then
		return (frames % 30 < 18) == (name == "shock") and not (name == "shock" and settings.operation ~= "shock")
	end
	return false
end

-- strength is 1-100, the program scales it to the limit of each output
local function SendHit(strength, ms, burning)
	if stopped then
		return
	end
	ExpectHit(ms, burning)
	hit_slot = hit_slot % HIT_SLOTS + 1
	if hit_flags[hit_slot] ~= nil then
		RemoveFlagPersistent(hit_flags[hit_slot]) -- still there if the program is not running
	end
	local flag = "nsp_hit_" .. hit_slot .. "_" .. strength .. "_" .. ms
	hit_flags[hit_slot] = flag
	AddFlagPersistent(flag)
end

local function ForgetHits()
	for slot, flag in pairs(hit_flags) do
		RemoveFlagPersistent(flag)
		hit_flags[slot] = nil
	end
end

-- Mods can only start programs if the player has allowed unsafe mods.
local function StartProgram()
	if type(require) ~= "function" or not Setting("autostart", true) then
		return
	end
	local path = "mods\\" .. MOD .. "\\noita-shock-plus.exe"
	local file = io.open(path, "rb")
	if file == nil then
		print("Noita Shock Plus: " .. path .. " not found, start the program yourself")
		return
	end
	file:close()
	local ok, err = pcall(function()
		local ffi = require("ffi")
		pcall(ffi.cdef, "unsigned int __stdcall WinExec(const char* command, unsigned int show);")
		pcall(ffi.cdef, "unsigned int __stdcall GetCurrentProcessId(void);")
		-- the program watches this process and quits when Noita does
		local command = '"' .. path .. '" -auto -pid ' .. string.format("%d", tonumber(ffi.C.GetCurrentProcessId()))
		-- 0 = hidden. It returns at once. A second copy notices the first one and quits.
		local result = ffi.C.WinExec(command, 0)
		if result <= 31 then
			error("WinExec returned " .. tostring(result))
		end
	end)
	print("Noita Shock Plus: " .. (ok and "program started" or ("could not start the program: " .. tostring(err))))
end

-------------------------------------------------------------------------------
-- Emergency stop

-- The key always stops at once. Only Shift + key resumes, and only when the key has been left
-- alone for a while, so hammering it is safe even with Shift held.
local function CheckEmergencyStop()
	quiet_frames = quiet_frames + 1
	resumed_frames = resumed_frames + 1
	status_frames = status_frames + 1
	if not InputIsKeyJustDown(settings.estop_key) then
		return
	end
	local rested = quiet_frames > RESUME_FRAMES
	quiet_frames = 0
	local shift = InputIsKeyDown(KEY_LSHIFT) or InputIsKeyDown(KEY_RSHIFT)
	status_frames = 0 -- any press shows the current state again
	if stopped then
		if shift and rested then
			stopped = false
			resumed_frames = 0
			RemoveFlagPersistent("nsp_estop")
		end
	elseif not (shift and resumed_frames < REPEAT_FRAMES) then
		stopped = true
		AddFlagPersistent("nsp_estop")
		ForgetHits()
		expected = { shock = 0, vibrate = 0, free = 0 }
	end
end

-------------------------------------------------------------------------------
-- Display

local function Approach(value, active, rise, fall)
	if active then
		return math.min(1, value + rise)
	end
	return math.max(0, value - fall)
end

local function DrawImage(id, x, y, name, alpha, scale_x, scale_y)
	GuiOptionsAddForNextWidget(gui, GUI_OPTION.NonInteractive)
	GuiImage(gui, id, x, y, FILES .. name, alpha, scale_x, scale_y)
end

-- Drawn every frame from the current state, so nothing can queue up or lag behind.
local function DrawDisplay(burning)
	-- the program creates these flags while a command that was accepted is running
	if frames % 3 == 0 then
		shock_active = ProgramFlag("nsp_fx_shock")
		vibrate_active = ProgramFlag("nsp_fx_vibrate")
	end
	local shock = settings.preview or not stopped and (shock_active or Expected("shock", burning))
	local vibrate = settings.preview or not stopped and (vibrate_active or Expected("vibrate", burning))
	shock_icon = Approach(shock_icon, shock, 0.5, 0.1)
	vibrate_icon = Approach(vibrate_icon, vibrate, 0.5, 0.1)
	-- slow to fade, so that the fire shocks glow instead of flashing
	vignette = Approach(vignette, shock, 0.1, 0.02)

	gui = gui or GuiCreate()
	GuiStartFrame(gui)
	local width, height = GuiGetScreenDimensions(gui)

	if settings.vignette and vignette > 0 then
		GuiZSetForNextWidget(gui, 100) -- behind everything else
		local image_width, image_height = GuiGetImageDimensions(gui, FILES .. "vignette.png", 1)
		DrawImage(1, 0, 0, "vignette.png", vignette * settings.vignette_strength, width / image_width, height / image_height)
	end
	if settings.icons then
		if shock_icon > 0 then
			DrawImage(2, width / 2 - 19, 14, "shock.png", shock_icon, 1, 1)
		end
		if vibrate_icon > 0 then
			-- a small wobble while it runs
			local x = vibrate and (frames % 4 < 2 and -0.5 or 0.5) or 0
			DrawImage(3, width / 2 + 3 + x, 14, "vibrate.png", vibrate_icon, 1, 1)
		end
	end

	if status_frames >= STATUS_FRAMES then
		return
	end
	local text
	if stopped then
		local key = settings.estop_key
		text = "SHOCKS STOPPED - Shift + " .. (key_names[key] or ("key " .. key)) .. " to turn them back on"
		GuiColorSetForNextWidget(gui, 1, 0.3, 0.3, 1)
	else
		text = "SHOCKS ARE ON"
		GuiColorSetForNextWidget(gui, 0.4, 1, 0.4, 1)
	end
	local text_width = GuiGetTextDimensions(gui, text)
	GuiText(gui, (width - text_width) / 2, 40, text)
end

-------------------------------------------------------------------------------
-- Damage

local function Strength(hp, hp_max)
	local percent = math.floor(100 * hp / hp_max)
	local strength = 100 - percent
	if settings.late then
		strength = percent <= 5 and 100 or math.floor(400 / percent)
	end
	return math.max(1, math.min(100, strength))
end

-- Returns whether the player is burning.
local function WatchPlayer()
	local player = EntityGetWithTag("player_unit")[1]
	local damage_model = player and EntityGetFirstComponent(player, "DamageModelComponent")
	player_lost = player == nil -- dead or polymorphed
	if damage_model == nil then
		return false
	end
	local raw_hp = ComponentGetValue2(damage_model, "hp")
	if raw_hp > 0 then
		player_dead = false
	end
	local hp = math.floor(raw_hp * 25)
	local hp_max = math.max(1, math.floor(ComponentGetValue2(damage_model, "max_hp") * 25))
	local burning = ComponentGetValue2(damage_model, "mIsOnFire") == true
	if old_hp ~= nil and hp < old_hp then
		SendHit(Strength(hp, hp_max), math.max(1, math.floor(HIT_MS * (old_hp - hp) / hp_max)), burning)
	end
	old_hp = hp
	return burning
end

local function Frame(burning)
	frames = frames + 1
	if frames % 30 == 1 then
		ReadSettings()
	end
	CheckEmergencyStop()
	Heartbeat(burning and not stopped)
	DrawDisplay(burning)
end

-------------------------------------------------------------------------------
-- Hooks

function OnModPostInit()
	ReadSettings()
	StartProgram()
end

function OnPlayerSpawned()
	old_hp = nil
	if stopped then
		status_frames = 0 -- a reminder at the start of every run
	end
end

function OnWorldPostUpdate()
	Frame(WatchPlayer())
end

function OnPausePreUpdate() -- OnWorldPostUpdate does not run while the game is paused
	Frame(false)
end

function OnPlayerDied(player_entity)
	if player_dead then -- already handled this death
		return
	end
	-- Noita also calls this when a new game is started, the player is still alive then
	if not player_lost and player_entity ~= nil then
		local damage_model = EntityGetFirstComponent(player_entity, "DamageModelComponent")
		if damage_model ~= nil and ComponentGetValue2(damage_model, "hp") > 0 then
			return
		end
	end
	player_dead = true
	if settings.death then
		SendHit(100, settings.death_ms, false)
	end
end
