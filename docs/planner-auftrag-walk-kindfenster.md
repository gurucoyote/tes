# Auftrag an den Planner (eng): was walk beim Einbetten eines fremden Kindfensters tut

Projekt: /root/esar/tools/go/chen
Art: reine Leseaufgabe am walk-Quelltext. Kein Code aendern, nichts bauen, nichts starten.
Umfang: GENAU eine Frage. Lies sonst nichts, was nicht direkt dazugehoert.

## Einzige Frage

chen bettet ein fremdes Fenster eines anderen Prozesses (Chromium) per
SetParent in ein walk.CustomWidget ein. Was tut walk selbst dabei, und wo im
Quelltext steht es?

Beantworten, jeweils mit Datei:Zeile [A-Code]:
1. Wie entsteht das HWND eines CustomWidget, und wird es von walk verwaltet
   (Neu-Erzeugung bei recreate, Stilbits, WS_CHILD/WS_CLIPCHILDREN)?
2. Bewegt oder skaliert walk das Widget bei Layout und Groessenaenderung selbst
   (MoveWindow, SetWindowPos, SetBounds, Layout-Aufrufe)? Mit welchen Folgen fuer
   ein fremdes Kindfenster, das chen selbst positioniert?
3. Faengt walk Nachrichten ab, die ein Kindfenster betreffen (WndProc des
   Widgets, WM_PAINT, WM_SIZE, WM_SETFOCUS, WM_MOUSEACTIVATE, HitTest)? Was
   davon koennte einem fremden Kind schaden?
4. Zeichnet CustomWidget ueber den Bereich, in dem das Kind sitzt (Hintergrund
   fuellen, Invalidate, DoUpdate)? Flackert oder uebermalt das ein Kind?
5. Fokus: Setzt oder klaut walk den Fokus, wenn ein Kind angeklickt wird
   (ControlBase, Focus-, Tab-Reihenfolge, WM_SETFOCUS)? Gibt es AttachThreadInput
   oder SetFocus im walk-Code?
6. Gibt es in walk selbst schon einen Helfer oder ein Muster fuer fremde
   Fenster (SetParent, WindowHost, "foreign", ChildHandle)?

## Quellen

- walk unter /root/go/pkg/mod/github.com/lxn/walk@v0.0.0-20210112085537-c389da54e794
  (das ist die Version aus chens go.mod)
- lxn/win unter /root/go/pkg/mod/github.com/lxn/win@v0.0.0-20210218163916-a377121e959e,
  golang.org/x/sys nur, wenn walk darauf verweist.
Beide Pfade stehen in read-grants.txt und sind freigegeben.

## Regeln

- Jede Aussage mit Datei:Zeile. Ohne Fundstelle keine Aussage.
- Wenn etwas nicht im Quelltext steht: "nicht im Code gefunden, geprueft in
  <Dateien>".
- Keine Empfehlung fuer chen, kein Umbau, keine Wiederholung der Einbett-Schritte
  aus plans/browser-einbetten-chromium.md.
- Nichts als bekannt voraussetzen, was nur aus chens Benutzung von walk stammt.

## Abgabe

Eine Datei: plans/walk-kindfenster.md, hoechstens 120 Zeilen, gegliedert nach den
sechs Fragen. Am Ende zwei bis vier Saetze: welche dieser Befunde die zwei
bekannten Fehler in chen (Fokus per Win32 aus einer Hintergrund-Goroutine,
Web-Huellen-Regel nur an der Wurzel) beruehren und welche nicht.
