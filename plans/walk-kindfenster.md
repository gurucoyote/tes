# Was walk beim Einbetten eines fremden Kindfensters in CustomWidget tut

Belegstufe: [A-Code] direkt geprüft am Quelltext von:
- github.com/lxn/walk@v0.0.0-20210112085537-c389da54e794 (Kurzform: datei.go:Zeile)
- github.com/lxn/win@v0.0.0-20210218163916-a377121e959e (Kurzform: win/datei.go:Zeile)
Auftragsgemäß nicht gelesen: chens Go-Dateien, andere Pläne sowie golang.org/x/sys (von walk nur in icon.go:15 importiert) [A-Code].

## 1. HWND-Erzeugung, Verwaltung, Recreate und Stilbits

- MustRegisterWindowClass registriert customWidgetWindowClass mit defaultWndProcPtr, Klassenpinsel COLOR_BTNFACE+1 und Klassenstil 0 (customwidget.go:15-21, window.go:466-515) [A-Code].
- NewCustomWidget und NewCustomWidgetPixels rufen InitWidget mit win.WS_VISIBLE|uint32(style) und exStyle 0; deklarativ übergibt Create uint(cw.Style) (customwidget.go:47-79, declarative/customwidget.go:68-75) [A-Code].
- InitWidget verodert WS_CHILD (widget.go:110); initWindowWithCfg verodert WS_CLIPSIBLINGS bei CreateWindowEx mit CW_USEDEFAULT und vergibt eine Kind-ID über NextChildID (window.go:577-616) [A-Code].
- WS_CLIPCHILDREN und WS_TABSTOP setzt walk bei CustomWidget nicht selbst, sondern nur wenn style sie mitbringt (customwidget.go:69-74, widget.go:110, window.go:608) [A-Code].
- Auch MainWindow, Dialog und Composite setzen ab Werk kein WS_CLIPCHILDREN; in ganz walk nutzt allein WebView win.WS_CLIPCHILDREN (mainwindow.go:51-52, dialog.go:71-72, composite.go:34-35, webview.go:107, win/user32.go:632) [A-Code].
- walk speichert das Handle in wb.hWnd und hwnd2WindowBase, bindet es per GetCurrentThreadId an die WindowGroup (mit runtime.LockOSThread beim Erststart) und hängt es per TTF_SUBCLASS an den Thread-ToolTip (window.go:550, window.go:631-648, widget.go:133-139, tooltip.go:167-185) [A-Code].
- Recreate: Nicht im Code gefunden, geprüft in allen 196 Go-Dateien von walk (alle CreateWindowEx-Stellen geprüft; einzig NumberEdit erzeugt intern sein Teilfenster hWndUpDown neu in numberedit.go:368-389) [A-Code].
- WidgetBase.SetParent schaltet WS_CHILD gegen WS_POPUP um und ruft win.SetParent sowie SetWindowPos mit HWND_BOTTOM und SWP_FRAMECHANGED (widget.go:299-351) [A-Code].
- Dispose ruft win.DestroyWindow(hWnd), wodurch Win32 jedes zu diesem Zeitpunkt noch eingehängte Kindfenster mitzerstört (widget.go:156-170, window.go:884-892, window.go:2494-2507) [A-Code].

## 2. Layout, Bewegung und Skalierung

- CustomWidget bettet WidgetBase (nicht ContainerBase) ein und liefert in CreateLayoutItem ein greedyLayoutItem mit allen sechs Shrinkable/Growable/Greedy-Flags, IdealSize 100x100 und MinSize 50x50 bei 96 DPI (customwidget.go:34-40, customwidget.go:237-239, layout.go:713-731) [A-Code].
- Bei Form-Größenänderung, Sichtbarkeitswechsel, DPI-Wechsel oder RequestLayout berechnet layoutTree die Zielmaße in Hintergrund-Goroutinen (form.go:681-706, form.go:790-855, window.go:1876-1922, layout.go:102-286) [A-Code].
- Während einer Zieh-Schleife (inSizingLoop) wendet walk das Layout synchron in WM_WINDOWPOSCHANGED an, sonst asynchron über PostMessage(syncMsgId) und RunSynchronized (form.go:813-823, layout.go:136-140, window.go:2090-2094, windowgroup.go:218-233) [A-Code].
- applyLayoutResults bewegt CustomWidget per BeginDeferWindowPos, DeferWindowPos (SWP_NOACTIVATE|SWP_NOOWNERZORDER|SWP_NOZORDER) und EndDeferWindowPos; SetBounds* und SetSize* rufen win.MoveWindow(..., true) (layout.go:302-385, window.go:1408-1445, window.go:1678-1795) [A-Code].
- Das fremde Kindfenster rührt walk nie an, da Layout und walkDescendants nur Container.Children() ablaufen und HWNDs mit windowFromHandle(hwnd) == nil überspringen (layout.go:24-32, layout.go:84-96, layout.go:318-321, util.go:318-349, window.go:2123-2129) [A-Code].
- Folge 1 für chens Positionierung: WindowBase.WndProc gibt bei WM_WINDOWPOSCHANGED mangels NeedsWmSize() vor DefWindowProc 0 zurück, unterdrückt also WM_SIZE und WM_MOVE auf CustomWidget und feuert stattdessen SizeChanged() und BoundsChanged() (window.go:2466-2490) [A-Code].
- Folge 2 für chens Positionierung: Wegen des asynchronen Layout-Laufs außerhalb von inSizingLoop liefert ClientBoundsPixels() direkt nach Show() oder RequestLayout() noch die alte Größe, bis applyLayoutResults gelaufen ist (window.go:1839-1841, layout.go:139) [A-Code].

## 3. Abgefangene Nachrichten und Risiken für ein fremdes Kind

- defaultWndProc schlägt windowFromHandle(hwnd) in hwnd2WindowBase nach; Nachrichten direkt an das fremde Kind-HWND laufen in dessen eigener Fensterprozedur im Fremdprozess (window.go:2123-2162) [A-Code].
- CustomWidget.WndProc behandelt nur WM_PAINT, WM_ERASEBKGND, WM_PRINTCLIENT (sendet WM_PAINT) und WM_WINDOWPOSCHANGED (ruft cw.Invalidate() bei invalidatesOnResize) (customwidget.go:113-183) [A-Code].
- Sind paint und paintPixels beide nil, ruft WM_PAINT jedes Mal newError("paint(Pixels) func is nil"), was debug.Stack() allokiert, bei SetLogErrors(true) loggt und bei SetPanicOnError(true) panikt, bevor DefWindowProc validiert (customwidget.go:116-119, error.go:58-86, walk.go:17-31, window.go:2515) [A-Code].
- WM_SIZE wird auf CustomWidget.hWnd durch return 0 in WM_WINDOWPOSCHANGED unterdrückt (window.go:2487-2489) [A-Code].
- WM_SETFOCUS und WM_KILLFOCUS auf CustomWidget.hWnd invalidieren bei GraphicsEffects den Elternrahmen, feuern FocusedChanged() und laufen weiter zu DefWindowProc (window.go:2387-2410, window.go:2515) [A-Code].
- WM_LBUTTONDOWN und WM_LBUTTONUP auf CustomWidget.hWnd rufen SetCapture und ReleaseCapture; Klicks ins sichtbare Kindfenster gehen jedoch direkt ans Kind-HWND (window.go:2363-2380) [A-Code].
- WM_MOUSEACTIVATE, WM_NCHITTEST/HitTest, WM_PARENTNOTIFY: Für CustomWidget, WindowBase, ContainerBase und FormBase nicht im Code gefunden, geprüft in customwidget.go, widget.go, window.go, container.go und form.go (WM_MOUSEACTIVATE nur in webview.go:508-510, WM_NCHITTEST nur in static.go:288, WM_PARENTNOTIFY und HitTest nirgends); sie gehen an DefWindowProc (window.go:2515) [A-Code].
- WM_COMMAND, WM_NOTIFY, WM_HSCROLL, WM_VSCROLL und WM_CONTEXTMENU prüfen windowFromHandle auf die Quell-HWND und ignorieren unbekannte Fremd-HWNDs (container.go:330-376, window.go:2357-2361, window.go:2417-2421) [A-Code].
- mainLoop filtert die eigene Thread-Queue durch FormBase.handleKeyDown (Ctrl+Tab, ShortcutActions) und win.IsDialogMessage(fb.hWnd, msg) (mainloop_default.go:28-38, mainloop_cgo.go:32-37, form.go:378-469) [A-Code].
- Da MainWindow und Composite WS_EX_CONTROLPARENT setzen (mainwindow.go:52, composite.go:35), traversiert IsDialogMessage bei Dialogtasten Kindfenster per synchronem SendMessage, was bei blockiertem Fremdprozess-UI-Thread den walk-Thread aufhängen kann [A-Code].

## 4. Zeichnen, Hintergrund, Invalidate und Flackern

- Standard-PaintMode ist PaintNormal (0) (customwidget.go:29-39) [A-Code].
- Deklarative Falle: declarative/customwidget.go:88-90 ruft erst SetClearsBackground(cw.ClearsBackground) und überschreibt das Ergebnis sofort mit SetPaintMode(walk.PaintMode(cw.PaintMode)) zurück auf PaintNormal, wenn PaintMode auf 0 steht (customwidget.go:87-111) [A-Code].
- Nur bei PaintNoErase und PaintBuffered schluckt CustomWidget.WndProc WM_ERASEBKGND mit Rückgabe 1 (customwidget.go:162-165) [A-Code].
- Bei PaintNormal füllt WindowBase.WndProc die gesamten ClientBoundsPixels mit Background oder überlässt DefWindowProc das Löschen mit COLOR_BTNFACE+1 (window.go:507, window.go:2331-2356, window.go:2515, form.go:111) [A-Code].
- In WM_PAINT zeichnet CustomWidget direkt oder kopiert in PaintBuffered per BitBlt(SRCCOPY) auf den BeginPaint-HDC, ohne Kinder wie in ContainerBase.doPaint per ExcludeClipRect auszusparen (customwidget.go:125, customwidget.go:186-235, container.go:234, container.go:259) [A-Code].
- DoUpdate: Nicht im Code gefunden, geprüft in allen Go-Dateien von walk (UpdateWindow nur in window.go:1114 und groupbox.go:333); Invalidate ruft InvalidateRect(wb.hWnd, nil, true) mit bErase=true (window.go:1210-1216, customwidget.go:177-179) [A-Code].
- Ohne WS_CLIPCHILDREN auf CustomWidget übermalen sowohl WM_ERASEBKGND als auch PaintFunc/BitBlt den Rechteckbereich des Kindfensters und erzeugen Flackern (customwidget.go:69-74, customwidget.go:125, window.go:507) [A-Code].

## 5. Fokus, ControlBase, Tab-Reihenfolge und AttachThreadInput

- ControlBase und AttachThreadInput: Nicht im Code gefunden, geprüft in allen Go-Dateien von walk (Basistypen sind WindowBase, WidgetBase, ContainerBase, FormBase; win.AttachThreadInput steht unbenutzt in win/user32.go:2084) [A-Code].
- SetFocus steht übergreifend nur in WindowBase.SetFocus (window.go:1958-1964), ContainerBase.focusFirstCandidateDescendant (container.go:448-456) und FormBase.WndProc(WM_ACTIVATE) (form.go:710-715), sonst nur intern in TableView, NumberEdit und unbenutzt in WebView (tableview.go:1904, numberedit.go:323, webview.go:476-491) [A-Code].
- Tab-Reihenfolge läuft über win.IsDialogMessage mit WS_EX_CONTROLPARENT auf MainWindow/Composite und WS_TABSTOP auf Einzel-Controls (mainloop_default.go:35, mainloop_cgo.go:34, mainwindow.go:52, composite.go:35); Ctrl+Tab schaltet TabWidgets um (form.go:384-434), und CustomWidget hat ab Werk kein WS_TABSTOP (customwidget.go:69-74) [A-Code].
- Ein Klick direkt ins fremde Kind bei bereits aktivem Formular löst in walk kein SetFocus aus (window.go:2363-2410) [A-Code].
- Fokus-Klau 1 (WM_ACTIVATE): Bei WA_INACTIVE speichert FormBase prevFocusHWnd = win.GetFocus() (form.go:721-722); bei WA_ACTIVE und WA_CLICKACTIVE ruft es win.SetFocus(fb.prevFocusHWnd), falls prevFocusHWnd != 0 war, und zieht den Fokus beim Reinklicken ins inaktive Fenster vom Kind weg auf das alte walk-Widget (form.go:711-715) [A-Code].
- Hatte vor WA_INACTIVE das fremde Kind den Fokus, lieferte win.GetFocus() ohne AttachThreadInput auf dem walk-Thread 0, sodass prevFocusHWnd 0 wird und der Kindfokus verloren geht (form.go:722) [A-Code].
- Fokus-Klau 2 (Layout): Bei jedem applyLayoutResults prüft ein defer auf dem UI-Thread win.GetFocus() == 0 (layout.go:323-335) [A-Code].
- Da win.GetFocus() bei fokussiertem Fremdprozess-Kind auf dem walk-Thread 0 ergibt, ruft jedes Layout focusFirstCandidateDescendant() auf, sucht per EnumChildWindows das erste sichtbare, aktivierte WS_TABSTOP-Fenster (oder dessen walk-Elternwidget per GetParent) und entreißt dem Kind per window.SetFocus() den Fokus (layout.go:326-332, container.go:448-510) [A-Code].

## 6. Vorhandene Helfer oder Muster für fremde Fenster in walk

- WindowHost, foreign, ChildHandle, InitChildWidget: Nicht im Code gefunden, geprüft in allen Go-Dateien von walk (InitChildWidget steht nur als Kommentarwort in window.go:463) [A-Code].
- initWindowWithCfg akzeptiert zwar ein vorhandenes Handle aus cfg.Window.Handle(), ordnet es aber dem eigenen Thread zu und ruft für fremde Klassen SetWindowLongPtr(GWLP_WNDPROC), was prozessübergreifend in Win32 scheitert (window.go:590-656) [A-Code].
- InitWrapperWindow umhüllt nur Go-seitige walk.Window-Typen, und examples/externalwidgets registriert lediglich eigene Fensterklassen im selben Prozess (window.go:711-734, examples/externalwidgets/externalwidgets.go:16-131) [A-Code].
- Alle SetParent-Stellen bewegen nur walk-eigene Fenster (widget.go:117, widget.go:299-332, mainwindow.go:88-116, tabwidget.go:548), und WebView bettet ein In-Process-OLE-Objekt (CLSCTX_INPROC_SERVER) mit WS_CLIPCHILDREN und hartcodiertem Typcheck w.(*WebView) ein, kein Fremdprozess-HWND (webview.go:103-155, webview.go:495-510, form.go:455-467) [A-Code].

## Bezug zu den zwei bekannten Fehlern in chen

Den ersten Fehler (Fokus per Win32 aus einer Hintergrund-Goroutine) berühren die Befunde aus Frage 1 und Frage 5 unmittelbar, weil walk alle Fenster strikt an einen per runtime.LockOSThread gebundenen Thread mit Synchronize-Queue koppelt (window.go:550, window.go:624-639, window.go:2079-2083) und nirgends AttachThreadInput nutzt, sodass SetFocus aus einer freien Goroutine ohne passende Thread-Message-Queue läuft [A-Code].
Zusätzlich grätscht walk selbst auf dem UI-Thread dazwischen, weil win.GetFocus() bei fokussiertem Fremdprozess-Kind 0 liefert und dadurch sowohl applyLayoutResults (layout.go:326-333, container.go:448-510) als auch WM_ACTIVATE mit WA_CLICKACTIVE (form.go:711-722) den Fokus aktiv auf ein walk-Widget setzen [A-Code].
Den zweiten Fehler (Web-Hüllen-Regel nur an der Wurzel) berührt keiner dieser Befunde, da walk außer optionalen MSAA-Einzelannotationen am eigenen HWND (accessibility.go:183-214, windowgroup.go:161-165) weder UIA-Bäume traversiert noch Kind-Hierarchien für Reader filtert [A-Code].
