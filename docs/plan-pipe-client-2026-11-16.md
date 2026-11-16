# Plan: Pipe-Client für Playwright-Firefox und Playwright-WebKit (chen)

Stand: 2026-11-16. Autor: Hermes, aus dem playwright-core-Klon und eigenen Messungen.
Ziel des Plans: eine belastbare Entscheidung, ob chen die beiden Engines ohne CDP
steuern kann, und wenn ja, mit welchem Aufbau.

## 1. Was gesichert ist

Transport (Quelle /root/traumtank/node_modules/playwright-core, heute gelesen):
- browserType.js:253-257: ohne CDP-Port und mit Pipe-Unterstützung nimmt Playwright
  `PipeTransport(stdio[3], stdio[4])`, also die Dateideskriptoren 3 und 4 des
  Kindprozesses. Chromium bleibt WebSocket.
- utils/pipeTransport.js:25-80: jede Nachricht als 4 Byte Länge (little endian)
  plus UTF-8-JSON. Kein HTTP, kein Handshake, keine Kopfzeilen.
- firefox.js:80-97: Start mit `-no-remote -profile <dir> -juggler-pipe`, bereit
  bei der stderr-Zeile `Juggler listening to the pipe`.
- webkit.js:62-97: Start mit `--inspector-pipe`, dazu `--user-data-dir`,
  `--headless` und `--no-startup-window`.
- Methodensatz Firefox (Juggler): Browser.*, Page.*, Runtime.evaluate; kein
  Runtime.callFunctionOn; eigene Methoden wie Page.adoptNode, Page.crashed,
  Heap.collectGarbage.
- Methodensatz WebKit: Target.*, Page.*, Runtime.*, Emulation.*, DOM.*.
- Binaries: strings zeigen `WKInspectorInitializeRemoteInspectorPipe` in
  Playwright.exe und `juggler-pipe` in firefox.exe; keinen TCP-Schalter.

chen heute:
- cdp.go (333 Zeilen) hat den ganzen Ablauf für CDP: dialWS, call(method, params)
  mit id-Zählung, writeFrame/readFrame. Das ist die Blaupause; nur der Transport
  ist ein anderer.

## 2. Das Kernproblem

Playwright läuft in Node. Node kann auf Windows Dateideskriptoren 3 und 4 an ein
Kind weitergeben, weil es die STARTUPINFO-Struktur mit dem Feld `lpReserved2`
füllt; die MSVC-C-Laufzeit des Kindes baut daraus ihre fd-Tabelle, und genau
diese fds liest Juggler/WebKit.

Go kann das nicht: os/exec sagt zu ExtraFiles ausdrücklich "This field is not
supported on Windows" (Go-Quelltext os/exec/exec.go:230). Und ein Win32-Handle
ist kein fd; ohne den CRT-Block sieht der Browser auf fd 3 nichts.

Eigene Beobachtung heute: firefox.exe mit `-juggler-pipe` aus WSL gestartet
liefert sofort Exit 0, keine Ausgabe, der eigentliche Browser läuft als
abgelöster Prozess weiter. Der Launcher ist also nicht der Halter der Pipe, und
das muss vor jedem Client geklärt werden.

## 3. Vier Wege, mit Bewertung

A) lpReserved2 selbst bauen (der getreue Weg)
   Go ruft CreateProcessW direkt auf (syscall.SysProcAttr bietet das Feld nicht),
   baut den CRT-Block: 4 Byte Anzahl, dann Flags, dann Handles, dazu die
   Pseudodeskriptoren für stdin/stdout/stderr. Damit bekommt das Kind fds 3 und 4.
   Kosten: ein Abend für den Prototyp, Risiko mittel (Format ist nicht
   dokumentiert, aber in MSVC-CRT-Quellen und ReactOS nachlesbar).
   Nutzen: identisch zu Playwright, keine Fremdabhängigkeit.

B) Prüfen, ob die Engines auch stdin/stdout lesen
   Wenn Juggler ohne fd 3 auf stdin zurückfällt, ist der ganze CRT-Zauber unnötig:
   chen startet mit os/exec und redet über stdin/stdout.
   Kosten: eine Stunde Test. Wahrscheinlichkeit: niedrig, aber der Test ist billig
   und würde den Plan halbieren.

C) TCP, falls Juggler es doch kann
   Der Fehlertext in firefox.js:75-77 ("Use the port parameter instead of
   -juggler argument") deutet auf eine Portvariante. strings zeigt keinen
   Schalter, aber ein Test mit `-juggler=127.0.0.1:9277` klärt es in fünf Minuten.
   Wenn ja: nur ein net.Conn, kein CRT, kein Handle.

D) Node-Helfer als Vermittler (Rückfall, nicht Ziel)
   Ein kleines Node-Skript startet den Browser mit Playwright und reicht Befehle
   über eine Pipe weiter. Funktioniert sicher, aber chen bekommt eine
   Node-Abhängigkeit und eine zweite Fehlerquelle. Nur wenn A, B und C scheitern.

## 4. Entscheidungstore, in dieser Reihenfolge

Ergebnis vom 16.11.2026, 21:15: Tor 1 und Tor 2 gescheitert, Tor 3 gelungen.
Der CRT-Block laesst sich aus Go bauen, eine echte Engine antwortet darueber.
Prototyp: experiments/pipefd/main.go.

T1 (5 Minuten, GESCHEITERT 20:55): Firefox mit
  `-juggler=127.0.0.1:9277` startet (sieben Prozesse), aber kein Port
  lauscht. Kein TCP-Weg.
  firefox.exe -headless -no-remote -profile <tmp> -juggler=127.0.0.1:9277 about:blank
  Prüfen: lauscht Port 9277?
  Weiter, wenn ja. Bei nein: T2.

T2 (eine Stunde, GESCHEITERT 20:58): beide Engines lehnen stdin und
  stdout ab. Firefox mit -juggler-pipe und WebKit mit --inspector-pipe
  (je --headless): der Launcher endet sofort mit Code 9, das Schreiben
  bricht mit Broken pipe, null Bytes zurueck. Ohne den geerbten
  Dateideskriptor 3 startet keine der beiden Engines.
  firefox.exe -headless -no-remote -profile <tmp> -juggler-pipe, stdin offen
  halten, ein JSON `{"id":1,"method":"Browser.enable","params":{}}` mit
  4-Byte-Länge senden.
  Kriterium: irgendeine Antwort auf stdout. Bei nein: T3.

T3 (ein Abend): lpReserved2-Prototyp in Go
  Eigenes kleines Programm (nicht chen), das CreateProcessW mit lpReserved2 baut,
  firefox startet und die ersten Bytes von fd 4 liest.
  Kriterium: ein vollständiges JSON-Objekt, oder die Handshake-Zeile.
  Bei Erfolg: T4. Bei Misserfolg: Weg D oder Abbruch.

T4 (zwei Stunden): dasselbe für WebKit
  Playwright.exe --inspector-pipe, Prüfkriterium: ein Target.targetCreated-Ereignis
  oder eine Antwort auf Target.getTargets.

## 5. Aufbau des Clients, wenn T3 oder T2 trägt

Neue Dateien, jede mit einer Aufgabe, nichts in cdp.go hinein:
- pipeconn.go: Verbindung und Rahmen. writeFrame: 4 Byte LE Länge, dann JSON.
  readFrame: Länge lesen, vollständig nachladen, JSON zurückgeben. call(method,
  params) mit id-Zähler und einer map von id auf Antwortkanal, dazu ein Verteiler
  für Ereignisse. Das entspricht call/writeFrame/readFrame in cdp.go:144-260,
  nur ohne WebSocket-Handshake.
- pipespawn_windows.go: Start des Browsers samt Übergabe der beiden Handles.
  Eine Funktion, die entweder os/exec mit stdin/stdout nutzt (Weg B) oder
  CreateProcessW mit lpReserved2 (Weg A). Nach außen dasselbe: zwei *os.File.
- juggler.go: Adapter für Firefox. Sein Vokabular: Browser.enable,
  Browser.newPage, Page.navigate, Runtime.evaluate, Page.describeNode.
- webkitpipe.go: Adapter für WebKit. Target.getTargets/Target.attachToTarget,
  Page.enable, Page.navigate, Runtime.evaluate, Runtime.callFunctionOn.

Regeln, die der Umbau einhält (drei Schichten aus dem AGENTS.md):
- Der Pipe-Client ersetzt nur den Steuerweg, nie die Fensterlogik. SetParent,
  Platzierung und Fokus bleiben, wo sie sind.
- Ein neuer Schalter am Browserbefehl: --engine chromium (heute), juggler (FF),
  webkit-pipe (WK). Vorgabe bleibt, was heute läuft.
- Der Startablauf bleibt: Browser starten, Fenster holen, einbetten, dann
  verbinden. Die Pipe ändert daran nichts.

## 6. Abnahme je Engine

Für jede Engine drei Prüfungen, alle an einer lokalen Seite:
1. Inhalt: chen read zeigt Überschrift und Eingabefeld aus der Seite.
2. Navigation: Page.navigate auf eine zweite Seite, danach zeigt chen read die
   neue Überschrift.
3. Hintergrund: chen act text/type liefert confirmed mit raised false, der
   Vordergrund bleibt beim Terminal.

Zusätzlich bei WebKit: das Fenster (Titel "Playwright") lässt sich einbetten, und
chen read sieht den Seitenbaum. Ist das nicht der Fall, ist WebKit für einen
Screenreader-Nutzer wertlos, egal wie gut die Pipe läuft.

## 7. Risiken und Abbruchkriterien

- Abbruch, wenn T1 bis T3 scheitern und Weg D nicht gewollt ist. Dann bleibt das
  Ergebnis: beide Engines sind für chen nicht ohne Node erreichbar.
- Risiko Ablösung: Wenn firefox.exe seinen Prozess ablöst, erbt der neue Prozess
  die fds nicht. Prüfen heißt: Handle des Pipe-Endes beim abgelösten Prozess
  suchen, nicht beim Launcher.
- Risiko Virenscanner: Ein CreateProcessW mit selbstgebautem lpReserved2 kann
  Securepoint auf den Plan rufen. Vorher eine Probe mit harmlosem Zielprogramm.
- Risiko Umfang: Juggler hat weniger Methoden als CDP. Was chen heute per
  Runtime.evaluate macht, muss auf Page.navigate und Runtime.evaluate passen;
  fehlt eine Methode, ist die Engine nur teilweise steuerbar.

## 8. Aufwand

- Tore T1 bis T4: etwa ein Arbeitstag, überwiegend Warten und Messen.
- Client und zwei Adapter: 300 bis 450 Zeilen Go, ein bis zwei Tage mit Abnahme.
- Gesamt: zwei bis drei Tage, davon ein Tag auf Risiko (lpReserved2).

## 9. Nicht Teil dieses Plans

- Kein Umbau an der Einbettung, am Fokus oder an der Hülle.
- Kein Ersatz von CDP für Chromium.
- Keine Änderung an Playwright oder an den Browser-Builds.

## 10. Tor 3: Prototyp und Messung (16.11.2026, 21:00 bis 21:15)

Prototyp experiments/pipefd/main.go, eigenes Modul, baut als
GOOS=windows GOARCH=amd64. Er tut drei Dinge:
- baut aus NUL-Handles fuer fd 0 bis 2 und zwei Pipes fuer fd 3 und 4 den Block:
  4 Byte Anzahl, je 1 Byte Flags (FOPEN|FDEV fuer 0 bis 2, FOPEN|FPIPE ab 3),
  dann je ein HANDLE
- startet per CreateProcessW mit eigenem STARTUPINFOW, weil x/sys die Felder
  cbReserved2 und lpReserved2 nicht kennt und die Struktur deshalb ausgeschrieben
  ist
- schickt JSON und protokolliert, was zurueckkommt

Messung 1, eigenes Kind: cbReserved2=49, count=5, fd3=0x174, fd4=0x180, der
Rahmen kam unveraendert an, die Antwort ebenso, ELTERN_OK.

Messung 2, WebKit: Playwright.exe --inspector-pipe --headless. Der Prozess
bleibt stehen (kein Exit 9 wie ohne Block) und antwortet. Zuerst mit
Laengenpraefix falsch (-32700 "Message must be in JSON format"), dann richtig:
WebKit will JSON mit einem Nullbyte am Ende, keine Laengenpraefix.

Der Protokollkopf ist dabei nicht CDP, sondern die Domain Playwright:
- Playwright.enable -> result {}
- Playwright.createContext -> browserContextId 8000000000000002
- Page, Target, Runtime, DOM, Network gibt es an diesem Endpunkt nicht,
  jeweils -32601 "domain was not found"
Diese Domainnamen stehen auch in wkBrowser.js der Client-Seite.

Messung 3, Firefox: der Prozess bleibt stehen, es kommen aber keine Bytes.
Vermutung: firefox.exe loest sich ab und der abgeloeste Prozess hat die CRT-fds
nicht mehr. Offener Punkt; WebKit genuegt fuer den Beweis, dass der Weg traegt.

Folge fuer den Plan: der Transport ist je Engine verschieden.
- WebKit: JSON plus Nullbyte, Domain Playwright fuer Browser und Kontext,
  danach Seitenbefehle ueber den Seiten-Proxy.
- Firefox: erst das Abloesen klaeren, dann Rahmen und Domainnamen.
