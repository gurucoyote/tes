# Release-Nummern und Auslieferung

tes ist vor 1.0 und sagt das auch. Die Nummer, die ein Binary meldet, ist die
Nummer des Baums, aus dem es stammt:

    $ tes32.exe version
    tes 0.0.10

Ein Bau ohne Nummer meldet `dev`; ein Binary aus einer Arbeitskopie ist damit
nicht mit einem Release zu verwechseln.

## Das Schema

`0.0.N` wie in akmesh: solange das Werkzeug ein Prototyp ist, zaehlt jede
Aenderung eine Nummer hoch, und niemand liest eine Kompatibilitaetszusage
hinein, die es nicht gibt. Jedes Release ist in git getaggt, `v0.0.10` fuer
0.0.10; die fuehrende `v` gehoert zum Tag, nicht zur gemeldeten Nummer.

Sobald tes einen Befehlsumfang hat, der eine Zusage traegt, beginnt daneben ein
Schema mit Bedeutung (MINOR fuer sichtbare Aenderungen, PATCH fuer Fehler).
Bis dahin bleibt es bei 0.0.N.

## Wo die Nummer steht

Zweimal, und beide muessen uebereinstimmen:

- `VERSION` im Wurzelverzeichnis, gelesen von `scripts/build-tes.sh`;
- der Tag, `v0.0.10`.

Der Bau stempelt die Nummer per Linker-Flag:

    go build -ldflags "-s -w -X main.buildVersion=0.0.10" -o tes32.exe .

`scripts/package-release.sh` bricht ab, wenn Tag und `VERSION` auseinander
laufen, und prueft danach das gebaute Binary: Modulpfad, `GOOS=windows`,
`GOARCH=386`, und die gestempelte Nummer in der Stringtabelle. Auf WSL wird
das Binary zusaetzlich gefragt (`tes32.exe version`), weil es dort laeuft.

## Was ein Release ist

Ein Tag, der den Workflow `release` ausloest. Der Workflow prueft (gofmt, vet
mit den zwei benannten Ausnahmen, `go test`), baut, verpackt und veroeffentlicht
erst danach:

    tes-v0.0.10-windows-386.zip
    SHA256SUMS

Im Zip liegt ein Verzeichnis gleichen Namens mit `tes32.exe`, `LICENSE`,
`README.md` und `NOTICE`. Mehr gibt es nicht: tes ist ein Binary, und 32 Bit
ist keine Auslieferungsvariante, sondern der Grund, warum manche Fenster
ueberhaupt lesbar sind.

## Warum ein eigener Workflow

kuhl und remu rufen `gurucoyote/akmesh/.github/workflows/sibling-release.yaml`
auf. Das geht hier nicht ohne Umbau: der geteilte Workflow baut `./cmd/<name>`,
tes ist ein Wurzelpaket (`package main` im Wurzelverzeichnis), und er kennt nur
amd64-Ziele. Ein Umbau nach `cmd/tes` nur fuer die Verpackung waere mehr
Risiko als Nutzen; die Verpackung liegt deshalb in `scripts/package-release.sh`
und wird von `release.yaml` aufgerufen. Der Zuschnitt (Verzeichnis im Archiv,
`SHA256SUMS`, `gh release` mit erzeugten Notizen) ist derselbe wie in der
Familie.

## Ein Release schneiden

    # 1. Nummer setzen und committen
    printf '0.0.11\n' > VERSION
    git commit -am "tes: version 0.0.11"
    git push

    # 2. lokal probehalber verpacken
    ./scripts/package-release.sh v0.0.11 windows/386

    # 3. Tag mit einer Zeile, die sagt, was anders ist
    git tag -a v0.0.11 -m "tes 0.0.11: <was ein Nutzer merkt>"
    git push origin v0.0.11

Ein fehlgeschlagener Lauf laesst sich mit `workflow_dispatch` und dem Tag als
Eingabe wiederholen; ein vorhandenes Release wird dabei ueberschrieben, nicht
verdoppelt.

## Der erste Tag in einem neuen Repo

Beim Anlegen des Repos mit `gh repo create --push` war `release.yaml` bereits
im ersten Commit, erschien aber nicht in der Actions-Liste
(`gh workflow list`), und der Tag-Push lief ins Leere: kein Lauf, kein Fehler,
nur Stille. Erst ein gewoehnlicher Push auf `master` hat den Workflow
registriert. Regel daraus: nach dem Anlegen des Repos erst einen Push auf
`master` abwarten, dann `gh workflow list` pruefen, und den ersten Tag erst
setzen, wenn beide Workflows dort stehen. Ein verpasster Tag laesst sich
danach per `workflow_dispatch` nachholen.

## Grenzen

- Kein 64-Bit-Release: einige Fenster sind nur aus einem 32-Bit-Prozess lesbar,
  und ein zweiter Cut waere eine zweite Zusage, die niemand prueft.
- Kein Linux- oder macOS-Release: tes braucht Windows und UI Automation.
- Die Abnahme bleibt eine Laufprobe am echten Fenster; das Release-Binary
  beweist nur, dass es gebaut, gestempelt und verpackt wurde.
