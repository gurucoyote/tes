#!/bin/sh
# Regression test for tes-yoc: events used to crash with a corrupted stack
# when the once-a-second dialog polling ran while UIA callbacks arrived from
# COM threads. It left the sink file empty.
#
# The test opens a probe window, listens on it, closes the window while the
# listener runs, and then checks that the listener survived and wrote events.
# All of it runs on a desktop of its own (--desktop), so no window appears.
#
# Usage: ./scripts/events-smoke.sh
set -e
cd "$(dirname "$0")/.."

TITLE="tes gui Beispiel"
SINK=$(mktemp)
LOG=$(mktemp)
FAIL=0
# The time limit ends a window that did not close.
tes() { timeout -k 5 60 ./tes32.exe --desktop tes-smoke "$@"; }

tes gui scripts/gui-beispiel.js >/dev/null 2>&1 &
GUIPID=$!
sleep 4

if ! tes windows 2>/dev/null | grep -q "$TITLE"; then
	echo "FAIL: window did not appear"
	kill "$GUIPID" 2>/dev/null || true
	exit 1
fi

# --pick, because focus events are the only ones the whole desktop sends, and
# there are none on a desktop nobody looks at.
tes events --pick "$TITLE" --sink "$SINK" 10 >"$LOG" 2>&1 &
EVPID=$!
sleep 3

# The check box produces a property event, closing the window structure events.
tes toggle "Schreibgeschützt" --in "$TITLE" >/dev/null 2>&1 || true
tes close "$TITLE" >/dev/null 2>&1 || true

wait "$EVPID" 2>/dev/null || true
wait "$GUIPID" 2>/dev/null || true

if grep -q "fatal error" "$LOG"; then
	echo "FAIL: events crashed"
	head -20 "$LOG"
	FAIL=1
else
	echo "  ok   events survived the listener run"
fi

LINES=$(wc -l <"$SINK" | tr -d ' ')
if [ "$LINES" -gt 0 ]; then
	echo "  ok   $LINES events written"
else
	echo "  FAIL no events written"
	FAIL=1
fi

if [ "$FAIL" = "0" ]; then
	echo "events smoke: ok"
else
	echo "events smoke: FAILED"
fi
rm -f "$SINK" "$LOG"
exit "$FAIL"
