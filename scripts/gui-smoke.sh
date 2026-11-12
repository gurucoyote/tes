#!/bin/sh
# Smoke test for chen gui: build a window from a script and read it back with
# chen itself. This is the only honest test of the gui command - the point of
# the command is that the UIA tree of the window looks right, and chen is the
# tool that reads that tree.
#
# Usage: ./scripts/gui-smoke.sh [script.js]
set -e
cd "$(dirname "$0")/.."

SCRIPT=${1:-scripts/gui-beispiel.js}
TITLE="chen gui Beispiel"
LOG=$(mktemp)
FAIL=0

./chen32.exe gui "$SCRIPT" >"$LOG" 2>&1 &
GUIPID=$!
sleep 5

if ! ./chen32.exe windows 2>/dev/null | grep -q "$TITLE"; then
	echo "FAIL: window did not appear"
	kill "$GUIPID" 2>/dev/null || true
	cat "$LOG"
	exit 1
fi

TREE_OUT=$(./chen32.exe read "$TITLE" 8 20 2>&1)

check() {
	if printf '%s' "$TREE_OUT" | grep -q "$1"; then
		echo "  ok   $2"
	else
		echo "  FAIL $2"
		FAIL=1
	fi
}

echo "reading '$TITLE':"
check 'SysTreeView32' 'tree is a real SysTreeView32'
check 'SysListView32' 'table is a real SysListView32'
check 'SysHeader32' 'table has a header'
check 'msctls_statusbar32' 'status bar is real'
check 'Button' 'buttons are real'
check 'CheckBox' 'check box is real'
check 'ComboBox' 'combo box is real'

./chen32.exe close "$TITLE" >/dev/null 2>&1 || true
wait "$GUIPID" 2>/dev/null || true

SCRIPTERR=$(grep -c 'script error' "$LOG" || true)
if [ "$SCRIPTERR" != "0" ]; then
	echo "  FAIL $SCRIPTERR script errors in the log"
	cat "$LOG"
	FAIL=1
fi

if [ "$FAIL" = "0" ]; then
	echo "gui smoke: ok"
else
	echo "gui smoke: FAILED"
fi
rm -f "$LOG"
exit "$FAIL"
