# Plan: chen-GUI im Vordergrund, Fremdprogramm im Hintergrund steuern

Stand: 12.11.2026. Ersetzt den frueheren Entwurf "GUI und Beobachter
gleichzeitig"; der Beobachter ist darin jetzt eine Phase, nicht das Ziel.

Tickets (angelegt 12.11.2026, bd in diesem Verzeichnis):
Epic chen-mrp, Messmatrix chen-hpl (P0), Aktor chen-8x0 (P1), Politik
chen-b3p (P2), Inhalte chen-bsm (P3), Browser chen-bx4 (P3b), GUI-Fernbedienung
chen-p64 (P4), Beobachter chen-f2o (P5). Reihenfolge als Blockierung
eingetragen: P2 haengt an P0; P3, P3b und P5 an P1; P4 an P1, P2, P3, P3b.

## Zielbild

Eine `chen gui`-Anwendung hat den Vordergrund und bleibt dort. Aus ihr heraus
werden Word und Excel gelesen und bedient, ohne dass deren Fenster nach vorn
kommt: Zellen fuellen, Knoepfe druecken, Dialoge beantworten, Ergebnis
zuruecklesen und in der GUI anzeigen. Der Nutzer hoert und tippt in chen, das
andere Programm arbeitet still.

## Warum das nicht dasselbe ist wie "Aktion im Hintergrund"

- Korrektur 12.11.2026 (gemessen, docs/messmatrix-2026-11-12.md): die Politik
  sperrt Hintergrundaktionen NICHT mehr generell. `policy.go:33` kennt
  `stageBackground`, die Aktionsschleife versucht im Hintergrund zuerst die
  Legacy-Schicht, prueft nach und meldet `stage=background`. `chen check`
  zeigt fuer ein verdecktes Ziel "window in front: false" und trotzdem
  "decision: allowed". Der frueher hier behauptete harte Stopp
  (policy.go:86-93) gilt nicht mehr fuer diesen Weg.
- chen setzt den Vordergrund nie selbst. Wenn ein Fenster hochkommt, dann weil
  der Anbieter des Elements es tut, also die Zielanwendung.
- Die Frage ist damit nicht "darf chen im Hintergrund handeln", sondern
  "welches Muster holt bei diesem Programm das Fenster hoch, und woran erkennt
  chen die Wirkung".

## Was gemessen ist (und wo die Notizen sich widersprechen)

Belegt am 10.11.2026:

- LegacyIAccessible.DoDefaultAction wirkt im Hintergrund, ohne den Vordergrund
  zu bewegen: Haken False->True, Zaehler 0->1, Dropdown erschien. Auch Words
  Menueband-Splitbuttons laufen in beide Richtungen ueber diese Schicht.
- Toggle, Invoke und SelectionItem holen bei WinForms ein verdecktes Fenster
  nach vorn.
- WindowPattern.Close holt nie nach vorn.
- `restoreFocus`: SetForegroundWindow wird von Windows verweigert; erst ein
  synthetischer Alt-Tastendruck davor laesst es gelingen, oeffnet aber oft die
  Programmumschaltung.
- Ein minimiertes Fenster liefert oft gar keinen Baum, ein verdecktes schon.
  Die Vorbedingung heisst "sichtbar und nicht minimiert", nicht "vorn".

Widerspruch, der vor dem Bau aufgeloest werden muss:
`references/aktionen-vordergrund.md` sagt "gemessen ist genau ein Fall
(Office NetUIButton)", der Skill-Hauptteil sagt "Toggle/Invoke/SelectionItem
holen WinForms hoch". Beides kann stimmen (verschiedene Anbieter), aber nur
eine Messmatrix je Anwendung klaert es.

Nicht geloest, und das ist der Knackpunkt:

- Words Dokumentkoerper hat kein ValuePattern (nur TextPattern zum Lesen,
  Edit "1-Seiteninhalt" [id=Body]). `--send-text` ist ausdruecklich auf ein
  Fenster beschraenkt, das schon vorn ist. Text in Word im Hintergrund tippen
  geht heute nicht.
- Excel-Zellen sind ueber ValuePattern erreichbar; ob das ohne Hochziehen
  wirkt, ist nicht gemessen.

## Die drei Haende

1. UIA-Muster ohne Fokus (bevorzugt): Toggle, ExpandCollapse, SelectionItem
   ohne TAKEFOCUS, WindowPattern.Close, LegacyIAccessible.DoDefaultAction.
   Lesen und Pruefen laufen ohnehin ohne Fokus.
2. Legacy-Schicht als Rueckfallebene, wo das Muster hochzieht: erst
   DoDefaultAction, Wirkung pruefen, sonst aufgeben.
3. COM fuer Inhalte, die die UI nicht hergibt: Excel-Zellen und Word-Text
   ueber das Anwendungsmodell (chen hat fuer Excel appDispatch/oleutil und
   einen eigenen Word-Befehl). COM braucht weder Fokus noch Vordergrund.

Ausgeschlossen: Tastatur. `--send-text` und jede SendInput-Variante setzen den
Vordergrund voraus und sind mit "chen bleibt vorn" unvereinbar. Fuer Word
heisst das: schreiben ueber COM, nicht ueber Tasten.

## Browser sind ein Sonderfall - und zwar der leichte

chen startet heute schon einen Browser selbst (cmd_browser.go) und spricht
dann mit ihm ueber das DevTools-Protokoll: eigenes Profil, `--app=<url>`,
`--remote-debugging-port=0`, Anschluss ueber `DevToolsActivePort`, dazu
`--force-renderer-accessibility` (ohne das baute Chromium seinen Baum erst auf
Anfrage und die Seite blieb unsichtbar, gemessen 12.11.2026). Das Fenster
bleibt absichtlich ein Top-Level-Fenster, weil Chromium den Seitentree nur
dafuer liefert.

Damit hat der Browser einen Kanal, den Word nicht hat: CDP braucht weder Fokus
noch Vordergrund, kann navigieren, klicken, tippen, Formulare fuellen und
JavaScript auswerten. Das ist der staerkste Hintergrundweg von allen.

Die Grenzen, belegt:

- Chrome ab Version 136 ignoriert `--remote-debugging-port` und
  `--remote-debugging-pipe` fuer das Standard-Datenverzeichnis; ein eigenes
  `--user-data-dir` ist Pflicht (Google-Release-Notes zu Chrome 136,
  developer.chrome.com/blog/remote-debugging-port). Chrome for Testing und
  Chromium sind nicht betroffen.
- Damit ist "Martins laufendes Chrome mit seinen Anmeldungen fernsteuern" der
  harte Fall: der Port oeffnet sich am Standardprofil nicht. Bleibt entweder
  eine Kopie des Profils (ob die Anmeldungen mitkommen, ist UNKNOWN und muss
  gemessen werden) oder Steuerung allein ueber UIA.
- Firefox spricht kein CDP. Nativ UIA ist noch nicht ausgeliefert, bis dahin
  laeuft UIA ueber den MSAA/IA2-Proxy und ist laut Mozilla "somewhat buggy"
  (Bug 1957255, Kommentar des Entwicklers). Firefox bleibt deshalb vorerst
  Lesekanal ueber UIA, nicht Steuerkanal.
- Was CDP nicht sieht, bleibt UIA: Dateiauswahl, Berechtigungsdialoge,
  Downloadleiste, die Browser-Oberflaeche selbst.

Folge fuer den Plan: fuer Browser wird kein UIA-Steuerweg gebaut. Aktionen
laufen ueber CDP, UIA liest und bedient nur die nativen Dialoge.


## Leitplanken

- Die GUI haelt den Vordergrund. Kein `SetForegroundWindow` vor einer Aktion,
  kein `SetFocus` auf Fremdelemente.
- Nach jeder Aktion wird die Wirkung gelesen (Zustand, Wert, Fenstermenge) und
  in der act-Zeile vermerkt: Handle vorher/nachher plus `raised: true|false`.
  Eine Aktion ohne belegte Wirkung gilt als gescheitert.
- Zieht ein Anbieter doch hoch: Fokuswaechter (50 ms) holt chen zurueck, die
  Zeile traegt `raised`, und die Politik lernt daraus. Der Alt-Trick ist die
  letzte Wahl, weil er die Programmumschaltung oeffnet.
- Zwei Wahrheiten: nach einem COM-Schreibvorgang kann die UI abweichen.
  Geprueft wird ueber den Baum, nicht ueber das COM-Objekt allein.
- Ein Fenster zur Zeit: alle Aktionen laufen in einer Warteschlange mit
  Fenster-Sperre. Nicht threadsichere Anbieter (Office, Delphi) haengen sonst.

## Bauform

  T1  main mit walk: GUI, Fokus, goja-VM fuer Skripte.
  T2  eigener STA-Thread mit eigener UIA-Instanz: Beobachter (nur Lesen).
  T3  Aktor-Goroutine: fuehrt die Auftrags-Schlange aus, seriell, mit
      Fenster-Sperre und Nachpruefung.
  T4  COM-Bruecke fuer Excel/Word-Inhalte, threadgebunden wie heute
      (LockOSThread plus Dispatch).

  actChan   GUI -> Aktor: {aktion, ziel, parameter}, mit laufender Nummer.
  resChan   Aktor -> GUI: Ergebnis je Auftrag (Wirkung, raised, Dauer).
  obsChan   Beobachter -> GUI: verdichtete Ereignisse.

Kein COM-Zeiger ueber eine Grenze, nur Daten. Die GUI zeigt je Auftrag eine
Zeile: was, Ziel, Ergebnis, raised ja/nein, Dauer. Keine laufenden Zahlen.

## Phasen

### P0 - Messmatrix (entscheidend, etwa ein halber Tag)

Wegwerf-Programm im Modul (`tmpbg/main.go`), nichts in chen. Fuer jede
Kombination aus Anwendung und Aktion messen: Handle vorher/nachher, Wirkung,
Dauer.

- Anwendungen: Notepad, Word (Dokument), Excel (Mappe), WinForms-Probe
  (buttonprobe), Word-Dialog (bosa_sdm), Excel-Dialog, Chrome (eigenes Profil,
  von chen gestartet), Firefox (nur Lesen).
- Aktionen: Toggle, Invoke/press, SelectionItem, ExpandCollapse,
  LegacyIAccessible.DoDefaultAction, ValuePattern.SetValue auf einer Zelle,
  WindowPattern.Close.
- Browser dazu getrennt: CDP navigieren/tippen (raised erwartet 0), UIA-Klick
  auf einen Link im Seitentree, ValuePattern auf ein Eingabefeld der Seite,
  Dateiauswahldialog oeffnen und per Legacy bedienen, dazu der Versuch, mit
  einer Kopie des echten Profils den Debug-Port zu bekommen.
- Je Zeile: raised (0/1), Wirkung (0/1), Dauer.

Diese Tabelle speist die Politik. Ohne sie ist jede weitere Phase Raten.

Gate: Tabelle schriftlich, Office ohne Haenger, Messprogramm danach geloescht.

### P1 - Aktor mit Auftrags-Schlange

- Auftraege seriell, je Fenster gesperrt, Ergebnis mit Nummer zurueck.
- Abbruch zwischen zwei Auftraegen; eine laufende Aktion laeuft zu Ende (UIA
  mitten im Aufruf abzubrechen ist nicht moeglich).

Gate: zwei Auftraege hintereinander, GUI bleibt bedienbar, Ergebniszeilen
stimmen.

### P2 - Politikebene background und ehrliche act-Zeile

- Die Stufe `background` gibt es schon (policy.go:33). Zu tun ist der Rest:
  Freigabe je Muster aus der Messmatrix statt pauschalem `--yes`, ein
  `raised`-Vermerk in der act-Zeile und der Fokuswaechter von 250 auf 50 ms.
- Das Urteil nach der Aktion braucht drei Werte statt zwei (confirmed,
  refuted, unverifiable), sonst meldet chen eine gelungene Knopf-Aktion als
  Fehlschlag (gemessen, Ticket chen-9qs).
- act-Zeile mit `raised` und Handle vorher/nachher; restoreFocus nur nach
  belegtem Hochzieher.

Gate: Laufprobe gegen Notepad und Word, chen bleibt vorn, Log zeigt raised=nein.

Erledigt 12.11.2026 (Ticket chen-b3p, Commit cf3c471): `backgroundRelease` in
policy.go nennt die Muster, die im Hintergrund ohne `--yes` handeln duerfen,
jeweils mit Messbeleg; der Fokuswaechter hat jetzt 400 ms Deckel und 50 ms Takt;
die act-Zeile und die CLI geben `raised` aus. chen-fif ist geschlossen: ein Fensterwechsel zaehlt nur bei verschwundenem Fenster
oder Dialog des Zielprogramms, negativ und positiv gemessen.

### P3 - Inhalte schreiben

- Excel: Zelle per ValuePattern versuchen und Wirkung lesen; wenn es hochzieht
  oder scheitert, ueber COM.
- Word: Text ausschliesslich ueber COM (Bereich, Suchen/Ersetzen, Einfuegen),
  danach im Baum gegenpruefen.
- Kein Tastaturweg in diesem Modus, auch nicht als Ausnahme.

Gate: eine Zelle und ein Absatz geschrieben, beide Programme blieben hinten,
Gegenprobe im Baum.

### P3b - Browser ueber CDP

- Der vorhandene Browser-Weg (cmd_browser.go) wird um Auftraege erweitert:
  navigieren, Element anklicken (Selektor), tippen, Wert lesen, JavaScript.
- Ein Dialog, den CDP nicht sieht (Dateiauswahl, Berechtigung), laeuft ueber
  UIA und Legacy, mit Nachpruefung.
- Firefox bleibt aussen vor (entschieden 13.11.2026): kein eigenes Ticket, kein
  eigener Weg. Wenn Firefox je gesteuert wird, dann der Build aus Playwright -
  der verhaelt sich ueber CDP wie Chrome, also derselbe Weg wie dort.

Gate: eine Seite oeffnen, in ein Feld schreiben, Knopf druecken, Ergebnis
lesen - chen bleibt vorn, `raised: 0` in jeder Zeile.

### P4 - GUI als Fernbedienung

- Zielauswahl aus der Fensterliste, Auftrag formulieren (Aktion plus Feld),
  Ergebniszeile, Verlauf.
- Anzeige nur bei Ereignissen, keine Live-Zahlen.

Nachtrag 13.11.2026: mit dem Takt (chen-3lf, tick und onEvent) sind laufende
Anzeigen technisch möglich. "Keine Live-Zahlen" ist damit keine Grenze der GUI
mehr, sondern eine Gestaltungsfrage - entschieden ist sie noch nicht. Fuer
Martin gilt weiter, was er am 12.11. sagte: keine Anzeige, die endlos Zahlen
vorliest.

Gate: mit NVDA bedienbar, ein Auftrag ohne Maus, Leertaste und NVDA-Aktivieren
wie bisher.

### P5 - Beobachter (die frueher gestellte Frage)

- Eigener STA-Thread, eigene UIA-Instanz, verdichtete Ereignisse in die GUI:
  "in Excel ist ein Dialog aufgegangen", "Zelle B7 ist jetzt 42".
- Damit ist die Nachbarschaftswache da, ohne dass die Steuerung darauf wartet.

Gate: Ereignisse erscheinen, GUI bleibt vorn und fluessig.

### P6 - optional: Skripte

- Zweite goja-VM fuer Ablaeufe ("Zellen A1..A10 aus CSV fuelen"), nur ueber
  die Auftrags-Schlange, nie direkt auf COM.

## Risiken und Gegenmittel

- Anbieter zieht hoch (belegt bei Office-Dialogen): Fokuswaechter und
  raised-Vermerk; solche Aktionen brauchen `--yes` oder einen anderen Weg.
- Alt-Trick oeffnet die Programmumschaltung: nur als letzte Wahl, Nebenwirkung
  in der GUI anzeigen.
- Minimiertes Ziel liefert keinen Baum: vor dem Auftrag pruefen und in der GUI
  sagen, statt still zu scheitern.
- Excel im geschuetzten Ansichtsmodus (Datei ueber Netzwerkpfad): Zellen nicht
  lesbar, "Bearbeitung aktivieren" ist selbst eine Aktion.
- Word-Dialoge sind Kindfenster (bosa_sdm_*): Ziele ueber ihren Baum ansprechen,
  nicht ueber die Fensterliste.
- COM und UI koennen auseinanderlaufen: nach dem Schreiben im Baum pruefen.
- Aktor und Beobachter teilen die Fenster-Sperre, sonst lesen und schreiben
  zwei Threads dieselbe Anwendung.
- Messen gegen die Basis: Startzeit ueber \\wsl.localhost schwankt (412 bis
  748 ms in derselben Minute).

## Offene Fragen (Vorschlag, durch den Bau am 12.11.2026 beantwortet)

1. Welche zwei bis drei Handgriffe sollen zuerst gehen?
   Vorschlag: Excel-Zelle schreiben, Word-Absatz anhaengen, Dialogknopf
   druecken. Das deckt den Alltag und alle drei Haende ab.
2. Ist "in Word tippen wie ein Mensch" noetig, oder reicht COM?
   Vorschlag: COM reicht; Tastatur bleibt ausgeschlossen.
3. Bei einem Hochzieher automatisch zurueckholen oder den Auftrag verweigern?
   Vorschlag: zurueckholen und vermerken, verweigern nur mit `--strict`.
4. Braucht die GUI den Beobachter von Anfang an, oder reicht die Nachpruefung
   nach jeder Aktion?
   Vorschlag: Nachpruefung zuerst, Beobachter in P5.
5. Browser: eigenes Profil oder dein laufendes Chrome mit Anmeldungen?
   ENTSCHIEDEN 12.11.2026: eigenstaendiges Profil. chen startet den Browser
   selbst und steuert ihn ueber CDP; das echte Profil ist damit kein Thema
   mehr. `--profile` bleibt als Schalter, um ein anderes Verzeichnis zu
   waehlen (z.B. eines mit gespeicherten Anmeldungen fuer eine bestimmte
   Seite), aber nie das laufende Standardprofil.

## Vorgeschlagene Tickets (alle angelegt und am 12.11.2026 geschlossen)

- chen-xxx P0: Messmatrix Hintergrundaktionen (Wegwerf-Programm, Tabelle).
- chen-xxx P1: Aktor mit Auftrags-Schlange und Fenster-Sperre.
- chen-xxx P2: Politikebene background, act-Zeile mit raised, Waechter 50 ms.
- chen-xxx P3: Excel-Zelle und Word-Absatz schreiben, Gegenprobe im Baum.
- chen-xxx P3b: Browser-Auftraege ueber CDP (navigieren, klicken, tippen,
  lesen), native Dialoge ueber UIA.
- chen-xxx P4: GUI als Fernbedienung (Ziel, Auftrag, Ergebniszeile).
- chen-xxx P5: Beobachter-Thread mit verdichteten Ereignissen.

Reihenfolge nach Nutzen: P0, P1, P2, P3, P4, P5. P0 zuerst, weil jede weitere
Entscheidung auf ihrer Tabelle steht.
