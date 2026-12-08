# Agent Instructions

This project uses bd (beads) for issue tracking, with its own database in
`.beads` at the repository root. The tickets are `tes-xxx`; before the rename on
2026-12-07 they were `chen-xxx`.

tes is the UIA reader that grew in `~/esar/tools/go/chen` and moved to its own
repository on 2026-12-07. The full chen history came along. `~/esar` keeps only
a one-line pointer.

## Regeln dieses Repos

- Das Remote ist `github.com/gurucoyote/tes`. Gepusht wird nur auf Martins
  ausdrueckliche Freigabe; ohne sie bleibt die Arbeit lokal. Kein `git pull`
  im laufenden Betrieb: die Historie ist linear, ein Fremdstand kommt nur ueber
  ein bewusstes `git fetch` herein.
- Ein Release ist ein Tag `v0.0.N`, kein zweiter Zweig: Tag pushen, der
  Workflow `release` prueft, baut, verpackt und veroeffentlicht. Ablauf und
  Begruendungen stehen in `docs/release.md`; `VERSION` und Tag muessen
  uebereinstimmen, `scripts/package-release.sh` bricht sonst ab.
- bd mit `--no-daemon`. Vor jedem Commit die Tickets ausfuehren:
  `bd export -o .beads/issues.jsonl`, dann `.beads/issues.jsonl` mitstagen.
  Ohne Export liegt der Ticketstand nur in der lokalen SQLite und ist fuer den
  naechsten Lauf weg.
- Commits atomar und thematisch, kurze imperative Zeile mit Ticketkennung,
  nur die eigenen Dateien stagen. Das Repo enthaelt nur tes-Dateien; die
  frueheren 20 fremden Dateien aus esar sind hier nicht mehr.
- Bau: `GOOS=windows GOARCH=386 go build -o tes32.exe .` (32 bit, weil
  einige Fenster nur dort lesbar sind). Die reine Logik in `pure.go` deckt
  `go test ./...` ab und laeuft ohne Windows; das Programm selbst wird mit
  Laufproben am echten Fenster geprueft.
- Keine Testfenster in den Vordergrund holen, Martin arbeitet daran. Probe-
  Fenster sofort schliessen, Chrome-Testlaeufe aufraeumen (Filter auf
  tes-browser, nie alle chrome.exe).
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
bd show tes-xxx --no-daemon          # Ticket lesen
bd update tes-xxx --status in_progress --no-daemon
bd comments add tes-xxx "..." --no-daemon
bd close tes-xxx --no-daemon
```

## Handoff

Am Sitzungsende eine Uebergabe nach `docs/journal/YYYY-MM-DD-<thema>-handoff.md`
schreiben: Stand mit Zahlen und Datum, Commits, offene Tickets, Fallen.
Der naechste Lauf liest sie zuerst.
