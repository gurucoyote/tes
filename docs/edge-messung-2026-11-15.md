# Edge und Electron: Stand der Messung, 15.11.2026

Urteil vorweg: Edge ist gemessen und verhält sich wie Chrome, die Web-Hüllen-Regel
aus Phase 5 greift. Electron ist nicht gemessen, es ist auf diesem Rechner keine
Electron-Anwendung installiert (Martins Angabe, nicht geprüft). Neu und
wichtiger als der Vergleich: ein Edge-Fenster, das noch nie im Vordergrund war,
liefert chen den Seiteninhalt nicht, und chen sagt das nicht.

## Aufbau

Testseite webdepth.html, lokal über python3 -m http.server auf Port 8099
ausgeliefert (kein Schreiben unter /mnt/c). Inhalt: eine Überschrift, acht
verschachtelte Hüllen mit Überschrift, Text und Knopf "Tief-Knopf", daneben ein
flacher Block mit "Flach-Knopf". Dieselbe Seite in Edge (Profil 1) und in Chrome
geöffnet, beide im Hintergrund gelesen, dazu Edge einmal im Vordergrund.

## Ergebnis, gleiche Ausgangslage (beide im Hintergrund)

  Fensterklasse Edge      Chrome_WidgetWin_1  -> classIsChromium greift
  Fensterklasse Chrome    Chrome_WidgetWin_1

  Tiefe   Chrome Knoten / Knopf      Edge Knoten / Knopf
  4       48 / nein                  53 / nein
  6      161 / ja                   190 / ja
  8      161 / ja                   192 / ja
  12     161 / ja                   192 / ja
  20     161 / ja                   192 / ja

Beide erreichen den Knopf auf Ebene acht ab -d 6, beide sättigen danach. Die
Web-Hüllen-Regel arbeitet also in Edge wie in Chrome. Edge hat rund 30 Knoten
mehr: das ist die eigene Browser-Oberfläche (Copilot, Arbeitsbereich, Adressleiste
mit eigenen Unterelementen), nicht die Seite.

Damit ist die offene Grenze "Edge und Electron teilen die Chromium-Klasse, sind
aber nicht gemessen" für Edge geschlossen, für Electron bleibt sie offen.

## Der eigentliche Fund: frisches Edge-Fenster ohne Seiteninhalt

Ablauf, dreimal reproduziert:

  Edge mit --new-window auf die Testseite geöffnet, danach Chrome nach vorn.
  chen read auf das Edge-Fenster: 182 Knoten, Document [id=RootWebArea] ohne
  Kinder, "Tief-Knopf" nicht vorhanden. Drei Wiederholungen, gleiches Ergebnis.
  chen read --text auf dasselbe Fenster: TextPattern des RootWebArea antwortet mit
  HRESULT 0x80040201 (UIA_E_ELEMENTNOTAVAILABLE), also "Element nicht
  verfügbar", nicht "kein Text".

  Zweites Edge-Fenster auf dieselbe Seite, wieder im Hintergrund: 182 Knoten,
  kein Inhalt. Das erste, das schon einmal vorn war: 192 Knoten, Knopf da.

  Dann das nie aktivierte Fenster per chen focus nach vorn: 192 Knoten, Knopf da
  (220 Knoten bei -d 8). Danach wieder Hintergrund: bleibt lesbar.

Ursache ist damit eingegrenzt, aber nicht bewiesen: das Fenster muss einmal im
Vordergrund gewesen sein, dann baut Edge den Barrierefreiheitsbaum der Seite und
behält ihn. Ob es die Aktivierung selbst ist oder das erste Bild danach, ist
"unsicher"; für den Umgang mit chen ist es derselbe Handgriff.

Warum das zählt: chen ist ein Hintergrundleser. Ein Fenster, das nie vorn war,
liefert ihm eine leere Seite, und chen zeigt sie als gewöhnliche Struktur ohne
Inhalt. Wer die Ausgabe liest, hält die Seite für leer. Das ist genau die Sorte
stiller Falschaussage, gegen die Phase 4 und 6 gebaut sind.

Vorschlag, eigener Schritt (gebaut, siehe unten): wenn ein Knoten Document ist,
keine Kinder hat und das Fenster zur Chromium-Klasse gehört, eine Zeile anhängen
- etwa "page not exposed yet: this window has not been in front; bring it up once
and read again". Dazu eine Laufprobe mit einem frisch geöffneten Edge-Fenster.

## Was chen seit dem 15.11.2026 dazu sagt (chen-n75)

Beim Lesen eines Document-Knotens ohne Kinder in einem Chromium-Fenster fragt
chen den Textbereich ab. Antwortet der mit 0x80040201 (Element nicht verfügbar),
hängt chen eine Zeile an. Benanntes Dokument heißt: Seite ist leer. Unbenanntes
heißt: offen, ob leer oder nicht gebaut.

Laufprobe, alles am echten Programm:

  frischer Edge-Prozess, Fenster nach dem Laden nie im Vordergrund
      Document [id=RootWebArea]
        <no page content: either the page is empty or this window has not been
         in front yet, bring it up once and read again>
      Knopf nicht vorhanden, 179 Knoten

  dasselbe Fenster einmal nach vorn geholt
      Hinweis verschwindet, "Tief-Knopf" da, 217 Knoten bei -d 8

  leere Seite (leer.html, Titel "Leer"), Fenster aktiv
      Document "Leer" [id=RootWebArea]
        <the page is empty: this document has no content>

  native Probe (Tree probe), Chrome mit Inhalt
      kein Hinweis, Knotenzahl wie vorher (Tree probe 13 Knoten)

Damit die Unterscheidung: ein gebautes Dokument trägt den Seitentitel, ein
ungebautes nicht. Ist das Dokument benannt und trotzdem ohne Inhalt, ist die
Seite leer; ist es unbenannt, sagt chen beide Möglichkeiten und den Handgriff.

Grenze: der Fehlzustand entsteht nur mit einem frisch gestarteten Edge-Prozess,
dessen Fenster nach dem Laden nie aktiv war. Sobald Edge den Baum einmal gebaut
hat, sind alle Fenster dieses Prozesses lesbar; ein Wiederholen braucht also
einen neuen Edge-Prozess. Ein Neustart stellt die Sitzung wieder her, das hilft
beim Nachstellen.

## Was für die Wiederholung nötig ist

  python3 -m http.server 8099 im Verzeichnis mit webdepth.html
  Edge: "/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe"
        --new-window http://localhost:8099/webdepth.html
  Der Aufruf blockiert im Vordergrund; aus dem Agenten mit background=true
  starten. Chrome genauso über chrome.exe --new-window.

  Ein Fenster nach vorn holen: chen focus "Titelteil". chen focus nimmt kein
  --pick; bei zwei gleichen Titeln vorher eines schließen (chen close --pick N).
