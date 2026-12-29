#!/bin/sh
# Smoke test for tes gui: build a window from a script and read it back with
# tes itself. This is the only honest test of the gui command - the point of
# the command is that the UIA tree of the window looks right, and tes is the
# tool that reads that tree.
#
# It runs on a desktop of its own (--desktop), so no window appears and nobody
# who works at this machine loses the focus.
#
# Usage: ./scripts/gui-smoke.sh [script.js]
set -e
cd "$(dirname "$0")/.."

SCRIPT=${1:-scripts/gui-beispiel.js}
TITLE="tes gui Beispiel"
LOG=$(mktemp)
FAIL=0
# The time limit ends a window that did not close.
tes() { timeout -k 5 60 ./tes32.exe --desktop tes-smoke "$@"; }

tes gui "$SCRIPT" >"$LOG" 2>&1 &
GUIPID=$!
sleep 5

if ! tes windows 2>/dev/null | grep -q "$TITLE"; then
	echo "FAIL: window did not appear"
	kill "$GUIPID" 2>/dev/null || true
	cat "$LOG"
	exit 1
fi

TREE_OUT=$(tes read "$TITLE" 8 20 2>&1)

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

tes close "$TITLE" >/dev/null 2>&1 || true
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
