# Changes

## 1.1.0 (2026-12-30)

This version changes the game server too. While it is installed, running games are saved, players are disconnected for a
while and go on where they were.

* Roles: powers in the game. The hospital in which a player sits has unlimited money, no debts, a high reputation,
  tireless staff, healthy patients, machines that never break, no epidemics or everything researched. They work in every
  room, switch on and off by themselves, and hospitals with them do not take part in the contest.
* Roles: a role can take over the rights and powers of another one. Every right is inherited, on or off.
* Players: powers of a single player, which have priority over the role.
* Roles: the description of the standard roles was missing and their dialog was empty.
* Roles: tags did nothing, because OpenTH cannot change names. The game server now puts them in front of names in the chat.
* Rules: who uses a name that looks like the team is warned and has a minute to join with another one.
* Editor: policies, switches, interest and all counters of a hospital; names, transfers and moving of staff; needs, disease
  and transfers of patients; queues, destruction and ruins of rooms; wear of machines; research; prices and drugs of all
  diseases; emergencies with details, epidemics, rats and smear campaigns; objects can be moved and turned on the map.
* Editor: a new page of the whole game with its goals, the inflow of patients and switches for everybody.
* Editor: many things can be changed at once, for one hospital, for all of them or for what the search has found.
* Editor: a broken boiler could not be repaired by a handyman when it was broken by an administrator.
* Texts that were missing: options of the rules, reasons of disconnections, deleting of the chat and of the history.
* Messages: pictures of vehicles, which the game does not have, are gone from the editor.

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
