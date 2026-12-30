# Third-party parts

THAdmin itself is under the MIT License, see [LICENSE.md](LICENSE.md). It is derived from
[OpenTTDAdmin](https://github.com/falco81/OpenTTDAdmin) by the same author. The texts of the licenses are in
[LICENSES](LICENSES).

| Part | Where | License |
| --- | --- | --- |
| [OpenTH](https://github.com/openth-org/openth) mp-stable-e10d761a, based on CorsixTH, for the browser | `client/dist`, `web/game` in the package | MIT, `OpenTH.txt` |
| Additions to the OpenTH server | `openth/thadmin.patch` | MIT |
| Unpacking of the original files, after dernc by Simon Tatham | `src/rnc.go` | MIT, `dernc.txt` |
| SDL 3.4.18, SDL_mixer 3.2.4, zlib 1.3.1 | inside the browser client | zlib |
| FreeType 2.13.3 | inside the browser client | FreeType License |
| libpng 1.6.48 | inside the browser client | PNG Reference Library License |
| zstd 1.5.7 | inside the browser client | BSD-3-Clause |
| Lua 5.5.0, LPeg 1.1.0, LuaFileSystem 1.9.0 | inside the browser client | MIT |
| Fonts OpenTTD Sans, Serif, Mono and Small, [OpenTTD-TTF](https://github.com/zephyris/openttd-ttf) | `src/web/static/fonts` | GPL-2.0 |

Theme Hospital is a trademark and work of Electronic Arts. None of its files is part of THAdmin. The browser gets
them from the server of the game, and only after signing in.

Libraries of the web service, each with its license in `src/vendor`:

* filippo.io/edwards25519 (BSD-3-Clause)
* github.com/coder/websocket (ISC)
* github.com/go-sql-driver/mysql (MPL-2.0)
* golang.org/x/crypto and golang.org/x/sys (BSD-3-Clause)
* github.com/pkg/sftp (BSD-2-Clause) and github.com/kr/fs (BSD-3-Clause)
