-- Helper Friends 
-- Make each flag Unique with a seqence number - then keep track of them to clean up
function nsp_send(...)
  local seq = tonumber(GlobalsGetValue("nsp_seq", "0")) + 1
  GlobalsSetValue("nsp_seq", tostring(seq))

  local flag = "nsp_" .. table.concat({...}, "_") .. "_" .. seq
  AddFlagPersistent(flag)

  -- remember it so we can remove it later
  GlobalsSetValue("nsp_pending",
    GlobalsGetValue("nsp_pending", "") .. flag .. "=" .. GameGetFrameNum() .. ";")
end

-- remove flags older than max_age frames 

function nsp_cleanup(max_age)
  local now, keep = GameGetFrameNum(), {}
  for flag, frame in string.gmatch(GlobalsGetValue("nsp_pending", ""), "([^=;]+)=(%d+);") do
    if now - tonumber(frame) > max_age then
      RemoveFlagPersistent(flag)
    else
      keep[#keep + 1] = flag .. "=" .. frame .. ";"
    end
  end
  GlobalsSetValue("nsp_pending", table.concat(keep))
end
