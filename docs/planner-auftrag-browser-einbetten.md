# Auftrag an den Planner: Playwright-Browser in ein walk-Fenster einbetten

Projekt: /root/esar/tools/go/chen (Sitzung hier starten, hier entstehen die Plaene)
Rolle: reine Analyse. Kein Code aendern, nichts bauen, nichts starten, kein Netz.

## Ziel in einem Satz

Ein Plan, der beantwortet, wie chen ein Browserfenster aus den Playwright-
Downloads (Chromium, WebKit oder Firefox) als echtes Kind in ein walk-Fenster
bekommt, sodass Martin die Seite mit NVDA lesen kann und chen sie weiter steuert.

## Ausgangslage: was schon gemessen ist, nicht neu herleiten

- chen bettet heute schon ein: walk.CustomWidget als Flaeche, dann SetParent des
  fremden Fensters, Stil nur auf WS_CHILD (cmd_browser.go:133, 359, 417, 470).
  Das ist der Weg, der funktioniert; er braucht keinen walk-Fork.
- Ein Zwischenfenster (Container der Klasse STATIC) zerstoert den Seitenbaum:
  der Lauf endet bei 18 bis 19 Knoten ohne Dokument. Ohne Container liefert
  "chen read TITEL 30" rund 200 Knoten mit Document [id=RootWebArea].
- Den Titelbalken ueber den Fensterstil abzuschneiden bricht SetParent:
  Chromium baut das Fenster danach als oberstes neu, der Baum ist weg.
- --overlay ist fuer NVDA unbrauchbar; --embed gibt chen den Baum, NVDA aber
  keinen Lesemodus; getrennt (Vorgabe) ist der screenreader-taugliche Weg.
- Geometrie nur ueber Win32 pruefen (GetWindow/GetWindowRect/GetClientRect),
  nie ueber UIA-Koordinaten von Kindfenstern.
- Ausfuehrlich mit Messwerten: references/browser-einbetten.md im Skill
  chen-development (Pfad steht unter Lesefreigaben).

Die Punkte gelten als belegt. Sie sind Startpunkt, nicht Pruefauftrag.

## Dateibefund auf dieser Maschine (16.11.2026, vor dem Lauf geprueft)

- /root/.cache/ms-playwright: chromium-1208, chromium-1217, je
  chromium_headless_shell, dazu ffmpeg-1011. Kein firefox-*, kein webkit-*.
  Diese Builds sind LINUX-Binaries und damit fuer ein Windows-walk-Fenster
  unbrauchbar.
- /mnt/c/Users/Spernau/AppData/Local/ms-playwright: bis auf .settings leer.
  Es gibt also derzeit keinen Windows-Chromium, -Firefox oder -WebKit aus einem
  Playwright-Download.
- Folge fuer den Plan: der erste Schritt ist die Beschaffung (playwright install
  auf der Windows-Seite oder Kopie eines vorhandenen Builds), nicht das
  Einbetten. Plane diesen Schritt mit, samt Pfadmuster, das danach entsteht, und
  sage, welche der drei Engines nach dem Download ueberhaupt ein Fenster haben.


## Die drei Kandidaten, je mit der offenen Frage

Chromium aus dem Playwright-Download
- Erwartet: chrome.exe unter <ms-playwright>/chromium-XXXX/chrome-win.
- Steuerung: CDP, also derselbe Weg wie heute in chen.
- Offen: unterscheidet sich der Build von der installierten Chrome fuer das
  Einbetten (Fensterklasse, Schalter, Zugriff auf den Renderer)?

WebKit aus dem Playwright-Download
- Offen und zuerst zu klaeren: WAS liegt im Windows-Download ueberhaupt an
  ausfuehrbaren Dateien, hat der Prozess ein eigenes Top-Level-Fenster, und
  akzeptiert dieses Fenster WS_CHILD?
- Steuerung: kein CDP. Welches Protokoll bietet der Build, und was davon kann
  chen ohne fremde Bibliothek erreichen?

Firefox aus dem Playwright-Download
- Offen: laesst sich ein Firefox-Fenster ueberhaupt zu einem Kind machen
  (Fensterklasse, Verhalten bei SetParent), und wie verhaelt sich der Renderer
  dabei?
- Steuerung: kein CDP, sondern WebDriver BiDi oder Marionette. Welcher Weg ist
  mit chen heute erreichbar, welcher braucht neue Abhaengigkeiten?

## Pflicht zur Belegstufe

Jede Aussage traegt ihre Herkunft:
- [A-Code]: aus einer gelesenen Datei, mit Datei:Zeile.
- [B-Messnotiz]: aus einer vorhandenen Messnotiz in docs/ oder im Skill, zitiert.
- [Win-Probe]: nur ein Lauf auf Windows kann es zeigen. Dann den Befehl nennen,
  der es zeigt, und die Erwartung, an der man ihn prueft.
Vermutungen ausdruecklich als Vermutung kennzeichnen. Ein Plan, der
"funktioniert" behauptet, ohne dass ein Lauf ihn deckt, ist der Fehlerfall.

## Was der Plan enthalten muss

1. Kurzurteil: welcher der drei Wege zuerst, begruendet nach Kosten, Risiko und
   Nutzen fuer einen Screenreader-Nutzer. Auch die Moeglichkeit, dass Einbetten
   fuer NVDA nicht traegt und der getrennte Betrieb bleibt, ist ein Ergebnis.
2. Je Weg: Voraussetzungen (Binary-Muster der Playwright-Downloads), die
   Einbett-Schritte mit den Stellen im chen-Code, der Steuerweg, und was
   nachweislich bricht.
3. Umsetzungsreihenfolge als Schritte, jeder mit einem Abnahmekriterium, das
   ein Fremder pruefen kann, und dem Befehl, der es prueft.
4. Was du nicht gelesen hast und warum es wichtig sein koennte.
5. Die Lesefreigaben, die du gebraucht haettest, als genaue Pfade.

## Grenzen

- Lesen nur im Projekt; ausserhalb nur die freigegebenen Pfade.
- Schreiben nur planner-recommendations.md und Dateien unter plans/.
- Kein go build, kein Download, kein Prozessstart, kein Netz.
- Keine Aenderung an chen32.exe oder am Ticketstand.

## Abgabe

- planner-recommendations.md: Kurzurteil, Rangfolge, die Belege.
- plans/browser-einbetten-<thema>.md: ein Dokument je Weg, mit den Schritten.
