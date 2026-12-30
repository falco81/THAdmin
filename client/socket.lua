-- The part of LuaSocket that the game's multiplayer uses, over a WebSocket
-- (the browser has no TCP). The page's server passes the bytes to the game server.
local ws = require("wsock")
local M = {_VERSION = "THAdmin browser"}
function M.gettime() return os.time() + (ws.now() % 1) end
local t0 = os.time() - ws.now()
M.gettime = function() return t0 + ws.now() end
function M.sleep() end
local tcp = {}
tcp.__index = tcp
function tcp:settimeout() return 1 end
function tcp:setoption() return 1 end
function tcp:connect()
  if not self.id then self.id = ws.open(os.getenv("THADMIN_SOCKET") or "../ws/game") end
  if ws.state(self.id) == 1 then return 1 end
  return nil, "timeout"
end
function tcp:getpeername() if self.id and ws.state(self.id) == 1 then return "server", 47800 end end
function tcp:send(data)
  if not self.id or ws.state(self.id) == 2 then return nil, "closed", 0 end
  ws.send(self.id, data)
  return #data
end
function tcp:receive(size)
  local parts, n = {self.rest}, #(self.rest or "")
  self.rest = nil
  while n < size do
    local d = ws.receive(self.id)
    if not d then break end
    parts[#parts + 1], n = d, n + #d
  end
  local all = table.concat(parts)
  if #all >= size then self.rest = all:sub(size + 1); return all:sub(1, size) end
  return nil, ws.state(self.id) == 2 and "closed" or "timeout", all
end
function tcp:close() if self.id then ws.close(self.id) end return 1 end
function M.tcp() return setmetatable({}, tcp) end
function M.connect() return nil, "not in the browser" end
function M.bind() return nil, "not in the browser" end
function M.select(_, w)
  local out = {}
  for _, s in ipairs(w or {}) do if s.id and ws.state(s.id) ~= 0 then out[#out + 1] = s end end
  return {}, out
end
return M
