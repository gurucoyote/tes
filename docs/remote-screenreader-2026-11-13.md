# Remote-Screenreader: fremde Desktops wie eine Sprachausgabe

Stand: 13. November 2026. Bezug: docs/remote-desktop-protokoll-2026-11-13.md.

Das ist das weitest gedachte Stück der Diskussion und ausdrücklich ein
Gedankengang, kein Plan. Es beschreibt, was chen wäre, wenn es nicht nur ein
Werkzeug zum Lesen und Drücken ist, sondern die fremde Oberfläche zu Martin
überträgt.

## Zuerst die Einordnung

Was hier beschrieben wird, ist kein Screenreader über ein Netz. Es ist ein
Anbieter für fremde Desktops: chen holt die Bedienungshilfen eines anderen
Systems herüber und macht sie hier zugänglich.

Der Transport ist der kleinste Teil. Das Protokoll ist in einer Woche entworfen.
Die Fragen dahinter sind: was wird übertragen, in welcher Form, und was wird
weggelassen.

"Remote" ist dabei relativ. Ein Container ohne Bildschirm ist fern. Ein
WSLg-Programm auf demselben Bildschirm ist auch fern, obwohl er es sieht. Ein
fremder Mac ist fern und von jemand anderem besucht. Diese drei Fälle
unterscheiden sich nicht im Transport, sondern in der Politik.

## Der harte Befund: das Ereignis-Vokabular fehlt eine Ebene

Der Ereigniskatalog von agent-desktop hat sieben Arten: Fenster geöffnet,
Fenster geschlossen, Programm gestartet, Programm beendet, Fensterfokus
gewechselt, Fläche erschienen, Fläche verschwunden.

Alle sieben liegen auf Fenster- oder Flächenebene. Für einen Screenreader fehlt
alles innerhalb des Fensters:

  Fokuswechsel im Dokument
  Schreibmarke und ihre Lage
  eingefügter oder gelöschter Text
  Auswahl
  Namensänderung eines Elements
  Wertänderung
  geänderte Kinder
  Live-Regionen

Erzeugt werden die sieben nicht von der Plattform, sondern durch Vergleich
zweier Zustandsaufnahmen. Es gibt eine Naht für einen Weckdienst, aber ohne
Abonnement läuft es auf begrenztem Abfragen.

Die Ereignisse, die ein Screenreader braucht, gibt es auf jeder Plattform, nur
nicht in dieser Bibliothek:
- Linux: AT-SPI schickt sie als D-Bus-Signale (Zustandswechsel, Fokus,
  Textänderung, Eigenschaftsänderung, Kinder geändert).
- macOS: ein Beobachter mit Benachrichtigungen für Fokus, Wert, Auswahl,
  Layout.
- Windows: UIA-Ereignishandler, und die hat chen schon (events.go, mit
  Warteschlange und einem Zähler für verworfene Ereignisse).

Folge für den Wirt: er braucht zwei Dinge, nicht eins. Die Bibliothek für "lies
diesen Baum" und "handle auf diesem Element". Und einen eigenen Ereigniskanal
direkt an die Plattform für "was hat sich gerade geändert".

Das ist mehr Arbeit als das Protokoll, und es ist der eigentliche Aufwand.

## Die eine Architekturregel, die alles entscheidet

Niemals synchron über das Netz vermitteln.

Nicht: der Screenreader fragt nach dem Namen eines Elements, chen fragt im
Container nach, chen antwortet. Das fühlt sich bei jedem Tastendruck nach
Netzverzögerung an, und ein einzelner hängender D-Bus-Aufruf friert die
Sprachausgabe ein.

Sondern: chen hält ein lokales Schattenmodell des fremden Fensters, aktualisiert
es aus dem Ereignisstrom und beantwortet alle Fragen aus dem Schatten. Das Netz
trägt nur Änderungen und Aktionen.

Genau so macht es Windows Remotedesktop, und aus demselben Grund.

Daraus folgt: eingehende Ereignisse müssen zusammengefasst werden, und der
letzte Zustand gewinnt. Ein Screenreader darf nie einen überholten Zwischenstand
vorlesen.

Hier zahlt sich die Arbeit vom 13.11.2026 aus. Der Fehler mit condense, der
Ereignisse verworfen hat, und die Warteschlange mit dem Zähler für Verworfene -
das ist genau die Regel, die ein Remote-Protokoll braucht. Sie ist schon einmal
bezahlt.

## Drei Produkte, die man verwechseln kann

Erstens: chen spricht.
  chen entscheidet, was gesagt wird, und schickt fertige Sätze über die Leitung
  oder lässt sie hier sprechen. Klein, sofort nützlich. Nach meinem Wissen ist
  das der Weg, den die NVDA-Erweiterung für entfernte Sitzungen gegangen ist:
  übertragen werden Sprache und Braille, nicht der Baum. Ich habe das nicht
  nachgeprüft. Der Grund leuchtet aber ein: ein Baum ist teuer, und die
  Ausführlichkeit beim Empfänger ist eine andere.

Zweitens: chen liefert den Baum, und Martin bedient den fremden Desktop mit
seinen eigenen Befehlen.
  Dafür müsste chen sich gegenüber NVDA als Anbieter ausgeben. Das ist der
  größte Gewinn, weil zwanzig Jahre NVDA-Bedienung erhalten bleiben:
  Sprachauswahl, Ausführlichkeit, Braille, Tastenkürzel. Der Preis: die
  Schnittstelle ist COM-basiert und aus Go unfreundlich, und NVDA ruft sie
  synchron auf. Deshalb ist das Schattenmodell dort Pflicht und nicht Kür.

Drittens: chen wird ein eigener Screenreader.
  Sprache, Unterbrechung, Fokusmodell, Tastatur, Braille, Einstellungen. Das
  sind Jahre. Der Grund, warum NVDA groß ist, ist nicht der Baum, es ist die
  Frage, was man NICHT sagt.

Empfehlung: eins, dann zwei. Drei nur, wenn eins und zwei nicht zufrieden
stellen.

## Was chen hier plötzlich zur Kernkompetenz macht

Die Lesereihenfolge.
  Die Regel für den Word-Dialog - Spalten nach Überlappung, Tabelle zeilenweise,
  breite Elemente nach eigener Position, acht Pixel Toleranz - ist genau das,
  was ein Screenreader für fremde Oberflächen braucht, deren Baumreihenfolge
  Müll ist. agent-desktop hat das nicht. Bei einem Qt-Dialog unter Linux steht
  dasselbe Problem wie damals bei Word, nur schlimmer.

Das Urteilen, was man nicht sagt.
  chen meldet "nicht bestätigt" statt Erfolg zu behaupten, verweigert bei
  Geheimfeldern, sagt "unbestätigt, weil innen nichts sichtbar wird". Das ist
  die Tugend, an der Screenreader am häufigsten scheitern: zu viel reden.

Die deutschen Sätze.
  "Kontrolle: bestätigt - aus -> an" ist besser als jeder Baum.

Das Zusammenfassen von Ereignissen.
  Siehe oben. Am 13.11. einmal bezahlt.

## Das Protokoll braucht eine Priorität

Sprachausgabe ist keine Warteschlange gleicher Posten. Ein Fokuswechsel
unterbricht, eine Statusmeldung wartet.

Wenn die Priorität nicht im Rahmen steht, erfindet chen später Notregeln, und
die kämpfen gegeneinander. Ein Feld mit drei Stufen reicht: unterbricht, spricht
als Nächstes, spricht wenn Zeit ist.

## Drei Charaktere des Endpunkts

Wie im Remote-Memo, hier mit anderer Folge:

  attended-here        Martins Rechner oder ein WSLg-Programm. Fokus, Eingabe
                       und Ausführlichkeit wie heute.
  attended-elsewhere   fremder Mac, jemand anderes sieht es. Fokus und Eingabe
                       nur mit Vorsicht, weil ein Fensterhochziehen dort einem
                       anderen Menschen den Blick nimmt.
  unattended           Container ohne Bildschirm. Kein Blick zu verlieren, dafür
                       ist nichts zu sehen: Ausgaben sind dann Berichte, keine
                       Live-Sprache.

## Der billige erste Schritt: ein Fensterspiegel

Kein Screenreader. Ein Spiegel.

chen holt im Sekundentakt den Baum des aktiven Fensters vom Wirt, vergleicht ihn
mit dem letzten Stand und sagt, was sich geändert hat: Fokus gewandert, Text
dazugekommen, Dialog aufgegangen. Kein Ereigniskanal, kein strenges
Schattenmodell, nur ein Vergleich.

Das ist in Tagen zu haben. Es prüft Transport, Zusammenfassen und
Lesereihenfolge an einem echten fremden Programm, und Martin hört sofort, ob
sich die Sache richtig anfühlt.

Fühlt es sich falsch an, ist wenig verloren. Fühlt es sich richtig an, ist es
die Grundlage für alles Weitere.

Was ich dabei NICHT zuerst bauen würde: den Ereigniskanal. Er ist der teuerste
Teil, und sein Nutzen lässt sich erst beurteilen, wenn der Spiegel gehört wurde.

## Zum Umfang, ohne Beschönigung

NVDA gibt es seit 2006 und ist groß. Nicht wegen des Baums, sondern wegen
Ausführlichkeit, Unterbrechung, Braille, Tastatur, Einstellungen und der
Fähigkeit, in fremden Anwendungen das Richtige zu sagen.

Ein Anbieter, der einen fremden Baum an den vorhandenen Screenreader reicht, ist
Wochen bis wenige Monate. Ein eigener Screenreader ist Jahre.

Bis Stufe 3 dieser Idee würde ich nicht planen.

## Unsicher

- Ob NVDA mit einem selbstgebauten Anbieter, der aus einem Schattenmodell
  antwortet, gut zusammenarbeitet. Dass es technisch geht, weiß ich. Gemessen
  habe ich nichts; das gehört an einen Wegwerf-Anbieter, bevor etwas versprochen
  wird.
- Ob ich mich richtig erinnere, dass die NVDA-Erweiterung für entfernte
  Sitzungen Sprache und Braille überträgt statt des Baums. Nicht nachgeprüft.
- Wie viel Verzögerung ein Schattenmodell im Sekundentakt für Sprache noch
  verträgt. Nicht gemessen.
- Ob chens Lesereihenfolge auf einem fremden Baum ohne verlässliche Bildschirm-
  lage überhaupt greift. Auf einem Container ohne Bildschirm gibt es keine Lage.
  Dann müsste die Lesereihenfolge aus der Baumordnung kommen, und die ist bei
  Qt und GTK4 oft schlecht. Das ist der schwächste Punkt der ganzen Idee.
