#!/bin/sh
# vergleich.sh BEREICH [DATEI]
#
# Zwei Wege auf dieselbe Wahrheit: chen liest, was gerade auf dem Schirm steht
# (über das laufende Excel), ebenezer liest die gespeicherte Datei. Stimmt
# beides nicht überein, ist entweder noch nicht gespeichert oder jemand hat
# von außen in die Datei geschrieben.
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
MAKRO="var a=[$ADRESSEN], out=[]; for (var i=0;i<a.length;i++){ goto(a[i]); out.push({adresse:a[i], text:String(value())}); } log(JSON.stringify(out));"

"$EBENEZER" --workbook "$DATEIPFAD" -q macro --json "$MAKRO" 2>/dev/null | sed -n '/^{/,$p' > "$DATEI" || {
	echo "ebenezer konnte die Datei nicht lesen: $DATEIPFAD" >&2
	exit 1
}

jq -r '.zellen[] | "\(.adresse)\t\(.text)"' "$SCHIRM" | sort > "$LINKS"
jq -r '.log[0] | fromjson | .[] | "\(.adresse)\t\(.text)"' "$DATEI" | sort > "$RECHTS"

ANZAHL=$(wc -l < "$LINKS" | tr -d ' ')
echo "Bereich $BEREICH, $ANZAHL Zellen"
echo "Schirm:  $(jq -r '.mappe + "  (gespeichert=" + (.gespeichert|tostring) + ")"' "$SCHIRM")"
echo "Datei:   $DATEIPFAD"
echo

if diff -q "$LINKS" "$RECHTS" > /dev/null; then
	echo "Anzeige und Datei stimmen überein."
	exit 0
fi

echo "Unterschiede (Schirm gegen Datei):"
awk -F'\t' '
		NR==FNR { schirm[$1]=$2; reihenfolge[$1]=1; next }
		{ datei[$1]=$2; reihenfolge[$1]=1 }
		END {
			for (k in reihenfolge) {
				links = (k in schirm) ? schirm[k] : "(fehlt)"
				rechts = (k in datei) ? datei[k] : "(fehlt)"
				if (links != rechts)
					printf "  %-6s Schirm: %-30s Datei: %s\n", k, links, rechts
			}
		}' "$LINKS" "$RECHTS" | sort
exit 2
