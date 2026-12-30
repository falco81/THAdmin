# OpenTH server on AlmaLinux 9

## Installation

    tar xzf openth-almalinux9.tar.gz && cd openth-almalinux9
    sudo bash install.sh --data /path/to/ThemeHospital --motd "Welcome"

`--data` is the folder of the full game, with DATA, QDATA and LEVELS in it. Other options: `bash install.sh --help`.

## Everyday commands

    systemctl stop openth        # saves the running games and stops
    systemctl start openth       # starts and restores the games
    systemctl status openth
    journalctl -u openth -f
    curl http://127.0.0.1:47800/health

Test it before you rely on it: start a game, run `systemctl restart openth`, look for
`saved at step` and `restored at step` in the log, then join again. Repeat with `reboot`.

## How saving works

- Games that have started are saved. Rooms still waiting to start are lost.
- A stop disconnects the players. After the start they join the same room again, with the same name and password.
- The game is held until the first person is back. Bots play for the others until they rejoin and take their places back.
- A restored game waits 7 days (`OPENTH_RESTORE_WAIT` in local.env).
- When everybody leaves a game, the server ends it. If it was ever saved, its last save is kept for 30 days
  in `/opt/OpenTH/var/rooms/ended`. To go back to it:

      systemctl stop openth
      cd /opt/OpenTH/var/rooms && mv ended/20261230-104201-Name-abc.json Name-abc.json
      systemctl start openth

- A server crash, `kill -9` or a power failure saves nothing; the state of the last stop applies.

## Where things are

    /opt/OpenTH/app/current        server and game (previous = the version before)
    /opt/OpenTH/thdata             Theme Hospital data
    /opt/OpenTH/var/rooms          saved games
    /opt/OpenTH/var/referee-work   logs of each game
    /opt/OpenTH/local.env          your own settings (restart after a change)
    /etc/systemd/system/openth.service

Only the Ubuntu 24.04 image is in Podman's storage (/var/lib/containers).

## Updating

    sudo bash install.sh --release mp-stable-XXXXXXXX

If `thadmin.patch` does not fit the new release, the script stops before changing the installed server.
After an update a saved game is loaded in the new version; before a big change it is safer to finish the game first.
