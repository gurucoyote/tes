# Rahmen v0 fuer chen und den Wirt

Ziel: ein Format, das chens heutiges Aktor-JSON ersetzt und Baeume,
Auftraege und Antworten ueber eine Leitung traegt. Grundlage:
docs/remote-desktop-protokoll-2026-11-13.md:57-80, hier auf konkrete Felder
gebracht. Noch nicht entschieden: Go-cgo oder Rust fuer den Wirt.

## Rahmen

  uint32  Laenge der Nutzlast in Bytes (Big Endian)
  Nutzlast: ein JSON-Objekt

Kein Zeilenumbruch als Trenner. Der Grund: Elementnamen enthalten Umbrueche,
und chens heutiger Zeilenleser bricht daran (actorclient.go:61-68).

Obergrenze: 16 MiB je Rahmen. Ein groesserer Baum wird seitenweise geliefert
(snapshot_id plus Seitennummer), nicht in einem Rahmen. Bilder gehen nie
durch diesen Kanal (remote-desktop-protokoll:131-134).

## Auftrag (chen -> Wirt)

  num        int      Korrelation, aufsteigend je Verbindung
  kind       string   attach | detach | status | snapshot | execute | find |
                      replay_info | replay_dump | input | resize
  budget_ms  int      Zeitbudget der Beobachtung; 0 = keins.
                      Nicht die Socket-Zeitgrenze (Protokoll:65-69)
  endpoint   string   attended-here | attended-elsewhere | unattended
  priority   string   interrupt | next | idle  (nur wenn Sprache laeuft)
  payload    object   je kind

Regeln:

- budget_ms ist ein Feld, kein Socket-Timeout. Ein erschoepftes Budget heisst
  "unvollstaendig"; eine geschlossene Verbindung heisst "unbekannt
  angekommen". Zwei Fehlerklassen, zwei Antworten.
- refs sind undurchsichtige Zeichenketten, z.B. "@s8f3k2p9:e5". chen zerlegt
  sie nie (Protokoll:71-73).
- Fehler werden durchgereicht, samt disposition.retry und recovery.strategy.
  Keine Uebersetzung in chens Verdict-Stufen (Protokoll:51-55).

## Antwort (Wirt -> chen)

  num        int
  ok         bool
  command    string
  data       object   unveraendert aus der Bibliothek, plus:
             - snapshot_id
             - complete   bool
             - truncated  bool
             - truncation_reason string
  error      object   code, message, retry, strategy

complete/truncated folgen dem Muster, das chen im Dialogbericht schon hat
(report.go:612-622). Ein leerer Baum aus unvollstaendiger Beobachtung darf
nicht wie "nichts da" aussehen.

## Ereignis (Wirt -> chen, nach attach)

  event      string   focus | value | selection | text | name | children |
                      window-opened | window-closed
  ref        string   betroffenes Element
  snapshot_id string  Stand, zu dem der ref gehoert
  seq        int      steigend; chen verwirft Aelteres als ueberholt
  priority   string   wie oben
  text       string   nur wenn der Empfaenger ihn braucht, nie der ganze Baum

Der Client haelt den letzten Zustand je ref. Ein Ereignis mit kleinerem seq
als der gehaltene Stand wird verworfen und gezaehlt, nicht still.

## Was der Wirt nicht tut

- Er entscheidet nicht, was gesagt wird.
- Er uebersetzt keine Fehlercodes.
- Er haelt keinen Schatten fuer den Client; der Schatten liegt bei chen
  (remote-screenreader:62-84).

## Pruefungen fuer v0

1. Rahmen mit "\n" und 1 MB Nutzlast kommt unveraendert an.
2. Zwei Auftraege gleichzeitig, Antworten richtig zugeordnet.
3. budget_ms erschoepft -> complete=false, nicht Verbindungsfehler.
4. Verbindung mitten im Rahmen -> "unbekannt angekommen", kein Teilbaum.
5. Ein ref nach Fensterschliessen -> STALE_REF, kein Treffer auf Ersatzfenster.
