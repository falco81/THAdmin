#!/usr/bin/env bash
# Install or update the OpenTH server on AlmaLinux 9 in /opt/OpenTH.
#
#   sudo bash install.sh --data /path/to/ThemeHospital [options]   first installation
#   sudo bash install.sh --release mp-stable-XXXXXXXX              update
#
#   --release TAG     a release from github.com/openth-org/openth/releases
#   --data DIR        Theme Hospital folder (with DATA, QDATA, LEVELS); first time only
#   --port N          TCP port (default 47800)
#   --motd TEXT       welcome text
#   --name NAME       server name
#   --package FILE    an already downloaded OpenTH-<sha>-linux-x86_64.tar.gz
#   --no-firewall     leave iptables alone
#
# An update keeps the port, welcome text and name. Everything is prepared first;
# the service is stopped (saving the running games) only just before the switch.
set -euo pipefail
umask 022

BASE=/opt/OpenTH
UNIT=/etc/systemd/system/openth.service
IMAGE=localhost/openth-runtime:24.04
REPO=https://github.com/openth-org/openth
HERE=$(cd "$(dirname "$0")" && pwd)
RELEASE=mp-stable-e10d761a
DATA="" PORT="" MOTD="-" NAME="" PACKAGE="" FIREWALL=1

while [[ $# -gt 0 ]]; do
  case "$1" in
    --release) RELEASE=$2; shift 2 ;;
    --data) DATA=$2; shift 2 ;;
    --port) PORT=$2; shift 2 ;;
    --motd) MOTD=$2; shift 2 ;;
    --name) NAME=$2; shift 2 ;;
    --package) PACKAGE=$2; shift 2 ;;
    --no-firewall) FIREWALL=0; shift ;;
    -h|--help) sed -n '2,/^set -euo/p' "$0" | sed '$d'; exit 0 ;;
    *) echo "Unknown option $1 (see --help)" >&2; exit 2 ;;
  esac
done
say() { printf '\n== %s\n' "$*"; }
die() { echo "ERROR: $*" >&2; exit 1; }

[[ $(id -u) -eq 0 ]] || die "run as root (sudo bash install.sh ...)"
[[ $(uname -m) == x86_64 ]] || die "the server needs x86_64 (this is $(uname -m))"
. /etc/os-release
[[ "${PLATFORM_ID:-}" == platform:el9 ]] || die "this script is for AlmaLinux 9 (this is ${PRETTY_NAME:-?})"
[[ "$RELEASE" =~ ^mp-(test|stable)-([0-9a-f]{7,40})$ ]] || die "--release must be mp-stable-<commit> or mp-test-<commit>"
SHA=${BASH_REMATCH[2]}

ENVFILE=$BASE/openth.env
setting() { { sed -n "s/^$1=//p" "$ENVFILE" 2>/dev/null || true; } | head -1; }
PORT=${PORT:-$(setting OPENTH_PORT)}; PORT=${PORT:-47800}
[[ "$PORT" =~ ^[1-9][0-9]{0,4}$ && "$PORT" -le 65535 ]] || die "invalid port $PORT"
if [[ "$MOTD" == "-" ]]; then
  MOTD="OpenTH server"
  if [[ -f "$ENVFILE" ]]; then MOTD=$(setting OPENTH_MOTD); fi
fi
NAME=${NAME:-$(setting OPENTH_SERVER_NAME)}; NAME=${NAME:-$(hostname)}
[[ "$MOTD$NAME" != *$'\n'* ]] || die "the welcome text and name must each be a single line"

if [[ -n "$DATA" ]]; then
  DATA=$(readlink -f "$DATA") || die "the --data folder does not exist"
  [[ "$DATA/" != "$BASE"/* ]] || die "--data must not be inside $BASE"
  for d in DATA QDATA LEVELS; do
    [[ -n $(find "$DATA" -maxdepth 1 -type d -iname "$d") ]] || die "$DATA has no $d folder (is it the full version of Theme Hospital?)"
  done
elif [[ ! -d "$BASE/thdata/themehos" ]]; then
  die "the first installation needs --data (your Theme Hospital folder)"
fi

say "AlmaLinux packages"
dnf install -y -q podman git-core curl tar gzip

say "Service account openth and folders in $BASE"
id openth >/dev/null 2>&1 || useradd --system --home-dir "$BASE/var" --no-create-home --shell /sbin/nologin openth
OUID=$(id -u openth) OGID=$(id -g openth)
mkdir -p "$BASE/app" "$BASE/thdata" "$BASE/packs"
install -d -o openth -g openth -m 0750 "$BASE/var" "$BASE/var/rooms" "$BASE/var/referee-work" "$BASE/var/learn" "$BASE/var/admin"

say "Ubuntu 24.04 runtime (image $IMAGE)"
podman build -q --pull=missing -t "$IMAGE" -f "$HERE/Containerfile" "$HERE"

say "Server and game $RELEASE"
NEW=$BASE/app/.new-$$
trap 'rm -rf "$NEW"' EXIT
rm -rf "$BASE"/app/.new-*
git -c advice.detachedHead=false clone -q --depth 1 --branch "$RELEASE" "$REPO.git" "$NEW" || die "could not download release $RELEASE"
git -C "$NEW" apply --check "$HERE/thadmin.patch" ||
  die "the patch for saved games and THAdmin does not fit release $RELEASE; the installed server was not changed"
git -C "$NEW" apply "$HERE/thadmin.patch"
sha256sum "$HERE/thadmin.patch" | cut -c1-16 > "$NEW/THADMIN_PATCH"   # (THAdmin checks what the server can do)
mkdir "$NEW/ref"
if [[ -n "$PACKAGE" ]]; then
  tar xzf "$PACKAGE" -C "$NEW/ref"
else
  curl -fsSL "$REPO/releases/download/$RELEASE/OpenTH-$SHA-linux-x86_64.tar.gz" | tar xz -C "$NEW/ref" ||
    die "could not download the Linux game package"
fi
[[ -x "$NEW/ref/OpenTH/openth" ]] || die "the package has no OpenTH/openth"
mv "$NEW/ref/OpenTH" "$NEW/ref/game"
ln -s game "$NEW/ref/CorsixTH"   # (referee.lua loads <source>/CorsixTH/CorsixTH.lua)
mkdir -p "$NEW/ref/scripts"
cp -r "$NEW/scripts/multiplayer" "$NEW/ref/scripts/multiplayer"
cp "$NEW/CorsixTH/Lua/languages/english.lua" "$NEW/ref/scripts/multiplayer/bot_chat_english.lua"
# (The server does not need the rest of the source.)
find "$NEW" -mindepth 1 -maxdepth 1 ! -name mp_server ! -name ref ! -name LICENSE.txt ! -name THADMIN_PATCH -exec rm -rf {} +

in_image() { podman run --rm --network none --security-opt label=disable -v "$NEW:/app/current:ro" "$@"; }
missing=$(in_image -e LD_LIBRARY_PATH=/app/current/ref/game/lib "$IMAGE" ldd /app/current/ref/game/openth | grep "not found" || true)
[[ -z "$missing" ]] || die "the game is missing libraries: $missing"
build=$(in_image -w /app/current/mp_server "$IMAGE" python3 -B -c \
  'from corsixth_mp.builds import lua_checksum; print(lua_checksum("/app/current/ref/CorsixTH/Lua"))')
[[ "$build" =~ ^[0-9a-f]{8}$ ]] || die "cannot determine the game build"

# The pack that lets players of another version update from the server (optional).
if [[ -z "$PACKAGE" ]]; then
  for ext in bin sig; do
    f=$BASE/packs/openth-pack-$build.$ext
    if curl -fsSL -o "$f.part" "$REPO/releases/download/$RELEASE/openth-pack-$build.$ext"; then
      mv "$f.part" "$f"
    else
      rm -f "$f.part"; echo "   (the release has no openth-pack-$build.$ext)"
    fi
  done
fi
chown -R root:root "$NEW" "$BASE/packs"; chmod -R go=rX "$NEW" "$BASE/packs"

if [[ -n "$DATA" ]]; then
  say "Copying the Theme Hospital data"
  rm -rf "$BASE/thdata/.new"
  cp -r "$DATA" "$BASE/thdata/.new"
  chown -R root:openth "$BASE/thdata/.new"; chmod -R u=rwX,g=rX,o= "$BASE/thdata/.new"
fi

if systemctl is-active --quiet openth.service; then
  say "Stopping the server (running games are saved)"
  systemctl stop openth.service
fi
say "Switching to $RELEASE"
if [[ -n "$DATA" ]]; then
  rm -rf "$BASE/thdata/themehos"; mv "$BASE/thdata/.new" "$BASE/thdata/themehos"
fi
rm -rf "$BASE/app/previous"
if [[ -d "$BASE/app/current" ]]; then mv "$BASE/app/current" "$BASE/app/previous"; fi
mv "$NEW" "$BASE/app/current"

cat > "$ENVFILE" <<ENV
# Written by install.sh; put your own settings into $BASE/local.env (it takes precedence).
OPENTH_PORT=$PORT
OPENTH_MOTD=$MOTD
OPENTH_SERVER_NAME=$NAME
OPENTH_RELEASE=$RELEASE
OPENTH_PACKS=/packs
OPENTH_REFEREE_BINARY=/app/current/ref/game/openth
OPENTH_REFEREE_SOURCE=/app/current/ref
OPENTH_REFEREE_DATA=/thdata/themehos
OPENTH_REFEREE_LUA_CPATH=/app/current/ref/game/lua/?.so
OPENTH_REFEREE_LUA_PATH=/app/current/ref/game/lua/?.lua;/app/current/ref/game/lua/?/init.lua
OPENTH_REFEREE_WORKDIR=/var/lib/openth/referee-work
OPENTH_LEARN_DIR=/var/lib/openth/learn
OPENTH_ROOMS_DIR=/var/lib/openth/rooms
OPENTH_ADMIN_DIR=/var/lib/openth/admin
OPENTH_ADMIN_SOCKET=/var/lib/openth/admin/admin.sock
LD_LIBRARY_PATH=/app/current/ref/game/lib
HOME=/tmp
PYTHONUNBUFFERED=1
PYTHONDONTWRITEBYTECODE=1
ENV
if [[ ! -e "$BASE/local.env" ]]; then
  cat > "$BASE/local.env" <<'ENV'
# Your own server settings (the installer never overwrites this file), e.g.:
# OPENTH_MAX_BOTS=12
# OPENTH_MAX_PER_ADDRESS=16
# Seconds a restored game waits for its players (default 7 days, 0 = forever):
# OPENTH_RESTORE_WAIT=604800
ENV
fi
# THAdmin runs as openth too: it backs this file up and puts it back.
chown root:openth "$BASE/local.env"; chmod 660 "$BASE/local.env"

# --cgroups=split + KillMode=mixed: only the server gets the stop signal, not the
# games (referees), which still have to send their state. Also on a reboot.
cat > "$UNIT" <<UNITFILE
[Unit]
Description=OpenTH multiplayer server
Wants=network-online.target
After=network-online.target
RequiresMountsFor=/var/lib/containers $BASE

[Service]
Type=notify
NotifyAccess=all
Delegate=yes
SyslogIdentifier=openth
ExecStart=/usr/bin/podman run --name openth --replace --rm -d \\
  --cgroups=split --sdnotify=conmon --log-driver=passthrough --network=host \\
  --user=$OUID:$OGID --read-only --tmpfs=/tmp --cap-drop=all --security-opt=no-new-privileges \\
  --env-file=$ENVFILE --env-file=$BASE/local.env \\
  -v $BASE/app:/app:ro,Z -v $BASE/packs:/packs:ro,Z -v $BASE/thdata:/thdata:ro,Z \\
  -v $BASE/var:/var/lib/openth:rw,Z \\
  -w /app/current/mp_server $IMAGE python3 -m corsixth_mp --host 0.0.0.0
ExecStop=/usr/bin/podman stop --ignore -t 100 openth
KillMode=mixed
TimeoutStartSec=300
TimeoutStopSec=130
Restart=on-failure
RestartSec=5
OOMPolicy=continue

[Install]
WantedBy=multi-user.target
UNITFILE
cat > /etc/systemd/system/openth-cleanup.service <<UNITFILE
[Unit]
Description=OpenTH: remove game logs older than 14 days

[Service]
Type=oneshot
User=openth
ExecStart=/usr/bin/find $BASE/var/referee-work -mindepth 1 -maxdepth 1 -type d -mtime +14 -exec rm -rf {} +
UNITFILE
cat > /etc/systemd/system/openth-cleanup.timer <<UNITFILE
[Unit]
Description=OpenTH: daily log cleanup

[Timer]
OnCalendar=*-*-* 05:00:00
Persistent=true

[Install]
WantedBy=timers.target
UNITFILE

# --- firewall (iptables) ----------------------------------------------------
RULE=(-p tcp -m tcp --dport "$PORT" -j ACCEPT)
SAVED=/etc/sysconfig/iptables
if (( FIREWALL )); then
  say "Firewall: TCP $PORT"
  if systemctl is-active --quiet firewalld.service; then
    echo "   firewalld is running, so iptables was left alone. Open the port yourself: firewall-cmd --permanent --add-port=$PORT/tcp && firewall-cmd --reload"
  elif ! command -v iptables >/dev/null; then
    echo "   There is no iptables command; open port $PORT/tcp yourself."
  else
    if iptables -C INPUT "${RULE[@]}" 2>/dev/null; then
      echo "   The rule is already active."
    else
      iptables -I INPUT 1 "${RULE[@]}"; echo "   Added: iptables -I INPUT 1 ${RULE[*]}"
    fi
    if [[ ! -f "$SAVED" ]]; then
      echo "   WARNING: $SAVED does not exist, so the rule is lost on reboot. Add it wherever you load your rules from."
    elif grep -qxF -- "-A INPUT ${RULE[*]}" "$SAVED"; then
      echo "   Already in $SAVED."
    else
      # Only one extra line before the first INPUT rule; no iptables-save, which
      # would also make temporary rules permanent (fail2ban and the like).
      tmp=$(mktemp)
      awk -v rule="-A INPUT ${RULE[*]}" '
        /^\*/ {f = ($0 == "*filter")}
        f && !d && (/^-A INPUT/ || /^COMMIT/) {print rule; d = 1}
        {print}' "$SAVED" > "$tmp"
      if grep -qxF -- "-A INPUT ${RULE[*]}" "$tmp" && iptables-restore --test < "$tmp"; then
        cp -p "$SAVED" "$SAVED.before-openth"
        cat "$tmp" > "$SAVED"
        echo "   Written to $SAVED (backup: $SAVED.before-openth)."
      else
        echo "   WARNING: could not edit $SAVED; add this line to it: -A INPUT ${RULE[*]}"
      fi
      rm -f "$tmp"
      systemctl is-enabled --quiet iptables.service 2>/dev/null ||
        echo "   WARNING: the iptables service is not enabled, so $SAVED may not be loaded at boot."
    fi
  fi
fi

say "Starting the service"
systemctl daemon-reload
systemctl enable --quiet openth.service openth-cleanup.timer
systemctl start openth-cleanup.timer
systemctl start openth.service || die "the service did not start: journalctl -u openth -n 50 (the previous version is in $BASE/app/previous)"
health=""
for _ in $(seq 30); do
  health=$(curl -fsS --noproxy 127.0.0.1 "http://127.0.0.1:$PORT/health" 2>/dev/null) && break
  sleep 1
done
[[ "$health" == OK* ]] || die "the server does not answer: journalctl -u openth -n 50"
say "Done: $RELEASE is running on port $PORT"
echo "   $health"
