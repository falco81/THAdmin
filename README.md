# THAdmin

Web administration of an [OpenTH](https://github.com/openth-org/openth) server, the multiplayer version of Theme
Hospital. In English and Czech, for AlmaLinux 9.

* **Live game** – the real game in your browser. Watch any hospital, or play for one that no player has. It is
  computed and drawn by your computer; the server only passes data on.
* **Map** – the whole town with the original graphics, people, rooms and land. A click on a tile shows what is there
  and what you can do with it.
* **Editing and cheats** – hospitals (figures, policies, switches), staff, patients, rooms, machines, objects, land,
  diseases, research, emergencies and disasters, goals of the level, date, speed and all cheats of the game. One thing,
  a selection or all hospitals at once. The game stops for less than a second and every player gets the change.
* **Roles and powers** – own roles with rights and powers in the game (unlimited money, tireless staff, machines that
  never break and others), which can take over the rights of another role. Every player can have exceptions.
* **Rooms** – several games at once, make or end them, choose the level, the number of hospitals and bots.
* **Players** – who is here and who was, their visits and chat, notes, roles, kicks and bans.
* **Messages** – by chat or fax, by hand or by themselves: welcomes, events, times, contests.
* **Server rules** – abandoned hospitals, rude words, votes, contests, a new game by itself, and more.
* **Saved games** – save, load, upload, download, autosaves.
* **Backups** – of everything, encrypted, to a folder, SFTP, SCP, FTP, FTPS or a Windows share; checked and restored
  with a click.
* Performance, settings, console, records of what administrators did, signed updates.

## Installation

You need AlmaLinux 9 (x86_64), access to the package repositories and to GitHub, and the files of the full version of
Theme Hospital.

    version=$(curl -fsSL https://raw.githubusercontent.com/falco81/THAdmin/main/VERSION)
    curl -fLO https://github.com/falco81/THAdmin/raw/main/release/THAdmin-$version.tar.gz
    tar xzf THAdmin-$version.tar.gz
    cd THAdmin-$version
    sudo ./install

The installer asks for the address, the first administrator and the firewall. It installs nginx and MariaDB, and
prepares the game server in `/opt/OpenTH`:

* If there is none, it is installed from your Theme Hospital folder.
* If there is one from `openth/install.sh`, it is upgraded once: THAdmin needs an addition to the server
  ([openth/thadmin.patch](openth/thadmin.patch)). Players keep their game, running games are saved and go on.

An OpenTH server that was installed in another way has to be replaced by this one.

Then open `https://your-server/`. The certificate is self-signed; put your own into `/etc/THAdmin/tls/server.crt` and
`server.key` and run `systemctl reload nginx`.

`./install --help` shows everything else.

## Updates

**From the web:** the page *Updates* checks for new versions on request or by a plan, shows them with their changes
and installs the one you choose. The game server and its players are not affected. If the new version does not start,
the previous one is restored with its database.

* The list of versions, the package and every file in it must be signed with the release key of the installed version.
  Otherwise nothing is installed.
* The address of the releases can be changed on the same page. It must be `https://` and is filled in with
  `https://raw.githubusercontent.com/falco81/THAdmin/main/release`.

**By hand, offline:** unpack a newer package and run

    sudo ./install --upgrade

It asks nothing and keeps the settings, database, certificate and administrators. The signature is **not** checked
here, so this also works when the release key has been replaced. Take packages only from a source you trust; you can
check one yourself with `src/release.pub`:

    openssl pkeyutl -verify -rawin -pubin -inkey release.pub -in THAdmin-VERSION.tar.gz -sigfile THAdmin-VERSION.tar.gz.sig

Version 1.0.0 has another release key and must be upgraded by hand once.

## Where things are

| Path | What |
| --- | --- |
| `/opt/THAdmin` | program and web files |
| `/etc/THAdmin` | configuration, certificate |
| `/var/lib/THAdmin` | state, the state before a restore |
| `/var/backups/THAdmin` | a place for backups on this server |
| `/opt/OpenTH` | the game server, see [openth/README.md](openth/README.md) |
| `/opt/OpenTH/var/admin` | saved games, bans, the socket of the administration |
| `/opt/OpenTH/var/rooms` | running games, written when the server stops |

    systemctl status thadmin openth
    journalctl -u thadmin -f
    /opt/THAdmin/bin/thadmin set-password NAME      # a new administrator or password

## Good to know

* **Players have no accounts.** OpenTH knows them only by the name they type. Roles, notes, access and bans by name
  therefore belong to a name, and anybody can type it. Give roles with commands or powers only when the
  room has a password. Bans by address are safer.
* **Changes of the game** need its referee, the copy of the game on the server. They work while it runs, also in a
  paused game, and stop the game for 0.2 to 1 second.
* **A removed player** is replaced by a bot, so that the game goes on.
* **Playing in the browser** needs WebAssembly and WebGL 2 or a fast processor. The first start downloads about 10 MB
  and the data of Theme Hospital (about 20 MB), later starts take them from the cache. There is no music and no video.
* **A new release of OpenTH** may have another build. Everything but the live game goes on working; the live game waits
  for a new THAdmin, or for your own [client](client/README.md). The page Updates shows the command for the upgrade.
* **Backups** hold the data of Theme Hospital and all passwords of the server. They are encrypted with your password;
  keep it somewhere else. A restore from the web puts back THAdmin, settings, saves and running games. The program of
  the game and the data of Theme Hospital are in the backup too, `RESTORE.md` next to it says how to use them on a new
  server.

## Security

THAdmin listens only on 127.0.0.1, nginx gives it to the network over HTTPS. It runs as the user `openth`, without any
rights of root; polkit lets it start, stop and restart `openth.service` and start its own signed updates. The console
command `lua` runs code in the running game, inside the container of the game server. Give accounts only to people you
trust with the server.

## Building

    ./build.sh                                                   # the package in dist/
    THADMIN_RELEASE_KEY=/path/release.key tools/release.sh       # a signed release in release/

Go 1.26 or newer is needed. The browser client is compiled separately, see [client/README.md](client/README.md).
Updates from the web are taken from `release/` in this repository and must be signed with the key that belongs to
`src/release.pub`. The private key never belongs into the repository; `tools/release.sh` refuses to work with one
that is inside and searches the package and the repository for it.

To replace the release key, make a new pair, put the public half into `src/release.pub`, delete the packages signed
with the old key from `release/` and release a new version. Every server then has to be upgraded by hand once.

    openssl genpkey -algorithm ed25519 -out /safe/place/release.key
    openssl pkey -in /safe/place/release.key -pubout -out src/release.pub

## License

[MIT](LICENSE.md). Parts of others are listed in [THIRD-PARTY.md](THIRD-PARTY.md). Theme Hospital is not included.
