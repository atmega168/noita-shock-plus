-- Minimal LuaJIT FFI binding for the WebSocket client of pollnet
-- (https://github.com/probable-basilisk/pollnet, MIT licence, see files/pollnet-LICENSE.txt).
-- Needs unsafe mods (request_no_api_restrictions), because it uses require("ffi").

local M = {}

local CDEF = [[
typedef struct pollnet_ctx pollnet_ctx;
typedef uint64_t sockethandle_t;
typedef uint32_t socketstatus_t;
const char* pollnet_version();
pollnet_ctx* pollnet_get_or_init_static();
void pollnet_close_all(pollnet_ctx* ctx);
sockethandle_t pollnet_open_ws(pollnet_ctx* ctx, const char* url);
void pollnet_close(pollnet_ctx* ctx, sockethandle_t handle);
void pollnet_send(pollnet_ctx* ctx, sockethandle_t handle, const char* msg);
socketstatus_t pollnet_update(pollnet_ctx* ctx, sockethandle_t handle);
uint32_t pollnet_get_data_size(pollnet_ctx* ctx, sockethandle_t handle);
const uint8_t* pollnet_unsafe_get_data_ptr(pollnet_ctx* ctx, sockethandle_t handle);
]]

local STATUS = { [0] = "invalid", "error", "closed", "opening", "nodata", "hasdata", "newclient" }

local ffi, lib, ctx

-- Loads the DLL. Returns nil and a message if that is not possible.
function M.load(path)
	if lib ~= nil then
		return true
	end
	if type(require) ~= "function" then
		return nil, "unsafe mods are not allowed"
	end
	local ok, err = pcall(function()
		ffi = require("ffi")
		pcall(ffi.cdef, CDEF) -- fails harmlessly if a previous run already declared it
		lib = ffi.load(path)
		-- The context outlives a new game. Sockets of the previous run are closed here.
		ctx = lib.pollnet_get_or_init_static()
		lib.pollnet_close_all(ctx)
	end)
	if not ok then
		lib = nil
		return nil, tostring(err)
	end
	return true
end

function M.version()
	return lib and ffi.string(lib.pollnet_version()) or nil
end

local Socket = {}
Socket.__index = Socket

function M.open_ws(url)
	return setmetatable({ handle = lib.pollnet_open_ws(ctx, url), status = "opening" }, Socket)
end

local function message(self)
	local size = lib.pollnet_get_data_size(ctx, self.handle)
	if size == 0 then
		return ""
	end
	-- ffi.string copies, so the pointer is only held for the copy
	return ffi.string(lib.pollnet_unsafe_get_data_ptr(ctx, self.handle), size)
end

-- Returns the next message, or nil. self.status is "opening", "open", "closed" or "error".
function Socket:receive()
	if self.status == "closed" or self.status == "error" then
		return nil
	end
	local result = STATUS[tonumber(lib.pollnet_update(ctx, self.handle))] or "error"
	if result == "hasdata" then
		self.status = "open"
		return message(self)
	elseif result == "nodata" then
		self.status = "open"
	elseif result == "opening" then
		self.status = "opening"
	elseif result == "closed" then
		self.status = "closed"
	else
		self.status = "error"
		self.error = message(self)
	end
	return nil
end

function Socket:send(text)
	lib.pollnet_send(ctx, self.handle, text)
end

function Socket:close()
	if self.status ~= "closed" then
		lib.pollnet_close(ctx, self.handle)
		self.status = "closed"
	end
end

return M
