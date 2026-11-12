#!/bin/sh
# Regression test for chen-yoc: events used to crash with a corrupted stack
# when the once-a-second dialog polling ran while UIA callbacks arrived from
# COM threads. It left the sink file empty.
#
# The test opens a probe window, listens on it, closes the window while the
# listener runs, and then checks that the listener survived and wrote events.
#
# Usage: ./scripts/events-smoke.sh
set -e
cd "$(dirname "$0")/.."

TITLE="chen gui Beispiel"
SINK=$(mktemp)
LOG=$(mktemp)
FAIL=0

./chen32.exe gui scripts/gui-beispiel.js >/dev/null 2>&1 &
GUIPID=$!
sleep 4

if ! ./chen32.exe windows 2>/dev/null | grep -q "$TITLE"; then
	echo "FAIL: window did not appear"
	kill "$GUIPID" 2>/dev/null || true
	exit 1
fi

./chen32.exe events --filter "$TITLE" --sink "$SINK" 20 >"$LOG" 2>&1 &
EVPID=$!
sleep 3

# Closing the window produces structure and focus events.
./chen32.exe close "$TITLE" >/dev/null 2>&1 || true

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
