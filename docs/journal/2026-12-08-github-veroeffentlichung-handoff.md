# Handoff 2026-12-08: GitHub-Veroeffentlichung

## Stand

tes ist oeffentlich: https://github.com/gurucoyote/tes (public, Default-Branch
master, von Martin freigegeben).

Release v0.0.10 ist veroeffentlicht:
https://github.com/gurucoyote/tes/releases/tag/v0.0.10

- `tes-v0.0.10-windows-386.zip` - 7.263.940 Bytes, enthaelt Verzeichnis
  gleichen Namens mit tes32.exe (19.216.384 Bytes), LICENSE, README.md, NOTICE
- `SHA256SUMS` - 96 Bytes

Nachgeprueft am 2026-12-08, 12:25: Zip aus dem Release geladen,
`sha256sum -c` OK, entpackt, `tes32.exe version` sagt `tes 0.0.10`,
`windows` sagt 17 Top-Level-Fenster, `read "todos M.txt" 2 6` sagt 15 Knoten.

## Commits an diesem Tag

- 312b46e Release-Workflow, Verpackungsskript, docs/release.md, README-Download,
  AGENTS-Regeln auf Remote umgestellt (tes-7ty)
- bdf2714 tes-7ty geschlossen
- 1d8b557 Release-Workflow bekommt Job-Timeout; dieser Push hat den Workflow
  erst bei GitHub registriert

Tag: v0.0.10 (annotiert, "tes 0.0.10: first published release").

## Falle: erster Tag in einem neuen Repo

`gh repo create --push` legte das Repo mit beiden Workflows im ersten Commit an.
`build` erschien in `gh workflow list` und lief, `release` erschien nicht, und
der Tag-Push loeste keinen Lauf aus - kein Fehler, nur Stille. Erst der Push
1d8b557 (ein echter Commit) registrierte ihn. Ein verpasster Tag laesst sich per
`gh workflow run release.yaml -f version=v0.0.10` nachholen; genau so wurde
v0.0.10 veroeffentlicht.

## Falle: WSL-Interop war weg

Am Vormittag lief `./tes32.exe version` noch, am Mittag kam
"cannot execute binary file: Exec format error", auch fuer das lokal gebaute
exe. Ursache war nicht das Binary, sondern die fehlende binfmt-Registrierung:
`/proc/sys/fs/binfmt_misc` war leer. Reparatur:

    mount -t binfmt_misc binfmt_misc /proc/sys/fs/binfmt_misc
    echo ':WSLInterop:M::MZ::/init:PF' > /proc/sys/fs/binfmt_misc/register

Danach lief wieder alles. Wer ein Windows-Binary aus WSL prueft, sollte zuerst
den PE-Typ (`file`) pruefen und erst dann ueber das Binary reden.

## Offene Tickets (8)

- tes-247 P1 Playwright-Chromium reisst beim Start den Vordergrund
- tes-dcz P1 walk klaut den Fokus bei jedem Layout vom eingebetteten Browser
- tes-65k P2 x/text 0.3.8 anheben, GO-2026-5970 erreichbar
- tes-c30 P2 Browser-Engine WebKit
- tes-7he P3 Windows-Einstiegspunkte ohne Test (Liste)
- tes-xze P4 GUID-Literale keyen, vet-Ausnahme composites
- chen-lnp P1 Zwillingsprobe: zwei gleichnamige Knoepfe
- chen-wd9 P3 Firefox ohne CDP

## Naechster Schritt

Ein 0.0.11 schneiden, sobald etwas Sichtbares fertig ist: VERSION auf 0.0.11,
Commit, `git push`, `./scripts/package-release.sh v0.0.11 windows/386` als
Probe, dann `git tag -a v0.0.11 -m "..."` und `git push origin v0.0.11`.
Beide Workflows laufen jetzt und sind in der Actions-Liste zu sehen.
