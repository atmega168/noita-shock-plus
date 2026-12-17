-- Noita Shock Plus
-- Based on Noita Shock Mod by caesarakalaeii, https://github.com/caesarakalaeii/noita_shock_mod
--
-- The mod sends damage, fire and death to ShockBridge (https://github.com/atmega168/ShockBridge)
-- over a local WebSocket. ShockBridge holds the accounts, devices and limits and plays the cues.
-- The mod uses three cue slots there, starting at the one set in Mod Settings:
--   first      hits: one step, stretched to the length of the hit, played with the hit's strength
--   first + 1  fire: repeats while the player burns
--   first + 2  death
-- A slot locked in the ShockBridge app keeps its own cue; the mod still plays it.

dofile_once("data/scripts/lib/utilities.lua")

local MOD = "noita_shock_plus"
local FOLDER = "mods/" .. MOD .. "/"
local FILES = FOLDER .. "files/"
local VERSION = "dev" -- set by build.sh

local pollnet = dofile_once(FILES .. "pollnet.lua")
local Bridge = dofile_once(FILES .. "bridge.lua")

local HIT_MS = 2000 -- length of a hit that takes all health, before the longest hit limit
local MAX_HIT_AGE_MS = 5000 -- a hit that waited this long is dropped instead of arriving late
local BURN_HIT_MS = 100 -- smaller hits count as burn damage while burning
local RESUME_FRAMES = 90 -- the stop key has to rest this long before shocks can be turned on
local REPEAT_FRAMES = 60 -- another Shift + key right after turning shocks on is ignored
local STATUS_FRAMES = 240 -- how long messages are shown
local KEY_LSHIFT = 225
local KEY_RSHIFT = 229

local PRIORITY = { fire = 3, hit = 5, death = 9 } -- a higher priority cue replaces a lower one
local MODE = { shock = "S", vibrate = "V", beep = "B" }

local settings = {}
local slots_written = nil -- the slot settings that were last sent
local frames = 0

local old_hp = nil
local player_lost = true
local player_dead = true -- no death shock until a living player has been seen

local stopped = ModSettingGet(MOD .. ".stopped") == true -- an emergency stop stays on, even after a restart
local quiet_frames = 1000
local resumed_frames = 1000

local pending = nil -- the hit that waits for the pause after the previous one
local hit_until, next_hit_at = 0, 0 -- times in ms
local fire_sent = false

local status = { text = nil, color = nil, frames = 1000 }
local remind_at = nil -- when to say that ShockBridge is not running
local last_logged = nil

local gui = nil
local shock_icon, vibrate_icon, vignette = 0, 0, 0

local key_names = {}
for name, code in (ModTextFileGetContent("data/scripts/debug/keycodes.lua") or ""):gmatch("Key_(%S+)%s*=%s*(%d+)") do
	key_names[tonumber(code)] = name:upper()
end

local function Now()
	if GameGetRealWorldTimeSinceStarted ~= nil then
		return GameGetRealWorldTimeSinceStarted() * 1000
	end
	return frames * 1000 / 60
end

local function Show(text, color)
	status.text, status.color, status.frames = text, color, 0
end

local RED = { 1, 0.3, 0.3 }
local GREEN = { 0.4, 1, 0.4 }
local YELLOW = { 1, 0.85, 0.3 }

local function Log(text)
	print("Noita Shock Plus: " .. text)
	if text ~= last_logged or status.frames >= STATUS_FRAMES then
		last_logged = text
		Show(text, YELLOW)
	end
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

local function Clamp(v, lo, hi)
	return math.max(lo, math.min(hi, v))
end

local function Trim(s)
	return (tostring(s):gsub("^%s+", ""):gsub("%s+$", ""))
end

-- "1,2" are device numbers, anything else is the name of a device group in ShockBridge
local function Targets(text)
	text = Trim(text)
	if text:match("^[%d,%s]+$") then
		return "D" .. text:gsub("%s", "")
	end
	return "G" .. Bridge.quote(text)
end

local function ReadSettings()
	settings.url = Trim(Setting("bridge_url", "ws://127.0.0.1:47170"))
	settings.targets = Targets(Setting("devices", "all"))
	settings.slot = Clamp(Whole("first_slot", 1), 1, 9997)
	settings.strongest = Clamp(Whole("strongest", 100), 1, 100)
	settings.estop_key = Whole("estop_key", 65)
	settings.late = Setting("late", false)
	settings.operation = MODE[Setting("operation", "shock")] and Setting("operation", "shock") or "shock"
	settings.min_ms = Whole("min_ms", 300)
	settings.max_ms = math.max(settings.min_ms, Whole("max_ms", 2000))
	settings.cooldown_ms = Whole("cooldown_ms", 1000)
	settings.fire = Setting("fire", true)
	settings.fire_shock = Clamp(Whole("fire_shock", 5), 1, 100)
	settings.death = Setting("death", true)
	settings.death_ms = Whole("death_ms", 1000)
	settings.icons = Setting("icons", true)
	settings.preview = Setting("preview", false)
	settings.vignette = Setting("vignette", false)
	settings.vignette_strength = Whole("vignette_strength", 60) / 100
end

-------------------------------------------------------------------------------
-- ShockBridge

local bridge = nil
local load_error = nil

local function Slot(name)
	if name == "hit" then
		return settings.slot
	elseif name == "fire" then
		return settings.slot + 1
	end
	return settings.slot + 2
end

-- The cues the mod writes into its slots. Levels are percent of each device's limit.
local function SlotCues()
	local mode = MODE[settings.operation]
	-- fire: 300 ms shock, then 200 ms vibration, every 500 ms
	local fire_shock = settings.operation == "shock" and ("S" .. settings.fire_shock) or "~"
	return {
		{ name = "hit", body = mode .. "100", cycle = 1000, loops = 1, title = "Noita Shock Plus: hit" },
		{ name = "fire", body = fire_shock .. "@3 V20@2", cycle = 500, loops = 0, title = "Noita Shock Plus: fire" },
		{ name = "death", body = mode .. "100", cycle = 1000, loops = 1, title = "Noita Shock Plus: death" },
	}
end

local function WriteSlots()
	local key = settings.slot .. "|" .. settings.operation .. "|" .. settings.fire_shock
	if key == slots_written or bridge == nil or not bridge.ready then
		return
	end
	slots_written = key
	for _, cue in ipairs(SlotCues()) do
		local slot = Slot(cue.name)
		bridge:send(string.format("SW S%d B%s T%d L%d W%s", slot, Bridge.quote(cue.body), cue.cycle, cue.loops,
			Bridge.quote(cue.title)), function(ok, code)
			if not ok and code == 15 then
				print("Noita Shock Plus: slot " .. slot .. " is locked in ShockBridge, its own cue is used")
				return true
			end
		end)
	end
end

-- Play starts a slot on the devices from Mod Settings.
-- intensity is percent of the slot's levels; ms stretches one cycle of the cue to that length.
local function Play(name, intensity, ms)
	local line = string.format("PL S%d %s I%d K%d", Slot(name), settings.targets, Clamp(intensity, 0, 100), PRIORITY[name])
	if ms ~= nil then
		line = line .. " L1 R" .. Bridge.number(Clamp(1000 / ms, 0.01, 100))
	else
		line = line .. " L0"
	end
	return bridge:send(line)
end

local function StopFire()
	if fire_sent and bridge ~= nil then
		bridge:send("PS S" .. Slot("fire"))
	end
	fire_sent = false
end

local function StartBridge()
	local ok, err = pollnet.load(FOLDER .. "pollnet.dll")
	if not ok then
		load_error = err
		print("Noita Shock Plus: cannot load pollnet.dll: " .. tostring(err))
		return
	end
	bridge = Bridge.new({
		open = pollnet.open_ws,
		log = Log,
		on_ready = function()
			bridge:send("BH W" .. Bridge.quote("Noita Shock Plus") .. " X" .. Bridge.quote(VERSION))
			slots_written = nil
			fire_sent = false
			WriteSlots()
			if not stopped then
				Show("Connected to ShockBridge", GREEN)
			end
		end,
		on_lost = function()
			fire_sent = false
			Show("Lost the connection to ShockBridge", RED)
		end,
	})
end

-------------------------------------------------------------------------------
-- Hits

local function Strength(hp, hp_max)
	local percent = math.floor(100 * hp / hp_max)
	local strength = 100 - percent
	if settings.late then
		strength = percent <= 5 and 100 or math.floor(400 / percent)
	end
	return Clamp(strength, 1, 100)
end

-- strength is 1-100 and becomes a share of "Strongest hit"
local function AddHit(strength, ms, burning)
	if stopped then
		return
	end
	if burning and settings.fire and settings.operation ~= "beep" and ms < BURN_HIT_MS then
		return -- burn damage, the fire cue covers it
	end
	local now = Now()
	if pending == nil then
		pending = { strength = strength, ms = ms, at = now }
		return
	end
	-- hits during the pause after a hit merge into the strongest one
	pending.strength = math.max(pending.strength, strength)
	pending.ms = math.max(pending.ms, ms)
	pending.at = now
end

local function SendHits(now)
	if pending ~= nil and now - pending.at > MAX_HIT_AGE_MS then
		pending = nil
	end
	if pending == nil or now < next_hit_at or bridge == nil or not bridge.ready then
		return
	end
	local ms = Clamp(pending.ms, settings.min_ms, settings.max_ms)
	local intensity = math.max(1, math.floor(pending.strength * settings.strongest / 100 + 0.5))
	pending = nil
	if Play("hit", intensity, ms) then
		fire_sent = false -- the hit replaces the fire cue, it starts again afterwards
		hit_until = now + ms
		next_hit_at = hit_until + settings.cooldown_ms
	end
end

local function UpdateFire(now, burning)
	local want = burning and settings.fire and settings.operation ~= "beep" and not stopped
		and bridge ~= nil and bridge.ready and now >= hit_until and pending == nil
	if want and not fire_sent then
		-- sent once per burn; if it ends by itself (dose limit, error) it is not repeated
		fire_sent = Play("fire", 100, nil)
	elseif not want then
		StopFire()
	end
end

-------------------------------------------------------------------------------
-- Emergency stop

-- The key always stops at once. Only Shift + key resumes, and only when the key has been left
-- alone for a while, so hammering it is safe even with Shift held.
local function StopText()
	local key = settings.estop_key
	return "SHOCKS STOPPED - Shift + " .. (key_names[key] or ("key " .. key)) .. " to turn them back on"
end

local function CheckEmergencyStop()
	quiet_frames = quiet_frames + 1
	resumed_frames = resumed_frames + 1
	if not InputIsKeyJustDown(settings.estop_key) then
		return
	end
	local rested = quiet_frames > RESUME_FRAMES
	quiet_frames = 0
	local shift = InputIsKeyDown(KEY_LSHIFT) or InputIsKeyDown(KEY_RSHIFT)
	if stopped then
		if shift and rested then
			stopped = false
			resumed_frames = 0
			ModSettingSet(MOD .. ".stopped", false)
		end
	elseif not (shift and resumed_frames < REPEAT_FRAMES) then
		stopped = true
		ModSettingSet(MOD .. ".stopped", true)
		pending = nil
		fire_sent = false
		if bridge ~= nil then
			bridge:send("XX") -- stops every cue on every device; devices stay armed
		end
	end
	-- any press shows the current state again
	if stopped then
		Show(StopText(), RED)
	else
		Show("SHOCKS ARE ON", GREEN)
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
local function DrawDisplay()
	local shock, vibrate = settings.preview, settings.preview
	if not stopped and bridge ~= nil then
		local hit = bridge:playing(Slot("hit")) or bridge:playing(Slot("death"))
		local fire_shocking = frames % 30 < 18 -- follows the 300 ms / 200 ms fire cue
		local fire = bridge:playing(Slot("fire"))
		shock = shock or (hit and settings.operation == "shock")
			or (fire and fire_shocking and settings.operation == "shock")
		vibrate = vibrate or (hit and settings.operation == "vibrate") or (fire and not fire_shocking)
	end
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

	status.frames = status.frames + 1
	if status.text == nil or status.frames >= STATUS_FRAMES then
		return
	end
	GuiColorSetForNextWidget(gui, status.color[1], status.color[2], status.color[3], 1)
	local text_width = GuiGetTextDimensions(gui, status.text)
	GuiText(gui, (width - text_width) / 2, 40, status.text)
end

-------------------------------------------------------------------------------
-- Damage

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
		AddHit(Strength(hp, hp_max), math.max(1, math.floor(HIT_MS * (old_hp - hp) / hp_max)), burning)
	end
	old_hp = hp
	return burning
end

local function Frame(burning)
	frames = frames + 1
	if frames % 30 == 1 then
		ReadSettings()
		if bridge ~= nil then
			bridge:set_url(settings.url)
			WriteSlots()
		end
	end
	local now = Now()
	CheckEmergencyStop()
	if bridge ~= nil then
		bridge:update(now)
		SendHits(now)
		UpdateFire(now, burning)
		if remind_at ~= nil and now >= remind_at then
			remind_at = nil
			if not bridge.ready and not stopped then
				Show("ShockBridge is not running. Start it to send shocks.", YELLOW)
			end
		end
	end
	DrawDisplay()
end

-- The reminder at the start of a run: emergency stop first, then the connection.
local function StartMessage()
	if stopped then
		Show(StopText(), RED)
	elseif load_error == "unsafe mods are not allowed" then
		Show("Noita Shock Plus needs unsafe mods: allow them in the Mods menu", RED)
	elseif load_error ~= nil then
		Show("Noita Shock Plus cannot load pollnet.dll: " .. load_error, RED)
	elseif bridge ~= nil then
		remind_at = Now() + 2000 -- gives the first connection a moment
	end
end

-------------------------------------------------------------------------------
-- Hooks

function OnModPostInit()
	ReadSettings()
	StartBridge()
	if bridge ~= nil then
		bridge:set_url(settings.url)
	end
end

function OnPlayerSpawned()
	old_hp = nil
	StartMessage()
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
	pending = nil
	if settings.death and not stopped and bridge ~= nil then
		local ms = Clamp(settings.death_ms, settings.min_ms, settings.max_ms)
		if Play("death", settings.strongest, ms) then
			fire_sent = false
			hit_until = Now() + ms
			next_hit_at = hit_until + settings.cooldown_ms
		end
	end
end
