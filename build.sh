#!/bin/bash
# Build the package of THAdmin from source.
#
#   ./build.sh
#
# The package is not signed. Use tools/release.sh to make a signed release.
# The browser client in client/dist is compiled with client/build.sh (see client/README.md).
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")"
[ "${1:-}" != --help ] || { sed -n '2,7p' "$0"; exit 0; }
version=$(<VERSION)
name="THAdmin-$version"
for f in index.html boot.js build.txt corsix-th.js.gz corsix-th.wasm.gz game.tar.gz; do
    [ -f "client/dist/$f" ] || { echo "client/dist/$f is missing, build the browser client first" >&2; exit 1; }
done
bash -n install
bash -n openth/install.sh
( cd src && go vet . && go test . )
rm -rf ./dist/stage
stage="dist/stage/$name"
mkdir -p "$stage"/{bin,web}
( cd src && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v2 go build -trimpath -ldflags "-s -w -X main.version=$version" -o "../$stage/bin/thadmin" . )
cp -r src/web/static/. "$stage/web/"
cp -r client/dist "$stage/web/game"
cp -r deploy openth install README.md CHANGELOG.md LICENSE.md THIRD-PARTY.md LICENSES VERSION "$stage/"
find "$stage" -type d -exec chmod 755 {} +
find "$stage" -type f -exec chmod 644 {} +
chmod 755 "$stage/install" "$stage/openth/install.sh" "$stage/bin/thadmin"
( cd "$stage" && find . -type f ! -name SHA256SUMS -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS && chmod 644 SHA256SUMS )
if [ -n "${THADMIN_RELEASE_KEY:-}" ]; then
    openssl pkeyutl -sign -rawin -inkey "$THADMIN_RELEASE_KEY" -in "$stage/SHA256SUMS" -out "$stage/SHA256SUMS.sig"
fi
tar -C dist/stage --owner=0 --group=0 --sort=name -czf "dist/$name.tar.gz" "$name"
( cd dist && sha256sum "$name.tar.gz" )
