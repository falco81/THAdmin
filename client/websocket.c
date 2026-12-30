/* The game's connection to the server through a WebSocket of the page.
 * Lua module "wsock": open(url) -> id, state(id) -> 0 connecting, 1 open, 2 closed,
 * send(id, data), receive(id) -> data or nil, close(id). */
#include <emscripten.h>
#include <lauxlib.h>
#include <stdlib.h>

EM_JS(int, ws_open, (const char* url), {
  const list = Module.gameSockets = Module.gameSockets || [];
  const s = {state: 0, chunks: [], out: []};
  const ws = s.ws = new WebSocket(new URL(UTF8ToString(url), location.href.replace(/^http/, 'ws')));
  ws.binaryType = 'arraybuffer';
  ws.onopen = () => { s.state = 1; for (const d of s.out) ws.send(d); s.out = []; };
  ws.onmessage = (e) => { s.chunks.push(typeof e.data === 'string' ? new TextEncoder().encode(e.data) : new Uint8Array(e.data)); };
  ws.onclose = ws.onerror = () => { s.state = 2; };
  return list.push(s) - 1;
});
EM_JS(int, ws_state, (int id), { return Module.gameSockets[id].state; });
EM_JS(void, ws_send, (int id, const char* p, int n), {
  const s = Module.gameSockets[id], d = HEAPU8.slice(p, p + n);
  if (s.state === 1) s.ws.send(d); else if (s.state === 0) s.out.push(d);
});
EM_JS(int, ws_pending, (int id), { const c = Module.gameSockets[id].chunks; return c.length ? c[0].length : -1; });
EM_JS(void, ws_take, (int id, char* p), { HEAPU8.set(Module.gameSockets[id].chunks.shift(), p); });
EM_JS(void, ws_close, (int id), { const s = Module.gameSockets[id]; if (s.state !== 2) s.ws.close(1000); s.state = 2; });

static int l_open(lua_State* L) { lua_pushinteger(L, ws_open(luaL_checkstring(L, 1))); return 1; }
static int l_state(lua_State* L) { lua_pushinteger(L, ws_state(luaL_checkinteger(L, 1))); return 1; }
static int l_send(lua_State* L) {
  size_t n; const char* s = luaL_checklstring(L, 2, &n);
  ws_send(luaL_checkinteger(L, 1), s, (int)n);
  return 0;
}
static int l_receive(lua_State* L) {
  int id = luaL_checkinteger(L, 1), n = ws_pending(id);
  if (n < 0) return 0;
  luaL_Buffer b; char* p = luaL_buffinitsize(L, &b, n);
  ws_take(id, p);
  luaL_pushresultsize(&b, n);
  return 1;
}
static int l_close(lua_State* L) { ws_close(luaL_checkinteger(L, 1)); return 0; }
static int l_eval(lua_State* L) { emscripten_run_script(luaL_checkstring(L, 1)); return 0; }
static int l_now(lua_State* L) { lua_pushnumber(L, emscripten_get_now() / 1000); return 1; }

int luaopen_wsock(lua_State* L) {
  static const luaL_Reg f[] = {{"open", l_open}, {"state", l_state}, {"send", l_send}, {"receive", l_receive},
    {"close", l_close}, {"js", l_eval}, {"now", l_now}, {NULL, NULL}};
  luaL_newlib(L, f);
  return 1;
}
