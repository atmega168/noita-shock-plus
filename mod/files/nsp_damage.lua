dofile_once("mods/noita_shock_plus/files/nsp_common.lua")

function damage_received(damage, message, entity_thats_responsible, is_fatal, projectile_thats_responsible)
  if damage <= 0 then return end                       -- healing
  if not is_fatal and message and string.find(message, "fire") then
    return                                             -- Burning effect to owies
  end
  local hp = math.max(1, math.floor(damage * 25 + 0.5)) -- 25 HP to 1 damage
  nsp_send("damage", hp, is_fatal and 1 or 0)
end