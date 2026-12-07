# Agent Instructions

This project uses bd (beads) for issue tracking, with its own database in
`.beads` at the repository root. The tickets are `chen-xxx`; the prefix stays as
history even though the tool is now called tes.

tes is the UIA reader that grew in `~/esar/tools/go/chen` and moved to its own
repository on 2026-12-07. The full chen history came along. `~/esar` keeps only
a one-line pointer.

## Regeln dieses Repos

- Lokal, kein Remote. Kein `git push`, kein `git pull`, kein `git fetch`.
  Der Block "Landing the Plane" aus `bd init` gilt hier nicht und wird nicht
  befolgt: er verlangt `git pull --rebase` und `git push`, die es nicht gibt.
- bd mit `--no-daemon`. Vor jedem Commit die Tickets ausfuehren:
  `bd export -o .beads/issues.jsonl`, dann `.beads/issues.jsonl` mitstagen.
  Ohne Export liegt der Ticketstand nur in der lokalen SQLite und ist fuer den
  naechsten Lauf weg.
- Commits atomar und thematisch, kurze imperative Zeile mit Ticketkennung,
  nur die eigenen Dateien stagen. Das Repo enthaelt nur tes-Dateien; die
  frueheren 20 fremden Dateien aus esar sind hier nicht mehr.
- Bau: `GOOS=windows GOARCH=386 go build -o chen32.exe .` (32 bit, weil
  einige Fenster nur dort lesbar sind). Pruefung mit Laufproben am echten
  Programm, nicht mit Unit-Tests.
- Keine Testfenster in den Vordergrund holen, Martin arbeitet daran. Probe-
  Fenster sofort schliessen, Chrome-Testlaeufe aufraeumen (Filter auf
  chen-browser, nie alle chrome.exe).
- Word und Excel nur starten, wenn Martin ausdruecklich zustimmt, und sofort
  danach beenden. Danach pruefen, dass kein WINWORD.EXE und kein EXCEL.EXE mehr
  laeuft - am 13.11.2026 blieb ein Excel aus einer frueheren Messung stehen.
- Prozesse immer per PID beenden (taskkill /PID), nie per Image-Name: einst
  hat `taskkill /IM powershell.exe /F` alle PowerShell-Prozesse erwischt.
- Vor dem Schliessen pruefen, ob das Fenster fremde Arbeit enthaelt; nichts
  ungefragt verwerfen.

## Quick Reference

```
bd ready --no-daemon                  # offene Arbeit ohne Blocker
bd show chen-xxx --no-daemon          # Ticket lesen
bd update chen-xxx --status in_progress --no-daemon
bd comments add chen-xxx "..." --no-daemon
bd close chen-xxx --no-daemon
```

## Handoff

Am Sitzungsende eine Uebergabe nach `docs/journal/YYYY-MM-DD-<thema>-handoff.md`
schreiben: Stand mit Zahlen und Datum, Commits, offene Tickets, Fallen.
Der naechste Lauf liest sie zuerst.
