# Code-Review und Refactor-Empfehlungen für chen

Stand: 2026-11-16
Tickets: Epic chen-vnd; Schritt 1 chen-69d, Schritt 2 chen-35x, Schritt 3 chen-edx, Schritt 4 chen-uc8, Schritt 5 chen-9to.
Verzeichnis: /root/esar/tools/go/chen
Rolle: Planner (reine Code-Analyse im Projektverzeichnis, keine Code-Änderung ausgeführt)

Legende der Belegstufen:
- [A-Code]: Direkt am gelesenen Go-Quelltext mit Datei:Zeile bewiesen.
- [B-Messnotiz]: Aus vorhandenen Messprotokollen in docs/ zitiert (nicht in dieser Sitzung neu auf Windows gemessen).
- [Win-Probe]: Verhalten des Ziel-Providers unter Windows, das erst ein Lauf von chen32.exe auf dem Windows-Host beweisen kann.


## Kurzurteil vorab (nach Kosten und Hebel geordnet)

Was heute am meisten Zeit pro Befehl verbrennt:
1. Vor JEDER einzelnen Aktion (`press`, `toggle`, `select`, `expand`, `collapse`, `default`, `check`, `act`) ruft chen bedingungslos `targetInDialog` und `sameAsForeground` auf (`actions.go:358-359`, `actor.go:260-262`). `targetInDialog` (`policy.go:203-205`) startet mit `pid=0` einen Desktop-weiten eingebetteten Dialog-Scan (`collectDialogs` -> `embeddedDialog` bis Tiefe 4 in jedes offene Programmfenster auf dem Desktop, `report.go:591-608`), obwohl `permission` (`policy.go:166-199`) das Ergebnis in fast allen Fällen (immer im Hintergrund, immer mit `--in`, immer bei `toggle`/`select`/`expand`/`collapse`) sofort wegwirft. Allein das kostet auf einem normalen Desktop 500 bis 1.500+ ms pro Aktion [A-Code, B-Messnotiz `report.go:581-583`].
2. Nach jedem Knopfdruck ohne Top-Level-Fensterwechsel (z. B. Knopf in eingebettetem Win11- oder Office-Dialog, Wizard-Schritt, In-App-Knopf) wartet `confirmAction` (`confirmation.go:163-247`) wegen `stateBefore == -1` volle 1.200 ms auf `windowSet()`, bevor `elementGone` (`actions.go:430, 484`, `actor.go:300, 339`) überhaupt erst nachsieht - und `elementGone` (`actions.go:200-208`) läuft danach den gesamten Fensterbaum bis Tiefe 14 noch einmal von vorn ab, statt zuerst das bereits gehaltene `elem` zu prüfen [A-Code].
3. `focusGuard` (`actions.go:151-158`) schläft bei jedem Aufruf, der das Fenster NICHT nach vorn zieht (also im gewünschten Gutfall, bei `close`, bei Vordergrundfenstern und in `makro.go:258` sogar auf der Legacy-Schicht), volle 400 ms ab [A-Code].
4. Jeder Baumlauf (`walker.go:85-123`, `cmd_read.go:260-289`, `notifications.go:99-255`, `uia_text.go:141-174`) macht mindestens 2 Cross-Process-COM-Aufrufe pro Knoten (`GetFirstChildElement`/`GetNextSiblingElement` plus separates `BuildUpdatedCache`), `chen read --text` wegen ungecachtem `IsTextPatternAvailable` sogar 5 COM-Aufrufe pro Knoten [A-Code].

Was heute die Genauigkeit und Fokus-Sicherheit bricht:
1. Schwerer Baum-Abbruchfehler in `chen read`: In `printTree` (`cmd_read.go:237-258`) setzt der erste tiefe Zweig (z. B. Ribbon oder Titelleiste bei `depth > maxDepth`) `run.complete = false`; Zeile 249 (`if !run.complete { return }`) bricht danach das Absteigen in ALLE folgenden Hauptzweige des Fensters (z. B. den Dokumentkörper!) sofort ab [A-Code].
2. Ungefragtes Nach-vorn-Holen im Actor ohne `--yes`: Gibt `legacyAction` in `actor.go:281` einen Fehler zurück (Element hat kein `LegacyIAccessible`), überspringt `actor.go:297` den `if err == nil`-Block ohne Prüfung von `r.Yes` und führt in Zeile 331 direkt das UIA-Pattern aus, das das Fenster nach vorn zieht [A-Code].
3. Fokus-Sabotage am eigenen Dialog: Ist das Zielfenster bereits vorn (`inFront == true`) und öffnet ein Klick rechtmäßig einen modalen Kind-Dialog, hält `focusGuard` (`actions.go:152-163`) den neuen Dialog für Fokusdiebstahl, kämpft 2 Sekunden lang in `restoreFocus` gegen ihn und feuert synthetische `ALT`-Tasten (`actions.go:118-119`) in den offenen Dialog [A-Code].
4. Drei kopierte und auseinandergelaufene Aktions-Implementierungen (`actions.go:326-506`, `actor.go:212-349`, `makro.go:209-310`), fehlende Mehrdeutigkeitsprüfung bei Fenstertiteln (`cmd_windows.go:78-91`, `actions.go:545`, `actor.go:362` schließt bei leerem Fensternamen das erste Desktop-Fenster!), Policy-Lücke bei Hintergrund-Klicks ohne `--in` (`policy.go:172-178`), aktiver Mappe-Wechsel `wb.Activate()` beim bloßen Lesen in `chen excel` (`excel.go:389, 610, 624`) und stumm ignorierte Flags (`--filter` in `root.go:94, 109`, `--in`/`--yes` bei `close` in `cmd_actions.go:123-124`) [A-Code].


## 1. Übersicht über Dateien und Größen

Das Repository enthält im Wurzelverzeichnis 65 Go-Dateien (alle `package main`, keine Unterpakete, keine `*_test.go`-Dateien; zusammen rund 14.840 Zeilen Go-Code) sowie Dokumentation unter `docs/`, Pläne unter `plans/` und PowerShell-Gegenproben unter `scripts/windows-probes/`.

Dateigrößen nach Funktionsgruppen:
- Einstieg, Rahmen, Cache, Budget (810 Zeilen): `main.go` (200), `root.go` (190), `budget.go` (100), `uia_shim.go` (86), `scope.go` (85), `win32windows.go` (63), `uia_availability.go` (47), `needle.go` (44), `predicate.go` (46), `jsonoutput.go` (18) - zusammen 879 Zeilen.
- Lesen, Fenster, Baum, Dialog-Bericht, Benachrichtigungen (2.733 Zeilen): `report.go` (807), `notifications.go` (403), `cmd_read.go` (327), `diff.go` (267), `cmd_latency.go` (265), `uia_text.go` (214), `readoutcome.go` (182), `walker.go` (133), `cmd_windows.go` (93), `webshells.go` (75).
- Aktionen, Policy, Bestätigung, Tippen, Fokus (2.393 Zeilen): `actions.go` (745), `confirmation.go` (313), `keytype.go` (297), `type.go` (294), `policy.go` (273), `cmd_actions.go` (162), `verdict.go` (85), `enterkey.go` (82), `rungs.go` (81), `cmd_type.go` (80), `cmd_focus.go` (72) - zusammen 2.484 Zeilen.
- Actor, Aufträge, Makros, Protokoll (1.693 Zeilen): `makro.go` (588), `actor.go` (397), `macrogen.go` (169), `browserorder.go` (156), `officeorder.go` (131), `actlog.go` (98), `actorclient.go` (89), `cmd_actor.go` (65), `cmd_macro.go` (55).
- Office-COM und Formatprüfung (2.002 Zeilen): `excel.go` (743), `formats.go` (447), `attrs.go` (372), `word.go` (257), `cmd_word.go` (98), `cmd_excel.go` (85).
- Beobachtung und Ereignisse (1.230 Zeilen): `events.go` (739), `observer.go` (238), `cmd_watch.go` (182), `cmd_observe.go` (71).
- Eigene Oberfläche, Browser, Screenshots, Aufzeichnung (3.719 Zeilen): `cmd_browser.go` (707), `gui_build.go` (626), `record.go` (505), `shot.go` (350), `cdp.go` (333), `cmd_gui.go` (310), `gui_script.go` (304), `shotdiff.go` (298), `gui_menus.go` (291), `gui_tick.go` (195), `recordelement.go` (110), `gui_events.go` (105), `cmd_shot.go` (93), `gui_access.go` (92), `cmd_record.go` (54).


## 2. Ziel 1: Geschwindigkeit (Latenz je Befehl, mit Code-Beleg)

### Empfehlung G1: Desktop-weiten Dialog-Scan (`targetInDialog`) und UIA-Fensterlauf (`sameAsForeground`) aus dem heißen Aktionspfad entfernen

Beleg am Code [A-Code]:
- `actions.go:358-359` (`handleAction`), `actions.go:610-612` (`modeCheck`) und `actor.go:260-262` (`actor.execute`) werten vor jedem `permission(...)`-Aufruf strikt beide Argumente aus:
  - `sameAsForeground(root, walker, windowTitle, windowPID)` (`policy.go:234-251`)
  - `targetInDialog(root, walker, path)` (`policy.go:203-212`)
- `targetInDialog` (`policy.go:205`) ruft `collectDialogs(root, walker, 2, newBudgetFor(1500*time.Millisecond))` auf (`report.go:575-610`). Wegen `pid == 0` läuft `scanWindows` über sämtliche Top-Level-Fenster des Desktops und führt für jedes Fenster, das nicht Klasse `#32770` ist, `embeddedDialog(w.elem, walker, 4)` (`report.go:603`) aus - also einen 4 Ebenen tiefen UIA-Walk durch jedes offene Anwendungsfenster (Browser, Terminal, Editor, Office, Explorer). Der eigene Kommentar in `report.go:581-583` hält fest: "scanning every top-level window with the embedded-dialog search costs seconds per round".
- In `permission` (`policy.go:166-199`) wird der Parameter `inDialog` aber überhaupt nur in einem einzigen Fall gelesen: wenn `inFront == true` UND `stage == stageBound` UND `targetWindow == ""` (`policy.go:194`). Bei allen Hintergrundaktionen (`!inFront`), bei jedem Aufruf mit `--in`, bei `toggle`/`select`/`expand`/`collapse` (`stageFree`) und bei gefährlichen Namen (`stageLocked`) wird das Ergebnis ungenutzt verworfen.
- Ebenso läuft `sameAsForeground` (`policy.go:234-251`) über UIA `scanWindows` (inklusive `cachedNode` + `OpenProcess` + `QueryFullProcessImageNameW` + `Get_CurrentNativeWindowHandle` je Fenster), obwohl `fg := foregroundWindow()` das Win32-`HWND` bereits hat und `windowPID(fg)` sowie `windowText(fg)` (`keytype.go:97-111`) per `user32.dll` ohne jeden COM-Aufruf antworten.

Umbau:
- `sameAsForeground` und `foregroundIdentity` (`policy.go:220-266`) komplett auf Win32 `foregroundWindow()`, `windowPID(fg)` und `windowText(fg)` umstellen (0 COM-Aufrufe). Optional noch präziser: `finding` speichert direkt das Top-Level-`HWND` des Trefferfensters (`windowHandle uintptr`), sodass `inFront` ein reiner Vergleich `windowHandle != 0 && windowHandle == foregroundWindow()` ist.
- `inDialog` bereits beim ohnehin laufenden `findElementByNameFull` (`actions.go:243-312`, `scope.go:56-85`) als Feld `finding.inDialog bool` mitführen: `true`, wenn `w.node.class == "#32770"` oder `w.node.class == "NUIDialog"` oder `scope.resolve` über `embeddedDialog` eingestiegen ist oder auf dem Pfad zum Treffer ein Element mit `ControlType == Window` unterhalb des Top-Level-Fensters bzw. Klasse `bosa_sdm_*` / `ContentDialog` lag. `targetInDialog` (`policy.go:203-212`) ersatzlos streichen.

Erwartete Wirkung:
- Spart ca. 400 bis 1.500+ ms bei JEDEM Aufruf von `press`, `toggle`, `select`, `expand`, `collapse`, `default`, `check` und bei jedem `act`-Auftrag (je nach Anzahl offener Fenster auf dem Desktop).
- Beseitigt zugleich den falsch-positiven Teilstring-Treffer `strings.Contains(path, d.Title)` in `policy.go:207`.

Aufwand:
- Klein (ca. 45 Zeilen Umbau in `policy.go`, `actions.go`, `scope.go`, `actor.go`).

Prüfung:
- Vorher/Nachher Wanduhrzeit von `chen check "OK" --in "<Testfenster>"` und `chen press "<Harmloser Knopf>" --in "<Testfenster>"` bei 10+ offenen Hintergrundfenstern (darunter Browser und Office) messen; zusätzlich per Zähler in `collectDialogs` prüfen, dass `press` und `act` null Aufrufe von `collectDialogs` auslösen.


### Empfehlung G2: 1.200 ms Blind-Polling in `confirmAction` und doppelten Vollbaumlauf in `elementGone` beseitigen

Beleg am Code [A-Code]:
- Für `UIA_InvokePatternId` (10000) und `UIA_LegacyPatternId` (10018) gibt `patternState` immer `-1` zurück (`confirmation.go:48-49`).
- In `confirmAction` (`confirmation.go:156-248`) läuft deshalb bei jedem Knopfdruck nur Zweig 2 (`windowSet()`, `confirmation.go:201`). Öffnet oder schließt der Klick kein Top-Level-Win32-Fenster (weil er z. B. einen eingebetteten Win11-`Popup`-/XAML-Dialog oder Office-`bosa_sdm_*`-Dialog schließt, eine Dialogseite weiterschaltet oder einen Knopf im Fenster betätigt), ändert sich `windowSet()` nie. Die Schleife schläft zwingend `15 * 80 ms = 1.200 ms` bis `confirmationWait` ab (`confirmation.go:30-31, 163, 246`).
- Erst NACH Ablauf dieser vollen 1.200 ms rufen `actions.go:430`, `actions.go:484`, `actor.go:300` und `actor.go:339` `elementGone(root, walker, nd.name, nd.kind, maxDepth, onlyIn)` auf.
- `elementGone` (`actions.go:200-208`) prüft NICHT den bereits gehaltenen COM-Zeiger `elem`, sondern startet `findElementByNameFull` (einen kompletten UIA-Baumlauf über das Zielfenster bis `maxDepth = 14`, und ohne `--in` über alle Fenster!) komplett von vorn.

Umbau:
- Neue Schnellprobe `elemVanishedOrDisabled(elem *wa.IUIAutomationElement, wasOffscreen bool) (bool, string)` direkt auf `elem`: ruft `cachedNode(elem)` auf (1 einziger Cross-Process-COM-Aufruf). Liefert `classifyReadError(err) == outcomeGone` (`readoutcome.go:108-127`, z. B. `UIA_E_ELEMENTNOTAVAILABLE` `0x80040201` oder ungültiges `HWND`) oder wechselt `nd.offscreen` von `false` auf `true`, ist das Verschwinden sofort in der ersten 80-ms-Runde bewiesen.
- Diese Probe direkt IN die Schleife von `confirmAction` (`confirmation.go:163-247`) aufnehmen (neben `windowSet()`).
- Nur wenn `elem` selbst ein statischer Container blieb oder der Provider alte Proxys am Leben hält, einmalig am Ende einen auf das getroffene Top-Level-Fenster (`windowElem`, nicht `root`!) begrenzten Nachblick machen. `elementGone` über den ganzen Desktop streichen.

Erwartete Wirkung:
- Senkt die Bestätigungszeit für eingebettete Dialoge (Win11 Notepad, WinUI, Office SDM, Wizard-Schritte) von `1.200 ms + Vollbaumlauf` (typisch 1.500 bis 2.500 ms) auf `80 bis 160 ms`.

Aufwand:
- Klein bis mittel (ca. 60 Zeilen in `confirmation.go`, `actions.go`, `actor.go`, `makro.go`).

Prüfung:
- Laufprobe am eingebetteten Win11-Notepad-Speicherdialog (`Popup` "Editor", Knopf "Nicht speichern"): Latenz von `chen press "Nicht speichern" --in Editor --yes` messen; Bestätigung muss unter 250 ms mit `confirmed` zurückkehren statt erst nach >1.200 ms über den Nachlauf.


### Empfehlung G3: 400 ms Pflichtschlaf aus `focusGuard` im Gutfall streichen

Beleg am Code [A-Code]:
- `focusGuard` (`actions.go:144-168`) pollt nach `tun()` in einer Schleife bis `deadline := time.Now().Add(400 * time.Millisecond)` alle 50 ms `if foregroundWindow() != before`.
- Bleibt das Fenster ruhig im Hintergrund (`foregroundWindow() == before`, also genau der erwünschte Fall!), wartet die Schleife jedes Mal die vollen 400 ms ab (`actions.go:151-158`).
- Das trifft:
  1. Jedes `chen close` (`actions.go:576`) und `actor.doClose` (`actor.go:383`), obwohl `WindowPattern.Close` laut `policy.go:150-151` nie den Fokus zieht.
  2. Jede Aktion auf einem Fenster, das BEREITS im Vordergrund ist (`inFront == true`, `actions.go:464`, `actor.go:331`), wo `foregroundWindow()` vorher wie nachher dasselbe Fenster ist.
  3. Jeden `dialogPress` in Makros schon auf der Legacy-Schicht (`makro.go:258`), wo `withFocusGuard` pauschal 400 ms aufschlägt.

Umbau:
- Wenn `inFront == true` war, `focusGuard` gar nicht aufrufen (löst zugleich den schweren Fokus-Fehler F2!).
- Bei `WindowPattern.Close` (`actions.go:576`, `actor.go:383`) und `LegacyIAccessible` (`makro.go:258`) keinen 400-ms-Polling-Loop fahren, sondern wie in `actions.go:398-399` direkt nach Rückkehr des synchronen COM-Aufrufs (plus höchstens 1 Nachprüfung nach 30 ms) `foregroundWindow() != before` prüfen und nur im Fall einer Abweichung `restoreFocus(before)` rufen.
- Selbst bei echten Hintergrund-Musteraufrufen (`Invoke`/`Toggle`) passiert ein Fokuswechsel durch den Provider während des synchronen COM-Aufrufs oder beim ersten Message-Tick unmittelbar danach: Prüfung sofort + nach 40 ms genügt (oder ereignisbasiert, falls nötig), statt starrer 400 ms.

Erwartete Wirkung:
- Spart sofort 360 bis 400 ms bei jedem `close`, jedem Vordergrund-Musteraufruf, jedem `dialogPress` im Makro und jedem nicht-hochziehenden Hintergrund-Muster.

Aufwand:
- Klein (ca. 30 Zeilen in `actions.go`, `actor.go`, `makro.go`).

Prüfung:
- Wanduhrzeit von `chen close` auf einem Testfenster und `chen press` auf einem bereits fokussierten Fenster vor und nach dem Umbau messen (Reduktion um ~400 ms).


### Empfehlung G4: Cross-Process-COM-Aufrufe pro Knoten halbieren (`*BuildCache` im TreeWalker + vollständiger `CacheRequest`)

Beleg am Code [A-Code]:
- In allen 8 Baumläufen des Programms wird pro besuchtem Knoten zuerst ungecacht navigiert und danach separat `BuildUpdatedCache` über die Prozessgrenze geschickt:
  - `walker.go:85, 90, 123` (`walkTree`: `GetFirstChildElement` / `GetNextSiblingElement` + `cachedNode`)
  - `cmd_read.go:260, 265, 289` (`printTree`, plus 3. Aufruf `Get_CurrentBoundingRectangle` in Zeile 303 bei `--coords`)
  - `notifications.go:99, 105, 120` (`scanWindows`), `172, 177, 196` (`dumpCompact`, plus `textOfElement` auf jedem Knoten in Zeile 183!), `234, 239, 255` (`looksLikeContentDialog`)
  - `uia_text.go:141, 146, 169` (`dumpText`)
  - `report.go:348, 353, 354, 390` (`describeDialog`: `GetFirstChildElement`/`GetNextSiblingElement` + `cachedNode` + ungecachtes `Get_CurrentBoundingRectangle` auf jedem einzelnen Knoten im Dialog, selbst auf ignorierten `Pane`/`Group`-Knoten!)
  - `diff.go:57, 62, 77` (`snapshotTree`) und `cmd_latency.go:193, 198, 211` (`countTree`).
- Besonders teuer ist `chen read --text` (`uia_text.go:146-160` + `uia_availability.go:19-46`): Für jeden Knoten im Baum ruft `dumpText` `GetNextSiblingElement` (1), `cachedNode` (2), `textOfElement` -> `GetCurrentPattern(UIA_TextPatternId)` (3) und bei `state == textAbsent` (~98 % aller Knoten!) `encodingNote` auf, das noch ungecacht `Get_CurrentPropertyValue(30040)` (4) und `Get_CurrentPropertyValue(30043)` (5) abfragt - 5 Cross-Process-COM-Aufrufe pro Knoten!
- `prepareUIA` (`root.go:177-185`) registriert im `CacheRequest` bisher nur 6 Eigenschaften (`Name`, `AutomationId`, `ClassName`, `ControlType`, `ProcessId`, `IsOffscreen`). Es fehlen `UIA_IsTextPatternAvailablePropertyId` (30040), `UIA_BoundingRectanglePropertyId` (30001) und `UIA_NativeWindowHandlePropertyId` (30020).

Umbau:
1. In `uia_shim.go` zwei dünne Helfer `firstChildCached(walker, elem, cache)` und `nextSiblingCached(walker, elem, cache)` ergänzen, die `IUIAutomationTreeWalker::GetFirstChildElementBuildCache` und `GetNextSiblingElementBuildCache` direkt mit `cache` aufrufen und `(elem, node, err)` in EINEM einzigen COM-Roundtrip liefern (`nodeFromCached(elem)` liest dann nur noch lokale `Cached*`-Werte im eigenen Prozess ohne `buildUpdatedCache`!).
2. In `prepareUIA` (`root.go:177-185`) und in einem eigenen `CacheRequest` des Actor-Threads (`actor.go:165-180`) zusätzlich `30040` (`IsTextPatternAvailable`), `30020` (`NativeWindowHandle`) und `30001` (`BoundingRectangle`) cachen.
3. In `dumpText` (`uia_text.go:148`) und `dumpCompact` (`notifications.go:183`) `textOfElement` überhaupt nur noch aufrufen, wenn das gecachte `IsTextPatternAvailable` wahr ist; `encodingNote` nur ausgeben, wenn ein echtes Text-Control (`Document` oder `Edit`) wider Erwarten kein `TextPattern` hat.
4. In `describeDialog` (`report.go:354`) das Rechteck erst abfragen (bzw. aus dem Cache lesen), nachdem der `switch nd.kind` (`report.go:356`) entschieden hat, dass der Knoten überhaupt `Text` oder `Button` ist.

Erwartete Wirkung:
- Halbiert die Anzahl der Cross-Process-COM-Aufrufe in jedem `read`, `press`, `check`, `dialogs`, `watch` und `latency`-Lauf (z. B. bei 300 Knoten: 300 statt 600 IPC-Roundtrips; bei `chen latency`: erwartete Halbierung der `walk`-Zeit).
- Beschleunigt `chen read --text` und `chen notifications` um Faktor 3 bis 5 (1 COM-Aufruf pro Nicht-Text-Knoten statt 4 bis 5) und befreit `chen read --text` vom `[no TextPattern ...]`-Rauschen.

Aufwand:
- Mittel (ca. 120 Zeilen über `uia_shim.go`, `root.go`, `main.go`, `walker.go`, `cmd_read.go`, `uia_text.go`, `notifications.go`, `report.go`).

Prüfung:
- Mit dem eingebauten Messwerkzeug `chen latency "<Fenster>" --runs 5 --json` (`cmd_latency.go:95-115`) Median von `walk_ms` und `nodes` vor und nach dem Umbau auf demselben Fenster (z. B. Word oder Browser) vergleichen; zusätzlich `chen read "<Fenster>" --text` Zeit und Zeilenzahl vergleichen.


### Empfehlung G5: Win32 statt UIA für reine Fenster-/Klassen-Suche, PID-Namenscache in `scanWindows` und Wegfall unnötiger UIA-Initialisierung

Beleg am Code [A-Code]:
- `notifications.go:104-114` (`scanWindows`): Ruft für jedes der 40 bis 80 Top-Level-Fenster `processName(nd.pid)` (`notifications.go:30-50`: `OpenProcess` + `QueryFullProcessImageNameW` + `CloseHandle`) auf - ohne Cache pro `pid` und selbst dann, wenn der Aufrufer (`findWindowByIndex`, `firstWindowOfProcess`, `scope.resolve`, `shotTarget`) `w.process` nie liest.
- `excel.go:98-109, 130, 596` und `word.go:24`: `findWindowByClass(root, walker, "XLMAIN")` / `"OpusApp"` läuft über UIA `scanWindows`, nur um das `HWND` von Excel oder Word für `AccessibleObjectFromWindow` zu finden. Ebenso initialisiert `root.go:80-85` für `chen excel`, `chen word`, `chen send-text` und sogar für `chen act` (`cmd_actor.go:21` hat kein `noUIA`) jedes Mal `prepareUIA()` auf dem Hauptthread! Bei `chen act` wird UIA dadurch doppelt initialisiert (einmal STA in `root.go:83`, einmal MTA in `actor.go:165`), und der MTA-Actor-Thread nutzt das auf dem STA-Thread erzeugte globale `cache`-COM-Objekt (`main.go:63`) ungeprüft über Apartment-Grenzen hinweg!
- `notifications.go:300-336` (`modeNotifications`): Durchläuft `scanWindows` zweimal komplett nacheinander statt in einem einzigen Durchgang.
- `type.go:200-203` (`typeChecked`): Ist der übergebene Name die Beschriftung neben einem Eingabefeld (der Normalfall in Dialogen), durchsucht `typeChecked` erst alle Fenster vergeblich nach `kind="Edit"`, durchsucht danach ein zweites Mal alle Fenster nach `kind=""` und läuft in `editableFieldBeside` (`type.go:121-148`) ein drittes Mal das gesamte Fenster ab (inklusive ungecachtem `Get_CurrentBoundingRectangle` und `valuePatternOf` auf jedem Knoten!).
- `actions.go:299-310` (`findElementByNameFull`): Selbst wenn `--in "Fenster"` angegeben ist, sammelt chen alle fremden Fenster in `later` und führt bei `len(f.hits) == 0` (z. B. Tippfehler im Elementnamen) `probe(w, true)` -> `embeddedDialog` (4 Ebenen tief!) auf JEDEM offenen Programm des Desktops aus.

Umbau:
1. `scanWindows`: `processName` lazy erst bei Bedarf abfragen oder in einer kurzlebigen `map[int32]string` pro `scanWindows`-Lauf nach `pid` cachen.
2. `findWindowByClass` in `excel.go:98` durch Win32 `FindWindowW` / `EnumWindows` ersetzen; `chen excel`, `chen word`, `chen send-text` und `chen act` in ihren `cmd_*.go` mit `Annotations: map[string]string{"noUIA": "true"}` versehen (`excel` und `word` rufen nur `ole.CoInitializeEx` auf; `actor.loop` legt seinen eigenen `CacheRequest` auf seinem eigenen MTA-Thread an).
3. `modeNotifications` (`notifications.go:300-336`) zu einem einzigen `scanWindows`-Durchlauf zusammenlegen.
4. `typeChecked` (`type.go:200-210`): Einen einzigen `findElementByNameFull`-Lauf ohne `kind`-Filter machen; wenn Treffer unter den Kandidaten direkt ein `Edit`/`ComboBox`/`Document` mit `ValuePattern` ist, diesen bevorzugen, sonst im selben Fenster über den bereits bekannten Nachbarbereich das nächste Feld wählen.
5. `findElementByNameFull` (`actions.go:299-310`): Wenn `--in` gesetzt ist und mindestens ein Top-Level-Fenster auf `--in` gepasst hat (`matchedWindow > 0`), NICHT in fremden Fenstern (`later`) weitersuchen, wenn das Element im genannten Fenster fehlt.

Erwartete Wirkung:
- `chen excel` und `chen word` starten ohne UIA-Setup und ohne UIA-Fensterlauf (spart 100 bis 3.000+ ms, insbesondere wenn irgendein fremdes Fenster im Hintergrund langsam auf UIA antwortet).
- Fehltreffer mit `--in` antworten in ~50-150 ms statt nach Sekunden-Scan über alle Desktop-Fenster.
- Halbiert die Suchzeit von `chen type` bei beschrifteten Eingabefeldern und von `chen notifications`.

Aufwand:
- Mittel (ca. 110 Zeilen über `notifications.go`, `excel.go`, `cmd_excel.go`, `cmd_word.go`, `cmd_type.go`, `cmd_actor.go`, `actor.go`, `type.go`, `actions.go`).

Prüfung:
- Laufzeit von `chen excel --sheets` (auch während ein fremdes Testfenster einen modalen Dialog offen hält!) und Laufzeit von `chen press "GibtEsNicht" --in Editor` messen.


### Empfehlung G6: Kaltstart-Kosten aus WSL bei Befehlsfolgen vermeiden (`chen act` um Lese- und Tippaufträge erweitern)

Beleg am Code und in Messnotizen [A-Code, B-Messnotiz]:
- Laut `docs/plan-hintergrund-steuerung-2026-11-12.md:267-268` kostet allein der Prozessstart einer Windows-Binary aus WSL über `\\wsl.localhost` 412 bis 748 ms (von `/mnt/c` ~150-250 ms), bevor `main()` die erste Zeile ausführt.
- `chen act` (`actor.go:194-239`) hält zwar bereits einen warmen COM-/UIA-Worker-Thread am Leben, akzeptiert aber bisher nur Aktions- und Office-/Browser-Schreibaufträge (`press`, `toggle`, `select`, `expand`, `collapse`, `default`, `close`, `word-append`, `excel-set`), jedoch weder `windows`, `dialogs`, `read` noch UIA-`type`. Dadurch muss ein Agent für "Fenster prüfen -> Feld ausfüllen -> Knopf drücken -> Dialog prüfen" viermal kalt starten (4 × WSL-Interop + 4 × `prepareUIA()`).

Umbau:
- `order` / `answer` in `actor.go:53-89` um Leseaufträge (`windows`, `dialogs`, `read`, `check`) und UIA-`type` erweitern (UIA-`type` von Browser-`type` trennen, siehe A4/F5!).
- Optional: Wenn eine lokale Named Pipe oder ein lokaler Loopback-Endpunkt eines laufenden `chen act` aktiv ist (explizit gestartet durch Nutzer oder Session), können CLI-Aufrufe denselben warmen Prozess nutzen statt jedes Mal COM/UIA kalt aufzubauen.

Erwartete Wirkung:
- Spart bei mehrschrittigen Abläufen aus WSL 300 bis 700 ms Prozess- und UIA-Kaltstart pro Schritt.

Aufwand:
- Mittel (ca. 130 Zeilen in `actor.go` und `browserorder.go`).

Prüfung:
- 5 aufeinanderfolgende JSON-Zeilen (`windows`, `dialogs`, `check`, `press`, `dialogs`) in eine laufende `chen act`-Instanz pipen und Gesamtzeit gegen 5 einzelne CLI-Aufrufe messen.


## 3. Ziel 2: Genauigkeit (weniger Fehlgriffe, weniger Verwechslungen, klarere Meldungen)

### Empfehlung A1: Schweren Baum-Abbruchfehler und COM-Referenzleck in `printTree` (`chen read`) beheben

Beleg am Code [A-Code]:
- `cmd_read.go:234-258`:
  - Zeile 234 initialisiert `run := treeRun{complete: true}`.
  - Zeile 237-243 definiert `cut`: setzt `run.complete = false`.
  - Zeile 249-251 prüft ganz am Anfang jedes `walk`-Aufrufs: `if !run.complete { return }`.
  - Zeile 252-257 prüft direkt darunter: `if depth > maxDepth || rawDepth > rawCap { cut(fmt.Sprintf("depth limit %d reached", maxDepth), via); return }`.
- Konkrete Fehlerfolge: Sobald der ERSTE tiefe Teilbaum eines Fensters (z. B. Titelleiste, Menüband/Ribbon in Word/Excel oder Adress-/Tableiste im Browser) `depth > maxDepth` erreicht, wird `run.complete = false` gesetzt. Kehrt die Rekursion danach zur Wurzel zurück und will das nächste Top-Level-Kind des Fensters (z. B. den Dokumentkörper oder Inhaltsbereich auf Tiefe 2!) ablaufen, kehrt `walk` in Zeile 249 sofort zurück! Alle späteren Geschwisterzweige im gesamten Fenster fehlen ab Tiefe 2 vollständig, während am Ende nur `incomplete: depth limit 8 reached, stopped at ...` steht.
- Zweiter Fehler in `printTree` (`cmd_read.go:259-288, 317-319`): `children` sammelt vorab alle Geschwister mit aktiver COM-Referenz. Bricht die Schleife bei `b.over()` (`279-283`) oder `sib > 5000` (`284-288`) mit `return` ab, wird nur `child.Release()` auf dem aktuellen Element gerufen; alle übrigen Elemente in `children` überspringen Zeile 317-319 und leaken ihre COM-Referenz.
- Dritter Fehler in `printTree` (`cmd_read.go:297, 307, 311`): Elemente werden auf `logical = depth + 1` ausgegeben, bevor der rekursive Aufruf `depth > maxDepth` prüft. Dadurch gibt `--depth 3` bis Einrückung 4 aus und meldet selbst dann `incomplete: depth limit 3 reached`, wenn ein Blatt auf der letzten erlaubten Ebene noch Kinder hätte oder gerade erst auf Tiefe 4 gedruckt wurde.

Umbau:
- Zeit-/Knoten-Abbruch (`aborted bool`: Budget abgelaufen oder `sib > 5000`, beendet den gesamten Lauf) strikt trennen von lokalem Tiefenschnitt (`depthTruncated bool`: merkt für das JSON-/Text-Urteil `complete = false, reason = "depth limit ..."`, beendet aber NUR den aktuellen Ast per `return`, NICHT die Geschwisteräste!).
- `defer releaseAll(children)` direkt nach dem Sammeln der `children`-Slice setzen (und kein einzelnes `child.Release()` mehr in den Abbruchzweigen, um Doppel-Release auszuschließen).
- Tiefengrenze vor dem Abstieg konsistent mit `walkTree` (`walker.go:78-80`) prüfen: `depth == maxDepth` gibt die Knoten dieser Ebene aus und steigt nur dann ab bzw. markiert `depthTruncated`, wenn dort tatsächlich noch ein Kind existiert.

Erwartete Wirkung:
- `chen read` zeigt erstmals zuverlässig den gesamten Fensterbaum hinter tiefen Menübändern/Toolbars (insbesondere Office, Browser, komplexe WinForms/WPF-Masken), ohne stummen Verlust ganzer Hauptbereiche.

Aufwand:
- Klein (ca. 35 Zeilen in `cmd_read.go`).

Prüfung:
- `chen read "<Word- oder Browser-Fenster>" --depth 4 --json`: Prüfen, dass NACH einem Ribbon-/Toolbar-Zweig mit Tiefe >4 auch die nachfolgenden Geschwisterzweige (Dokumentkörper / Hauptbereich) bis Tiefe 4 vollständig im Baum erscheinen.


### Empfehlung A2: Eindeutige Fensterauflösung statt blindem Ersttreffer bei `read`, `close`, `shot`, `send-text`, `focus`, `watch`

Beleg am Code [A-Code]:
- `cmd_windows.go:78-91` (`resolveWindow`): Gibt das erste Top-Level-Fenster zurück, dessen Titel ODER Klassenname den Teilstring enthält (`strings.Contains`). Bei zwei offenen Notepad- oder Chrome-Fenstern trifft `chen read Notepad` still das erste in der Z-Ordnung; bei leerem String trifft es das allererste Fenster auf dem Desktop.
- `actions.go:537-555` (`modeClose`) und `actor.go:358-369` (`doClose`): Schließen ohne Mehrdeutigkeitsprüfung das erste Fenster mit passendem Titel-Teilstring! In `actor.doClose` (`actor.go:362`) fehlt sogar die Prüfung `if r.Window == "" && r.Pick <= 0` - ein Auftrag `{"action":"close"}` ohne `window` prüft `strings.Contains(title, "")`, findet `true` beim ersten Top-Level-Fenster und schließt ungefragt das vorderste/erste Fenster auf dem Desktop!
- Gleiches Ersttreffer-Verhalten ohne Mehrdeutigkeitsmeldung in `events.go:440-453` (`resolveWindowSpec`), `shot.go:74-91` (`shotTarget`), `keytype.go:198-207` (`sendTextChecked`), `cmd_focus.go:50-63` (`runFocus`).

Umbau:
- Eine einzige Funktion `resolveTargetWindow(root, walker, titlePart string, pick int, pid int32) (winRef, error)` für alle fensterbezogenen Befehle:
  1. Sind `titlePart == ""`, `pick <= 0` und `pid <= 0`, sofort Fehler (`"no target window specified"`).
  2. Bei `pick > 0`: exakter Index.
  3. Bei `titlePart != ""`: alle sichtbaren/benannten Treffer sammeln. Gibt es genau 1 exakten Titeltreffer unter mehreren Teilstring-Treffern, gewinnt der exakte Titel (analog zu `finding` in `predicate.go:22-37`). Gibt es >=2 gleichrangige Treffer, wird NICHT geraten, sondern mit Exitcode 3 (`ambiguous window`) abgelehnt und jede Kandidatenzeile samt `[pick]` und `(PID N, Prozess)` ausgegeben.

Erwartete Wirkung:
- Verhindert das versehentliche Schließen, Beschreiben oder Auslesen des falschen Fensters bei mehreren gleichartigen Fenstern und schließt den Leerstring-Bug in `actor.doClose`.

Aufwand:
- Mittel (ca. 70 Zeilen zentral + Austausch in 6 Aufrufern).

Prüfung:
- Zwei Notepad-Fenster öffnen: `chen read Editor` und `chen close Editor` müssen mit Exitcode 3 und den beiden Kandidaten samt `--pick`-Nummer ablehnen; `{"action":"close"}` in `chen act` muss sofort mit `refused` antworten.


### Empfehlung A3: Policy-Lücke bei ungebundenen Hintergrund-Aktionen schließen (`policy.go:172-178`)

Beleg am Code [A-Code]:
- In `policy.go:194-198` verlangt `permission` für ein Vordergrundfenster (`inFront == true`) bei `press` (`stageBound`) zwingend entweder `--in` (`targetWindow != ""`) oder einen erkannten Dialog (`inDialog`): `"refused: %q needs a window binding (stage bound)"`.
- Steht der gefundene Knopf dagegen in einem HINTERGRUNDFENSTER (`!inFront`), kehrt `policy.go:172-177` vorab mit `return true, stageBackground, ""` zurück - OHNE `targetWindow != "" || inDialog` zu prüfen!
- Zusammen mit `findElementByNameFull` (`actions.go:294-305`), das ohne `--in` sämtliche offenen Fenster des Desktops durchläuft, bewirkt das das genaue Gegenteil der Sicherheitsabsicht: Ist im aktiven Fenster kein Knopf `"Weiter"` vorhanden, klickt `chen press "Weiter"` (ohne `--in` und ohne `--yes`!) ungefragt auf einen `"Weiter"`-Knopf in irgendeinem verdeckten Hintergrundfenster!

Umbau:
- In `policy.go:172-178`: Für `!inFront` muss mindestens genauso streng wie im Vordergrund gelten: Wenn `targetWindow == ""` (kein `--in` und kein `--pick`), wird jede Hintergrund-Aktion verweigert (`"refused: %q is in background window %q; name the window with --in"`). Im Hintergrund darf niemals ohne explizite Fensterbindung über den ganzen Desktop geraten werden.

Erwartete Wirkung:
- Eliminiert Desktop-weite Geisterklicks in verdeckten Fenstern bei vergessenem `--in`.

Aufwand:
- Sehr klein (10 Zeilen in `policy.go` + Anpassung in `findElementByNameFull`: ohne `--in` nur Vordergrundfenster bzw. echte Dialoge absuchen, oder Treffer in Hintergrundfenstern nur zur Fehlermeldung benennen).

Prüfung:
- Testfenster mit Knopf `"Probe"` in den Hintergrund legen, anderes Fenster nach vorn holen, `chen press "Probe"` ohne `--in` aufrufen: muss mit `refused` und Nennung des Hintergrundfensters (Exitcode 5) abweisen statt im Hintergrund zu klicken.


### Empfehlung A4: Drei kopierte Aktions-Pipelines (`actions.go`, `actor.go`, `makro.go`) zu einer einzigen Kernfunktion zusammenführen

Beleg am Code [A-Code]:
- Dieselbe Logik ("Element finden -> Policy prüfen -> Rung 1 Legacy mit Modal-Timeout -> Bestätigung -> Eskalation auf Rung 2 UIA-Pattern mit Fokuswächter -> Bestätigung -> Log") existiert heute dreimal mit gravierenden Abweichungen:
  1. `handleAction` + `runRungs` (`actions.go:326-506`)
  2. `actor.execute` (`actor.go:212-349`): nutzt `runRungs` gar nicht; vergisst bei `legacyAction`-Fehler die `!r.Yes`-Sperre (`actor.go:297, 331`); nennt `fgBefore != foregroundWindow()` irreführend `restored` (`actor.go:282`), obwohl nichts wiederhergestellt wurde.
  3. `dialogPress` (`makro.go:209-310`): prüft weder `permission` noch `isDangerousName` (drückt gefährliche Knöpfe wie `"Löschen"` oder `"Nicht speichern"` ohne `{yes: true}`!); ruft `patternMethod(elem, UIA_LegacyPatternId, 1)` synchron OHNE den 1.500-ms-Modal-Timeout von `legacyAction` auf (`makro.go:259` -> hängt bei modalem Folgedialog bis zum 60-s-Makrolimit, und `vm.Interrupt` in `makro.go:514` kann einen blockierten Win32-COM-Syscall nicht abbrechen!); lässt `elementGone` weg (`makro.go:263, 299`); fällt bei `{quiet: true}` ohne `{yes: true}` auf `InvokePattern` durch (`makro.go:285-296`); schreibt in `makro.go:301-302` immer `result=confirmed` ins Aktionslog, selbst wenn `confirmed == false` ist!
- Außerdem fängt `isBrowserOrder` (`actor.go:222`, `browserorder.go:30-35`) die Aktionsnamen `"type"`, `"click"` und `"text"` pauschal vor den UIA-Aktionen ab, selbst wenn `r.Window != ""` ein normales Windows-Fenster meint (`act({action:"type", element:"Dateiname", window:"Speichern unter", ...})` scheitert mit `"no chen browser running"`!).

Umbau:
- Eine gemeinsame Struktur `actionRequest` / `actionOutcome` bauen, die `runRungs` nutzt und sowohl von `handleAction` (CLI), `actor.execute` (Actor/GUI) als auch `dialogPress` (Makro) aufgerufen wird.
- Browser-Aufträge in `actor.go:222` eindeutig benennen (`browser-navigate`, `browser-click`, `browser-type`, `browser-text`, mit Rückwärtskompatibilität nur wenn `r.Window == ""` und `r.Element == ""` bzw. `r.Selector != ""`), sodass `"type"` im Actor regulär `typeChecked` für UIA-Felder bedient.

Erwartete Wirkung:
- Beseitigt auf einen Schlag Policy-Umgehung, Modal-Hänger und Falsch-Logging in Makros, den Fokus-Bug im Actor und die Blockade von UIA-`type` in `chen act`/`chen gui`; halbiert den Wartungsaufwand (~200 Zeilen Duplikat entfallen).

Aufwand:
- Mittel (ca. 160 Zeilen Umbau in `actions.go`, `actor.go`, `makro.go`, `browserorder.go`).

Prüfung:
- Makro-Laufprobe mit `dialogPress("Nicht speichern", "Editor")` ohne `{yes: true}` muss wegen `isDangerousName` verweigert werden; `dialogPress` auf einem Knopf, der einen modalen Dialog öffnet, muss nach ~1,5 s mit `returned=false` sauber zurückkehren statt 60 s zu hängen.


### Empfehlung A5: Stumm ignorierte Schalter (`--filter`, `close --in/--yes`), Excel-Typ-/Rücklesebruch, Sprachreste und Ressourcen-Lecks bereinigen

Beleg am Code [A-Code]:
1. `--filter` wird fast überall still ignoriert:
   - `root.go:109` registriert `--filter` global (`"only print lines that contain TEXT"`).
   - `cmd_windows.go:20` nennt `chen windows --filter excel` als offizielles Beispiel; `main.go:106-133` (`listWindows`) liest `filterText` jedoch an keiner Stelle!
   - `cmd_watch.go:96` nennt `chen events --pick 3 --filter Setup 120` als offizielles Beispiel; `root.go:91-95` setzt `eventFilter = filterText` aber NUR innerhalb von `if sinkPath != ""`! Ohne `--sink` wird `--filter` auch bei `events` komplett ignoriert, und selbst mit `--sink` filtert es nur `pollDialogs` (`events.go:684`), nicht `drain()` (`events.go:109`).
2. `close` ignoriert seine eigenen Flags:
   - `cmd_actions.go:123-124` registriert `--in` und `--yes` auf `chen close`, übergibt sie aber nicht an `modeClose` (`cmd_actions.go:118`, `actions.go:531`). `chen close --in Editor` meldet irreführend `"close: name a window or give --pick"`.
3. Excel-Schreib-/Rücklese-Widerspruch zwischen CLI und Actor:
   - `excel.go:162, 166` (`modeExcelSet`): konvertiert `"42"` über `typedValue` in `float64(42)`, vergleicht danach aber `prop(rng, "Text")` (formatierte Anzeige, z. B. `"42,00 €"` oder `"42,0"`) mit `"42"` -> meldet bei Zahlenformaten fälschlich `unverifiable`.
   - `officeorder.go:123, 126` (`excelSetOrder` im Actor): übergibt `value` OHNE `typedValue` als String -> Zahlen werden in Excel als Text gespeichert und von `SUM` ignoriert (genau die Falle, vor der `excel.go:176-177` warnt!).
4. Deutsche Ausgabewörter im englischen Code-/JSON-Vertrag (Verstoß gegen `AGENTS.md` Sprachregel):
   - `report.go:125`: `{10015, "umschalten"}` mitten zwischen `"press"`, `"select"`, `"expand"` (landet auch im JSON `button.pattern`!).
   - `excel.go:92, 94`: `"keine Arbeitsmappe offen"`, `"kein aktives Blatt"`.
   - `word.go:50`: `"kein Dokument offen"`.
   - `formats.go:117`: `"%s %q auf %q"`.
   - `makro.go:514`: `"Zeitlimit nach 60s"`.
5. `syscall.NewCallback`-Pool-Erschöpfung in Langläufern:
   - `win32windows.go:34` (`topLevelTitlesOfProcess`), `excel.go:57` (`childWindowOfClass`) und `cmd_browser.go:519` (`focusRenderer`) rufen bei jedem Funktionsaufruf `syscall.NewCallback(func(...) ...)` auf. Unter Windows hat die Go-Runtime einen festen Callback-Pool (~1024/2000 Einträge; `observer.go:167-168` weist selbst darauf hin). In einem langlebigen `chen gui`- oder `chen act`-Prozess führt das nach einigen hundert Aufträgen zum Runtime-Panic `compileCallback: too many callback functions`.
6. Fehlende `Release()`-Aufrufe auf COM-Pattern-Zeigern:
   - `actions.go:56, 180` (`patternMethod`, `patternMethodArg`), `actions.go:685` (`modePatterns`), `report.go:62, 130` (`legacyState`, `patternName`), `type.go:33` (`valuePatternOf` wandelt `*ole.IUnknown` sofort in `uintptr` um, ohne `Release()`), `attrs.go:105` (`list` in `textRangeSelection`), `actor.go:165-179` (`auto`, `walker`, `root` beim Beenden von `actor.loop`).

Umbau:
- `--filter`: In `listWindows`, `printTree`/`dumpText` und in `events` (auch ohne `--sink`, in `root.go:93` außerhalb von `if sinkPath != ""` setzen und in `drain` anwenden) sauber auswerten - oder das globale Flag von Befehlen, die keinen Zeilenstrom filtern, auf `windows` und `events` begrenzen.
- `chen close`: `--in` als gleichwertige Zielangabe zu `[WINDOW]` auswerten (`if target == "" { target = actIn }`); `--yes` an `modeClose` übergeben (siehe auch F3/A2).
- `excelSet` in EINE gemeinsame Funktion für `excel.go` und `officeorder.go` ziehen: `typedValue(value)` beim Schreiben nutzen und beim Rücklesen `Value2` / `Formula` typgerecht vergleichen (Zahl gegen Zahl, Text gegen Text).
- `"umschalten"` -> `"toggle"` (`report.go:125`) und die 5 deutschen Fehlermeldungen englisch ziehen.
- Die 3 `syscall.NewCallback`-Stellen wie in `observer.go:177` einmalig auf Paketebene anlegen (Zustand über Thread-lokalen/Mutex-geschützten Kontext oder `lparam`-Zeiger übergeben).
- In `patternMethod`, `patternMethodArg`, `modePatterns`, `legacyState`, `patternName`, `valuePatternOf` (gibt `(*ole.IUnknown, error)` zurück, Aufrufer macht `defer p.Release()`) und `textRangeSelection` konsequent `defer p.Release()` ergänzen.

Erwartete Wirkung:
- Dokumentierte Beispiele funktionieren wirklich; keine schleichenden Abstürze oder Handle-Lecks in `chen gui` / `chen act`; korrekte Zahlentypen in Excel über Actor und CLI; konsistentes englisches JSON.

Aufwand:
- Mittel (ca. 120 Zeilen verteilt, mechanisch und risikoarm).

Prüfung:
- `chen windows --filter excel` zeigt nur passende Zeilen; `chen close --in <Testfenster>` findet das Fenster; `chen excel --set A1=42` auf einer als Währung formatierten Zelle liefert `confirmed`; 1.500 Aufrufe von `topLevelTitlesOfProcess` in einer Schleife laufen ohne Callback-Panic durch.


### Empfehlung A6: In-Window-Wirkungsprüfung für Hintergrund-Knöpfe ohne Fensterwechsel ergänzen

Beleg am Code und in Messnotizen [A-Code, B-Messnotiz]:
- Laut `docs/messmatrix-2026-11-12.md:21-22, 73-83` funktioniert `LegacyIAccessible.DoDefaultAction` auf normalen Knöpfen im Hintergrund technisch einwandfrei (der Zähler im Fenster sprang von `"0"` auf `"counted: 1"`), aber chen meldet `unverifiable` (Exitcode 4), weil `confirmAction` (`confirmation.go:156-248`) für `Invoke` nur `windowSet()` prüft.
- Bei `stageBackground` führt `unverifiable` in `actions.go:440-446` und `actor.go:316-327` sogar dazu, dass chen meint, die Hintergrundschicht habe nicht gewirkt, und nach `--yes` verlangt (oder MIT `--yes` das Fenster unnötig ein zweites Mal über `InvokePattern` anklickt und nach vorn zieht - Doppelklick-Bug!).
- Beachte diese Doppel-Ausführung in `actions.go:427-465` und `actor.go:298-333` [A-Code]: Hat der Nutzer `--yes` übergeben und drückt z. B. einen Zähler- oder "Übernehmen"-Knopf im Hintergrund, führt Rung 1 (`legacyAction`) den Klick BEREITS AUS (Zähler steht auf 1!), `confirmAction` sieht keine Änderung in `windowSet()`, sagt `unconfirmed`, und Rung 2 (`patternMethod(UIA_InvokePatternId)`) DRÜCKT DENSELBEN KNOPF EIN ZWEITES MAL (Zähler steht auf 2!) und zieht dabei das Fenster nach vorn!

Umbau:
- Vor `legacyAction` auf `Invoke`-Knöpfen einen schnellen, engen Zustandsschnappschuss des betroffenen Fensters/Dialogs nehmen (z. B. `snapshotTree(windowElem, walker, 4)` aus `diff.go:47`, begrenzt auf z. B. 150 Knoten / 80 ms Budget, oder Name/Value des geklickten Elements und seiner direkten Geschwister).
- Hat sich `windowSet()` nicht geändert und existiert `elem` noch, prüft `confirmAction` gegen diesen kompakten Fensterschnappschuss (`diffSnapshots` aus `diff.go:88` existiert bereits fix und fertig im Projekt!). Zeigt der Fensterschnappschuss eine Text-/Wert-/Zustandsänderung im Zielfenster, ist Rung 1 sofort `deliveredVerified` - OHNE `--yes`, OHNE Fokuswechsel und OHNE doppelten Klick auf Rung 2!

Erwartete Wirkung:
- Macht normale In-App-Knöpfe im Hintergrund erst voll nutzbar (`confirmed` statt `unverifiable`) und verhindert das gefährliche doppelte Auslösen desselben Knopfes bei `--yes`.

Aufwand:
- Mittel (ca. 75 Zeilen unter Wiederverwendung von `snapshotTree`/`diffSnapshots` aus `diff.go:47-125`).

Prüfung:
- WinForms-Zählerprobe aus `docs/messmatrix-2026-11-12.md`: `chen press "Count" --in "<Probe>"` im Hintergrund (ohne `--yes`) muss den Zähler genau um 1 erhöhen (nicht um 2!) und mit Exitcode 0 (`confirmed`, `raised: false`) enden.


## 4. Ziel 3: Mehr Fälle ohne Fokus (Nach-vorn-Holen nur mit Zustimmung des Nutzers)

### Empfehlung F1: Ungefragtes Durchfallen auf das hochziehende UIA-Pattern im Actor (`actor.go:297, 331`) sofort sperren

Beleg am Code [A-Code]:
- `actor.go:278-336`: Für Hintergrundaktionen (`stage == stageBackground`) ruft Zeile 281 `returned, err := legacyAction(elem, patternID)` auf.
- Gibt `legacyAction` einen Fehler zurück (`err != nil`, etwa weil ein modernes WinUI/XAML-, WPF- oder Chromium-Element kein `LegacyIAccessiblePattern` besitzt oder `DoDefaultAction` fehlschlägt), wird `if err == nil` in Zeile 297 komplett übersprungen.
- Ohne jede Prüfung von `r.Yes` läuft der Code direkt in Zeile 331: `raisedByPattern, err := focusGuard(func() error { _, e := patternMethod(elem, patternID, method); return e })`.
- Im CLI-Pfad (`actions.go:417-422`) steht an genau dieser Stelle `if !yes { return ..., fmt.Errorf("background layer failed ... pass --yes ...") }`. Im Actor (`chen act`, `chen gui`) fehlt diese Schranke komplett.

Umbau:
- Durch Zusammenführung mit `runRungs` (Empfehlung A4) bzw. explizite Sperre `if err != nil && !r.Yes { return answer{Status: "refused", Verdict: ..., Error: ...} }` in `actor.go:297` schließen.
- Ebenso in `makro.go:285-296` (`dialogPress`): den `{quiet: true}`-Fallthrough ohne `{yes: true}` auf `InvokePattern` entfernen.

Erwartete Wirkung:
- Garantiert, dass `chen act`, `chen gui` und `chen macro` ohne explizites `yes: true` niemals auf ein hochziehendes UIA-Pattern ausweichen.

Aufwand:
- Sehr klein als Sofortfix (12 Zeilen in `actor.go` und `makro.go`), dauerhaft erledigt durch A4.

Prüfung:
- Über `chen act` Auftrag `{"action":"press","element":"<XAML-Knopf ohne Legacy>","window":"<Hintergrundfenster>","yes":false}` senden: muss mit `Status: "refused"` antworten, und `foregroundWindow()` darf sich zu keinem Zeitpunkt bewegen.


### Empfehlung F2: Fokus-Wächter reparieren (kein Kampf gegen eigene Dialoge bei `inFront == true`, aber echte Fokus-Rückholung auf der Legacy-Schicht bei `!yes`)

Beleg am Code [A-Code]:
- Fehler 1 (Vordergrund-Sabotage, `actions.go:144-167` + `actions.go:118-119`): Ist das Zielfenster bereits im Vordergrund (`inFront == true`), wird `patternMethod` trotzdem durch `focusGuard` geschickt (`actions.go:464`, `actor.go:331`). Öffnet die Aktion im Vordergrundprogramm rechtmäßig einen neuen modalen Dialog (z. B. "Speichern unter"), wechselt `foregroundWindow()` vom Hauptfenster `before` auf das neue Dialogfenster. `focusGuard` wertet `foregroundWindow() != before` als unerlaubten Fokuswechsel und ruft `restoreFocus(before)` (`actions.go:161`)! Weil `before` durch seinen eigenen modalen Dialog gesperrt (`WS_DISABLED`) ist, scheitert `SetForegroundWindow(before)` 2 Sekunden lang (`actions.go:83`) und drückt in jeder Runde synthetisch die `ALT`-Taste (`procKeybdEvent.Call(0x12, ...)`, `actions.go:118-119`) in den neuen Dialog hinein (was Menüs aktiviert oder Popups schließt!).
- Fehler 2 (Fehlende Rückholung auf der Legacy-Schicht, `actions.go:398-399`, `actor.go:281-282`): Wenn ein Hintergrundfenster (`!inFront`) OHNE `--yes` über `legacyAction` angesprochen wird und der Provider trotzdem das Fenster hochzieht (in `docs/messmatrix-2026-11-12.md:27` real gemessen an Word `NetUIRibbonButton`: `LegacyIAccessible.DoDefaultAction` zog Word mit `raised: 1` nach vorn!), prüft der Code zwar `raisedByLegacy := fgBefore != foregroundWindow()`, ruft aber NICHT `restoreFocus(fgBefore)` auf! Das fremde Fenster bleibt ungefragt im Vordergrund stehen.
- Fehler 3 (`policy.go:146-155`): `backgroundRelease(UIA_TogglePatternId)` erlaubt `TogglePattern.Toggle()` im Actor ohne `--yes` auf Basis einer einzigen WinForms-Messung, obwohl andere Provider (`NetUI`, Win32/WPF) bei `Toggle` den Vordergrund anfordern können.

Umbau:
1. Wenn `inFront == true` war, NIEMALS `focusGuard` / `restoreFocus` aufrufen (der Nutzer ist bereits in diesem Programm; ein neu aufgehender Dialog desselben Prozesses soll den Fokus behalten!).
2. Selbst bei `!inFront`: Prüfen, ob das neue Vordergrundfenster zum vorherigen Vordergrundprozess gehört; nur wenn der Fokus zum HINTERGRUND-Zielprozess (`windowPID`) abgewandert ist, gilt es als Fokusverlust durch die Aktion.
3. Zieht `legacyAction` bei `!inFront` wider Erwarten das Hintergrundfenster hoch (`foregroundWindow() != fgBefore`), sofort `restoreFocus(fgBefore)` rufen (und diesen Provider/Elementtyp im Ergebnis klar als `raised: true` melden).
4. In `restoreFocus` (`actions.go:118-119`): Den `ALT`-Tastendruck (`keybd_event(0x12)`) nur als allerletztes Mittel oder mit `VK_CONTROL` / `LockSetForegroundWindow`-freiem `AttachThreadInput` sparsam einsetzen, niemals blind in einer Schleife über 2 Sekunden, wenn `IsWindowEnabled(target) == 0` ist (`IsWindowEnabled`-Check vorab!).
5. `backgroundRelease(UIA_TogglePatternId)` (`policy.go:148`) auf `false` setzen, bis statt des generischen `TogglePattern` ein echter Hintergrundweg (Legacy oder `BM_SETCHECK`, siehe F5) greift; UIA-`TogglePattern` im Hintergrund braucht genau wie `InvokePattern` `--yes`.

Erwartete Wirkung:
- Keine zerstörerischen `ALT`-Tastenschläge und keine 2-Sekunden-Hänger mehr beim Öffnen von Dialogen im aktiven Fenster; sofortige Fokus-Rettung, falls ein Legacy-Provider wie Word im Hintergrund doch hochzieht.

Aufwand:
- Klein bis mittel (ca. 55 Zeilen in `actions.go`, `actor.go`, `policy.go`).

Prüfung:
- Laufprobe 1: Im aktiven Fenster einen Knopf drücken, der einen modalen Dialog öffnet -> Fokus bleibt auf dem neuen Dialog, Laufzeit ohne 2-s-Verzögerung, keine Warnung `restoring it failed`.
- Laufprobe 2: Word im Hintergrund, Terminal vorn -> `chen press` auf einem `NetUI`-Element ohne `--yes` -> falls Word zuckt, holt `restoreFocus` den Fokus zum Terminal zurück.


### Empfehlung F3: Aktiven Mappe-Wechsel (`wb.Activate()`) aus lesenden Excel-Befehlen entfernen (`excel.go:389`)

Beleg am Code [A-Code]:
- `excel.go:388-393` (`activateWorkbook`): Ruft `oleutil.CallMethod(wb, "Activate")` auf der gefundenen Arbeitsmappe auf.
- `excel.go:606-628` (`modeExcel`, der rein lesende Befehl `chen excel --workbook NAME`): Ruft `activateWorkbook(app, workbookChoice)` sogar ZWEIMAL auf (Zeile 610 für `--sheets`/`--names` und Zeile 624 vor `ActiveSheet`)! Ebenso ruft `makro.go:75` (`excelCells` im Lese-Makro!) `activateWorkbook` auf!
- In Excel schaltet `Workbook.Activate` das aktive Dokumentfenster innerhalb der laufenden Excel-Instanz um - arbeitet Martin gerade in Mappe A und ein Agent liest im Hintergrund mit `chen excel --workbook MappeB --range A1:C5`, landet Martins Tastaturfokus mitten im Tippen plötzlich in Mappe B!
- Dabei ist `Activate` technisch komplett überflüssig: In `excel.go:384` hält die Schleife bereits `wb` (`*ole.IDispatch` von `Workbooks.Item(i)`). `sub(wb, "Worksheets")`, `sub(wb, "Names")` und `sub(wb, "ActiveSheet")` (oder `Worksheets.Item(1)`) funktionieren direkt auf `wb` ohne jedes `Activate`! Auch beim Schreiben (`modeExcelSet` in `excel.go:137` und `excelSetOrder` in `officeorder.go:108`) kann direkt auf `wb` -> `ActiveSheet`/`Worksheets.Item(...)` -> `Range` geschrieben werden, ohne die aktive Mappe umzuschalten!

Umbau:
- `activateWorkbook` durch `findWorkbook(app *ole.IDispatch, part string) (*ole.IDispatch, string, error)` ersetzen, das nur das `wb`-Dispatch-Objekt (ohne `Activate`-Aufruf!) zurückgibt; bei `part == ""` `sub(app, "ActiveWorkbook")` verwenden. Alle Lese- und Schreibzugriffe (`readSheetList(wb)`, `readNameList(wb)`, `sub(wb, "ActiveSheet")`) arbeiten auf `wb` statt auf `app`.

Erwartete Wirkung:
- `chen excel --workbook X` (Lesen wie `--set` und Makro `excelCells`) arbeitet zu 100 % berührungsfrei im Hintergrund, ohne jemals die aktive Arbeitsmappe des Nutzers zu verstellen.

Aufwand:
- Klein (ca. 45 Zeilen in `excel.go`, `officeorder.go`, `makro.go`).

Prüfung:
- Zwei Arbeitsmappen `A.xlsx` und `B.xlsx` in Excel öffnen, Cursor in `A.xlsx` lassen, `chen excel --workbook B --range A1:B5` und `chen excel --workbook B --set A1=99` ausführen: `ActiveWorkbook.Name` in Excel muss unverändert `A.xlsx` bleiben.


### Empfehlung F4: `chen type` im Hintergrund fokusfrei machen und Schreibfreigabe (`--yes`) von Fokusfreigabe (`--allow-raise`) trennen

Beleg am Code und in Messnotizen [A-Code, B-Messnotiz]:
- Laut `docs/messmatrix-2026-11-12.md:31-37` bleibt `ValuePattern.SetValue` in Win11-Notepad im Hintergrund (`raised: 0`), zieht aber Excel (`DataItem`) sofort nach vorn (`raised: 1`).
- In `type.go:243-275` (`typeChecked`) verlangt `permissionType` immer `--yes` (`policy.go:124`), ruft dann aber `valueSet(pattern, text)` (`type.go:258`) komplett OHNE Fokusprüfung und OHNE Hintergrund-Vorstufe auf!
- Dadurch hat der Nutzer heute keine Möglichkeit, Text sicher im Hintergrund einzutragen, ohne Fokusverlust zu riskieren: Er MUSS `--yes` übergeben, damit `type` überhaupt startet, und wenn der Ziel-Provider in `ValuePattern.SetValue` intern `SetFocus` aufruft, reißt das Fenster den Fokus an sich, ohne dass chen warnt oder den Fokus zurückholt.

Umbau:
1. Schreibfreigabe und Nach-vorn-Holen sauber trennen:
   - Bei Hintergrundfenstern (`!inFront`) versucht `typeChecked` (mit `--yes` für den Inhalt) zuerst nicht-hochziehende Wege:
     a) `ILegacyIAccessiblePattern::SetValue` (Vtable-Slot nach `DoDefaultAction`, in `actions.go:177` bereits als `SetValue` dokumentiert),
     b) falls das Element ein klassisches Win32-`Edit` mit eigenem `NativeWindowHandle` ist: `SendMessageW(hwnd, WM_SETTEXT, 0, utf16Ptr)` + `EN_CHANGE` ans Elternfenster,
     c) `ValuePattern.SetValue` unter Fokuswächter (außer bei bekannten Hochziehern wie Excel `DataItem` -> dort klare Meldung: `"refused in background: Excel ValuePattern raises the window; use 'chen excel --set' or pass --allow-raise"`).
   - Zieht ein Provider wider Erwarten doch den Fokus und wurde `--allow-raise` (bzw. ein expliziter Fokus-Schalter) NICHT gesetzt, stellt `restoreFocus` den Fokus sofort wieder her und meldet `raised: true` im Ergebnis.

Erwartete Wirkung:
- Macht Formular- und Dateinamenfelder in Hintergrund-Dialogen beschreibbar, ohne dass ein Provider ungefragt das Fenster nach vorn zieht.

Aufwand:
- Mittel (ca. 80 Zeilen in `type.go`, `policy.go`, `cmd_type.go`).

Prüfung:
- Laufprobe 1: `chen type "Dateiname:" "probe.txt" --in "Speichern unter" --yes` bei Hintergrund-Dialog -> Text steht im Feld, `foregroundWindow()` blieb unverändert beim Terminal.
- Laufprobe 2: `chen type` auf Excel-Zelle im Hintergrund ohne `--allow-raise` -> wird mit Hinweis auf `chen excel --set` verweigert statt Excel hochzuziehen.


### Empfehlung F5: Zusätzliche echte Hintergrund-Stufen (`Win32 SendMessage` und direkte Muster ohne `TAKEFOCUS`) vor dem hochziehenden Fallback einziehen

Beleg am Code [A-Code]:
- Heute kennt `rungs.go:23-81` vor dem hochziehenden UIA-Pattern nur EINE einzige Hintergrund-Stufe: `LegacyIAccessible` (`DoDefaultAction` bzw. `Select(2)`).
- Das lässt drei häufige Fälle unnötig scheitern oder nach `--yes` (und damit Fokuswechsel!) rufen:
  1. Klassische Win32-/WinForms-/Dialog-Steuerelemente (`Button`, `CheckBox`, `RadioButton`, `ComboBox`), bei denen `LegacyIAccessible.DoDefaultAction` entweder blockiert, fehlt oder (wie bei manchen Checkboxen) nichts tut, obwohl das Control ein eigenes `NativeWindowHandle != 0` hat (`enterkey.go:54, 69` nutzt `BM_CLICK = 0x00F5` bereits erfolgreich für `chen enter`, aber `actions.go` nutzt diesen Weg nicht als Hintergrund-Stufe!).
  2. `expand` / `collapse`: `actions.go:228` schickt für `expand` und `collapse` auf Stufe 1 pauschal `LegacyIAccessible.DoDefaultAction`! Bei einer aufgeklappten `ComboBox` tut `DoDefaultAction` bei `collapse` oft das Falsche (klappt auf statt zu oder toggelt blind), während `ExpandCollapsePattern.Expand()` / `Collapse()` auf vielen Controls ohne Fokuswechsel genau die gewünschte Richtung ausführt.
  3. `chen close`: `WindowPattern.Close` zieht laut Messung (`policy.go:150-151`) nie den Fokus; falls ein Fenster kein `WindowPattern` anbietet, schließt `PostMessageW(hwnd, WM_CLOSE, 0, 0)` es ebenfalls komplett ohne Fokuswechsel im Hintergrund (`actions.go:558-563` bricht heute stattdessen mit `"offers no WindowPattern"` ab!).

Umbau:
- Hintergrund-Leiter in `actions.go` / `rungs.go` gezielt nach Aktionstyp staffeln (alle OHNE Fokuswechsel, bevor jemals `--yes` für einen hochziehenden Aufruf verlangt wird):
  - Für `press` auf `Button`/`CheckBox`/`RadioButton`: Rung 1 `LegacyIAccessible.DoDefaultAction` -> falls `NativeWindowHandle != 0` und unbestätigt/Fehler bei Legacy-Nichtverfügbarkeit (NICHT nach bereits ausgeführtem Klick!): `PostMessageW(hwnd, BM_CLICK, 0, 0)` mit Modal-Schutz -> erst Rung 3 `InvokePattern` (nur mit `--yes`).
  - Für `expand` / `collapse`: prüfen, ob `ExpandCollapsePattern` ohne Fokuswechsel läuft (unter Fokus-Rückholung bei Abweichung), statt blind `DoDefaultAction` für beide Richtungen zu rufen.
  - Für `close`: wenn `WindowPattern` fehlt, `PostMessageW(hwnd, WM_CLOSE, 0, 0)` senden (ebenfalls fokusfrei; öffnet das Programm daraufhin einen ungespeicherten Speicherdialog im Hintergrund, fängt `confirmAction` / `dialogs` ihn sauber ein).

Erwartete Wirkung:
- Deutlich mehr Dialoge, Aufklapplisten und Fenster lassen sich komplett im Hintergrund ohne `--yes` und ohne Fokuswechsel bedienen.

Aufwand:
- Mittel (ca. 90 Zeilen in `actions.go` und `rungs.go`).

Prüfung:
- Laufprobe auf `ComboBox` (`expand` gefolgt von `collapse` im Hintergrund: `ExpandCollapseState` wechselt gezielt auf Expanded und zurück auf Collapsed ohne Fokuswechsel) sowie `close` auf einem Fenster ohne `WindowPattern` per `WM_CLOSE`.


## 5. Ausführungsreihenfolge für den Executor (Schrittplan mit Abnahmekriterium)

Jeder Schritt kompiliert unter `GOOS=windows GOARCH=386 go build -o chen32.exe .` eigenständig.

Schritt 1 (Sofort-Sicherheits- und Genauigkeitsfixes, klein, keine Architekturabhängigkeit):
- Dateien: `cmd_read.go:234-319`, `policy.go:146-199`, `actor.go:278-336, 358-369`, `report.go:125`, `win32windows.go:34`, `excel.go:57`, `cmd_browser.go:519`.
- Tun:
  1. `printTree` (`cmd_read.go`): Tiefenschnitt lokal halten statt `run.complete` als globales Abbruchsignal für Geschwisterzweige zu missbrauchen; `defer` für `children`-Release setzen (Empfehlung A1).
  2. `permission` (`policy.go:172-178`): Hintergrundaktionen ohne `--in`/`--pick` verweigern (Empfehlung A3).
  3. `actor.execute` (`actor.go:297, 331`): `!r.Yes`-Sperre bei `legacyAction`-Fehler ergänzen; `backgroundRelease(UIA_TogglePatternId)` auf `false` setzen; leeren Fensternamen in `actor.doClose` (`actor.go:362`) abweisen (Empfehlungen F1, F2, A2).
  4. `syscall.NewCallback` in `win32windows.go`, `excel.go`, `cmd_browser.go` einmalig auf Paketebene anlegen; `"umschalten"` -> `"toggle"` und fehlende `defer p.Release()` auf Pattern-Zeigern ergänzen (Empfehlung A5).
- Abnahmekriterium: `GOOS=windows GOARCH=386 go build -o chen32.exe .` baut fehlerfrei; kein `syscall.NewCallback` steht mehr innerhalb einer Funktion außer den einmaligen Event-Handler-Konstruktoren; `chen read --depth 4` auf einem mehrteiligen Fenster zeigt alle Hauptzweige.

Schritt 2 (Größte Latenz-Bremsen im Aktionspfad lösen - G1, G2, G3, F2):
- Dateien: `policy.go:203-266`, `actions.go:79-168, 200-208, 355-490, 576`, `scope.go:56-85`, `confirmation.go:156-248`, `actor.go:260-342, 383`.
- Tun:
  1. `sameAsForeground` auf Win32 (`foregroundWindow`, `windowPID`, `windowText`) umstellen; `inDialog` beim Element-Fund in `finding` mitgeben; `targetInDialog` löschen (G1).
  2. `elemVanishedOrDisabled(elem)` direkt in die 80-ms-Schleife von `confirmAction` einbauen; Vollbaumlauf `elementGone` über `root` ablösen (G2).
  3. `focusGuard` bei `inFront == true` überspringen; 400-ms-Schleife im Gutfall auf Sofortcheck + 40-ms-Nachblick kürzen; bei `legacyAction` im Hintergrund (`!inFront`) im Fall `fgBefore != foregroundWindow()` `restoreFocus(fgBefore)` ergänzen; in `restoreFocus` `IsWindowEnabled(target)` prüfen (G3, F2).
- Abnahmekriterium: `chen press` auf eingebettetem Dialog kehrt in <300 ms statt >1.600 ms zurück; `collectDialogs` wird von `press`/`check`/`act` nullmal aufgerufen; Öffnen eines modalen Dialogs im Vordergrundfenster löst kein `restoreFocus` aus.

Schritt 3 (Eindeutige Fensterauflösung & Excel/Word ohne UIA und ohne `Activate` - A2, G5, F3):
- Dateien: `cmd_windows.go`, `actions.go`, `actor.go`, `events.go`, `shot.go`, `keytype.go`, `cmd_focus.go`, `notifications.go`, `excel.go`, `officeorder.go`, `word.go`, `cmd_excel.go`, `cmd_word.go`, `cmd_actor.go`, `root.go`, `main.go`.
- Tun:
  1. Zentrale `resolveTargetWindow` mit Mehrdeutigkeitsprüfung (Exitcode 3 mit Kandidatenliste) einführen; `chen close --in` verdrahten; `--filter` in `windows` und `events` reparieren (A2, A5).
  2. `processName` in `scanWindows` nach PID cachen / lazy laden; `modeNotifications` auf einen Durchlauf kürzen (G5).
  3. `excel` und `word` auf Win32-Fenstersuche + `"noUIA": "true"` umstellen; `cmd_actor.go` mit `"noUIA": "true"` versehen und eigenen `CacheRequest` im Actor-Thread anlegen (G5).
  4. `activateWorkbook` (`wb.Activate()`) durch direktes Arbeiten auf dem `wb`-Dispatch-Objekt ersetzen; `typedValue` und typsicheres Rücklesen zwischen `excel.go` und `officeorder.go` vereinheitlichen (F3, A5).
- Abnahmekriterium: `chen excel --workbook B` verstellt `ActiveWorkbook` in Excel nicht mehr; `chen excel --sheets` hängt nicht mehr, wenn ein fremdes Fenster modal blockiert; zwei gleiche Fenster liefern bei Teilstring-Angabe Exitcode 3.

Schritt 4 (COM-Cache und `*BuildCache`-Navigation für alle Baumläufe - G4):
- Dateien: `uia_shim.go`, `root.go`, `main.go`, `walker.go`, `cmd_read.go`, `uia_text.go`, `uia_availability.go`, `notifications.go`, `report.go`, `diff.go`, `cmd_latency.go`.
- Tun:
  1. `GetFirstChildElementBuildCache` und `GetNextSiblingElementBuildCache` in `uia_shim.go` verdrahten; `IsTextPatternAvailable` (30040), `NativeWindowHandle` (30020) und `BoundingRectangle` (30001) in den `CacheRequest` aufnehmen.
  2. Alle Baumläufe auf 1 COM-Roundtrip pro Knoten umstellen; `dumpText` und `dumpCompact` prüfen `CachedIsTextPatternAvailable` vor `textOfElement`.
- Abnahmekriterium: `chen latency "<Fenster>" --runs 5 --json` zeigt deutlich reduzierten `walk_ms`-Median bei identischer Knotenzahl `nodes`; `chen read --text` gibt keine `[no TextPattern ...]`-Zeilen für gewöhnliche Nicht-Text-Steuerelemente mehr aus.

Schritt 5 (Vereinheitlichte Aktions-Engine, In-Window-Bestätigung und erweiterte Hintergrundwege - A4, A6, F4, F5, G6):
- Dateien: `actions.go`, `rungs.go`, `actor.go`, `makro.go`, `browserorder.go`, `type.go`, `cmd_type.go`, `diff.go`.
- Tun:
  1. `handleAction`, `actor.execute` und `dialogPress` auf eine gemeinsame Kernfunktion zusammenführen (A4).
  2. Kompakten Vorher-/Nachher-Fensterschnappschuss (`snapshotTree`/`diffSnapshots`) für `Invoke` ohne Fensterwechsel einhängen, damit In-App-Hintergrundklicks `confirmed` liefern und bei `--yes` nicht doppelt klicken (A6).
  3. `typeChecked` im Hintergrund mit `LegacyIAccessible.SetValue` / `WM_SETTEXT` + Fokuswächter ausstatten und UIA-`type` sowie Leseaufträge in `chen act` freischalten (`isBrowserOrder` sauber abgrenzen) (F4, G6).
  4. `BM_CLICK` (für klassische Controls ohne Legacy-Wirkung), gerichtetes `ExpandCollapsePattern` und `WM_CLOSE` als fokusfreie Stufen ergänzen (F5).
- Abnahmekriterium: WinForms-Zählerprobe im Hintergrund liefert ohne `--yes` `confirmed` bei Zählerstand +1; `act({action:"type", ...})` auf einem Hintergrund-Dialog beschreibt das Feld ohne Fokuswechsel; `dialogPress` im Makro beachtet `permission` und den 1.500-ms-Modal-Timeout.


## 6. Trennung: Was am Code bewiesen ist vs. was nur ein Lauf unter Windows zeigen kann

Am Code eindeutig bewiesen (ohne Windows-Lauf sicher):
- Die 400-ms-Warteschleife in `focusGuard` bei unverändertem Vordergrund (`actions.go:151-158`) und die 1.200-ms-Warteschleife in `confirmAction` vor `elementGone` (`confirmation.go:30, 163-247`, `actions.go:430, 484`).
- Der bedingungslose Aufruf von `targetInDialog` -> `collectDialogs(..., pid=0)` -> Desktop-weiter `embeddedDialog`-Scan vor jeder Aktion, inklusive Verwerfen des Ergebnisses in `permission` (`actions.go:359`, `actor.go:262`, `policy.go:166-212`, `report.go:591-608`).
- Die 2 bis 5 einzelnen Cross-Process-COM-Aufrufe pro Knoten in allen Baumläufen und in `dumpText` (`walker.go:85-123`, `main.go:68`, `uia_text.go:146-160`, `uia_availability.go:40-46`).
- Der globale Baum-Abbruch nach dem ersten tiefen Ast in `printTree` (`cmd_read.go:237-258`) samt `children`-Referenzleck (`cmd_read.go:279-288`).
- Das ungefragte Durchfallen auf `patternMethod` trotz `yes: false` bei `legacyAction`-Fehler in `actor.go:281, 297, 331` und bei `{quiet: true}` in `makro.go:285-296`.
- Das Auslösen von `restoreFocus` (inklusive 2-s-Schleife und `ALT`-Tasten `keybd_event(0x12)`) beim Öffnen eines Kind-Dialogs aus einem bereits fokussierten Fenster (`actions.go:118-119, 144-166`).
- Die Policy-Lücke bei Hintergrund-Klicks ohne `--in` (`policy.go:172-178`), die Doppel-Ausführung auf Rung 1 + Rung 2 bei unbestätigtem In-App-Klick mit `--yes` (`actions.go:427-465`), der Leerstring-Treffer in `actor.doClose` (`actor.go:362`), der aktive Mappe-Wechsel `wb.Activate()` beim Lesen in `excel.go:389, 610, 624`, die Namenskollision `isBrowserOrder("type")` (`actor.go:222`, `browserorder.go:32`), die stumm ignorierten Flags (`--filter` in `root.go:94, 109`, `close --in` in `cmd_actions.go:123`), die fehlenden `Release()`-Aufrufe und die `syscall.NewCallback`-Allokationen pro Aufruf (`win32windows.go:34`, `excel.go:57`, `cmd_browser.go:519`).

Nur durch einen echten Lauf unter Windows beweisbar [Win-Probe]:
- Die exakte Millisekunden-Ersparnis von `GetFirstChildElementBuildCache` / `GetNextSiblingElementBuildCache` pro Anwendungstyp (Win32 vs. WinForms vs. WPF vs. Word `NetUI` vs. Chromium `RootWebArea`) und die korrekte Vtable-Slot-Reihenfolge in der verwendeten Version von `github.com/hnakamur/w32uiautomation` (gegen `wa.IUIAutomationTreeWalkerVtbl` beim Bau und per `chen latency` auf Windows zu verifizieren).
- Welche konkreten Steuerelemente in Word, Excel, Win11-XAML (`ContentDialog`/`Popup`) und Chromium `ILegacyIAccessiblePattern::SetValue` bzw. `SendMessageW(BM_CLICK / WM_SETTEXT)` im Hintergrund tatsächlich annehmen, ohne den Fokus zu bewegen oder intern `SetForegroundWindow` zu rufen.
- Ob `ExpandCollapsePattern.Expand()` / `Collapse()` auf Office-`NetUI`-Dropdowns und Win32-`ComboBox`-Controls durchgehend `raised == false` bleibt oder bei einzelnen Providern `restoreFocus` auslöst.
- Ob auf einzelnen Providern ein bereits geschlossenes Dialog-Element bei `cachedNode(elem)` sofort `UIA_E_ELEMENTNOTAVAILABLE` liefert oder kurzzeitig gecachte Werte ohne Fehler zurückgibt (weshalb die Gegenprobe am echten Win11-Notepad- und Office-SDM-Dialog Pflicht ist).
- Ob das Lesen über `wb` (`Workbooks.Item(i)`) ohne `wb.Activate()` in allen Excel-Ansichten (insbesondere bei geschützter Ansicht `EXCEL7` oder mehreren Fenstern derselben Mappe) identische Blatt- und Bereichsdaten liefert wie `app.ActiveSheet`.


## 7. Nicht gelesene (oder nur teilweise gelesene) Dateien und warum sie relevant sein könnten

Alle heißen Pfade (50 von 65 Go-Dateien vollständig, 4 teilweise, plus zentrale Plan- und Messdokumente) wurden im Wortlaut gelesen. Nicht oder nicht vollständig geöffnet wurden ausschließlich folgende Dateien innerhalb des Verzeichnisses:

Nicht geöffnete Go-Dateien (10 Dateien):
- `cdp.go` (333 Zeilen): WebSocket- und JSON-RPC-Client zum lokalen Chrome-DevTools-Port. Für UIA-Latenz und Fokus fremder Windows-Programme nachrangig; könnte eigene Timeouts oder Polling-Schleifen beim Verbindungsaufbau (`cdpAttach`) enthalten (teilweise bereits in `plans/remoting-empfehlungen-2026-11-16.md` behandelt).
- `gui_build.go` (626 Zeilen), `gui_menus.go` (291 Zeilen), `gui_tick.go` (195 Zeilen), `gui_events.go` (105 Zeilen), `gui_access.go` (92 Zeilen): Aufbau und Event-Routing der eigenen `walk`-Oberfläche für `chen gui`. Die Brücke zum Actor (`cmd_gui.go` und `gui_script.go`) wurde vollständig gelesen; in `gui_tick.go` oder `gui_access.go` könnten aber noch Timer-Intervalle oder COM-Aufrufe für eigene MSAA-Namen stecken (eine Suche nach `NewCallback` über das gesamte Repo bestätigte bereits, dass dort keine dynamischen Callbacks alloziert werden).
- `record.go` (505 Zeilen), `recordelement.go` (110 Zeilen), `macrogen.go` (169 Zeilen): Aufzeichnung eigener Maus-/Tastenaktionen (`chen record`) und Codegenerierung (`chen macro-from-log`). Nicht im Pfad normaler Steuerbefehle; `recordelement.go` löst nach Ende der Aufnahme Koordinaten über UIA auf und könnte von denselben Cache-Verbesserungen (G4) profitieren.
- `shotdiff.go` (298 Zeilen): Reiner Bildvergleich auf bereits geladenen Go-`image.Image`-Objekten ohne UIA- oder Fokusbezug.

Teilweise gelesene Go-Dateien (4 Dateien):
- `events.go` (Zeilen 1-200 und 350-739 gelesen; Zeilen 201-349 enthalten die zu `focusHandler` analogen COM-Vtables für `propHandler` und `structHandler`).
- `cmd_browser.go` (Zeilen 1-220 und 330-559 gelesen; dort fiel bereits das starre `time.Sleep(2 * time.Second)` beim Browserstart in Zeile 168 und das `syscall.NewCallback` in Zeile 519 auf; Zeilen 221-329 und 560-707 enthalten Toolbar-Verdrahtung, `captionHeight` und Exe-Suche).
- `attrs.go` (Zeilen 1-200 von 372 gelesen) und `formats.go` (Zeilen 1-150 von 447 gelesen) sowie `shot.go` (Zeilen 1-200 von 350 gelesen): Nischenbefehle für Absatzformat-Messung und `PrintWindow`-Prüfbilder; `PrintWindow(PW_RENDERFULLCONTENT)` in `shot.go:134` arbeitet bereits fokusfrei im Hintergrund.

Nicht gelesene Dokumentations- und Skriptdateien:
- Ältere Tagesjournale unter `docs/journal/` (außer `2026-11-15-phase8-handoff.md`), ältere Recherche-Notizen unter `docs/` (gelesen wurden `AGENTS.md`, `README.md` bis Zeile 200, `plans/remoting-empfehlungen-2026-11-16.md`, `docs/messmatrix-2026-11-12.md`, `docs/plan-hintergrund-steuerung-2026-11-12.md`, `docs/handoff-2026-11-15.md`, `docs/edge-messung-2026-11-15.md`), PowerShell-Proben unter `scripts/windows-probes/`, Beispielskripte unter `examples/` sowie `graphify-out/` (alle Architektur- und Abhängigkeitsfragen wurden direkt am primären Go-Quelltext geprüft).
