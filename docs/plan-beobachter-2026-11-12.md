# Plan: GUI und Beobachter gleichzeitig

Stand: 12.11.2026. Frage: waehrend `chen gui` laeuft, sollen andere Fenster
beobachtet werden, und beide Seiten sollen miteinander reden (Messwerte in die
GUI, Steuerung aus der GUI).

## Ausgangslage (gemessen im Code)

- `prepareUIA` (root.go:144) macht `LockOSThread`, `CoInitializeEx` als STA und
  legt EIN globales UIA-Objekt an.
- `mw.Run()` (gui_build.go:130) belegt genau diesen Thread mit der
  Fensterschleife von walk.
- `gui` traegt `noUIA` (cmd_gui.go:27). Im GUI-Prozess wird COM also heute
  GAR NICHT initialisiert: es gibt dort kein `uiaAuto`, die GUI laeuft ohne
  Baumabruf. Das ist die gute Nachricht - es gibt keinen Altbestand, der
  umgebaut werden muss, nur einen neuen Thread, der sich selbst initialisiert.
- Skript-Rueckrufe laufen auf dem UI-Thread, `onClose` benutzt bereits
  `mw.Synchronize`.
- `events` und `watch` sind eigene Prozesse. Der Ereignisstrom daraus ist
  erprobt (Handler auf COM-Threads, `drain()` auf dem Hauptthread, `eventMu`).

## Entscheidungen (Vorschlag, mit Begruendung)

1. Eigener STA-Thread fuer den Beobachter, mit eigener
   `wa.NewUIAutomation`-Instanz. COM-Objekte gehoeren dem Thread, der sie
   angelegt hat; das globale `uiaAuto` aus einem zweiten Thread zu benutzen ist
   der Fehler, den dieser Plan vermeidet.
2. Keine COM-Zeiger ueber die Threadgrenze. Der Beobachter schickt nur Daten:
   Zeitstempel, pid, Fensterhandle, Titel, Knotenpfad als Zahlen, Name, Rolle,
   Wert, Zustand. Alles JSON-faehig, damit es auch spaeter in ein goja-Skript
   oder eine Datei passt.
3. Steuerung ist kooperativ, nicht unterbrechend. Befehle liegen in einem
   Kanal; der Beobachter holt sie zwischen zwei Runden ab und zusaetzlich
   zwischen zwei Knoten im Baumlauf (Abbruch-Flag). Ein harter Stop per
   `TerminateThread` ist keine Option: das zerlegt COM.
4. Messwerte gehen gedrosselt in die GUI. `mw.Synchronize` nur aus einem
   Sammel-Timer (200 bis 500 ms), nie pro Messwert. Widget-Aenderungen fluten
   sonst die Message-Queue, und NVDA liest endlos Zahlen vor.
5. Anzeige als Ereignisliste, nicht als Dauerzahlen: eine Zeile, wenn etwas
   passiert (Dialog auf, Dialog weg, Fokus gewechselt, Wert geaendert), keine
   laufend aktualisierten Messwerte.
6. Eingaben macht nur der UI-Thread. Der Beobachter liest ausschliesslich. Ein
   Vordergrundfenster, ein Fokus - alles andere ist ein Wettlauf, der bei
   nicht threadsicheren Anbietern (Office, Delphi) haengt.
7. Zwei goja-VMs erst, wenn Skripte wirklich gebraucht werden. Bis dahin ist
   der Beobachter Go-Code mit Schaltern. Wenn Skripte kommen: VM #1 fuer die
   GUI-Rueckrufe auf dem UI-Thread, VM #2 fuer das Beobachter-Skript auf seinem
   Goroutine-Thread, Verbindung nur ueber Kanaele und JSON.

## Bauform

Drei Threads, zwei Kanaele, kein gemeinsamer veraenderlicher Zustand:

  T1  main, STA-initialisiert durch walk: Fensterschleife, Widgets,
      GUI-Rueckrufe, goja-VM #1.
  T2  eigener LockOSThread, eigenes CoInitializeEx (STA), eigene
      wa.NewUIAutomation: Beobachter, liest per Polling (spaeter optional per
      Ereignis-Abo mit eigener Message-Schleife).
  T3  gewoehnliche Goroutine ohne COM: verdichtet Messwerte, haelt den
      Ereignispuffer, speist spaeter ein Beobachter-Skript.

  obsChan   T2 -> T3/T1: Snapshot-Structs (gebuffert, verwirft bei Ueberlauf
            die aeltesten Eintraege und zaehlt die Verluste).
  ctrlChan  T1 -> T2: Befehle {watch, stop, setInterval, setTarget, setDepth}.
            Jeder Befehl traegt eine laufende Nummer; T2 bestaetigt ihn mit
            Ack, damit die GUI den Zustand anzeigen kann statt ihn zu raten.

Lebenszyklus: Beim Start T2 hochfahren und auf Bereitschaft warten (max. eine
Sekunde, sonst Fehlerzeile in der GUI). Beim Schliessen Stop senden, mit
Timeout warten (zwei Sekunden), dann CoUninitialize und Thread beenden. Kein
Close, das ewig auf einen laufenden Baumlesevorgang wartet.

## Nutzen - was der Beobachter im Alltag abnimmt

Diese drei Faelle sind der Grund fuer den Bau; der erste ist der, den Martin
zuerst braucht:

- A: Waehrend ich in Fenster A lese, meldet chen, dass in Fenster B ein Dialog
  aufgegangen ist ("Excel: Speichern?"). Das ist Nachbarschaftswache, kein
  Dauerfeuer.
- B: Beim Navigieren mit der GUI wird der naechste Bereich im Hintergrund
  vorgelesen, damit der Wechsel nicht mehr 400 ms bis eine Sekunde kostet.
- C: Ein Protokoll "was hat sich in diesem Fenster getan", das am Ende als
  eine Zusammenfassung ausgegeben wird (eine Zeile je Ereignis, kein Mitschnitt
  von Zahlen).

Fuer die Nutzenfrage gilt die Regel aus dem Skill: erst fragen, welcher Fall im
Alltag gebraucht wird, dann bauen. Ein technisch sauberer Beobachter ohne
Alltagsnutzen wird abgelehnt.

## Phasen

Jede Phase endet mit einem Gate; chen prueft mit Laufproben, nicht mit
Unit-Tests (siehe Skill, Abschnitt Laufprobe).

### P0 - Machbarkeit messen (Wegwerf-Konsole, nicht im walk-Prozess)

Zweck: belegen, dass zwei STA-Apartments im selben Prozess funktionieren, bevor
irgendetwas in chen landet.

- Wegwerfprogramm `tmpobserve/main.go` im selben Modul: eigener STA-Thread,
  eigene `wa.NewUIAutomation`, Baumlauf gegen Notepad und gegen Word, dazu ein
  zweiter Thread, der `chen`-artig liest, waehrend der erste nichts tut.
- Messen: Dauer eines Baumlaufs Tiefe 10 in Notepad, Word, Excel; Verhalten
  gegen Office bei gleichzeitigem Zugriff (das ist der Hang-Kandidat).
- Ergebnis: Zahlen im Ticket, Verzeichnis danach loeschen (Regel des Projekts).

Gate: Messwerte schriftlich, kein Absturz, Office ohne Haenger.

### P1 - Beobachter als eigener Befehl

Neuer Befehl `chen observe [--in TITEL|--pick pid:N] [--interval 500]
[--seconds N] [--depth 6] [--sink FILE]`, ohne GUI.

- Eigener Thread mit eigenem Apartment, Lesen ueber die vorhandenen Helfer, die
  heute schon `watch` benutzt.
- Stop-Bedingung: Sekunden abgelaufen, Ziel weg, oder Strg+C (Signalbehandlung
  setzt das Abbruch-Flag).
- Ausgabe: eine JSON-Zeile je Ereignis in die Sink-Datei, am Ende EINE
  Zusammenfassungszeile (Anzahl, p50 der Rundenzeit). Keine Live-Ausgabe auf
  dem Schirm - Martin hoert sonst endlos Zahlen.

Gate: Lauf gegen Notepad und Word, Sink-Datei lesbar, keine Regression in
`read`/`events`/`watch`; `go build` 386 und `go vet`-Bestand unveraendert.

### P2 - Beobachter im GUI-Prozess, nur Log

- T2 im GUI-Prozess starten, Messwerte nur ins Log, keine Widgets.
- Gate: GUI bleibt bedienbar (Klick auf einen Knopf wirkt sofort), Prozess
  stabil ueber zehn Minuten, kein `unexpected signal`, sauberes Beenden.

### P3 - Messwerte in die GUI

- Statuszeile mit Zustand ("Beobachter: laeuft, Ziel Notepad") und eine
  Ereignisliste, die nur Ereignisse anhaengt.
- Drosselung ueber einen Sammel-Timer; pro Tick hoechstens eine
  `Synchronize`-Aktion.
- Gate: mit NVDA lesen, dass die Liste die Ereignisse ankuendigt und nicht
  zurauscht; Antwortzeit der GUI vorher/nachher messen (`chen latency`).

### P4 - Steuerung aus der GUI

- Knoepfe Start/Stop, Feld fuer Intervall, Auswahl des Ziels aus der
  Fensterliste. Zustand kommt aus den Acks, nicht aus Vermutungen.
- Gate: Stop muss innerhalb von zwei Sekunden wirken, auch waehrend ein
  tiefer Baumlauf laeuft (Abbruch-Flag greift zwischen zwei Knoten).

### P5 - Ereignisse statt Polling (optional)

- Eigene Message-Schleife auf T2 (Message-only-Window oder
  MsgWaitForMultipleObjects), Abo wie in `modeEvents`, Handler schreiben in
  einen Ringpuffer mit `eventMu`, Verdichtung in T3.
- Gate: der bekannte Fuenf-Zeilen-Ablauf mit Notepad (focus, dialog appeared,
  focus, dialog gone, window gone) erscheint auch aus dem GUI-Prozess.

### P6 - Beobachter-Skript in goja (optional, nur bei Bedarf)

- VM #2 auf T3, Globals: `on(ereignis, fn)`, `stop()`, `interval(ms)`,
  `target(name)`, `emit(text)`.
- Regel aus dem Makro-Engine-Skill: ein Runtime, eine Goroutine, nie
  Rueckrufe aus fremden Threads direkt ins JS - nur Warteschlange.

## Risiken und Gegenmittel

- Nicht threadsichere Anbieter: der Beobachter liest nur, und nie dasselbe
  Fenster, in das der Akteur gerade schreibt. Bei Zweifel: Ziel ausschliessen.
- Doppelte Ereignisse: zwei Apartment-Abos liefern doppelt. Filtern in T3.
- `Synchronize`-Flut: nur aus dem Sammel-Timer, harte Obergrenze pro Tick.
- Haengender Baumlauf beim Schliessen: Stop-Flag, Timeout, danach beenden ohne
  auf COM zu warten (CoUninitialize nur, wenn der Thread wirklich zurueck ist).
- Stapel und Rekursion im Baumlauf: die vorhandene Tiefengrenze bleibt Pflicht.
- Zwei Skriptmaschinen: erst bauen, wenn ein Skript gebraucht wird, sonst
  schleppt die GUI eine zweite VM ohne Aufgabe mit.
- Messen gegen die Basis: die Startzeit ueber \\wsl.localhost schwankt (412 bis
  748 ms in derselben Minute), Vorher/Nachher immer mit Basis.

## Offene Fragen (Vorschlag, noch nicht entschieden)

1. Welcher der drei Faelle A, B, C wird zuerst gebraucht?
   Vorschlag: A (Nachbarschaftswache), weil er ohne Aenderung an der
   Leselogik auskommt.
2. Polling oder Ereignis-Abo zuerst?
   Vorschlag: Polling. Es braucht keine Message-Schleife, laesst sich als
   eigener Befehl testen, und die Ereignisse kommen in P5 nach.
3. Darf der Beobachter je eine Eingabe machen?
   Vorschlag: nein, dauerhaft. Eingaben bleiben beim UI-Thread.
4. Startet der Beobachter beim Oeffnen der GUI automatisch?
   unsicher. Vorschlag: nein, erst per Knopf, damit ein Nebenlauf nie
   unbemerkt Messlast erzeugt.

## Vorgeschlagene Tickets (noch nicht angelegt)

- chen-xxx P1: `chen observe` als eigener Befehl mit Stop-Flag und Sink-Datei.
- chen-xxx P1: Wegwerf-Messprogramm fuer zwei STA-Apartments (P0), inklusive
  Office-Haengertest.
- chen-xxx P2: Beobachter-Thread im GUI-Prozess, Ausgabe nur ins Log.
- chen-xxx P3: Ereignisliste und Statuszeile in der GUI, gedrosselt.
- chen-xxx P4: Steuerung (Start/Stop/Intervall/Ziel) mit Ack.
- chen-xxx P5: Ereignis-Abo im Beobachter-Thread.

Reihenfolge nach Nutzen: P0, P1, P2, P3, P4; P5 und P6 nur bei Bedarf.
