# Changes

## 1.0.2 (2026-12-30)

* The sign-in page shows a hospital instead of the railway map of OpenTTDAdmin.

## 1.0.1 (2026-12-30)

* THAdmin has its home at https://github.com/falco81/THAdmin and looks for updates there.
* New release key. Upgrade to this version once by hand with `./install --upgrade`, later versions can be installed
  from the page Updates.
* Security: the progress of an update and the copy for returning to the previous version are written so that the
  user of the web service cannot misuse them to get the rights of root.

## 1.0.0 (2026-12-30)

* First version: the web administration of OpenTTDAdmin 1.24.0, rebuilt for OpenTH, the multiplayer version of
  Theme Hospital.
* Live game: the real game runs in the browser, compiled to WebAssembly. Watch it or play for a hospital that no
  player has. Your computer does the work, the server only passes the data on.
* Map with the original graphics, drawn by the browser: people, rooms, land, and a menu for every tile.
* Editing of the running game for everybody at once: money, loan, reputation, staff, patients, machines, objects,
  land, diseases, date, speed and all cheats of the game.
* Several games at once: rooms can be made, ended, shown, and their bots added or removed.
* Saved games of a running room, autosaves, upload, download and loading.
* Backups of everything: THAdmin, the OpenTH server with its program, the data of Theme Hospital, saved games, bans
  and every running game, encrypted, to a folder, SFTP, SCP, FTP, FTPS or a Windows share, with verification and
  restore.
* Players and their history, roles, bans, chat, messages and faxes, server rules, votes, contests, settings,
  performance, console, records, administrators, signed updates.
