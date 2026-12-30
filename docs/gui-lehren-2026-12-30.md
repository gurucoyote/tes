# Lehren aus dem GUI-Patchstapel vom 30. Dezember 2026

Stand: 30. Dezember 2026. Grundlage: README und 5 Patches in
`tes-upstream-gui-2026-12-30.tar.gz`, eingespielt auf `8a123ab` als Commits
`569848b..b3beca4`. Die vollständigen Begründungen stehen in den
Commit-Botschaften (`git log 8a123ab..b3beca4`).

## Was der Stapel war

5 Patches aus einem Runner-Fenster, das mit den GUI-Bausteinen von tes gebaut
wurde. Jeder Patch steht für sich, Patch 4 und 5 bauen auf Patch 3 auf.
Geprüft auf frischem Klon: jeder Patch baut Windows 386, `go vet`, `go test
./...`; Endstand zusätzlich `go test -race` unter Linux, Windows-Testdatei
(386), `gui-smoke.sh`, Live-Lauf auf unsichtbarem Desktop mit allen änderbaren
Elementen, Ablehnungen, 100000 Zeichen, Tasten und Doppelklick in Listen sowie
Fokus bei aktivem und weggeschaltetem Fenster. Nicht geprüft: NVDA, der
Hinweiston, der Wechsel aus einem wirklich anderen Programm (der unsichtbare
Desktop hat keinen Vordergrund, das Wegschalten lief über ein zweites Fenster
desselben Prozesses).

## Fehlerbehebungen, mit Begründung

- **Gewählter listBox-Eintrag beim Öffnen sichtbar.** Auswahl scrollt, solange
  die Liste noch keine Höhe hat; schon `selected: 0` begann bei Eintrag zwei
  und der gewählte war aus dem Bild. Die Auswahl wird jetzt nach dem Layout
  gesetzt/gescrollt.
- **textEdit mit Bildlaufleiste.** Langer Text war nur per Tastatur erreichbar;
  für die Maus zeigte nichts, dass es mehr Text gibt. Das Control bekommt eine
  vertikale Bildlaufleiste.
- **textEdit verliert keinen Text mehr ab 30000 Zeichen.** Windows begrenzt ein
  Edit-Control standardmäßig still auf 30000 Zeichen, der Rest fiel weg;
  aufgefallen beim Anhängen mit `append`. Das Limit wird explizit hochgesetzt.

## Neue Funktionen (Vorschlag)

- `set(name, {...})` ändert ein benanntes Element des offenen Fensters,
  `append(name, text)` hängt an ein textEdit an (Cursor und Auswahl bleiben
  stehen), `title(text)` setzt den Fenstertitel. Vorher konnte ein Skript sein
  Fenster nur lesen; ein Tick oder Ereignis hatte keinen Ort, sein Ergebnis zu
  zeigen. `label` und `pushButton` nehmen dafür `name`. Ein abgelehnter Aufruf
  ändert nichts.
- `focus(name)` setzt den Fokus auf ein Element. `SetFocus` würde das Fenster
  aktivieren; ist ein anderes Programm vorn, kommt nur der Hinweiston und das
  Element bekommt den Fokus bei der Rückkehr. Labels lehnen `focus` ab.
- `listBox` mit `multiple: true` liefert eine Liste von Auswahlen (leer,
  mehrere) statt eines einzelnen `{index, text}`; `onActivated` läuft bei Enter
  oder Doppelklick auf einen Eintrag. Beides tat vorher nichts.

Das Handbuch ist in den Patches nachgeführt.

## Übertragbare Lehren

1. **Win32-Standardlimits sind still.** Ein mehrzeiliges Edit-Control nimmt
   ohne `EM_SETLIMITTEXT` nur 30000 Zeichen und meldet den Rest nicht. Wer
   Textprogrammatisch anhängt, muss das Limit bewusst setzen und lange Texte
   testen.
2. **Bildlaufleisten entstehen nicht von selbst.** Ein langen Text fassendes
   Steuerelement braucht den passenden Stil, sonst gibt es für Mausnutzer
   weder Hinweis noch Weg zum Rest.
3. **Auswahl braucht Layout.** Auswahl und Scrollen vor der endgültigen Größe
   eines Controls landen an der falschen Stelle. Nach dem Layout setzen oder
   verschieben (`after`-Hook), nicht im Konstruktor.
4. **Fokus nie aus einem fremden Programm reißen.** `SetFocus` aktiviert das
   Fenster. Wenn ein anderes Programm vorn ist, nur melden und den Fokus als
   ausstehend merken, bis der Nutzer zurückkommt.
5. **Lesen und Schreiben gehören zusammen.** Ein Skriptsystem, das Fenster nur
   lesen kann, kann Ergebnisse nicht anzeigen. Änderungsaufrufe müssen Ziele
   prüfen (Typ, Existenz), bei Ablehnung nichts halb ändern und den Cursor bei
   Append nicht verschieben.
6. **Mehrfachauswahl ändert den Werttyp.** `multiple: true` braucht eine Liste
   als Rückgabe und eigene Behandler für Enter und Doppelklick; die Option darf
   nicht bei anderen Steuerelementen still akzeptiert werden.
7. **Optionen, die nichts tun, sind Fehler.** Der Test prüft ausdrücklich, dass
   `comboBox.multiple` gemeldet wird, weil die Option dort keine Wirkung hat.
