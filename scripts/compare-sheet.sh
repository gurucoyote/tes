#!/bin/sh
# compare-sheet.sh RANGE [FILE]
#
# Two ways to the same truth: tes reads what is on screen right now (through
# the running Excel), ebenezer reads the saved file. Compared are raw value,
# number format, fill colour, font colour and bold. If they differ, the file is
# either not saved yet or somebody wrote to it from outside.
#
# Requires: Excel is open, ebenezer lives at ~/ebenezer.

set -eu

RANGE="${1:?give a range, for example A1:D4}"
tes="$(dirname "$0")/../tes32.exe"
EBENEZER="${EBENEZER:-$HOME/ebenezer/ebenezer}"

SCREEN=$(mktemp)
FILE=$(mktemp)
LEFT=$(mktemp)
RIGHT=$(mktemp)
trap 'rm -f "$SCREEN" "$FILE" "$LEFT" "$RIGHT"' EXIT

"$tes" excel --range "$RANGE" --json > "$SCREEN"

FILEPATH="${2:-}"
if [ -z "$FILEPATH" ]; then
	WIN=$(jq -r '.path' "$SCREEN")
	# tes reports a Windows path. A workbook opened from WSL comes as
	# \\wsl.localhost\<distro>\<rest>, and inside WSL that path is /<rest>.
	FILEPATH=$(printf '%s\n' "$WIN" |
		sed 's|^[\\/]*wsl\.localhost[/\\][^/\\]*|/|; s|^[\\/]*wsl\$[/\\][^/\\]*|/|; s|^[Cc]:|/mnt/c|; s|\\\\|/|g; s|\\|/|g; s|^//*|/|')
fi
if [ ! -f "$FILEPATH" ]; then
	echo "file not found: $FILEPATH" >&2
	exit 1
fi

ADDRESSES=$(jq -r '[.cells[].address] | map("\"" + . + "\"") | join(",")' "$SCREEN")
MACRO="var a=[$ADDRESSES], out=[]; for (var i=0;i<a.length;i++){ var s=cellStyle(a[i]); out.push([a[i], String(cellValue(a[i])), (s.numberFormat||''), (s.fillColor||''), (s.fontColor||''), (s.bold?'bold':'')].join('\t')); } log('@@'+out.join('\n'));"

"$EBENEZER" --workbook "$FILEPATH" -q macro --json "$MACRO" 2>/dev/null | sed -n '/^{/,$p' > "$FILE" || {
	echo "ebenezer could not read the file: $FILEPATH" >&2
	exit 1
}

# Screen side: drop the display text and use the raw value; colours without
# the hash, empty fill, "Standard" and "automatic" as empty fields - that is
# how ebenezer sees them too.
jq -r '.cells[] | [.address, .value, .numberFormat, .fill, .fontColor, (if .bold then "bold" else "" end)] | @tsv' "$SCREEN" |
	sed 's/#//g; s/\tnone\t/\t\t/; s/\tStandard\t/\t\t/; s/\tautomatic/\t/g; s/\t000000\t/\t\t/; s/(not set)//g' | sort > "$LEFT"

# ebenezer calls the text format "builtin:49", tes shows "@".
jq -r '.log[0] | sub("^@@";"") | split("\n")[]' "$FILE" | sed 's/builtin:49/@/g' | sort > "$RIGHT"
# The pipe above hides a failing ebenezer; its empty answer is no difference.
[ -s "$LEFT" ] && [ -s "$RIGHT" ] || {
	echo "compare-sheet: no cells read from $FILEPATH, nothing compared" >&2
	exit 1
}

COUNT=$(wc -l < "$LEFT" | tr -d ' ')
echo "range $RANGE, $COUNT cells"
echo "screen: $(jq -r '.workbook + "  (saved=" + (.saved|tostring) + ")"' "$SCREEN")"
echo "file:   $FILEPATH"
echo

if diff -q "$LEFT" "$RIGHT" > /dev/null; then
	echo "display and file agree, formats included."
	exit 0
fi

echo "differences (screen against file):"
awk -F'\t' '
	NR==FNR { screen[$1]=$0; order[$1]=1; next }
	{ file[$1]=$0; order[$1]=1 }
	END {
		for (k in order) {
			if (!(k in screen)) { printf "  %-6s only in the file\n", k; continue }
			if (!(k in file)) { printf "  %-6s only on screen\n", k; continue }
			if (screen[k] != file[k]) {
				split(screen[k], a, "\t"); split(file[k], b, "\t")
				printf "  %-6s screen: %-22s format %-8s fill %-8s font %-8s %s\n", k, "\""a[2]"\"", a[3], a[4], a[5], a[6]
				printf "  %-6s file:   %-22s format %-8s fill %-8s font %-8s %s\n", k, "\""b[2]"\"", b[3], b[4], b[5], b[6]
			}
		}
	}' "$LEFT" "$RIGHT" | sort
exit 2
