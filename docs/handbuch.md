# tes: Handbuch

Dies ist der deutsche Volltext der früheren README, Stand 7.12.2026. Er bleibt
als Betriebshandbuch erhalten; die README ist der englische Einstieg. Pfade sind
für die Veröffentlichung normalisiert (siehe `docs/README.md`), Messwerte und
Befunde sind unverändert.

Benannt nach Karte 14 eines Decks: die Fledermaus, Ohtek-Name TEs, "Weder Vogel
noch Maus nennen mich Schwester." - ein Sinn, der ohne Licht arbeitet. Der
frühere Name chen kam von Raymond Chen, der seit Jahren aufschreibt, warum
Windows sich so verhält, wie es sich verhält: nachlesen statt raten. Dieses
Anliegen ist geblieben.

Prototyp: Kann ein Go-Programm als einzelne Windows-Binary den Accessibility-Baum
auslesen, den agent-desktop (Rust) und NVDA (Python plus C++) benutzen - und zwar
auch dort, wo NVDA nicht hinkommt (Dialoge ohne Fokus, Tooltips, Toasts)?

Antwort in einem Satz: ja, mit Bordmitteln und ohne cgo. Menüs, Knöpfe, Felder,
Dialoge und Fensterarten sind vollständig lesbar; Text aus Terminals und Dokumenten
kommt über das TextPattern. Toasts sind am 09.11.2026 gegen eine selbst ausgelöste
Meldung geprüft: Titel, Text und Knöpfe kommen vollständig aus dem Baum.

## Bauen und starten

    ./scripts/build-tes.sh            # liest VERSION, schreibt tes32.exe
    ./tes32.exe                      # Fenster auflisten
    ./tes32.exe windows              # dasselbe als Befehl
    ./tes32.exe focused              # wo arbeitet der Nutzer gerade
    ./tes32.exe read --pick 4        # Baum des Fensters Nr. 4
    ./tes32.exe read --pick 4 6 30   # Tiefe 6, 30 s
    ./tes32.exe read "Notepad"       # Baum per Titelteil
    ./tes32.exe read --text --pick 4 # Text des Fensters Nr. 4
    ./tes32.exe watch --pick 2 --interval 5 --rounds 16 --depth 12
    ./tes32.exe notifications        # Dialoge, Tooltips, Toasts, Popups
    ./tes32.exe find "Datei"         # Element mit diesem Namen suchen
    ./tes32.exe excel                # laufende Excel-Mappe: aktive Zelle und Format
    ./tes32.exe press OK             # Knopf mit genau diesem Namen drücken
    ./tes32.exe press OK --dry-run   # nur zeigen, was getroffen würde
    ./tes32.exe read --dialogs --press 1   # Dialog 1 aus dem Bericht: Vorgabeknopf drücken
    ./tes32.exe read --dialogs --states    # je Knopf den MSAA-Zustand (Diagnose)
    ./tes32.exe shot --in Word --out '\\wsl.localhost\<distro>\root\bild.png'
    ./tes32.exe read --dialogs --press "Ja" # Knopf nach Namen, Bericht und Handlung in einem
    ./tes32.exe toggle NAME          # Haken oder Umschalter betätigen
    ./tes32.exe select NAME          # Eintrag auswählen
    ./tes32.exe expand NAME          # aufklappen (collapse für zu)
    ./tes32.exe close "Notepad"      # Fenster schließen, Fokus bleibt wo er war
    ./tes32.exe excel --sheets       # Blätter mit benutztem Bereich
    ./tes32.exe excel --range A1:D4  # Bereich: Anzeige, Zahlenformat, fett
    ./tes32.exe excel --workbook NAME # bei mehreren offenen Mappen die gemeinte
    ./scripts/compare-ranges.sh A1:H1 A1374:H1374  # Original gegen Kopie
    ./scripts/compare-sheet.sh A1:D4                # Bildschirm gegen gespeicherte Datei

Jeder Befehl kennt seine eigene Hilfe: ./tes32.exe press --help zeigt
Argumente, Schalter und Beispiele. ./tes32.exe --help listet alle Befehle.
Gemeinsame Schalter (--sink, --act-log) gelten vor jedem Befehl. --filter gehört
zu events, --coords und --reading-order gehören zum Baum von read; an einem
anderen Befehl enden sie mit Rückgabewert 2.

Ein Befehl, drei Ansichten (15.11.2026): tes read liest den Baum (--tree, die
Vorgabe), den Text (--text) oder die Dialoge (--dialogs). Die früheren Befehle
tes text und tes report gibt es nicht mehr, auch nicht als Alias. Ein Schalter,
der zu einem anderen Modus gehört, endet mit Rückgabewert 2 und nennt den
Schalter, statt still etwas anderes zu tun.

Eine Mappe, die aus WSL geöffnet wurde, landet in der geschützten Ansicht -
dort erreicht tes das Excel-Objekt nicht. Einmal "Bearbeitung aktivieren"
drücken, dann liest tes normal. compare-sheet übersetzt den Windows-Pfad
(\\wsl.localhost\<distro>\...) selbst in den WSL-Pfad.
    ./scripts/compare-sheet.sh A1:D4      # Schirm gegen Datei (braucht ebenezer)
    ./tes32.exe attrs                # Schrift der Zeile am Cursor oder der Auswahl
    ./tes32.exe attrs --json         # dasselbe als JSON
    ./tes32.exe excel --json         # aktive Zelle als JSON (ohne Bereich)
    ./tes32.exe version              # Fassung (beim Bauen per -ldflags gesetzt)
    ./tes32.exe notifications --sink dialoge.log   # Ausgabe in eine Datei statt auf den Schirm
    ./tes32.exe read --dialogs       # offene Dialoge: Text, Knöpfe, Vorgabeknopf
    ./tes32.exe read --dialogs --json # dasselbe als JSON für den Agenten
    ./tes32.exe patterns NAME        # welche Muster ein Element anbietet
    ./tes32.exe default NAME         # Vordergrundaktion der alten Schicht
    ./tes32.exe gui probe.js         # Fenster aus einem Skript bauen (siehe unten)

Jede Aktion schreibt ausserdem eine Protokollzeile, die mit "act: " beginnt:
was getan wurde, an welchem Element in welchem Fenster, unter welcher Stufe,
mit welchem Ergebnis (confirmed, not confirmed, refused, dry-run, error). Damit
laesst sich ein Vorgang nachlesen und in ein Makro uebersetzen.

--sink PFAD (auch --sink=PFAD) haengt die Ausgabe an eine Datei an, statt sie
auf den Schirm zu schreiben; je Lauf eine Kopfzeile mit Zeitpunkt und Aufruf,
eine kurze Meldung auf stderr nennt die Datei. Gedacht fuer --watch, --events
und --notifications, damit man Dialoge melden statt suchen kann.

Ein unbekannter Schalter endet mit "unknown flag" und Rückgabewert 2 - er wird
nicht als Fenstertitel gesucht.

Vor einer Aktion lohnt --patterns: es sagt, ob drücken, umschalten oder
auswählen der richtige Weg ist, statt es zu raten. Beispiel Excel: die
Ansichts-Knöpfe unten rechts (Normal, Seitenlayout) bieten nur Toggle und die
alte Schicht an, kein Invoke.

Wichtig: ausgeliefert wird die 32-Bit-Fassung. Auf dem Entwicklungsrechner
blockiert ein Virenschutzprodukt frische 64-Bit-Go-Binaries - die Datei startet
nicht, WSL meldet "Invalid argument", Windows "Zugriff verweigert", und eine
Kopie nach C: landet mit Rechten 000. Wer einen 64-Bit-Build braucht, muss den
Ordner im Virenschutz freigeben. Ein zweiter Grund für 32 Bit: einige Fenster
sind nur dort lesbar.

Die Binary läuft aus WSL heraus über die Windows-Interop direkt, ohne Kopie nach /mnt/c.
Die lesenden Befehle (read, attrs, formats, excel, word) greifen nicht ein; read
hat drei Modi: --tree (Vorgabe), --text und --dialogs.
Die handelnden Befehle (press, toggle, select, type, close, default, act, macro,
record) tun es, jede unter ihrer Stufe und mit Protokollzeile; keine von ihnen
holt ein Fenster nach vorn, ohne dass --yes es verlangt.

## Fenster bauen: gui FILE.js

Die Gegenrichtung zum Lesen: `tes gui` baut aus einem JavaScript ein echtes
Win32-Fenster. Damit kann eine Probe ihren eigenen Dialog erzeugen, statt
PowerShell und WinForms zu starten.

  ./tes32.exe gui scripts/gui-beispiel.js &
  ./tes32.exe read "tes gui Beispiel"

Das Skript beschreibt das Fenster als Baum aus Objekten, ein Aufruf, ein Fenster:

  window({title: "Probe", width: 640, height: 400, statusBar: "bereit",
    children: [
      label({text: "Datei wählen:"}),
      hbox({children: [
        lineEdit({text: "C:\\Temp", onTextChanged: () => log("geändert")}),
        pushButton({text: "OK", onClick: () => close()}),
      ]}),
    ]})

Elemente: window, label, lineEdit, textEdit, pushButton, checkBox,
radioButton, comboBox, listBox, table, tree, separator, spacer, vbox, hbox,
grid, splitter, groupBox, tabWidget, tabPage.

Eigenschaften: text, title, name, items, columns, rows, nodes, children,
checked, selected, multiple, width, height, vertical, readOnly, password, disabled,
layout (vbox, hbox, grid), gridColumns, statusBar.

Schreibfehler werden nicht geschluckt: eine Eigenschaft, die kein Element
kennt, bricht das Skript mit Datei, Zeile und Spalte ab, ebenso ein Ereignis,
das keine Funktion ist, eine Liste, die keine ist, und zwei Elemente mit
demselben `name`. Eine Eigenschaft, die nur andere Elemente kennen (zum Beispiel
`checked` an einem label), meldet stderr mit "has no effect here"; width und
height wirken nur am Fenster. Eine leere Auswahlliste ist erlaubt, `selected: -1`
wählt nichts aus.

Kinder sind Argumente: `vbox(f, label({text: "a"}))`. Das erste Argument gilt
nur dann als Optionen, wenn es kein Element ist; `children: [...]` geht weiter.

Menü, Werkzeugleiste, Statusbarbereiche und Tray (seit 13.11.2026):

  window({title: "Probe",
    menu: [{text: "Datei", items: [
      {text: "Neu", shortcut: "Ctrl+N", onClick: () => log("neu")},
      {separator: true},
      {text: "Haken", checkable: true, checked: true, onClick: () => log("haken")},
      {text: "Weiter", items: [{text: "Eins", onClick: () => log("eins")}]},
    ]}],
    toolbar: [{text: "Neu", onClick: () => log("leiste")}, {separator: true}],
    statusBar: [{text: "links", width: 200}, {text: "mitte", tooltip: "Hinweis"}],
    tray: {tooltip: "Probe läuft"},
    children: [...]})

Kürzel: Ctrl, Shift, Alt plus Buchstabe, Ziffer, F1 bis F24, Enter, Escape,
Space, Tab, Delete und die Pfeile. Ein unbekanntes Kürzel, auch ein
Satzzeichen, wird auf stderr gemeldet und nicht geraten. Die Werkzeugleiste
nimmt dieselben Einträge wie das Menü. Ein Statusbarbereich kann einen eigenen
onClick tragen, das Tray-Symbol ebenfalls: mit der linken Maustaste direkt, per
Tastatur über sein Kontextmenü (Anwendungstaste), dessen einziger Eintrag `text`
oder den tooltip als Namen trägt. Sein Bild wird gezeichnet, damit es ohne
Icon-Datei erscheint. Alle vier sind echte Windows-Elemente und stehen im
UIA-Baum, Menü und Leiste sind also für NVDA erreichbar.

Ereignisse: onClick, onTextChanged, onChecked, onSelected und an einer listBox
onActivated (Enter oder Doppelklick auf einen Eintrag). Hilfen: `log(...)`
schreibt auf stdout, `close()` schließt das Fenster, `messageBox(text, title?)`
zeigt eine native Meldung, `act({action: "press", element: "OK", window: "..."})`
gibt einen Auftrag an den Aktor (Antwort mit verdict, finding, path, raised, ms).

Takt und Fensterereignisse (tes-3lf, seit 13.11.2026):

  tick(500, () => log("runde"))   // läuft im Fenster-Thread, stopTick() beendet
  onEvent((e) => log(e.kind, e.window))

Der Takt hat einen Mindestabstand von 20 ms. Dauert eine Runde länger als ihr
Intervall, wird die nächste übersprungen und nicht gestapelt, damit nie zwei
Läufe auf denselben Steuerelementen sitzen; die Zahl steht als skippedTicks im
Ergebnis, die Dauer auf stderr. Mehrere Takte zählen getrennt, keiner nimmt dem
anderen die Runde. Nach dem Schließen läuft kein Rückruf mehr. Ein Fehler in
einem Rückruf steht mit Zeile auf stderr und wird im Ergebnis als scriptErrors
gezählt; das Fenster bleibt offen und der Rückgabewert 0. Ereignisse des Beobachters landen in einer
Warteschlange (2000 Plätze, Pumpe alle 100 ms); nur ein echtes Duplikat
(gleiche Art, Fenster und Detail innerhalb 300 ms) wird gefiltert, Verluste
stehen als droppedEvents im Ergebnis. Aus einem Takt heraus schließt `close()`
über WM_CLOSE, nicht über Synchronize.

Ohne Vordergrund:

- `tes gui --no-activate FILE.js` zeigt das Fenster, lässt den Fokus aber, wo er
  ist. Hinein kommt man wie sonst, mit Alt+Tab oder der Maus.
- `tes gui --hidden FILE.js` zeigt das Fenster nie. Gedacht für Skripte, die nur
  mit tick, onEvent, act oder Tray arbeiten; sie müssen selbst `close()` rufen.

## Eigener Desktop: --desktop NAME

`--desktop NAME` gilt für jeden Befehl und führt ihn auf einem eigenen Desktop
aus, der nie angezeigt wird. Ein Fenster dort erscheint nicht auf dem Schirm,
nimmt keinen Fokus, und kein Screenreader liest es vor. Ein zweiter Aufruf mit
demselben Namen liest und bedient es:

  ./tes32.exe --desktop probe gui probe.js &
  ./tes32.exe --desktop probe read "Probe"
  ./tes32.exe --desktop probe close "Probe"

Gemessen 29.12.2026: read, press, toggle, close, events --pick und das Ergebnis
beim Schließen arbeiten dort wie sonst. Grenzen: Fenster des sichtbaren Desktops
sind von dort nicht erreichbar; es gibt keinen Vordergrund, also keine
Fokus-Ereignisse und kein send-text; ein Tray-Symbol braucht die echte
Taskleiste. Endet der aufrufende tes, endet auch das Fenster.

## Werte zurück ans Skript

Jedes Element mit `name` meldet seinen Wert zurück, und beim Schließen kommt ein
JSON heraus. Im Skript: `value("pfad")` liest den aktuellen Wert,
`values()` alle benannten auf einmal, `setResult(x)` setzt die eigene Antwort.
Ein Name, den kein Element trägt, ist bei `value()` ein Fehler. Lässt sich die
eigene Antwort nicht als JSON schreiben, kommen die Werte trotzdem heraus und
der Lauf endet mit 1; die Zeile auf stdout kommt auch dann, wenn die Datei aus
`--result` nicht schreibbar ist.
Ein Ereignis bekommt den Wert seines Elements als Argument:

  lineEdit({name: "pfad", text: "C:\\Temp", onTextChanged: (v) => log("neu: " + v)})

Am Ende des Laufs schreibt tes eine Zeile und, mit `--result`, eine Datei:

  tes-gui-result {"values":{"pfad":"C:\\Temp","groesse":{"index":1,"text":"mittel"}},"result":{"knopf":"OK"}}

Ein Element mit `name` bekommt außerdem diesen Namen als zugänglichen Namen am
Fenster, über MSAA-Annotation. NVDA liest dann "pfad, Edit" statt nur "Edit",
und `tes type --field pfad` sowie `tes press` finden das Feld. Ohne Namen
bleibt es beim nackten Control.

Werte: Textfelder ihren Text, checkBox und radioButton true/false, comboBox und
listBox `{index, text}`, eine listBox mit `multiple: true` eine Liste davon (leer,
wenn nichts gewählt ist), table `{row, cells}`, tree `{text}` des gewählten
Knotens oder null. Ein radioButton behält seinen Text als zugänglichen Namen. Der Abzug passiert im Closing-Handler:
nach dem Schließen sind die Steuerelemente weg und antworten leer (gemessen
12.11.2026 - Text "", checked false, Index 0).

## Offenes Fenster ändern

Mit einem `name` lässt sich ein Element auch ändern, solange das Fenster offen
ist, zum Beispiel aus einem Takt heraus:

  tick(1000, () => {
    set("liste", {items: neueEintraege(), selected: 0})
    set("start", {disabled: true})
    append("protokoll", "\nnoch eine Zeile")
    title("Probe: läuft")
  })

- `set(name, {...})`: label, lineEdit, textEdit, pushButton und radioButton
  nehmen `text`, checkBox dazu `checked`, comboBox und listBox `items` und
  `selected`, table `rows`. `disabled` nehmen alle, auch tree. Etwas anderes ist
  ein Fehler, und dann bleibt das Element, wie es war. Neue `items` heben die
  Auswahl auf, wenn `selected` nicht dabeisteht.
- `append(name, text)` hängt an ein textEdit an. Der Cursor bleibt stehen, wer
  darin liest, wird also nicht weggezogen.
- `title(text)` ändert den Fenstertitel.
- `focus(name)` setzt den Fokus auf ein Element. Ist gerade ein anderes Programm
  vorn, bleibt es vorn: es kommt nur der Hinweiston, und das Element bekommt den
  Fokus bei der Rückkehr ins Fenster.

Vor dem Aufbau des Fensters sind alle ein Fehler. Ereignisse wie
`onTextChanged` feuern auch, wenn das Skript selbst ändert. Ein Element, das
gerade den Fokus hat, sollte man nicht sperren: die Tastatur hängt dann an einem
toten Element. Also erst `focus` auf ein anderes, dann sperren.

Drei Dinge, die man wissen muss:

- Blockierend: das Fenster hält den Prozess, bis es geschlossen wird. Also im
  Hintergrund starten und in einem zweiten tes-Aufruf lesen. Ein Message-Loop
  und ein UIA-Lauf im selben Prozess würden um denselben Thread streiten.
- `onTextChanged` feuert schon beim Aufbau, weil das Setzen des Starttextes ein
  Änderungsereignis auslöst. Wer das nicht will, prüft im Skript auf den Wert.
- Leertaste drückt den Knopf, der den Fokus hat, und NVDA-Auslösen ebenfalls.
  Enter tut es seit 12.11.2026 auch (tes-84u): eine eigene Tastenaktion läuft
  vor der Windows-Dialogroutine und schickt BM_CLICK an den fokussierten Knopf.
  Jedes andere Steuerelement bekommt die Taste weitergereicht, ein mehrzeiliges
  Textfeld also seine neue Zeile. Mit TES_DEBUG_ENTER=1 schreibt der Weg nach
  %TEMP%\tes-enter.log.
  Gemessen mit Fokus auf "Erster": Log "triggered: focus=0x9308d4
  class=\"Button\"" und der Knopf handelte. Ausserhalb des Fensters bleibt Enter
  das, was Windows daraus macht; der Weg gilt nur für tes eigene Fenster. In
  einem textEdit fügt Enter eine neue Zeile ein.
- Unter der Haube steht github.com/lxn/walk, also echte Controls:
  SysTreeView32, SysListView32, SysHeader32, Button, ComboBox,
  msctls_statusbar32. Nur die sind für NVDA und den UIA-Baum brauchbar.
  Selbst gezeichnete Flächen wären unsichtbar.

Die Common-Controls-6-Ressource muss eingebettet sein, sonst bricht der Start
mit "TTM_ADDTOOL failed" ab. `scripts/build-tes.sh` erzeugt sie aus
`scripts/tes.exe.manifest` und baut gestrippt.

Gegenprobe: `scripts/gui-smoke.sh` baut das Beispielfenster und prüft mit tes
selbst, ob Baum, Liste, Kopfzeile, Statuszeile und Knöpfe als echte Controls
im Baum stehen. Sie läuft wie `scripts/events-smoke.sh` auf einem eigenen
Desktop, es erscheint also kein Fenster.

## Fensterliste

Jede Zeile: Nummer, Art, Titel, PID, Prozessname. Ein Sternchen markiert Kandidaten
für --notifications.

    *  3  Dialog         Drucken                                      pid=4120   notepad.exe
       4  Editor         *Executive summary – Notepad                 pid=13544  Notepad.exe
       8  Terminal       ⏳ ~/docs                              pid=16548  WindowsTerminal.exe

Arten kommen aus der Fensterklasse: #32770 = Dialog, tooltips_class32 = Tooltip-Fenster,
Windows.UI.Core.CoreWindow = Toast/Benachrichtigung, Xaml_WindowedPopupClass und
Microsoft.UI.Content.PopupWindowSiteBridge = Popup/Flyout. Der Prozessname kommt über
QueryFullProcessImageNameW, nicht über eine Annahme aus dem Titel.

## Gezieltes Auslesen

- `--pick N` nimmt die Nummer aus der Liste. Das ist der verlässliche Weg, wenn der
  Titel fehlt (Dialoge haben oft keinen) oder sich beim Tippen ändert.
- `--notifications` geht alle Kandidaten durch und gibt je Fenster den Baum mit Namen
  und, wo vorhanden, den Text aus. Für Toasts ist das der einzige Weg: sie sind nicht
  fokussierbar, NVDA kommt per Tastatur nicht hinein.
- `--find TEXT` sucht in allen Fenstern nach Elementen, deren Name den Text enthält,
  und gibt Fenster plus Pfad im Baum aus. Nützlich, wenn unklar ist, wo eine Meldung
  steckt.

Am 09.11.2026 mit einer selbst ausgelösten Benachrichtigung belegt: der Toast liegt als
Windows.UI.Core.CoreWindow von ShellExperienceHost.exe im Baum, Titel "Neue
Benachrichtigung", darin die Texte "UIA-Probe Test" und "Dieser Text kommt aus dem Baum
der Einblendung." samt der beiden Schaltflächen. Auslösen lässt er sich von hier aus über
PowerShell und die WinRT-Toast-Schnittstelle, danach genügt ein Aufruf von
--notifications.

## TextPattern: Text, der nicht im Baum steht

Der Text eines Terminals oder eines RichEdit-Dokuments steht nicht in den
Eigenschaften der Baumknoten. Er kommt über das UIA TextPattern:
GetCurrentPattern(UIA_TextPatternId), dann DocumentRange, dann GetText.
Das ist der Modus --text.

Gemessen am 09.11.2026:

- Terminalfenster: 9 Knoten mit Text (Known), 28 ohne Muster (Absent), 0 Unknown.
  Der Knoten Text "Eingabeaufforderung" {TermControl} liefert 38.079 Zeichen.
- Notepad: der Knoten Document "Text-Editor" {RichEditD2DPT} liefert den Dateiinhalt.
- Laufzeit für den ganzen Durchgang: 0,25 Sekunden.

Drei Eigenheiten, die man beim Auswerten kennen muss:

- GetCurrentPattern kann S_OK liefern und trotzdem einen leeren Zeiger. Das ist die
  Antwort "hat kein TextPattern", also Absent, kein Fehler.
- Der Text kommt als Bildschirmpuffer: jede Zeile ist rechts auf die Terminalbreite
  mit Leerzeichen aufgefüllt (bis 266 Zeichen gemessen). Vor der Weiterverarbeitung
  rechts trimmen.
- Zeilenenden sind nicht immer LF. RichEdit liefert CR, wer nur auf \n trennt, klebt
  alle Zeilen zu einer zusammen (belegt 2026-11-09: 485 Zeichen als ein Absatz).
  Immer auf CRLF, LF und CR trennen.
- Ein gescheiterter Lesezugriff ist Unknown und wird als solcher ausgegeben, nicht
  als "kein Text".

## Gegenprobe am kopierten Text (09.11.2026)

Anlass: das Add-on copyTrim sollte beim Kopieren aus dem Terminal die Leerzeichen am
Zeilenende entfernen. Der kopierte Text lag noch in einem unbenannten Notepad-Fenster.

    ./tes32.exe read --text --pick 4 5 20

Ergebnis: 5 Zeilen, 0 Zeilen mit Leerzeichen am Ende, Einrückung der Zeile mit dem
Statusbalken unverändert (zwei führende Leerzeichen). Damit ist der Trim unabhängig
von NVDA bestätigt, über den Baum des Zielprogramms statt über die Zwischenablage.

## Nur Änderungen: --watch

Der Diff hält einen Ausgangsstand flach fest (Pfad aus Kind-Indizes, Art, Name,
AutomationId, Klasse, offscreen) und meldet danach nur, was hinzukommt, wegfällt oder
sich ändert - jeweils mit Zeitstempel und Vorher/Nachher:

    [14:31:02] 2 Änderungen
      ~ /3/1/9/1: Text "14∶30" -> Text "14∶31"
      ~ /3/1/9: Button "Uhr 14:30 09.11.2026" -> Button "Uhr 14:31 09.11.2026"

Gemessen an der Taskleiste, Tiefe 12, 50 Knoten, Takt 5 s: genau die zwei Uhr-Knoten,
sonst nichts. Ein ganzer Baum wäre 50 Zeilen pro Runde.

Grenzen des Verfahrens:

- Der Schlüssel ist die Position, nicht die Identität. Kommt ein Geschwister hinzu,
  verschieben sich die Pfade der folgenden Knoten und erscheinen als weg plus neu.
  Für "was hat sich gerade geändert" reicht das; für stabile Referenzen über längere
  Zeit bräuchte man die RuntimeId.
- Nur die Baumeigenschaften werden verglichen. Text im TextPattern (Terminalpuffer,
  Dokumentinhalt) zählt nicht dazu: ein Terminal, das nur neuen Text ausgibt, sieht im
  Diff unverändert aus. Dafür müsste ein Hash des TextPattern-Inhalts mit in den
  Vergleich.
- Die Tiefe muss reichen, sonst bleibt die Änderung unsichtbar: bei Tiefe 6 hatte die
  Taskleiste 9 Knoten und die Uhr fehlte; bei Tiefe 12 sind es 50.

## Wo arbeitet der Nutzer: --focused

    Vordergrund: Terminal "~/coach ..." pid=16548 WindowsTerminal.exe
    Fokus darin: Klasse "Windows.UI.Input.InputSite.WindowClass", Fenster 0x201c8
    Fensterhandle: 0x608d8

Das Vordergrundfenster kommt von GetForegroundWindow und wird gegen die
NativeWindowHandle der Top-Level-Elemente gematcht, das fokussierte Kind von
GetGUIThreadInfo. In der Fensterliste markiert ">" dasselbe Fenster, damit ein
Hintergrundlauf vor einer Aktion prüfen kann, ob der Nutzer gerade woanders arbeitet.

Der Weg über die UIA-Schnittstelle GetFocusedElement stürzt in der 32-Bit-Fassung mit
einer Zugriffsverletzung ab; deshalb die Abfrage über Windows direkt.

## formats: Formatwerte je Absatz

    ./tes32.exe formats "stylprobe"          # Absatzliste mit Werten
    ./tes32.exe formats --pick 8 --json
    ./tes32.exe dump-attributes --pick 8 --para 3   # Diagnose

Je Absatz: Textanfang, Lage [links,oben BreitexHöhe], Schrift, Größe, fett,
kursiv, unterstrichen, Name der Formatvorlage, Zeilenabstand.

Was Word über TextPattern hergibt (gemessen 11.11.2026):
- Schrift, Größe, Fett, Kursiv, Unterstreichen, Durchstreichen, Farben
- Name der Formatvorlage (Attribut 40033, z. B. "Überschrift 1")
- Zeilenabstand als Text (40040, z. B. "Einfach")
- Lage jeder Zeile über GetBoundingRectangles, je Rechteck links, oben, Breite, Höhe

Was Word nicht hergibt: Ausrichtung, Einzug und Absatzabstände als Attribut.
Sie sind bei links, zentriert und rechts gesetzten Absätzen identisch. Sie sind
aber an der Lage ablesbar: ein zentrierter Absatz beginnt weiter rechts, ein um
einen Zoll eingerückter Absatz genau 96 Pixel weiter rechts als der Fließtext.

Die Zahlen sind der Befund, das Urteil nicht: ob zwei Absätze gleich formatiert
sein sollen, entscheidet der Aufrufer (entschieden 11.11.2026).

### Grundlinie: einen Stand festhalten und gegen ihn vergleichen

    ./tes32.exe formats "alt.rtf" --save alt-format.json
    ./tes32.exe formats "neu.rtf" --against alt-format.json

--save schreibt die Absatzliste in eine Datei, und zwar nur auf ausdrücklichen
Aufruf: eine Grundlinie, die sich selbst erneuert, taugt nicht als Bezug.
--against liest die Datei und nennt je Absatz, was anders ist: Formatwerte,
Lage und Text getrennt, weil ein anderer Text kein Formatbefund ist.

--json, --save und --against schließen sich aus.

Ausgabe in Sätzen, ein Absatz je Zeile, am Ende eine Summe:

    Absatz 3 ("Ein Unterabschnitt"): style "Überschrift 2" to "Standard".
    Absatz 4: size "12.0 pt" to "14.0 pt".
    vergleich gegen alt-format.json (gespeichert 2026-11-11 01:45:38):
    3 Absätze mit anderen Formatwerten, 2 mit anderem Text, 3 mit anderer Lage,
    0 fehlend, 0 neu.

Grenze: Absätze werden über ihre Nummer zugeordnet. Wird oben ein Absatz
eingefügt, verschiebt sich alles, und der Bericht zeigt viele Unterschiede. Für
den Umbau auf Vorlagen passt das, weil dort die Zahl der Absätze gleich bleibt.

## shot: Aufnahme und Vergleich zweier Stände

    ./tes32.exe shot --in "alt.rtf" --out alt.png
    ./tes32.exe shot --in "neu.rtf" --diff alt.png --crop-body

Die Aufnahme schreibt neben das Bild eine kleine Notiz (alt.png.json) mit Größe
und der Lage des Dokumentkörpers im Bild. Der Vergleich braucht beides, und das
Fenster ist später vielleicht nicht mehr da.

--diff REFERENZ vergleicht die neue Aufnahme mit einer älteren und nennt je
geändertem Bereich einen Satz:

    vergleich: 1 Regionen geaendert, 3.6 Prozent der Flaeche.
    - Region 1, unten in der Mitte (im Ausschnitt x 240 bis 336, y 304 bis 440,
      96 mal 136 Pixel).

Schalter: --crop-body schneidet beide Bilder auf den Dokumentkörper (in Word das
Element mit der Kennung Body, sonst der größte Textbereich), --crop x,y,w,h
schneidet auf ein eigenes Rechteck in Bildkoordinaten, --tile 16 die Kachelgröße,
--threshold 8 die Schwelle der mittleren Farbabweichung (0 bis 255).

Rückgabewerte: 0 gleich, 1 Unterschiede gefunden, 2 nicht vergleichbar (etwa
verschiedene Bildgrößen nach dem Schnitt), 3 Aufnahme gescheitert oder Bild leer (3 auch
ohne --diff).
Ohne Schnitt werden die ganzen Bilder verglichen. --json und --diff schließen
sich aus, und --out darf nicht das Referenzbild sein.

Grenzen, gemessen 11.11.2026: verglichen wird nur, was im Fenster sichtbar ist;
ein geänderter Absatz unterhalb der Seitenkante erscheint nicht. Fenster mit
gleichem Zoom und ohne Markierung sind Voraussetzung, und den Zoom stellt der
Aufrufer, nicht tes.

## attrs: Formatierung lesen

    ./tes32.exe attrs "attrs-word"        # Fenster mit markiertem Text
    ./tes32.exe attrs --pick 3 --json

Ohne Auswahl wächst der Bereich auf die Zeile unter dem Cursor. In Word nimmt
--attrs den Bereich mit dem meisten Text, also den Dokumentkörper, nicht das
Suchfeld im Menüband (vorher kam dort ein leerer Bereich heraus). Eine gemischte
Auswahl meldet sich als "mixed", nicht als eine Schrift.

Seit 13.11.2026 liest attrs auch die Absatzwerte (tes-1v2): alignment
(left, centered, right, justified), indentFirstLine, indentLeading und
indentTrailing in Punkten. Gemessen an einem Word-Dokument mit zentriertem
Absatz und 36 pt Erstzeileneinzug: "alignment: centered", "indentFirstLine:
36.0 pt".

## Dialogbericht: auch die alten Office-Dialoge

Word und Excel zeichnen ihre klassischen Dialoge (Seite einrichten, Schriftart,
Zellen formatieren) als Kindfenster der Klasse bosa_sdm_*, nicht als eigenes
Fenster und nicht als NUIDialog. Der Bericht liest sie mit (seit 10.11.2026);
vorher meldete er "no dialog open", während Seite einrichten offen war.

Im mehrspaltigen Dialog Seite einrichten liest tes:
  text: Seitenränder, Bundstegposition:, Ausrichtung, Seiten, Mehrere Seiten:,
        Vorschau, Übernehmen für:
  fields: Oben:, Unten:, Links:, Rechts:, Bundsteg:
  buttons: Direkthilfe, Schließen, Als Standard festlegen, OK, Abbrechen
Die Felder heißen bei Word alle "RichEdit Control"; tes nennt sie nach der
Beschriftung links daneben. Doppelte Beschriftungen (Text und Steuerelement mit
gleichem Namen auf einer Zeile) fallen weg.

## Dialogbericht: auch die WinUI-Dialoge (Notepad)

Das Windows-11-Notepad öffnet seinen Speichern-Dialog nicht mehr als eigenes
Fenster der Klasse #32770, sondern als XAML-Popup im App-Fenster: ein Kind der
Klasse Popup mit einer Frage als Text und den Knöpfen. tes erkennt solche
Popups seit 12.11.2026, wenn sie mindestens zwei Knöpfe und einen Text von
mindestens acht Zeichen tragen; Menüs und Tooltips fallen damit raus.
Der Titel kommt aus der Frage, weil das Popup selbst keinen hat:

    dialog 1: Die Datei C:\Temp\gibt es nicht.txt kann nicht gefunden werden.  Möchte...
      process: Notepad.exe (pid 28796), Popup, embedded in the program window
      buttons: Ja [default by name], Nein

Für den Ereignisstrom zählt dabei nur noch der Prozess des überwachten
Fensters: die Suche über alle Fenster kostete ein bis zwei Sekunden je Runde
und verzögerte die Meldungen um dieselbe Zeit (gemessen 12.11.2026).

## Ereignisstrom: Fokuswechsel

Fokuswechsel haben bei UIA einen eigenen Anmeldeweg
(AddFocusChangedEventHandler) und ein eigenes Handler-Interface
(IID c270f6b5-5c69-4290-9745-7a7f97169468). Als gewöhnliches Ereignis
angemeldet antwortet UIA mit E_INVALIDARG, mit der falschen IID mit
E_NOINTERFACE (beides 12.11.2026 gemessen).
UIA meldet Fokus nur desktopweit; tes behält mit --pick die Meldungen des
überwachten Prozesses und verwirft die übrigen.

Mit --pick endet der Lauf, sobald das überwachte Fenster verschwindet, und
schreibt vorher eine Zeile window-gone. Ohne das blieb der Strom still, bis die
Zeit abgelaufen war (gemessen 12.11.2026 an Notepad: Strg+W, Speichern-Abfrage,
Nicht speichern).

--pick bindet an eine Nummer, an einen Teil des Titels oder an pid:N.
Die Nummer ist nur ein Schnappschuss: während ein Programm startet, verschieben
sich die Fensternummern, und ein Mitschnitt landet dann am falschen Fenster
(gemessen 12.11.2026 mit Outlook, zweimal). Titelteil und pid:N bleiben stabil:

    ./tes32.exe events --pick Posteingang 600
    ./tes32.exe events --pick pid:7200 600

Schließt das gebundene Fenster, während das Programm ein anderes behält,
schaltet der Lauf auf dieses Fenster um und schreibt window-changed. Erst wenn
das Programm kein Fenster mehr hat, kommt window-gone.

## Browser im Fenster: tes browser

Startet einen Chromium-Browser mit eigenem Profil und legt sein Fenster in ein
tes-Fenster. Zwei Betriebsarten, weil Chromium sie erzwingt:

    ./tes32.exe browser --url https://example.org --overlay
    ./tes32.exe browser --url file:///C:/Temp/probe.html
    ./tes32.exe browser --url ... --exe "C:\...\msedge.exe"
    ./tes32.exe browser --attach 13584 --title "Fenster"

getrennt, die Vorgabe: das Browserfenster bleibt ein eigenes Fenster, die Leiste
steht daneben in einem eigenen tes-Fenster und steuert über das DevTools
Protokoll. Für NVDA ist das der einzige Weg, der sich wie eine Webseite verhält:
Lesemodus, Formularfelder, Tab-Navigation. Belegt 12.11.2026 am Seitenbaum mit
Document [id=RootWebArea] und daran, dass die Seite im eigenen Fenster als
Dokument vorgelesen wird.

eingebettet, mit --embed: das Browserfenster wird echtes Kind der Fläche, Titel
und Leiste in einem Fenster. Der Seiteninhalt ist für tes lesbar, 209 bis 626
Knoten je Seite, aber NVDA kommt nur über Objekt-Navigation an die Seite heran
und bietet keinen Lesemodus. Zweimal von Martin bestätigt (12.11.2026), deshalb
nicht mehr die Vorgabe. Der Browser startet dafür ohne Aktivierung und wartet
außerhalb des Bildschirms, bis er eingebettet ist; ebenso bei --overlay.

Der Grund ist Chromium, nicht tes: den Baum des Seiteninhalts gibt es nur für
ein oberstes Fenster seines Prozesses frei. Drei Versuche halfen nicht:
--force-renderer-accessibility, --disable-features=CalculateNativeWinOcclusion
und eine eigene Zugriffsanfrage an das Renderer-Fenster. Mit --frame bleibt der
Titelbalken, mit --plain hängt das Fenster ohne Container direkt an der Fläche
(dann sieht man den Balken, bekommt aber mehr vom Browserbaum).

Grenzen der Einbettung: Chromium rechnet seine Größe selbst nach, deshalb der
Container und der Versatz für den Titelbalken. Ein Klick in das eingebettete
Fenster geht an den Browser, Tastatur und Screenreader arbeiten wie gewohnt
(mit NVDA geprüft, 12.11.2026).

### Ohne Fenster: --headless

    ./tes32.exe browser --headless --url https://example.org

Öffnet kein Fenster, weder von tes noch vom Browser. Die Seite ist für tes act
(navigate, click, type, text) und für tes wk --profile da, bis Strg+C kommt oder
tes endet; der Browser endet in jedem Fall mit. Sobald die Seite geladen wird,
steht eine Zeile mit Prozessnummer und Profilordner auf der Standardausgabe.
tes act findet nur Chromium im Vorgabeprofil, tes wk jede Maschine (--engine).
Zum Vorlesen mit NVDA taugt das nicht, dafür ist das Fenster da.

### Beispiel: Browser-Oberfläche mit Leiste

    ./tes32.exe browser --toolbar --url file:///C:/Temp/probe.html --title "tes Browser"

Oben eine Leiste mit Zurück, Vorwärts, Neu laden, einem Adressfeld (zugänglicher
Name "Adresse") und Öffnen, darunter die Browserfläche. Enter im Adressfeld
öffnet ebenfalls. Mit --toolbar ist der Überlagerungsmodus immer an, weil nur so
der Seiteninhalt lesbar bleibt.

Zurück, Vorwärts, Neu laden und Öffnen gehen über das DevTools-Protokoll, also
über die Seite selbst: die Sitzung bleibt erhalten, es wird nichts neu gestartet.
Der Browser bekommt dafür --remote-debugging-port=0, die Nummer steht in
DevToolsActivePort im Profilordner, und tes spricht die Seite direkt an
(cdp.go, ein kleiner WebSocket-Client ohne fremde Bibliothek). Fällt der Port
aus, weicht tes auf Neustart aus, dann gehen Eingaben in Formularen verloren.

Gemessen 12.11.2026: Öffnen wechselte von "tes Einbettungsprobe" auf "Zweite
Seite" bei unveränderter Prozessnummer (24756), Zurück wieder zurück, ebenfalls
ohne Neustart; das Fenster blieb an seinem Platz (Bildschirm 58,127 bei Fenster
51,51).

## Trägheit messen: latency

Ein Sensor für das Gefühl "es hängt", ohne tickende Zahlen auf dem Schirm.
Ein Prozess, viele Runden, keine Zeile je Runde, am Ende eine einzige:

    ./tes32.exe latency --in Outlook --interval 5 --minutes 30 --out latency.jsonl
    ./tes32.exe latency --pick pid:7200 --interval 10 --minutes 60 --out latency.jsonl
    ./tes32.exe latency --rounds 5 --interval 1 --out probe.jsonl

Jede Runde läuft den UIA-Baum des Zielfensters ab (Tiefe über --depth, Vorgabe 6)
und schreibt eine JSON-Zeile mit Uhrzeit, Fenstertitel, Prozessnummer, Knotenzahl
und Millisekunden. Ohne --in/--pick misst eine Runde die Fensterliste selbst, das
war der Ausreißer mit 3964 ms, der das Ticket ausgelöst hat.
Zum Schluss genau eine Zeile mit p50, p95, Maximum und Rundenzahl; ohne Ziel ist
das keine Dauerbeobachtung im Vordergrund.

Auswerten, auch zwei Läufe gegeneinander:

    python3 scripts/latency-report.py before.jsonl after.jsonl

Der Bericht nennt je Fenster Runden, p50, p95 und Maximum, die fünf Spitzen mit
Uhrzeit und beim Vergleich den Unterschied im Median.

Grenze: gemessen wird der UIA-Baum, nicht der Weg der Tastatureingabe. Ein Hook
für Tasten wäre ein eigener Schritt. Die erste Runde ist regelmäßig die
langsamste, weil der Cache noch kalt ist (gemessen 12.11.2026: 228 ms, danach
152 ms bei gleichem Fenster).

## Ereignisstrom: welche Eigenschaften gemeldet werden

Name, Value und ToggleState. Nur Name war zu wenig: Tippen in ein Feld ändert
Value, ein Haken ändert ToggleState, und beides blieb stumm (gemessen 12.11.2026
an einem tes-gui-Fenster: 0 Ereignisse beim Tippen, seit dem Abonnement von
30045 und 30086 kommen `property 30045: Edit "feld"` und
`property 30086: CheckBox "haken"`).

Ein Klick ist dagegen kein UIA-Ereignis. Wer mitloggen will, dass ein Knopf
gedrückt wurde, merkt es am Zustand (Fenster zu, Dialog, Feld geändert), nicht
am Klick selbst.

Der ganze Ablauf sieht dann so aus:

    [14:56:56] focus: Button "Speichern"
    [14:56:56] dialog appeared: "Möchten Sie die Änderungen an ... speichern?" [Speichern, Nicht speichern, Abbrechen]
    [14:57:03] focus: Button "Nicht speichern"
    [14:57:03] dialog gone: "Möchten Sie die Änderungen an ... speichern?"
    [14:57:03] window gone: "proben-mitschnitt.txt – Notepad"

## Geometrie im Baumdruck: --coords

    ./tes32.exe read --pick 2 --reading-order --coords

Hängt an jede Zeile Lage und Größe des Elements: [links,oben breitexhoehe].
Damit lässt sich die Lesereihenfolge gegen die wirkliche Lage prüfen; ohne
--coords zeigt der Ausdruck nur Namen.

## expand und collapse

Beide nennen ein Ziel, keine Änderung: --collapse auf einem schon zugeklappten
Eintrag meldet "already collapsed" statt zu scheitern. Die Zählweise ist dabei
gegenläufig - Expand ist 0, Collapse 1, der Zustand aber 0 = zugeklappt,
1 = aufgeklappt; danach richtet sich die Prüfung (gemessen 10.11.2026 an Word).

Grenze: Word zeichnet die Aufklappmenüs der Split-Buttons (Seitenränder,
Ausrichtung) nur bei aktivem Fenster. Im Hintergrund kippt zwar der gemeldete
Zustand, ein Menü erscheint aber nicht. expand taugt also für Bäume und
Kombinationsfelder, nicht zum Öffnen von Word-Menüs.

## Aufzeichnung: --act-log und --macro-from-log

Jede Aktion schreibt ihre Zeile als Text. Mit --act-log daneben auch als
JSON-Zeile, eine pro Aktion, angehängt, nie überschrieben:

    ./tes32.exe read --dialogs --press OK --act-log ~/.cache/tes/acts.jsonl

Das gilt auch für type, send-text, Aufträge an tes act (samt act() im
GUI-Skript) und dialogPress im Makro. Aufträge an die Browserseite heissen im
Protokoll browser-click, browser-type und browser-navigate; bei word-append und
excel-set fehlt der geschriebene Inhalt.

Eine Zeile trägt Zeit, Aktion, Ziel, Fenster, Prozess, Elementpfad, Stufe,
Ergebnis und Befund. Sie trägt keinen eingetippten Text (nur die Zeichenzahl),
keine Mausposition und keinen Feldinhalt: das Protokoll ist Beleg, nicht Kopie
des Bildschirms.

Aus dem Protokoll wird ein Makro:

    ./tes32.exe macro-from-log ~/.cache/tes/acts.jsonl --out neu.js
    ./tes32.exe macro aus-neu.js

Nur bestätigte Schritte kommen hinein, in ihrer Reihenfolge, jeder mit Fenster
und Ziel, und jeder mit zwei Zusicherungen: das Fenster muss vor dem Drücken da
sein, und wenn das Protokoll es verschwinden sah, nach dem Drücken weg sein.
Fehlt es, bricht das Makro ab, ohne zu drücken. Was nicht abspielbar ist, steht als Kommentar im Makro statt still zu
fehlen: Tippen (der Text wird nie protokolliert), Tastatureingaben und Aktionen,
für die es noch keine Makrofunktion gibt.

## Aufträge an den Aktor: tes act

`tes act` nimmt Aufträge als JSON-Zeilen von stdin, eine Antwortzeile je
Auftrag:

    printf '%s\n' '{"num":1,"action":"toggle","element":"Testhaken","window":"Buttonprobe"}' | ./tes32.exe act

Ein Auftrag kennt nur diese Schlüssel: num, action, element, window, value, yes,
depth. Im GUI-Skript kommt `then` dazu (eine Funktion, die die Antwort
bekommt, damit der Auftrag neben der Fensterschleife läuft); er geht nicht an
den Aktor. Jeder andere Schlüssel wird abgelehnt ("act: bad order: json: unknown
field ...") und nichts ausgeführt - seit 13.11.2026, weil ein gemeinter
Trockenlauf sonst wirklich gedrückt hätte (tes-ykb). Einen Trockenlauf-Schalter
gibt es im Auftrag nicht.

Aktionen im Fenster: toggle, select, expand, collapse, press, default, close.
Im Browser über CDP: navigate, click, type, text. Inhalt über COM: word-append,
excel-set. Antwort: verdict, finding, path, raised, ms, bei Fehlern error.
verdict ist confirmed, unverifiable, refused, notfound, ambiguous oder error.

Im Browser gelten dieselben Regeln wie im Fenster: click trifft nur den ganzen
sichtbaren Text, zwei Treffer sind ambiguous, folgenreiche Namen brauchen
"yes":true, und type schreibt nur mit "yes":true in Passwortfelder. confirmed heisst bei
click, dass sich Adresse oder Text der Seite danach geändert haben; sonst
lautet die Antwort unverifiable.

Gefunden wird wie im Bericht, also auch in eingebetteten Dialogen: passen
Fenster- und Dialogtitel nicht zusammen, sucht tes im eingebetteten Dialog und
prüft dessen Titel gegen den Fensterfilter (tes-gn3, gemessen 13.11.2026 am
Word-Druckdialog). Die Stufe entscheidet weiter über die Ausführung: folgenreiche
Namen wie Abbrechen oder Speichern bleiben "locked" und brauchen --yes, auch im
Dialog.

## Eigene Eingaben aufzeichnen: tes record

Stufe C zeichnet Martins Klicks und Tasten auf, nicht tes Aktionen. Nur
Fenster, deren Prozess und Titel auf der Erlaubnisliste stehen, werden gesehen;
Tasten kommen als Aktion ins Protokoll (Enter, Leertaste, Tab, Escape, Pfeile),
nie als Zeichen; in Passwortfeldern pausiert die Aufzeichnung.

    ./tes32.exe record --allow Notepad --for 30s --out ~/.cache/tes/record.jsonl

Die Datei hat dasselbe Zeilenformat wie --act-log (Stufe B), ein aufgezeichneter
Klick wird nach dem Lauf per UIA zum Element (Name, Rolle, Pfad). Aus ihr wird
mit macro-from-log ein Makro. Einzelheiten, Grenzen und der Abschaltweg stehen
in docs/aufzeichnung-stufe-c.md.

## Tippen: --type (strengste Stufe)

    ./tes32.exe type "Meier" --field "Name" --in "Tableprobe" --yes
    ./tes32.exe type "Meier" --field "Name" --in Word --dry-run   # nur prüfen
    ./tes32.exe type "Meier" --field "id:Body" --in Word --yes    # Feld über AutomationId

Tippen ist die strengste Stufe (stage type) und läuft nur über ValuePattern;
den Wert liest tes danach zurück und vergleicht ihn. Verweigert wird, ohne
Ausnahme und auch mit --yes:

- ein Feld ohne Namen oder ein Aufruf ohne benanntes Fenster (--in oder --pick)
- Passwortfelder (IsPassword der Elementeigenschaft)
- Feldnamen, die nach Geheimnis klingen (Passwort, Pin, Token, Schlüssel, API-Key)
- Felder ohne ValuePattern (dann wäre das Ergebnis nicht prüfbar)
- schreibgeschützte Felder, leerer Text, mehr als 2000 Zeichen

Der eingetippte Text erscheint nie in der Ausgabe, nur die Zeichenzahl, das
Feld, das Fenster und das Ergebnis. Ohne --dry-run verlangt jeder Aufruf --yes.

Ist der Name der einer Beschriftung, nimmt tes das Feld rechts daneben, wenn
genau eines in Frage kommt; bei mehreren Kandidaten wird verweigert. Ein Name
mit id: davor trifft die AutomationId statt des Namens.

Aus einem Makro: typeInto({field: "Name", text: "Meier", in: "Tableprobe",
yes: true}) liefert {field, window, chars, confirmed, finding}; eine Verweigerung
bricht das Makro mit einem Fehler ab.

## Tippen über die Tastatur: --send-text

Für Fenster ohne ValuePattern, vor allem Word-Dokumente:

    ./tes32.exe send-text "Hallo" --in "Dokument1 - Word" --yes
    ./tes32.exe send-text "Hallo" --in Notepad --dry-run --yes

--send-text geht über die Tastatur, deshalb gelten strengere Bedingungen als bei
--type:

- Das Fenster muss schon im Vordergrund sein. tes holt es nicht nach vorn,
  sondern verweigert und nennt das Fenster, das gerade vorn ist.
  Passen mehrere Fenster zum Namen, wird verweigert; ein genauer Titel geht vor.
  Wechselt beim Tippen das Fenster oder das Feld, hört tes sofort auf.
- Der Fokus darf nicht in einem Passwortfeld stehen (geprüft am
  Fensterstil und über UI Automation, also auch in WPF und im Browser).
- Das Fenster muss Text über TextPattern lesbar machen, sonst wäre das Ergebnis
  nicht prüfbar.
- Keine Steuerzeichen (Zeilenumbrüche brauchen einen eigenen Befehl), höchstens
  2000 Zeichen, immer --yes.

Getippt werden Unicode-Zeichen über SendInput, so wie NVDA es macht; Zeichen
außerhalb der Grundebene kommen als zwei Einheiten. Kontrolle: der Dokumenttext
wird vorher und nachher gelesen, mit Warteschleife (Word verarbeitet Tasten
verzögert); bestätigt ist es, wenn der Text um die Zeichenzahl gewachsen ist und
mit dem Getippten endet.

Aus einem Makro: typeKeys({text: "Hallo", in: "Dokument1 - Word", yes: true})
liefert {window, chars, added, confirmed, finding}.

Grenze: --type bleibt der geprüfte Weg und der Standard; --send-text ist der
einzige Weg in Dokumente, und er braucht den Vordergrund, den nur der Nutzer
herstellt.

## Lesereihenfolge

Der Dialogbericht liest in Lesereihenfolge, nicht in der Reihenfolge, in der der
Anbieter seine Elemente ausgibt. Die Regel:

- Elemente werden nach horizontaler Überlappung zu Spalten gruppiert (breite
  Elemente wie eine Fußzeile gehören zu keiner Spalte und stehen nach ihrer
  eigenen Position).
- Teilen zwei Spalten ihre Zeilen, ist es eine Tabelle: dann wird zeilenweise
  gelesen, links vor rechts. Das entspricht dem, was ein Mensch an einer
  Tabelle tut.
- Sonst wird eine Spalte von oben nach unten gelesen und die Spalten von links
  nach rechts.
- Elemente auf derselben Zeile werden mit 8 px Toleranz erkannt; auf einer
  Zeile steht das linke Element zuerst, also die Beschriftung vor ihrem Feld.

Der Baumausdruck folgt standardmäßig weiter der Anbieterreihenfolge; mit
--reading-order sortiert er die Geschwister nach derselben Regel:

    ./tes32.exe read --pick 10 --reading-order

Gemessen am 10.11.2026 mit scripts/windows-probes/columnprobe.ps1 (zwei
versetzte Spalten, rechte zuerst angelegt): Der Anbieter lieferte rechts vor
links, eine reine Sortierung nach oben/unten verschränkte beide Spalten
Zeile für Zeile. Mit der Regel kommt links eins bis vier, dann rechts eins bis
vier, dann die Fußzeile. Bei tableprobe.ps1 (gleiche Zeilen) bleibt es
zeilenweise: Beschriftung, Feld, nächste Zeile.

## Prüfbild eines Fensters: --shot

    ./tes32.exe shot [--in TITEL | --pick N] [--out PFAD] [--json]

Ein Bild, um zu prüfen, ob ein Dokument so aussieht wie erwartet. Kein
Steuerweg: Aktionen laufen über UIA, nie über Pixel.

Aufgenommen wird mit PrintWindow und PW_RENDERFULLCONTENT, das Fenster wird
dafür nicht nach vorn geholt. tes prüft danach, ob das Bild etwas trägt
(nicht leer, nicht einfarbig, nicht zu neun Zehnteln schwarz) und sagt es: "plausible" oder
"not plausible" mit Begründung. Ohne --out landet das Bild im temporären
Ordner des Windows-Benutzers; für ein Bild, das bleiben soll, einen Pfad nach
WSL geben.

Aus einem Makro: shot({in: "Word", out: "\\wsl.localhost\<distro>\root\bild.png"})
liefert dasselbe Ergebnis als Objekt (path, width, height, colors, plausible).

Gemessen am 10.11.2026: Word, Excel und eine WinForms-Probe liefern alle ein
brauchbares Bild (1295x767 für die Office-Fenster), der Rückfall über BitBlt
war nicht nötig.

## Vorgabeknopf im Bericht

Drei Quellen, in dieser Reihenfolge (seit 13.11.2026, tes-5xi):

1. Der Dialog selbst: DM_GETDEFID liefert die Knopfnummer, bei echten
   Dialogfenstern (#32770) verlässlich. Der Bericht markiert den Knopf mit
   dieser Nummer als "[default by dialog id]".
2. Der MSAA-Zustand STATE_SYSTEM_DEFAULT (0x100), gelesen über die alte
   Schicht: "[default by state]".
3. Die Namensliste OK, Ja, Yes, Übernehmen, Anwenden: "[default by name]".

Die erste Quelle ist die beste, weil sie den Dialog fragt statt zu raten. Words
eigene Dialoge (bosa_sdm_*) antworten nicht auf DM_GETDEFID und setzen das Bit
nicht; dort bleibt es beim Namen.

Gemessen am 10.11.2026 an einer MessageBox mit Vorgabe "Nein": Nein trägt
0x100 und wird erkannt, "Ja" trägt es nicht und wird nicht mehr fälschlich
markiert. Erneut gemessen am 13.11.2026 mit derselben Vorgabe: "Nein [default
by dialog id]", also über die Nummer des Dialogs - die Namensliste hätte hier
"Ja" gesagt. tes read --dialogs --press drückt genau diesen Knopf. --states zeigt den
Zustand jedes Knopfes zur Kontrolle.

## Ereignisse statt Polling: --events

    ./tes32.exe events --pick 2 60
    ./tes32.exe events --filter Fokusprobe --sink /pfad/events.jsonl 60

Mit --sink gehen die Ereignisse als JSON-Zeilen in eine Datei, die ein Agent
mitliest, statt selbst nach Dialogen zu suchen. Je Zeile ein Ereignis, sofort
geschrieben, keine Puffer:

    {"time":"2026-11-10T18:18:39+01:00","event":"dialog-appeared",
     "title":"Fokusprobe","pid":8932,"process":"powershell.exe",
     "class":"#32770","embedded":false,
     "text":["Testdialog aus dem Makro."],
     "buttons":[{"name":"OK","kind":"Button","default":true,"pattern":"press"}]}

    {"time":"...","event":"dialog-gone","title":"Fokusprobe","pid":8932,...}

Ereignisarten: dialog-appeared, dialog-gone, focus, structure, property.
Dialoge werden einmal pro Sekunde geprüft, alles andere kommt von UIA selbst.
Ohne --pick bleiben structure und property still (auf dem ganzen Desktop waren
es 252 Zeilen in 30 Sekunden Lärm); mit --pick auf ein Fenster kommen sie dazu.
--filter TEXT engt auf Titel oder Prozess ein und wirkt auf die Dialoge.

Die Datei wird angehängt, nie überschrieben; für Dauerbetrieb einen Pfad unter
~/.cache/tes/events/ nehmen und alte Dateien selbst entsorgen. tes
schreibt nie unter /mnt/c und rät keinen Pfad.


UIA kann Ereignisse melden, statt dass wir den Baum im Takt abfragen. Registriert
werden zwei Handler: Namensänderungen (UIA_PropertyChangedEventId 20001 mit
PropertyId 30005) und Strukturänderungen (20002) im Teilbaum des Fensters. Der
Rückruf ist ein Go-Objekt, das die COM-Schnittstellen IUIAutomationEventHandler und
IUIAutomationPropertyChangedEventHandler über syscall.NewCallback bedient.

Gemessen an der Taskleiste, 70 Sekunden:

    [15:46:13] Eigenschaft 30005: Button " TightVNC Service - 192.0.2.10, ..."
      ... 375 gleichlautende Ereignisse unterdrückt
    [15:47:00] Eigenschaft 30005: Button "Uhr 15:47 09.11.2026"
      ... 1 gleichlautende Ereignisse unterdrückt

555 Ereignisse in 70 Sekunden, die Uhr kam als Ereignis um 15:47:00, kein Polling.
Der ganze Tool-Aufruf dauerte genau die angefragten Sekunden.

Vier Dinge, die man dafür wissen muss:

- Ohne runtime.LockOSThread stürzt der Prozess ab, sobald mehrere Ereignisse kommen
  (Zugriffsverletzung in DispatchMessage). COM im STA verlangt, dass alle Aufrufe auf
  dem Thread bleiben, der CoInitializeEx gemacht hat; ohne die Sperre darf Go die
  Goroutine zwischen zwei Aufrufen auf einen anderen Thread legen. Das war der Fehler,
  der zuerst wie ein Provider-Problem aussah.
- Im Rückruf nichts lesen. Der Handler merkt das Element nur vor (AddRef), gelesen wird
  in der Hauptschleife. Fragen im Rückruf selbst führen bei Ereignis-Lawinen zum
  Absturz.
- Ereignisse kommen in Lawinen. Ein Taskleisten-Symbol (TightVNC) feuerte 375
  gleichlautende Namensänderungen in 70 Sekunden. Ohne Entdopplung ist die Ausgabe
  unbrauchbar; deshalb druckt das Werkzeug nur geänderte Werte und zählt die
  unterdrückten.
- Der Umfang entscheidet über die Ruhe. TreeScope_Subtree auf die Taskleiste heißt:
  alles, was dort blinkt. Auf ein Fenster oder ein Element begrenzt wird es ruhig.

## Grenzen

- Nur Windows. Gelesen wird über UIA und TextPattern, gehandelt über die Muster
  Invoke, Toggle, SelectionItem, ExpandCollapse, Window.Close, das Einfügen per
  ValuePattern, die alte Legacy-Schicht, COM für Word- und Excel-Inhalte und CDP
  für den Browser. Was es nicht gibt: Scrollen (kein ScrollPattern) und Ziehen
  und Ablegen. Tastatur an ein fremdes Fenster geht nur über --send-text, und
  das verlangt, dass das Fenster schon im Vordergrund ist; im Hintergrund tippt
  tes nur über ValuePattern, COM oder CDP.
- Der Toast-Zweig ist am 09.11.2026 gegen eine selbst ausgelöste Benachrichtigung
  geprüft: Titel und Text kommen vollständig aus dem Baum. Der Toast lebt nur wenige
  Sekunden; wer ihn lesen will, muss den Aufruf im selben Zug machen oder die
  ExpirationTime hochsetzen.
- Kein Umgang mit hängenden Providern außer der eigenen Zeitgrenze; agent-desktop
  prüft zusätzlich, ob das Fenster überhaupt noch Nachrichten verarbeitet.
- Die Bibliothek github.com/hnakamur/w32uiautomation ist von 2021 und deckt nur einen
  Teil der Schnittstellen ab; fehlende Methoden ruft uia_shim.go direkt über den
  Vtable-Zeiger auf.
- Keine Stale-Ref-Prüfung: ein Knoten, den ich halte, kann veralten, während ich den
  Baum abarbeite.

Nach jeder Aktion folgt eine Kontrolle: tes liest den Zustand nach (Haken,
auf/zu, Auswahl) und vergleicht die Fensterlage. Ausgabe "Kontrolle:
bestätigt ..." oder "Kontrolle: unbestätigt ...".

Makro: dialogPress("OK", "Titel") gibt { gedrueckt, bestaetigt, befund }
zurueck, damit das Makro den Erfolg pruefen kann statt ihn anzunehmen.
Beispiel: scripts/dialog-confirm.js

Bestätigungspolitik für Aktionen, fünf Stufen:
  free        Haken, Auswahl, Auf-/Zuklappen wirken sofort
  bound       Drücken, Schließen, Vordergrundaktion nur mit --in oder in Dialogen
  locked      Namen mit Folge (speichern, nicht speichern, löschen, senden,
              beenden, abbrechen)
              brauchen --yes, auch im Dialog
  background  Das Zielfenster liegt nicht vorn: tes versucht die Aktion zuerst
              über die alte Schicht (LegacyIAccessible), die das Element ändert,
              ohne das Fenster zu holen. Belegt am 10.11.2026 an einem Haken,
              einem Knopf (Zähler) und am OK eines Dialogs.
  type        Tippen, die strengste Stufe: nur mit benanntem Feld und Fenster,
              nie in Passwort- oder Geheimfelder, auch nicht mit --yes.
Hebt eine Aktion das Fenster doch nach vorn, meldet die Protokollzeile die
Stufe "disruptive" - das ist keine Eingangsstufe, sondern die Folge des
Hochholens.
Ablehnung: englischer Satz und Rückgabewert 3.

Bleibt die Wirkung im Hintergrund aus, oder bietet das Element die alte Schicht
nicht, führt der Weg nur mit Hochholen weiter und braucht --yes (Makro
{yes:true}). Das gilt auch für Haken, Auswahl, Auf-/Zuklappen und Drücken -
alle vier laufen über die alte Schicht im Hintergrund, solange das Element sie
anbietet.
--check NAME zeigt vorher Stufe und Entscheidung, ohne zu handeln.

## Sprache

Interna, Schalter, Meldungen und Programmausgaben sind Englisch. Die
Dokumentation hier darf gemischt sein.

## Version

tes ist ein Prototyp, und die Nummer sagt das: sie zählt wie bei akmesh in
0.0.N und meint keinen Reifegrad. `tes version` oder `tes --version` gibt die
Fassung aus, die beim Bauen aus der Datei `VERSION` gelesen wurde:

    $ ./tes32.exe version
    tes 0.0.11

Ein Bau ohne `VERSION` sagt `dev` und kann nicht als Auslieferung durchgehen.
Die Nummer steigt bei jedem Stand, der das Haus verlässt, und verspricht keine
Rückwärtskompatibilität.

## Lizenz

BSD-3-Clause, dieselbe wie bei remu, kuhl und akmesh; siehe `LICENSE`. Ein
ausgeliefertes Binary traegt die Hinweise seiner Abhaengigkeiten: `NOTICE`
nennt sie mit ihren festen Versionen und Copyright-Zeilen.

