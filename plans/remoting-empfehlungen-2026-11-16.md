# Planner-Empfehlungen: chen als Traeger des Remote-Screenreaders

Stand: 2026-11-16, zweite Fassung (vollstaendig).
Auftrag: chen soll den angedachten Remote-Screenreader bzw. das Remoting
tragen koennen.
Gelesen: Quellcode in /root/esar/tools/go/chen (Dateien unten einzeln belegt),
chens docs/, und /root/esar/esar-planning/design-note.md,
control-protocol-v1.md, review-mode-v0.md.
Arbeitsverzeichnis des Planner-Laufs: dieses Projekt (der Guard nennt es in
jeder Ablehnung). Schreibrechte lagen nur hier und unter plans/.

Alle Aufwaende sind Schaetzungen aus der Menge des vorhandenen Codes, nicht
gemessen. Wo eine Designnotiz eine Zahl nennt, steht das dabei.

## 1. Befund in drei Saetzen

chen ist heute ein Windows-Lesegeraet: UIA-Baum, Textpattern, Dialogbericht,
Aktionen ueber einen einzelnen Actor-Thread mit Nachlesen und Urteil.
Remoting ist an zwei Stellen angedacht (CDP fuer Chrome, ein Wirt fuer
Linux/macOS), aber es gibt weder eine entfernte Adresse noch einen Rahmen, der
Baeume und Bezuege traegt; der einzige Netzcode ist ein WebSocket-Client auf
127.0.0.1.
Der Screenreader-Teil fehlt eine Ebene tiefer: chen kann Fokus und
Schreibmarke nicht als Zustand abfragen, gibt den Baum nicht strukturiert aus,
kennt keine stabilen Bezuege ueber Aufrufgrenzen und verwirft Ereignisse, ohne
sie zu zaehlen.

## 2. Was bricht, was es kostet, was es kostet zu warten

Wenn nichts geschieht:

- Ein entfernter Endpunkt ist nicht erreichbar, ausser Chrome ueber CDP, und
  auch das nur lokal. Der billigste Plattformgewinn liegt still.
- Jede Aktion auf einem fernen Baum muesste ueber Namen laufen. Auf fremden
  Plattformen sind Namen mehrdeutig; ohne Bezug gibt es kein "genau dieses
  Element" (Beleg: needle.go:27-33, handoff-2026-11-15.md:73-75).
- Ein Screenreader, der nicht sagen kann, wo der Fokus und die Schreibmarke
  stehen, liest am Benutzer vorbei. Das ist kein Komfort, das ist die Funktion.
- Ereignisse innerhalb des Fensters fehlen, und die vorhandene Verdichtung
  verwirft still. Ein Spracheingang darauf wuerde Ueberholtes vorlesen.
- Die Politik fragt den lokalen Vordergrund ab. Auf einem Endpunkt, den
  niemand sieht, ist "inFront" bedeutungslos, und die Stufe disruptive hat
  heute gar keinen Erzeuger mehr.

Warten kostet wenig, solange nur gelesen wird. Sobald geschrieben wird, ist
die Reihenfolge unten nicht mehr frei waehlbar: Bezuege und Charakter muessen
vor der ersten fernen Aktion stehen.

## 3. Massnahmen in Ausfuehrungsreihenfolge

Jede Massnahme nennt Ziel, Beleg, Aufwand und die Pruefung, die sie beweist.

### M1: CDP gegen eine Adresse, nicht gegen 127.0.0.1

Ziel: Der billigste Plattformgewinn wird erreichbar: ein Browser im Container
oder auf einem anderen Rechner ueber einen veroeffentlichten Debug-Port.

Beleg:
- cdpAttach liest DevToolsActivePort aus dem Profilordner und verbindet fest
  auf "127.0.0.1:"+port (cdp.go:47-78, cdp.go:63, cdp.go:68).
- pageSocket fragt fest http://127.0.0.1:PORT/json/list (cdp.go:83).
- Der WebSocket-Aufbau selbst ist adressfrei und plattformfrei (cdp.go:112-141).
- cdp.call ist synchron mit 5-Sekunden-Lesegrenze und ueberspringt Ereignisse
  (cdp.go:158, cdp.go:174-176). Fuer M1 genuegt das; fuer M8 nicht.

Aufwand: 1-2 Tage (Designnotiz, docs/remote-desktop-protokoll-2026-11-13.md:185,
hier bestaetigt durch genau drei feste Adressen).

Pruefung:
- Chrome im Container mit --remote-debugging-port und veroeffentlichtem Port,
  chen browser mit --remote HOST:PORT: Navigation und evalValue liefern.
- Gegenprobe ohne --remote: heutiges Verhalten gegen das lokale Profil
  unveraendert (Navigation, Zurueck, Vorwaerts, href).
- Negativprobe: nicht erreichbarer Port endet mit klarer Meldung, nicht mit
  haengendem Lauf.

### M2: Stabile Bezuege und strukturierte Baumausgabe in chen

Ziel: Ein Element ist ueber einen Aufruf hinweg wiederfindbar, und der Baum
ist maschinenlesbar. Beides fehlt heute und blockiert jede ferne Aktion und
jedes Schattenmodell.

Beleg:
- Die Knotenform traegt nur kind, name, autoID, class, pid, offscreen
  (main.go:35-42); line() macht daraus Text (main.go:44-60). Keine Kennung,
  keine Werte, keine Lage.
- chen read kennt --json nur im Dialogs-Modus (cmd_read.go:98); readMode
  verweigert --json ausserhalb von --dialogs (cmd_read.go:126-140). Der Baum
  wird ausschliesslich gedruckt (cmd_read.go:233-326, Ausgabe cmd_read.go:307
  und cmd_read.go:325).
- Identitaet ist heute Name oder AutomationId, exakt verglichen
  (needle.go:19-33). Es gibt keine Refmap, ausdruecklich nicht geplant im
  letzten Lauf (docs/handoff-2026-11-15.md:73-75).
- agent-desktop fuehrt vor, was fehlt: Bezug an einen Schnappschuss gebunden,
  Neuidentifikation vor der Aktion, STALE_REF bei null Treffern,
  AMBIGUOUS_TARGET bei zwei (docs/agent-desktop-bestand-2026-11-13.md:84-88).

Aufwand: 2-4 Tage. Die Baumform ist klein, die Refmap braucht Sorgfalt bei
Wiederfinden und Verwerfen.

Pruefung:
- chen read Notepad --tree --json liefert je Knoten eine id und den
  Schnappschuss; zwei Laeufe auf unveraendertem Fenster liefern fuer denselben
  Knoten dieselbe id.
- Nach dem Schliessen des Fensters liefert derselbe Bezug STALE_REF, nicht
  einen Treffer auf einem anderen Fenster.
- Zwei gleichnamige Knoepfe in einem Dialog liefern zwei verschiedene ids und
  beim Aufloesen ohne Kontext AMBIGUOUS_TARGET.
- Die Textausgabe bleibt zeilengleich zu heute (Vorher/Nachher-Diff auf
  Notepad, WinForms-Probe, Chrome).

### M3: Rahmen mit Laenge und den vier fehlenden Feldern

Ziel: Der Kanal zwischen chen und einem Wirt traegt Baeume, Auftraege und
Antworten verlustfrei, mit Korrelation, Zeitbudget, Endpunkt-Charakter und
spaeter Prioritaet.

Beleg:
- Der Aktorkanal ist zeilenbasiert: JSON plus '\n' schreiben
  (actorclient.go:61-68), bis '\n' lesen (actorclient.go:68); chen act liest
  Zeilen mit bufio.Scanner und 1-MB-Grenze (cmd_actor.go:40-41).
- Auftrag und Antwort haben eine laufende Nummer (actor.go:26-36,
  actor.go:38-52), aber kein Zeitbudget, keinen Charakter und keine Prioritaet.
- Der Client ist ausdruecklich seriell: "an order goes in, its answer comes
  back" (actorclient.go:25-26, Sperre actorclient.go:58-60).
- Die Designnotiz verlangt Laengenangabe, Korrelationsnummer, Budget als Feld
  im Auftrag, undurchsichtige Bezuege, durchgereichte Fehler, Charakter und
  Prioritaet (docs/remote-desktop-protokoll-2026-11-13.md:57-80).
- Fuer die Prioritaet gilt: drei Stufen, unterbricht / als Naechstes / wenn
  Zeit ist (docs/remote-screenreader-2026-11-13.md:132-139).

Aufwand: 2-3 Tage fuer Rahmen und Felder in chen, ohne den Wirt. Der Wirt
selbst ist ein eigenes Programm und nicht Teil dieses Auftrags
(docs/remote-desktop-protokoll-2026-11-13.md:187-198).

Pruefung:
- Ein Rahmen mit Elementnamen, der "\n" und 1 MB ueberschreitenden Baum
  enthaelt, kommt unveraendert an.
- Zwei Auftraege mit verschiedenen Nummern, gleichzeitig abgeschickt, erhalten
  ihre Antworten in beliebiger Reihenfolge, aber richtig zugeordnet.
- Ein Auftrag mit erschoepftem Budget liefert "unvollstaendig", nicht
  "Transportfehler"; eine geschlossene Verbindung liefert "unbekannt
  angekommen". Beides muss unterscheidbar sein
  (docs/remote-desktop-protokoll-2026-11-13.md:65-69).
- Alle heutigen chen act-Aufrufe liefern dieselben Antworten wie vorher.

### M4: Lesender Unterbefehl gegen eine Adresse

Ziel: chen kann eine ferne Sitzung ansehen, bevor es sie anfasst:
Fensterliste, Baum, Bericht. Das ist der Punkt, an dem der Container-Fall ohne
Risiko pruefbar wird.

Beleg:
- Der Kommandobaum kennt keinen Unterbefehl fuer eine Adresse
  (root.go:115-150); jeder Befehl arbeitet auf dem lokalen UIA-Objekt aus
  prepareUIA (root.go:157-189).
- Die Designnotiz fordert genau diese Folge: Wirt, dann lesender Unterbefehl,
  erst danach Aktionen (docs/remote-desktop-protokoll-2026-11-13.md:189-198).
- Der Bericht ist bereits ein gutes Vorbild fuer Ehrlichkeit: complete,
  truncated, truncation_reason (report.go:612-622, report.go:636-662).

Aufwand: 3-5 Tage einschliesslich Wirt-Grundgeruest (ad_init, Sitzung,
snapshot, execute_by_ref) mit unveraendert durchgereichten Antworten. Ob
AT-SPI in einem Container ueberhaupt antwortet, ist ungemessen
(docs/remote-desktop-protokoll-2026-11-13.md:200-210); diese Messung ist
Bestandteil von M4 und kann M4 beenden.

Pruefung:
- Im Container mit dbus, at-spi2-core, Xvfb und einem GTK-Programm: chen
  liefert Fensterliste und Baum, ohne eine Aktion zu wagen.
- Wenn der Bus die Anwendung nicht sieht, ist der Befund "Wirt fuer Container
  tot" und M4 wird fuer Container verworfen, nicht weggeredet.
- Die Antwort wird unveraendert durchgereicht: Fehlercodes und
  disposition.retry von agent-desktop erscheinen unuebersetzt
  (docs/remote-desktop-protokoll-2026-11-13.md:51-55).

### M5: Endpunkt-Charakter in der Politik

Ziel: Dieselbe Regel gilt fuer alle Endpunkte, mit einem Eingang mehr. Auf
unattended faellt die Stufe weg, die Mechanik der Fensteraktivierung bleibt.

Beleg:
- stageDisruptive ist definiert (policy.go:32) und hat einen String
  (policy.go:50), wird aber von permission nie zurueckgegeben
  (policy.go:166-199). Der letzte Lauf bestaetigt: "disruptive von Anfang an"
  ist gebaut, aber nie erzeugt worden (docs/handoff-2026-11-15.md:68-69).
- permission entscheidet ueber inFront, und inFront kommt aus
  sameAsForeground, also aus dem lokalen Vordergrundfenster
  (policy.go:166-199, policy.go:234-251, actor.go:260-266). Auf einem fernen
  Endpunkt ist das die falsche Frage.
- Die Designnotiz verlangt das Charakterfeld und die Herleitung
  (docs/remote-desktop-protokoll-2026-11-13.md:82-101).

Aufwand: 2-3 Tage. Es ist eine Regel mit einem Eingang mehr, kein zweites
Regelwerk.

Pruefung:
- attended-here: Verhalten zeilengleich zu heute (drei Stufen, --yes wie
  bisher) am WinForms-Probefenster.
- attended-elsewhere: eine Aktion, die ein Fenster nach vorn holt, wird ohne
  ausdrueckliche Freigabe verweigert, mit Begruendung im Befund.
- unattended: press ohne --yes erlaubt, Fensteraktivierung als Mechanik
  weiterhin vorhanden; gefaehrliche Namen (save, delete, send) bleiben
  gesperrt (policy.go:55-62 bleibt unveraendert).
- Ein Aufruf ohne Charakter verhaelt sich wie attended-here, damit nichts
  Bestehendes bricht.

### M6: Fokus und Schreibmarke als abfragbarer Zustand

Ziel: chen kann sagen, welches Element den Fokus hat und wo die Schreibmarke
steht, mit Zeile, Spalte und Wort. Ohne das ist der Screenreader blind.

Beleg:
- GetFocusedElement stuerzt im 32-Bit-Binary ab; der Umweg geht nur ueber das
  Vordergrundfenster (attrs.go:253-255).
- Die TextRange liefert Auswahl oder ganzen Dokumenttext; es gibt keine
  Ausgabe von Cursorzeile, Spalte oder Wort (attrs.go:291-337,
  uia_text.go:78-131). expandToEnclosingUnit(3) waechst nur zur Zeile, um
  Formatattribute zu lesen (attrs.go:309-318).
- Der Fokus-Handler bekommt das Element bereits geliefert
  (events.go:371-382), aber drain() druckt nur Art und Name
  (events.go:134-151, events.go:146-147).
- review-mode-v0 beschreibt genau die drei Operationen, die daraus folgen:
  screen-line, screen-word, screen-search (review-mode-v0.md:35-70).

Aufwand: 2-3 Tage auf chens Seite; die ferne Seite liefert dieselben Daten
aus ihrem Baum (Fokus, TextRange, Rect).

Pruefung:
- In Notepad: Fokus ins Dokument, Schreibmarke in Zeile 3 hinter "Wort" ->
  chen liefert Zeile 3, Spalte und "Wort".
- In einem Dialog mit zwei Eingabefeldern: Fokuswechsel meldet das richtige
  Feld, nicht nur das Fenster.
- Ein Fenster ohne TextPattern (z.B. ein Menue) meldet "kein Text", nicht
  "leer" und nicht "Fehler" (die Dreiteilung aus uia_text.go:52-61 bleibt).
- Der Fall ohne Auswahl (nur Cursor) liefert eine Zeile, nicht den ganzen
  Dokumenttext (heute attrs.go:320-333).

### M7: Ereignisse innerhalb des Fensters, letzter Zustand gewinnt

Ziel: Der Schatten weiss, was sich im Fenster geaendert hat: Fokus im
Dokument, Wert, Auswahl, Text, Namen, Kinder. Und er sagt, wenn er etwas
verworfen hat.

Beleg:
- handlePropertyChanged ignoriert newValue vollstaendig (events.go:171-182).
- Beobachtet werden nur Name, Value und ToggleState (events.go:734-739); es
  fehlen Auswahl, Schreibmarke, Text geaendert, Kinder geaendert
  (docs/remote-screenreader-2026-11-13.md:32-42).
- emitEvent unterdrueckt nur identische Wiederholungen (events.go:156-168).
  Es gibt keinen Zustand pro Element, der den letzten Wert haelt.
- Der Fensterbeobachter verwirft still: send blockiert nie und verwirft ohne
  Zaehler (observer.go:193-201); condense verwirft nach Zeitfenster, nicht
  nach Zustand (observer.go:217-237), und zwar das Neue, nicht das Alte.
- Die Designnotiz nennt das die eine Architekturregel: nie synchron ueber das
  Netz, eingehende Ereignisse zusammenfassen, letzter Zustand gewinnt
  (docs/remote-screenreader-2026-11-13.md:62-84).

Aufwand: 4-6 Tage. Das ist der teuerste Teil auf chens Seite, aber kleiner
als ein eigener Ereigniskanal zur Plattform, weil UIA die Handler schon hat
(events.go:219-267, events.go:398-410).

Pruefung:
- Tippen in einem Edit-Feld erzeugt genau eine Zustandsmeldung mit dem letzten
  Text, nicht eine je Tastendruck.
- Ein absichtlich ueberlasteter Kanal meldet "n verworfen" und liefert nie
  einen ueberholten Text als letzten Stand.
- Fokuswechsel im Dokument erscheint als eigenes Ereignis mit Element und
  Position, ein Dialogaufgang weiterhin als Dialogereignis.
- Ein stehengebliebenes Fenster erzeugt keine Meldungen (keine Schleife).

### M8: Schattenmodell im Client, Netz traegt nur Aenderungen

Ziel: Der Client haelt den fernen Baum lokal und beantwortet alle Fragen aus
dem Schatten. Das Netz traegt Aenderungen und Aktionen, keine Abfragen.

Beleg:
- Es gibt heute kein Schattenmodell. Der Fensterbeobachter fragt alle 500 ms
  per EnumWindows ab und kennt nur Fensterebene (observer.go:9-19,
  observer.go:49-53, observer.go:169-191).
- cdp.call ist synchron und beantwortet nur den eigenen Aufruf; Ereignisse
  werden verworfen (cdp.go:158-181).
- Die Regel und ihre Begruendung: kein synchroner Aufruf pro Tastendruck, ein
  haengender D-Bus-Aufruf friert sonst die Sprachausgabe ein
  (docs/remote-screenreader-2026-11-13.md:62-75).
- Das Muster fuer Zusammenfassen ist einmal bezahlt und muss nur
  zustandsbezogen statt zeitbezogen werden (observer.go:217-237).

Aufwand: 1-2 Wochen. Abhaengig von M3, M4, M7.

Pruefung:
- Bei getrennter Leitung bleibt der Schatten lesbar und meldet "veraltet seit
  X", statt zu haengen.
- Eine Abfrage (Zeile, Wort, Fokus) wird ohne Netzaktion beantwortet; messbar
  als Antwortzeit unter der eines einzelnen fernen snapshot.
- Nach Wiederverbindung stimmt der Schatten mit einem frischen snapshot
  ueberein (Vergleich der ids und Namen, nicht der Zeitstempel).

### M9: Prioritaet im Rahmen, dann Sprache (Stufe 1)

Ziel: chen entscheidet, was gesagt wird, und schickt fertige Saetze. Der
Empfaenger behaelt seine Ausfuehrlichkeit. Das ist Stufe 1 der drei Produkte
(docs/remote-screenreader-2026-11-13.md:86-110).

Beleg:
- Kein Prioritaetsfeld in Auftrag oder Antwort (actor.go:26-52), kein
  Sprachausgang im Kommandobaum (root.go:115-150).
- Die drei Stufen sind vorgegeben (docs/remote-screenreader-2026-11-13.md:132-139).
- Die Tugend dafuer ist schon da: "nicht bestaetigt" statt Erfolg behaupten,
  Verweigerung bei Geheimfeldern (policy.go:73-128), deutsche Befunde wie
  "Kontrolle: bestaetigt - aus -> an" (docs/remote-screenreader-2026-11-13.md:121-131).

Aufwand: 1-2 Wochen fuer Stufe 1, nach M8. Stufe 2 (NVDA-Anbieter) ist
Wochen bis Monate und braucht einen Wegwerf-Anbieter als Messung
(docs/remote-screenreader-2026-11-13.md:184-193). Stufe 3 (eigener
Screenreader) ist Jahre und wird hier nicht geplant (ebd.:104-110).

Pruefung:
- Ein Fokuswechsel unterbricht eine laufende Ausgabe, eine Statusmeldung
  wartet.
- Ein Dialogaufgang wird genau einmal gesagt, auch wenn der Baum mehrfach
  wechselt.
- Bei Geheimfeld wird die Verweigerung gesagt, nicht der Inhalt.

## 4. Was ausdruecklich nicht zu bauen ist

- Kein zweiter Ereigniskanal neben UIA auf Windows; die Handler sind da
  (events.go:219-267, events.go:398-410). Der teure Kanal gehoert auf die
  ferne Seite, nicht hierher.
- Keine eigene Sperre: agent-desktop serialisiert ueber das Zustandsverzeichnis
  (docs/remote-desktop-protokoll-2026-11-13.md:122-124); chens windowLocks
  bleibt fuer den lokalen Prozess (actor.go:56-109).
- Keine Bilder durch den Steuerkanal
  (docs/remote-desktop-protokoll-2026-11-13.md:131-134).
- Keine Uebersetzung der agent-desktop-Fehlercodes in chens Stufen; sonst
  driften zwei Vokabulare (ebd.:51-55).
- Kein eigener Screenreader (Stufe 3), keine Panes, keine Mehrbenutzerrechte
  (design-note.md:80-90, docs/remote-screenreader-2026-11-13.md:104-110).

## 5. Offene Fragen, die vor dem Bau zu entscheiden sind

- Ob der Wirt in Go mit cgo oder in Rust geschrieben wird
  (docs/remote-desktop-protokoll-2026-11-13.md:214-215).
- Ob AT-SPI im Container antwortet; ungemessen, entscheidet ueber M4
  (ebd.:200-210).
- Ob chens Lesereihenfolge ohne Bildschirmlage greift. Sie haengt heute an
  Rechtecken (report.go:150-152, report.go:186-198); ohne Lage ist der
  schwaechste Punkt der Idee erreicht
  (docs/remote-screenreader-2026-11-13.md:194-197). Vorschlag: fuer M4/M8
  zusaetzlich eine Baumordnungs-Reihenfolge bauen, die ohne Rechtecke
  auskommt, und beide an einem GTK-Dialog vergleichen.
- Wie viel Verzoegerung ein Schatten im Sekundentakt fuer Sprache vertraegt;
  ungemessen (ebd.:192-193).

## 6. Was ich nicht gelesen habe, und warum es zaehlen koennte

Nicht gelesen (Zeit bzw. Planner-Sperre), jeweils mit moeglicher Wirkung:

- cmd_browser.go: Die Aufrufstellen von CDP. Koennte zeigen, dass M1 mehr als
  die drei Adressen braucht (z.B. Profilpfad-Annahmen im Befehl).
- confirmation.go: Das Nachlesen nach Aktionen. Fuer ferne Aktionen ist es die
  Beweisseite; unklar, ob es ohne lokalen Vordergrund auskommt.
- gui_build.go, gui_script.go, gui_tick.go, gui_events.go, gui_menus.go,
  gui_access.go, cmd_gui.go: Die vorhandene GUI. Sie koennte der Ort sein, an
  dem ein Schatten heute schon angezeigt wird, und damit M8 verkleinern.
- observer.go ist gelesen, cmd_watch.go und cmd_observe.go teilweise; die
  Verdrahtung der Ereignisausgabe in Dateien habe ich nicht verfolgt.
- record.go, cmd_record.go, recordelement.go, makro.go (gelesen), macrogen.go:
  Aufzeichnung. Relevant, weil ein Schattenmodell und eine Aufzeichnung
  dieselben Bezuege brauchen.
- excel.go, word.go, cmd_excel.go, cmd_word.go, officeorder.go: Die
  COM-Pfade. Sie sind fuer Remoting ausdruecklich nicht uebertragbar, koennten
  aber den Charakter der Aktionen beeinflussen.
- formats.go, shot.go, shotdiff.go, actlog.go, scope.go, rungs.go, diff.go,
  type.go, keytype.go, enterkey.go, browserorder.go, webshells.go,
  win32windows.go, cmd_focus.go, cmd_windows.go, cmd_type.go, cmd_shot.go,
  cmd_actions.go, cmd_latency.go, cmd_macro.go, jsonoutput.go: kleinere
  Bausteine. Besonders type.go/keytype.go koennten fuer ferne Eingabe zaehlen
  (ob Text als Zeichen oder als Tasten geht).
- docs/: handoff-2026-11-14.md, journal/2026-11-12-hintergrundsteuerung-handoff.md,
  journal/2026-11-15-phase8-handoff.md, messmatrix-2026-11-12.md,
  plan-hintergrund-steuerung-2026-11-12.md,
  umsetzungsplan-lehren-2026-11-13.md, aufzeichnung-stufe-c.md,
  edge-messung-2026-11-15.md, agent-desktop-lehren-2026-11-13.md.
  Die Messmatrix koennte Aufwaende in M5 stuetzen oder widerlegen.
- /root/esar/esar-planning/ptyshare-next-commands.md und
  terminal-emulator-eval.md: gehoeren zur PTY/Screen-Schicht; fuer die
  Terminalseite des Remote-Screenreaders vermutlich wichtiger als alles oben.
- ptyshare selbst und /root/3rd/ai/agent-desktop: vom Planner-Guard
  abgelehnt (ausserhalb des Projekts, keine Lesefreigabe). Wenn ptyshare die
  Sitzungsschicht schon hat, aendert das M8 und die Frage, ob chen sie
  tragen soll oder nur den Desktop-Teil.

Diese Liste ist der Grund, warum die Reihenfolge ab M4 als vorlaeufig zu
lesen ist: M1 bis M3 sind unabhaengig davon belegt.
