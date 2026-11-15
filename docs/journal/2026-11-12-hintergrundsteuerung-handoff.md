Stand 12.11.2026, 20:10, nachtraeglich eingeordnet am 13.11.2026
Dies ist ein Stand von diesem Abend, kein laufender Bericht. Wo hier "offen"
oder "nicht gebaut" steht, kann es inzwischen erledigt sein; was heute gilt,
steht in PLAN.md und in den Tickets (bd). Was seither dazukam:

- chen-p64 (GUI als Fernbedienung) ist gebaut, ebenso chen-f2o (Beobachter),
  chen-uqz (leere Fenstererfassung) und chen-3lf (Takt und Ereignisse).
- Stufe B (Makro aus dem Protokoll) und Stufe C (chen record) sind fertig,
  Stufe C mit Doku in docs/aufzeichnung-stufe-c.md.
- Die GUI ist von der Testflaeche zur verwendbaren GUI geworden: Menue,
  Werkzeugleiste, Statusbarbereiche, Tray, Takt, Ereignisse (13.11.2026).
- chen act findet Knoepfe in eingebetteten Office-Dialogen, und Auftraege mit
  unbekannten Schluesseln werden abgelehnt (chen-gn3, chen-ykb).

Übergabe 12.11.2026, 20:10 - Hintergrundsteuerung (chen-8x0 erledigt)

Wofür diese Datei: der nächste Lauf soll ohne Rätselraten weiterarbeiten.
Zahlen mit Datum, Vermutungen als Vermutung.

Entschieden (12.11.2026, von Martin)
Eigenständiges Browserprofil. chen startet den Browser selbst und steuert ihn
über CDP; das laufende Standardprofil wird nie angefasst. `--profile` bleibt
als Schalter für ein anderes Verzeichnis.
Steht auch in docs/plan-hintergrund-steuerung-2026-11-12.md, offene Frage 5.

Stand: was läuft
`chen act` ist neu und nimmt Aufträge als JSON-Zeilen von stdin, eine
Antwortzeile je Auftrag. Der Aktor (actor.go) hat einen eigenen STA-Thread mit
eigener UIA-Instanz, führt Aufträge seriell aus, sperrt je Fenster
(windowLocks) und antwortet mit verdict, raised und ms.

    printf '%s\n' '{"num":1,"action":"toggle","element":"Testhaken","window":"Buttonprobe","yes":true}' | ./chen32.exe act

Gemessen 12.11.2026 (docs/messmatrix-2026-11-12.md)
- WinForms toggle im Hintergrund: legacy, raised 0, confirmed, 1354 ms.
- WinForms Knopf press im Hintergrund: legacy, raised 0, Wirkung ja (Zähler
  0 -> 1, genau einmal), Urteil unverifiable, 2674 ms.
- WinForms default (Legacy DoDefaultAction): Wirkung ja, vor dem Umbau
  fälschlich "not confirmed".
- WindowPattern.Close (WinForms und Notepad): raised 0, confirmed.
- Notepad type per ValuePattern, 15 Zeichen: raised 0, confirmed, Titel
  bekommt "*".
- In keiner Zeile kam ein Fenster nach vorn; Vordergrund war durchgehend das
  Terminal 0x1904cc.
Offen: Word, Excel, Chrome-CDP, Firefox. Grund: Word/Excel starten holt Fenster
nach vorn, gehört in eine Pause.

Was heute gebaut oder geändert wurde
- actor.go und cmd_actor.go neu; root.go um `act` erweitert (Commit 9066ebb).
- actions.go: Urteil `unverifiable` statt "not confirmed", wenn ein Element
  keinen lesbaren Zustand hat (Commit e11ec92, Ticket chen-9qs geschlossen).
- actions.go: "focus restored." und die Warnung gehen jetzt nach stderr, sonst
  zerbricht der JSON-Strom von `chen act`.
- AGENTS.md: der von `bd init` eingesetzte Block verlangte `git pull --rebase`
  und `git push`; das Repo hat kein Remote. Ersetzt durch die lokalen Regeln.
- Tickets: Epic chen-mrp plus chen-hpl (Messmatrix), chen-8x0 (Aktor, zu),
  chen-b3p (Politik), chen-bsm (Inhalte), chen-bx4 (Browser), chen-p64 (GUI),
  chen-f2o (Beobachter). Abhängigkeiten: b3p nach hpl; bsm, bx4, f2o nach 8x0;
  p64 nach 8x0, b3p, bsm, bx4.

Fallen, die Zeit gekostet haben
- `bd create` ohne --priority nimmt die Priorität nicht aus `-p`; der erste
  Schwung Tickets scheiterte still mit "invalid priority". Immer
  `--priority <0-4>` schreiben.
- chen32.exe ist in .gitignore; `git add` darauf bricht den ganzen Commit ab.
  Nur die Quelldateien stagen.
- Die Buttonprobe muss zwischen zwei Läufen geschlossen werden, sonst zählt sie
  weiter und die Messung lügt.
- withFocusGuard wartet bis zu 800 ms, auch wenn nichts hochgeht. Jede
  Hintergrundaktion kostet deshalb mindestens eine Sekunde. Kandidat für eine
  eigene Optimierung, nicht gemessen.
- Eine Aktion mit --yes lief nach der Legacy-Schicht noch einmal über das
  Muster (Zähler 0 -> 2). Behoben, aber die Regel gilt: nach dem Legacy-Aufruf
  nie den Musterweg nachschieben, wenn die Wirkung nicht lesbar ist.

Qualitätstor
GOOS=windows GOARCH=386 go build -o chen32.exe .
Danach Smoke: chen (Liste), read "<Titelteil>", report, events --help,
watch --help, gui --help. chen hat keine Unit-Tests; geprüft wird an Proben.

## Nachtrag 20:35 - chen-b3p erledigt

- `backgroundRelease` (policy.go) nennt die Muster, die im Hintergrund ohne
  `--yes` handeln dürfen, mit Messbeleg: toggle, close, Legacy-Schicht. Alle
  anderen brauchen `--yes` für den Musterweg.
- Fokuswächter: 400 ms Deckel, 50 ms Takt. Aktion an der Buttonprobe jetzt
  966 ms (toggle) und 2272 ms (press) statt 1354 und 2674.
- `raised` steht in der act-Zeile des Aktors und als eigene Zeile in der CLI.
- Commit cf3c471, Ticket chen-b3p zu. Offen: chen-fif, dann chen-bsm (COM) und
  chen-bx4 (Browser-Aufträge).

## Nachtrag 21:05 - chen-bsm erledigt, chen-blk und chen-fif zu

- Schreiben geht jetzt ueber COM: `chen excel --set A1=42` und
  `chen word --append "Text"`, beide mit Rueckleseprobe und ohne Hochziehen
  (gemessen 12.11.2026, raised 0, Vordergrund blieb Windows Terminal).
  Commit a4747e9.
- chen word stuerzte bei Word ohne Dokument mit einer Zugriffsverletzung ab
  (ActiveDocument liefert dann einen ungueltigen Dispatch); jetzt wird
  Documents.Count geprueft, der Leseweg und der Schreibweg.
- chen-blk: Legacy-Aufruf mit 1500-ms-Frist, Dialog-Erkennung ueber EnumWindows
  (UIA in den blockierten Prozess lesen hing 180 s). Commit c1783aa.
- chen-fif: ein Fensterwechsel zaehlt nur noch bei genau einem verschwundenen
  Fenster oder bei einem Dialog des Zielprogramms. Commit c0574b7.
- Neu offen: chen-uqz (Fenstererfassung kann leer zurueckkommen und meldet dann
  alles als verschwunden; Sofortmassnahme in confirmation.go, Ursache offen).
- Probe-Fenster zu, Word und Excel geschlossen, kein haengender Prozess.

Naechster Schritt
chen-p64 (GUI als Fernbedienung): chen gui soll Auftraege an den Aktor geben,
statt selbst zu arbeiten. Danach chen-f2o (Beobachter) und chen-uqz (leere
Fenstererfassung).

## Nachtrag 21:12 - chen-bx4 erledigt

- Der Aktor kennt jetzt vier Browser-Auftraege ueber CDP: navigate, click (nach
  sichtbarem Text), type (CSS-Selektor plus value), text (Seitentext). Gemessen
  ohne Hochziehen: text 29 ms, navigate 489 ms, click 3-10 ms, type 9 ms, alle
  confirmed. Commit 4125da2.
- Das Browser-Profil ist jetzt fest (`%TEMP%\chen-browser-profile`), weil der
  Aktor den Debug-Port nur dort findet. Nebenwirkung: nur ein chen-Browser
  gleichzeitig.
- Firefox bleibt aussen vor: kein CDP, kein Seiteninhalt im Baum.



Was der nächste Lauf nicht annehmen darf
Die GUI benutzt den Aktor noch NICHT. chen gui und chen act sind heute zwei
getrennte Wege; die Verbindung ist Aufgabe von chen-p64. Ebenso ist der
Beobachter (chen-f2o) nicht gebaut, und `chen browser` startet weiterhin einen
eigenen Chrome, ohne Aufträge über den Aktor.

## Nachtrag 20:15 - Word- und Excel-Zeilen gemessen

- Word-Body: `type` wird verweigert (kein ValuePattern). Der COM-Weg für
  Word-Text ist damit bestätigt, nicht nur vermutet.
- Word-Menüband "Rückgängig": über die Legacy-Schicht, im ersten Lauf kam das
  Fenster nach vorn (der Wächter holte es zurück). Das raised-Flag sah das
  vorher nicht; `focusGuard` in actions.go gibt jetzt zurück, ob eingegriffen
  wurde, und der Aktor meldet es. Commit ebd095f.
- Derselbe Lauf meldete einmal fälschlich "confirmed - window set changed",
  obwohl nichts passierte: Ticket chen-fif (Fensterwechsel im Umfeld gilt als
  Wirkung).
- Excel-Startbildschirm: press auf "Neu", select und default auf "Leere
  Arbeitsmappe" bewirken nichts Lesbares, es öffnet sich keine Mappe. Für die
  Zellen-Zeile fehlt eine offene Mappe; der Startbildschirm reicht nicht.
- Fehler beim Aufräumen, für den nächsten Lauf: Word und Excel wurden für die
  Messung gestartet und blieben offen; Martin hat es bemerkt. Word öffnete
  dabei acht zuletzt benutzte Dokumente und eine automatisch wiederhergestellte
  Datei. Aufgeräumt per taskkill (ohne /F) und `chen close` je Titel. Die
  wiederhergestellte Datei ("Dokument1 - Automatisch wiederhergestellt") fragte
  beim Schließen "Ihre Änderungen an dieser Datei speichern?"; Martin hat am
  12.11.2026 um 20:22 entschieden: verwerfen. Geprüft danach: kein Word- und
  kein Excel-Prozess mehr, kein Dialog offen. Word/Excel nur starten, wenn
  Martin ausdrücklich zustimmt, und sofort danach schließen.


## Nachtrag 21:47 - chen-f2o erledigt, chen-29t behoben und zu

Der Beobachter steht (Commit 540515b). Er liest Fenster ueber user32
(EnumWindows, GetWindowTextW, GetClassNameW) statt ueber UIA, weil eine UIA-
Runde drei bis vier Sekunden kostete und ein geschlossener Dialog deshalb erst
nach dreizehn Sekunden gemeldet wurde (chen-29t). Gemessen: 49 Runden in 25
Sekunden bei 500 ms Takt, Dialog aufgegangen 21:42:19, geschlossen 21:42:31,
verschwunden 21:42:32.

Zwei Gesichter: `chen observe` (JSON-Zeilen, --for, --interval, --debug) und
eine Zeile in `chen gui` (gui_events.go), die die letzten vier Ereignisse zeigt
und als Element "ereignisse" lesbar ist. Gemessen im Skriptfenster: "21:45:49
dialog Pruefdialog11", nach dem Schliessen "21:46:02 vanished Pruefdialog11".

Damit sind aus dem Plan alle Phasen ausser chen-uqz (leere Fenstererfassung,
Sofortbremse drin) erledigt; das Epic chen-mrp kann geschlossen werden, sobald
Martin es will. Aufgeraeumt: Buttonprobe mit Martins ok hart beendet (PID 5072),
kein chen-Prozess, kein Probe-Fenster mehr offen. Ein Notepad mit
"*Hintergrundtest" liegt noch offen (ungespeicherter Text aus einem frueheren
Lauf) - nicht angefasst.

## Nachtrag 22:12 - Epic chen-mrp abgenommen und zu

Commit 2745ecc: zwei COM-Auftraege im Aktor (officeorder.go), word-append und
excel-set, beide mit Rueckleseprobe. Abnahme gemessen: word confirmed
raised=false 177 ms, navigate confirmed raised=false 186 ms, text confirmed
raised=false 6 ms, Vordergrund blieb das Terminal. Damit sind alle Tickets des
Epics geschlossen.

Aufgeraeumt bis auf eine Ausnahme: chen-Browser zu, kein Chrome mit dem
chen-Profil. WINWORD.EXE (PID 27264) mit abnahme.docx liess sich nicht
schliessen (chen close not confirmed, COM Quit(0) ohne Wirkung); der harte
Abbruch braucht Martins Zustimmung. Probe-Datei: ~/.hermes/cache/scratch/
abnahme.docx, Skript abnahme.js daneben.

Offen bleiben: chen-uqz (leere Fenstererfassung), chen-84u (Enter drueckt den
fokussierten Knopf nicht) und die Stufe-C-Aufzeichnung (chen-jtb und Genossen).

## Nachtrag 22:50 - chen-84u erledigt, chen-uqz und Epic zu

Stand: Epic chen-mrp abgenommen und geschlossen, chen-uqz und chen-84u
geschlossen. Damit ist die Reihe, die am 12.11. mit der Messmatrix begann,
abgearbeitet.

chen-84u (Commit 53f4825): Enter ist jetzt ein Tastenkuerzel einer walk.Action
und drueckt den Knopf mit dem Tastaturfokus. Ein WH_GETMESSAGE-Hook war der
falsche Weg (sah keine Taste), DM_GETDEFID zu beantworten half nicht.

Neu: `chen focus <Titel>` holt ein Fenster nach vorn - nur fuer Messungen, weil
Windows das aus einem Hintergrundprozess verweigert. Regel fuer die Zukunft:
bevor ein Fenster fuer eine Messung in den Vordergrund kommt, Martin ansagen.

Zwei Lehren fuer die naechste Sitzung: Messlaeufe aus einer frischen Kopie der
Binardatei starten (WSL liefert an einem Pfad, aus dem gerade ein Programm
laeuft, sonst den alten Stand ohne Fehler), und die Ausgabe von chen gui landet
in einer Datei (%TEMP%\chen-enter.log) statt auf stderr, weil stderr aus einem
Windows-Kindprozess nicht in der Shell ankommt.

Offen bleibt nur die Stufe-C-Aufzeichnung (chen-jtb und Genossen).
