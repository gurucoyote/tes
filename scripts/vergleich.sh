#!/bin/sh
# vergleich.sh BEREICH [DATEI]
#
# Zwei Wege auf dieselbe Wahrheit: chen liest, was gerade auf dem Schirm steht
# (über das laufende Excel), ebenezer liest die gespeicherte Datei. Verglichen
# werden Rohwert, Zahlenformat, Füllfarbe, Schriftfarbe und fett. Stimmt beides
# nicht überein, ist entweder noch nicht gespeichert oder jemand hat von außen
# in die Datei geschrieben.
#
# Voraussetzung: Excel ist offen, ebenezer liegt unter /root/ebenezer.

set -eu

BEREICH="${1:?Bereich angeben, zum Beispiel A1:D4}"
CHEN="$(dirname "$0")/../chen32.exe"
EBENEZER="${EBENEZER:-/root/ebenezer/ebenezer}"

SCHIRM=$(mktemp)
DATEI=$(mktemp)
LINKS=$(mktemp)
RECHTS=$(mktemp)
trap 'rm -f "$SCHIRM" "$DATEI" "$LINKS" "$RECHTS"' EXIT

"$CHEN" --excel --range "$BEREICH" --json > "$SCHIRM"

DATEIPFAD="${2:-}"
if [ -z "$DATEIPFAD" ]; then
	WIN=$(jq -r '.pfad' "$SCHIRM")
	DATEIPFAD=$(printf '%s\n' "$WIN" | sed 's|^[Cc]:|/mnt/c|; s|\\\\|/|g; s|\\|/|g')
fi
if [ ! -f "$DATEIPFAD" ]; then
	echo "Datei nicht gefunden: $DATEIPFAD" >&2
	exit 1
fi

ADRESSEN=$(jq -r '[.zellen[].adresse] | map("\"" + . + "\"") | join(",")' "$SCHIRM")
MAKRO="var a=[$ADRESSEN], out=[]; for (var i=0;i<a.length;i++){ var s=cellStyle(a[i]); out.push([a[i], String(cellValue(a[i])), (s.numberFormat||''), (s.fillColor||''), (s.fontColor||''), (s.bold?'fett':'')].join('\t')); } log('@@'+out.join('\n'));"

"$EBENEZER" --workbook "$DATEIPFAD" -q macro --json "$MAKRO" 2>/dev/null | sed -n '/^{/,$p' > "$DATEI" || {
	echo "ebenezer konnte die Datei nicht lesen: $DATEIPFAD" >&2
	exit 1
}

# Schirmseite: Anzeige weglassen und den Rohwert nehmen, Farben ohne Raute,
# leere Füllung, "Standard" und "automatisch" als leeres Feld - so schreibt
# ebenezer es auch.
jq -r '.zellen[] | [.adresse, .wert, .zahlenformat, .fuellung, .schriftfarbe, (if .fett then "fett" else "" end)] | @tsv' "$SCHIRM" |
	sed 's/#//g; s/\tkeine\t/\t\t/; s/\tStandard\t/\t\t/; s/\tautomatisch/\t/g; s/\t000000\t/\t\t/; s/(nicht gesetzt)//g' | sort > "$LINKS"

# ebenezer nennt das Textformat "builtin:49", chen zeigt "@".
jq -r '.log[0] | sub("^@@";"") | split("\n")[]' "$DATEI" | sed 's/builtin:49/@/g' | sort > "$RECHTS"

ANZAHL=$(wc -l < "$LINKS" | tr -d ' ')
echo "Bereich $BEREICH, $ANZAHL Zellen"
echo "Schirm:  $(jq -r '.mappe + "  (gespeichert=" + (.gespeichert|tostring) + ")"' "$SCHIRM")"
echo "Datei:   $DATEIPFAD"
echo

if diff -q "$LINKS" "$RECHTS" > /dev/null; then
	echo "Anzeige und Datei stimmen überein, auch in den Formaten."
	exit 0
fi

echo "Unterschiede (Schirm gegen Datei):"
awk -F'\t' '
	NR==FNR { schirm[$1]=$0; reihenfolge[$1]=1; next }
	{ datei[$1]=$0; reihenfolge[$1]=1 }
	END {
		for (k in reihenfolge) {
			if (!(k in schirm)) { printf "  %-6s nur in der Datei\n", k; continue }
			if (!(k in datei)) { printf "  %-6s nur auf dem Schirm\n", k; continue }
			if (schirm[k] != datei[k]) {
				split(schirm[k], a, "\t"); split(datei[k], b, "\t")
				printf "  %-6s Schirm: %-22s Format %-8s Füllung %-8s Schrift %-8s %s\n", k, "\""a[2]"\"", a[3], a[4], a[5], a[6]
				printf "  %-6s Datei:  %-22s Format %-8s Füllung %-8s Schrift %-8s %s\n", k, "\""b[2]"\"", b[3], b[4], b[5], b[6]
			}
		}
	}' "$LINKS" "$RECHTS" | sort
exit 2
