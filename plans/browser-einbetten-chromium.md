# Plan Weg 1: Playwright-Chromium in ein walk-Fenster einbetten

Stand: 2026-11-16
Kandidat: Chromium aus dem Windows-Playwright-Download (Rang 1 - empfohlener Erstweg)
Ziel: Playwright-Chromium unter Windows beschaffen, in chen browser als echtes WS_CHILD-Kind eines walk.CustomWidget einbetten (ohne den bestehenden getrennten Modus --separate zu beschädigen), über CDP fokusfrei steuern und mit Martin eindeutig entscheiden, ob NVDA darin den Lesemodus erreicht.

Legende der Belegstufen:
- [A-Code]: Aus gelesener Datei im Projekt, mit Datei:Zeile.
- [B-Messnotiz]: Aus vorhandener Messnotiz in docs/, README.md oder im Skill chen-development.
- [Win-Probe]: Nur durch einen Lauf auf Windows prüfbar; Befehl und Prüferwartung stehen beim Schritt.
- Vermutung: Fachliche Annahme vor dem Download bzw. ohne außerprojektliche Lesefreigabe.


## 1. Voraussetzungen und Binary-Muster des Playwright-Downloads

- Ist-Stand auf dieser Maschine:
  - /root/.cache/ms-playwright enthält nur Linux-Binaries (chromium-1208, chromium-1217, chromium_headless_shell, ffmpeg-1011) - für ein Windows-walk-Fenster unbrauchbar [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:33-36].
  - /mnt/c/Users/Spernau/AppData/Local/ms-playwright (%LOCALAPPDATA%\ms-playwright) ist bis auf .settings leer [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:37-39].
- Erwartetes Windows-Binary-Muster nach Download über Windows-Node/Python:
  - %LOCALAPPDATA%\ms-playwright\chromium-<rev>\chrome-win\chrome.exe [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:49]
  - ODER in neueren Playwright-Revisionen:
    %LOCALAPPDATA%\ms-playwright\chromium-<rev>\chrome-win64\chrome.exe (Vermutung; der Suchcode in chen muss beide Pfade abdecken).
  - Nicht verwechseln mit %LOCALAPPDATA%\ms-playwright\chromium_headless_shell-<rev>\...\headless_shell.exe (oder chrome-headless-shell.exe): Dieser zweite Ordner hat kein Desktop-Fenster (Vermutung analog zum Linux-Bestand in docs/planner-auftrag-browser-einbetten.md:33-34) und muss bei der Exe-Suche ignoriert werden.
- 32/64-Bit-Verträglichkeit:
  - chen32.exe wird als 32-Bit-Binary gebaut (GOARCH=386), weil Securepoint Antivirus Pro eigene 64-Bit-Go-Builds blockiert [B-Messnotiz: README.md:90-94, AGENTS.md:18].
  - Playwright-Chromium auf Windows ist ein 64-Bit-Fremdbinary. Das Zusammenspiel 32-Bit-chen32.exe mit 64-Bit-Chromium über SetParent, SetWindowPos, GetWindowLongPtr/SetWindowLongPtr (Stilbits), UIA und TCP-Loopback-CDP ist bereits am installierten 64-Bit-Chrome und -Edge bewiesen [B-Messnotiz: cmd_browser.go:17-18, docs/edge-messung-2026-11-15.md:19-28]. Offen bleibt allein, ob Securepoint den Start der heruntergeladenen chrome.exe aus %LOCALAPPDATA%\ms-playwright zulässt [Win-Probe in Schritt 1].


## 2. Unterschiede zwischen Playwright-Chromium und installiertem Chrome

1. Debug-Port und Profilfreiheit (Vorteil Playwright-Chromium):
   Google Chrome ab Version 136 ignoriert --remote-debugging-port auf dem Standardprofil, lässt Chromium / Chrome for Testing aber unbeschränkt [B-Messnotiz: docs/plan-hintergrund-steuerung-2026-11-12.md:97-101]. Playwright-Chromium ist unbranded Chromium ohne Google-Konto-Zwang, ohne Hintergrund-Updater und ohne den zusätzlichen Oberflächen-Ballast von Edge (~30 Zusatzknoten durch Copilot/Leisten) [B-Messnotiz: docs/edge-messung-2026-11-15.md:30-32].
2. Fensterklassen und Startschalter:
   - Fensterklassen erwartet identisch: Top-Level Chrome_WidgetWin_1, Renderer-Kindfenster Chrome_RenderWidgetHostHWND, Seitenrahmen BrowserView (Vermutung aus gemeinsamer Chromium-Basis, belegt für Chrome und Edge in webshells.go:23-30 [A-Code] und docs/edge-messung-2026-11-15.md:19-20 [B-Messnotiz]; per [Win-Probe] in Schritt 2 zu bestätigen).
   - Alle Startschalter in cmd_browser.go:140-155 (--user-data-dir, --no-first-run, --no-default-browser-check, --force-renderer-accessibility, --disable-features=CalculateNativeWinOcclusion, --remote-debugging-port=0, --app=URL, --window-size=W,H) sind native Chromium-Schalter [A-Code: cmd_browser.go:64-65, 140-155].
3. NVDA-Anwendungsmodul (wichtiges Detail):
   NVDA ordnet sein Anwendungsmodul (chrome) über den Prozessnamen chrome.exe und die Klasse Chrome_RenderWidgetHostHWND zu (Vermutung). Da das Playwright-Binary ebenfalls chrome.exe heißt (nicht chromium.exe und nicht headless_shell.exe), greift in NVDA dieselbe Unterstützung wie beim installierten Google Chrome - beim Umbau die Datei niemals umbenennen!
4. Profil-Migrationsgefahr gegen installiertes Chrome:
   Playwright lädt oft neuere Chromium-Meilensteine als das installierte Stable-Chrome. Teilen sich beide %TEMP%\chen-browser-profile (cmd_browser.go:129, browserorder.go:27 [A-Code]), migriert Playwright-Chromium die SQLite-Dateien im Profil nach oben, woraufhin ein späterer Lauf mit System-Chrome ein Fehlerfenster öffnet (Vermutung aus Chromium-Profilverhalten). Lösung: eigenes Standardprofil %TEMP%\chen-pw-chromium-profile bzw. aktive Port-Zeigerdatei (siehe Abschnitt 3).


## 3. Einbett-Schritte, Steuerweg und Stellen im chen-Code

### Was nachweislich bricht (aus Messungen belegt - im Code verboten)

- Kein Zwischenfenster der Klasse STATIC zwischen walk.CustomWidget und Browser: verkürzt den UIA-Baum auf 18 bis 19 Knoten ohne RootWebArea [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:17-19, references/browser-einbetten.md:75-78].
- Kein Entfernen von WS_CAPTION, WS_THICKFRAME oder WS_SYSMENU aus GWL_STYLE: Chromium verwirft das Fenster und baut es als Top-Level-Fenster neu; SetParent verliert die Bindung [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:20-21, cmd_browser.go:464-468].
- Kein negativer Y-Versatz auf dem eingebetteten Browserfenster: Chromium korrigiert seine Geometrie selbst und verdoppelt die Höhe (1084 -> 2214 px) [B-Messnotiz: references/browser-einbetten.md:54-58, cmd_browser.go:211-214, 227-231]. Der kleine App-Titelbalken bleibt bei (0,0) sichtbar stehen.
- Kein --overlay für Screenreader-Arbeit: GetParent bleibt 0, NVDA sieht die Seite im chen-Fensterbaum überhaupt nicht [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:22, references/browser-einbetten.md:122-130].

### Betroffene Stellen im chen-Code und nötige Änderungen

1. Exe-Suche für Playwright-Chromium ergänzen:
   - Stelle: cmd_browser.go:40-55, 82-97, 112-122, 663-714 [A-Code].
   - Problem: findBrowserExe() (Zeile 664-702) sucht nur in C:\Program Files...\Google\Chrome\Application und Microsoft\Edge\Application und sortiert gepunktete Versionsnummern (versionLess, Zeile 704-714). Playwright nutzt Ordnernamen chromium-<ganzzahl> unter %LOCALAPPDATA%\ms-playwright (bzw. %PLAYWRIGHT_BROWSERS_PATH%).
   - Änderung:
     - Neuer Schalter --engine mit Werten auto (Vorgabe: Playwright-Chromium zuerst, falls vorhanden, sonst System-Chrome/Edge - oder explizit playwright-chromium vs. system; Empfehlung: --engine playwright-chromium explizit wählbar machen und in auto Playwright-Chromium nur nutzen, wenn gewünscht, damit bestehende Aufrufe vorhersagbar bleiben; noch klarer: Vorgabe --engine auto prüft zuerst Playwright-Chromium, wenn ein neuer Schalter --playwright gesetzt ist, oder --engine akzeptiert system | playwright-chromium, Vorgabe system, damit nichts Bestehendes still wechselt).
     - Neue Funktion findPlaywrightChromiumExe() in cmd_browser.go: bestimmt Basisordner aus os.Getenv("PLAYWRIGHT_BROWSERS_PATH"), sonst filepath.Join(os.Getenv("LOCALAPPDATA"), "ms-playwright"); liest alle Unterordner mit Präfix "chromium-" (ausdrücklich NICHT "chromium_headless_shell-"); parst die Revisionsnummer nach dem Bindestrich numerisch absteigend; prüft je Revision zuerst filepath.Join(revDir, "chrome-win64", "chrome.exe"), dann filepath.Join(revDir, "chrome-win", "chrome.exe").

2. Profil-Kollision und veraltetes DevToolsActivePort beseitigen:
   - Stelle: cmd_browser.go:124-130, 156-176; browserorder.go:24-28, 54; cdp.go:47-78 [A-Code].
   - Problem:
     a) Vor browserProcess.Start() (cmd_browser.go:156) wird eine alte Datei DevToolsActivePort im Profilordner nicht gelöscht; cdpAttach (cdp.go:49-74) liest sonst sofort die Altdatei eines früheren Laufs.
     b) browserorder.go:27 kennt nur den starren Pfad filepath.Join(os.TempDir(), "chen-browser-profile"). Nutzt Playwright-Chromium ein eigenes Profil (oder übergibt der Aufrufer --profile), findet chen act den Browser nicht mehr.
   - Änderung:
     - Für Playwright-Chromium Standardprofil filepath.Join(os.TempDir(), "chen-pw-chromium-profile") wählen (System-Browser behält "chen-browser-profile").
     - Vor browserProcess.Start() in cmd_browser.go: os.Remove(filepath.Join(profile, "DevToolsActivePort")).
     - Sobald cdpAttach erfolgreich war (oder beim Setzen von profile in cmd_browser.go), schreibt cmd_browser.go den aktiven Profilpfad atomar nach filepath.Join(os.TempDir(), "chen-browser-active-profile.txt") (und entfernt ihn in stopBrowser()). browserProfileDir() in browserorder.go:26-28 liest zuerst diese Datei (falls getrimmt vorhanden und Verzeichnis existiert) und fällt sonst auf filepath.Join(os.TempDir(), "chen-browser-profile") zurück. Damit funktioniert chen act sowohl mit Playwright-Chromium als auch mit --profile!

3. STA-sichere Fenstersuche über Win32 statt UIA in Hintergrund-Goroutinen:
   - Stelle: cmd_browser.go:162, 170, 388-404, 486, 492, 506, 558-602 [A-Code].
   - Problem: startBrowser (Goroutine ab Zeile 506) und watchLayout (Goroutine ab Zeile 388) rufen waitForWindow -> firstWindowOfProcess(uiaRoot, uiaWalker, pid) und captionHeight -> topOfClass(..., uiaWalker, ...) auf den STA-Zeigern des Hauptthreads auf, während der Hauptthread in mw.Run() steckt. Außerdem wird browserCaption im Kindmodus (--embed, cmd_browser.go:227-231) und im getrennten Modus (--separate, cmd_browser.go:448) überhaupt nicht verwendet.
   - Änderung:
     - waitForWindowWin32(pid uint32, limit time.Duration) (win.HWND, error) mit einem einmalig auf Paketebene registrierten syscall.NewCallback über procEnumWindows + windowPID + procIsWindowVisible + windowClass == "Chrome_WidgetWin_1" (exakt nach dem Muster in win32windows.go:48-97 [A-Code], vermeidet sowohl STA-COM-Rennen als auch Callback-Pool-Lecks).
     - captionHeight nur noch aufrufen, wenn browserFlags.overlay && !browserFlags.separate aktiv ist (und selbst dort nicht aus der freien watchLayout-Goroutine auf fremden STA-Zeigern).
     - Im --embed-Modus den starren Schlaf time.Sleep(2 * time.Second) vor dem ersten SetParent (cmd_browser.go:168) streichen: sobald waitForWindowWin32 ein sichtbares Chrome_WidgetWin_1 mit gültigem Stil liefert, sofort auf dem UI-Thread (mw.Synchronize) WS_CHILD setzen und SetParent(foreign, host.Handle()) ausführen, damit kein Top-Level-Fenster 2 Sekunden lang auf Martins Schreibtisch aufblitzt; watchLayout (700 ms Takt, cmd_browser.go:390-421) hält Position und Neubauten danach ohnehin fest.

4. Web-Hüllen-Regel und Leer-Seiten-Hinweis für eingebettete Browser reparieren:
   - Stelle: cmd_read.go:244-245, 309, 324, 327; walker.go:69-70, 105, 119 [A-Code].
   - Problem: Bei chen browser --embed heißt die Wurzelklasse des gelesenen Fensters Walk_MainWindow_Class (nicht Chrome_WidgetWin_1). Deshalb ist web := classIsChromium(rootNode.class) false, und chen read verliert im eingebetteten Browser die Web-Hüllen-Glättung aus Phase 5 sowie den Hinweis aus chen-n75 (pageNotExposed).
   - Änderung:
     - In printTree (cmd_read.go:259-337) und walkTree (walker.go:76-131) web bool als Parameter der inneren Funktion walk(..., web bool) mitführen: beim Betreten jedes Kindes childWeb := web || classIsChromium(nd.class) berechnen und für shell := childWeb && isEmptyWebShell(nd), pageNotExposed(child, nd, childWeb) sowie den rekursiven Abstieg walk(child, ..., childWeb) verwenden. Native Programme ohne eingebettetes Chromium-Kind ändern ihre Knotenzahl um null Knoten!

5. Echte prozessübergreifende Fokusübergabe für NVDA statt wirkungslosem win.SetFocus:
   - Stelle: cmd_browser.go:268-271, 349-355, 473-480, 511-541; uia_shim.go [A-Code].
   - Problem: win.SetFocus(found) in focusRenderer (Zeile 539) wirkt aus einer freien Goroutine nicht über Prozessgrenzen hinweg auf chrome.exe; win.GetFocus() == found (Zeile 540) ist auf einem Thread ohne angeschlossene Input-Queue immer false.
   - Änderung:
     - In uia_shim.go dünnen Helfer elementSetFocus(e *wa.IUIAutomationElement) error ergänzen: ruft syscall.Syscall(e.VTable().SetFocus, 1, uintptr(unsafe.Pointer(e)), 0, 0) auf. UIA führt SetFocus über Cross-Process-COM im Zielprozess (chrome.exe) selbst aus!
     - Fokus-Sicherheitsregel strikt einhalten [B-Messnotiz: AGENTS.md:21]: focusRenderer(mw, foreign) prüft ZUERST foregroundWindow() == uintptr(mw.Handle()). Liegt das chen-Fenster NICHT im Vordergrund, tut focusRenderer NICHTS (kein Fokusklau aus dem Hintergrund!). Liegt mw im Vordergrund (z. B. wenn Martin das Fenster aktiv nutzt oder den Knopf "Page" in Zeile 349 drückt), sucht ein kurzlebiger MTA-UIA-Aufruf (oder der bestehende UIA-Thread) über ElementFromHandle(renderHWND) das Chrome_RenderWidgetHostHWND bzw. darunter Document [id=RootWebArea] und ruft elementSetFocus darauf auf.
     - Außerdem in cmd_browser.go:323 die deutsche Knopfbeschriftung "Neu laden" in "Reload" ändern (Sprachregel für Programm-UI in AGENTS.md).

### Steuerweg

- Unverändert über cdp.go:1-333 und browserorder.go:1-156 [A-Code]:
  - Start mit --remote-debugging-port=0 (cmd_browser.go:152).
  - Anschluss über DevToolsActivePort -> HTTP GET http://127.0.0.1:PORT/json/list -> erstes Ziel vom Typ "page" -> direkter WebSocket-Handshake dialWS (cdp.go:47-141).
  - Befehle in der Werkzeugleiste: Page.navigate, history.back(), history.forward(), location.reload(), location.href (cmd_browser.go:264-331, cdp.go:261-327).
  - Befehle aus chen act und chen gui (act({...})): navigate, click, type, text (browserorder.go:30-146), alle im Hintergrund ohne Vordergrundwechsel (raised: false) [B-Messnotiz: docs/messmatrix-2026-11-12.md:99-105].


## 4. Umsetzungsreihenfolge mit Abnahmekriterium und Prüfbefehl

### Schritt 1: Playwright-Chromium auf der Windows-Seite installieren und Einzelstart prüfen

- Tun:
  1. Über Windows-PowerShell prüfen, ob npx.cmd oder python.exe auf Windows verfügbar ist.
  2. Playwright-Chromium in den Windows-Cache %LOCALAPPDATA%\ms-playwright laden.
  3. Lokale Testdatei im WSL-Scratch anlegen (z. B. über python3 -m http.server 8099 auf 127.0.0.1, wie in docs/edge-messung-2026-11-15.md:11-14 erprobt - kein Schreiben unter /mnt/c!): Überschrift h1 "Einbettungsprobe", Absatztext, Eingabefeld id="eingabe" mit label "Suchbegriff", Link "Zweite Seite".
- Prüfbefehl [Win-Probe]:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command 'npx.cmd playwright install chromium; Get-ChildItem "$env:LOCALAPPDATA\ms-playwright\chromium-*" -Recurse -Filter chrome.exe | ForEach-Object { $_.FullName; & $_.FullName --version }'
- Abnahmekriterium:
  Mindestens ein Pfad der Form C:\Users\Spernau\AppData\Local\ms-playwright\chromium-<rev>\chrome-win*\chrome.exe wird ausgegeben, und --version druckt "Chromium ..." mit Exitcode 0 (kein Securepoint-Block).

### Schritt 2: Playwright-Exe-Suche, Profil-/Port-Hygiene und Win32-waitForWindow in chen einbauen

- Dateien: cmd_browser.go, browserorder.go.
- Tun:
  1. Schalter --engine (system | playwright-chromium, Vorgabe system) und findPlaywrightChromiumExe() in cmd_browser.go ergänzen (ignoriert chromium_headless_shell-*, prüft chrome-win64\chrome.exe und chrome-win\chrome.exe, höchste Revision zuerst).
  2. Vor browserProcess.Start() altes DevToolsActivePort löschen; aktiven Profilpfad in %TEMP%\chen-browser-active-profile.txt hinterlegen und in browserorder.go:browserProfileDir() auslesen.
  3. waitForWindow auf Win32-EnumWindows (ohne STA-UIA-Zugriff aus Goroutinen) umstellen; 2-s-Schlaf vor embed() im --embed-Modus entfernen; Knopf "Neu laden" in "Reload" umbenennen.
  4. Mit GOOS=windows GOARCH=386 go build -ldflags "-s -w" -o chen32.exe . bauen und gofmt -w prüfen.
- Prüfbefehl (vorher Zahl alter Testprozesse prüfen; Start im Hintergrund beachten, Fokus darf sich nicht bewegen) [Win-Probe]:
  1. Lokalen HTTP-Server auf Port 8099 mit der Probeseite starten.
  2. chen32.exe browser --engine playwright-chromium --embed --toolbar --url http://127.0.0.1:8099/probe.html --title "PW-Embed-Probe" im Hintergrund starten.
  3. Win32-Geometrie messen (Skript aus dem Skill chen-development, NICHT über UIA-Koordinaten!):
     /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -ExecutionPolicy Bypass -File "$(wslpath -w /root/.hermes/profiles/planner/skills/software-development/chen-development/scripts/window-geometry.ps1)" -Title "PW-Embed-Probe"
     (Falls aus dem Standardprofil ausgeführt: Pfad unter /root/.hermes/skills/software-development/chen-development/scripts/window-geometry.ps1 verwenden.)
- Abnahmekriterium:
  - window-geometry.ps1 zeigt unter dem host-Fenster ein Kind/Enkel mit class=Chrome_WidgetWin_1, dessen style das Bit WS_CHILD (0x40000000) trägt, dessen parent ungleich 0 (gleich dem CustomWidget-Handle) ist und dessen client-Größe mit der CustomWidget-Fläche übereinstimmt.
  - chen32.exe windows zeigt genau EIN Top-Level-Fenster "PW-Embed-Probe" (kein zusätzliches freistehendes Chromium-Top-Level-Fenster).

### Schritt 3: Vererbte Web-Hüllen-Glättung (classIsChromium) prüfen und CDP-Steuerung nachweisen

- Dateien: cmd_read.go, walker.go.
- Tun:
  childWeb := web || classIsChromium(nd.class) in printTree (cmd_read.go:259-337) und walkTree (walker.go:76-131) einbauen, neu bauen.
- Prüfbefehl [Win-Probe]:
  1. Gegenprobe an nativen Fenstern (unveränderte Knotenzahl):
     ./chen32.exe read Notepad 8
  2. Eingebettetes Fenster mit Standardtiefe 8 (OHNE Tiefe 30!) lesen:
     ./chen32.exe read "PW-Embed-Probe" 8
  3. Steuerung über chen act (CDP im Hintergrund, Vordergrund vorher und nachher mit ./chen32.exe focused prüfen):
     printf '%s\n' '{"num":1,"action":"text"}' '{"num":2,"action":"type","element":"#eingabe","value":"Hallo Martin"}' '{"num":3,"action":"navigate","element":"http://127.0.0.1:8099/zweite.html"}' | ./chen32.exe act
- Abnahmekriterium:
  - ./chen32.exe read "PW-Embed-Probe" 8 enthält bereits bei Standardtiefe 8 die Werkzeugleisten-Knöpfe ("Back", "Forward", "Reload", Edit "Adresse", "Open", "Page") UND darunter Document "Einbettungsprobe" [id=RootWebArea] samt Überschrift "Einbettungsprobe" und Edit "Suchbegriff".
  - Alle drei act-Antworten melden verdict:"confirmed" und raised:false; die Prozess-PID von chrome.exe bleibt vor und nach navigate identisch; ./chen32.exe focused zeigt unverändert Martins vorheriges Vordergrundfenster.

### Schritt 4: UIA-SetFocus für den Renderer einbauen und Wache bei Größenänderung prüfen

- Dateien: uia_shim.go, cmd_browser.go.
- Tun:
  elementSetFocus über e.VTable().SetFocus in uia_shim.go ergänzen; focusRenderer so umbauen, dass es bei foregroundWindow() != uintptr(mw.Handle()) sofort abbricht (Hintergrundschutz!) und bei aktivem chen-Fenster den Fokus per UIA SetFocus auf Document [id=RootWebArea] bzw. Chrome_RenderWidgetHostHWND setzt.
- Prüfbefehl [Win-Probe]:
  1. Negativprobe (Hintergrundschutz): Während das Terminal im Vordergrund ist, ./chen32.exe press "Page" --in "PW-Embed-Probe" ausführen -> Vordergrund bleibt beim Terminal (./chen32.exe focused unverändert).
  2. Wache-Probe: Nach Navigation auf zweite.html erneut window-geometry.ps1 -Title "PW-Embed-Probe" aufrufen -> parent von Chrome_WidgetWin_1 ist weiterhin das CustomWidget, nicht 0.
- Abnahmekriterium:
  Kein Fokusverlust im Hintergrund; nach Seitenwechsel bleibt Chrome_WidgetWin_1 WS_CHILD mit identischem Parent-Handle.

### Schritt 5: Abnahme- und Entscheidungslauf mit Martin (NVDA-Lesemodus vs. --separate)

- Tun (Vordergrund-Regel aus AGENTS.md:21 beachten: VORHER in 1 bis 2 Sätzen ansagen!):
  1. Martin ansagen, dass "PW-Embed-Probe" bereitsteht, und ihn bitten, per Alt+Tab in das Fenster "PW-Embed-Probe" zu wechseln (und falls der Fokus auf der Leiste steht, einmal den Knopf "Page" zu betätigen).
  2. Martin prüft mit NVDA:
     - Lässt sich die Seite im NVDA-Lesemodus lesen (Pfeil runter Zeile für Zeile, Taste H springt zur Überschrift "Einbettungsprobe", Taste E springt zum Feld "Suchbegriff", Enter/NVDA+Leertaste wechselt sauber in den Formularmodus und tippt)?
  3. Direkt im Anschluss dieselbe Probeseite im getrennten Modus starten:
     ./chen32.exe browser --engine playwright-chromium --toolbar --url http://127.0.0.1:8099/probe.html --title "PW-Separate-Probe"
     und Steuerung über ./chen32.exe act gegenprüfen.
  4. Nach Abschluss ALLE Test-Browserprozesse gezielt über ihre PID bzw. CommandLine mit chen-pw-chromium-profile beenden (niemals taskkill /IM chrome.exe!) und prüfen, dass 0 Testfenster übrig sind.
- Abnahmekriterium (binäre Architekturentscheidung):
  - Fall A (Martin bestätigt NVDA-Lesemodus in "PW-Embed-Probe"): Das Ziel "echtes Kind im walk-Fenster + NVDA liest als Seite + chen steuert per CDP" ist vollständig erreicht.
  - Fall B (Martin meldet auch nach UIA-SetFocus keinen Lesemodus, sondern nur Objekt-Navigation): --embed bleibt in cmd_browser.go als expliziter Spezialschalter dokumentiert ("für chen-Lesen und Sehende, ohne NVDA-Lesemodus"), und --separate mit --engine playwright-chromium bleibt die verbindliche Vorgabe für Screenreader-Arbeit.
