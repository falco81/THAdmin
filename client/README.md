# The game in the browser

OpenTH compiled with Emscripten. `dist/` has the result for the build named in `dist/build.txt`; the game server
accepts only players of the same build. THAdmin shows a notice when the server has another one.

## How it works

* `boot.js` downloads the program, the free files of OpenTH and, after signing in, the data of Theme Hospital from
  THAdmin. The last two stay in the cache of the browser.
* `start.lua` starts the unchanged game, connects it and enters a room with a pass that is valid once, as a
  spectator or in the place of a hospital.
* `websocket.c` and `socket.lua` replace the TCP connection by a WebSocket. THAdmin only passes the bytes on.
* `patch.py` changes the C++ source for the browser (the main loop, no blocking waits). The Lua code of the game
  stays as released, its checksum is the build.
* Without a graphics card the game draws by itself instead of WebGL, which is faster than an emulated one.

There is no music (the browser has no synthesizer for it) and there are no videos.

## Building

    client/build.sh OPENTH_SOURCE LIBRARY_SOURCES WORK_DIR

It needs Emscripten 4.0.9, CMake, Ninja and Python 3. `OPENTH_SOURCE` is a checkout of the release. In
`LIBRARY_SOURCES` are checkouts of these repositories, each in a directory of its name:

| Directory | Repository | Version |
| --- | --- | --- |
| SDL | github.com/libsdl-org/SDL | release-3.4.18 |
| SDL_mixer | github.com/libsdl-org/SDL_mixer | release-3.2.4 |
| freetype | github.com/freetype/freetype | VER-2-13-3 |
| libpng | github.com/pnggroup/libpng | v1.6.48 |
| zlib | github.com/madler/zlib | v1.3.1 |
| zstd | github.com/facebook/zstd | v1.5.7 |
| lua | github.com/lua/lua | v5.5.0 |
| lpeg | github.com/roberto-ieru/LPeg | v1.1.0 |
| lfs | github.com/lunarmodules/luafilesystem | v1_9_0 |
