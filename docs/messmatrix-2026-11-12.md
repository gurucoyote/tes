# Messmatrix: was zieht ein Fenster nach vorn

Stand 12.11.2026, Ticket chen-hpl. Gemessen mit dem gebauten `chen32.exe` aus
diesem Verzeichnis, nicht mit einem Nachbau.

## Verfahren

- Vordergrund gehalten von einem fremden Fenster (Windows Terminal,
  Handle 0x1904cc), Ziel jeweils verdeckt dahinter.
- Vor und nach jeder Aktion den Vordergrund gelesen (`chen focused`) und das
  Ziel gelesen (`chen read`), um die Wirkung unabhaengig von chens eigener
  Meldung zu pruefen.
- Aktionen mit `--yes`, weil die Politik sie sonst verweigert.
- Aufgeraeumt: Buttonprobe und Notepad geschlossen, kein Prozess offen.

## Ergebnis, gemessen

| Anwendung | Element | Aktion | Weg | raised | Wirkung | chens Urteil | richtig? |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Buttonprobe (WinForms) | Testhaken | toggle | Legacy-Schicht | 0 | ja, off->on und on->off | confirmed | ja |
| Buttonprobe | Knopf "Zaehlen" | press | Legacy-Schicht | 0 | ja, Zaehler 0->1 | not confirmed | NEIN |
| Buttonprobe | Knopf "Loeschen" | default | Legacy-Schicht | 0 | ja, Zaehler 1->0 | not confirmed | NEIN |
| Buttonprobe | Fenster | close | WindowPattern.Close | 0 | ja, Fenster weg | confirmed | ja |
| Notepad (Win11) | Document "Text-Editor" | type (ValuePattern) | Wert setzen | 0 | ja, 15 Zeichen, Titel bekommt "*" | confirmed | ja |
| Notepad | Fenster | close | WindowPattern.Close | 0 | ja, Fenster weg | confirmed | ja |
| Word 2016 | Edit "1-Seiteninhalt" (Body) | type | keiner, kein ValuePattern | - | verweigert | refused (by design) | ja, so gewollt |
| Word 2016 | Menueband "Rueckgaengig" | press | Legacy-Schicht | 1 (erster Lauf), 0 (zweiter) | keine lesbare Wirkung | unverifiable, einmal falsch "confirmed" | nein, siehe unten |
| Excel 2016 | Startbildschirm "Neu" | press | Legacy-Schicht | 0 | keine lesbare Wirkung | unverifiable | offen |
| Excel 2016 | Startbildschirm "Leere Arbeitsmappe" | select | Legacy-Schicht | 0 (Waechter hob es kurz auf) | Auswahl blieb, keine Mappe | refuted | offen |
| Excel 2016 | Startbildschirm "Leere Arbeitsmappe" | default | Legacy-Schicht | 0 | keine Mappe geoeffnet | unverifiable | offen |
| Excel 2016 | Zelle A1 (DataItem) | type (ValuePattern) | Wert setzen | 1 | ja, 2 Zeichen zurueckgelesen | confirmed | ja, aber mit Hochziehen |

Befund zu Excel: ValuePattern.SetValue schreibt in die Zelle und wird
zurueckgelesen, holt aber das Fenster nach vorn (Vordergrund danach Excel,
Klasse EXCEL7). Im Codepfad von `type` steckt kein SetFocus - das Hochziehen
kommt von Excel selbst, weil die Zelle aktiv wird. Fuer die Hintergrundsteuerung
heisst das: Zellen ueber COM schreiben (ohne Fokus), nicht ueber ValuePattern.
Die Testmappe lag als CSV ueber \\wsl.localhost, Excel hat sie ohne
geschuetzten Modus geoeffnet.

## Browser (gemessen 12.11.2026, 20:28)

| Anwendung | Element | Aktion | Weg | raised | Wirkung | Urteil | richtig? |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Chrome, chen-eigenes Profil | Start von `chen browser --toolbar` | - | - | 0 | Fenster da, Seite als Document/RootWebArea lesbar | - | ja |
| Chrome | Knopf "Neu laden" in chens Leiste | Legacy + CDP | 0 | nicht lesbar | unverifiable | offen |
| Chrome | Adresse tippen und "Oeffnen" | ValuePattern + CDP | 0 fuer Chrome; chens eigene Leiste kam nach vorn | ja, Fenstertitel wechselte auf "Internet Assigned Numbers Authority", gleicher Browserprozess | confirmed | ja |
| Firefox | Fenstertitel und Seite | UIA ueber MSAA-Proxy | 0 | NEIN: kein RootWebArea, kein Seiteninhalt (353 Knoten, nur Tabs, Menues, Panels) | nicht lesbar | nein |

Was das fuer Browser heisst:

- Der CDP-Weg ist der einzige, der ohne Vordergrund navigiert. Chrome bleibt
  hinten, nur chens eigene Leiste kam einmal nach vorn (harmlos, aber es ist
  ein Fokuswechsel, den der Waechter sehen muss).
- Chrome liefert chen den Seitenbaum, Firefox nicht. Firefox faellt als
  Lesequelle fuer den Plan aus, nicht nur als Steuerweg. Wer Firefox lesen
  will, braucht einen anderen Weg (Marionette/WebDriver oder das Warten auf
  Mozillas natives UIA).


read: raised 0 heisst, der Vordergrund war vorher und nachher derselbe. Seit dem
Umbau zaehlt zusaetzlich, ob der Fokuswaechter eingreifen musste: der Word-Lauf
zeigt, dass ein Knopf das Fenster sehr wohl nach vorn holen kann, ohne dass ein
Vorher-Nachher-Vergleich es sieht.

raised 0 heisst: der Vordergrund blieb beim Terminal, Handle vorher und nachher
gleich. Beim Word-Knopf war das im ersten Lauf falsch - der Waechter hat den
Fokus zurueckgeholt, und der Vorher-Nachher-Vergleich sah es nicht. Der Aktor
meldet raised jetzt auch dann, wenn der Waechter eingreifen musste.

## Befund, der wichtiger ist als die Tabelle

Knopf-Aktionen im Hintergrund wirken ueber die Legacy-Schicht, werden aber als
"not confirmed" gemeldet. Grund: der Zustandsvergleich nach der Aktion
vergleicht die Fenstermenge und kann einen Knopf nicht lesen; der Zaehler der
Probe ging trotzdem von 0 auf 1 und von 1 auf 0. Wer sich auf das Urteil
verlaesst, haelt eine gelungene Aktion fuer gescheitert. Repro:

    powershell -File scripts/windows-probes/buttonprobe.ps1   # im Hintergrund
    ./chen32.exe press "Zählen" --in Buttonprobe --yes
    ./chen32.exe read Buttonprobe --depth 2      # Zaehler steht auf 1

Das ist ein eigener Fehler, nicht Teil der Messmatrix.

## Was die Politik heute schon kann (Befund am Code)

Der Plan ging davon aus, dass die Politik Hintergrundaktionen generell sperrt.
Das stimmt nicht mehr: `policy.go:33` kennt `stageBackground`, und die
Aktionsschleife versucht im Hintergrund zuerst die Legacy-Schicht, prueft nach
und meldet `stage=background`. `chen check` zeigt fuer ein verdecktes Ziel
"window in front: false" und trotzdem "decision: allowed".

Damit ist der Umbau in chen-b3p kleiner als geplant: es fehlt nicht die Stufe,
sondern (a) die Freigabe je Muster aus dieser Tabelle, (b) ein `raised`-Vermerk
in der act-Zeile, (c) der Fokuswaechter von 50 ms.

## Auftraege an den Browser (gemessen 12.11.2026, 21:10)

| Auftrag | Aufruf | raised | Wirkung | Zeit |
| --- | --- | --- | --- | --- |
| text | `{"action":"text"}` | 0 | Seitentext, 1301 Zeichen | 29 ms |
| navigate | `{"action":"navigate","element":"https://www.iana.org"}` | 0 | Adresse gewechselt | 489 ms |
| click | `{"action":"click","element":"Learn more"}` | 0 | Knopf geklickt | 3-10 ms |
| type | `{"action":"type","element":"#q","value":"hallo"}` | 0 | Feld haelt den Text | 9 ms |

Der Browser laeuft mit einem festen Profil (`%TEMP%\chen-browser-profile`), weil
der Aktor den Debug-Port nur dort findet. Nebenwirkung: nur ein chen-Browser
gleichzeitig. Firefox faellt aus: kein CDP, kein Seiteninhalt im Baum.

## Schreiben ueber COM (gemessen 12.11.2026, 20:58)

| Anwendung | Aktion | Weg | raised | Wirkung | Urteil |
| --- | --- | --- | --- | --- | --- |
| Excel | `chen excel --set A1=42` | COM, Range.Value | 0 | ja, zurueckgelesen "42" | confirmed |
| Word | `chen word --append "Text"` | COM, Range.InsertAfter | 0 | ja, Text im Dokument gefunden | confirmed |

Damit ist der UIA-Weg fuer Zellen (ValuePattern, zieht hoch) ersetzt. Testdateien
waren Kopien unter ~/.hermes/cache/scratch, ueber \\wsl.localhost geoeffnet und
ohne Speichern geschlossen.

## Vollstaendig

Alle Zeilen aus dem Ticket sind gemessen (Stand 12.11.2026, 20:28): WinForms,
Notepad, Word, Excel, Chrome, Firefox. Offen bleibt nur die Dauer je Aktion;
`chen latency` misst Baumlaeufe, nicht Aktionen, und der Aktor liefert `ms`
inzwischen selbst (1354 ms fuer einen Haken, 2674 ms fuer einen Knopf - die
Zeit steckt im Fokuswaechter, der bis zu 800 ms wartet).

## Beobachter (gemessen 12.11.2026, 21:42)

Der Beobachter liest die Fensterliste ueber user32, nicht ueber UIA. Das ist
keine Geschmacksfrage, sondern gemessen:

| Frage | UIA | user32 |
| --- | --- | --- |
| Dauer je Runde ueber alle Fenster | 3-4 s | unter 1 ms |
| Dialog aufgegangen bis Ereignis | bis 13 s | eine Runde (0,5 s) |
| Fenster geschlossen bis Ereignis | kam nicht an | 1-2 s |
| Ueber einen haengenden Zielprozess | blockiert (chen-blk) | unberuehrt |

Gemessener Lauf: `chen observe --debug --interval 500ms`, Dialog aufgegangen
21:42:19, geschlossen per `chen press OK` (confirmed "window gone") 21:42:31,
verschwunden gemeldet 21:42:32.

In `chen gui` erscheint dasselbe als Zeile unter dem Inhalt des Skripts,
neueste zuerst, hoechstens vier Zeilen, gedrosselt (gleiches Ereignis je Fenster
5 s einmal, hoechstens eins je 300 ms). Gemessen am Skriptfenster: "21:45:49
dialog Pruefdialog11", nach dem Schliessen "21:46:02 vanished Pruefdialog11",
ausgelesen mit `chen read "chen Fernbedienung"`.

Grenzen: nur sichtbare Fenster mit Titel werden gemeldet. Ereignisse, die
schneller kommen als die Drosselung erlaubt, fallen weg - fuer eine Anzeige
richtig, fuer ein Protokoll zu grob.

## Abnahme des Epics (gemessen 12.11.2026, 22:08)

Ein Skriptfenster, ein Knopf, drei Auftraege - und das Fenster bleibt vorn.

| Auftrag | Weg | raised | Dauer | Urteil |
| --- | --- | --- | --- | --- |
| word-append (Text ans Dokumentende) | COM, Range.InsertAfter | false | 177 ms | confirmed, Rueckleseprobe aus Content.Text |
| navigate https://example.com | CDP, Runtime.evaluate | false | 186 ms | confirmed |
| text (Seitentext lesen) | CDP | false | 6 ms | confirmed, 1301 Zeichen |

Vordergrund vorher und nachher: Windows Terminal. Kein Fenster kam nach vorn.
Die beiden neuen Auftraege stehen in officeorder.go und werden wie die
Browser-Auftraege im Aktor abgewickelt, sind also auch aus der GUI erreichbar.

Grenze aus dem Lauf: ein Word, das sich nicht schliessen laesst, blieb danach
offen - chen close meldete "not confirmed", COM Quit(0) half nicht, WINWORD
liess sich nur mit einem harten Abbruch beenden.

## Fenstervergleich nach der Umstellung (gemessen 12.11.2026, 22:26)

`windowSet` liest die Fensterliste jetzt ueber user32 (derselbe Weg wie der
Beobachter), nicht mehr ueber den UIA-Baum. Grund: der UIA-Lauf bricht beim
ersten Anbieter ab, der nicht antwortet, und die kurze Restliste sah dann aus
wie "alles verschwunden" (chen-uqz). Eine leere Liste gilt jetzt als "keine
Messung".

| Probe | Urteil |
| --- | --- |
| press "Fertig" auf der Buttonprobe | confirmed "window gone: Buttonprobe" |
| press "Dialog" auf der Buttonprobe | confirmed "dialog opened via legacy layer: Dialogprobe", 2970 ms |
| Mehrfach-Verschwinden | trat nicht mehr auf |

Grenze: der urspruengliche Aussetzer liess sich nicht auf Zuruf nachstellen; er
trat einmal beim Schliessen von Word auf. Behoben ist der Mechanismus, der ihn
erzeugte, nicht ein abgefangener Einzelfall.

## Tastatur im GUI-Fenster (gemessen 12.11.2026, 22:47)

Enter drueckte den fokussierten Knopf nicht, Leertaste schon. Ursache: walk gibt
jede Taste zuerst an IsDialogMessage, und das fragt ein Hauptfenster nach seinem
Standardknopf (DM_GETDEFID), bekommt 0 und verwirft Enter.

Loesung: Enter als Tastenkuerzel einer walk.Action. walk prueft Kuerzel vor
IsDialogMessage, die Aktion drueckt dann den Knopf mit dem Fokus (BM_CLICK).

| Frage | Ergebnis |
| --- | --- |
| Aktion angelegt | installed: visible=true enabled=true |
| Enter erreicht die Aktion | triggered: focus=0x9308d4 class="Button" |
| Wirkung | Skript meldet "Zweiter gedrueckt", also den Knopf mit Fokus |
| Leertaste | unveraendert |

Verworfen: WH_GETMESSAGE-Hook (sah keinen einzigen Tastendruck) und das
Beantworten von DM_GETDEFID (ohne Wirkung).

Messwerkzeug dafuer: `chen focus <Titel>` holt ein Fenster wirklich nach vorn.
Windows verweigert das Hochholen aus einem Hintergrundprozess, ohne diesen
Umweg ist keine Tastaturmessung moeglich. Das Probefenster steht dabei wirklich
im Vordergrund - Martin vorher ansagen.

Nebenbefund: solange ein Programm aus einem Pfad laeuft, sieht WSL einen neuen
Build an diesem Pfad nicht. Der alte Stand laeuft weiter, ohne Fehlermeldung.
Messlaeufe deshalb aus einer frischen Kopie starten.
