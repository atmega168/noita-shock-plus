-- Client for the ShockBridge control API (https://github.com/atmega168/ShockBridge).
-- One WebSocket text message is one line. Every line gets one "ok" or "err" reply, matched here
-- by its request ID (N), and "ev" lines report playback. This file uses no Noita API, so it can
-- be tested outside the game.

local M = {}

local RETRY_MS = 3000 -- wait before connecting again
local KICKED_RETRY_MS = 15000 -- after the bridge app disconnected this client
local OPEN_TIMEOUT_MS = 5000
local KEEPALIVE_MS = 250 -- the bridge stops our cues if it hears nothing for its watchdog time (1000 ms)
local MAX_MESSAGES = 64 -- per update

local Bridge = {}
Bridge.__index = Bridge

-- opts.open(url) returns a socket with receive(), send(text), close() and a status field
-- ("opening", "open", "closed" or "error"). opts.on_ready() runs after every (re)connect,
-- opts.log(text) gets problems worth telling the player about.
function M.new(opts)
	return setmetatable({
		open = opts.open,
		on_ready = opts.on_ready or function() end,
		on_lost = opts.on_lost or function() end,
		log = opts.log or print,
		url = nil,
		sock = nil,
		ready = false,
		now = 0,
		retry_at = 0,
		opened_at = 0,
		last_send = 0,
		next_id = 0,
		pending = {},
		active = {}, -- slot -> device -> true, from start/end events
	}, Bridge)
end

-- Quote returns s as a string word of the control API.
function M.quote(s)
	return '"' .. tostring(s):gsub("\\", "\\\\"):gsub('"', '\\"') .. '"'
end

-- Number formats a number word: up to three decimals, no exponent.
function M.number(v)
	local s = string.format("%.3f", v):gsub("0+$", ""):gsub("%.$", "")
	return s
end

function Bridge:set_url(url)
	if url == self.url then
		return
	end
	self.url = url
	self:drop(0)
	self.retry_at = 0
end

-- drop closes the connection and tries again after wait ms.
function Bridge:drop(wait)
	if self.sock ~= nil then
		pcall(self.sock.close, self.sock)
	end
	local was_ready = self.ready
	self.sock, self.ready = nil, false
	self.pending, self.active = {}, {} -- the bridge stops our cues when we disconnect
	self.retry_at = self.now + wait
	if was_ready then
		self.on_lost()
	end
end

function Bridge:update(now)
	self.now = now
	if self.sock == nil then
		if self.url == nil or now < self.retry_at then
			return
		end
		local ok, sock = pcall(self.open, self.url)
		if not ok or sock == nil then
			self.log("Cannot connect to ShockBridge: " .. tostring(sock))
			self.retry_at = now + RETRY_MS
			return
		end
		self.sock, self.opened_at = sock, now
	end

	for _ = 1, MAX_MESSAGES do
		local message = self.sock:receive()
		if message == nil then
			break
		end
		for line in message:gmatch("[^\r\n]+") do
			self:handle(line)
		end
		if self.sock == nil then -- kicked
			return
		end
	end

	local status = self.sock.status
	if status == "open" and not self.ready then
		self.ready = true
		self.last_send = now
		self.on_ready()
	elseif status == "closed" or status == "error" or (status == "opening" and now - self.opened_at > OPEN_TIMEOUT_MS) then
		self:drop(RETRY_MS)
		return
	end
	if self.ready and now - self.last_send >= KEEPALIVE_MS then
		self:send("BK")
	end
end

-- send sends one command. on_reply(ok, code, text) gets the reply; code is the error number.
-- Returns false if there is no connection.
function Bridge:send(line, on_reply)
	if not self.ready then
		return false
	end
	self.next_id = self.next_id % 1000000 + 1
	self.pending[self.next_id] = { line = line, on_reply = on_reply }
	self.sock:send(line .. " N" .. self.next_id)
	self.last_send = self.now
	return true
end

function Bridge:handle(line)
	local head = line:match("^(%a+)")
	if head == "ok" or head == "err" then
		local id = tonumber(line:match("^%a+ N(%d+)") or line:match("^err E%d+ N(%d+)"))
		local request = id and self.pending[id]
		if request == nil then
			return
		end
		self.pending[id] = nil
		if head == "ok" then
			if request.on_reply then
				request.on_reply(true, nil, line:match("^ok N%d+ ?(.*)$"))
			end
			return
		end
		local code = tonumber(line:match("^err E(%d+)"))
		local text = line:match("^err E%d+ N%d+ (.*)$") or ""
		if request.on_reply == nil or request.on_reply(false, code, text) ~= true then
			-- the handler returns true if it dealt with the error itself
			self.log("ShockBridge: " .. text .. " (E" .. tostring(code) .. ", " .. request.line .. ")")
		end
	elseif head == "ev" then
		local kind, slot = line:match("^ev (%a+) S(%d+)")
		slot = tonumber(slot)
		local device = tonumber(line:match(" D(%d+)$"))
		if kind == "start" and slot and device then
			self.active[slot] = self.active[slot] or {}
			self.active[slot][device] = true
		elseif (kind == "end" or kind == "stop" or kind == "timeout") and slot and device then
			if self.active[slot] then
				self.active[slot][device] = nil
			end
		elseif kind == "error" then
			self.log("ShockBridge: " .. (line:match('msg:(".*")$') or line))
		elseif line:match("^ev stopall") then
			self.active = {}
		elseif line:match("^ev kicked") then
			self.log("ShockBridge disconnected Noita Shock Plus")
			self:drop(KICKED_RETRY_MS)
		end
	end
end

-- playing reports whether a cue that this client started runs in the slot on any device.
function Bridge:playing(slot)
	return self.active[slot] ~= nil and next(self.active[slot]) ~= nil
end

function Bridge:close()
	self:drop(0)
	self.url = nil
end

return M
