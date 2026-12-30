#!/bin/bash
# Compile OpenTH for the browser.
#   client/build.sh OPENTH_SOURCE LIBRARY_SOURCES WORK_DIR
# Needs emcc (4.0.9), cmake and ninja in PATH. LIBRARY_SOURCES has the git
# checkouts named in client/README.md. The result is client/dist.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd); th=$1 L=$2 W=$3; P=$W/prefix; mkdir -p "$W" "$P"/{lib,include}
export CFLAGS="-O2 -sSUPPORT_LONGJMP=wasm" CXXFLAGS="-O2 -fwasm-exceptions" J="-j$(nproc)"
lib() { local n=$1; shift; [ -f "$W/$n.done" ] && return; emcmake cmake -S "$L/$n${SUB:-}" -B "$W/$n" -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_INSTALL_PREFIX="$P" -DCMAKE_INSTALL_LIBDIR=lib -DCMAKE_PREFIX_PATH="$P" -DCMAKE_FIND_ROOT_PATH_MODE_PACKAGE=BOTH -DBUILD_SHARED_LIBS=OFF "$@" > "$W/$n.log" 2>&1 && cmake --build "$W/$n" $J >> "$W/$n.log" 2>&1 && cmake --install "$W/$n" >> "$W/$n.log" 2>&1 || { tail -30 "$W/$n.log"; exit 1; }; touch "$W/$n.done"; echo "$n ok"; }
if [ ! -f "$P/lib/libz.a" ]; then
  mkdir -p "$W/zlib"; cp "$L"/zlib/{zlib,zconf}.h "$P/include/"
  ( cd "$W/zlib"; emcc -O2 -DHAVE_UNISTD_H -c "$L"/zlib/*.c; emar rcs "$P/lib/libz.a" ./*.o )
fi
Z="-DZLIB_ROOT=$P -DZLIB_LIBRARY=$P/lib/libz.a -DZLIB_INCLUDE_DIR=$P/include"
SUB=/build/cmake lib zstd -DZSTD_BUILD_PROGRAMS=OFF -DZSTD_BUILD_SHARED=OFF -DZSTD_MULTITHREAD_SUPPORT=OFF -DZSTD_BUILD_TESTS=OFF
lib libpng -DPNG_SHARED=OFF -DPNG_TESTS=OFF -DPNG_TOOLS=OFF $Z
lib freetype -DFT_DISABLE_HARFBUZZ=ON -DFT_DISABLE_BROTLI=ON -DFT_DISABLE_BZIP2=ON -DFT_DISABLE_PNG=ON -DFT_DISABLE_ZLIB=ON
lib SDL -DSDL_SHARED=OFF -DSDL_STATIC=ON -DSDL_TESTS=OFF -DSDL_EXAMPLES=OFF -DSDL_PTHREADS=OFF
lib SDL_mixer -DSDLMIXER_TESTS=OFF -DSDLMIXER_EXAMPLES=OFF -DSDLMIXER_VENDORED=OFF -DSDLMIXER_FLAC_LIBFLAC=OFF -DSDLMIXER_GME=OFF -DSDLMIXER_MOD=OFF -DSDLMIXER_MIDI=OFF -DSDLMIXER_MP3_MPG123=OFF -DSDLMIXER_OPUS=OFF -DSDLMIXER_VORBIS_VORBISFILE=OFF -DSDLMIXER_WAVPACK=OFF
if [ ! -f "$P/lib/liblua.a" ]; then
  mkdir -p "$W/lua"; cp "$L"/lua/*.[ch] "$P/../lua/"; cp "$L"/lua/{lua,luaconf,lualib,lauxlib}.h "$P/include/"
  [ -f "$L/lua/lua.hpp" ] && cp "$L/lua/lua.hpp" "$P/include/"
  ( cd "$W/lua"; rm -f lua.c luac.c onelua.c ltests.c; for f in *.c; do emcc -O2 -fwasm-exceptions -sSUPPORT_LONGJMP=wasm -DLUA_COMPAT_5_3 -c "$f" & done; wait; emar rcs "$P/lib/liblua.a" ./*.o )
fi
mkdir -p "$W/mods" "$W/inc"; ( cd "$W/mods"
  emcc -O2 -fwasm-exceptions -sSUPPORT_LONGJMP=wasm -I"$P/include" -c "$L/lfs/src/lfs.c" "$L"/lpeg/lp*.c "$here/websocket.c"; emar rcs "$P/lib/liblfs.a" lfs.o; emar rcs "$P/lib/liblpeg.a" lp*.o )
# (CMake's FindLua cannot read the version macros of Lua 5.5.)
{ printf '#if 0\n#define LUA_VERSION_MAJOR "5"\n#define LUA_VERSION_MINOR "4"\n#define LUA_VERSION_RELEASE "0"\n#endif\n#include "%s/include/lua.h"\n' "$P"; } > "$W/inc/lua.h"
for h in luaconf.h lualib.h lauxlib.h; do ln -sfn "$P/include/$h" "$W/inc/$h"; done
rm -rf "$W/th"; mkdir "$W/th"; tar -C "$th" --exclude=.git --exclude=android -cf - . | tar -C "$W/th" -xf -
python3 "$here/patch.py" "$W/th"
mkdir -p "$W/fs"; cat > "$W/fs/FluidSynthConfig.cmake" <<C
add_library(FluidSynth::libfluidsynth INTERFACE IMPORTED)
set_target_properties(FluidSynth::libfluidsynth PROPERTIES INTERFACE_INCLUDE_DIRECTORIES "$here/stub")
C
F="-fwasm-exceptions -sSUPPORT_LONGJMP=wasm"
emcmake cmake -S "$W/th" -B "$W/game" -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_PREFIX_PATH="$P" -DCMAKE_FIND_ROOT_PATH_MODE_PACKAGE=BOTH -DCMAKE_FIND_ROOT_PATH_MODE_LIBRARY=BOTH -DCMAKE_FIND_ROOT_PATH_MODE_INCLUDE=BOTH -DFluidSynth_DIR="$W/fs" \
  $Z -DWITH_MOVIES=OFF -DWITH_UPDATE_CHECK=OFF -DWITH_MIDI_DEVICE=OFF -DLUA_INCLUDE_DIR="$W/inc" -DLUA_LIBRARY="$P/lib/liblua.a" -DLUA_MATH_LIBRARY="$P/lib/liblua.a" -DFREETYPE_LIBRARIES="$P/lib/libfreetype.a" -DFREETYPE_INCLUDE_DIRS="$P/include/freetype2" \
  -DCMAKE_C_FLAGS="$F" -DCMAKE_CXX_FLAGS="$F -DCORSIX_TH_LINK_LUA_MODULES" \
  -DCMAKE_EXE_LINKER_FLAGS="$F $W/mods/websocket.o $P/lib/liblfs.a $P/lib/liblpeg.a -sALLOW_MEMORY_GROWTH -sINITIAL_MEMORY=134217728 -sSTACK_SIZE=8388608 -sFORCE_FILESYSTEM -sEXPORTED_RUNTIME_METHODS=FS,callMain,ENV,ccall,HEAPU8 -sINVOKE_RUN=0 -sMODULARIZE -sEXPORT_NAME=createGame -sEXPORTED_FUNCTIONS=_main,_thadmin_lua,_malloc,_free -sEXIT_RUNTIME=0 -sMIN_WEBGL_VERSION=2 -sMAX_WEBGL_VERSION=2 -lidbfs.js" > "$W/game.log" 2>&1 || { tail -40 "$W/game.log"; exit 1; }
cmake --build "$W/game" $J 2>&1 | tail -${TAIL:-40}
D="$here/dist"; mkdir -p "$D"; T="$W/tar"; mkdir -p "$T/lua"
[ -s "$W/game/CorsixTH/corsix-th.wasm" ]
cp -r "$W"/th/CorsixTH/{CorsixTH.lua,Lua,Bitmap,Levels,Campaigns,Sounds} "$T/"; [ ! -d "$W/th/CorsixTH/Graphics" ] || cp -r "$W/th/CorsixTH/Graphics" "$T/"
cp "$here"/{start,socket}.lua "$L/lpeg/re.lua" "$T/"
# The fonts of the release, for the languages the original ones cannot write (optional).
[ -z "${FONTS:-}" ] || cp "$FONTS"/*.{ttf,otf,ttc} "$T/" 2>/dev/null || true
# (The browser has no synthesizer for the music.)
rm -rf "$T/Sounds/Music"
tar -C "$T" --owner=0 --group=0 --sort=name -cf - . | gzip -9n > "$D/game.tar.gz"
for f in js wasm; do gzip -9n -c "$W/game/CorsixTH/corsix-th.$f" > "$D/corsix-th.$f.gz"; done
( cd "$th/mp_server" && python3 -B -c 'from corsixth_mp.builds import lua_checksum; print(lua_checksum("../CorsixTH/Lua"))' ) > "$D/build.txt"
cp "$here/shell.html" "$D/index.html"; cp "$here/boot.js" "$D/"; ls -la "$D"
