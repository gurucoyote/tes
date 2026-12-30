# Lehren aus dem Review-Patchstapel vom 29. Dezember 2026

Stand: 30. Dezember 2026. Grundlage: README und 82 Patches in
`tes-upstream-2026-12-29.tar.gz`, eingespielt auf `1a95642` als Commits
`909b84b..a8b35a0`. Die vollständigen Begründungen stehen in den
Commit-Botschaften dieses Bereichs (`git log 1a95642..a8b35a0`). Dieses
Dokument hält die wiederkehrenden Fehlerklassen und die übertragbaren Lehren
fest, damit sie nicht nur im Patchstapel liegen.

## Was der Stapel war

82 Patches, jeder einzeln gebaut und getestet. Geprüft wurde Windows-Build
(386), `go vet` mit den CI-Ausnahmen, `go test ./...`, unter Linux
`go test -race`, die Windows-Testdatei (386), `gui-smoke.sh`,
`events-smoke.sh`, ein unsichtbarer Desktop sowie live `browser --headless`,
`send-text`, `--no-activate`, `--hidden`, Fokus-Rückgabe, `--embed`, `--keep`
und `--attach`. Nicht geprüft: Tray per Tastatur mit NVDA, echtes Word und
Excel, echte Firefox- und WebKit-Builds, die GitHub-Workflows.

## Die wichtigsten Fehler

1. **Tasten und Text im falschen Fenster.** `send-text` schrieb in ein anderes
   Word-Dokument desselben Prozesses, weil die Vordergrundprüfung jedes Fenster
   desselben Prozesses akzeptierte. `--pick`-Hinweise nannten Nummern fremder
   Fenster, weil die Nummer aus der Trefferliste gezählt wurde, nicht aus der
   Fensterliste. In WPF-Feldern meldete `send-text` "text unchanged", weil die
   Prüfung die leere Auswahl am Caret las statt den Dokumenttext, und
   Passwortfelder dort erkannte es nicht, weil es nur den klassischen
   Fensterstil fragte.
2. **Der Relay-Port war offen.** Jede Webseite und jedes andere Konto konnte
   den Browser steuern, auch mit `eval`. Ein Seitenaufruf genügte, weil der
   Relay ohne Token jeden Request annahm.
3. **Fremde Browserfenster gingen verloren.** Beim Schließen zerstört Windows
   Kindfenster mit, auch die eines anderen Prozesses. `--keep` und `--attach`
   versprachen das Gegenteil. `--engine firefox` ohne `--exe` fiel auf Chrome
   zurück und öffnete ohne `--user-data-dir` das Profil des Nutzers.
4. **Falsche Bestätigungen.** Fremde Fenster, abgeschnittene Lesungen, ein
   Timeout und alter Text galten als Wirkung. Dieselbe Fehlerklasse steckte in
   Excel, Word, Browser-Aufträgen und Makro-Asserts.
5. **Doppelt oder falsch gedrückt.** Nach BM_CLICK folgte noch ein
   Pattern-Aufruf, `--press 1` nahm irgendeinen Knopf, `dialog-confirm.js`
   drückte "Now restart" wegen des Präfixes "no".
6. **Fehlender Text ohne Hinweis.** `read --text`, `watch` und
   `notifications` brachen am ersten zu tiefen Zweig ganz ab;
   `--reading-order` ließ Elemente weg; abgeschnittene Läufe meldeten sich
   nicht als abgeschnitten.

## Fixes nach Bereichen, mit Begründung

### Ereignisse, oberserve, watch (Patches 1 bis 4, 15)

- COM-Callback-Signatur richtig deklariert: `HandlePropertyChangedEvent` nimmt
  eine `VARIANT` als Wert, auf 386 vier Stackwörter. Die falsche Go-Deklaration
  ließ stdcall 16 statt 28 Byte abräumen, der Stackzeiger driftete bei jedem
  Ereignis um 12 Byte; das waren die "unexpected return pc"-Abstürze.
- Registrierte Handler bleiben für den Garbage Collector erreichbar: UIA hält
  einen rohen Zeiger, den Go nicht sieht. Ohne Referenz kann der Collector
  Speicher und vtable während laufender Ereignisse wiederverwenden.
- `--filter` wirkt ohne `--sink` und auch auf geschlossene Dialoge. Vorher wurde
  der Filter nur mit Sink übergeben und ein herausgefilterter Dialog erzeugte
  trotzdem eine "dialog-gone"-Zeile.
- `condense` verzögert statt zu verwerfen und unterscheidet Fenster. Vorher
  fiel jede Änderung innerhalb von 300 ms weg, auch für ein anderes Fenster,
  und ein gerade geöffneter Dialog konnte dauerhaft fehlen. Die GUI hatte
  denselben Verlust und nutzt `condense` nicht mehr.
- Positionszahlen nach `--pick` werden als Zahlen gelesen oder abgelehnt.
  Vorher wurde die erste Zahl als Titel missverstanden, "tes watch --pick 3 10
  2 6" lief mit Intervall 2 statt 10.

### Shot, attrs, formats (Patches 5 bis 9)

- `shot --diff` liest Ausschnitte an den Koordinaten des Originals und
  vergleicht nur die verlangten Teile. Vorher lagen Ausschnitte außerhalb der
  Grenzen, wo beide Bilder schwarz melden, und echte Änderungen galten als
  "keine Unterschiede". `--crop` außerhalb des Bildes und `--out` auf die
  Referenz werden abgelehnt; `--json` mit `--diff` ohne Vergleich ebenso.
- Ein leeres oder einfarbiges Bild ist Exit 3, kein Erfolg; die Datei bleibt
  zur Ansicht. Ein schwarzer Körper unter gezeichneter Titelleiste zählt nicht
  als Bild, weil Hardware-Rendering von PrintWindow schwarz bleiben kann.
- Beim Schreiben der Bilddatei werden Fehler (voll, getrennt) gemeldet, das
  vierte GDI-Byte wird nicht mehr als Deckkraft missdeutet, und ein langer
  Fenstertitel ergibt keinen unter Windows ungültigen Dateinamen.
- Titelteil muss genau ein Fenster benennen; sonst Exit 3 mit Kandidaten. Vier
  Kopien der Suche wurden durch eine ersetzt. Fehler gehen auf stderr, der
  Hinweis "keine Auswahl" ebenfalls, damit `--json` intakt bleibt; Fehler
  enden nicht mehr mit Exit 0.
- Textbereiche melden echte Werte: gemischte Auswahl heißt überall "mixed",
  ein unbekanntes Attribut wird von "mixed" unterschieden (UIA liefert in
  beiden Fällen ein reserviertes Objekt, die Identität trennt sie),
  `--against` vergleicht auch Ausrichtung, Einzüge und Hoch-/Tiefstellung,
  Texte werden nicht mitten im Umlaut geschnitten, über 800 Absätze werden
  nicht wortlos abgeschnitten, `dump-attributes --para` zählt richtig, und
  COM-Ranges werden genau einmal freigegeben.

### Excel und Word (Patches 10 bis 14, 16, 29, 35, 37)

- `--workbook` bestimmt alles Lesen: Header, `--sheets`, `--names`, Zellen
  ohne `--range` und `--set`. Ein mehrdeutiger Namensteil wird abgelehnt, ein
  exakter Name gewinnt. Vorher kam die Zelle aus der vordersten Mappe, während
  die Ausgabe die gewählte nannte.
- Fehler sind Fehler: Währung und Fehlerwerte liefern nicht mehr "<nil>",
  große Zahlen keinen Exponenten, eine ganze Tabelle sprengt nicht das
  200-Zellen-Limit (2^34 Zellen sind in 32-bit-int 0, die Schleife kam nie
  zurück), Teilbereiche werden nicht stillschweigend gekürzt, und fehlende
  Excel/Mappe/Bereiche enden mit Exit 1 und stderr statt Exit 0 mitten im JSON.
  Optionen, die sich gegenseitig ausschließen, werden abgelehnt.
- Die Prüfung nach dem Schreiben liest den Inhalt, nicht die Anzeige
  (`--set` verglich Anzeige mit Eingabe, dadurch waren Währung, Datum und
  Formeln "unverifiable"). `--append` verlangt, dass der Text am Ende steht;
  vorher bestätigte schon vorhandener Text jeden Append. `unverifiable` endet
  mit Exit 4.
- `excel --set --workbook` aktiviert die genannte Mappe nicht mehr, sondern
  schreibt direkt in deren Blatt. Sonst wechselte das Fenster unter einem
  Nutzer, der gerade in einer anderen Mappe tippte.
- Word meldet gemischte Auswahl überall als mixed: 9999999 ist Words Wert
  dafür, wurde aber als "9999999 pt" oder erfundene Farbe ausgegeben; bei
  `Font.Size` (32-bit float) druckte Go 9.999999e+06, der Vergleich scheiterte.
- `wordDocument` prüft `Documents.Count` vor `ActiveDocument`: am Startbildschirm
  liefert Word ein ungültiges Dispatch, der nächste Aufruf beendete den Prozess.

### Tippen, Policy, Bestätigung, Schließen (Patches 17 bis 25, 36, 82)

- Fensterbindung muss vor der Suche geprüft werden und an die genannte
  Fensteridentität gebunden sein, nicht an irgendein Fenster desselben
  Prozesses. Treffer müssen genau ein Fenster sein; exakter Titel gewinnt.
  Während des Tippens wird geprüft, ob Fenster oder Feld noch dasselbe sind.
- Eine fehlende Fensterbindung wird abgelehnt, auch wenn Policy intern den
  Fenstertitel des Fundorts statt des Aufrufers bekam. Passwortfelder werden
  über eigenen Namen und AutomationId erkannt, nicht nur über das Suchargument
  oder das Nachbar-Label; ein Nullzeichen im Text wird abgelehnt statt Abriss.
- `WM_SETTEXT` nur an echte Edit-Controls und mit Zeitlimit: Ein anderes
  Fenster deutet die Nachricht als Titeländerung und antwortet TRUE, der
  Wert wurde aber nie geschrieben; ohne Limit blockierte ein hängendes
  Programm tes und den Actor.
- Das Feld neben einem Label bleibt im selben Fenster: die Suche stoppte am
  Desktop statt an der umschließenden Pane; unsigned verglichene Koordinaten
  scheiterten auf Monitoren mit negativen Werten.
- Folgenreiche Namen und Dialoge werden wie dokumentiert erkannt: "Nicht
  speichern"/"Don't Save" verloren, weil nur das erste Wort geprüft wurde;
  Satzzeichen/Unicode-Ellipse beenden jetzt das Wort. `bound` prüft die
  umschließende Top-Level-Klasse, nicht die Klasse des Buttons.
- Bestätigung vergleicht Fenster per Handle und Prozess, nicht per Titel über
  den ganzen Desktop: sonst galt ein umbenanntes Terminal oder Browser-Tab als
  geschlossenes Zielfenster. Ein Timeout eines beschäftigten Programms und
  eine unvollständige Lesung sind kein "Element weg".
- Der Fokuswächter holt nur Fenster des Zielprozesses zurück und gibt auf,
  wenn das Fenster geschlossen oder durch einen eigenen Dialog blockiert ist;
  sonst wurden Nutzerwechsel bestraft und ALT-Tasten in fremde Programme
  gesendet. COM-Referenzen werden nicht freigegeben, solange ein Legacy-Aufruf
  sie noch hält.
- `close`, `patterns`, `focus`: fehlende Ziele Exit 5, mehrdeutige Exit 3,
  Kartensuche deterministisch statt erster Map-Treffer; die Hilfe versprach
  bei `close --yes` etwas, das nie galt.
- `send-text` prüft den Dokumenttext statt der Auswahl, und die
  Passwortprüfung fragt zusätzlich das fokussierte Element, vor jeder Taste.
  Ein unveränderter Text ist keine Bestätigung.

### Aufträge, Protokoll, Browser- und Office-Orders (26 bis 28, 65)

- `act` beantwortet jede Order: Eine schließende Order, die erst einen Dialog
  öffnet, ist "unverifiable" statt "refused"; eine fehlgeschlagene Anweisung
  ist "error" mit Text; eine zweite Order in derselben Zeile wird die ganze
  Zeile abgelehnt statt still verworfen.
- Jede Aktion schreibt ihre Zeile ins `--act-log`, auch `type`, `send-text`,
  `act`-Orders, Makro-Drücke und `gui --act-log` (Datei an Helferprozess
  weitergeben). Geschriebener Text bleibt draußen; Browser-Klicks heißen
  `browser-click`, damit Makros sie nicht als Fensterklicks lesen.
- Browser-Klick braucht den ganzen sichtbaren Text, lehnt Mehrdeutiges ab,
  verlangt `yes` bei folgenreichen Namen und meldet nur dann "confirmed", wenn
  Adresse oder Seitentext sich ändern. Vorher traf "Konto" auch "Konto
  löschen". Passwortfelder werden ohne Textwert und ohne Länge beantwortet;
  React-Seiten brauchen den nativen Setter, sonst erfährt React nichts.
- Office-Aufträge nutzen dieselbe Wert- und Prüflogik wie die direkten
  Befehle: Zahlen bleiben Zahlen, der Append-Vergleich verlangt Wachstum.

### Makros, Aufzeichnung, GUI-Enter (30 bis 34, 72, 81)

- Fehlende Optionen in `typeInto`, `typeKeys`, `shot` und unlesbare Bereiche
  in `excelRange` sind Fehler statt Absturz oder leerer Liste (eine leere Liste
  liest sich wie leere Zellen). `undefined` wird nicht als Wort "undefined"
  getippt. Ein Timeout beendet `retry()` sofort statt als fehlgeschlagenen
  Versuch weiterzulaufen.
- Fenstertitel sind Daten: In Makro-Kommentaren können `\r` oder U+2028 den
  Kommentar beenden und Folgetext zu Code machen; Namen werden mit passender
  JavaScript-Quote geschrieben. Assertions prüfen dieselbe Fensterliste wie
  der Schritt und ordnen "gone" dem richtigen Fenster zu. Ein Schritt ohne
  Namen wird Kommentar statt Press auf "".
- Aufzeichnung wandelt Klicks nach dem Lauf in Elemente um. Hat ein Klick
  seinen Dialog schon geschlossen, lag darunter ein anderes Element; jetzt muss
  das Element unter der Koordinate dasselbe sein, sonst gilt der Klick als
  unbrauchbar. Rechtsklick und Leertaste werden nicht als Klick aufgezeichnet,
  Edit-Felder und Fenster liefern nicht ihren Inhalt als Namen. Fehler der
  Hooks und des Schreibens werden gemeldet, alte Datei nicht geleert.
- Elementpfade geben jede COM-Referenz genau einmal zurück: `defer` nimmt den
  Receiver beim Ausführen, nicht beim Registrieren, dadurch wurde doppelt und
  letztlich auf freigegebenen Speicher zugegriffen.
- Enter im GUI erreicht Nicht-Buttons: Ein fensterweiter Shortcut nahm die
  Nachricht aus walks Loop, eine mehrzeilige Textbox bekam keinen Zeilenumbruch.
  Die Textbox hat jetzt einen eigenen Shortcut, walk fragt das fokussierte
  Control zuerst; `\n` wird als `\r\n` gesetzt. Read-only bleibt unverändert.
- Tray-Symbol per Tastatur erreichbar: Kontextmenü mit demselben Callback,
  Kontextmenü-Taste öffnet es.

### Browser: CDP, Relay, Pipe (38 bis 51)

- CDP-Nachrichten werden vollständig zusammengesetzt (Fragmentierung nicht
  als ganze Nachricht werten), Ping mit Pong beantwortet, Rahmengröße vor
  `makeslice` geprüft (32-bit Überlauf), ein Befehl gilt pro Verbindung
  nacheinander statt Antworten zu vermischen; Schreib- und Handshake-Zeit haben
  ein Limit. Nach einem Timeout mitten in einer Nachricht ist die
  Streamposition unbekannt, die Verbindung wird geschlossen.
- CDP hängt sich nur an die Seite des Browsers, dem das Profil gehört: Die
  `DevToolsActivePort` überlebt den Browser, Windows vergibt den Port später
  neu; die Browser-ID wird gegen `/json/version` verglichen. Eine noch nicht
  gelistete Seite lässt tes warten statt am Browser-Endpoint zu landen, wo
  `Page.navigate` und `Runtime.evaluate` fehlen.
- Relay nur mit Token aus der Profildatei, Limit 8 MiB, Eingaben zweier
  Clients nicht verzahnt. Vorher nahm der Relay jeden Verbindungsaufruf an
  `127.0.0.1` an, und ein HTTP-POST mit führendem NULByte umging die
  JSON-Prüfung. Ein Request ohne Token beendet die Verbindung.
- Pipe gibt Argumente vollständig weiter (Quoting; Profilpfad mit Leerzeichen
  wurde sonst geteilt) und vererbt nur die eigenen Handles über eine
  Attributliste. Vorher erbte der Browser tes' Pipe-Enden und tes die des
  Browsers, wodurch keine Seite das Ende der anderen sah und Prozesse
  hängen blieben. Bei Startfehler werden die Handles ebenfalls geschlossen.
- Ereignisse werden sofort beim Eintreffen verarbeitet statt in einer Queue
  von 256, die nur ein wartendes Kommando leerte: Sonst fielen genau die
  wichtigen Ereignisse weg, bei WebKit sogar die Antwort selbst (die als
  Ereignis verpackt kommt), und Befehle liefen in den 20-Sekunden-Timeout.
  Firefox nutzt den Execution Context des Main Frame, nicht den neuesten (der
  konnte in einem Iframe oder Popup liegen). Beendete Engines lassen wartende
  Befehle sofort scheitern.
- Browser-Skriptwerte kommen unverändert zurück: Strings nackt, alles andere
  als JSON, NaN als JSON-kompatibler Wert; ein Go-float druckte sonst
  Exponentialschreibweise, Maps als `map[a:1]`. `Page.navigate` mit
  `errorText` ist ein Fehler statt Erfolg.
- Ein Tastendruck ist ein Zug mit richtigem DOM-Namen und Keycode: Juggler
  tippte bei doppeltem keydown zweimal, Chromium deutete Satzzeichen als
  Delete/Home/Pfeil. Eine gemeinsame Tabelle für beide Engines.
- Unmöglicher Browserstart wird abgelehnt: `fox`/`webkit` ohne `--exe`
  starteten still Chrome (Firefox ohne `--user-data-dir` im Nutzerprofil);
  unbekannte Engine wird vor dem Fenster abgelehnt. Ein Fehlstart hinterlässt
  kein leeres tes-Fenster mit Exit 0. Edge wird ohne `--exe` gefunden (die
  Suche sah nach `chrome.exe` in Edge-Ordnern). `--attach` verlangt kein
  installiertes Chrome; freie Wörter ohne Flag werden abgelehnt.
- tes lässt Fenster in Ruhe, die es nicht bewegen soll: Standardmodus bewegt
  den Browser nicht bei tes-Resizes, `--overlay` funktioniert ohne
  `--separate`-Sieg, Aktivierung holt den Fokus nicht aus dem Adressfeld.
  Eingebettet wird das erste sichtbare Fenster ohne Owner, nicht irgendein
  Tooltip/Menü; die Suche nutzt user32, weil UIA-Objekte dem Main-Thread
  gehören. `--attach --embed` nimmt nach Schließen nicht das nächste Fenster
  des Nutzer-Browsers.
- `--keep` und `--attach` geben das eingebettete Fenster vor tes-Schluss
  zurück: Windows zerstört Kindfenster mit dem Parent, auch fremde Prozesse.
  Stil, Platz und Taskleisten-Knopf werden wiederhergestellt.
- Ein einzubettender Browser kommt ohne Aktivierung: Start mit
  `SW_SHOWNOACTIVATE` und außerhalb des Bildschirms, weil Chromium
  `--window-size`/`--window-position` als Wunsch nach normalem Fenster liest
  und ein `SW_HIDE` von sich aus wieder aktiviert. WebKit bekommt
  `--no-startup-window`, sonst wird ein leeres Fenster eingebettet.
- `browser --headless` treibt Seite und Relay ohne fenster; Chromium startet
  mit DevTools-Pipe zusätzlich zum Port, damit ein unbemannter Browser nicht
  bei tes-Kill liegen bleibt. Standardsandbox bleibt.
- Hilfe nennt nur existierende Flags und das echte Profil (`--size` gibt es
  nicht).

### Lesen, Fensterliste, gemeinsame Schalter, Aktionskern (52 bis 64)

- `--reading-order` behält jedes Element: Ein einzelnes Element neben zwei
  Spalten wurde nach eigener Position eingeordnet statt gedroppt und sein
  UIA-Referenz nicht geleakt. Koordinaten sind signed, sonst wird -1920 zu
  4294965376 und Zeilen über Monitorränder sortieren falsch.
- Argumente nach `--pick` und Exitcodes folgen der Doku: `read --pick 4 6 30`
  nahm die 6 als Titel und die 30 als Tiefe; ungültige Argumente werden
  abgelehnt. Argumentfehler Exit 2, fehlendes Fenster Exit 5.
- Jeder Baumlauf beendet einen tiefen Zweig, nicht das Fenster. Vorher fehlte
  alles hinter Words Ribbon, ohne Hinweis. Abgeschnittene Läufe sagen, dass
  sie unvollständig sind (Provider-Fehler nicht als "keine Elemente",
  Sibling-Limit erreichbar, Dialogbericht beachtet Zeitlimit, `find` meldet
  Limit statt "nicht gefunden", `-s 0` heißt kein Limit). Die Tests fahren
  echte Walk-Läufe auf einem UIA-Baum aus Go-Structs mit COM-vtables unter
  `GOOS=windows go test`, ohne Fenster.
- Ein verschwundenes Element wird erkannt: Die Bindung liefert lokalisierten
  HRESULT-Text, die Klassifikation suchte darin "0x". Dadurch war jeder
  Lesefehler "final", der Zweig zum Überspringen lief nie und der Nutzer sah
  eine fremde Meldung. Der Fehlercode wird jetzt aus dem Fehler gelesen.
- Namen und Nummern treffen das gemeinte Fenster: Die Ablehnung nennt echte
  Listennummern statt eigener Zählung; `--in` vergleicht Titel, Klasse und
  Prozess statt die gedruckte Zeile (sonst traf `--in 1` fast jedes Fenster);
  `--in pid:-1` heißt kein Limit, `id:` leer trifft nichts.
- Fremder Text kann die Ausgabe nicht brechen: Steuerzeichen werden beim
  Drucken zu Leerzeichen, Matching und JSON behalten das Original. JSON
  schreibt leere Listen statt null; nicht kodierbare Ausgabe ist Exit 1 statt
  `{}` mit Exit 0.
- Gemeinsame Schalter wirken oder werden abgelehnt: `--sink`/`--act-log` für
  alle Befehle, `--filter` nur für `events`, `--coords`/`--reading-order` nur
  für den `read`-Baum, sonst Exit 2. Vorher wurden sie still ignoriert, auch
  in Beispielen der Hilfe.
- Aktionskern: Kein zweiter Klick nach BM_CLICK (vorher Doppeldruck); ein
  nicht postbarer Aufruf gilt nicht als gesendet; eine fehlende Legacy-Schicht
  ist "nicht geliefert" (Exit 4). Bei der Inhaltsprüfung mit 150-ms-Budget ist
  eine abgeschnittene Lesung kein Zeuge. Der Fokuswächter erkennt auch Ziele
  ohne eigenes Handle im Vordergrundfenster (WPF/XAML/Web), damit er den
  eigenen Dialog nicht bekämpft. Nach Legacy- und BM_CLICK-Drücken wird der
  Fokus zurückgegeben; Vordergrundwechsel zählen nur, wenn sie zum Zielprozess
  gehören.
- Dialognummer in `read --dialogs --press N`: ohne Default-Button wird nichts
  gedrückt, sondern die Liste genannt; vorher war es erst der Knopf in
  Lesereihenfolge (oft Schließen im Titelbalken). `DM_GETDEFID` nur an echte
  `#32770`-Fenster und mit 500 ms Limit, weil die Nummer `WM_USER` ist und
  andere Fenster sie anders deuten.
- Prozessnamen sind thread-sicher (Actor und Browserfenster schrieben dieselbe
  Map, Go beendet den Prozess bei concurrent map writes). Tabellenzeilen-Test
  erreicht jetzt die Mehrheitsregel, die er nennt.
- `latency` lehnt unbrauchbare Argumente ab: Titel neben der Fensterliste,
  `--in` neben `--pick`, `--rounds -1` (endlos). Grund des Lesefehlers steht
  in der Probe statt immer "window not found".

### GUI und Skripte (66 bis 74, 79 bis 81)

- GUI-Skriptoptionen ohne Wirkung, Tippfehler, doppelte Namen, falsche Typen
  brechen mit Datei, Zeile, Spalte ab, statt ein falsches Fenster zu bauen.
  `hbox`/`grid` legen nach Namen an (vorher nur explizites Layout-Option),
  leere combo-/listBox lassen nicht mehr das ganze Fenster scheitern, Zellen
  zeigen Werte wie JS (`null` leer, keine Exponentialschreibweise),
  `value("list").index` funktioniert wie dokumentiert.
- GUI-Elemente wirken auf jede akzeptierte Option: `disabled` graut überall
  aus, `radioButton` meldet `checked` und startet checked, `tree` hat
  zugänglichen Namen/onSelected/Auswahltext, Tabellennamen sitzt auf der
  fokussierbaren Liste (Screenreader sagte vorher nur "List"), Toolbar nimmt
  dieselben Einträge wie Menü und zeigt Text (Standardstil war bild-only).
  Rückgelesen an Fenstern vor und nach der Änderung.
- Ticks: Jeder Tick hat seine eigene Busy-Marke (zwei gleiche Intervalle
  teilten eine, einer lief nie); Laufzeit wird um den echten Lauf gemessen,
  nicht um walks Synchronize; riesige Intervalle werden abgelehnt statt
  negativ zu überlaufen; `act` mit `then` vor `window(...)` wartet auf das
  Fenster; Fehler in `then` werden mit Stack geschrieben und gezählt; kein
  Callback läuft nach Fensterschluss auf toten Controls; Ereignisliste wächst
  nicht unbegrenzt.
- Werte überleben ein Ergebnis, das nicht schreibbar ist (NaN/Funktion/Zyklus
  oder voller Pfad): Die Zeile auf stdout kommt zuerst und enthält die Werte,
  Exit bleibt 1. `scriptErrors` steht im Ergebnis wie `skippedTicks` und
  `droppedEvents`, weil stderr eines Fensterprogramms leicht verloren geht.
- Ein Satzzeichen ist kein Menü-Shortcut: "Ctrl+." wurde Ctrl+Delete, weil
  Zeichen als Keycode gedeutet wurden; unbekannte Shortcuts werden gemeldet.
- `gui --no-activate` verhindert walks Erstfokus (der das Fenster aktiviert,
  obwohl walk es nicht aktiviert anzeigt); `--hidden` zeigt das Fenster nie.
  Beides am sichtbaren Desktop gemessen.
- `--desktop NAME` führt Befehle auf einem nie sichtbaren Desktop aus: Fenster,
  Fokus und Vordergrund gehören dorthin, Screenreader liest nichts, ein
  zweites tes mit demselben Namen liest/drückt dort, und das Kind endet mit
  dem startenden tes.
- Dialogbestätigung vergleicht ganze Buttonnamen ohne Mnemonic-Zeichen, nicht
  Präfixe: "no" passte sonst auf "Now restart", "close" auf "Close and
  discard".
- Ein Vergleich ohne Daten ist nicht "gleich": `compare-ranges.sh` meldete
  Exit 0 "equal", wenn `jq` scheiterte (Pipe verbirgt den Fehler, zwei leere
  Listen sind gleich); `compare-sheet.sh` meldete alle Zellen fehlend, wenn
  ebenezer die Datei nicht lesen konnte. Beide enden jetzt mit 1 und sind
  ausführbar wie im Handbuch genannt.

### Release, Proben, Abhängigkeiten (75 bis 78)

- `SHA256SUMS` wird nicht mehr angehängt (alte und neue Summe derselben Datei
  ließen `sha256sum -c` scheitern), keine vorhersagbare `/tmp`-Datei
  (Race/Symlink-Angriff), `build-tes.sh` lehnt unbekannte Argumente ab (sonst
  stiller Debug-Build). Jobs, die fremden Tag-Code ausführen, haben nur
  Lesezugriff; Schreibrecht hat nur der Publish-Job. Release nur für
  existierenden Tag (`--verify-tag`), manueller Lauf und Tag-Push
  veröffentlichen nicht parallel.
- `cleanup-leftovers.ps1` listet standardmäßig nur und beendet erst mit
  `-Stop`: Vorher tötete es jeden Explorer mit `/factory` (kann ein offenes
  Ordnerfenster sein) und jedes Word/Excel ohne Hauptfenster (kann ungespeicherte
  Arbeit eines Treibers halten). `sendtext-front.ps1` sucht seine Ready-Datei
  nicht mehr unter einem Windows unbekannten WSL-Pfad (alte Datei startete tes
  zu früh).
- Abhängigkeiten wegen erreichbarer Sicherheitslücken: `golang.org/x/text`
  0.41.0 (GO-2026-5970, GO-2026-6629 über goja), Go 1.27.5 (vier erreichbare
  net/http- und encoding/json-Findings in 1.27.4). `go.mod` nennt die Version,
  mit der der Release-Workflow baut.

## Übertragbare Lehren

1. **ABI-Grenzen exakt nach C-Seite deklarieren.** Ein falscher Callback-Typ
   fällt nicht beim Übersetzen auf, sondern als Stackdrift pro Ereignis oder
   als gelegentlicher Absturz. Rohe Zeiger, die eine C-Seite hält, brauchen
   eine Go-Referenz, sonst räumt der GC sie weg. Gilt für COM, cgo, Syscalls,
   Callbacks.
2. **Verwerfen ist kein Rate-Limit.** Rate-Limits dürfen verzögern, nicht
   Ereignisse löschen, und müssen pro Objekt unterscheiden. Ein verworfenes
   Ereignis ist ein fehlender Beweis.
3. **Erfolg ist Wirkung, nicht Rückkehr.** Exit 0 nur, wenn tatsächlich
   verglichen/gelesen/geschrieben wurde. Leeres Bild, Timeout, unveränderter
   Text, abgeschnittene Lesung und eine Anzeige statt des Inhalts sind kein
   Beweis. Nach jedem Schreiben den Inhalt prüfen, nicht die Darstellung.
4. **Eigene Exitcodes und Kanäle sind Teil des Vertrags.** Nicht gefunden,
   mehrdeutig, Argumentfehler, verweigert, geliefert ungeprüft bekommen
   getrennte Codes; Ergebnisse auf stdout, Diagnose auf stderr. Ein JSON-Befehl
   darf auf stdout nichts anderes schreiben. Fehlerende mit Exit 0 ist ein
   stiller Vertragsbruch.
5. **First match ist die Fehlerklasse, nicht ein Fall.** Teilstring-Suche,
   erster Map-/Listentreffer, Index aus der Trefferliste als Fensternummer und
   Prozess- statt Fensterbindung sind dieselbe Krankheit. Mehrdeutigkeit
   verweigern, exakte Treffer bevorzugen, Nummern aus derselben Liste beziehen,
   Ziele an Identität (Handle+Prozess) binden, leere Suchtexte abweisen.
6. **Wachen vor Suche und in beiden Zweigen prüfen.** Eine Policy nach der
   Suche ist zu spät; ein Fehlerzweig, der ungeprüft in den Rest fällt, umgeht
   die Sperre. Nur Änderungen des Zielprozesses zählen als Fokusraub, und ein
   Wächter gibt auf, wenn das Ziel geschlossen oder modal blockiert ist.
7. **Klasse prüfen, nicht nur Handle.** `WM_SETTEXT` an ein Nicht-Edit setzt
   dessen Titel und antwortet TRUE; eine erfolgreiche Rückmeldung ohne
   Klassenprüfung ist eine Lüge. Dasselbe Prinzip bei `DM_GETDEFID` nur an
   echte Dialogfenster.
8. **Identität vor Zustandswechsel belegen.** Nachträgliche Deutung (Klick
   nach geschlossenem Dialog) braucht Identitätsvergleich. Ein Zeuge, der auf
   einem unvollständigen Lauf beruht, ist keiner. COM-Referenzen genau einmal
   freigeben; `defer`-Receiver erst beim Ausführen binden.
9. **Lokale Ports sind nicht privat.** Jede andere Anmeldung und jede Webseite
   erreicht `127.0.0.1`. Token verlangen, Größe begrenzen, Request ohne Token
   beenden. Vererbte Handles explizit steuern; sonst halten sich Prozesspaare
   gegenseitig am Leben und niemand sieht das Ende des anderen.
10. **Protokollrahmen ernst nehmen.** Fragmentierung zusammensetzen, Ping/Pong
    nicht leeren Text nennen, Längen vor Allokation prüfen, ein Befehl pro
    Verbindung, Zeitlimits auch für Schreiben/Handshake. Nach Timeout mitten in
    einer Nachricht ist die Position unbekannt: Verbindung schließen, nicht
    weiterlesen.
11. **Engine-Eigenheiten aus Quellen/Fehlermeldungen lesen, nicht raten.**
    Key-Namen und Keycodes unterscheiden sich je Engine; ein Klick ist ein
    Klick; `Page.navigate` meldet Lade-Fehler in `errorText`; fremde Profile
    nie ohne `--user-data-dir` starten; ein Browser ohne --exe ist kein Chrome.
12. **Ausgabe-Hygiene.** Steuerzeichen aus fremdem Text neutralisieren, aber
    Original für Matching/JSON behalten; leere JSON-Listen statt null;
    Kodierfehler sind Fehler; bei Reihenfolge "Ergebnis retten" erst die
    Ergebniszeile schreiben, dann Datei-/Seiteneffekt versuchen.
13. **Hilfe und Wirklichkeit koppeln.** Jeder dokumentierte Schalter tut etwas
    oder wird mit Exit 2 abgelehnt; Optionen, die sich gegenseitig
    ausschließen, werden abgelehnt; Beispiele in der Hilfe sind Aufrufe, die
    funktionieren müssen. Release-Skripte nur auf existierende Tags, nur der
    Publish-Job hat Schreibrecht, Checksummen werden neu geschrieben statt
    angehängt; Aufräumskripte listen standardmäßig nur.
14. **Tests ohne Fenster, wo möglich; am echten Fenster, wo Fokus zählt.**
    Reine Logik als Go-Tests auf jedem Host (`cdp.go`, `gui_script.go`),
    UIA-Walks auf Go-Structs mit COM-vtables unter `GOOS=windows go test`,
    Smoke-Skripte auf unsichtbarem Desktop. Ein Test, der eine Regel nur nennt
    (Mehrheit, Fehlerfall, Fokus-Rückgabe), muss sie auch auslösen.
