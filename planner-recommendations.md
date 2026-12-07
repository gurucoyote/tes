# Planner-Empfehlungen: Playwright-Browser in ein walk-Fenster einbetten

Stand: 2026-11-16
Projekt: /root/esar/tools/go/chen
Rolle: Planner (reine Analyse, kein Build, kein Download, kein Prozessstart, kein Netz)

Einzelpläne je Kandidat:
- plans/browser-einbetten-chromium.md (Rang 1, empfohlener Erstweg)
- plans/browser-einbetten-firefox.md (Rang 2, nur bei echtem Gecko-Bedarf nach Vorprobe)
- plans/browser-einbetten-webkit.md (Rang 3, nur 10-Minuten-Ausschlussprobe, kein Ausbau vor Bestehen)

Legende der Belegstufen:
- [A-Code]: Direkt an einer gelesenen Datei im Projekt geprüft, mit Datei:Zeile.
- [B-Messnotiz]: Aus einer vorhandenen Messnotiz in docs/, README.md oder im Skill chen-development zitiert.
- [Win-Probe]: Nur ein echter Lauf auf dem Windows-Host kann es beweisen; Befehl und Prüferwartung sind angegeben.
- Vermutung: Fachliche Annahme aus Browser-/Playwright-/NVDA-Architektur, die vor dem Download bzw. ohne außerprojektliche Lesefreigabe lokal nicht am Artefakt belegt ist.


## 1. Kurzurteil und Rangfolge (Kosten, Risiko, Nutzen für Screenreader)

### Kernaussage vorab

1. Zuerst und zunächst ausschließlich Playwright-Chromium umsetzen (Rang 1).
   Nur Chromium spricht CDP, das chen in cdp.go:1-333 und browserorder.go:1-156 bereits ohne Fremdbibliothek beherrscht [A-Code], und nur Chromium liefert chen nachweislich den vollen UIA-Seitenbaum mit Document [id=RootWebArea] [B-Messnotiz: references/browser-einbetten.md:67-71, docs/messmatrix-2026-11-12.md:45-48].
2. Ehrliches Screenreader-Ergebnis einplanen: Einbetten per SetParent kann für NVDA-Lesemodus trotz Code-Reparatur scheitern - dann bleibt der getrennte Betrieb (--separate) mit Playwright-Chromium die richtige Produktionslösung.
   In zwei früheren Läufen mit Martin bot NVDA im eingebetteten Chrome (--embed) keinen Lesemodus, sondern nur Objekt-Navigation; im getrennten Fenster (--separate, heutige Vorgabe in cmd_browser.go:91) funktionierten Lesemodus, Formularfelder und Tab-Reihenfolge sofort [B-Messnotiz: references/browser-einbetten.md:107-121, cmd_browser.go:448-453].
   Allerdings hat diese Code-Analyse zwei konkrete Fehler im bestehenden Einbett-Pfad von chen aufgedeckt, die bisher verhinderten, dass Fokus und Baumglättung im eingebetteten Betrieb sauber griffen [A-Code]:
   - focusRenderer (cmd_browser.go:268-271, 473-480, 528-541) ruft Win32 SetFocus und GetFocus aus einer ungebundenen Hintergrund-Goroutine auf ein fremdes Prozess-HWND (chrome.exe) auf. Win32 SetFocus wirkt nur auf Fenster der eigenen Thread-Nachrichtenschlange; ohne UIA IUIAutomationElement::SetFocus() oder AttachThreadInput auf dem UI-Thread schlägt die programmatische Fokusübergabe fehl [A-Code].
   - printTree (cmd_read.go:244-245) und walkTree (walker.go:69-70) prüfen classIsChromium nur einmal an der Wurzel (walk.MainWindow), nicht beim Abstieg in das eingebettete Kindfenster Chrome_WidgetWin_1. Dadurch sind die Web-Hüllen-Glättung (isEmptyWebShell) und die Erkennung ungebauter Seiten (pageNotExposed, webshells.go:57-75) im eingebetteten Modus komplett abgeschaltet [A-Code].
   Deshalb lohnt genau EIN sauberer Reparatur- und Prüflauf mit Playwright-Chromium: Fokusübergabe über UIA SetFocus reparieren, danach mit Martin prüfen, ob NVDA im eingebetteten Fenster in den Lesemodus schaltet [Win-Probe]. Tut NVDA das weiterhin nicht, ist bewiesen, dass NVDAs TreeInterceptor/VirtualBuffer an der SetParent-Grenze scheitert - dann bleibt --separate mit Playwright-Chromium und CDP-Steuerung im Hintergrund das tragfähige Ergebnis, ohne weitere Tricks an SetParent [B-Messnotiz: references/browser-einbetten.md:250-252].
3. Firefox (Rang 2) und WebKit (Rang 3) liefern für einen Screenreader-Nutzer unter Windows keinen Mehrwert gegenüber Chromium, verursachen aber hohe Protokoll- und Barrierefreiheitskosten.
   - Firefox lieferte chen in der Messung vom 12.11.2026 null Seiteninhalt im UIA-Baum (353 Knoten nur Oberfläche, kein RootWebArea) [B-Messnotiz: docs/messmatrix-2026-11-12.md:48, 55-58] und spricht kein CDP (entgegen einer veralteten Annahme in docs/plan-hintergrund-steuerung-2026-11-12.md:218-219; richtiggestellt in docs/planner-auftrag-browser-einbetten.md:65).
   - WebKit unter Windows ist Playwrights WinCairo-Testshell (Vermutung), ohne CDP, ohne WebDriver BiDi und mit hoher Wahrscheinlichkeit ohne brauchbaren Windows-UIA-/IA2-Dokumentbaum und ohne NVDA-Lesemodus [Win-Probe].

### Rangfolge nach Kosten, Risiko und Screenreader-Nutzen

1. Rang 1 - Playwright-Chromium (plans/browser-einbetten-chromium.md):
   - Kosten: gering (ca. 90 bis 130 Zeilen Go in vorhandenen Dateien, 0 neue Abhängigkeiten).
   - Was bricht ohne Umbau: fehlende Playwright-Pfadsuche (cmd_browser.go:664-702), Profil-/Port-Kollision in %TEMP%\chen-browser-profile (cmd_browser.go:129, browserorder.go:27, cdp.go:49), kaputtes cross-process SetFocus in focusRenderer (cmd_browser.go:528-541), abgeschaltete Web-Hüllen-Regel unter walk.MainWindow (cmd_read.go:245, walker.go:70), STA-Fremdzugriff in waitForWindow/captionHeight aus Hintergrund-Goroutinen (cmd_browser.go:388-403, 506, 558-602) sowie 2 Sekunden sichtbares Top-Level-Aufblitzen vor SetParent (cmd_browser.go:167-169) [A-Code].
   - Risiko: technisch niedrig für chen; einziger offener Punkt ist NVDAs Lesemodus im WS_CHILD-Kindfenster [Win-Probe], abgesichert durch den bereits bewährten --separate-Modus.
   - Nutzen für Martin: hoch. Feste, reproduzierbare Chromium-Version ohne Chrome-136-Standardprofil-Sperre [B-Messnotiz: docs/plan-hintergrund-steuerung-2026-11-12.md:97-101], ohne Eingriff in Martins Arbeits-Chrome und mit fokusfreier CDP-Steuerung (raised: 0) [B-Messnotiz: docs/messmatrix-2026-11-12.md:99-105].

2. Rang 2 - Playwright-Firefox (plans/browser-einbetten-firefox.md):
   - Kosten: mittel bis hoch. Eigener Prozessstarter (-profile, -no-remote, -url statt Chromium-Flags), user.js-Erzeugung, plus neuer WebDriver-BiDi-Client (ca. 180 bis 250 Zeilen Go unter Wiederverwendung des rohen WebSocket-Clients aus cdp.go:113-257, 0 Fremdbibliotheken) [A-Code].
   - Was nachweislich bricht: cdp.go (/json/list, Page.navigate, Runtime.evaluate) funktioniert nicht; alle Startflags in cmd_browser.go:140-155 sind Chromium-spezifisch; focusRenderer sucht hart nach Chrome_RenderWidgetHostHWND (cmd_browser.go:518) [A-Code]; chen read sah in Firefox kein RootWebArea [B-Messnotiz: docs/messmatrix-2026-11-12.md:48]. Ob Mozillas Schalter accessibility.uia.enable im Playwright-Firefox-Build den Seitenbaum für chen öffnet und ob MozillaWindowClass WS_CHILD ohne Darstellungs- und NVDA-Verlust überlebt, ist offen [Win-Probe].
   - Risiko: hoch (UIA-Blindheit für chen + ungemessenes SetParent-Verhalten von WebRender/DirectComposition und NVDA gecko_ia2).
   - Nutzen für Martin: gering, solange keine Zielseite zwingend Gecko verlangt. Darf erst nach bestandener 3-Schritt-Vorprobe überhaupt in Go gebaut werden.

3. Rang 3 - Playwright-WebKit (plans/browser-einbetten-webkit.md):
   - Kosten: sehr hoch. Kein CDP, kein WebDriver BiDi, kein Marionette; nur Playwrights internes, unversioniertes Inspektor-Pipe-Protokoll (Vermutung) oder bloßer Neustart pro URL ohne Sitzungserhalt.
   - Was bricht: kompletter Steuerweg (cdp.go, browserorder.go), sämtliche Startschalter (cmd_browser.go:140-155), Renderer-Klassensuche (cmd_browser.go:518) [A-Code] sowie voraussichtlich der gesamte UIA-Dokumentbaum und NVDAs Lesemodus, da NVDA für WinCairo-WebKit kein VirtualBuffer-Backend führt (Vermutung, sofort per [Win-Probe] prüfbar).
   - Risiko: maximal. Hohe Wahrscheinlichkeit eines Totalausfalls für Screenreader.
   - Nutzen für Martin: voraussichtlich null. Nur eine 10-Minuten-Vorprobe nach Download durchführen; fällt UIA/NVDA dort durch, WebKit endgültig verwerfen.


## 2. Erster Schritt vor jedem Weg: Beschaffung auf Windows und Fensterfähigkeit

### Ausgangslage auf dieser Maschine

- Unter WSL (/root/.cache/ms-playwright) liegen nur Linux-Builds (chromium-1208, chromium-1217, chromium_headless_shell, ffmpeg-1011), die in ein Windows-walk-Fenster nicht eingebettet werden können [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:33-36, references/browser-einbetten.md:274-277].
- Unter Windows (/mnt/c/Users/Spernau/AppData/Local/ms-playwright, also %LOCALAPPDATA%\ms-playwright) liegt außer .settings noch kein einziger Browser-Build [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:37-39].

### Beschaffungsweg (zwingend mit Windows-Laufzeit, nicht aus WSL-Linux)

- Ein Aufruf von Linux-playwright innerhalb von WSL lädt erneut Linux-ELF-Binaries herunter, selbst wenn ein anderer Zielordner angegeben wird (Vermutung aus Playwrights Plattformweiche). Der Download muss durch ein Windows-Programm (npx.cmd / node.exe oder python.exe / py.exe auf Windows) angestoßen werden [Win-Probe].
- Ablageregel beachten: Keine Dateien aus WSL von Hand nach /mnt/c kopieren; das Windows-eigene playwright install schreibt regulär in seinen Windows-Benutzer-Cache %LOCALAPPDATA%\ms-playwright (C:\Users\Spernau\AppData\Local\ms-playwright).
- Prüfbefehl vorab und Download-Befehl über Windows-PowerShell [Win-Probe]:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command 'where.exe npx.cmd node.exe python.exe py.exe'
  Danach je nach Treffer (zuerst nur chromium, bei Bedarf firefox und webkit):
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command 'npx.cmd playwright install chromium'
  oder:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command 'python.exe -m playwright install chromium'
- Falls auf der Windows-Seite weder Node.js noch Python für Windows installiert ist: Stopp und Rückmeldung an Martin, ob Windows-Node/Python genutzt oder ein Archiv über ein Windows-Skript geladen werden soll (nichts ungefragt auf Windows installieren).

### Entstehende Pfadmuster unter %LOCALAPPDATA%\ms-playwright und Fensterfähigkeit

Alle genauen Unterordnernamen entstammen Playwrights Archivkonventionen und sind vor dem Download auf dieser Maschine als Vermutung einzustufen; der Prüfbefehl unten belegt den Ist-Bestand sofort nach dem Lauf [Win-Probe]:

1. Chromium:
   - Pfadmuster:
     %LOCALAPPDATA%\ms-playwright\chromium-<rev>\chrome-win\chrome.exe [B-Messnotiz: docs/planner-auftrag-browser-einbetten.md:49]
     oder bei neueren Playwright-Revisionen (ab ca. 1200):
     %LOCALAPPDATA%\ms-playwright\chromium-<rev>\chrome-win64\chrome.exe (Vermutung; chen muss beide Unterordner prüfen!).
   - Zusätzlich lädt neueres Playwright häufig:
     %LOCALAPPDATA%\ms-playwright\chromium_headless_shell-<rev>\...\headless_shell.exe (oder chrome-headless-shell.exe) [B-Messnotiz: analog zu docs/planner-auftrag-browser-einbetten.md:33-34].
   - Hat es ein Fenster?
     - chrome.exe (ohne --headless): JA, vollwertiges sichtbares Top-Level-Fenster (erwartet Klasse Chrome_WidgetWin_1) [Win-Probe].
     - headless_shell.exe: NEIN, reiner Headless-Prozess ohne Desktop-HWND; darf von findBrowserExe niemals ausgewählt werden.

2. Firefox:
   - Pfadmuster (Vermutung):
     %LOCALAPPDATA%\ms-playwright\firefox-<rev>\firefox\firefox.exe
   - Hat es ein Fenster?
     - firefox.exe (ohne -headless): JA, sichtbares Top-Level-Fenster (erwartet Klasse MozillaWindowClass) [Win-Probe].

3. WebKit:
   - Pfadmuster (Vermutung, auf Windows zuerst per Dateiliste zu klären):
     %LOCALAPPDATA%\ms-playwright\webkit-<rev>\Playwright.exe und/oder MiniBrowser.exe (ggf. in einem Unterordner wie minibrowser-win-wincairo\), begleitet von WebKitNetworkProcess.exe, WebKitWebProcess.exe und WebKitGPUProcess.exe.
   - Hat es ein Fenster?
     - Bedingt / offen [Win-Probe]: Ein direkter Start von MiniBrowser.exe bzw. Playwright.exe im headed-Modus öffnet voraussichtlich ein einfaches WinCairo-Top-Level-Fenster (Vermutung), während die Hilfsprozesse (WebKitWebProcess.exe usw.) reine Hintergrundprozesse ohne eigenes Top-Level-Fenster sind. Ob Playwright.exe ohne angeschlossene Playwright-Steuerpipe überhaupt ein Fenster öffnet oder sich sofort beendet, klärt die erste Probe in plans/browser-einbetten-webkit.md.

Prüfbefehl für Pfadmuster und PE-Architektur nach dem Download [Win-Probe]:
  /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe -NoProfile -Command 'Get-ChildItem "$env:LOCALAPPDATA\ms-playwright" -Recurse -Filter *.exe | Select-Object FullName, Length'
Erwartung: Mindestens eine chrome.exe unter chromium-*\chrome-win*\chrome.exe vorhanden; Dateigröße > 100 MB.


## 3. Querschnittsbefunde am heutigen chen-Code (mit Datei:Zeile)

Diese sechs Stellen im gelesenen Go-Code entscheiden über Erfolg oder Misserfolg beim Einbetten und müssen im Executor-Lauf für Weg 1 beachtet werden:

1. Kaputte Fokusübergabe über Prozess- und Threadgrenzen [A-Code: cmd_browser.go:268-271, 473-480, 528-541]:
   focusRenderer wird aus nackten Go-Goroutinen aufgerufen und ruft win.SetFocus(found) sowie win.GetFocus() == found auf Chrome_RenderWidgetHostHWND auf. Da found einem anderen Prozess (chrome.exe) gehört und die Goroutine keine gemeinsame Win32-Nachrichtenschlange mit chrome.exe besitzt, scheitert win.SetFocus in Win32 systematisch. Sauberer Weg: IUIAutomationElement::SetFocus() über die Vtable (uia_shim.go:46-56 zeigt das Vtable-Syscall-Muster) auf einem COM-initialisierten Thread auf dem gefundenen Renderer- bzw. RootWebArea-Element aufrufen - und zwar ausschließlich dann, wenn das chen-Hauptfenster selbst bereits im Vordergrund steht (foregroundWindow() == uintptr(mw.Handle())), damit ein Hintergrundstart Martin niemals den Fokus stiehlt [B-Messnotiz: AGENTS.md:21].

2. Abgeschaltete Web-Hüllen-Glättung bei --embed [A-Code: cmd_read.go:244-245, 309, 324; walker.go:69-70, 105; webshells.go:25-30]:
   Beide Baumlauffunktionen bestimmen web := classIsChromium(rootNode.class) nur ein einziges Mal am Wurzelelement des Fensters. Bei chen browser --embed ist das Wurzelelement aber das walk.MainWindow (nicht Chrome_WidgetWin_1). Damit bleibt web im gesamten Teilbaum false: leere Chromium-Gruppen verbrauchen wieder die volle Suchtiefe -d, und pageNotExposed warnt nicht bei ungebautem Dokument. Fix: web als Parameter in die Rekursion geben (childWeb := web || classIsChromium(nd.class)).

3. Ungeschützter STA-COM-Zugriff aus Hintergrund-Goroutinen [A-Code: root.go:164-203, cmd_browser.go:162, 170, 388, 398, 400, 506, 558-602]:
   prepareUIA initialisiert uiaRoot und uiaWalker im STA des Hauptthreads (root.go:166), auf dem später mw.Run() die walk-Nachrichtenschleife dreht (cmd_browser.go:507). startBrowser (Zeile 506) und watchLayout (Zeile 388) laufen in freien Goroutinen ohne LockOSThread und greifen über waitForWindow -> firstWindowOfProcess(uiaRoot, uiaWalker, pid) (events.go:459-474) direkt auf diese STA-Zeiger zu. Das verletzt die COM-STA-Regel aus README.md:847-851 und cmd_gui.go:96-99. Fix: waitForWindow in cmd_browser.go rein über Win32 EnumWindows + windowPID + IsWindowVisible (Muster in win32windows.go:71-97) bauen; captionHeight im --embed- und --separate-Modus gar nicht erst aufrufen, weil place() in cmd_browser.go:227-231 browserCaption im Kindmodus ohnehin ignoriert.

4. 2 Sekunden sichtbares Top-Level-Aufblitzen vor dem Einbetten [A-Code: cmd_browser.go:162-170, 463-472]:
   launch wartet nach waitForWindow starr 2 Sekunden (time.Sleep(2 * time.Second) in Zeile 168), während der Browser noch ein normales Top-Level-Fenster ist, bevor startBrowser in Zeile 497 embed() ruft. Das erzeugt ein sichtbares Aufblitzen und potenziellen Fokusklau auf Martins Desktop. Im --embed-Modus sollte SetParent sofort greifen, sobald das HWND da ist; das Nachziehen übernimmt ohnehin settle() und watchLayout() im 700-ms-Takt (cmd_browser.go:373-424) [B-Messnotiz: references/browser-einbetten.md:148-174].

5. Profil- und DevToolsActivePort-Hygiene [A-Code: cmd_browser.go:124-130, browserorder.go:26-28, cdp.go:47-78]:
   cdpAttach liest sofort vorhandene Dateien DevToolsActivePort im Profilordner (cdp.go:49-52). Blieb aus einem abgebrochenen Lauf eine alte Datei liegen, versucht cdpAttach bis zum Timeout den alten Port oder verbindet sich im schlimmsten Fall mit einer fremden Instanz. Vor browserProcess.Start() muss DevToolsActivePort gelöscht werden. Zudem brauchen Playwright-Chromium und System-Chrome getrennte Standard-Profilordner (oder eine gemeinsame Pfadauflösung für cmd_browser.go und browserorder.go, z. B. über eine kleine Statusdatei chen-browser-active.json in os.TempDir() oder feste Unterordner), damit ein neuerer Playwright-Build nicht das Profil eines älteren System-Chrome unbrauchbar migriert.

6. Enter-Tasten-Falle bei walk-Shortcuts und gemischte Knopf-Sprache [A-Code: enterkey.go:40-61, cmd_browser.go:295-355]:
   In cmd_browser.go:323 heißt ein Knopf deutsch "Neu laden" zwischen englischen Knöpfen "Back", "Forward", "Open", "Page" (Verstoß gegen die englische Ausgaberegel in AGENTS.md). Und wichtig für jede spätere Integration in chen gui: installEnterKey (enterkey.go:45-58, aktiv in gui_build.go:208) registriert Enter als globales walk.MainWindow-Kürzel und schluckt Enter, wenn der Fokus in einem LineEdit (z. B. Adressfeld) liegt! In cmd_browser.go darf installEnterKey daher nicht blind übernommen werden, ohne Fokus auf Edit/Renderer durchzulassen.

Hinweis zum Messskript window-geometry.ps1:
Die Referenznotiz nennt scripts/window-geometry.ps1 [B-Messnotiz: references/browser-einbetten.md:144]. Im Projektordner /root/esar/tools/go/chen/scripts/ liegt diese Datei NICHT [A-Code: Dateisuche über scripts/]; sie liegt im Skill chen-development unter scripts/window-geometry.ps1 (gelesen über skill_view). In allen Prüfbefehlen muss daher der vollständige Pfad zum Skill-Skript (per wslpath -w) genutzt werden.


## 4. Übergreifende Umsetzungsreihenfolge mit Entscheidungstoren

1. Schritt B1 - Playwright-Chromium auf Windows beschaffen (Voraussetzung):
   - Befehl: Windows-PowerShell npx.cmd playwright install chromium (oder python.exe -m playwright install chromium) [Win-Probe].
   - Abnahmekriterium: Unter %LOCALAPPDATA%\ms-playwright\chromium-*\chrome-win*\chrome.exe existiert genau eine ausführbare Windows-Datei, und ./chrome.exe --version gibt auf Windows eine Chromium-Versionszeile mit Exitcode 0 aus (falls Securepoint blockiert, sofortiger Stopp und Meldung an Martin).

2. Schritt C1 bis C4 - Weg 1 (Playwright-Chromium in chen verdrahten und Einbett-Bugs beheben):
   - Details, Code-Stellen und Einzelbefehle in plans/browser-einbetten-chromium.md.
   - Kurzfassung: Playwright-Exe-Suche (--engine playwright-chromium, Fallback System-Browser, Ausschluss von headless_shell), DevToolsActivePort-Bereinigung, Win32-waitForWindow ohne STA-Bruch, vererbtes classIsChromium für eingebettete Teilbäume, sauberes UIA-SetFocus ohne Fokusklau im Hintergrund, englische Knopfbeschriftung "Reload".
   - Abnahmekriterium technisch (ohne Nutzer-Vordergrund): Win32-Geometrie zeigt Chrome_WidgetWin_1 als echtes WS_CHILD (style enthält 0x40000000, parent == host-HWND), chen32.exe read "Probe" 8 (Standardtiefe 8 statt 30!) zeigt Document "<Seitentitel>" [id=RootWebArea] samt Überschrift und Eingabefeld, und chen32.exe act navigiert per CDP mit verdict="confirmed" und raised=false.

3. Schritt C5 - Hartes Entscheidungstor mit Martin (NVDA-Lesemodus in --embed vs. --separate):
   - Nach vorheriger Ansage an Martin öffnet er das eingebettete Testfenster im Vordergrund, drückt bei Bedarf den Knopf "Page" und prüft mit NVDA, ob der Lesemodus (Pfeiltasten, H für Überschrift, E für Eingabefeld) greift [Win-Probe].
   - Ausgang A (Lesemodus funktioniert): Playwright-Chromium mit --embed ist für NVDA bestätigt und kann als eingebettete Browserfläche genutzt werden.
   - Ausgang B (weiterhin nur Objekt-Navigation, kein Lesemodus): SetParent-Einbettung ist für NVDA endgültig widerlegt. Vorgabe bleibt --separate (eigenes Playwright-Chromium-Fenster + Steuerung über chen/CDP im Hintergrund); kein weiterer Umbau an Win32-Stilen.

4. Schritt F0 / W0 - Optionale Ausschluss-Vorproben für Firefox und WebKit (nur falls Martin ausdrücklich eine Nicht-Chromium-Engine wünscht):
   - Keinen Go-Code für Firefox oder WebKit schreiben, bevor die 10-Minuten-Vorproben aus plans/browser-einbetten-firefox.md (Schritt F1-F3) bzw. plans/browser-einbetten-webkit.md (Schritt W1-W3) bestanden sind!


## 5. Was ich nicht gelesen habe und warum es wichtig sein könnte

Innerhalb von /root/esar/tools/go/chen nicht gelesene Dateien:
- actions.go, confirmation.go, rungs.go, engine.go, policy.go, scope.go, predicate.go, needle.go, type.go, keytype.go: Nur mittelbar über docs/code-review-2026-11-16.md und actor.go eingesehen. Relevant falls chen press oder chen type direkt über UIA (statt über CDP browserorder.go) auf Elemente innerhalb eines eingebetteten Browserfensters zielen soll (etwa auf native Datei-Öffnen-Dialoge des Browsers).
- events.go (Zeilen 1-424 und 495-739), observer.go, cmd_watch.go, cmd_observe.go: Nur Ausschnitt um firstWindowOfProcess (events.go:425-494) gelesen. Könnte relevant sein, falls chen events Fokus- oder Strukturereignisse aus einem WS_CHILD-Browserfenster wegen Prozess-PID-Filterung (chen32-PID vs. Browser-PID!) verwirft [Vermutung aus README.md:463-464: "chen behält mit --pick die Meldungen des überwachten Prozesses und verwirft die übrigen" - ein sehr wichtiger Punkt für spätere Event-Beobachtung eingebetteter Browser!].
- gui_menus.go, gui_tick.go, gui_events.go, makro.go, macrogen.go, record.go, recordelement.go, report.go, formats.go, attrs.go, word.go, excel.go (ab Zeile 100), shot.go, shotdiff.go, diff.go: Für Browser-Einbettung und CDP-Steuerung nicht im Ausführungspfad; recordelement.go könnte bei chen record über einem eingebetteten Browser auf die andere Prozess-PID des Kindfensters treffen (Erlaubnisliste prüft Prozess + Titel laut README.md:660-662).
- Ältere Journale und Einzelnotizen in docs/ (handoff-2026-11-14.md, umsetzungsplan-lehren-2026-11-13.md, aufzeichnung-stufe-c.md, agent-desktop-bestand-2026-11-13.md, agent-desktop-lehren-2026-11-13.md, journal/2026-11-15-phase8-handoff.md): Durch die neueren Stände handoff-2026-11-15.md und code-review-2026-11-16.md abgedeckt.

Außerhalb des Projekts nicht gelesen (durch Planner-Grenzen gesperrt):
- Siehe Abschnitt 6; insbesondere fehlen die echte browsers.json der lokal installierten Playwright-Version sowie der lokale NVDA-Quelltext für die exakte TreeInterceptor-Bedingung bei WS_CHILD-Fenstern.


## 6. Benötigte Lesefreigaben als genaue Pfade (für ~/.hermes/profiles/planner/read-grants.txt)

Folgende Pfade außerhalb von /root/esar/tools/go/chen hätten Vermutungen in diesem Plan bereits vor einem Windows-Lauf durch [A-Code]-Belege ersetzt:

1. /root/.hermes/profiles/planner/read-grants.txt
   Grund: Vom Planner-Guard abgelehnt; zeigt ohne Probieren, welche externen Wurzeln für die Sitzung freigegeben sind.
2. /root/esar/research
   Grund: Vom Planner-Guard abgelehnt; enthält laut /root/esar/AGENTS.md frühere Kandidaten-Prüfnotizen mit Verdikt am Dateikopf (mögliche Vorarbeiten zu Browser/WebView2/Playwright).
3. /root/.cache/ms-playwright
   Grund: Zeigt an den bereits vorhandenen Linux-Ordnern chromium-1208 und chromium-1217 die genaue Playwright-Generation und Revisionsmetadaten dieser Maschine.
4. /mnt/c/Users/Spernau/AppData/Local/ms-playwright
   Grund: Zielverzeichnis der Windows-Playwright-Binaries für die direkte Prüfung der heruntergeladenen Ordner- und Exe-Struktur.
5. /root/3rd/nvda
   Grund: In PLAN.md:166 als lokaler NVDA-Quellbaum (Commit f62c980) belegt. Lesen von source/appModules/chrome.py, source/NVDAObjects/IAccessible/chromium.py und gecko_ia2.py würde am Originalcode beweisen, ob und warum NVDA einem per WS_CHILD eingebetteten Browserfenster den BrowseMode/TreeInterceptor verweigert und ob eine Fenstereigenschaft das ändert.
6. Pfad des installierten Playwright-Pakets (je nach Installation z. B. /usr/lib/node_modules/playwright-core/browsers.json bzw. das entsprechende Python-/Node-Paketverzeichnis)
   Grund: Enthält mit browsers.json die exakte Zuordnung von Revision zu Windows-Archivpfad (chrome-win vs. chrome-win64, exakter Name des WebKit-Starters auf Windows).
