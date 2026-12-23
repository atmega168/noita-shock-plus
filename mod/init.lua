dofile_once("mods/noita_shock_plus/files/nsp_common.lua")

local DAMAGE_SCRIPT = "mods/noita_shock_plus/files/nsp_damage.lua"
local last_hp, last_max, last_fire = -1, -1, nil

function OnPlayerSpawned(player)
  -- don't add a second copy on load
  for _, c in ipairs(EntityGetComponent(player, "LuaComponent") or {}) do
    if ComponentGetValue2(c, "script_damage_received") == DAMAGE_SCRIPT then return end
  end
  EntityAddComponent2(player, "LuaComponent", {
    script_damage_received = DAMAGE_SCRIPT,
    execute_every_n_frame = -1,
  })
end

function OnWorldPostUpdate()
  local frame = GameGetFrameNum()

  if frame % 60 == 0 then            -- Send Watchdog every 60 frames
    nsp_send("watchdog")
    nsp_cleanup(120)                 -- remove flags older than 120 frames
  end
  if frame % 10 ~= 0 then return end -- Only continue to do checks every 10 frames

  local player = EntityGetWithTag("player_unit")[1]
  if not player then return end

  local dmc = EntityGetFirstComponent(player, "DamageModelComponent")
  if dmc then
    local hp  = math.floor(ComponentGetValue2(dmc, "hp") * 25 + 0.5)
    local max = math.floor(ComponentGetValue2(dmc, "max_hp") * 25 + 0.5)
    if hp ~= last_hp or max ~= last_max then
      nsp_send("health", hp, max)
      last_hp, last_max = hp, max
    end
  end

  local burning = GameGetGameEffectCount(player, "ON_FIRE") > 0
  if burning ~= last_fire then
    nsp_send("fire", burning and 1 or 0)
    last_fire = burning
  end
end

function OnPausedChanged(is_paused, is_inventory_pause)
  nsp_send("pause", (is_paused or is_inventory_pause) and 1 or 0)
end