#!/usr/bin/env python3
"""Changes of the OpenTH source for the browser (only C++; the Lua code stays as
released, its checksum is the build the server asks for)."""
import pathlib, shutil, sys
root, here = pathlib.Path(sys.argv[1]), pathlib.Path(__file__).parent
def edit(name, *pairs):
    p = root / name; s = p.read_text()
    for a, b in pairs:
        if s.count(a) != 1: sys.exit(f"{name}: this release differs, cannot patch: {a[:60]!r} x{s.count(a)}")
        s = s.replace(a, b)
    p.write_text(s)
edit("CorsixTH/Src/sdl_core.cpp",
  ("void mainloop(lua_State* L) {\n  SDL_TimerID timer =\n      SDL_AddTimer(usertick_period_ms, timer_frame_callback, nullptr);\n  SDL_Event e;\n",
   """// The browser calls this once a frame and must get control back: what the
// loop keeps between two rounds is static here, and the ticks are counted.
#include <emscripten.h>
static bool mainloop_step(lua_State* L) {
  static bool first = true;
  static double next_tick = 0;
  static const SDL_TimerID timer = 0;
  SDL_Event e;
  if (first) {
"""),
  ("  std::string_view last_dispatch;\n  bool wait_error = false;", "  }\n  std::string_view last_dispatch;\n  bool wait_error = false;"),
  ("  bool in_background = false;", "  static bool in_background = false;"),
  ("  bool unfocused = false;", "  [[maybe_unused]] static bool unfocused = false;"),
  ("""  lua_getglobal(L, "TheApp");
  lua_getfield(L, -1, "video");
  render_target* target = static_cast<render_target*>(lua_touserdata(L, -1));
""", """  if (first) {
    first = false;
    next_tick = emscripten_get_now();
    lua_getglobal(L, "TheApp");
    lua_getfield(L, -1, "video");
  }
  render_target* target = static_cast<render_target*>(lua_touserdata(L, -1));
"""),
  ("""  auto next_event = [&in_background, &unfocused](SDL_Event* ev) -> bool {
    while (in_background || unfocused) {
      if (SDL_WaitEventTimeout(ev, 50)) {
        return true;
      }
    }
    return SDL_WaitEvent(ev);
  };

  while ((wait_error = next_event(&e))) {""",
   """  double now_ms = emscripten_get_now();
  // (A hidden tab runs once a second: catch up, but not for ever.)
  if (now_ms - next_tick > 2000) next_tick = now_ms - 2000;
  int rounds = 0;
  while (now_ms >= next_tick && rounds < 60) {
    next_tick += usertick_period_ms;
    ++rounds;
    SDL_zero(e);
    e.type = SDL_USEREVENT_TICK;"""),
  # One picture for all the ticks of a round: a slow browser would fall behind
  # for ever if it drew each of them. It is drawn without the focus too, the
  # panel of THAdmin lies next to the game.
  ("    if ((do_frame || !fps.limit_fps) && !in_background && !unfocused) {\n",
   """    static bool owed = false;
    owed = owed || do_frame;
    if ((now_ms < next_tick || rounds >= 60) && (owed || !fps.limit_fps) && !in_background) {
      owed = false;
"""),
  ("""  if (wait_error) {
    std::fprintf(stderr, "%s\\n", SDL_GetError());
  }

leave_loop:
  SDL_RemoveTimer(timer);
}
""", """  (void)wait_error;
  return true;

leave_loop:
  return false;
}

static lua_State* page_state = nullptr;
extern "C" EMSCRIPTEN_KEEPALIVE void thadmin_lua(const char* code) {
  if (page_state && luaL_dostring(page_state, code)) {
    std::fprintf(stderr, "%s\\n", lua_tostring(page_state, -1));
    lua_pop(page_state, 1);
  }
}

void mainloop(lua_State* L) {
  page_state = L;
  emscripten_set_main_loop_arg(
      [](void* p) {
        if (!mainloop_step(static_cast<lua_State*>(p))) {
          emscripten_cancel_main_loop();
          EM_ASM({ if (Module.onGameEnd) Module.onGameEnd(); });
        }
      },
      L, 0, false);
}
"""))
edit("CorsixTH/SrcUnshared/main.cpp", ("    mainloop(L.get());", "    mainloop(L.release());\n    return 0;  // (the page goes on calling the loop)"))
edit("CorsixTH/Src/main.cpp",
  ("  // require \"debug\" (Harmless", """  lua_getglobal(L, "package");
  lua_getfield(L, -1, "preload");
  lua_pushcfunction(L, luaopen_wsock);
  lua_setfield(L, -2, "wsock");
  lua_pop(L, 2);

  // require \"debug\" (Harmless"""),
  ("int lua_init_no_eval(lua_State* L) {", "extern \"C\" int luaopen_wsock(lua_State* L);\n\nint lua_init_no_eval(lua_State* L) {"))
edit("CorsixTH/CMakeLists.txt", ("  if(FREETYPE_FOUND)", "  if(TRUE)"))
shutil.copy(here / "fluid_player_none.cpp", root / "CorsixTH/Src/fluid_player.cpp")
