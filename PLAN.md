# Ausbauplan chen

Stand: 9. November 2026. Die Reihenfolge folgt dem Nutzen, nicht der Technik.
Getestet wird durchgehend an der Timeline-Datei des Bazaarat-Projekts
(/root/ebenezer/TimelineBazaaratNEU-editiert.xlsx), lokal geöffnet als Kopie
unter C:\temp\chen-test, weil Excel Dateien von Netzwerkpfaden in die
geschützte Ansicht legt.

Grundregel für alles Folgende: chen liest und handelt nur, was ihm ausdrücklich
genannt wird. Es klickt nicht nach Koordinaten, es fotografiert nicht, und es
nimmt keinen Fokus, ohne ihn zurückzugeben.

## Sprache

Seit 09.11.2026 gilt: interne Namen, Schalter, Fehlermeldungen und alles, was
chen auf stdout und stderr ausgibt, ist Englisch. Vollzogen sind:

  - Ausgaben in allen Dateien (Text und stderr)
  - Bezeichner in den Go-Dateien (siehe Dateinamen confirmation.go, jsonoutput.go)
  - JSON-Schluessel: workbook, path, sheet, saved, range, cells, address, value,
    numberFormat, bold, fill, fontColor, dialog, buttons, texts, paragraph, font
  - Makro-API: dialogList, dialogPress, sleep, excelRange, excelSheets, wordDocument
  - Skripte: scripts/compare-sheet.sh, scripts/compare-ranges.sh,
    scripts/dialog-cleanup.js, scripts/dialog-confirm.js
  - Nutzungshilfe (--help)

Deutsch bleiben nur Daten: die Liste gefaehrlicher Knopfnamen in policy.go und
Klassennamen aus Windows (NUIDialog, XLMAIN, EXCEL7) sowie Werte, die Excel
selbst liefert (Standard, automatisch).

## Runde 2 - Kanten (10.11.2026)

Gefunden beim Durchprobieren der Binärdatei, nicht beim Lesen des Plans.
Reihenfolge nach Nutzen.

Erledigt am 10.11.2026
  1. Unbekannter Schalter. --version, --sink, --quatsch landeten als
     Fenstertitel in der Suche und meldeten "no window ... found". Jetzt:
     "unknown option: X", Nutzungshilfe, Rueckgabewert 2. Gilt auch fuer
     unbekannte Unteroptionen von --excel und --attrs.
  2. Stilles Ignorieren von --json. --excel --json ohne Bereich und
     --attrs --json druckten weiter Menschen-Text. Jetzt liefern beide JSON:
     --excel die aktive Zelle (workbook, path, sheet, saved, address, text,
     value, numberFormat, alignment, font, fill), --excel --sheets die
     Blattliste, --excel --names Anzahl und Liste, --attrs window, text und
     die Schriftmerkmale.
  3. --report mit fremden Schaltern. --report --press OK wurde stumm
     verschluckt. Jetzt nennt chen den Schalter und verweist auf
     --press NAME [--in TITEL], Rueckgabewert 2. Fuer depth und seconds
     nimmt --report Zahlen, alles andere wird abgelehnt.
  4. --version. Gibt "chen32 dev" aus; gesetzt beim Bauen mit
     -ldflags "-X main.buildVersion=...".
  5. Doppelte Ueberschrift in --attrs. Der Block heisst jetzt
     "font attributes:", die Merkmale darunter (font, size, weight, italic,
     subscript, superscript, strikethrough, underline).
  6. Doku-Drift. PLAN nannte die Makro-Verben noch deutsch, Stufe 4 fuehrte
     Word als offen, obwohl es fertig ist. Mitgezogen.
  7. Beim Umbau zwei echte Fehler gefunden und behoben:
     - Jeder Vergleich gegen "ja" war falsch, weil prop() "yes" liefert.
       Folge: "saved" stand immer auf false, "bold" ebenfalls, und die
       TextPattern-Verfuegbarkeit meldete immer einen Hinweis. Behoben,
       gegengeprueft an einer gespeicherten Datei (saved=true) und an einer
       Zelle mit farbiger Schrift.
     - colorFromNumber scheiterte an wissenschaftlicher Schreibweise
       (1.6777215e+07) und lieferte "#010000" statt "#FFFFFF".
  8. --sink PFAD (auch --sink=PFAD): die Ausgabe geht in eine Datei statt auf
     den Schirm, angehaengt mit einer Kopfzeile je Lauf, eine kurze Meldung auf
     stderr nennt die Datei. Gilt fuer alle Modi, gebaut fuer --watch,
     --events und --notifications. Belegt am 10.11.2026: Dialog offen,
     "--notifications --sink dialoge.log" schrieb Titel, Knoepfe und Text in
     die Datei und liess stdout leer; "--events Fokusprobe 6 --sink" fing
     beim Schliessen des Dialogs zwei Struktur-Ereignisse ab.

Offen
 13. Lesereihenfolge: gebaut am 10.11.2026 (Ticket chen-3pv, chen-hs7 und
     chen-hwb erledigt, chen-pdi erledigt, an einem echten
     mehrspaltigen Word-Dialog gemessen, Commit 6f6d5be). Messung an zwei Proben: Der Anbieter lieferte
     die rechte Spalte zuerst, eine reine Sortierung nach oben/unten
     verschraenkte beide Spalten. Regel: Spalten nach horizontaler Ueberlappung,
     Tabelle (geteilte Zeilen) zeilenweise, sonst Spalte fuer Spalte; breite
     Elemente nach eigener Position; 8 px Toleranz fuer dieselbe Zeile.
     Baumausdruck auf Wunsch mit --reading-order. Achtung: nextSibling gibt das
     Element frei, gesammelte Kinder duerfen nicht doppelt freigegeben werden.
 14. Bildvergleich zweier Aufnahmen (--shot --diff): Diskussion, Ticket chen-tpt
     mit den offenen Fragen als Kommentar. Bewusst kein Bauauftrag.
 10. --attrs mit markierter Auswahl: gemessen am 10.11.2026 (chen-ln0, Commit
     7a26319, gemischte Formate als "mixed" gemeldet). Abschnitts-Attribute
     (Einzuege, Ausrichtung) fehlen noch.
 11. erledigt am 10.11.2026: Vorgabeknopf ueber STATE_SYSTEM_DEFAULT (0x100),
     gelesen ueber LegacyIAccessible get_CurrentState (Methodenindex 8 nach dem
     mingw-Header). Erst wenn kein Knopf das Bit setzt, gilt die Namensliste.
     Die erste Annahme 0x10000 war falsch - das ist OFFSCREEN; die Messung an
     einer MessageBox mit Vorgabe "Nein" hat es gezeigt. Neu: --states zeigt
     den Zustand je Knopf, der Bericht nennt "by state" oder "by name".
 12. Kette Bericht und Handlung in einem Aufruf (report --press), nachdem
     Punkt 3 das stille Ignorieren abgestellt hat.

Erledigt aus dieser Liste
  9. Kommentare im Go-Code sind englisch (chen-ez9); es steht nur noch ein
     deutsches Plan-Zitat in makro.go, weil es ein Zitat ist.

## Aufzeichnung und Wiedergabe (Konzept, 10.11.2026)

Ziel: einen Vorgang aufzeichnen und spaeter wiederholen - nicht als
Tastenrekorder, sondern ueber das, was chen ohnehin sieht und prueft.

Warum nicht Tasten und Klicks: UIA sieht keine Tastendruecke, ein Rekorder auf
Tastenebene muesste Passwoerter, Chattexte und Titel mitlesen und beim
Abspielen Bilder und Koordinaten wiederfinden. Er ist genau dann kaputt, wenn
sich die Oberflaeche aendert. Aufgezeichnet wird deshalb die Bedeutung:
Elementname, Rolle, Fenster, Aktion, Ergebnis.

Stufe A - act-Zeilen (erledigt 10.11.2026)
  Jede Aktion schreibt eine Zeile in den Strom:
  act: press "OK" window="Fokusprobe" pid=16148 stage=disruptive
       result=confirmed path="[11] Dialog ... /Button" finding="window gone: Fokusprobe"
  result kennt confirmed, not confirmed, refused, dry-run und error. Damit ist
  auch die Ablehnung protokolliert, nicht nur die Tat. Ausgabe wie alles andere
  mit --sink in eine Datei.

Stufe B - Lesen statt abspielen (erledigt 10.11.2026, chen-5go mit chen-kbx,
  chen-spd, chen-66z, chen-vnl, chen-m4m; alle zu)
  Ein Agent liest das Protokoll und schreibt daraus ein kurzes Makro: die
  Schritte als dialogPress/press mit Zusicherung auf den Zielzustand. Kein
  neuer Abspielmotor noetig, die goja-Engine reicht. Das Protokoll ist Material,
  nicht Skript.

Stufe C - eigene Schritte aufzeichnen (erledigt 12.11.2026, chen-jtb mit chen-6l8,
  chen-udt, chen-05w, chen-7ek, chen-8oz; alle zu, Doku in
  docs/aufzeichnung-stufe-c.md)
  Nicht chens Aktionen, sondern Martins Klicks und Tasten. Dafuer braucht es
  einen Eingabehaken, der Treffer auf Elemente abbildet, dazu einen Filter fuer
  Persoenliches. Erst sinnvoll, wenn Textschreiben entschieden ist.

Der kuerzeste Pfad
  Das Protokoll haelt Zustand vorher und nachher. Ziel ist also der Endzustand,
  nicht die Schrittfolge. Was keinen Zustandswechsel bewirkt hat, war Umweg und
  faellt weg - Suchen, Wiederholungen, Ruecknahmen. Der Agent kann den Rest
  zusaetzlich straffen, weil er das Ziel direkt ansteuern darf.

Grenzen
  Kein Textschreiben: chen tippt nicht. Ein Vorgang mit Eingabe ist nur bis
  zum Feld aufzeichenbar.
  Persoenliches: Fenstertitel und Zellinhalte gehoeren nicht ungefiltert in ein
  Protokoll.
  Nicht deterministisch: fehlt ein Element, muss das Abspielen laut abbrechen
  statt zu raten.
  Politik: eine Aufzeichnung darf die Stufen nicht aushebeln. Ein
  aufgezeichnetes Loeschen braucht beim Abspielen wieder --yes.

## Stufe 1 - Aktionen (begonnen)

Ziel: der kleinste Satz von Handlungen, der die Fälle aus dem Alltag abdeckt.

Erledigt am 09.11.2026
  --press NAME    Knopf drücken, nur bei genau passendem Namen
  --toggle, --select, --expand, --collapse   ohne Tippen
  --close TITEL   Fenster schließen, Fokus bleibt
  --dry-run       zeigt vorher, was getroffen würde
  --in TITEL      Wirkung auf ein genanntes Fenster begrenzen
  Fokuswächter    merkt das Vordergrundfenster und gibt es zurück; belegt am
                  eigenen Testdialog und beim Schließen von Notepad
  Eingebettete Dialoge werden in --notifications erkannt (NUIDialog)

Offen
  Wie NVDA tippt (Quelle gelesen am 10.11.2026, /root/3rd/nvda, Zweig der
     laufenden Version, f62c980 vom 26.08.2026): NVDA schreibt nie ueber UIA,
     sondern schickt Tastaturereignisse an das Fenster, das gerade den Fokus hat.
     - source/brailleInput.py:402 sendChars() baut INPUT-Strukturen mit
       KEYEVENTF_UNICODE und ruft winUser.SendInput (source/winUser.py:776).
     - source/keyboardHandler.py:774 send() geht ueber winUser.keybd_event
       (source/winUser.py:603).
     - Ein SetValue auf ein UIA-ValuePattern gibt es in source/ nirgends; die
       Treffer sind Konfiguration und Registry. Auch nvdaHelper/ enthaelt weder
       SendInput noch keybd_event.
     - Word wird nur gelesen: source/NVDAObjects/UIA/wordDocument.py
       (WordDocumentTextInfo) und source/NVDAObjects/IAccessible/winword.py.
     - Nach dem Tippen vergleicht NVDA keinen Text; es meldet die Zeichen selbst
       (Kommentar zu #10569 in sendChars).
     - Ein Fenster nach vorn holen tut NVDA nicht: winUser.setForegroundWindow
       (source/winUser.py:554) wird nirgends aufgerufen; gesendet wird an
       api.getFocusObject().
     Folge fuer chen: NVDA loest das Word-Tippen nicht mit einer Schnittstelle,
     sondern tippt in den Fokus. Ein Tastaturweg in chen waere derselbe Weg:
     Fenster im Vordergrund, Unicode-Zeichen per SendInput, danach Kontrolle
     durch Lesen des Dokuments statt durch ValuePattern. Gebaut am 10.11.2026
     als --send-text und typeKeys (Ticket chen-jzl): Fenster muss vorn sein,
     Fokus nicht im Passwortfeld, Text vorher/nachher lesbar, SendInput mit
     Unicode-Einheiten, Kontrolle mit Warteschleife. Belegt: Absage bei nicht
     vorn liegendem Fenster; Einsetzen im Word-Dokument von Martin mitgelesen
     (10.11.2026) - das Nachlesen des Textes kam dabei nicht hinterher, deshalb
     bleibt die automatische Bestaetigung im Ticket als offener Punkt.
  ValuePattern (Text schreiben) - entschieden und gebaut am 10.11.2026,
     Ticket chen-raz: --type und typeInto, nur ueber ValuePattern, Wert wird
     zurueckgelesen, nie Passwort-/Geheimfelder, immer benanntes Feld und
     benanntes Fenster, immer --yes, nie Tastatureingabe
  Erledigt am 09.11.2026: Erfolgskontrolle nach jeder Aktion. chen liest den
Musterzustand vorher und nachher (Haken an/aus, auf/zu, ausgewaehlt) und
vergleicht die Fensterlage (Anzahl und Titel). Gemeldet wird
"Kontrolle: bestätigt - aus -> an" oder "Kontrolle: unbestätigt - ...".
Belegt an drei Faellen: Messagebox-Knopf (Fenster weg), Haken einer
WinForms-Probe (aus -> an, und zurueck), Knopf mit Wirkung nur im Fenster
(unbestätigt, weil aussen nichts sichtbar wird).
Grenze: eine Aenderung, die nur im Fensterinneren sichtbar ist (Text eines
Labels, Zaehler), erkennt die Kontrolle nicht - sie sagt dann ehrlich
"unbestätigt" statt Erfolg zu behaupten.

Erledigt: --patterns nennt die Muster eines Elements, --default ruft die
  Vordergrundaktion der alten Schicht (LegacyIAccessible) auf. Damit ist auch
  der Fall erklärt, der zuerst wie eine Lücke aussah: Excels Ansichts-Knöpfe
  bieten Toggle und LegacyIAccessible, kein Invoke.
  Zielbindung: --press nur innerhalb eines genannten Fensters oder Dialogs,
  damit ein gleichnamiger Knopf anderswo nicht getroffen wird
  Bestätigungspolitik: gebaut am 09.11.2026, drei Stufen nach Wirkung
    free    Haken, Auswahl, Auf- und Zuklappen wirken sofort
    bound   Drücken, Schließen und die Vordergrundaktion nur innerhalb eines
            genannten Fensters (--in) oder in einem Dialog
    locked  Namen mit Folge (speichern, löschen, senden, beenden, neu, nein,
            abbrechen) brauchen zusätzlich --yes
    disruptive  jede Aktion, deren Zielfenster nicht vorn ist: UIA holt es
            für die Aktion nach vorn, und das reißt den Blick weg. Braucht
            --yes, in Makros {yes:true} als dritter Parameter.
  Ablehnung endet mit Rückgabewert 3 und einem englischen Satz, was fehlt.
  Code und Ausgabe dieser Stufe sind englisch (policy.go), die älteren Texte
  folgen mit chen-9vd.

  Belegt am 09.11.2026 an der Buttonprobe und an zwei Dialogen:
    --toggle Testhaken            frei, bestätigt aus -> an
    --press Zählen               abgelehnt, stage bound, exit 3
    --press Zählen --in Buttonprobe   erlaubt, unbestätigt (Wirkung innen)
    --press Löschen --in ...     abgelehnt, stage locked
    --press Löschen --in ... --yes   erlaubt
    --press OK (Dialog, ohne --in)    abgelehnt, weil nicht vorn (disruptive)
    --press OK --yes                  erlaubt, bestätigt, Fenster weg
    Vordergrundfenster (Terminal)     erlaubt ohne --yes
    --check NAME [--in TITEL] zeigt die Stufe und die Entscheidung, ohne zu handeln

  Gemessen wird die Fensteridentität über Titel und Prozess, nicht über das
  Fensterhandles: bei Windows Terminal tragen Element und sichtbares Fenster
  verschiedene Handles (belegt 09.11.2026).

  Die Probenskripte in scripts/windows-probes schreiben deutsche Knopfnamen
  mit echten Umlauten und brauchen dafür ein UTF-8-BOM, sonst liest
  PowerShell 5 das Skript als ANSI und der Name kommt verstümmelt im Baum an.
  Rückmeldung: nach dem Drücken prüfen, ob die erwartete Änderung eingetreten
  ist (Dialog weg, Zelle anders), statt Erfolg anzunehmen

Testfälle
  1. Testdialog (PowerShell-MessageBox) mit OK schließen - bestanden
  2. Excel-Dialog mit NetUIButton (Office-Dialog) - bestanden am 09.11.2026:
     "Nein" auf "Möchten Sie eine neue Instanz von Excel starten?" wurde
     gedrueckt, Fokus kam zurueck (0xa0b68 vorher wie nachher)
  3. Fall GuardX nachstellen: Fenster ohne Schaltfläche über WindowPattern.Close
     - bestanden am 09.11.2026 mit scripts/windows-probes/borderless.ps1: ein
     WinForms-Fenster ohne Rand, ohne Titelleiste und ohne Knopf im Baum.
     chen --close "Probe ohne Rand" schloss es ueber WindowPattern.Close,
     Kontrolle: bestätigt - Fenster weg: Probe ohne Rand.

## Aktionen ohne Vordergrund (Untersuchung, 10.11.2026)

Anlass: jede Aktion auf ein Fenster, das nicht vorn ist, gilt heute als
disruptiv und braucht --yes. Gefragt ist, wie viel davon wirklich nötig ist.

Kernbefund: chen setzt den Vordergrund nie selbst. Es gibt keinen
SetForegroundWindow-Aufruf vor einer Aktion (actions.go, modeClose,
dialogPress). Der Sprung nach vorn kommt vom Anbieter des Elements, also
davon, wie das Zielprogramm sein Muster umsetzt. Die Politik prüft dagegen
nur "ist das Zielfenster vorn?" und straft jedes Muster gleich (policy.go:87).

Belegt ist der Sprung an genau einem Fall: Office-Dialog mit NetUIButton,
09.11.2026. Alles andere ist ungemessen; die Pauschalregel ist eine
Verallgemeinerung aus diesem einen Fall.

Je Aktion, mit Erwartung (Hypothese, nicht Beleg):

  --close, WindowPattern.Close
    Der Anbieter schickt WM_CLOSE an das Fenster. Kein Aktivierungspfad.
    Erwartung: geht im Hintergrund.
    Nebenbefund: modeClose fragt die Politik überhaupt nicht
    (actions.go:284-334) und schließt Hintergrundfenster schon heute ohne
    --yes. Das widerspricht der Doku, die Schließen als "bound" führt.

  --toggle, TogglePattern
    Der Anbieter schickt BM_CLICK oder eine WM_COMMAND-Nachricht. Der
    Fokus ist dafür nicht nötig.

  --select, SelectionItemPattern
    Der Anbieter setzt die Auswahl. Möglich, dass manche Anwendungen dabei
    das Element ins Sichtfeld holen oder das Fenster aktivieren.

  --expand / --collapse, ExpandCollapsePattern
    Reine Zustandsänderung des Elements.

  --press, InvokePattern
    Anbieterabhängig: Office holt belegt nach vorn, ein Win32-Knopf über
    BM_CLICK eher nicht, WinUI-, Electron- und Terminal-Oberflächen oft.

  --default, LegacyIAccessible.DoDefaultAction
    Am ehesten fokusabhängig, weil alte Pfade Access-Keys und Klicks
    nachahmen.

Zweiter Punkt, der oft verwechselt wird: "nicht vorn" ist nicht dasselbe wie
"minimiert". Ein minimiertes Fenster liefert häufig gar keinen Baum, ein
verdecktes schon. Die richtige Vorbedingung für eine Aktion im Hintergrund
wäre "sichtbar und nicht minimiert", nicht "im Vordergrund".

Vorschlag, Messung zuerst:

  1. Messen an den eigenen Proben, Terminal bleibt vorn:
       buttonprobe.ps1 starten, dann aus dem Terminal
       --toggle Testhaken, --press Zählen, --press Fertig, --close Buttonprobe
       borderless.ps1 für WindowPattern.Close auf ein Fenster ohne Knopf
     chen gibt bei jeder Aktion "done. foreground was 0x..., now 0x..." aus;
     gleiche Handles heißen: nicht nach vorn geholt. Dazu die
     Bestätigungszeile, die zeigt, ob die Wirkung eingetreten ist.
  2. Politik nach Muster statt pauschal: ohne --yes freigeben, was in der
     Messung den Vordergrund nicht bewegt hat; --yes bleibt für belegte
     Hochzieher (Office NetUIButton) und für die alte Schicht.
  3. Netz darunter: nach jeder Aktion prüfen, ob der Vordergrund gewechselt
     hat, sofort zurückholen und in der act-Zeile "raised" vermerken. Dann
     kostet eine falsche Einschätzung einen kurzen Sprung, keinen verlorenen
     Tastendruck.
  4. Makro mitziehen: dialogPress trägt dieselbe pauschale Sperre
     (makro.go:218).

Alternative ohne Vorabwissen: jede Aktion erst im Hintergrund versuchen, den
Fokuswächter enger stellen (50 ms statt 250 ms Takt) und einen Wechsel
protokollieren. Dann entscheidet die Messung im Betrieb statt einer Stufe vorab.

### Gemessen am 10.11.2026

Aufbau: Probefenster im Hintergrund, das Terminal blieb vorn; chen nennt bei
jeder Aktion "foreground was ..., now ...", gleiche Handles heißen "nicht
geholt". Neue Proben: treeprobe.ps1 (Liste und Baum), menuprobe.ps1
(Menüleiste), choiceprobe.ps1 (Auswahlfeld und Liste); buttonprobe.ps1 hat
jetzt ein Label mit dem Hakenzustand.

  Aktion                Muster              Vordergrund     Wirkung
  --toggle Testhaken    Toggle              ging nach vorn  off -> on, dann on -> off
  --press Zählen        Invoke              ging nach vorn  Zähler 0 -> 2
  --select Wahl A       SelectionItem       ging nach vorn  bestätigt (Zustand falsch gelesen)
  --default Testhaken   LegacyIAccessible   blieb vorn      haken False -> True
  --default Zählen      LegacyIAccessible   blieb vorn      Zähler 0 -> 1
  --default Öffnen      LegacyIAccessible   blieb vorn      Dropdown "Farbe" erschien
  --close               WindowPattern       blieb vorn      Fenster weg (3 Fenster)
  --expand/-collapse    ExpandCollapse      nicht gemessen  WinForms bietet das Muster nicht an

Befund: im Hintergrund gehen Toggle, Invoke und Auswahl über die alte Schicht,
ohne das Fenster zu holen; dasselbe über das moderne Muster holt es bei
WinForms nach vorn. Schließen holt nie nach vorn. Expand und Collapse sind
offen, die WinForms-Proben bieten das Muster nicht; dafür braucht es Office
oder eine UWP-Oberfläche.

Folgen für den Umbau (umgesetzt am 10.11.2026):

  - Hintergrundpfad: ist das Zielfenster nicht vorn, versucht chen dieselbe
    Aktion über LegacyIAccessible.DoDefaultAction und prüft die Wirkung. Die
    act-Zeile nennt "via legacy layer". Erst wenn keine Wirkung eintritt, läuft
    das Muster mit Hochholen, und das braucht --yes. Makro dialogPress zieht
    mit. Belegt: Haken im Hintergrund umgeschaltet, Knopf gedrückt (Zähler 0
    auf 1), Dialog-OK gedrückt ("window gone"), Vordergrund blieb jedes Mal das
    Terminal, ohne --yes.
  - Kontrolle nicht am Muster festmachen: erledigt, der Zustand wird typrichtig
    gelesen (chen-e6q), deshalb meldet der Legacy-Weg jetzt "off -> on".
  - Auswahl läuft ebenfalls: die alte Schicht hat Select an erster Stelle der
    Schnittstelle (Flag SELFLAG_TAKESELECTION = 2), DoDefaultAction an zweiter,
    belegt im mingw-w64-Header uiautomationclient.h. Ein früherer Versuch mit
    Index 2 traf SetValue und ließ chen abstürzen - geratene Indizes sind
    tabu, der Header ist die Quelle. Belegt: dreimal "not selected ->
    selected (legacy layer)", Vordergrund blieb das Terminal.
  - Ein Knopf, der nur im Fenster wirkt, lässt sich nicht bestätigen und meldet
    ehrlich "not confirmed (legacy layer, no readable state)".
  - Restrisiko unverändert: bei Menüs, Baumknoten und alten Anwendungen kann
    die alte Schicht Fokus brauchen; die Erfolgskontrolle bleibt Pflicht, --yes
    bleibt der Rückfall.

Drei Fehler fielen beim Messen auf (eigene Tickets):

  - Fokuswiederherstellung scheiterte dreimal, wenn das Terminal zurückkommen
    sollte; das Fenster blieb auf dem Ziel. Der Wächter sagt es, aber das Netz
    ist nicht verlässlich.
  - --select meldet "confirmed - not selected -> not selected": der
    Auswahlzustand wird falsch gelesen (Bool-Wert als Zahl).
  - --close meldete einmal Erfolg, weil während der Kontrolle ein fremdes
    Fenster ("Programmumschaltung") verschwand, das Ziel aber blieb.

### Fokus zurückholen (gelöst am 10.11.2026)

Gemessen mit einem Debug-Schalter (CHEN_DEBUG_RESTORE=1), der die Rückgabewerte
der Windows-Aufrufe ausgibt:

  SetForegroundWindow                     Rückgabe 0, GetLastError sagt "success"
  AttachThreadInput an den Vordergrund-   Rückgabe 0 (hilft nicht)
  Thread, dann SetForegroundWindow
  synthetischer Alt-Tastendruck, dann     Rückgabe 1, Fenster kam zurück
  SetForegroundWindow

Also: nicht die Sperrzeit und nicht die Reihenfolge war das Problem, sondern
Windows verweigert den Vordergrundwechsel, bis der Prozess als Eingabe-Eigner
gilt. Ein Alt-Tastendruck (keybd_event, VK_MENU) verschafft ihm das.

chen versucht in dieser Reihenfolge (SetForegroundWindow, Attach an den
Vordergrund-Thread, Alt plus SetForegroundWindow, SwitchToThisWindow) und
wiederholt das bis zu zwei Sekunden, weil die Zielanwendung den Fokus nach dem
Aufruf noch einmal holt. Der Wächter beobachtet den Wechsel bis zu 800 ms;
vorher schlief er blind 250 ms und prüfte einmal.

Belegt: zehn Aktionen (5x select, 3x toggle, 2x press) auf verdeckte Fenster,
danach war der Vordergrund zehnmal wieder das Terminal. Vorher scheiterte
select dreimal hintereinander.

Nebenwirkung, bewusst in Kauf genommen: der Alt-Tastendruck geht an das gerade
vordere Fenster; er öffnet dort höchstens kurz die Menüleiste.

## Qualitätskontrolle per Bild (Idee, 10.11.2026)

Frage: sieht das Word-Dokument wirklich so aus, wie es soll? Ein Bild eines
einzelnen Fensters beantwortet das, ohne dass ein Mensch hinschaut. Das ist
kein Steuerweg - Aktionen laufen weiter über UIA, nie über Pixel.

Vorgabe von Martin (10.11.2026): der Aufruf muss auch aus goja gehen, also als
Makro-Funktion shot({in|pick, out}) mit demselben Rückgabewert wie die
Kommandozeile (Pfad, Breite, Höhe, plausibel ja/nein). Sonst wäre das Prüfbild
in einem Makro-Lauf nicht zu gebrauchen.

Geplant: chen32.exe --shot [--in TITEL | --pick N] [--out PFAD] [--json]
  - Ziel ist genau ein Fenster, per demselben Trefferweg wie die Aktionen.
  - Ausgabe als PNG (Go-Bildpaket, keine Fremdbibliothek), Standardname
    mit Fenstertitel und Zeitstempel unter /root/.hermes/cache/shots/.
  - Aufnahme über PrintWindow mit PW_RENDERFULLCONTENT (2): holt das Fenster
    auch dann, wenn es verdeckt ist. Gemessen am 10.11.2026: Word, Excel und
    eine WinForms-Probe liefern alle ein vollständiges Bild (1295x767), auch
    ohne dass das Fenster vorn stand. Die erwartete Grenze bei Office trat
    nicht auf; der BitBlt-Rückfall bleibt deshalb ungebaut, bis ein Fall ihn
    verlangt.
  - Die Kopfdaten des Bitmap (BITMAPINFOHEADER) müssen 40 Bytes haben: size,
    width, height (32 Bit), planes und bitCount (16 Bit), dann 6 mal 32 Bit.
    Mit falschem Aufbau scheitert CreateDIBSection mit einer Größe von 44.
  - Rückfall erst danach: Fenster nach vorn holen und den Bildschirmauschnitt
    kopieren (BitBlt). Das braucht den Vordergrund, also --yes, und ist damit
    ausdrücklich der schlechtere Weg.
  - Kontrolle im Befehl selbst: Bild nicht leer, nicht einfarbig, Größe passt
    zum Fenster. Gemeldet wird Pfad, Maße und ob der Inhalt plausibel ist.
  - Vergleich zweier Aufnahmen (--shot --diff ALT) als späterer Ausbau: gleiche
    Maße und gleicher Inhalt heißt unverändert.

Damit gilt weiter: "Screenshots als Grundlage" bleibt draußen - das Bild ist
Ergebnis einer Prüfung, nicht Eingabe einer Aktion.

## Aufzeichnung Stufe B, Stand 10.11.2026

Das Aktionsprotokoll traegt jetzt eine JSON-Zeile je Aktion (--act-log PFAD,
actlog.go): Zeit, Aktion, Ziel, Fenster, Prozess, Elementpfad, Stufe, Ergebnis,
Befund. Bewusst nicht darin: eingetippter Text (nur Zeichenzahl), Mausposition,
Feldinhalte.
Aus dem Protokoll baut --macro-from-log PFAD [--out DATEI] ein Makro
(macrogen.go): nur Schritte mit Ergebnis "confirmed", in Reihenfolge, als
dialogPress(Ziel, Fenster) mit Zeit und Befund als Kommentar. Was nicht
abspielbar ist, steht als Kommentar im Makro - Tippen (Text wird nie
protokolliert), Tastatureingaben, und Aktionen ohne Makrofunktion (toggle,
select, expand, collapse, close).
Belegt ohne jedes Fenster: Aktionszeile mit --act-log geschrieben (Probelauf an
einem Knopf, --dry-run), Makro aus einer Beispielliste erzeugt (5 Zeilen: 2
bestaetigt, 1 verweigert, 1 Tippen, 1 toggle), Ausgabe als Datei, und das
erzeugte Makro laeuft an - es scheitert erwartungsgemaess am ersten
dialogPress, weil der Dialog nicht offen ist.
Zusicherungen (chen-66z, gebaut am 10.11.2026): jeder Schritt bekommt zwei
assert: der Dialog ist vor dem Druecken da, und war er laut Protokoll danach
verschwunden, ist er danach weg. Belegt: das erzeugte Makro bricht bei
fehlendem Dialog vor dem Druecken ab ("assert: step 1: dialog in Fokusprobe
missing before pressing OK") - es wird nichts gedrueckt.
Ende-zu-Ende belegt (chen-vnl, 10.11.2026): Probe-Dialog Fokusprobe geoeffnet,
--report --press OK mit --act-log aufgezeichnet (eine bestaetigte Zeile,
"gone: Fokusprobe"), per --macro-from-log das Makro erzeugt, Dialog neu geoeffnet
(neue Prozessnummer 1948 statt 17320), Makro laufen lassen: erster assert fand
den Dialog, dialogPress drueckte ueber die Legacy-Schicht, zweiter assert fand
ihn nicht mehr, Fenster weg, Vordergrund blieb beim Terminal. Gegenprobe ohne
Dialog: das Makro bricht am ersten assert ab und drueckt nichts.
chen-m4m ist geschlossen: die Grenzen stehen im naechsten Abschnitt.

### Was das Protokoll traegt und was nicht (chen-m4m, 10.11.2026)

Traegt: Aktion, Ziel, Fenster, Prozessnummer, Elementpfad, Stufe, Ergebnis,
Befund, Zeit. Aus diesen Feldern laesst sich ein Schritt wiederholen und
pruefen.
Traegt nicht, mit Absicht:
- eingetippten Text, nur die Zeichenzahl. Ein Protokoll, das Passwoerter oder
  Adressen mitschreibt, waere eine zweite Kopie des Bildschirms.
- Feldinhalte und Dokumenttext. Der Befund nennt hoechstens "Wert geaendert".
- Mausposition und Scrollposition.
- Zeitabstaende als Takt. Die Zeit steht da, aber das Makro wartet nicht
  darauf; es prueft Zustaende.
- Schritte, die kein Ergebnis hatten. Verweigerte und wirkungslose Aktionen
  stehen im Protokoll, kommen aber nicht ins Makro.
Folge fuer den Nutzer: ein Makro aus dem Protokoll ist eine Folge von
Zusicherungen und Druecken, kein Film. Was ein Mensch mit der Maus oder der
Tastatur gemacht hat, ist darin nicht enthalten - dafuer gibt es seit
12.11.2026 Stufe C (chen record, docs/aufzeichnung-stufe-c.md).

## Aufzeichnung Stufe C: Umfang und Datenschutz (entschieden und gebaut, chen-6l8)

Stufe C zeichnet eigene Klicks und Tasten auf. Der Eingabehaken ist global im
Prozess, deshalb entscheidet nicht der Haken, sondern der Filter davor. So gebaut (der
Text darunter ist der Entwurf, an den sich der Bau haelt):

Erlaubnisliste statt Weltblick
- Aufgezeichnet wird nur, was in Fenstern passiert, deren Prozess und Titel auf
  einer Erlaubnisliste stehen (Vorgabe: die Fenster, die chen ohnehin bedient).
- Alles andere wird verworfen, bevor es ins Protokoll kommt. Der Haken laeuft
  nur, solange die Aufzeichnung laeuft, und die beginnt und endet auf
  ausdruecklichen Befehl, mit sichtbarem Hinweis.

Tasten als Aktion, nicht als Zeichen
- Ein Klick wird ueber ElementFromPoint auf ein UIA-Element abgebildet; im
  Protokoll steht das Element, nicht die Koordinate.
- Ist kein Element lesbar, steht die Koordinate da, ausdruecklich als
  "unbrauchbar" markiert. Sie wird nie zum Steuerweg.
- Tasten werden als Aktion auf dem fokussierten Element vermerkt (Enter,
  Leertaste, Tab als "navigate"), nicht als Zeichenstrom. Getippter Text bleibt
  aussen vor: er ist Inhalt, nicht Aktion.

Was nie aufgezeichnet wird
- Passwortfelder (IsPassword) und Feldnamen, die nach Geheimnis klingen: die
  ganze Aufzeichnung pausiert, solange der Fokus dort steht.
- Zwischenablage: kein Lesen, kein Schreiben, kein Verfolgen.
- Bildschirminhalte: keine Screenshots waehrend der Aufzeichnung.
- Fenster ohne Titel und Fenster ausserhalb der Erlaubnisliste.

Protokoll und Ablage
- Gleiches Format wie Stufe B, Zusatzfeld source: "chen" oder "human". Ein
  Makro aus gemischten Quellen ist damit erklaerbar.
- Ablage nur auf ausdruecklich genanntem Pfad, nie automatisch im Repo.
- Eine Datei, Klartext, loeschbar; keine stillen Kopien.

Entschieden am 10.11.2026 (Martins Auftrag: "nimm deine Empfehlungen")
- Erlaubnisliste nach Prozess und Titel genuegt. Kein zweites Bestaetigen je
  Start: wer die Aufzeichnung startet, hat sie schon gewollt; ein zweiter Dialog
  wird weggeklickt und schuetzt nichts.
- Tasten werden als Aktion auf dem fokussierten Element aufgezeichnet (Enter,
  Leertaste, Tab als "navigate"), nie als Zeichenstrom. Grund: die Aktion ist
  wiederholbar, der Zeichenstrom ist Inhalt.
- Loeschen bleibt Handarbeit. Ein Programm, das sein eigenes Protokoll
  wegwirft, nimmt die Spur, an der man einen Fehler nachvollziehen kann.

## Aufzeichnung Stufe C: Stand nach dem Eingabehaken (12.11.2026)

`chen record --allow TEXT --for 30s --out datei.jsonl` (Commit 96087ae) zeichnet
Klicks und Aktions-Tasten auf. Gemessen an der Buttonprobe: Tasten kommen als
Aktion mit Element und Fenster an, getippter Text nicht, nicht erlaubte Fenster
werden verworfen (der Terminal blieb aussen vor). Der Mausweg ist seit 23:13 ebenfalls belegt: ein
Klick auf den Knopf Zaehlen steht mit Element und Fenster im Protokoll, und der
Zaehler der Probe sprang von 1 auf 2. Die Fehlschlaege davor kamen von der
Bildschirmskalierung: 150 Prozent, PowerShell rechnet in virtuellen Pixeln, chen
und der Haken in echten, Faktor glatt 1,5. Seit 23:25 wird jede Klickkoordinate nach dem
Lauf ueber ElementFromPoint zum Element (Name, Rolle, Pfad), unlesbare Treffer
bleiben als markierte Koordinate stehen (chen-05w). Details in chen-udt und
chen-05w. Seit 23:57 schreibt die Aufzeichnung dasselbe Zeilenformat wie Stufe B (Zeit als
RFC3339, Aktion, Ziel, Fenster, Prozess, Pfad, Stufe, Ergebnis, Befund) plus
source, key, role, x, y, ms; Enter und Leertaste werden press, Tab und Pfeile
navigate. Der Generator baut daraus ein lauffaehiges Makro: gemessen, Zaehler der
Buttonprobe 2 -> 3 (chen-7ek). Offen bleibt, dass die Wirkungspruefung des
Generators fuer Klicks die Fenstermenge vergleicht - das meldet einen falschen
Verdacht, gedrueckt wird trotzdem.

## Lesereihenfolge an echtem Office-Dialog (chen-pdi, 10.11.2026)

Gemessen am Word-Dialog Seite einrichten (Klasse bosa_sdm_msword, Kindfenster
im Word-Fenster), mit --coords gelesen:

  Text "Oben:"   [435,164]  Spinner [513,161]  Feld [514,163]
  Text "Unten:"  [642,164]  Spinner [757,161]  Feld [758,163]
  Text "Links:"  [435,189]  Spinner [513,185]  Feld [514,187]
  Text "Rechts:" [642,189]  Spinner [757,185]  Feld [758,187]
  Text "Bundsteg:" [435,214] Spinner [513,211] Feld [514,213]
  Text "Bundstegposition:" [642,214] ComboBox [757,210]

Das sind drei Zeilen mit je zwei Paaren: links Oben/Unten, rechts Links/Rechts.
Die Lesereihenfolge liefert genau das, Zeile fuer Zeile von links nach rechts,
jede Beschriftung vor ihrem Feld. Die Baumreihenfolge haette erst alle Texte und
dann alle Felder gebracht - unbrauchbar.
Nebenbei behoben: der Dialogbericht uebersah solche Kindfenster ganz ("no dialog
open" bei offenem Dialog), nannte Felder "RichEdit Control" und zeigte
Beschriftungen doppelt. Jetzt: Dialog wird gefunden, Felder heissen wie ihre
Beschriftung, Doppelte fallen weg.
Grenze der Probe: der Dialog stand nur im Baum, im Bild war er nicht sichtbar
(PrintWindow zeigte das Dokument). Die Lage stammt aus UIA, nicht aus dem Auge.

### expand und collapse an Word (gemessen 10.11.2026)

--expand und --collapse treffen den Split-Button Seitenränder und aendern seinen
Zustand (collapsed <-> expanded, ueber die Legacy-Schicht, ohne Vordergrund).
Aber: das Aufklappmenue bleibt im Hintergrund nicht offen, im Bild war danach
kein Menue zu sehen. Und der Befund nennt die Richtung verkehrt herum ("collapse
... collapsed -> expanded"). Beides steht als Ticket offen; fuer den Alltag
taugt expand vorerst nicht, um ein Menue zu oeffnen.

## Bildvergleich: erste Messungen (11.11.2026, chen-tpt)

Zweck (Martins Klarstellung, 11.11.2026): nicht "sind zwei Fenster identisch",
sondern beim Umbau eines Word-Dokuments von direkter Formatierung auf Vorlagen
nach jedem Schritt pruefen, ob es noch aussieht wie gewollt. Die Grundlinie ist
also der vorige Schritt, nicht ein Bild von gestern. Das Vergleichsauge soll
nennen, welche Stellen sich bewegt haben; hinsehen muss am Ende der Agent.

Gemessen mit scripts/shot-diff.py (Kacheln 16 px, Schwelle mittlere
Farbabweichung 8 von 255):

- Word, ruhiges Fenster, fuenf Aufnahmen hintereinander: bildgleich (gleiche
  Pruefsumme, null abweichende Pixel). PrintWindow liefert also reproduzierbar.
- Word, Fenster mit Fokus, fuenf Aufnahmen: ebenfalls bildgleich. Zwischen zwei
  Serien war jedoch die Schreibmarke sichtbar: eine Linie 1 px breit, 50 px hoch
  (x 488, y 446-495). Sie liegt unter der Kachelschwelle, kostet aber einen
  Befund, wenn eine Kachel ohnehin knapp darunter liegt.
- Excel, fuenf Aufnahmen: drei gleich, zwei mit genau einem abweichenden Pixel
  (339,278). Auf Kachelebene verschwindet das (Schwelle greift).
- Word, zwei Dokumente mit einer absichtlich fett gesetzten Stelle: auf das
  ganze Fenster gerechnet 7 Regionen, 1,9 % der Flaeche - darunter Titelzeile und
  Statuszeile, die sich immer unterscheiden. Auf den Dokumentkoerper beschnitten
  (Rechteck aus --pick --coords: [223,290 816x440]) blieben 6 Regionen, 0,7 %.

Der wichtigste Befund: verglichen wird nur, was im Fenster sichtbar ist. Der
geaenderte Satz lag unterhalb der Seitenkante; im Differenzbild erschien statt
seiner nur eine umgebrochene Zeile am unteren Rand. Ein Vergleich "nach jedem
Schritt" muss also festlegen, was sichtbar ist: gleicher Zoom, gleiche
Scrollposition, oder ein Durchgang Seite fuer Seite. Sonst meldet er "keine
Unterschiede", obwohl sich die halbe Seite geaendert hat.

Umgesetzt (11.11.2026): --shot --diff
- Der Vergleich sitzt jetzt in chen (shotdiff.go), der Python-Prototyp ist
  geloescht: zwei Fassungen derselben Regel laufen sonst auseinander.
- Jede Aufnahme schreibt eine Notiz neben das Bild (Groesse, Lage des
  Dokumentkoerpers). Ohne sie waere ein spaeterer Vergleich blind, weil das
  Fenster dann meist geschlossen ist.
- Geschnitten wird auf den Dokumentkoerper: in Word das Element mit der Kennung
  "Body" (das Eltern-Element traegt denselben Text, ist aber 1263x552 statt
  816x440 und damit zu gross), sonst der groesste Textbereich.
- Gemessen: dasselbe Fenster gegen sich selbst ergibt "keine Unterschiede";
  zwei Staende mit einer geaenderten Stelle ergeben eine Region mit 3,6 Prozent
  der Flaeche, oben beginnend bei y=304. Rueckgabewerte 0 gleich, 1 anders,
  2 nicht vergleichbar, 3 Aufnahme gescheitert.
- Grenze bleibt: nur das Sichtbare wird verglichen.

Zoom nicht von selbst einstellen (gemessen 11.11.2026, 0:40)
- Der Zoom-Dialog von Word ist lesbar ("Ganze Seite" als RadioButton), aber
  chen bekommt ihn nicht bedient: --select auf den RadioButton scheitert mit
  HRESULT 0x80020003 (Mitglied nicht gefunden), und bei zwei offenen Dokumenten
  meldet die Suche den RadioButton im falschen Word-Fenster. Ergebnis: der Zoom
  blieb bei 100 Prozent, "Ganze Seite" kam nicht zustande.
- Folge fuer den Entwurf: den sichtbaren Ausschnitt stellt der Aufrufer her
  (Agent oder Martin von Hand), chen macht nur die Aufnahme. Oder es wird
  seitenweise verglichen, mit dem, was im Fenster steht.

Machbarkeit gemessen (11.11.2026, umgesetzt in formats.go)
- --formats listet jeden Absatz mit Textanfang, Lage, Schrift, Groesse, fett,
  kursiv, unterstrichen, Zeilenabstand und dem Namen der Formatvorlage.
- Der Vorlagenname ist da: Attribut 40033 liefert "Ueberschrift 1",
  "Ueberschrift 2", "Standard" (gemessen an einem Dokument mit echten
  Vorlagen). Attribut 40034 ist die numerische Kennung.
- Zeilenabstand kommt als Text (40040, "Einfach").
- Ausrichtung, Einzug und Absatzabstaende gibt Word NICHT als Attribut: bei
  links, zentriert und rechts gesetzten Absaetzen sind die Werte identisch.
  Sie sind aber an der Lage ablesbar, denn GetBoundingRectangles liefert je
  Zeile links, oben, Breite, Hoehe (nicht rechts/unten - der erste Versuch
  rechnete falsch und ergab negative Breiten). Gemessen: Fliesstext beginnt bei
  x=318, zentriert bei 575, rechtsbuendig bei 795, ein Zoll Einzug bei 414
  (also genau 96 Pixel mehr), Absatzabstand sichtbar im Sprung von y=349 auf
  384.
- --dump-attributes --para N fragt alle Kennungen 40001 bis 40040 ab und zeigt,
  welche Word beantwortet. Das ist der Weg, weitere Werte zu finden statt zu
  raten.

Antworten Martins (11.11.2026, Datei planung/fragen-formatpruefung-2026-11-11.txt)
- Ziel ist eine Design-Entscheidung, nicht Gleichheit der Darstellung. Zwei zu
  vergleichende Dokumente duerfen verschiedenen Text enthalten. Ein Textvergleich
  ist deshalb kein fester Teil des Verfahrens, sondern nur dann noetig, wenn die
  Aufgabe ihn verlangt.
- Reihenfolge der Quellen: Formatierung zuerst, dann das Bild. Der Text tritt
  zurueck und wird je Aufgabe entschieden.
- Geprueft wird auf Zuruf, nicht nach jedem Schritt. Das ist ein Review wie ein
  Codereview; es gibt Zwischenschritte, die zwischendurch falsch aussehen
  muessen. Bei einem Befund: stehen bleiben und berichten.
- Der Ausschnitt richtet sich nach der Aufgabe. "Alle Ueberschriften gleich
  formatiert" ist keine Frage an ein Seitenbild, "sieht die Seite aus wie vorher"
  schon. Die Entscheidung darueber faellt der Aufrufer, nicht chen.
- Erlaubte Aenderungen werden vorher angesagt, alles andere ist ein Befund.
- Eigenes Kommando --formats fuer die Formatwerte je Absatz, nicht in --report.
- Reihenfolge des Bauens: erst die Formatwerte, dann der Bildvergleich.
Damit ist der Vergleich ausdruecklich eine Pruefung zweier Staende zu einem
gewaehlten Zeitpunkt, kein Waechter, der bei jedem Schritt mitlaeuft.

Empfehlung fuer den naechsten Bau (11.11.2026)
1. Bildvergleich in chen: --shot --diff REFERENZ [--crop x,y,w,h] mit dem
   Prototyp scripts/shot-diff.py als Vorlage (Kacheln, Schwelle, ein Satz je
   Region). Die Aufnahme bleibt die einzige Aufgabe von chen; dass das Fenster
   ruhig und richtig gezoomt ist, stellt der Aufrufer her.
   Gebaut (nachgesehen 13.11.2026): chen shot kennt --diff, --crop und
   Rueckgabewerte 0 gleich, 1 anders, 2 nicht vergleichbar, 3 Aufnahme
   gescheitert.
2. Formatwerte je Absatz als eigener Bericht: Absatzliste mit Schrift, Groesse,
   Fett, Kursiv, Ausrichtung, Einzug und, wenn Word es hergibt, dem Namen der
   Formatvorlage. Das ist die eigentliche Antwort fuer den Umbau auf Vorlagen.
   Teilweise gebaut (13.11.2026): chen attrs liest Ausrichtung und Einzuege
   (chen-1v2), aber fuer die Zeile am Cursor oder die Auswahl, nicht als Liste
   ueber alle Absaetze. Der Bericht ueber alle Absaetze steht noch aus.
3. Seitenweiser Durchgang als Ablauf, nicht als Werkzeug: Seite oben, Aufnahme,
   eine Seite weiter, Aufnahme - immer mit fester Scrollposition.
Staerkere Achse bei Word: Formatwerte statt Pixel (Ueberlegung, 11.11.2026)
Beim Umbau von direkter Formatierung auf Vorlagen lautet die Frage "ist die
wirkende Formatierung des Absatzes gleich geblieben". Die beantworten die
UIA-Attribute je Absatz (Schrift, Groesse, Fett, Kursiv, Ausrichtung, Einzuege)
und, bei Word, der Name der Formatvorlage - nicht das Bild. Das Bild bleibt fuer
das, was Attribute nicht hergeben: Tabellenlinien, Abstaende, Seitenumbruch.

Folgerungen fuer den Bau
- Vor jeder Aufnahme das Fenster ruhig stellen: keine Markierung, Cursor oben,
  gleicher Zoom, gleiche Groesse. Sonst misst man die Bedienung, nicht das
  Dokument.
- Nur den Dokumentbereich vergleichen (Rechteck des Koerpers aus UIA), nicht das
  ganze Fenster; Titel- und Statuszeile tragen immer Unterschiede.
- Eine Aufnahme ist nur so gut wie ihr Ausschnitt: entweder ganze Seite im
  Fenster (Zoom "Ganze Seite") oder seitenweise mit fester Scrollposition.
- Der Vergleich bleibt Pruefung. Er oeffnet nichts, klickt nichts, tippt nichts.

## attrs an markierter Auswahl (gemessen 11.11.2026, chen-ln0)

Word-Dokument mit drei Absaetzen, der mittlere gemischt (fett, kursiv, beides),
Text von Hand markiert, chen32.exe --attrs "attrs-word":
  text: "ist fettund kursivgemischt, dazu beideshintereinander."
  font: Calibri, size 14.0 pt, weight mixed, italic mixed, underline none
Die gemischte Auswahl wird also richtig als "mixed" gemeldet, nicht als eine
Schrift - das war die offene Frage.
Dabei zwei Fehler gefunden, beide behoben bzw. notiert:
- --attrs nahm den ersten Treffer mit TextPattern. In Word ist das das
  Suchfeld im Menueband, das Ergebnis war ein leerer Bereich ("the text range is
  empty"). Jetzt gewinnt der groesste Text, also der Dokumentkoerper (behoben).
- Der gelesene Text schien Leerzeichen an den Formatgrenzen zu verlieren
  ("fettund"). Nachgeprueft mit einer zweiten Datei und im Bild: der Fehler lag
  in der Probedatei, nicht in chen. In RTF schluckt das Leerzeichen nach einem
  Steuerwort als Trenner; fuer ein echtes Leerzeichen braucht es zwei
  ("\\b0  und"). Mit der richtigen Datei liest chen "fett und kursiv gemischt",
  also vollstaendig. Die Tippkontrolle ist damit nicht betroffen.

## Zwei Aufnahmen vergleichen (Diskussion, 10.11.2026, Ticket chen-tpt)

Entschieden am 10.11.2026 (Auftrag: "nimm deine Empfehlungen") - die Vorschlaege
unter 1 bis 7 gelten damit als beschlossen: Text zuerst, dann Kacheln, Pixel nur
innerhalb der Kachelpruefung; Toleranz als Startwert mit Nachmessung; Grundlinie
als eigene Datei plus JSON, Erneuerung nur auf ausruf; abweichende Masse, Zoom
oder Theme als eigener Befund statt stiller Normalisierung; Saetze je Region als
Ausgabe, markiertes Bild nur als Beiwerk; kein OCR solange TextPattern liefert;
Reproduzierbarkeit zuerst messen (fuenf Aufnahmen), und der Vergleich bleibt
Pruefung, nie Steuerweg.

Martin hält den Bildvergleich für wichtig, will ihn aber erst durchdenken. Das
hier ist die Antwort auf die acht Fragen; gebaut wird nichts, bevor Martin
entschieden hat. Offene Punkte tragen das Wort "unsicher".

1) Was gilt als Unterschied?
   Vorschlag: drei Stufen, in dieser Reihenfolge geprüft.
   - Text: chen liest den Text über TextPattern (Word, Excel, WinForms) und
     vergleicht ihn. Das ist der belastbarste Vergleich und braucht kein Bild.
   - Fläche: nur wenn Text fehlt oder das Aussehen zählt (Layout, Grafik), wird
     das Bild in Kacheln geteilt und je Kachel die Farbe verglichen.
   - Pixel: einzelne Pixel sind als Maß zu empfindlich für Schriftglättung;
     sie dienen nur der Kachelprüfung, nicht der Aussage.
   Empfehlung: immer mit dem Textvergleich anfangen; das Bild beantwortet dann
   die Frage "sieht es auch so aus", nicht "steht das Richtige drin".

2) Wieviel Toleranz?
   Vorschlag: je Kachel ein Schwellwert für die mittlere Farbabweichung
   (Startwert 8 von 255, unsicher), Kacheln mit weniger als 1 % abweichenden
   Pixeln fallen weg. Ausgeblendet werden dürfen nur Flächen, die chen selbst
   als unruhig kennt: Cursor, blinkende Einfügemarke, Auswahlhervorhebung.
   Unsicher: ob Schriftglättung bei anderer Bildschirmskalierung schon unter
   dieser Schwelle bleibt.

3) Wo liegt die Grundlinie, und wer erneuert sie?
   Vorschlag: --shot --diff REFERENZ vergleicht gegen eine benannte Datei.
   Zusätzlich ein fester Ablageort je Dokument: /root/.hermes/cache/shots/
   mit Name aus Fenstertitel und Zustand, daneben eine JSON-Datei mit Maßen,
   Zoom, Scrollposition und Zeitpunkt. Erneuert wird sie ausschließlich auf
   ausdrücklichen Aufruf (--save-baseline), nie stillschweigend; sonst wäre der
   Vergleich wertlos, weil er sich selbst bestätigt.

4) Scrollposition, Zoom, Fenstergröße, Theme: normalisieren oder melden?
   Vorschlag: melden, nicht normalisieren. Weichen Maße, Zoom oder Theme
   zwischen Aufnahme und Grundlinie ab, ist das ein eigener Befund ("nicht
   vergleichbar: Fenster 1295x767 gegen 1600x900"), und der Vergleich wird
   nicht durchgeführt. Eine stille Normalisierung würde Unterschiede erfinden
   oder verstecken.
   Unsicher: wie chen den Zoom zuverlässig liest; bei Word und Excel gibt es
   dafür Wege, bei WinForms nicht.

5) Ausgabe: Prozentsatz, Bild mit Markierungen, oder Sätze je Region?
   Vorschlag: Sätze je Region, weil Martin sie mit dem Screenreader liest. Ein
   Prozentsatz allein sagt nichts über den Ort.
   Beispiel:
     vergleich: 3 Unterschiede, 1,4 % der Fläche
     - Kopfzeile, oben links (x 0-400, y 40-90): Text geändert, "Rechnung 7"
       statt "Rechnung 6"
     - Feld Betrag, rechts (x 900-1295, y 300-340): Zahl geändert
     - Fußzeile: unverändert
   Das Bild mit eingezeichneten Rechtecken kann zusätzlich entstehen (--out),
   ist aber Beiwerk; das gesprochene Ergebnis ist die Hauptsache.

6) Lohnt OCR?
   Vorschlag: nein, solange TextPattern liefert. OCR erst, wenn ein Fenster
   weder Text noch ValuePattern anbietet (Bild-in-Bild, gescannte Seite). Dann
   wäre OCR ein eigenes, schweres Werkzeug mit eigener Fehlerquote - und es
   würde nie zur Steuerung dienen, nur zur Prüfung.

7) Ist der Vergleich reproduzierbar, auch bei Office mit Grafikbeschleunigung?
   Ungemessen. Der erste Schritt vor jedem Bau: fünf Aufnahmen desselben
   unveränderten Fensters hintereinander, Größe und Kachelabweichung
   protokolliert. Bleibt die Abweichung nicht null, taugt der Pixelvergleich
   für Office nicht, und dann zählt nur der Textvergleich.
   Unsicher: ob PrintWindow bei laufender Grafikbeschleunigung stabil bleibt.

8) Grenze
   Der Vergleich ist Prüfung, nie Steuerweg. Er liefert Befunde und Sätze, er
   drückt nichts. Auch ein "unverändert" ist keine Erlaubnis, weiterzumachen.

Offene Entscheidungen für Martin:
- Reicht der Textvergleich als erster Schritt, und kommt das Bild erst danach?
- Sollen Befunde als Sätze (Screenreader) die Vorgabe sein, das markierte Bild
  nur auf Wunsch?
- Grundlinie je Dokument im Cache, oder ausdrücklich nur mit Pfadangabe?

## Suchtiefe: ein Zweig beendete die ganze Ebene (Fehler, 10.11.2026)

Beim Bauen des Tastaturwegs fiel auf, dass die Suche den Dokumentkoerper von
Word nicht erreichte: --pick N --text zeigte "Document / Edit 1-Seiteninhalt",
--check, --press und --type fanden es nicht, obwohl Elemente im Menueband
gefunden wurden. Ursache war kein UIA-Problem, sondern die Abbruchbedingung im
Baumlauf: stand ein Zweig an der Tiefengrenze, gab der Lauf "false" zurueck und
der Aufrufer brach die ganze Ebene ab - und damit alles, was hinter dem ersten
tiefen Zweig stand. Bei Word ist das Menueband so tief, dass der Dokumentteil
dahinter nie besucht wurde.
Behoben in findElementByNameFull (actions.go), findTextKind (attrs.go),
findDialogLike (notifications.go) und dem Sammellauf des Dialogberichts
(report.go): Tiefengrenze beendet nur den Zweig, Treffer beenden den Lauf.
Belegt: Dokument4, 1-Seiteninhalt, id:Body und "Zoom 100 %" werden jetzt
gefunden, vorher keines davon.

## Stufe 2 - Dialogbericht

Ziel: ein Bericht je offenem Dialog, den ein Mensch oder ein Agent in zwei
Sätzen versteht. Das ist der größte praktische Gewinn für den Screenreader.

Stand: gebaut am 09.11.2026 (--report und --report --json), getestet an einer
MessageBox mit zwei Knöpfen: Text, Knöpfe, Vorgabe erkannt, dann per --press
Abbrechen geschlossen, Fokus blieb.

Befehl
  chen32.exe --report [--json]

Inhalt je Dialog
  Titel, Prozess mit Pfad, Fensterklasse
  alle Texte in Lesereihenfolge
  alle Knöpfe mit Namen und Rolle
  welcher Knopf der Vorgabeknopf ist
  ob er eingebettet ist (Office) oder ein eigenes Fenster

Erledigt am 09.11.2026: eingebettete Office-Dialoge erscheinen im Bericht
(geprüft am echten Excel-Dialog "zwei Arbeitsmappen mit gleichem Namen"),
Lesereihenfolge folgt jetzt der Lage auf dem Schirm statt dem Baum.

Umgesetzt am 10.11.2026: --report --press NUMER|NAME liest die Dialoge und
drückt in einem Aufruf. Gewählt wird entweder der Dialog über seine Nummer
(dann sein Vorgabeknopf) oder der Knopf über seinen Namen; bei mehrdeutigem
Namen verweigert chen mit Liste. Der Druck läuft durch modePress, also mit
derselben Stufe, demselben Hintergrundpfad, derselben Kontrolle und derselben
act-Zeile wie ein einzelnes --press. Belegt: WinForms-Dialog (OK und
Schließen, Fenster weg), Word-Dialog (Fenster weg), Excel-Dialog (mit --yes
"element gone: OK"); Fehlerfälle: keine Nummer 9 (Rückgabewert 2), unbekannter
Knopf (Liste der Knöpfe, 2), kein Dialog offen (3).
Dabei gelernt: ein eingebetteter Dialog heißt anders als sein Programmfenster
("Microsoft Excel" im Fenster "excel-gegenprobe.xlsx - Excel"). Deshalb nimmt
die Suche neben einem Titelteil jetzt auch pid:<Nummer>.

Offen
  Vorgabeknopf: eine UIA-Eigenschaft dafuer gibt es nicht (13.11.2026 im echten
  IDL geprueft; 30099 ist die Auswahl-Eigenschaft der alten Schicht - daher kam
  die alte Fehlvermutung). Der MSAA-Zustand (0x100) wird von Word nicht gesetzt,
  gemessen an Druck- und OneDrive-Dialog. DM_GETDEFID funktioniert nur bei
  echten #32770-Dialogen. Gebaut 13.11.2026 (chen-5xi, 1b48754): erst
  DM_GETDEFID, dann der Zustand, zuletzt der Name, und der Bericht schreibt die
  Herkunft dazu ([default by dialog id] / [default by state] / [default by
  name]). Gemessen an einer MessageBox Ja/Nein mit Vorgabeknopf 2: 'Nein
  [default by dialog id]' - die Namenstabelle haette Ja gesagt. Fuer
  bosa_sdm_* bleibt der Name.
  Lesereihenfolge statt Baumreihenfolge
  eingebettete Office-Dialoge im Bericht: gemessen am 13.11.2026 (chen-7jq) -
  Word zeigt NUIDialog und bosa_sdm_msword eingebettet, der Bericht liest Texte,
  Knoepfe und Felder. Seit 13.11.2026 findet act sie auch (chen-gn3): passt der
  Fenstertitel nicht, wird der eingebettete Dialog gesucht und sein Titel gegen
  den Filter geprueft; der Pfad nennt dann den Dialog vor dem Programmfenster.
  Gemessen am Druckdialog: vorher notfound, nachher gefunden und gedrueckt.
  Kette: Bericht lesen, dann in einem Schritt handeln (report --press) - gebaut,
  --press nimmt die Nummer aus dem Bericht

Querschnitt dazu: Ereignisstrom in eine Datei (--watch --sink PFAD), damit
Dialoge nicht gesucht, sondern gemeldet werden. Das ist die Grundlage für die
Zusammenarbeit wie in geteilten tmux-Sitzungen.

Umgesetzt am 10.11.2026 als --events --sink PFAD [--filter TEXT] [--pick N]
[SEKUNDEN]: JSON-Zeilen, sofort geschrieben, je Ereignis eine Zeile mit Zeit,
Fenster, Text und Knöpfen. Dialoge werden im Sekundentakt verglichen
(erschienen, verschwunden), Ereignisse von UIA kommen dazu. Ohne --pick bleibt
der Eigenschaftslärm des ganzen Desktops weg (gemessen: 252 Zeilen in 30
Sekunden), mit --pick auf ein Fenster kommen Struktur- und Eigenschafts-
ereignisse dazu. Belegt: eine Probe, die erschien und nach --report --press
wieder verschwand, ergab genau zwei Zeilen mit Text und Knöpfen. Der Schalter
heißt --events, weil --watch schon die Baumdifferenz ist; --sink mit --events
schreibt JSON, in jedem anderen Modus wie bisher die Textausgabe.

## Stufe 3 - Schriftformat aus dem TextPattern

Ziel: "ist diese Zeile richtig formatiert?" für Word, Browser und alles, was
ein TextPattern anbietet.

Stand: gebaut am 09.11.2026 als --attrs [--pick N | TITEL]. Ohne Auswahl gilt
die Zeile am Cursor (ExpandToEnclosingUnit), nicht das ganze Dokument. Geprüft
an einem Word-Dokument: Schrift, Größe, Gewicht, kursiv, Unterstreichung.
Abschnitts-Attribute wie Einzüge und Ausrichtung sind seit 13.11.2026 dabei
(chen-1v2): 40009 Ausrichtung (left, centered, right, justified), 40010 bis
40012 Einzüge in Punkten. Gemessen an einem Word-Dokument mit zentriertem
Absatz und 36 pt Erstzeileneinzug: 'alignment: centered', 'indentFirstLine:
36.0 pt'. Markierter Text als Ganzes ist gemessen (chen-ln0, 7a26319).

Befehl
  chen32.exe --attrs [--pick N | TITEL]

Umsetzung wie bei NVDA: alle benötigten Attribut-IDs vorher sammeln und in
einem Aufruf holen (GetAttributeValues), nicht einzeln fragen. Attribute:
Schriftname, Größe, Gewicht (fett ab 700), kursiv, Unterstreichung,
Durchstreichung, hoch/tiefgestellt, Einzüge, Ausrichtung.

Testfälle
  1. Word-Dokument mit gemischt formatierten Absätzen
  2. Notiz in Notepad (RichEdit) als Gegenprobe
  3. Browserabsatz mit fettem Wort

## Stufe 4 - Excel live, über die aktive Zelle hinaus

Ziel: der zweite Kontrollweg zu ebenezer, für den ungespeicherten Stand.

Erledigt am 09.11.2026
  --excel liest Mappe, Blatt, aktive Zelle, Inhalt, Zahlenformat, Ausrichtung,
  Schrift, Füllung und den Gespeichert-Zustand über das Gitterfenster EXCEL7
  und das native Objektmodell - aus der 32-Bit-Binary.
  --excel --sheets nennt die Blätter mit ihrem benutzten Bereich.
  --excel --range A1:D4 liest einen Bereich Zelle für Zelle: Anzeige,
  Zahlenformat und fett. Grenze 200 Zellen, damit die Laufzeit berechenbar
  bleibt. Getestet an der Testkopie: ein Blatt, benutzter Bereich A1:AMJ1373.

Erledigt am 09.11.2026: der Abgleich als scripts/compare-sheet.sh BEREICH [DATEI].
chen liefert --excel --range --json, ebenezer liest dieselben Adressen über ein
Makro, verglichen werden die Anzeigetexte je Zelle. Belegt in beide
Richtungen: unverändert "stimmen überein", nach einer Änderung an der Datei
"A1 Schirm: Eiji, A, N / Datei: Geaendert um 20 Uhr".

Erledigt am 09.11.2026: der gespeicherte Stand, gegengelesen mit ebenezer.
Martin schrieb "hier eintest" nach H1160 und speicherte. ebenezer liest aus
der Datei: G1160 leer, H1160 "hier eintest", I1160 und J1160 leer, H1159
"* Verkauf Fohlen, Kälber vom Vorjahr", H1161 "Drachenfest". Der Eintrag sitzt
also an der richtigen Stelle, nicht verschoben, Nachbarzellen unberührt.

Merke: Speichern per SendKeys geht schief. Das Fenster wird zwar aktiviert,
aber die Tasten landen beim Terminal, das den Vordergrund zurückholt. Sicher
ist der Weg über das laufende Excel-Objekt (GetActiveObject, Workbook.Save)
mit vorheriger Prüfung des Mappennamens.

Erledigt am 09.11.2026: Füll- und Schriftfarbe liest chen jetzt mit
(--excel --range zeigt "fill #BFBFBF font #000000"). Falle: Excel
liefert die Farbe je nach Zelle als Double (VT_R8), nicht als Ganzzahl.

Probe Zeilenkopie: Zeile 1 (A1 bis D1 mit Text, graue Füllung) mit ebenezer
ans Tabellenende kopiert, in Excel geöffnet, mit chen beide Zeilen gelesen.
Ergebnis: Text und Zahlenformat stimmen überein, die graue Füllung fehlt in
der Kopie. ebenezer bestätigt es an der Datei selbst: A1 "fill light blue",
A1374 nur "align H=left".

Nebenbefund: ebenezer row-yank kopiert nur die erste Zelle der Zeile. Zelle
für Zelle (yank/paste je Adresse) trägt Text und Zahlenformat, aber nicht die
Füllfarbe.

Erledigt am 09.11.2026: --excel --workbook NAME aktiviert eine genannte Mappe.
Ohne das las chen bei mehreren offenen Dateien immer die zuletzt aktive
(beobachtet: zwei Testdateien offen, gelesen wurde die aeltere).

Erledigt: scripts/compare-sheet.sh prueft jetzt auch Zahlenformat, Fuellfarbe,
Schriftfarbe und fett; dafuer liefert chen neben der Anzeige den Rohwert.
Neu: scripts/compare-ranges.sh BEREICH1 BEREICH2 vergleicht Original gegen
eingefuegte Zeile in derselben Mappe.

Fund beim Zeilenvergleich: chen sieht auf H1 die graue Fuellung, ebenezer
nicht. Ursache ist kein Lesefehler, sondern das Zeilenformat: in der Datei
steht die Fuellung am Zeilenkopf (<row r="1" s="3" customFormat="1">), nicht
an H1. Ticket ebenezer-9dj.

Erledigt am 09.11.2026: benannte Bereiche. --excel --range "TestBereich" liest
einen definierten Namen (Excel loest ihn selbst auf); --excel --names nennt die
Anzahl. Die einzelne Namensliste ist ueber spaete Bindung nicht erreichbar
("Mitglied nicht gefunden"), das steht als Grenze im Code.

Word-Weg, fertig am 09.11.2026: --word erreicht Word ueber das Dokumentfenster
(_WwG) und liest Dokumentname, Pfad, Gespeichert-Zustand, den Absatz am Cursor
und dessen Schrift (Name, Groesse, fett, kursiv, unterstrichen, Farbe,
Ausrichtung). Zwei Fallen: Range und Selection direkt liefern nichts, der Weg
geht ueber Paragraphs.First; die Absatzliste hat wie die Excel-Namensliste
kein benanntes Item-Mitglied. GetActiveObject stuerzt aus der 32-Bit-Binary ab
(0xc0000005), deshalb der Fensterweg.

Offen
  (nichts) - Word ist ueber denselben Weg erledigt (--word, siehe oben).

Grenze, keine Aufgabe: --find findet keine Zellinhalte, weil Excel Zellen
nicht als benannte Elemente in den Baum legt. Fuer Zellen gilt --excel.

Belegt: der Fall "in Excel getippt, nicht gespeichert" ist geprüft. Martin
schrieb "hier eintest" in H1160, chen meldete saved=no, der Abgleich zeigte
"H1160 Schirm: hier eintest / Datei: (leer)". Dabei fiel ein Fehler auf:
selbst gerechnete Adressen stimmten nicht, wenn der Bereich nicht bei A1
beginnt (H1160 wurde als A1 gemeldet). Adressen kommen jetzt von Excel.

Testfälle
  1. Zelle mit Sonderformat (Datum, Währung, Prozent)
  2. fette Kopfzeile gegen normale Zeile
  3. Änderung eintragen, nicht speichern, chen liest den neuen Stand und
     ebenezer liest den alten - die Abweichung muss sichtbar werden

## Stufe 5 - Makros mit goja

Stand 09.11.2026: die Engine steht und laeuft.

  chen32.exe --macro skript.js

Verben (bewusst nur Lesen und Dialoge, kein Schreiben):
  log(text)                     Ausgabe
  sleep(ms)                     Pause, hoechstens 5 s je Aufruf
  dialogList()                offene Dialoge mit Knoepfen, Text, Prozess
  excelRange(address, workbook) Zellen mit Text, Zahlenformat, Farbe, fett
  excelSheets(workbook)         Blaetter mit benutztem Bereich
  wordDocument()                Dokument, Absatz am Cursor, Schrift

Regeln nach dem Skill roderik-goja-automation, references/extending-macro-engine:
LockOSThread und STA kommen aus main, Zeitlimit 60 s auf das ganze Makro,
eval/Function/setTimeout/setInterval auf undefined gesetzt (Sandbox ohne
Dateisystem und Shell), frische VM je Lauf.

Erstes Makro: scripts/dialog-cleanup.js meldet die Dialoge und schlaegt fuer
jeden den harmlosen Knopf vor, drueckt aber nichts. Erster Lauf fand sofort
einen echten: "Moechten Sie eine neue Instanz von Excel starten?" mit Ja/Nein.

Zwei Fallen, die Zeit gekostet haben:
  Range.Rows liefert einen Bereich, die Anzahl steht in Rows.Count.
  Range.Item(i, j) findet in der spaeten Bindung nichts; es geht ueber
  Range.Cells.Item(n) mit einem laufenden Index.

Nachgezogen am 09.11.2026: dialogPress(name, fenster) drueckt genau den
genannten Knopf (keine Namensaehnlichkeit, Fokuswaechter, Bericht ueber den
gefundenen Pfad), dazu retry(fn, {attempts, pause}) und assert(cond, message).

Belegt an einem Testdialog (MessageBox "Fokusprobe"):
  Dialoge: 1
  - Fokusprobe | Testdialog aus dem Makro.
  druecke OK bei [8] Dialog Fokusprobe pid=3292 {#32770} /Button
  gedrueckt, Dialoge danach: 0

Nachgezogen am 09.11.2026: dialogPress liefert ein Objekt
die Erfolgskontrolle im Makro: var r = dialogPress("OK"); assert(r.confirmed,
r.finding) - die Rueckgabe ist { pressed, confirmed, finding }. Belegt an einer MessageBox (bestätigt, Fenster weg) und an einem
Knopf mit Wirkung nur im Fenster (bestaetigt false, assert wirft).
Beispiel: scripts/dialog-confirm.js.

Nachgezogen am 09.11.2026: --json neben der Textausgabe.
  --word --json       Dokument, Absatz, Schrift als ein Objekt
  --macro X --json    { "makro": ..., "logs": [...], "fehler": ... }
Im JSON-Betrieb sammelt das Makro still, damit stdout reines JSON bleibt;
Fehler stehen im Feld fehler und der Rueckgabewert ist 1.

Damit ist Stufe 5 abgeschlossen: Record-basierte Ausgabe fuer Skripte steht.

Ziel: Abläufe mit Bedingungen und Fehlerbehandlung, ohne Modellrunde dazwischen.

Bauform: wie in ebenezer, nicht neu erfunden. Ein Aktionsregister mit
Metadaten, jede Aktion eine Funktion in JavaScript. Regeln aus der gemeinsamen
Anleitung im Skill (roderik-goja-automation, references/extending-macro-engine):
  Laufzeit nicht threadsicher, Ereignisse puffern, JS nur in der Hauptschleife
  LockOSThread vor jeder COM-Initialisierung
  Zeitlimit je Schritt, kein Dateisystem, keine Shell in der Sandbox
  Fehlerbehandlung im Makro, nicht im Go-Teil

Erstes Makro: dialog-cleanup.js - offene Dialoge melden, den harmlosen
wegdrücken, den Rest stehen lassen und berichten.

## Aufrufschnittstelle: cobra (entschieden 12.11.2026)

Martin, 12.11.2026: cobra wird jetzt eingefuehrt, nicht spaeter. Begruendung:
das switch waechst mit jedem Schalter, und die Nutzungshilfe ist ein eigener
Gewinn. Stand bis heute: main.go parst os.Args von Hand, 22 case-Zweige ab
Zeile 378 in einer Datei mit 923 Zeilen, keine Unterbefehle, Hilfe als
handgeschriebener Text.

Zuschnitt (Ticket chen-adr, nachgeschaerft 12.11.2026): volle Umstellung in
einem Zug, kein Kompatibilitaetspfad.

Martin am 12.11.2026: "du kannst den ganzen dont-break-things-Gedanken aus dem
Ticket werfen, wir sind hier derzeit die einzigen Consumer von chen, und wir
kontrollieren alle Aufrufe". Also keine verborgenen Aliase, keine zwei
Syntaxen nebeneinander. Die alten Schalter verschwinden.

Damit faellt die Begruendung fuer Stufen weg: es gibt einen Schnitt, nicht drei.

Form, wie bei colliope, roderik und ptyshare:
  cobra 1.9.1 (wie ptyshare im selben Repo), eine Datei je Unterbefehl, `Use:`
  mit Argumentform, kurze und lange Beschreibung, Beispiele in `Example`.
  Root ohne Argumente zeigt weiter die Fensterliste.

Unterbefehle: windows, read (Baum), text, watch, events, focused, notifications,
find, report, press, toggle, select, expand, collapse, default, close, check,
patterns, type, send-text, excel, word, attrs, formats, dump-attributes, shot,
macro, macro-from-log, gui, version.

Bleibt im selben Verzeichnis als package main statt eines cmd/-Pakets: chen hat
20 Dateien im Wurzelverzeichnis, ein cmd/-Paket wuerde alle nach internal/
zwingen, ohne Gewinn fuer ein Einzelbinary. Die Form folgt dem Vorbild, der Ort
nicht.

Regel: Build 386 plus Laufprobe, sonst gilt der Schnitt als offen.

Stand 12.11.2026, gebaut und geprobt:
  root.go (Befehlshaum, gemeinsame Schalter, UIA-Aufbau) und cmd_*.go je
  Befehl; main.go von 923 auf rund 200 Zeilen geschrumpft und enthaelt nur
  noch die geteilten Helfer. Alle 30 Unterbefehle sind angelegt, gui meldet
  ehrlich "not built yet" (Ticket chen-dzx).
  Geprobt auf der Windows-Seite: version, --help, windows, focused, report,
  read, text, notifications, find, excel (ohne offenes Excel), unbekannter
  Befehl (Vorschlag "Did you mean read?"), gui (Fehlermeldung, Rueckgabe 1).
  Nicht geprobt: press und die anderen Aktionen an einem echten Dialog - der
  einzige offene Dialog war Martins Outlook-Erinnerung, die niemand druecken
  darf. Die Aktionspfade sind unveraendert, nur der Aufruf ist neu.
  Der alte Einstieg "chen TITEL" ist keine Kurzform; cobra lehnt ein unbekanntes
  erstes Wort ab, und das bleibt so (gemessen 15.11.2026, chen-rbz).

Preis, der bewusst gezahlt wird: rund ein Megabyte mehr Binary durch cobra und
pflag. Bei chen zaehlt Startzeit, nicht Groesse.

## WSL-Pfad gegen lokale Kopie (gemessen 12.11.2026)

Die Binary liegt in WSL; Windows startet sie ueber \\wsl.localhost, also ueber
die 9p-Bruecke. Vergleich mit einer Kopie in %TEMP%, strikt abwechselnd
gemessen, damit ein langsamer Moment beide Wege gleich trifft:

  Start (version)        WSL-Pfad 212-272 ms   lokal 164-225 ms
  Fensterliste           WSL-Pfad 452-519 ms   lokal 185-225 ms
  Bericht ohne Dialoge   WSL-Pfad 450 ms       lokal 161 ms

Der Aufschlag des WSL-Pfads liegt bei rund 290 ms und ist der Preis dafuer,
dass die Datei nicht auf NTFS liegt. Die Arbeit selbst (Baum, Bericht ohne
Dialoge) dauert 160 bis 250 ms.

Der Bericht war am Vormittag 2,4 bis 3,2 s lang - nicht wegen des Pfads,
sondern weil Dialoge offen waren (Outlook-Erinnerung). Ohne Dialoge: 450 ms.
Merke: die Report-Zeit misst die offenen Dialoge, nicht chen.

Skripte: scripts/windows-probes/compare-paths.ps1 (Start und Baum) und
compare-report.ps1 (Bericht, streng abwechselnd). Beide legen die Kopie in
%TEMP% und loeschen sie wieder; es bleibt nichts auf C: liegen.

## latency: Antwortzeit des Baums ueber Zeit (Ticket chen-q9f)

Anlass: NVDA und Eingabe wirken am 12.11.2026 traege. Messung zeigte keinen
CPU- und keinen Disk-Engpass, aber Outlooks UIA-Anbieter antwortete in 934 bis
1500 ms (6 von 8 Laeufen ueber einer Sekunde), der Dialogbericht brauchte
3,2 s, und die Fensterliste hatte einen Ausreisser von 3964 ms.

Bauform siehe Ticket: `chen latency [--in FENSTER|--pick N] --interval 5
--minutes 30 --out latency.jsonl`, ein Prozess, JSONL je Runde, keine
Live-Ausgabe, am Ende eine Zeile mit p50/p95/max. Dazu ein Auswertungsskript,
das zwei Laeufe vergleicht - damit laesst sich ein Neustart belegen statt
behaupten.

## Groesse und Startzeit (gemessen 12.11.2026)

Gemessen auf der Windows-Seite ueber den UNC-Pfad, also mit der Ladezeit der
Datei ueber \\wsl.localhost - das ist der Weg, auf dem chen wirklich startet
(eine Kopie unter /mnt/c gibt es nicht, Martins Regel).

  ungestrippt  15.966.720 B = 15,23 MiB   version: Median 735 ms, min 549 ms
                                          windows: Median 1168 ms
  gestrippt    11.472.896 B = 10,94 MiB   version: Median 478 ms, min 427 ms
                                          windows: Median  972 ms
  (-ldflags "-s -w")                      4,29 MiB kleiner (28 Prozent)

Laufzeit je 25 Starts (version) beziehungsweise 15 Starts (windows). Der
Unterschied von 257 ms im Median kommt vom Laden, nicht von Go: die groessere
Datei muss ueber die 9p-Bruecke mehr Seiten nachladen. Auf einer lokalen Platte
waere der Abstand kleiner - nicht gemessen, weil dafuer eine Kopie unter /mnt/c
noetig waere.

Was das Strippen kostet: keine Zeilennummern in Stacktraces, kein Delve. Fuer
ein Diagnosewerkzeug, das oft und kurz startet, ist das der bessere Tausch;
wenn beim Bauen ein Fehler zu suchen ist, bleibt der ungestrippte Build.

Entschieden 12.11.2026: Strippen ist der Standard-Build. Begruendung von
Martin: "wenn wir runtime debug brauchen, koennen wir immer noch go run etc
verwenden". Also steht in README und Skill jetzt
`go build -ldflags "-s -w" -o chen32.exe .`; der ungestrippte Bau bleibt die
Ausnahme fuer eine Fehlersuche.

Skript fuer die Messung: scripts/windows-probes/measure-start.ps1 PFAD LAEUFE
[args...] (Start ueber PowerShell mit -ExecutionPolicy Bypass, sonst verweigert
Windows die Skriptdatei).

## Proben-GUI aus goja (entschieden 12.11.2026)

Martin, 12.11.2026: die goja-GUI ist ein eigener chen-Aufruf, nicht Teil des
UIA-Laufs. chen ist klein genug fuer mehrere Aufrufe, jeder ein eigenes Exe.
Damit bleiben Leser und Erzeuger getrennt.

goja liegt schon im Haus (makro.go, macrogen.go, Version 06.08.2026). Die
Makro-Regeln gelten auch hier: kein Dateisystem in der Sandbox, keine Shell,
LockOSThread, Zeitlimit je Schritt.

Form: Fenster aus Primitives, nicht aus statischem Go. Umgesetzt am 12.11.2026
als `chen gui DATEI.js` (cmd_gui.go, gui_script.go, gui_build.go).

Die Win32-Seite bleibt in Go, aber nicht handgeschrieben: sie steht auf
github.com/lxn/walk (PoC in tools/go/walkpoc, Notiz docs/walk-poc-2026-11-12.md,
Begruendung: Splitter, Layout, Statuszeile und DPI sind dort fertig, und der
Bestand an Issues ist ueberwiegend Fragen, keine Fehler in den Controls).
Entschieden von Martin: walk als Basis, kein Eigenbau, WebView2/Chrome spaeter.

Tatsaechliche API (ohne probe-Praefix, weil jedes Skript nur ein Fenster baut):

  window({title, width, height, statusBar, children: [...]})
  label({text})            lineEdit({text, onTextChanged})
  textEdit({text})         pushButton({text, onClick})
  checkBox({text, checked})    radioButton({text})
  comboBox({items, selected})  listBox({items, selected})
  table({columns, rows})   tree({nodes: [{text, children: [...]}]})
  vbox/hbox/grid({children}), splitter({children, vertical}),
  groupBox({title, children}), tabWidget({children: [tabPage({title, children})]})
  close()  log(...)  messageBox(text, title?)

Modelle sind JS-Arrays, Go uebersetzt sie in walk-Modelle. Callbacks laufen in
einer Panic-Falle, damit ein Skriptfehler den Prozess nicht mitnimmt.

Warum echte Controls und nicht selbst gezeichnet: nur sie landen ueber den
Proxy-Anbieter im UIA-Baum. Selbst gezeichnete Flaechen waeren als Probe
wertlos, weil auch NVDA sie nicht sieht.

Werte aus dem Fenster: die Werte aller benannten Elemente stehen beim Schliessen
im Ergebnis (valueMap ueber getters), ein Skript kann also lesen, was in den
Feldern stand. Offen bleibt nur, dass Rueckrufe selbst keine Werte uebergeben
bekommen.
Menueleiste, Werkzeugleiste und NotifyIcon werden angebunden (entschieden
13.11.2026, Tickets chen-2vo und chen-lo5); WebView2 ausdruecklich nicht.

Grenzen: Nachrichtenschleife und UIA-Lauf nie im selben Prozess. Eine Probe im
Vordergrund blockiert die Shell, also aus einem getrennten Aufruf starten.

Richtung (Martin, 13.11.2026): die GUI-Features sind von "wir stellen Win32-
Elemente zum Testen dar" zu "verwendbare GUI" gewandert. Das Fenster ist das
Ziel, nicht die Probe: es soll sich wie ein Programm verhalten, also Werte
zurueckgeben, im Takt arbeiten und auf Ereignisse reagieren (Ticket chen-3lf, gebaut am 13.11.2026).

Takt und Ereignisse (gebaut 13.11.2026, chen-3lf, f72ab41): tick(ms, fn) ruft
eine Skriptfunktion im Fenster-Thread, stopTick() beendet sie, Ueberlappung wird
uebersprungen statt gestapelt; onEvent(fn) liefert die verdichteten
Beobachterereignisse als {time, kind, window, detail} ins Skript; close() geht
per PostMessage, damit es auch aus einem Takt heraus nicht auf sich selbst
wartet. Gemessen: neun Takte je value()-Abruf, ein Ereignis beim Oeffnen eines
zweiten Fensters, Selbstschliessen aus dem Takt, Vordergrund unveraendert.
Nebenbei behoben: die Konstruktoren verschluckten Kinder, die als Argumente
kamen (vbox(a, b)); jetzt ist das erste Argument Optionen nur dann, wenn es
kein Element ist, und weitere Argumente sind Kinder.

Ereignisverlust, nach Martins Einwand geprueft und behoben (02:05): der alte
Weg lief durch condense, das jedes Ereignis verwirft, das innerhalb von 300 ms
nach dem zuletzt gesendeten kommt - auch eines anderen Fensters -, und bei
blockierter Zustellung stand der Beobachter. Jetzt schreibt der Beobachter in
eine Warteschlange (Obergrenze 2000) und wird von einem 100-ms-Takt des
Fenster-Threads abgeholt; gefiltert wird nur echtes Duplikat (Art, Fenster,
Zusatz innerhalb 300 ms). Taktueberspringe und verworfene Ereignisse stehen als
skippedTicks und droppedEvents im Ergebnis, nie nur im Log. Grenze: waehrend
ein Takt laeuft, ist der Fenster-Thread und damit das Fenster blockiert.

Menue, Werkzeugleiste, Statusbarbereiche, Tray (gebaut 13.11.2026, chen-2vo und
chen-lo5, 4210246): window({menu: [...], toolbar: [...], statusBar: [{text,
width, tooltip, onClick}], tray: {tooltip, onClick}}). Menuepunkte tragen Text,
Kuerzel (Ctrl/Shift/Alt plus Buchstabe, Ziffer, F1-F24, Enter, Escape, Space,
Tab, Delete, Pfeile), Haken, Untermenues, Trenner, deaktiviert und einen
Rueckruf; unbekannte Kuerzel werden gemeldet, nicht geraten. Im UIA-Baum
nachgewiesen: MenuBar mit Datei und Hilfe, ToolBar mit zwei Knoepfen und
Trenner, StatusBar mit drei Bereichen. Nicht gemessen: das Ausloesen eines
Punktes - chen act verweigert einen Druck im Hintergrund (consequential action)
und nach vorn holen war ausgeschlossen. Das Tray-Symbol wird gezeichnet, weil
das Shell-Symbol ueber NewIconFromSysDLL scheiterte; sichtbar geprueft ist es
nicht, es sitzt im Ausblende-Bereich.

Auftraege an act tragen nur bekannte Schluessel (chen-ykb, 13.11.2026): num,
action, element, window, value, yes, depth. Ein unbekannter Schluessel - etwa
ein gemeinter Trockenlauf - wird abgelehnt und der Auftrag nicht ausgefuehrt,
auf der Kommandozeile wie im GUI-Skript.

Aufruf (entschieden 12.11.2026): `chen gui DATEI.js`. Kein zweites Exe, kein
eigener Unterbefehl-Name mit anderem Muster - gui ist ein Unterbefehl wie die
anderen und wird vor dem UIA-Aufbau bedient, weil er keinen Baum braucht.

## Was bewusst nicht gebaut wird

  Klicken nach Koordinaten
  Screenshots als Grundlage für Aktionen (als Prüfbild erlaubt, siehe oben)
  Eigene Prüflogik für xlsx (das ist ebenezers Aufgabe)
  Zweite Makro-Engine mit eigenem Regelwerk

## GUI im Vordergrund, Fremdprogramm im Hintergrund steuern (Plan, 12.11.2026)

Der echte Anwendungsfall: die chen-GUI bleibt vorn und bedient Word/Excel
dahinter, ohne sie hochzuziehen. Drei Haende dafuer - UIA-Muster ohne Fokus,
Legacy-Schicht als Rueckfall, COM fuer Inhalte (Word-Text, Excel-Zellen).
Tastatur ist ausgeschlossen, weil sie Vordergrund verlangt. Browser sind der
leichte Fall: chen spricht mit einem selbst gestarteten Chromium schon ueber
CDP (cmd_browser.go), das braucht keinen Fokus; Firefox bleibt vorerst
Lesekanal, und Chromes eigenes Profil ist seit Chrome 136 fuer den Debug-Port
gesperrt. Zuerst eine
Messmatrix je Anwendung und Muster, dann Aktor mit Auftrags-Schlange,
Politikebene background, Inhalte, GUI als Fernbedienung, zuletzt Beobachter.
Datei: `docs/plan-hintergrund-steuerung-2026-11-12.md`. Entschieden ist davon
noch nichts; der Plan ist Vorschlag.
