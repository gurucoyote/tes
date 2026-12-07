# Plan Weg 3: Playwright-WebKit (WinCairo) klären und Ausschlussprobe durchführen

Stand: 2026-11-16
Kandidat: WebKit aus dem Windows-Playwright-Download (Rang 3 - letzter Platz, hohes Ausfallrisiko für NVDA)
Wichtig vorab: WebKit unter Windows ist kein Apple-Safari-Browser, sondern ein reduzierter WinCairo-Testport für Playwright (Vermutung). Wegen des erwarteten Fehlens sowohl eines Standard-Steuerprotokolls als auch der NVDA-Lesemodus-Unterstützung plant dieses Dokument zuerst eine kurze, zerstörungsfreie 3-Schritt-Klärung (W1 bis W3) ohne jede Änderung am chen-Code.

Legende der Belegstufen:
- [A-Code]: Aus gelesener Datei im Projekt, mit Datei:Zeile.
- [B-Messnotiz]: Aus vorhandener Messnotiz in docs/, README.md oder im Skill chen-development.
- [Win-Probe]: Nur durch einen Lauf auf Windows prüfbar; Befehl und Prüferwartung stehen beim Schritt.
- Vermutung: Fachliche Annahme vor dem Download bzw. ohne außerprojektliche Lesefreigabe.


## 1. Offene Vorfrage: Was liegt im Windows-Download und hat es ein Fenster?

- Ist-Stand auf dieser Maschine:
  Weder unter /root/.cache/ms-playwright noch unter %LOCALAPPDATA%\ms-playwright existiert ein webkit-* Ordner [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:34, 37-39]. Was konkret an .exe-Dateien im Windows-Paket der hier genutzten Playwright-Generation steckt, ist vor dem Download ungemessen [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:54-57].
- Erwartetes Pfad- und Dateimuster nach npx.cmd playwright install webkit (ausdrücklich Vermutung, in Schritt W1 exakt festzustellen):
  Unter %LOCALAPPDATA%\ms-playwright\webkit-<rev>\ liegen im WinCairo-Paket typischerweise:
  - Playwright.exe und/oder MiniBrowser.exe (direkt unter webkit-<rev>\ oder in einem Unterverzeichnis wie minibrowser-win-wincairo\) als Starter/Fenster-Host,
  - dazu die nicht-interaktiven Multiprozess-Helfer WebKitWebProcess.exe, WebKitNetworkProcess.exe und WebKitGPUProcess.exe sowie WebKit2.dll / JavaScriptCore.dll / cairo.dll.
- Hat der Prozess ein eigenes Top-Level-Fenster?
  Offen bis Schritt W2 [Win-Probe]:
  - Die Hilfsprozesse (WebKitWebProcess.exe usw.) haben kein eigenes Anwendungs-Top-Level-Fenster.
  - MiniBrowser.exe (bzw. Playwright.exe ohne Headless-Schalter) besitzt im WinCairo-Port ein einfaches Win32-Rahmenfenster (Vermutung), ABER es ist ungeprüft, ob Playwright.exe bei direktem Aufruf ohne angeschlossene Playwright-Steuerpipe überhaupt offen bleibt und eine übergebene URL lädt oder sofort beendet.


## 2. Was am heutigen chen-Code und bei NVDA bricht

1. Kompletter Ausfall des vorhandenen Steuerwegs [A-Code]:
   - WebKit spricht KEIN Chromium-CDP [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:58] und auch KEIN W3C WebDriver BiDi (Vermutung).
   - cdp.go:47-102 (DevToolsActivePort und HTTP /json/list) sowie cdp.go:261-327 (Runtime.evaluate, Page.navigate) und browserorder.go:54 laufen ins Leere [A-Code].
   - Welches Protokoll bietet der Build überhaupt, und was erreicht chen ohne Fremdbibliothek?
     Playwright patcht WebKit mit einem eigenen, internen JSON-Inspektor-Protokoll über anonyme Pipes (--inspector-pipe auf Dateideskriptoren 3/4 bzw. Standard-Ein-/Ausgabe) oder einen internen WebSocket-Schalter (Vermutung, in Schritt W1 über --help und Strings-Suche an der Exe zu klären).
     Ohne fremde Bibliothek (und ohne Node.js als Nebenprozess) müsste chen dieses undokumentierte, revisionsgebundene Playwright-WebKit-Protokoll (Browser/BrowserContext/wkPage-Domänen) komplett in Go nachbauen - bei jedem Playwright-Update droht Protokollbruch! Ohne dieses Protokoll bliebe nur der Prozess-Neustart bei jeder URL (startAt in cmd_browser.go:246-253 [A-Code]), womit chen act (click, type, text in browserorder.go:79-143 [A-Code]) komplett entfällt.

2. Alle Chromium-Annahmen in cmd_browser.go brechen [A-Code]:
   - Startflags in cmd_browser.go:140-155 (--user-data-dir, --app=, --remote-debugging-port=0, --force-renderer-accessibility) werden von WinCairo MiniBrowser/Playwright.exe nicht verstanden (Vermutung).
   - focusRenderer (cmd_browser.go:518) sucht nach "Chrome_RenderWidgetHostHWND" -> kein Treffer [A-Code].
   - captionHeight (cmd_browser.go:593) sucht nach "BrowserView" -> kein Treffer [A-Code].
   - webshells.go:25-30 (classIsChromium) greift nicht [A-Code].

3. Kritischster Bruchpunkt: Barrierefreiheit für chen (UIA) und Martin (NVDA) [Win-Probe]:
   - Anders als macOS/iOS (wo WebKit über NSAccessibility tief ins Betriebssystem integriert ist) besitzt der WinCairo-Port von WebKit unter Windows traditionell KEINE vollwertige UIA- oder IAccessible2-Dokumentimplementierung für den Webinhalt, und NVDA besitzt unter Windows KEIN VirtualBuffer-/BrowseMode-Backend für WinCairo-WebKit (starke Vermutung; NVDA führt VirtualBuffer-Backends für Chromium/IA2, Gecko/IA2, MSHTML und EdgeHTML/UIA).
   - Trifft das auf den aktuellen Playwright-WebKit-Build zu, sieht weder chen read die Elemente der Seite noch kann Martin die Seite mit NVDA im Lesemodus lesen - weder eingebettet noch im getrennten Fenster! Damit wäre das Kernziel des Auftrags ("sodass Martin die Seite mit NVDA lesen kann", docs/planner-auftrag-browser-einbetten.md:10) mit WebKit auf Windows prinzipiell unerfüllbar.


## 3. Umsetzungsreihenfolge: 3 Klärungsschritte mit hartem Abbruchtor

Vor Bestehen aller drei Prüfschritte W1 bis W3 wird in chen KEINE Zeile Go-Code für WebKit geschrieben.

### Schritt W1: Download auf Windows und Bestandsaufnahme der Binaries und Schalter

- Tun:
  1. Playwright-WebKit über Windows-PowerShell installieren.
  2. Alle .exe-Dateien unter %LOCALAPPDATA%\ms-playwright\webkit-* samt Pfad und Größe auflisten.
  3. Hilfe-/Schalterausgabe der gefundenen Starter-Exe (Playwright.exe / MiniBrowser.exe) auslesen (Achtung: falls die Exe ein reines GUI-Subsystem-Binary ist und nichts auf stdout schreibt, Ausgabe in Datei umleiten bzw. Schalter-Strings im Binary mit Select-String prüfen, ohne ein Fenster im Vordergrund stehen zu lassen).
- Prüfbefehl [Win-Probe]:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command 'npx.cmd playwright install webkit; Get-ChildItem "$env:LOCALAPPDATA\ms-playwright\webkit-*" -Recurse -Filter *.exe | Select-Object FullName, Length'
- Abnahmekriterium:
  Die genaue Liste aller ausführbaren Dateien unter webkit-<rev> liegt schriftlich vor; eindeutig benannt ist, welche Datei der Fenster-Starter ist und welche Kommandozeilenschalter (URL-Übergabe, Pipe/Inspector-Port) das Binary akzeptiert.

### Schritt W2: Top-Level-Fenster-, UIA-Baum- und NVDA-Prüfung am unveränderten Fenster

- Tun:
  1. Lokalen HTTP-Server mit probe.html (Überschrift, Text, Eingabefeld, Link) bereitstellen.
  2. Den in W1 gefundenen Starter (z. B. MiniBrowser.exe oder Playwright.exe) mit http://127.0.0.1:8099/probe.html starten und PID festhalten (Vordergrund vorher prüfen; falls das Fenster nach vorn käme, Martin vorher ansagen!).
  3. Prüfen, ob ein sichtbares Win32-Top-Level-Fenster entsteht, welche Fensterklasse es trägt (window-geometry.ps1 -Process <Prozessname>) und was ./chen32.exe read --pick pid:<PID> 15 (oder per Fenstertitel) liefert.
  4. Falls ein Fenster mit Inhalt erscheint: Martin kurz prüfen lassen, ob NVDA darin überhaupt Webseiten-Inhalt und Lesemodus anbietet. Danach Prozess per taskkill /PID <PID> sofort schließen.
- Prüfbefehl [Win-Probe]:
  ./chen32.exe windows
  ./chen32.exe read "<WebKit-Fenstertitel>" 15
- Abnahmekriterium (Hartes K.-o.-Tor 1):
  - Entsteht kein eigenständiges Top-Level-Fenster ODER liefert ./chen32.exe read keinen Dokumentbaum mit den Texten/Feldern von probe.html ODER hat NVDA im offenen WebKit-Fenster keinen Lesemodus:
    STOPP! Weg 3 (WebKit) wird an dieser Stelle als "für Windows-Screenreader unbrauchbar" geschlossen und in docs/journal/ mit den Messwerten dokumentiert. Kein weiterer Aufwand!

### Schritt W3: WS_CHILD- und SetParent-Probe über chen browser --attach PID (nur falls W2 grün!)

- Tun:
  Ohne Go-Code-Änderung den laufenden WebKit-Prozess über den vorhandenen Schalter einbetten [A-Code: cmd_browser.go:96, 484-497]:
  1. WebKit-Starter auf probe.html starten (PID merken).
  2. ./chen32.exe browser --attach <PID> --embed --title "WK-Embed-Probe" starten.
  3. Mit window-geometry.ps1 -Title "WK-Embed-Probe" prüfen, ob das WebKit-Fenster WS_CHILD (0x40000000) und parent == CustomWidget-HWND annimmt und behält, mit ./chen32.exe shot --in "WK-Embed-Probe" prüfen, ob die Fläche zeichnet, und mit ./chen32.exe read "WK-Embed-Probe" 15 den Baum gegenprüfen. Danach beide Prozesse per PID beenden.
- Prüfbefehl [Win-Probe]:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w /root/.hermes/profiles/planner/skills/software-development/chen-development/scripts/window-geometry.ps1)" -Title "WK-Embed-Probe"
- Abnahmekriterium (Hartes K.-o.-Tor 2):
  Kindfenster sitzt mit style & 0x40000000 != 0 und parent == CustomWidget-HWND auf der vollen Fläche, zeichnet sichtbar nach Größenänderung und bleibt für NVDA im Lesemodus bedienbar. Scheitert einer der Punkte -> STOPP und Ausschluss dokumentieren.

### Schritt W4: Steuerkanal und Integration in cmd_browser.go (nur falls W1, W2 UND W3 wider Erwarten grün sind!)

- Dateien: Neu wkpipe.go (oder wkinspector.go), Änderung in cmd_browser.go und browserorder.go.
- Tun:
  1. Das in W1 ermittelte WebKit-Inspektor-Protokoll (Pipe- oder Socket-Transport, JSON-Nachrichten für Navigation und JS-Auswertung) hinter dieselbe pageDriver-Schnittstelle legen wie *cdpConn.
  2. Falls der Starter nur anonymes --inspector-pipe über ExtraFiles/Stdio unterstützt (unter Windows in Go os/exec ohne ExtraFiles nur über vererbte Handle-Nummern per syscall.SysProcAttr.AdditionalInheritedHandles lösbar!): einen dünnen lokalen Loopback-Vermittler in chen browser halten, damit chen act aus einem zweiten Prozess Browser-Aufträge an den laufenden chen-browser-Prozess schicken kann.
  3. --engine playwright-webkit in cmd_browser.go verdrahten.
- Prüfbefehl [Win-Probe]:
  GOOS=windows GOARCH=386 go build -ldflags "-s -w" -o chen32.exe .
  ./chen32.exe browser --engine playwright-webkit --embed --toolbar --url http://127.0.0.1:8099/probe.html --title "WK-Test"
  Gefolgt von navigate/text/click/type über ./chen32.exe act und Aufräumen per PID.
- Abnahmekriterium:
  Navigation und Skriptauswertung antworten mit verdict:"confirmed" und raised:false; keine Fremdbibliothek in go.mod hinzugefügt.
