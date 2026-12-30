-- THAdmin: OpenTH in the browser. Started instead of CorsixTH.lua: the game
-- comes up as always and then joins the room the page was opened for, to watch
-- it (a second referee that nobody asks) or to play a free hospital.
--   THADMIN_MODE watch | play, THADMIN_TOKEN the server's one-time pass,
--   THADMIN_NAME the player's name, THADMIN_DIR where the game's files are
local dir = os.getenv("THADMIN_DIR") or "/game/"
local tell = function(what, text) print("THADMIN " .. what .. " " .. tostring(text or "")) end
assert(loadfile(dir .. "CorsixTH.lua"))(...)
if not TheApp.good_install_folder then tell("error", "data") return end
corsixth.require("mp_lobby")
corsixth.require("mp_transport")
local watch = os.getenv("THADMIN_MODE") ~= "play"
local token = assert(os.getenv("THADMIN_TOKEN"))
local name = os.getenv("THADMIN_NAME") or "Admin"
local host, port = (os.getenv("THADMIN_SERVER") or "server:47800"):match("^(.*):(%d+)$")
local joining, lobby = MultiplayerTransport.startJoin(host, tonumber(port), 20), nil
local started, ended = false, false

local function finish(why, text)
  if ended then return end
  ended = true
  tell(why, text)
end

local function connect()
  local transport, err = MultiplayerTransport.pollJoin(joining)
  if transport == nil then return end
  if not transport then return finish("error", err) end
  lobby = MultiplayerLobby({transport = transport, name = name, address = "server", log = print,
    hello = watch and {role = "spectator", token = token} or nil})
  -- (Who watches runs the game as the referee does: no moves, nobody waits.)
  if watch then lobby.is_referee = true end
  TheApp.mp_lobby = lobby
  lobby:addListener(function(_, event, f)
    if event == "error" then finish("error", f and (f.text or f.code)) end
  end)
  if not watch then
    local welcome = lobby._onWELCOME
    lobby._onWELCOME = function(self, f)
      if welcome then welcome(self, f) end
      self:send("TICKET", {token = token})
    end
  end
  tell("state", "connected")
end

local tick = TheApp.eventHandlers.timer
TheApp.eventHandlers.timer = function(self, ...)
  if not ended then
    if not lobby then connect() elseif lobby.state ~= "in_game" then
      lobby:poll()
      if lobby.state == "closed" then finish("error", lobby.error and lobby.error.text or "closed") end
    elseif not started then
      if self.world and self.mp_session and not self.mp_session.load_data then
        started = true
        tell("state", "running")
      end
    elseif not self.mp_session or lobby.transport.closed then
      finish("end", lobby.error and lobby.error.text)
    end
  end
  return tick(self, ...)
end

-- For the page: thadmin("goto", x, y), thadmin("hospital", n).
rawset(_G, "thadmin", function(what, a, b)
  local ui, world = TheApp.ui, TheApp.world
  if not world or not started then return end
  if what == "goto" then
    ui:scrollMapTo(world.map:WorldToScreen(a, b))
  elseif what == "hospital" and world.hospitals[a] and watch then
    world.mp_local_index = a
    ui.hospital = world:getUIHospital()
    if ui.bottom_panel then ui.bottom_panel:showOwnMessages() end
    MultiplayerSession.lookAtHospital(ui, ui.hospital)
  end
end)
