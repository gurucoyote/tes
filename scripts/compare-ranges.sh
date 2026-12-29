#!/bin/sh
# compare-ranges.sh RANGE1 RANGE2
#
# Compares two ranges of the same open workbook: text, number format, fill
# colour, font colour and bold. Meant for the question "is the copy of a row
# really identical" - original against the pasted row.

set -eu

FIRST="${1:?first range missing, for example A1:H1}"
SECOND="${2:?second range missing, for example A1374:H1374}"
tes="$(dirname "$0")/../tes32.exe"

A=$(mktemp)
B=$(mktemp)
NA=$(mktemp)
NB=$(mktemp)
trap 'rm -f "$A" "$B" "$NA" "$NB"' EXIT

"$tes" excel --range "$FIRST" --json > "$A"
"$tes" excel --range "$SECOND" --json > "$B"

norm() {
	jq -r '.cells[] | [(.address | gsub("[0-9]";"")), .text, .numberFormat, .fill, .fontColor, (if .bold then "bold" else "" end)] | @tsv' |
		sed 's/#//g; s/\tnone\t/\t\t/; s/\tStandard\t/\t\t/; s/\tautomatic\t/\t\t/; s/\tautomatic$//' |
		sort
}

norm < "$A" > "$NA"
norm < "$B" > "$NB"
# The pipe above hides a failing jq, and two empty lists are equal.
[ -s "$NA" ] && [ -s "$NB" ] || {
	echo "compare-ranges: no cells read, nothing compared (is jq installed?)" >&2
	exit 1
}

echo "first:  $FIRST"
echo "second: $SECOND"
echo

if diff -q "$NA" "$NB" > /dev/null; then
	echo "equal: text, number format, fill colour, font colour and bold agree."
	exit 0
fi

awk -F'\t' '
	NR==FNR { first[$1]=$0; next }
	{ second[$1]=$0 }
	END {
		for (k in first) {
			if (!(k in second)) { printf "  %-3s only in first\n", k; continue }
			if (first[k] != second[k]) {
				split(first[k], a, "\t"); split(second[k], b, "\t")
				printf "  %-3s first:  %-28s %-10s fill %-8s font %-8s %s\n", k, "\""a[2]"\"", a[3], a[4], a[5], a[6]
				printf "  %-4s second: %-28s %-10s fill %-8s font %-8s %s\n", k, "\""b[2]"\"", b[3], b[4], b[5], b[6]
			}
		}
		for (k in second) if (!(k in first)) printf "  %-3s only in second\n", k
	}' "$NA" "$NB" | sort
exit 2
