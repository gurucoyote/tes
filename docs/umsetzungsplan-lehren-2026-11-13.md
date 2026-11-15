# Umsetzungsplan: die Lehren aus agent-desktop in chen

Stand: 13. November 2026. Bezug: docs/agent-desktop-lehren-2026-11-13.md.
Umsetzung: 15. November 2026 alle acht Phasen gebaut, zwei Nachträge dazu
(chen-n75, chen-rbz). Die Zuordnung Plan zu Ticket steht im Abschnitt Tickets.

Dieser Plan setzt nur die Lehren um. Er berührt weder das Remote-Protokoll noch
den Screenreader-Gedanken. Beides steht in eigenen Memos.

## Die Freiheit, die den Plan trägt

chen ist ein Prototyp im Sinne der Nutzung. Es hängt keine Anwender-Abhängigkeit
daran, kein Workflow, kein zweites Werkzeug, keine Fassung, die jemand
mitgeschrieben hat. Das ist ein Vorteil, und dieser Plan nutzt ihn.

Was daraus folgt:

- Rückgabewerte dürfen sich ändern. 0 ok, 1 Fehler, 2 Argumente, 3 verweigert
  sind gewachsen, nicht entworfen.
- Ausgabeformate dürfen sich ändern, auch das JSON. Es gibt keine Leser außer
  chens eigenen Skripten, und die liegen im selben Verzeichnis.
- Das Aufrufmodell darf sich ändern. Ein Befehl pro Vorgang ist eine Annahme,
  keine Notwendigkeit.
- Aufräumen ist erlaubt. Vier Suchfunktionen mit vier Abbruchregeln und vier
  globale Zähler in main.go sind Altlasten, und sie sind der Nährboden für den
  Tiefengrenzen-Fehler vom 10.11. gewesen.
- Kein Kompatibilitätspfad, keine stillen Aliase, keine zweite Syntax
  nebeneinander. Dasselbe, was am 12.11. für den Wechsel auf cobra entschieden
  wurde.

Was daraus NICHT folgt: eine Architektur mit Kern und Adaptern. Das ist eine
eigene Entscheidung für eine zweite Plattform, und dort ist die Einbindung der
fertigen Bibliothek der billigere Weg. Siehe docs/remote-desktop-protokoll-2026-11-13.md.

## Grundregeln jeder Phase

- Bau: GOOS=windows GOARCH=386 go build -ldflags "-s -w" -o chen32.exe .
- Geprüft wird mit Laufproben am echten Programm, nicht mit Unit-Tests.
- Keine Probefenster ungefragt nach vorn holen.
- Word und Excel nur mit Zustimmung, danach per PID beenden und prüfen, dass
  kein WINWORD.EXE und kein EXCEL.EXE mehr läuft.
- Vor jedem Commit: bd export -o .beads/issues.jsonl, Datei mitstagen.
- Jede Phase ist ein eigener Commit mit Ticketkennung.

## Zielbild

1. Ein Element ist nicht mehr "der erste Treffer mit diesem Namen", sondern ein
   belegtes Prädikat mit genau einem Treffer oder einer Verweigerung.
2. Jede Aktion trägt zwei getrennte Aussagen: ist etwas angekommen, ist die
   Wirkung geprüft.
3. Ein abgeschnittener Baum sagt, dass er abgeschnitten ist, und wo.
4. Ein fehlgeschlagener Lesevorgang wird sortiert, bevor jemand ihn wiederholt.
5. Ein Baumlauf statt vier, ein Zustand pro Vorgang statt globaler Variablen.

## Vorbedingungen

Vor Phase 2, weil sonst die Gates nicht messbar sind:

- Neue Probe mit zwei gleichnamigen Knöpfen im selben Fenster, verschiedene
  Tiefen: scripts/windows-probes/twinprobe.ps1.
- Eine Probe, deren Knopfname sich ändert, während die Kennung bleibt. Vorbild
  ist Words Dokumentkörper: Name "1-Seiteninhalt" mit wechselnder Seitenzahl,
  Kennung Body. Für die Probe genügt ein Eigenfenster mit zwei Zuständen.

Vorhanden und im Plan verwendet: buttonprobe, treeprobe, menuprobe,
choiceprobe, clickprobe, passwordprobe, columnprobe, tableprobe,
pagesetup, defaultprobe, randlos, dialog, selfprobe, win32-split,
np-flow, measure-start.

## Phase 1 — Ein Baumlauf statt vier, Zustand statt Globals

Ziel: Die Stelle, an der alle weiteren Phasen sitzen, wird einmal gerade
gezogen. Das ist der einzige Schritt, der ausdrücklich Aufräumen ist.

Heute gibt es vier Baumläufe mit vier Abbruchregeln:
  findElementByNameFull (actions.go)
  findTextKind (attrs.go)
  embeddedDialog (notifications.go)
  collectDialogs und collectDialogsOwned (report.go)

Dazu vier globale Zustände in main.go: cache, nodes, kAbsent, kUnknown. Und ein
globales truncated in cmd_read.go.

Bauform:
  Neue Datei walk.go mit einem Lauf und einem Prädikat:
  
    type match func(*wa.IUIAutomationElement, node) bool
    type walkResult struct {
        hits       []hit        // Pfad, Element, Tiefe
        complete   bool
        cutAt      []string     // Zweige, an denen es endete, mit Grund
        nodes      int
    }
  
  Abbruchregeln an einer Stelle: Tiefengrenze beendet den Zweig, nicht die
  Ebene. Zeitbudget und Geschwistergrenze markieren und enden sauber.
  Die vier Aufrufer werden zu Prädikaten über diesem Lauf.
  
  Dazu ein session-struct mit cache, Zählern und Budget, statt Paketvariablen.
  chen ist ein Prozess pro Vorgang; es braucht kein Singleton, nur eine
  Variable, die man herumreicht.

  So gebaut am 14.11.2026, mit einer Abweichung: das session-struct gibt es
  nicht. Die drei globalen Zähler (nodes, kAbsent, kUnknown) sind einfach weg,
  weil sie niemandem gehörten. printTree führt seinen Knotenzähler selbst,
  dumpText gibt seine drei Zahlen an den Aufrufer zurück. Den cache-Request in
  cachedNode lasse ich als Paketvariable stehen, und zwar mit Absicht: er ist
  eine unveränderliche COM-Ressource, die einmal beim Start gebaut wird, kein
  Zustand. Ihn durch dreißig Aufrufstellen zu reichen wäre Aufwand ohne Gewinn.

  Stand der Prüfung: 14 Aufnahmen von Buttonprobe und Twins Zeile für Zeile
  gleich, dazu 29 Aufnahmen an sieben Probe-Fenstern (Auswahl, Baum, Menü,
  Vorgabe, Fokus, Twins, Haken) gegen ein aus HEAD gebautes Binary,
  inklusive Knotenzahlen. Ticket chen-4xh.

  Diese Phase ändert kein Verhalten. Das ist ihr einziger Zweck, und die
  Prüfung ist entsprechend streng.

Gate:
  treeprobe, menuprobe, choiceprobe, columnprobe, tableprobe,
  pagesetup und dialog: Ausgabe vorher und nachher Zeile für Zeile
  verglichen, Abweichung ist ein Fehler.
  Word-Dokument nur mit Zustimmung: id:Body wird über den neuen Lauf gefunden.
  Zeilenzahl der betroffenen Dateien sinkt messbar, sonst ist nichts gewonnen.

Warum diese Reihenfolge trotz Risiko: Die vier Abbruchregeln sind genau die
Stelle, an der der Fehler vom 10.11. saß (ein tiefer Zweig beendete die ganze
Ebene, Words Dokumentkörper war unsichtbar). Solange vier Fassungen existieren,
muss jede Korrektur vier Mal gemacht werden, und drei davon werden vergessen.
Das ist keine Stilfrage.

## Phase 2 — Prädikat mit Zählung

Ziel: Ein Treffer ist belegt oder es gibt keinen.

Bauform:
  Neue Datei predicate.go:
  
    type elementId struct {
        kind   string   // ControlType-Name wie in cachedNode
        autoID string   // leer = abwesend
        name   string   // leer = abwesend
    }
  
  Ein Kandidat passt, wenn jedes vorhandene Feld gleich ist. Ein Feld, das nicht
  gelesen werden konnte, macht den Kandidaten unpassend, nicht passend.
  Gezählt wird mit Grenze 2: mehr als einen Treffer muss man nicht
  unterscheiden, man muss ihn verweigern.
  
  Namensregel: Ist eine Kennung vorhanden, entscheidet sie allein; der Name ist
  Anzeige. Ohne Kennung zählt der Name, und dann muss er stabil sein.
  Feldinhalte (Werte) sind nie Identität.

Verhalten, das Martin hört:
  Ein doppelter Name wird nicht mehr halb blind gedrückt, sondern verweigert,
  mit beiden Pfaden. Das nimmt ihm im Moment einen Knopfdruck weg und gibt ihm
  dafür Verlässlichkeit. Weil nichts an chen hängt, ist das der richtige Tausch:
  falsch drücken ist schlimmer als nachfragen.

Kosten, und warum sie hier nicht bremsen:
  Heute bricht die Suche beim ersten Treffer ab, mit Zählung muss sie das ganze
  Fenster sehen. Das ist langsamer, und es wird gemessen, nicht geschätzt
  (measure-start und der latency-Befehl, je 15 Läufe).
  Die Entscheidung ist aber schon gefallen: Richtigkeit vor Tempo. Wird es zu
  langsam, ändert man die Bauform (etwa einen Index je Fenster innerhalb eines
  Vorgangs), nicht die Regel.

Gate:
  twinprobe: press auf den doppelten Namen verweigert, beide Pfade,
  Zähler der Probe unverändert.
  buttonprobe: toggle wie bisher bestätigt.
  Word nur mit Zustimmung: id:Body gefunden, obwohl der Name mit der Seitenzahl
  wechselt.
  Fensterliste und Bericht: Zahl aus der Messung im Plan nachgetragen.

Stand 14.11.2026: gebaut und geprüft.

  predicate.go trägt jetzt den Treffer als eigenen Typ (finding) mit den Pfaden
  der ersten zwei Treffer. findElementByNameFull zählt mit Grenze 2 und gibt
  den Fund zurück, statt ihn zu verstecken. Verweigert wird an einer Stelle je
  Befehl: press, toggle, select, expand, collapse, close, check, patterns,
  check-Befehl, type und der Macro-Schritt dialogPress. Der Makro-Schritt und
  der Actor werfen beziehungsweise melden, statt den Prozess zu beenden; der
  Actor hat dafür ein neues Urteil "ambiguous".
  Ein struct elementId braucht es nicht: needle und die Artprüfung sind das
  Prädikat, und sie liegen seit Phase 1 an einer Stelle.

  Die Verweigerung lautet, mit beiden Pfaden:
    refused: press "OK" is ambiguous, 2 hits, nothing done.
      at: [10] Window  Twins  ... /Group/Button
      at: [10] Window  Twins  ... /Button
  Rückgabewert 3, act-Zeile result=refused finding="ambiguous: 2 hits".

  Gate erfüllt: Twins verweigert, Zähler A=0 B=0 C=0 unverändert;
  Eindeutig, Zählen und toggle gehen durch; id:Body greift weiter.

  Ein Fehler beim ersten Wurf, gefunden durch die Messung und behoben: nach dem
  ersten Treffer prüfte die Suche jedes weitere Fenster auf eingebettete
  Dialoge, und das ist der teure Teil. Jetzt wird dieser weite Blick nur noch
  gemacht, solange nichts gefunden ist (scope.resolve mit deep). Der weite Blick
  erweitert, was als dieses Fenster gilt; ist der Fund schon in der Hand,
  erweitert man nichts mehr.

  Messung, im Wechsel vor und nach, sieben Läufe je Seite, damit Last auf der
  Maschine beide gleich trifft:
    eindeutiger Knopf: vorher min 3643 ms, nachher min 3132 ms
    zwei Treffer:      vorher min 3242 ms, nachher min 1439 ms
  Der eindeutige Fall kostet also nichts, der doppelte wird schneller, weil die
  Suche beim zweiten Treffer aufhört.

  Nebenbefund, behoben am 15.11.2026 (chen-t0x): die absoluten Zeiten waren
  hoch, weil die Suche die Fenster in Indexreihenfolge abarbeitete und vor dem
  Zielfenster jedes fremde Fenster auf eingebettete Dialoge absuchte. Mit --in
  nimmt sie jetzt zuerst die Fenster, deren Titel passt, und öffnet die übrigen
  nur nach, wenn dort nichts gefunden wurde (scope.titleMatches, die Nachlese
  steht in findElementByNameFull).

  Messung, im Wechsel vor und nach, sieben Läufe je Seite, Ziel war ein
  eindeutiger Knopf in Fenster 14 mit dreizehn Fenstern davor, ganze
  Prozesslaufzeit inklusive Start:
    vorher min 3405 ms, Median 4481 ms
    nachher min 2293 ms, Median 2576 ms
  Ausgabe und Rückgabewerte vorher und nachher gleich (eindeutig gefunden,
  zwei Treffer verweigert mit Exitcode 3). Der Rückweg über eingebettete
  Dialoge ist nicht am echten Dialog geprüft, dafür bräuchte es Word; er läuft
  unverändert im zweiten Durchgang.

## Phase 3 — Urteil als eigener Typ, Rückgabewerte neu

Ziel: Zwei Fragen getrennt beantworten. Angekommen? Geprüft?

Bauform:
  Neue Datei verdict.go:
  
    type verdict int
    const (
        notDelivered verdict = iota
        deliveredUnverified
        deliveredVerified
        deliveredUnobserved
    )
  
  confirmAction (confirmation.go) gibt (verdict, string) zurück statt
  (bool, string). Die inneren Fälle bleiben, sie bekommen nur Namen.
  
  Zuordnung:
    Politik verweigert                  notDelivered
    Legacy ohne Rückkehr                deliveredUnverified (modaler Dialog)
    Aufruf erfolgreich, Wirkung da      deliveredVerified
    Aufruf erfolgreich, keine Spur      deliveredUnverified, Grund genannt
    Text in ein Geheimfeld              deliveredUnobserved, kein Wert im Log
  
  Hochstufungsregel: Scheitert eine späte Stufe, nachdem eine frühere gewirkt
  hat, ist das Ergebnis deliveredUnverified, nicht notDelivered. Genau hier
  meldet chen heute falsch (offener Punkt P2 aus dem Hintergrund-Plan).

  Rückgabewerte, jetzt frei wählbar:
    0  ausgeführt und geprüft
    1  Fehler
    2  Argumente
    3  verweigert, nichts geliefert
    4  geliefert, ungeprüft
    5  nicht gefunden (entschieden am 15.11.2026, chen-hdh: eigener Code,
       damit ein Skript "nicht vorhanden" von "vorhanden, aber verweigert"
       unterscheiden kann)
  Der vierte Wert ist die Neuerung, die ohne die Freiheit nicht ginge. Er lässt
  Makros und Skripte "hat gewirkt" von "weiß ich nicht" unterscheiden, ohne den
  Text zu lesen.

  actEntry (actlog.go) bekommt delivered, verified, retry_safe.
  Die menschliche Zeile "Kontrolle: ..." bleibt im Ton, wie sie ist.

Gate:
  MessageBox (dialog.ps1): press OK, Fenster weg, 0 und deliveredVerified.
  Buttonprobe und Knopf mit Wirkung nur im Fenster: 4 und deliveredUnverified
  mit Grund, nicht 1 und nicht notDelivered.
  Verweigerung ohne --yes: 3 und notDelivered.
  passwordprobe: Verweigerung vorher, unverändert.
  Die drei Fälle im JSONL gegengelesen.

Gebaut am 15.11.2026 (Epic chen-j1c, Aufgaben chen-6j4, chen-141, chen-5xy,
chen-gdu, chen-svt, Probe chen-ygb).

Abweichungen vom Entwurf, alle beim Bauen entschieden:

  verdict.go bekam ausser den vier Werten noch String, MarshalJSON (lesbarer
  Name statt Zahl), exitCode, delivered und retrySafe. Damit steht die Abbildung
  an einer Stelle und nicht in jedem Aufrufer.

  confirmAction gibt nur das Urteil zur Wirkung zurueck: der Aufruf ist da schon
  durch, also ist "keine Wirkung" immer deliveredUnverified, nie notDelivered.

  Die Hochstufungsregel steckt in handleAction in der Variablen deliveredSoFar.
  Sie wird gesetzt, sobald die Legacy-Stufe ohne Fehler zurueckkommt. Scheitert
  danach die Muster-Stufe, endet der Lauf mit 4, nicht mit 1.

  Der Weg "Legacy ohne Rueckkehr" (modaler Dialog) meldet 4. Vorher war das 0.

  Tippen (type.go) folgt derselben Tabelle: verweigert 3 (vorher 2),
  bestaetigt 0, geschrieben aber unveraendert oder nicht lesbar 4,
  geschrieben und nicht vergleichbar (maskiertes Feld) deliveredUnobserved und 4.
  Im Makro bricht nur noch notDelivered ab; deliveredUnverified kommt als
  Ergebnis zurueck, damit das Skript entscheiden kann.

  Die Textzeilen der Ausgabe blieben Wort fuer Wort, zusaetzlich traegt die
  act-Zeile von type jetzt verdict="...".

Gate, je Fall ein Lauf, Ausgabe und Exitcode aus demselben Aufruf, JSONL
daneben weggelesen:
  dialog.ps1, press OK --yes          exit 0, delivered=true  verified=true  retry_safe=false
  Buttonprobe, press Loeschen          exit 3, delivered=false verified=false retry_safe=true
  Buttonprobe, press Dialog im Hinter-
    grund (Legacy haengt im Dialog)   exit 4, delivered=true  verified=false retry_safe=true
  Buttonprobe, press Dialog im Vorder-
    grund (Muster-Aufruf scheitert)   exit 1, delivered=false verified=false retry_safe=true
  passwordprobe, type mit --yes       exit 3, Verweigerungstext unveraendert

Nicht in dieser Phase, eigenes Ticket: ein Name, der gar nicht gefunden wird,
endet weiter mit 0 (chen-hdh). Das widerspricht der Tabelle oben.

Nachtrag 15.11.2026 (chen-hdh): der Fall hat jetzt den eigenen Code 5.
handleAction loggt ihn als result="not found" und endet mit 5, modeCheck
ebenfalls (vorher 1), und der Tippweg unterscheidet ihn ueber ein NotFound-Feld
(vorher haette er 3 gegeben). 3 bleibt der Verweigerung vorbehalten.

## Phase 4 — Teilbeobachtung ehrlich melden

Ziel: Ein abgeschnittener Baum sagt es, und zwar an der Stelle.

Bauform:
  Der Lauf aus Phase 1 liefert complete, cutAt und nodes schon mit. Diese Phase
  bringt sie bis zur Ausgabe, also in printTree (cmd_read.go), in die
  JSON-Ausgabe und in die Meldung der Suche:
    - Text: eine Zusammenfassung am Ende, mit Grund (Zeitbudget,
      Tiefengrenze, Geschwistergrenze) und dem Zweig, an dem es endete
    - JSON: complete, nodes, truncated, truncation_reason
    - Treffer: "nicht gefunden innerhalb des Budgets, Baum unvollständig" ist
      etwas anderes als "nicht vorhanden". Heute sagt chen in beiden Fällen
      dasselbe, und das ist eine Lüge bei knappem Budget.

Gate:
  treeprobe mit --seconds 1: Grund und Zweig genannt.
  treeprobe mit --seconds 20: complete ja.
  find mit absichtlich kleinem Budget: "unvollständig", nicht "nicht gefunden".

Gebaut am 15.11.2026 (Epic chen-3ne, Aufgaben chen-qq5, chen-aik, chen-res,
chen-17a).

Abweichungen und Entscheidungen beim Bauen:

  read: printTree gibt jetzt treeRun zurueck (nodes, complete, reason, cutAt).
  Am Ende steht "incomplete: <Grund>, stopped at <Zweig>", bei Abbruch am
  Wurzelknoten heisst der Zweig "the root". Die Tiefengrenze (--depth) galt
  vorher nicht als Abbruch und zaehlt jetzt mit. Ohne Abbruch ist die Ausgabe
  Zeile fuer Zeile wie vorher.

  find: modeFind summiert walkStats aus jedem walkTree und merkt sich, wenn das
  Zeitbudget schon vor dem naechsten Fenster zuschlug. Dann heisst es
  "no element ... found so far, but the walk was incomplete", mit der Zahl der
  gesehenen Knoten und dem Hinweis, --seconds oder --depth zu erhoehen.
  Ohne Abbruch bleibt der gewohnte Satz.

  report --json hat seine Form geaendert: statt einer nackten Liste von Dialogen
  kommt ein Objekt mit complete, truncated, truncation_reason, elements und
  dialogs. Das ist eine brechende Aenderung fuer Leser der alten Liste; sie
  muessen jetzt unter "dialogs" greifen. Grund: eine leere Liste aus einem
  abgebrochenen Lauf sah aus wie "kein Dialog offen" (chen-res).

  Der Report zaehlt "elements" und nicht "nodes": er beschreibt Dialoginhalte,
  keinen Baum, deshalb waere ein Knotenzaehler dort eine andere Zahl unter
  demselben Namen. Im Text sagt der Report bei Abbruch zusaetzlich
  "incomplete: <Grund>, windows after that point were not scanned".

  collectDialogsOwned gibt jetzt (Liste, complete) zurueck; die vier anderen
  Aufrufer (confirmAction, events, makro, policy) ignorieren den zweiten Wert.

Gemessen, je Fall ein Lauf:
  read Treeprobe -d 1 -s 20      "incomplete: depth limit 1 reached, stopped at /List"
  read Treeprobe -d 20 -s 0      "incomplete: time limit 0s reached, stopped at the root"
  read Treeprobe -d 20 -s 20     keine Abbruchzeile, 13 Knoten
  find Nirgends --in Treeprobe -s 0   "found so far, but the walk was incomplete"
  find Nirgends --in Treeprobe -s 20  "no element ... in windows containing ..."
  report --json -s 20            complete true, elements 3, ein Dialog
  report --json -s 0             complete false, truncated true, truncation_reason "time limit 0s reached"
  report -s 0 (Text)             "no dialog seen yet, but the scan was incomplete: ..."

Ein echtes 1-Sekunden-Budget liess sich an den Probefenstern nicht erzeugen,
sie sind mit 13 Knoten zu klein; gemessen wurde mit 0 Sekunden, was denselben
Zweig nimmt.

Nebenbefund, eigenes Ticket chen-5am: difference() verbindet Titel mit Komma,
die Pruefung auf mehrere gleichzeitig verschwundene Fenster splittet aber auf
"|" und greift deshalb nie.

## Phase 5 — Web-Hüllen überspringen, nur bei erkannter Abstammung

Ziel: Electron und Chromium verlieren nicht mehr eine Größenordnung an Tiefe.

Bauform:
  - Abstammung erkennen über die Fensterklasse des Ziels (chen liest die Klasse
    schon, topOfClass in cmd_browser.go).
  - Zwei Tiefen: roh wie heute, logisch ohne leere Hüllen.
  - Leere Hülle: kind in {Group, Custom, Pane}, name leer, autoID leer. Nur
    zählen, wenn die Abstammung Chromium ist.
  - --max-depth bezieht sich künftig auf die logische Tiefe, die rohe bleibt
    Sicherheitsgrenze.

Gate:
  Chrome mit verschachtelter Seite: gleiches --max-depth, deutlich mehr Knoten,
  Dokumentkörper erreichbar.
  Gegenprobe Notepad und WinForms: Knotenzahl unverändert. Ohne diese
  Gegenprobe richtet die Regel Schaden an.

Gebaut am 15.11.2026 (Epic chen-b9b, Aufgaben chen-y58, chen-peo, chen-q2v).

Bauform, wie gebaut:

  webshells.go: classIsChromium kennt Chrome_WidgetWin_* und
  Chrome_RenderWidgetHostHWND; isEmptyWebShell ist wahr bei Group, Custom oder
  Pane ohne Namen und ohne autoID. Die Abstammung wird einmal am Wurzelknoten
  gelesen (die Fensterklasse des Ziels), nicht pro Knoten.

  walkTree und printTree fuehren jetzt zwei Tiefen: depth (logisch, das ist was
  --depth meint) und rawDepth (rohe Sicherheitsgrenze rawCap = maxDepth + 16,
  damit eine Huelle, die sich selbst enthaelt, den Lauf nicht aufhaengt). Eine
  leere Huelle im Chromium-Fall erhoeht die logische Tiefe nicht, zaehlt nicht
  als Knoten und rueckt die Ausgabe nicht ein.

  Die Regel steht in beiden Laeufen, weil printTree seinen eigenen Lauf hat
  (Phase 4 hat ihm treeRun gegeben, aber nicht walkTree). Das ist die eine
  verbliebene Doppelung im Baumlauf.

Gemessen am 15.11.2026, je Fenster ein Lauf, -s 30:

  Chrome "(20+) Messenger | Facebook", -d 8    vorher 72 Knoten, nachher 141
  Chrome, -d 20                                vorher 207 Knoten und
                                               "incomplete: depth limit 20",
                                               nachher 186 Knoten und komplett
  Notepad "todos M.txt", -d 8                  vorher 68, nachher 68
  WinForms Treeprobe, -d 8                     vorher 13, nachher 13

  Der Dokumentkoerper ist bei -d 8 jetzt sichtbar: Zeile 144 der Ausgabe ist
  Document "(20+) Messenger | Facebook" [id=RootWebArea]. Vorher endete der
  Lauf bei -d 8 oberhalb der Seite.

  Auffaellig: bei -d 20 sinkt die Knotenzahl von 207 auf 186, weil die Huellen
  wegfallen; der Lauf ist dafuer jetzt vollstaendig statt abgeschnitten.

Grenze: gemessen an einem Chrome-Fenster mit offener Seite. Edge und Electron
sind nicht gemessen; sie teilen die Fensterklasse, aber das ist eine Annahme,
kein Beleg.

Nachtrag 15.11.2026: Edge ist gemessen und verhält sich wie Chrome, Seite ab
-d 6 erreichbar, Knotenzahl sättigt, Klasse Chrome_WidgetWin_1. Einzelheiten in
docs/edge-messung-2026-11-15.md. Zwei Grenzen bleiben: Electron ist auf diesem
Rechner nicht installiert und weiter ungemessen, und ein Edge-Fenster, das noch
nie im Vordergrund war, liefert den Seiteninhalt gar nicht - chen zeigt dann
eine leere Seite, ohne es zu sagen.

## Phase 6 — Leseausgänge sortieren

Ziel: Ein fehlgeschlagener Lesevorgang wird einsortiert, bevor jemand ihn
wiederholt.

Bauform:
  Neue Datei readoutcome.go mit vier Fällen: endgültig abwesend, wiederholbar,
  Element weg, endgültig. Dazu eine Funktion, die HRESULT und
  Bibliotheksfehler einsortiert.
  Anwenden in cachedNode, patternMethod, im Lauf aus Phase 1 und in
  legacyAction.

  Der Fall, der heute am meisten kostet: "pattern not available" mit HRESULT
  ist endgültig abwesend und darf nie wiederholt werden. Ein Timeout ist
  wiederholbar. Das ist heute nicht unterschieden.

Gate:
  --patterns auf einem Knopf ohne Invoke: sofort endgültig, keine Wartezeit.
  legacyAction ohne Rückkehr: eigener Fall, kein Fehler.

Gebaut am 15.11.2026 (Epic chen-c86, Aufgaben chen-l34, chen-p3x, chen-rjo).

Bauform, wie gebaut:

  readoutcome.go: vier Ausgaenge (absent, retry, gone, terminal) und ein
  fuenfter, der kein Fehler ist: no return - der Aufruf laeuft noch, ein modaler
  Dialog haelt ihn, und warten waere falsch. Dazu classifyHRESULT mit den
  HRESULTs, die dieses Programm wirklich sieht (0x80040204 und 0x80004002
  abwesend, 0x80040200, 0x80040202, 0x8001010A, 0x80010001 und 0x80131505
  wiederholbar, 0x80040201 weg, alles andere endgueltig) und classifyReadError
  fuer Bibliotheksfehler, die ihr HRESULT nur im Text tragen.

  outcomeError traegt das Urteil mit dem Fehler, outcomeOf liest es. Damit
  haengt kein Aufrufer mehr davon ab, Fehlertext zu deuten.

  Angewendet: patternMethod und patternMethodArg geben nur noch eingeordnete
  Fehler zurueck; handleAction druckt zum Fehler eine Zeile "outcome: ..." mit
  der Begruendung; modePatterns nennt fehlende Muster "absent" und schliesst mit
  "N patterns absent: final, no repeat"; cachedNode verpackt seinen Fehler;
  walkTree zaehlt nicht lesbare Elemente und ueberspringt verschwundene statt
  sie zu besuchen; printTree haengt an <unreadable> die Begruendung an und
  meldet "complete, but N elements could not be read"; die Legacy-Stufe druckt
  beim Nichtzurueckkehren "outcome: no return - the call is held by a modal
  dialog and was not waited for: not a failure".

Gemessen am 15.11.2026 an Button probe:

  patterns TestCheck          available/absent je Muster, Schlusszeile
                              "26 patterns absent: final, no repeat", 815 ms
  press Count (ohne --yes)    Exit 4, unveraendert "unverifiable"
  press Dialog (ohne --yes)   Exit 0, "dialog opened: Dialog probe"
  press Done nach dem Dialog  Exit 4 mit der neuen Zeile "outcome: no return"

  Der letzte Lauf ist genau der Fall aus dem Plan: die Legacy-Stufe kommt nicht
  zurueck, weil ein modaler Dialog den Thread haelt. Er ist jetzt ein eigener
  Fall, kein Fehler, und die Ausgabe sagt das.

Grenze: das Fenster blieb danach haengen (der modale Dialog sitzt fest und der
Baum ist nicht mehr lesbar). Es laesst sich nicht mehr regulaer schliessen;
Aufraeumen braucht die Freigabe zum Beenden per PID. Das ist eine Folge der
Probe, nicht der Einordnung.

## Phase 7 — Stufenfolge statt Verzweigung

Ziel: Die act-Zeile sagt, welche Stufe wirkte und welche übergangen wurde.

Bauform:
  handleAction (actions.go) zerlegen:
  
    type rung struct {
        label string
        gate  func() bool
        run   func() (verdict, string, error)
    }
  
  Eine kleine Maschine läuft die Stufen, schreibt je Stufe eine Zeile und
  wendet die Hochstufungsregel an. Die Reihenfolge bleibt: im Hintergrund
  zuerst Legacy, dann Muster mit Fokuswächter, Nachlesen, zuletzt elementGone.

  Diese Phase ist Ordnung, nicht Reparatur. Sie darf das Verhalten ändern, wenn
  die Änderung eine Verbesserung ist; sie darf es nicht unbemerkt tun.

Gate:
  Die Urteile aus Phase 3 bleiben gleich, die Ausgabe nennt zusätzlich die
  Stufe und unterscheidet "übergangen" von "versucht und gescheitert".

Gebaut am 15.11.2026 (Epic chen-45u, Aufgaben chen-och, chen-4jf, chen-au8).

Wie gebaut:

  rungs.go: type rung {label, gate, run}, type rungResult {verdict, result,
  stage, finding, stop, code}, runRungs und rungLog. Die Hochstufungsregel steht
  jetzt einmal in runRungs ("was eine Stufe geliefert hat, macht ein späterer
  Fehlschlag nicht ungeliefert"), statt in sechs Zweigen.

  handleAction hat zwei Stufen: legacy (nur im Hintergrund, gate prüft die
  Stufe) und pattern. Die Verzweigung ist weg; die Ausgabetexte jeder Stufe
  sind geblieben, weil sie das Detail tragen. Geloggt wird die act-Zeile jetzt
  an einer Stelle, aus dem zurückgegebenen Urteil.

  Eine Zeile schreibt nur, wer etwas sagt, was der Leser nicht schon sieht:
  "rung legacy: skipped - the stage does not apply", "rung legacy: delivered,
  effect not seen - going on to the pattern", und ein Fehlschlag. Ein glatter
  Erfolg bleibt ohne Stufenzeile, weil die check-Zeile und stage= in der
  act-Zeile es schon sagen; das spart dem Screenreader Zeilen.

Vergleich vor und nach dem Umbau, gleiche Fälle an Tree probe, Ausgaben in
/root/.hermes/cache/scratch/phase7:

  select ohne --yes     vorher 0 "confirmed ... (legacy layer)", nachher gleich
  select mit --yes      vorher 4 "not confirmed - state stayed selected",
                        nachher gleich, zusätzlich die Stufe-übergangen-Zeile
  press Gibtsnicht      vorher und nachher 5
  check                 vorher und nachher 0
  press Schließen ohne  vorher 4 "unverifiable", nachher gleich

Grenze: der Zweig "Muster scheitert, nachdem die Legacy-Stufe geliefert hat"
(Code 4 mit error) und der Zweig "Stufe disruptive von Anfang an" (skip-Zeile
für legacy) sind im Umbau erhalten, aber nicht absichtlich erzeugt worden.

## Phase 8 — Zeitbudget im session-struct

Ziel: Ein Budget als Wert statt drei Konstanten.

Bauform: deadline und Schrittgrenze in das session-struct aus Phase 1. Durch
den Lauf, die Suche und die Aktionsschleife gereicht. Kein context.Context;
chen hat im UIA-Pfad keine Nebenläufigkeit, dort wäre Context nur Ballast.

Begründung für die späte Stelle: Es bringt allein nichts Sichtbares. Es ist nur
die Voraussetzung dafür, dass Phase 4 und 6 nicht an jeder neuen Stelle neu
erfunden werden. Nach Phase 1 ist es billig, deshalb steht es am Ende und nicht
am Anfang.

So gebaut am 15.11.2026 (chen-ebg), mit zwei Abweichungen:

  Das session-struct gibt es nicht, siehe Phase 1. Das Budget braucht es auch
  nicht: es ist eine Datei budget.go mit einem Typ, der als Zeiger durch Lauf,
  Suche und Aktionsschleife gereicht wird. nil heißt ausdrücklich "keine
  Grenze", und das ist der Wert, den die Suche und der Ereignisstrom bekommen -
  ein Lauf, der mittendrin aufhört, muss es sagen, statt still zu enden.

  Die Schrittgrenze sitzt dort, wo es vorher eine gab: die 50 Treffer in
  "find" sind jetzt withSteps(50), ein Schritt ist ein Treffer. Die 5000 in
  printTree bleibt eine Grenze je Geschwisterebene und ist bewusst nicht Teil
  des Budgets: sie begrenzt eine Ebene, nicht den Lauf.

Ersetzt wurden die selbstgebauten Deadlines in read, text, notifications, find,
report, report --press, makro dialogList, policy targetInDialog und der
Bestätigungsschleife, dazu zwei Dauerläufer ohne Grenze (watch und die
ereignisgesteuerte Dialogabfrage), die vorher eine Closure mitgaben, die immer
false liefert.

Prüfung: alter Stand aus HEAD gegen den neuen gebaut, an drei Probefenstern
(Tree probe, Button probe, Dialog "Focus probe") Zeile für Zeile samt
Rückgabewert verglichen: read 8/12, text, notifications, report, report --json,
find (einfach, mehrdeutig, breit mit 50 Treffern), watch, select (legacy mit
Bestätigung). Alles gleich bis auf zwei Stellen, die vorher schon
zustandsabhängig waren: die Knotenzahl nach einer Sekunde Budget streut in
beiden Fassungen (alt 309/309/334, neu 310/307/305), und ein zweites
"select" auf dasselbe Element meldet in beiden Fassungen "no effect", weil der
Zustand schon erreicht ist.

## Bewusst nicht in diesem Plan

- Gespeicherte Bezüge über Aufrufgrenzen (@s3f:e4 mit Refmap-Datei). Wäre jetzt
  billig, weil nichts am Aufrufmodell hängt, aber der Nutzen ist unklar: chens
  Bindung ist heute Name plus Fenster, und das trägt. Eigener Plan.
- Architektur mit Kern und Adaptern. Siehe Remote-Memo.
- GUI, goja, Aufzeichnung, Excel und Word über COM.
- Neue Unterbefehle. Alles sitzt in vorhandenen Befehlen, außer Feldern im JSON.

## Risiken

Phase 1 ist der einzige Schritt, der viel auf einmal bewegt. Gegenmittel: die
sieben Proben Zeile für Zeile vergleichen, und wenn eine Abweichung auftritt,
zuerst die Abweichung erklären, bevor sie akzeptiert wird.

Phase 2 macht Aktionen langsamer. Das ist entschieden, nicht offen. Wird es
unangenehm, ändert man die Bauform, nicht die Regel.

Phase 5 kann native Bäume beschädigen, wenn die Abstammungsprüfung zu weit
greift. Deshalb die Gegenprobe in einer nativen Anwendung als Pflichtgate.

## Offene Fragen

1. Braucht chen nach dem Umbau noch getrennte Befehle für Baum, Text und
   Bericht, oder wird das ein Befehl mit Auswahl? "unsicher". Erst nach Phase 1
   entscheiden, weil dann sichtbar wird, wie viel gemeinsam ist.
   Entschieden am 15.11.2026 (chen-rbz): ein Befehl mit Auswahl. chen read hat
   drei Modi, --tree (Vorgabe), --text und --dialogs; chen text und chen report
   sind weg, ohne Alias, wie es die Regel verlangt. Flags, die zu einem anderen
   Modus gehören, werden mit Rückgabewert 2 abgelehnt.
2. Ist die logische Tiefe das richtige Maß für --max-depth, oder braucht es
   zwei Schalter? Vorschlag: ein Schalter, logisch, rohe Tiefe als Sicherung.
   Entschieden am 15.11.2026 (chen-rbz): ein Schalter, logisch. Die rohe Tiefe
   bleibt die interne Sicherung maxDepth plus 16 und bekommt keinen Schalter;
   seit es einen Befehl mit drei Modi gibt, wäre ein zweiter Tiefenbegriff an
   einer Stelle erklärt und damit billig, aber ein Begriff mehr, den man bei
   jeder Ausgabe mitdenken muss.
3. Soll die Verweigerung bei Mehrdeutigkeit eine Auswahl über den Pfad
   anbieten, also eine Kopiervorlage statt einer Erfindung? Vorschlag: ja, aber
   erst wenn ein echter Fall es verlangt.

Nebenbefund 15.11.2026, im selben Schritt erledigt: der Einstieg "chen TITEL",
den der Plan als Kurzform für "chen read TITEL" nannte, war nie in Kraft -
cobra lehnt ein unbekanntes erstes Wort ab, bevor der Befehl läuft. Das bleibt
so (Schutz vor einem Tippfehler, der sonst als Fenstersuche durchgeht), der tote
Zweig in root.go ist weg, der Plan sagt jetzt die Wahrheit.

## Tickets: Stand 15.11.2026

Alle Phasen sind gebaut, alle Tickets sind geschlossen. Die Wahrheit steht im bd,
nicht hier: bd list --status closed --no-daemon. Hier nur die Zuordnung, damit man
vom Plan zum Ticket und zurück findet.

  Phase 1  chen-4xh (ein Baumlauf, Zaehler statt Globals), chen-zsp (Zwillingsprobe)
  Phase 2  chen-jyi (Praedikat mit Zaehlung, Mehrdeutigkeit verweigern)
  Phase 3  chen-j1c (Epic), chen-6j4 (verdict.go), chen-141 (confirmAction),
           chen-5xy (handleAction), chen-gdu (actlog), chen-svt (type)
  Phase 4  chen-3ne (Epic), chen-qq5 (Abbruchgrund), chen-aik (find),
           chen-res (report --json), chen-17a (Gate)
  Phase 5  chen-b9b (Epic), chen-y58 (webhuellen.go), chen-peo (Tiefen),
           chen-q2v (Gate Chrome gegen Notepad und WinForms)
  Phase 6  chen-c86 (Epic), chen-l34 (readoutcome.go), chen-p3x (Einordnung),
           chen-rjo (Gate)
  Phase 7  chen-45u (Epic), chen-och (rungs.go), chen-4jf (handleAction),
           chen-au8 (Gate)
  Phase 8  chen-ebg (Zeitbudget)
  danach   chen-n75 (Hinweis bei nicht gebauter Webseite), chen-rbz (ein Befehl
           mit drei Modi)

Eine Abweichung vom Plan, bewusst: Phase 8 sollte das Zeitbudget in ein
session-struct legen. Gebaut ist ein eigener Typ budget mit nil als "keine
Grenze", weil ein Struct den Laufzustand mit dem Budget vermischt haette. Die
Ausgabe ist an allen Proben Zeile fuer Zeile gleich geblieben.
