# Übergabe chen, 15.11.2026, 19:25, Phase 8

Diese Datei ersetzt die Übergabe docs/handoff-2026-11-15.md (19:15) als Einstieg.
Wer neu anfängt, liest zuerst hier, dann den Umsetzungsplan
docs/umsetzungsplan-lehren-2026-11-13.md.

## Stand

Alle Phasen 1 bis 8 sind gebaut. Getestet wird am echten Programm, nicht mit
Unit-Tests. Bau: GOOS=windows GOARCH=386 go build -ldflags "-s -w" -o chen32.exe .

Urteile und Exitcodes:

  0  ausgeführt und geprüft
  1  Fehler
  2  Argumente
  3  verweigert oder nichts geliefert, Mehrdeutigkeit
  4  geliefert, Wirkung ungeprüft
  5  nicht gefunden

## Was in dieser Sitzung gebaut wurde

Ein Befehl mit drei Modi (Ticket chen-rbz): chen read hat jetzt
--tree (Vorgabe), --text und --dialogs. chen text und chen report sind weg, ohne
Alias. Flags, die zu einem anderen Modus gehören, werden mit Rückgabewert 2
abgelehnt; --dialogs nimmt kein Fenster und kein --pick.

Prüfung: alter Stand aus HEAD gegen den neuen an Tree probe und Focus probe,
Baum, Text, Dialoge samt --json und --states, alles Zeile für Zeile gleich.

Dazu zwei Entscheidungen, beide im Plan nachgetragen: eine logische Tiefe bleibt
der einzige Tiefenschalter (kein --raw-depth), und der Einstieg "chen TITEL" war
nie in Kraft, weil cobra ein unbekanntes erstes Wort ablehnt.

Phase 8, Zeitbudget als Wert (Ticket chen-ebg, Commit 030e70b):

  Neue Datei budget.go mit dem Typ budget: Zeitgrenze, Schrittgrenze, nil heißt
  "keine Grenze". Es gibt kein session-struct, siehe Abweichung in Phase 1; das
  Budget braucht es nicht.

  Umgestellt sind read, text, notifications, find, report, report --press,
  walkTree, dumpText, dumpCompact, snapshot, collectDialogs(Owned), das Makro
  dialogList, die Policy-Prüfung targetInDialog und die Bestätigungsschleife.
  watch und die ereignisgesteuerte Dialogabfrage geben jetzt nil statt einer
  Closure, die immer false liefert.

  Die 50 Treffer in find sind withSteps(50), ein Schritt ist ein Treffer. Die
  5000 in printTree bleibt eine Grenze je Geschwisterebene und ist bewusst nicht
  Teil des Budgets.

Prüfung: alter Stand aus HEAD als eigenes Binary gebaut, gegen den neuen
gestellt, an drei Probefenstern verglichen, Zeile für Zeile samt Rückgabewert:
read -d 8 und -d 12, text, notifications, report, report --json, find (einfach,
mehrdeutig, breit mit 50 Treffern), watch, select über die Legacy-Stufe mit
Bestätigung. Alles gleich.

Zwei Unterschiede sind erklärt, nicht offen: die Knotenzahl nach einer Sekunde
Budget streut in beiden Fassungen (alt 309/309/334, neu 310/307/305), und ein
zweites select auf dasselbe Element meldet in beiden Fassungen "no effect", weil
der Zustand schon erreicht ist.

## Nächstes

Der Umsetzungsplan ist abgearbeitet: alle acht Phasen plus die Nachträge chen-n75
und chen-rbz. Alle drei Planfragen sind beantwortet oder warten auf einen Fall:
Frage 1 und Frage 2 wurden am 15.11.2026 mit chen-rbz entschieden, Frage 3 bleibt
offen bis ein echter Mehrdeutigkeitsfall auftritt. Kein offenes Ticket im bd,
Arbeitsbaum sauber.

## Offene Grenzen

  Edge ist gemessen (docs/edge-messung-2026-11-15.md): Seite erreichbar ab -d 6
  wie in Chrome, Knotenzahl sättigt. Die Lücke am nie aktivierten Fenster ist
  gebaut (chen-n75): chen hängt beim Document ohne Kinder eine Zeile an, die
  "Seite leer" und "noch nicht im Vordergrund" unterscheidet. Electron ist nicht
  installiert und bleibt ungemessen.
  Der Mehrfachfall bei "mehrere Fenster auf einmal verschwunden" ist nicht
  absichtlich erzeugbar.
  Der Zweig "Muster scheitert nach gelieferter Legacy-Stufe" und der Zweig
  "disruptive von Anfang an" sind gebaut, aber nicht erzeugt worden.

## Aufräumen am Sitzungsende

Geprüft und erledigt: die drei Probefenster Tree probe (PID 28116), Button probe
(PID 17656) und Focus probe aus dialog.ps1 (PID 14208) sind am 15.11.2026 um
19:26 per taskkill /PID beendet, danach standen elf Fenster und keine Probe.
taskkill braucht die Freigabe; die Abfrage lief beim ersten Versuch zweimal ins
Leere, mit "yolo an" ging es sofort.

## Fallen, die Zeit gekostet haben

  PowerShell nur unter /mnt/c/Windows/System32/WindowsPowerShell/v1.0/powershell.exe
  aufrufen, Sonden mit -ExecutionPolicy Bypass -File und einem UNC-Pfad
  (\\wsl.localhost\golang\root\esar\...).

  Sonden mit BOM: nach einem Umbau prüfen, ob genau ein BOM am Dateianfang
  steht. Doppeltes BOM lässt PowerShell "Add-Type" nicht finden.

  Ein press ohne --yes auf einen Knopf, der einen modalen Dialog öffnet, lässt
  das Fenster hängen: der Baum ist dann nicht mehr lesbar. Aufräumen dann per
  taskkill /PID, nach Freigabe. Deshalb für Messungen lieber treeprobe nehmen,
  das keine modalen Dialoge hat.

  taskkill aus dem Agenten heraus löst die Freigabeabfrage aus und läuft ohne
  Antwort ab. Nicht wiederholen und nicht umformulieren, sondern Martin fragen.

  bd nur mit --no-daemon, vor jedem Commit bd export -o .beads/issues.jsonl und
  die Datei mitstagen.

  Fremde uncommittete Dateien im Repo (research, tts, stt, ptyshare-Binary)
  nicht mitstagen.

  Für einen Vorher-Nachher-Vergleich am selben Programm: git worktree add
  --detach in das Scratch-Verzeichnis, dort aus HEAD bauen; das Original bleibt
  unberührt.

  chen "TITEL" läuft nicht: cobra lehnt ein unbekanntes erstes Wort ab, bevor
  RunE drankommt. Der Plan hatte die Kurzform jahrelang behauptet, sie war nie in
  Kraft (gemessen 15.11.2026, chen-rbz). Wer sie wieder will, setzt Args auf
  cobra.ArbitraryArgs - und verliert die Fehlermeldung bei einem Tippfehler.

  Ein Commit, der seinen eigenen Hash in einer Datei nennt, ist nur per amend zu
  korrigieren, und das ändert den Hash erneut. Solche Selbstbezüge weglassen.

  Bei zusammengelegten Befehlen die Fehlerfälle mitprüfen: zwei Modi zugleich,
  --json ohne --dialogs, Fenster bei --dialogs, --pick bei --dialogs. Alle vier
  geben 2 und nennen den Schalter; ohne diese Prüfung wäre ein Schalter aus dem
  falschen Modus still ignoriert worden.
