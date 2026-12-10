#!/bin/sh
# build-apk.sh - build the Alpine package (.apk) of salvanza from the source
# tree this script is in. Run it as root on Alpine 3.22 or newer, with the
# packages alpine-sdk, go, gtk+3.0-dev and webkit2gtk-4.1-dev installed (it
# does not install anything; packaging/build-linux-package.sh does, in an
# alpine container).
#
# Usage: packaging/alpine/build-apk.sh [output-dir]      (default dist/)
#
# Environment: PBS_VERSION as packaging/build-linux-package.sh sets it: 2.1.0,
# 2.1.0~rc.1 or 2.1.0~dev.<UTC time>.<short sha> (default: productVersion in
# gui/wails.json). apk has no ~, so the prerelease becomes _rc1 or _pre<time>,
# which sort before 2.1.0 as the ~ does (2.1.0_pre... < 2.1.0_rc1 < 2.1.0).
#
# The package is signed with a throwaway key made for this build (the project
# has no apk repository or key), so it installs with
#   apk add --allow-untrusted <file>
# The result is
# salvanza-<version>-r0-<x86_64|aarch64>.apk. The tree is copied first, so
# nothing in it changes.
set -eu

HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
OUT=${1:-$ROOT/dist}
mkdir -p "$OUT"
OUT=$(cd "$OUT" && pwd)
[ "$(id -u)" = 0 ] || { echo "build-apk.sh: run as root (it builds as a user it makes)" >&2; exit 1; }

BASE=$(sed -n 's/.*"productVersion"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$ROOT/gui/wails.json" | head -n1)
[ -n "$BASE" ] || { echo "build-apk.sh: no productVersion in gui/wails.json" >&2; exit 1; }
VERSION=${PBS_VERSION:-$BASE}
case "$VERSION" in
    "$BASE") APKVER=$BASE ;;
    "$BASE~rc."*) APKVER=${BASE}_rc${VERSION#"$BASE~rc."} ;;
    "$BASE~dev."*)
        t=${VERSION#"$BASE~dev."}
        t=${t%%.*}
        case "$t" in [0-9]*) : ;; *) t=0 ;; esac
        APKVER=${BASE}_pre$t
        ;;
    *) echo "build-apk.sh: unsupported version $VERSION (expected $BASE, $BASE~rc.N or $BASE~dev.<time>.<sha>)" >&2; exit 2 ;;
esac
echo "==> Alpine package, version $APKVER (from $VERSION)"

# A user to build as (abuild refuses root) and a key to sign with.
id builder >/dev/null 2>&1 || adduser -D builder
addgroup builder abuild >/dev/null 2>&1 || true
W=/home/builder/work
rm -rf "$W"
mkdir -p "$W/src" "$W/repo"
tar -C "$ROOT" --exclude=./.git --exclude=./dist --exclude=./gui/build/bin --exclude=node_modules \
    -cf - . | tar -C "$W/src" -xf -
chown -R builder: "$W"

cat >"$W/build.sh" <<'BUILD'
set -eu
cd "$HOME/work/src"
mkdir -p "$HOME/work/apk"
cp packaging/alpine/APKBUILD packaging/alpine/salvanza.post-install packaging/alpine/salvanza.pre-upgrade \
    packaging/alpine/salvanza.post-upgrade packaging/alpine/salvanza.pre-deinstall "$HOME/work/apk/"
sed -i "s/^pkgver=.*/pkgver=$APKVER/" "$HOME/work/apk/APKBUILD"
PBS_VERSION="$APKVER" sh packaging/stage-source.sh "$HOME/work/apk/"
cd "$HOME/work/apk"
abuild checksum
REPODEST="$HOME/work/repo" abuild -d
BUILD
# abuild signs the package and then indexes it, which apk only does for a key
# it trusts: the throwaway key is trusted for the build and dropped after.
su builder -c 'rm -rf "$HOME/.abuild" && abuild-keygen -a -n -q'
KEY=$(ls /home/builder/.abuild/*.rsa.pub)
cp "$KEY" /etc/apk/keys/
trap 'rm -f "/etc/apk/keys/$(basename "$KEY")"' EXIT
su builder -c "APKVER=$APKVER sh $W/build.sh"

# abuild names it salvanza-<ver>-r0.apk in <repo>/<arch>/; every architecture's
# file must have its own name in one release.
n=0
for p in "$W"/repo/*/*/salvanza-[0-9]*.apk; do
    [ -f "$p" ] || continue
    a=$(basename "$(dirname "$p")")
    cp "$p" "$OUT/$(basename "$p" .apk)-$a.apk"
    n=$((n + 1))
done
[ "$n" = 1 ] || { echo "build-apk.sh: expected one package, found $n" >&2; exit 1; }
echo "==> built: $(ls "$OUT"/salvanza-*.apk)"
