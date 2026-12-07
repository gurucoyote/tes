# Plan Weg 2: Playwright-Firefox auf Einbettbarkeit und BiDi-Steuerung prüfen und anbinden

Stand: 2026-11-16
Kandidat: Firefox aus dem Windows-Playwright-Download (Rang 2 - nachrangig hinter Chromium)
Wichtig vorab: Für diesen Weg darf KEIN Go-Code in chen geändert werden, bevor die drei Vorproben (Schritte F1 bis F3) auf Windows bestanden sind. Scheitert eine der Vorproben, endet Weg 2 planmäßig mit dokumentiertem Ausschluss.

Legende der Belegstufen:
- [A-Code]: Aus gelesener Datei im Projekt, mit Datei:Zeile.
- [B-Messnotiz]: Aus vorhandener Messnotiz in docs/, README.md oder im Skill chen-development.
- [Win-Probe]: Nur durch einen Lauf auf Windows prüfbar; Befehl und Prüferwartung stehen beim Schritt.
- Vermutung: Fachliche Annahme vor dem Download bzw. ohne außerprojektliche Lesefreigabe.


## 1. Voraussetzungen und Binary-Muster des Playwright-Downloads

- Ist-Stand auf dieser Maschine:
  Weder unter /root/.cache/ms-playwright noch unter %LOCALAPPDATA%\ms-playwright liegt ein firefox-* Ordner [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:34, 37-39].
- Beschaffung auf Windows [Win-Probe]:
  Über Windows-PowerShell mit einer Windows-Laufzeit (npx.cmd playwright install firefox oder python.exe -m playwright install firefox).
- Erwartetes Pfadmuster nach dem Download (Vermutung, in Schritt F1 zu belegen):
  %LOCALAPPDATA%\ms-playwright\firefox-<rev>\firefox\firefox.exe
- Hat der Build ein eigenes Top-Level-Fenster?
  JA (ohne -headless): Playwright-Firefox ist ein gepatchter Desktop-Firefox-Build und öffnet ein sichtbares Win32-Top-Level-Fenster (erwartet Fensterklasse MozillaWindowClass, Vermutung, in Schritt F2 per Win32 zu prüfen).


## 2. Was am heutigen chen-Code bei Firefox nachweislich bricht

1. Korrektur eines alten Plan-Irrtums zum Protokoll:
   In docs/plan-hintergrund-steuerung-2026-11-12.md:218-219 stand die Annahme, der Firefox-Build aus Playwright verhalte sich über CDP wie Chrome. Das trifft NICHT zu [B-Messnotiz: richtiggestellt in docs/planner-auftrag-browser-einbetten.md:65].
   - cdp.go:83 fragt fest http://127.0.0.1:PORT/json/list ab und sucht ein Target vom Typ "page" [A-Code: cdp.go:81-101].
   - cdp.go:262, 270, 277, 311 sendet die Chromium-CDP-Methoden Runtime.evaluate und Page.navigate [A-Code].
   Beides schlägt gegen Firefox fehl.

2. chens UIA-Leser sieht in Standard-Firefox keinen Seiteninhalt:
   Gemessen am 12.11.2026: chen read auf ein Firefox-Fenster lieferte über den MSAA-Proxy 353 Knoten (nur Tabs, Menüs, Panels), aber KEIN RootWebArea und null Seiteninhalt [B-Messnotiz: docs/messmatrix-2026-11-12.md:48, 55-58, 108; browserorder.go:8-9].
   Offene Frage für Schritt F2 [Win-Probe]: Ob das Setzen von user_pref("accessibility.uia.enable", true); in der profillokalen user.js des aktuellen Playwright-Firefox-Builds Mozillas nativen UIA-Anbieter soweit freischaltet, dass chen read ein Document mit Seitenknoten sieht.

3. Alle Startschalter, Klassennamen und Einbett-Annahmen in cmd_browser.go sind Chromium-spezifisch [A-Code]:
   - cmd_browser.go:140-155 übergibt --user-data-dir=..., --force-renderer-accessibility, --disable-features=CalculateNativeWinOcclusion, --app=URL und --window-size=W,H. Firefox nutzt stattdessen -profile <DIR>, -no-remote, -new-instance und <URL> (bzw. -width W -height H) und kennt KEINEN --app-Modus ohne Tableiste/Adressleiste (Vermutung).
   - cmd_browser.go:518 (focusRenderer) sucht per EnumChildWindows nach "Chrome_RenderWidgetHostHWND". Firefox besitzt kein solches Kindfenster, sondern zeichnet Oberfläche und Seite gemeinsam in MozillaWindowClass (Vermutung); focusRenderer gibt daher immer false zurück [A-Code].
   - cmd_browser.go:593 (captionHeight) sucht ein UIA-Element der Klasse "BrowserView" - existiert in Firefox nicht [A-Code].
   - webshells.go:25-30 (classIsChromium) erkennt nur Chrome_WidgetWin_* und Chrome_RenderWidgetHostHWND [A-Code].


## 3. Steuerwege für Firefox: Was chen ohne Fremdbibliothek erreichen kann

Drei Protokolle kommen technisch in Betracht (Vermutung aus Firefox-/Playwright-Architektur, am heruntergeladenen Binary in Schritt F1 per firefox.exe --help zu verifizieren):

1. WebDriver BiDi (EMPFOHLEN für Firefox, 0 neue Abhängigkeiten in go.mod):
   - Start mit --remote-debugging-port=0 und eigenem Profil (-profile <DIR> -no-remote).
   - Firefox startet seinen eingebauten Remote Agent und schreibt Port und Pfad (üblicherweise PORT und /session, Vermutung) in die Datei DevToolsActivePort im Profilverzeichnis.
   - Transport: Standard-WebSocket (RFC 6455) auf 127.0.0.1:PORT mit Pfad /session, darüber JSON-RPC mit id, method, params!
   - Warum das ohne jede neue Bibliothek in chen geht:
     chen besitzt in cdp.go:113-257 (dialWS, writeFrame, readFrame) bereits den kompletten, abhängigkeitsfreien WebSocket-Client [A-Code]!
   - Nötige BiDi-Methoden (eine neue Datei bidi.go, ca. 180 bis 250 Zeilen Go):
     a) session.new mit {"capabilities": {}} -> startet die BiDi-Sitzung.
     b) browsingContext.getTree mit {} -> liefert die Kennung contexts[0].context des offenen Tabs.
     c) browsingContext.navigate mit {"context": ctxID, "url": url, "wait": "complete"} -> ersetzt cdp.navigate.
     d) script.evaluate mit {"expression": script, "target": {"context": ctxID}, "awaitPromise": true, "resultOwnership": "none"} -> ersetzt cdp.eval, cdp.evalValue und cdp.href für browserorder.go (navigate, click, type, text) sowie Back/Forward/Reload!
   - Hinweis zu user.js im frischen Profil: Damit Firefox Verbindungen ohne Sicherheitswarnung lokal zulässt und beim ersten Start keine Willkommens-Tabs öffnet, schreibt chen vor dem Start eine kleine user.js ins Profilverzeichnis (z. B. browser.shell.checkDefaultBrowser=false, datareporting.policy.dataSubmissionEnabled=false, toolkit.startup.max_resumed_crashes=-1; genaue nötige Prefs für BiDi per [Win-Probe] in Schritt F1 bestätigen).

2. Marionette (Alternative ohne Fremdbibliothek, aber schlechter als BiDi):
   - Start mit -marionette und user_pref("marionette.port", 0); Firefox trägt den gewählten Port in prefs.js ein.
   - Transport: Rohes TCP (net.Dial("tcp", ...)) mit längenpräfixierten JSON-Arrays der Form <ByteLänge>:[0, <msgID>, "<Befehl>", {<Parameter>}] (z. B. WebDriver:NewSession, WebDriver:Navigate, WebDriver:ExecuteScript).
   - Ebenfalls ohne Fremdbibliothek in ~200 Zeilen Go baubar, aber ein altes Mozilla-Sonderformat statt WebSocket + JSON, sodass aus cdp.go nichts wiederverwendet werden kann. Nur wählen, falls --remote-debugging-port im gepatchten Playwright-Build deaktiviert sein sollte [Win-Probe in Schritt F1].

3. Juggler (NICHT empfohlen):
   - Playrights eigenes Patch-Protokoll (-juggler-pipe / -juggler). Undokumentiert, bricht zwischen Playwright-Revisionen und bringt gegenüber WebDriver BiDi keinen Vorteil für navigate/eval. Externe Go-Pakete wie playwright-go ziehen eine komplette Node-Playwright-Laufzeit nach sich und verletzen chens Abhängigkeitsregel (cdp.go:8-10 [A-Code]).


## 4. Einbett-Verhalten (SetParent / WS_CHILD) und Risiken

Offen und ausschließlich per [Win-Probe] auf Windows zu klären (Schritt F3):
1. Akzeptiert das Top-Level-Fenster von Playwright-Firefox (MozillaWindowClass) das Setzen von WS_CHILD|WS_VISIBLE (ohne WS_CAPTION abzuschneiden!) und win.SetParent(foreign, host.Handle()) wie in cmd_browser.go:467-470 [A-Code], oder baut Firefox sein Fenster neu bzw. verliert seine DirectComposition-/WebRender-Zeichenfläche (schwarze/weiße Fläche)?
2. Reagiert der Renderer auf Größenänderungen über win.SetWindowPos(foreign, 0, 0, 0, r.Right, r.Bottom, ...) (cmd_browser.go:230-231 [A-Code])?
3. Schwerstes Screenreader-Risiko (Vermutung, Prüfung in Schritt F3):
   NVDA liest Firefox über IAccessible2 (gecko_ia2) und seinen eigenen In-Process-Helper, nicht über chens UIA-Pfad. Wenn MozillaWindowClass als WS_CHILD unter einem walk-Fenster von chen32.exe hängt, ist völlig offen, ob NVDA beim Fokussieren des eingebetteten MozillaWindowClass seinen Gecko-BrowseMode aktiviert oder (genau wie beim eingebetteten Chrome am 12.11.2026 [B-Messnotiz: references/browser-einbetten.md:107-121]) den Lesemodus verweigert.


## 5. Umsetzungsreihenfolge: Erst 3 harte Vorproben, erst danach Go-Umbau

### Schritt F1: Beschaffung und Protokoll-Vorprobe (BiDi vs. Marionette) ohne Code-Änderung

- Tun:
  1. Playwright-Firefox über Windows-PowerShell installieren.
  2. Hilfeausgabe und unterstützte Remote-Schalter von firefox.exe prüfen.
  3. Frisches Testprofil anlegen, firefox.exe mit -profile <DIR> -no-remote --remote-debugging-port=0 http://127.0.0.1:8099/probe.html im Hintergrund starten und prüfen, ob DevToolsActivePort im Profilordner entsteht und ein WebSocket-Handshake auf den dort genannten Pfad (/session) mit HTTP 101 antwortet. Sofort danach per PID beenden.
- Prüfbefehl [Win-Probe]:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command 'npx.cmd playwright install firefox; $exe = (Get-ChildItem "$env:LOCALAPPDATA\ms-playwright\firefox-*" -Recurse -Filter firefox.exe | Select-Object -First 1).FullName; $exe; & $exe --help | Select-String "remote|marionette|juggler"'
- Abnahmekriterium:
  firefox.exe liegt unter %LOCALAPPDATA%\ms-playwright\firefox-*\firefox\firefox.exe vor; Start mit --remote-debugging-port=0 erzeugt innerhalb von 6 Sekunden DevToolsActivePort im Profilordner (andernfalls Rückfall auf -marionette dokumentieren).

### Schritt F2: UIA-Leseprobe für chen (mit und ohne accessibility.uia.enable)

- Tun:
  Playwright-Firefox einmal mit leerem Profil und einmal mit user_pref("accessibility.uia.enable", true); in user.js auf die lokale Probeseite starten (Hintergrund beachten) und mit ./chen32.exe read <Titel> 12 lesen; Prozess danach per PID beenden.
- Prüfbefehl [Win-Probe]:
  ./chen32.exe read "Einbettungsprobe" 12
- Abnahmekriterium:
  - Liefert accessibility.uia.enable=true ein Document mit den Überschriften, Links und Eingabefeldern der Probeseite, ist Firefox auch für chen über UIA lesbar.
  - Bleibt der Baum wie am 12.11.2026 ohne Seiteninhalt [B-Messnotiz: docs/messmatrix-2026-11-12.md:48], kann chen den Firefox-Seiteninhalt NUR über BiDi (script.evaluate), NICHT über chen read / chen find lesen. Das muss vor Weiterbau von Martin ausdrücklich akzeptiert werden.

### Schritt F3: SetParent- und NVDA-Vorprobe über --attach PID (0 Zeilen neuer Code!)

- Tun:
  chen besitzt bereits heute --attach PID --embed in cmd_browser.go:96, 484-497 [A-Code]! Damit lässt sich die Einbettbarkeit von MozillaWindowClass komplett OHNE Code-Änderung messen:
  1. Playwright-Firefox mit frischem Profil auf die lokale Probeseite starten, PID merken.
  2. ./chen32.exe browser --attach <PID> --embed --title "FF-Embed-Probe" starten.
  3. Geometrie mit window-geometry.ps1 -Title "FF-Embed-Probe" messen, Prüfbild mit ./chen32.exe shot --in "FF-Embed-Probe" aufnehmen und mit Martin (nach vorheriger Ansage!) prüfen, ob NVDA im Fenster "FF-Embed-Probe" in den Firefox-Lesemodus gelangt. Danach beide Prozesse per PID aufräumen.
- Prüfbefehl [Win-Probe]:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w /root/.hermes/profiles/planner/skills/software-development/chen-development/scripts/window-geometry.ps1)" -Title "FF-Embed-Probe"
- Abnahmekriterium (Hartes Stopp-Tor!):
  - Nur wenn (a) MozillaWindowClass parent == CustomWidget-HWND behält, (b) die Seite im eingebetteten Rechteck sichtbar zeichnet und (c) Martin bestätigt, dass NVDA die Seite im Lesemodus vorliest, wird Schritt F4/F5 überhaupt gebaut!
  - Bricht (a), (b) oder (c), wird das Einbetten von Firefox verworfen (Ergebnis in docs/journal/ festhalten; falls Gecko je gebraucht wird, dann nur getrennt --separate + BiDi).

### Schritt F4: Browser-Treiber-Schnittstelle und bidi.go implementieren (nur nach grünem Schritt F3)

- Dateien:
  - Neu: bidi.go (nutzt dialWS, writeFrame, readFrame aus cdp.go:113-257 [A-Code]).
  - Ändern: cdp.go, cmd_browser.go, browserorder.go.
- Tun:
  1. Kleine interne Schnittstelle pageDriver mit navigate(url string) error, eval(script string) error, evalValue(script string) (string, error), href() string, close() definieren; *cdpConn (cdp.go) und neuer *bidiConn (bidi.go) erfüllen sie beide.
  2. In bidi.go: bidiAttach(profile, limit) liest Port/Pfad aus DevToolsActivePort, öffnet WebSocket mit dialWS, sendet session.new und browsingContext.getTree, kapselt browsingContext.navigate und script.evaluate (entpackt BiDi-Rückgabewert {"type":"string","value":"..."}).
  3. In browserorder.go: aktive Engine (chromium vs. firefox) und Profilpfad aus %TEMP%\chen-browser-active-profile.txt lesen und wahlweise cdpAttach oder bidiAttach verbinden.
- Prüfbefehl [Win-Probe]:
  GOOS=windows GOARCH=386 go build -ldflags "-s -w" -o chen32.exe .
  Danach gegen gestarteten Playwright-Firefox:
  printf '%s\n' '{"num":1,"action":"text"}' '{"num":2,"action":"type","element":"#eingabe","value":"BiDi-Probe"}' '{"num":3,"action":"navigate","element":"http://127.0.0.1:8099/zweite.html"}' | ./chen32.exe act
- Abnahmekriterium:
  Alle drei Aufträge antworten mit verdict:"confirmed" und raised:false bei unveränderter firefox.exe-PID.

### Schritt F5: Firefox-Starter und Fokusübergabe in cmd_browser.go verdrahten (nur nach grünem Schritt F4)

- Dateien: cmd_browser.go.
- Tun:
  1. --engine playwright-firefox in cmd_browser.go ergänzen: sucht %LOCALAPPDATA%\ms-playwright\firefox-*\firefox\firefox.exe (höchste Revision), schreibt minimale user.js ins Profil %TEMP%\chen-pw-firefox-profile, startet mit -profile <profile> -no-remote --remote-debugging-port=0 <url>.
  2. focusRenderer für Firefox auf MozillaWindowClass (bzw. das innere Dokument per UIA SetFocus bei aktivem Hauptfenster) erweitern.
- Prüfbefehl [Win-Probe]:
  ./chen32.exe browser --engine playwright-firefox --embed --toolbar --url http://127.0.0.1:8099/probe.html --title "FF-Browser-Test"
  Gefolgt von window-geometry.ps1 -Title "FF-Browser-Test", Toolbar-Navigation (Open, Back, Reload) und Aufräumen per PID.
- Abnahmekriterium:
  Geometrie zeigt MozillaWindowClass als WS_CHILD im CustomWidget; Open/Back/Reload wechseln die Seite ohne Prozessneustart; nach Schließen des chen-Fensters läuft kein firefox.exe mit dem Testprofil mehr.
