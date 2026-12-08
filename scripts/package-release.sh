#!/bin/sh
# Package the one download of a release: build tes32.exe for windows/386, check
# what was built, wrap it with LICENSE, README.md and NOTICE as a zip, and
# write the checksum.
#
#	./scripts/package-release.sh VERSION TARGET [OUTDIR]
#
#	VERSION  the tag, v0.0.10; must equal the content of ./VERSION
#	TARGET   windows/386 - the only target tes is built for
#	OUTDIR   where the archive and SHA256SUMS land, default dist
#
# There is only one cut on purpose: 32-bit is not a fallback, some windows are
# only readable from a 32-bit process (README, "What it cannot do").
#
# The archive is named tes-<tag>-windows-386.zip and holds a directory of the
# same name with tes32.exe inside, so the binary keeps the name every command
# line in the documentation uses.
#
# The script exists so that a local run and the release workflow take the same
# steps; the workflow must not own a second copy of this logic.
set -eu

if [ $# -lt 2 ]; then
	sed -n '2,10p' "$0" | sed 's/^# \{0,1\}//' >&2
	exit 2
fi

VERSION=$1
TARGET=$2
OUTDIR=${3:-dist}

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

case "$TARGET" in
windows/386) export GOOS=windows GOARCH=386 ;;
*) echo "package-release: unsupported target $TARGET (only windows/386)" >&2; exit 2 ;;
esac

# One number, two places: the tag and VERSION. A release whose binary reports a
# different number than its tag is worse than no release.
want=$(tr -d '[:space:]' <VERSION)
got=${VERSION#v}
[ "$want" = "$got" ] || {
	echo "package-release: VERSION says '$want', tag says '$got'" >&2
	exit 1
}

NAME="tes-${VERSION}-windows-386"
BIN=tes32.exe
LD="-s -w -X main.buildVersion=${got}"

CGO_ENABLED=0 go build -trimpath -ldflags "$LD" -o "$BIN" .

# What was built, checked rather than assumed.
info=$(go version -m "$BIN")
echo "$info" | grep -q 'path	github.com/gurucoyote/tes' || {
	echo "package-release: $BIN is not the tes module" >&2
	exit 1
}
# go version -m names the module and the target, but not the ldflags; the
# stamped number is checked in the string table. On WSL the binary is also
# asked directly below, which is the stronger proof.
echo "$info" | grep -Eq "build[[:space:]]+GOOS=windows\$" && \
	echo "$info" | grep -Eq "build[[:space:]]+GOARCH=386\$" || {
	echo "package-release: $BIN was not built for windows/386" >&2
	exit 1
}
if command -v strings >/dev/null 2>&1; then
	strings -a "$BIN" | grep -qx "$got"
else
	grep -aq "$got" "$BIN"
fi || {
	echo "package-release: $BIN does not carry the number $got" >&2
	exit 1
}
# On WSL the PE32 can answer for itself; on a plain Linux runner it cannot, and
# go version -m above is the proof instead.
if ./"$BIN" version >/tmp/tes-release-version 2>/dev/null; then
	reported=$(cat /tmp/tes-release-version)
	[ "$reported" = "tes $got" ] || {
		echo "package-release: $BIN reports '$reported', want 'tes $got'" >&2
		exit 1
	}
	rm -f /tmp/tes-release-version
	./"$BIN" --help >/dev/null
fi

DIR="$OUTDIR/$NAME"
rm -rf "$DIR"
mkdir -p "$DIR"
cp "$BIN" "$DIR/"
cp LICENSE README.md NOTICE "$DIR/"

command -v zip >/dev/null 2>&1 || {
	echo "package-release: zip missing, cannot build the Windows archive" >&2
	exit 1
}
rm -f "$OUTDIR/$NAME.zip"
(cd "$OUTDIR" && zip -q -r "$NAME.zip" "$NAME")

if command -v sha256sum >/dev/null 2>&1; then
	(cd "$OUTDIR" && sha256sum "$NAME.zip" >>SHA256SUMS)
fi

echo "packaged: $OUTDIR/$NAME.zip"
