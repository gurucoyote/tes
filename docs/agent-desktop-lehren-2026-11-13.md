# Lehren aus agent-desktop: was chen übernehmen sollte, nach Nutzen

Stand: 13. November 2026. Bezug: docs/agent-desktop-bestand-2026-11-13.md.

Grundlage der Aussagen: Quelltext beider Projekte gelesen. Nichts gebaut, nichts
gemessen. Die Zeilenschätzungen sind Schätzungen, ausdrücklich unsicher.

Leitsatz: Übernimm das Urteil, nicht die Architektur. agent-desktop ist auf
drei Plattformen, fremde Aufrufer und ein C-ABI gerechnet. chen ist ein
Werkzeug für einen Nutzer auf einem System. Die Denkarbeit ist übertragbar,
der Zuschnitt nicht.

## Die Reihenfolge

1. Prädikat mit Zählung statt erster Treffer
2. Urteil als eigener Typ, mit Hochstufung nach Teilerfolg
3. Teilbeobachtung ehrlich melden
4. Web-Hüllen überspringen, aber nur bei erkannter Chromium-Abstammung
5. Rückfallebenen als Daten statt als Verzweigung
6. Leseausgänge in vier Fälle sortieren
7. Zeitbudget als Wert durch alle Aufrufe

Punkt 1 und 2 ändern chens Verhalten gegenüber Martin. Die übrigen ändern die
Qualität der Bäume und die Ehrlichkeit der Meldungen.

## 1. Prädikat mit Zählung statt erster Treffer

Chens heutiges Verfahren: linearer Lauf, Vergleich auf exakten Namen oder auf
id:, erster Treffer gewinnt, Pfad entsteht als Text nebenbei. Es gibt kein
Gedächtnis; derselbe Knopf wird beim nächsten Aufruf neu gesucht.

Das Verfahren von agent-desktop: erst ein Prädikat bauen, dann zählen.

  Prädikat = Rolle plus alle stabilen Felder: native Kennung, stabiler Name,
             Beschreibung.
  Gültig ist ein Bezug nur, wenn die Aufnahme das ganze Fenster vollständig
  gesehen hat und genau ein Element passte.
  Beim Auflösen wird dasselbe Prädikat über das lebende Fenster neu gezählt.
  Null Treffer = veraltet. Zwei oder mehr = mehrdeutig. Beides wird verweigert,
  nie geraten.
  Ein Feld, das der lebende Lesevorgang nicht beantworten konnte, bleibt
  unbekannt und ist damit kein Treffer.
  Werte und Bildschirmlage zählen nie als Identität.

Warum das chens häufigsten Fehler repariert: "der Dialog heißt anders als sein
Fenster" ist heute ein Suchproblem. Mit belegter Identität ist es keins mehr.

Was chen dafür braucht:
  - eine Struktur für das Prädikat (Rolle, Kennung mit Art, stabiler Name,
    stabile Beschreibung)
  - eine Zählfunktion über einen vollständigen Fensterbaum
  - einen gespeicherten Pfad als Abkürzung, aber ohne Entscheidungsrecht
  - die Unterscheidung "nicht eindeutig bei der Aufnahme" vor jedem Zugriff auf
    die Anwendung, weil keine Suche aus zwei gleichen Elementen eines wählen
    kann

Aufwand: geschätzt 150 bis 250 Zeilen Go, plus Einbau in die Suche. Das ist die
Schätzung, bei der ich am unsichersten bin, weil chens Suchfunktion heute an
mehreren Stellen hängt (findElementByNameFull in actions.go, findTextKind in
attrs.go, embeddedDialog in notifications.go, collectDialogs und
collectDialogsOwned in report.go).

Wichtig für Linux: dort gibt es keine Elementadresse. Ein Bezug gilt nur, wenn
er beim Aufnehmen eindeutig war, gezählt über das ganze Fenster. Dieses
Verfahren ist auf Linux also nicht die Verbesserung, sondern die Voraussetzung.
Deshalb steht es vor jeder Plattformarbeit.

## 2. Urteil als eigener Typ, mit Hochstufung nach Teilerfolg

Chens heutige Werte: confirmed, not confirmed, refused, dry-run, error, und in
der Doku zusätzlich unverifiable. Das mischt zwei Fragen in einem Feld.

agent-desktop trennt zwei Achsen:

  Angekommen?      nicht geliefert / geliefert
  Geprüft?         ungeprüft / geprüft

Daraus vier Werte, dazu ein fünfter für Geheimfelder:

  not_delivered          nichts ist passiert, Wiederholen ist gefahrlos
  delivered_unverified   die Eingabe ist raus, die Wirkung nicht bestätigt
  delivered_verified     die Wirkung ist nachgelesen und bestätigt
  delivered_unobserved   geschrieben, aber bewusst nicht nachgelesen
                         (Geheimfeld: kein Wert im Protokoll)

Dazu die Regel, die chen fehlt und die im agent-desktop-Kettenablauf sitzt:
Wenn eine späte Stufe scheitert, nachdem eine frühere Stufe schon gewirkt hat,
wird der Fehler zu "geliefert ungeprüft" hochgestuft. Sonst hält der Aufrufer
eine Aktion für folgenlos, die schon passiert ist.

Genau das ist chens offener Punkt aus dem Hintergrund-Plan (P2): ein gelungener
Knopfdruck wurde als Fehlschlag gemeldet, weil das Urteil nur zwei Werte hatte.

Was chen dafür braucht: ein struct mit zwei Wahrheitswerten oder ein Typ mit
vier Fällen, ein Feld in der act-Zeile, und die Hochstufung an der Stelle, wo
heute die Stufen aufeinander folgen.

Aufwand: geschätzt 80 Zeilen plus Umbau in handleAction.

## 3. Teilbeobachtung ehrlich melden

agent-desktop: eine Beobachtung, die das Budget verbraucht, bevor sie fertig
ist, gilt als Erfolg mit complete: false und truncated: true, jeder
abgeschnittene Knoten trägt subtree_truncated. Ein Drill-down dagegen liefert
einen Fehler statt eines halben Baums, weil er bestehende Bezüge ersetzen
würde.

Der Unterschied zu chen: chens Tiefengrenze beendete früher die ganze Ebene,
und ein tiefer Zweig (Words Menüband) verdeckte den Dokumentkörper. Der Fehler
ist behoben, aber die Bauform, die ihn verhindert, fehlt: bei chen gibt es
keinen Zustand "ich habe aufgehört, und zwar hier".

Was chen dafür braucht: ein Feld am Knoten, das sagt "hier war Schluss", und
eine Meldung über der Ausgabe, die sagt, ob der Baum vollständig ist. Ohne das
sieht eine abgeschnittene Liste wie eine leere Liste aus.

Aufwand: klein, aber es berührt jede Ausgabeform.

## 4. Web-Hüllen überspringen, aber nur bei erkannter Chromium-Abstammung

Web-Oberflächen wickeln Inhalt in Ketten von namenlosen Behältern (UIA Group,
Custom, Pane). Die verbrauchen Tiefe, aber keine Bedeutung. agent-desktop
überspringt sie beim Zählen der logischen Tiefe, sonst unterschätzt eine dichte
Electron-Anwendung ihren erreichbaren Inhalt um eine Größenordnung.

Die wichtige Feinheit: auf Windows nur, wenn die Abstammung als
Chromium/Electron erkannt ist (Fensterklasse Chrome_WidgetWin_1). Ohne dieses
Tor würde dieselbe Leerheitsprüfung die namenlosen Behälter überspringen, mit
denen native Oberflächen voll sind.

Aufwand: klein. Nutzen: hoch bei allem, was im Browser läuft.

## 5. Rückfallebenen als Daten statt als Verzweigung

chen: der Ablauf steht in handleAction als Fluss mit Verzweigungen - Politik
fragen, Vordergrund merken, im Hintergrund zuerst Legacy, Wirkung lesen, sonst
Muster mit Fokuswächter, wieder lesen, zuletzt prüfen, ob das Element weg ist.

agent-desktop: eine Kette aus Stufen. Jede Stufe gibt ein Urteil zurück, nicht
einen Erfolg. Eine kleine Maschine entscheidet, ob die nächste Stufe läuft:
  - nur "nicht geliefert" geht weiter
  - ein echter Fehler bricht ab
  - nach früherer Wirkung wird der Fehler hochgestuft (siehe Punkt 2)
  - jede Stufe schreibt eine Zeile mit ihrem Urteil

Der Gewinn ist nicht Eleganz, sondern Nachvollziehbarkeit: die act-Zeile sagt
dann, welche Stufe wirkte und welche übergangen wurde. Heute steht das nur im
Fließtext der Ausgabe.

Aufwand: mittel, weil die Stufen heute aus den if-Zweigen kommen.

## 6. Leseausgänge in vier Fälle sortieren

agent-desktop sortiert jeden fehlgeschlagenen Lesevorgang, bevor etwas
entscheidet:

  endgültig abwesend   Eigenschaft nicht angeboten, Suche vollständig ohne
                       Treffer, Ankerpfad dauerhaft falsch. Nie wiederholen.
  wiederholbar         Zeitüberschreitung, Fehler, Abbruch. Bis zum Budget
                       wiederholen.
  Element weg          für ein aufgelöstes Ziel: veraltet. Für einen Knoten im
                       Lauf: nur dieser Zweig unvollständig.
  endgültig            Verweigerung oder unbekannter Code. Nach oben durchreichen.

Der Nutzen für chen liegt an einer konkreten Stelle: legacyWait 1500 ms. Wenn
die alte Schicht nicht zurückkommt, weil ein modaler Dialog sie hält, ist das
kein Fehler und keine Wiederholung, sondern ein eigener Fall. chen behandelt ihn
heute schon als eigenen Fall, aber ohne Vokabular, also ohne Prüfung.

## 7. Zeitbudget als Wert durch alle Aufrufe

agent-desktop reicht ein Deadline-Objekt durch jede Funktion, und jede native
Leseoperation prüft es. chen hat Konstanten (confirmationWait, confirmationStep,
legacyWait) und time.After.

In Go ist das mit context.Context machbar, aber es ist ein Umbau quer durch
alle Dateien. Ohne diesen Umbau lassen sich Punkt 3 und 6 nicht ehrlich bauen,
weil "unvollständig" ohne Budget keine Bedeutung hat.

Deshalb steht es hier zuletzt: es ist die Voraussetzung für die Punkte darüber,
aber es bringt allein nichts Sichtbares.

## Was ausdrücklich NICHT übernommen werden sollte

- Der Trait-Zuschnitt in vier Teilen mit über 40 Methoden. Ohne drei Plattformen
  und fremde Aufrufer ist das Buchhaltung.
- Das C-ABI, die Sitzungen auf der Platte, die Trace-Segmente, das
  Cursor-Overlay, das Sperrwerk. chen hat ein eigenes Protokoll (act-Log) und
  eine eigene GUI.
- Die Flächen-Abstraktion in voller Größe. Die Idee lohnt (ein Dialog ist eine
  eigene Fläche mit eigener Identität), der Bau nicht.
- Die Trennwand Kern/Adapter als solches. chen hat eine Ebene; sie
  aufzubrechen ist der teuerste Teil und bringt nur etwas, wenn wirklich eine
  zweite Plattform kommt. Siehe docs/remote-desktop-protokoll-2026-11-13.md.

## Wo die Übertragung nach Go reibt

Klein:
  Traits mit Vorgabe-Implementierung gibt es in Go nicht. Wird eine eingebettete
  Struktur. chen braucht es nicht.
  Enum mit Daten plus Mustervergleich: in Go ein type switch.

Mittel:
  Fehler als Datentyp. agent-desktop trägt Code, Wiederholbarkeit, Vorschlag
  und Details in einem Fehler, und das Fragezeichen reicht ihn durch, ohne dass
  eine Funktion davon wissen muss. In Go ist error ein Interface; jede
  Verpackung verliert die Felder, außer man baut eine eigene Struktur mit
  Unwrap. Machbar, aber es ist der Punkt, an dem Portieren mühsam wird.

Groß:
  Das Zeitbudget (Punkt 7).

## Eine Korrektur an mir selbst

Ich habe in der ersten Sitzung gesagt, den Trait-Zuschnitt nicht zu portieren,
weil chen nur eine Plattform hat. Das gilt nicht mehr, sobald Linux und macOS
dazukommen. Der Befund dahinter bleibt aber: chen ist heute nicht "Windows als
eine Wahl", chen ist Windows. 56 von 57 Go-Dateien tragen //go:build windows,
nur jsonoutput.go ist plattformfrei.

Ein zweiter Adapter wäre also kein Zusatzmodul, sondern ein Umbau am Rückgrat.
Deshalb steht in diesem Memo die Reihenfolge ohne Architekturarbeit, und die
Architekturfrage steht im Remote-Memo, wo sie hingehört.

## Unsicher

- Alle Aufwandsschätzungen. Die Denkarbeit ist geleistet, das Zählen nicht.
- Ob Punkt 1 in chen ohne Umbau der Suchfunktionen einzubauen ist, habe ich
  nicht geprüft.
- Ob chens Lesereihenfolge mit einem gezählten Prädikat zusammenspielt, ist
  offen: die Lesereihenfolge ordnet nach Lage, das Prädikat identifiziert ohne
  Lage. Das sollte sich nicht beißen, ist aber nicht durchdacht.
