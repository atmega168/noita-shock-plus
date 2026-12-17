-- Tests for mod/files/bridge.lua with a fake socket. Run from the repository root:
--   luajit test/bridge_test.lua
local Bridge = dofile("mod/files/bridge.lua")

local failures = 0
local function check(name, ok)
	if not ok then
		failures = failures + 1
		print("FAIL " .. name)
	end
end

local function fake()
	local sock = { status = "opening", sent = {}, inbox = {} }
	function sock:receive()
		return table.remove(self.inbox, 1)
	end
	function sock:send(text)
		self.sent[#self.sent + 1] = text
	end
	function sock:close()
		self.status = "closed"
	end
	return sock
end

local sock, readies, logs = nil, 0, {}
local b = Bridge.new({
	open = function()
		sock = fake()
		return sock
	end,
	on_ready = function()
		readies = readies + 1
	end,
	log = function(text)
		logs[#logs + 1] = text
	end,
})

check("quote", Bridge.quote('a "b" \\c') == '"a \\"b\\" \\\\c"')
check("number", Bridge.number(2) == "2" and Bridge.number(1000 / 300) == "3.333" and Bridge.number(0.5) == "0.5")

b:set_url("ws://127.0.0.1:47170")
b:update(0)
check("opens", sock ~= nil and not b.ready)
check("no send before open", b:send("BK") == false)
sock.status = "open"
b:update(10)
check("ready", b.ready and readies == 1)

local reply
b:send("PL S1 D1", function(ok, code, text)
	reply = { ok, code, text }
	return true
end)
check("request id", sock.sent[1] == "PL S1 D1 N1")
sock.inbox[1] = "err E9 N1 device D1 is disarmed"
b:update(20)
check("error reply", reply and reply[1] == false and reply[2] == 9 and reply[3] == "device D1 is disarmed")
check("handled error not logged", #logs == 0)

b:send("SW S1")
sock.inbox[1] = "err E3 N2 bad"
b:update(30)
check("unhandled error logged", #logs == 1)

sock.inbox[1] = 'ev start S2 C"fire" D1\nev start S2 C"fire" D2'
b:update(40)
check("playing", b:playing(2))
sock.inbox[1] = 'ev end S2 C"fire" D1'
b:update(50)
check("still playing on D2", b:playing(2))
sock.inbox[1] = 'ev timeout S2 C"fire" D2'
b:update(60)
check("stopped", not b:playing(2))
sock.inbox[1] = 'ev start S1 C"a D9" D3'
sock.inbox[2] = "ev stopall"
b:update(70)
check("stopall clears", not b:playing(1))

local before = #sock.sent
b:update(70 + 300)
check("keepalive", sock.sent[#sock.sent]:match("^BK N%d+$") ~= nil and #sock.sent == before + 1)

sock.status = "closed"
b:update(400)
check("drops on close", not b.ready and b.sock == nil)
b:update(1000)
check("waits before retrying", b.sock == nil)
b:update(3500)
sock.status = "open"
b:update(3510)
check("reconnects", b.ready and readies == 2)

sock.inbox[1] = "ev kicked"
b:update(3600)
check("kicked", b.sock == nil and not b.ready)

if failures > 0 then
	os.exit(1)
end
print("ok")
