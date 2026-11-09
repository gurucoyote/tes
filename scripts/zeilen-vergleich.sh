#!/bin/sh
# zeilen-vergleich.sh BEREICH1 BEREICH2
#
# Vergleicht zwei Bereiche derselben offenen Mappe: Text, Zahlenformat,
# Fuellfarbe, Schriftfarbe und fett. Gedacht fuer die Frage "ist die Kopie
# einer Zeile wirklich gleich" - also Original gegen eingefuegte Zeile.

set -eu

EINS="${1:?erster Bereich fehlt, zum Beispiel A1:H1}"
ZWEI="${2:?zweiter Bereich fehlt, zum Beispiel A1374:H1374}"
CHEN="$(dirname "$0")/../chen32.exe"

A=$(mktemp)
B=$(mktemp)
NA=$(mktemp)
NB=$(mktemp)
trap 'rm -f "$A" "$B" "$NA" "$NB"' EXIT

"$CHEN" --excel --range "$EINS" --json > "$A"
"$CHEN" --excel --range "$ZWEI" --json > "$B"

norm() {
	jq -r '.zellen[] | [(.adresse | gsub("[0-9]";"")), .text, .zahlenformat, .fuellung, .schriftfarbe, (if .fett then "fett" else "" end)] | @tsv' |
		sed 's/#//g; s/\tkeine\t/\t\t/; s/\tStandard\t/\t\t/; s/\tautomatisch\t/\t\t/; s/\tautomatisch$//' |
		sort
}

norm < "$A" > "$NA"
norm < "$B" > "$NB"

echo "Original: $EINS"
echo "Kopie:    $ZWEI"
echo

if diff -q "$NA" "$NB" > /dev/null; then
	echo "Gleich: Text, Zahlenformat, Fuellfarbe, Schriftfarbe und fett stimmen ueberein."
	exit 0
fi

awk -F'\t' '
	NR==FNR { eins[$1]=$0; next }
	{ zwei[$1]=$0 }
	END {
		for (k in eins) {
			if (!(k in zwei)) { printf "  %-3s nur im Original\n", k; continue }
			if (eins[k] != zwei[k]) {
				split(eins[k], a, "\t"); split(zwei[k], b, "\t")
				printf "  %-3s Original: %-28s %-10s Fuellung %-8s Schrift %-8s %s\n", k, "\""a[2]"\"", a[3], a[4], a[5], a[6]
				printf "  %-4s Kopie:    %-28s %-10s Fuellung %-8s Schrift %-8s %s\n", k, "\""b[2]"\"", b[3], b[4], b[5], b[6]
			}
		}
		for (k in zwei) if (!(k in eins)) printf "  %-3s nur in der Kopie\n", k
	}' "$NA" "$NB" | sort
exit 2
