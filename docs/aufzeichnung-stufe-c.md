# Aufzeichnung Stufe C: eigene Klicks und Tasten

Stand 13.11.2026, gemessen an der Buttonprobe.

## Wozu

Wer eine Vorfuehrung macht, soll daraus ein Makro bekommen koennen, ohne dass
jemand den Ablauf aufschreibt. Die Aufzeichnung liest Martins eigene Mausklicks
und Tasten mit, bildet sie auf Elemente ab und schreibt sie in demselben
Zeilenformat wie das Aktionsprotokoll (Stufe B). Aus dieser Datei baut
`tes macro-from-log` ein Makro, das `tes macro` abspielt.

## Der Befehl

    tes record --allow Buttonprobe --for 30s --out C:\temp\vorfuehrung.jsonl

- `--allow TEXT` ist Pflicht und wiederholbar. Nur Fenster, deren Titel oder
  Programmname TEXT enthaelt, werden aufgezeichnet. Ohne Liste wird nichts
  aufgezeichnet, nicht alles.
- `--for` begrenzt die Aufzeichnung. Danach endet sie von selbst.
- `--out` ist der einzige Ort, an den geschrieben wird. Nichts landet
  automatisch im Repo.

## Was aufgezeichnet wird

- Mausklicks: Ort, Fenster, Prozess, und nach dem Lauf das Element mit Name,
  Rolle und Pfad (`Pane Desktop 1 > Window Buttonprobe > Button Zaehlen`).
- Tasten, aber nur als Aktion: Enter und Leertaste als `press`, Tab und die
  Pfeile als `navigate`, Escape als `close`. Ein Modifier allein steht als
  `key` mit Ergebnis `unusable` da, damit ihn kein Generator fuer einen Schritt
  haelt.
- Zeitpunkt und Abstand zum Start.

## Was nie aufgezeichnet wird

- Getippter Text. Buchstaben sind Inhalt, keine Aktion. Geprueft: `abc` per
  SendKeys erzeugte keine Zeile.
- Passwortfelder: solange der Fokus dort steht, pausiert die Aufzeichnung
  (erkannt am Fensterstil ES_PASSWORD).
- Fenster ohne Titel und alles ausserhalb der Erlaubnisliste. Geprueft: der
  Terminal als nicht erlaubtes Fenster wurde verworfen.
- Zwischenablage, Bildschirminhalte, Screenshots.
- Feldinhalte und Dokumenttext.

## Das Zeilenformat

Zeilengleich mit Stufe B, dazu Zusatzfelder:

    {"time":"2026-11-12T23:55:57+01:00","action":"click","target":"Zählen",
     "window":"Buttonprobe","pid":17220,
     "path":"Pane Desktop 1 > Window Buttonprobe > Button Zählen",
     "stage":"recorded","result":"confirmed","finding":"","source":"human",
     "role":"Button","x":822,"y":576,"ms":6941}

`source` ist `human` fuer aufgezeichnete Schritte, `tes` fuer eigene Aktionen,
damit ein gemischtes Makro erklaerbar bleibt.

## Was ein Klick nicht kann

Gelesen wird erst nach der Aufzeichnung. Liegt unter der Koordinate dann ein
anderes Steuerelement, etwa weil der Klick auf OK den Dialog geschlossen hat,
gilt bei einem klassischen Knopf seine eigene Beschriftung, sonst ist der Klick
nicht lesbar. Rechtsklicks stehen als `right-click` mit `result: "unusable"` da.

Ist das Element nicht lesbar - Fenster weg, Punkt leer, Programm antwortet
nicht -, bleibt die Koordinate stehen und der Befund sagt es:
`coordinate only, element not readable: ...`. Ein solcher Schritt bekommt
`result: "unusable"`. Er wird nie zum Steuerweg, und der Generator laesst ihn
aus. Geraten wird nichts.

## Abgeschaltet

Die Aufzeichnung laeuft nur, solange `tes record` laeuft. Es gibt keinen
Hintergrunddienst, keinen Autostart und keinen Haken, der ohne Befehl aktiv
ist. Die Datei ist Klartext, liegt nur unter `--out` und wird nie stillschweigend
kopiert. Loeschen ist Handarbeit.

## Beleg (13.11.2026)

Aufzeichnung mit einem Klick auf den Knopf "Zaehlen" der Buttonprobe, daraus
`tes macro-from-log ... --out makro.js` mit dem Ergebnis
"1 steps with assertions, 1 skipped", Makro mit `tes macro` laufen lassen:
die Zusicherung fand das Fenster, `dialogPress` drueckte ueber die Legacy-Schicht,
der Zaehler der Probe ging von 2 auf 3.

## Kante, die geschlossen ist

Das Makro meldete nach dem Druecken "no effect in the background window ... pass
{yes:true}", weil die Wirkungspruefung von `dialogPress` die Fenstermenge
vergleicht und ein Klick in einem gewoehnlichen Fenster die nicht aendert.
Behoben am 13.11.2026 (tes-5ik): `dialogPress` kennt ein drittes Argument
`{quiet: true}`, der Generator schreibt es fuer Klick-Schritte. Gemessen an der
Buttonprobe: kein Fehler mehr, Zaehler 0 auf 1.

Eine Kante bleibt: die Pruefung entfaellt damit fuer Klicks, statt dass sie
etwas Besseres misst. Ob ein Klick gewirkt hat, sagt das Makro fuer Klick-Schritte
also nicht.
