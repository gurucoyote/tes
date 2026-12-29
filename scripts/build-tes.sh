#!/bin/sh
# Build tes as a 32-bit Windows binary.
#
# 32 bit is not a preference: the 64-bit build is blocked by the endpoint
# protection on this machine (README). The manifest is embedded as a resource
# because the gui command needs Common Controls 6 - a manifest file next to the
# exe is not enough, walk fails with "TTM_ADDTOOL failed" without it.
#
# Usage: ./scripts/build-tes.sh [--debug]
#   --debug keeps symbols and line numbers for stack traces.
set -e
cd "$(dirname "$0")/.."

if [ ! -f scripts/tes.exe.manifest ]; then
	echo "build-tes: scripts/tes.exe.manifest missing" >&2
	exit 1
fi

if command -v rsrc >/dev/null 2>&1; then
	rsrc -manifest scripts/tes.exe.manifest -arch 386 -o rsrc_windows_386.syso
elif [ -x "$HOME/go/bin/rsrc" ]; then
	"$HOME/go/bin/rsrc" -manifest scripts/tes.exe.manifest -arch 386 -o rsrc_windows_386.syso
else
	echo "build-tes: rsrc not found (go install github.com/akavel/rsrc@latest)" >&2
	exit 1
fi

VERSION=$(cat VERSION 2>/dev/null | tr -d '[:space:]')
[ -n "$VERSION" ] || VERSION=dev

LDFLAGS="-X main.buildVersion=$VERSION"
case "$1" in
--debug) ;;
"") LDFLAGS="$LDFLAGS -s -w" ;;
*)
	echo "build-tes: unknown argument $1 (only --debug)" >&2
	exit 2
	;;
esac

GOOS=windows GOARCH=386 CGO_ENABLED=0 go build -ldflags "$LDFLAGS" -o tes32.exe .
ls -l tes32.exe | awk '{printf "tes32.exe  %d bytes  version %s\n", $5, "'"$VERSION"'"}'
