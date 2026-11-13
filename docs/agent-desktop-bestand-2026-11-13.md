# Bestand: agent-desktop (Rust), was es ist und was es kann

Stand: 13. November 2026. Grundlage: Quelltext gelesen, nichts gebaut, nichts
ausgeführt. Alle Zahlen sind gezählt, nicht geschätzt. Verhaltensaussagen sind
aus Code und aus den committeten Messprotokollen (probes/windows/FINDINGS.md)
abgeleitet, nicht von mir nachgemessen.

Ort: /root/3rd/ai/agent-desktop, Zweig main, Stand b43ac4f.

Dieses Memo ist die Bezugsgröße für drei weitere:

  docs/agent-desktop-lehren-2026-11-13.md
      Was davon für chen zu übernehmen ist, nach Nutzen geordnet.
  docs/remote-desktop-protokoll-2026-11-13.md
      Wie chen fremde Systeme erreicht (Wirt, FFI, Transport).
  docs/remote-screenreader-2026-11-13.md
      Die weiter gedachte Idee: fremde Desktops wie ein Screenreader.

## Größe

Gesamt rund 340.000 Zeilen Rust, verteilt auf:

  core       668 Dateien    86.637 Zeilen   (inkl. Tests)
  windows    429 Dateien    77.620 Zeilen
  linux    1.027 Dateien   124.060 Zeilen
  macos      294 Dateien    44.345 Zeilen
  ffi        162 Dateien    11.438 Zeilen
  CLI        103 Dateien    14.379 Zeilen

Zum Vergleich chen: 57 Go-Dateien, 14.465 Zeilen.

Das ist der erste ehrliche Satz: agent-desktop ist kein kleiner Nachbar von
chen. Es ist ein Produkt mit drei Plattformen, C-ABI und eigener Doku-Seite.

## Aufbau

Der Kern definiert einen Trait, kein Framework. PlatformAdapter ist nur die
Summe von vier Teil-Traits in crates/core/src/adapter/:

  ObservationOps   Baum lesen, Fenster und Programme listen, Elemente streng
                   auflösen, Flächen, Live-Werte, Trefferprüfung
  ActionOps        eine Aktion ausführen, in die Sicht scrollen
  InputOps         Maus, Tastatur, Ziehen, Zwischenablage
  SystemOps        Fenster, Starten und Schließen, Berechtigungen, Bildschirm-
                   fotos, Benachrichtigungen, Warten, Sitzungen, Überlagerung

Jede Methode hat eine Vorgabe, die "nicht unterstützt" meldet. Ein Adapter
implementiert nur, was seine Plattform kann. Eine Lücke ist damit ein sauberer
Fehler statt eines Absturzes.

60 Kommando-Namen, 56 benutzbar, als CLI und als C-Bibliothek aus demselben
Kern. Die vier übrigen (key-down, key-up, mouse-down, mouse-up) verweigern auf
jeder Plattform, bis ein Hintergrunddienst die Haltedauer besitzt.

Der Windows-Adapter hängt an den Crates uiautomation 0.25 und windows 0.62;
der Linux-Adapter an zbus 5.19 (D-Bus) und x11rb 0.14 (X11, XTest); der
macOS-Adapter an der AX-Schnittstelle.

## Das eigentliche Kapital: das Vokabular

Wichtiger als der Trait ist CONCEPTS.md. Dort steht, was ein Element ist, was
ein Beweis ist und was ein Fehlschlag bedeutet. Die Punkte, die chen direkt
betreffen:

Evidence Tri-State
  Jede gelesene Eigenschaft ist bekannt, abwesend oder unbekannt. Abwesend und
  unbekannt werden nie zusammengelegt, weil "der Anbieter hat nicht geantwortet"
  sonst als "gibt es nicht" durchgeht. Ein Hilfsprädikat, das auf zwei Werte
  zusammenklopft, ist nur in bejahender Stellung sicher.

Read Outcomes
  Ein fehlgeschlagener Lesevorgang wird vor jeder Entscheidung in vier Fälle
  sortiert: endgültig abwesend, wiederholbar, Element weg, endgültig.
  Nur der wiederholbare Fall darf wiederholt werden. Die vier zu verwechseln
  ist der übliche Fehler: ein strukturell unmöglicher Leseversuch brennt sonst
  ein ganzes Zeitbudget, und ein Transportfehler wird als "abwesend" gemeldet.

Delivery Semantics
  Nicht geliefert, geliefert ungeprüft, geliefert geprüft. Steht in jedem
  Fehler mit, damit der Aufrufer weiß, ob Wiederholen gefahrlos ist. Auf
  Windows wird der Rückgabewert von SendInput nie als Beweis genommen, weil die
  Schnittstelle auch bei UIPI-blockierter Eingabe Erfolg meldet (FINDINGS A9-3).

Ref und strikte Neu-Identifikation
  Ein Element-Bezeichner, an einen Schnappschuss gebunden (@s8f3k2p9:e5), plus
  eine Regel, wie er vor der Aktion neu identifiziert wird. Null Treffer ist
  STALE_REF, zwei sind AMBIGUOUS_TARGET. Werte und Bildschirmlage zählen nie als
  Identität.

Window Identity
  Die Fensterkennung allein genügt nicht, weil das System sie nach dem Schließen
  an ein anderes Fenster weitergeben darf. Identität ist die Kennung plus ein
  Nachweis über die Lebenszeit des Prozesses.

Interaction Lease
  Maschinenweite Ausschließlichkeit über synthetische Eingabe, damit zwei
  Aufrufer sich nicht ineinanderschieben. Sie deckt nur das Ausführen ab, nie
  das Warten davor.

Actionability Battery
  Die Prüfungen vor dem Ausführen: sichtbar, stabil, aktiviert, unterstützte
  Aktion, Politik, beschreibbar, nimmt Ereignisse an. Zwei Trefferprüfungen
  werden bewusst nicht verwechselt: die Batterie fragt "ist das Element
  überhaupt erreichbar" an fünf Punkten, der Mauspfad fragt "erreicht genau
  dieser eine Punkt das Ziel".

## Was gemessen wurde und chens Erfahrung deckt

Diese Zeilen stammen aus probes/windows/FINDINGS.md und sind mit Zeilen-IDs
zitierbar:

A3-4, A19-5
  SetFocus auf ein Element bewegt auf Windows den Vordergrund. Nachgemessen auf
  dem echten COM-Stack. Folge: SetFocus ist ohne --headed verweigert und damit
  eine Politikfrage, kein Workaround.

A19-1
  Invoke, Toggle, SetValue, ExpandCollapse, SelectionItem.Select und
  RangeValue.SetValue liefen auf WPF und WinForms ohne Vordergrund.

A19-6
  LegacyIAccessible.DoDefaultAction wirkt ohne Vordergrund (WinForms und
  Notepad-Dokument).

A21-6
  SetForegroundWindow gelang in fünf Versuchen null Mal beim ersten Versuch,
  auch beim zweiten nicht. Folge: endliches Budget von zwei Versuchen, Erfolg
  wird durch Nachlesen bestätigt, nicht durch den Rückgabewert. Der
  Alt-Tastendruck-Trick, den chen benutzt, wird hier bewusst nicht verwendet.

A24-16
  Widerlegt die eigene frühere Annahme: Fensteraktivierung über eine
  Integritätsgrenze gelingt, während Eingabe über dieselbe Grenze verweigert
  wird. Der Kommentar dazu steht in der Datei, nicht nur im Protokoll.

A18-4, A18-2
  Trefferprüfung braucht zwei übereinstimmende Meinungen, bevor ein fremdes
  Fenster als Bedeckung benannt wird. Sonst ist die Antwort unbekannt.

## Was agent-desktop NICHT hat

Wichtig, damit das Bild nicht schief wird:

- Kein COM und kein Office-Objektmodell. Keine Excel-Zellen, keine
  Word-Absätze, keine Attribute 40001 bis 40040, kein Zahlenformat, keine
  Füllfarbe. Nur der Bedienungshilfen-Baum.
- Keine Lesereihenfolge aus der Geometrie. Es gibt eine berechnete
  Accessible-Name-Priorität, aber keine Sätze in Lesereihenfolge.
- Keine Skriptsprache, keine GUI, keine Aufzeichnung, kein Bildvergleich,
  keine Latenzmessung.
- Keine anwendungsspezifischen Sonderfälle. Das ist ausdrücklich Regel des
  Projekts (AGENTS.md): jeder Fehler muss über die gemeinsamen Verträge der
  Plattform wirken, nie über Anwendungsnamen.

Chens Stufe 3 und 4 (Word-Formatwerte, Excel-über-COM) sind damit ein
Vorsprung, den diese Bibliothek nicht hat.

## Die Ereignisse, die es gibt

Der Ereigniskatalog des Kerns (crates/core/src/wait/event_kind.rs) hat genau
sieben Arten:

  window-opened, window-closed, app-launched, app-terminated,
  focus-changed, surface-appeared, surface-dismissed

Alle sieben liegen auf Fenster- oder Flächenebene. Es gibt kein Ereignis
innerhalb eines Fensters: kein Fokuswechsel im Dokument, keine Schreibmarke,
keine Textänderung, keine Auswahl, keine Namensänderung, keine geänderten
Kinder.

Erzeugt werden sie nicht von der Plattform, sondern durch Vergleich zweier
Zustandsaufnahmen (diff_signals in crates/core/src/wait/signals.rs), mit
Sortierung nach einer festen Rangfolge. Es gibt eine Naht für einen
Weckdienst (subscribe_wait liefert ein WaitWakeup), aber ohne Abonnement läuft
es auf begrenztem Abfragen.

Das ist für ein Werkzeug richtig, das "warte auf ein Ereignis" anbietet. Für
einen Screenreader ist es eine Ebene zu grob. Siehe
docs/remote-screenreader-2026-11-13.md.

## Die C-Bibliothek

Die FFI (crates/ffi) ist eine cdylib für den Aufruf im selben Prozess: C, C++,
Python über ctypes, Go über cgo, Swift, Node. Sie ist der Grund, warum chen
fremde Systeme nicht selbst nachbauen muss.

  ABI-Hauptversion 7, Handshake über ad_init(7)
  Adapter über ad_adapter_create() oder ad_adapter_create_with_session(id)
  Beobachtung über ad_snapshot, liefert den JSON-Umschlag samt snapshot_id
  Handlung über ad_execute_by_ref(adapter, "@s8f3k2p9:e5", aktion, politik, out)
  Zeitsteuerung über ad_execute_by_ref_timeout (timeout_ms, -1 Vorgabe 5000,
    0 ein einziger Versuch ohne Warten)
  Weiter: ad_wait, ad_status, ad_find_exact, ad_trace_show, ad_trace_export
  Fehler: thread-lokal, ad_last_error_code/message/suggestion nach
    errno-Vorbild, gültig bis zum nächsten fehlschlagenden Aufruf
  Jede zurückgegebene Zeichenkette muss mit ad_free_string freigegeben werden

Bauhinweise, die man sonst falsch macht:

- Profil release-ffi, nicht release. Das normale Release setzt panic auf abort
  und schaltet die Panik-Fallen an der C-Grenze ab, ohne Fehlermeldung.
- Auf Linux muss agent-desktop-linux-clipboard-owner neben der Bibliothek
  liegen, auf macOS der agent-desktop-macos-helper.
- Die Linux-Bibliothek verlangt glibc 2.35 oder neuer. Alpine mit musl
  braucht einen eigenen Quellbau.
- Aufrufe dürfen von jedem Thread kommen. Native Zeiger sind threadgebunden
  und müssen auf demselben Thread freigegeben werden.
- Es gibt ein Stub-Feature, das jeden Adapteraufruf mit "nicht unterstützt"
  beantwortet, für Tests ohne Bedienungshilfen-Recht.

## Laufzeit

Minimal gilt für die Laufzeit, nicht für die Zeilen. Der Kern hängt an acht
Bibliotheken: serde, serde_json, thiserror, tracing, rustc-hash, base64, libc,
smallvec. Kein async, kein Tokio, keine Hintergrundlaufzeit. Zeitbudgets sind
Werte, die durch jede Funktion gereicht werden, keine globale Uhr.

Ausgeliefert wird ein Binary pro Betriebssystem, der Adapter beim Bauen
gewählt. CI verbietet ein Release-Binary über 15 MB. Mindest-Rust 1.89 im
minimal-Profil.

## Unsicher

- Ich habe nichts gebaut und nichts gestartet. Größen und Abhängigkeiten sind
  gezählt, Verhalten ist gelesen.
- Die Linux-Zahlen (1.027 Dateien, 124.060 Zeilen) enthalten viele Tests und
  wirken im Verhältnis zu Windows hoch. Nicht nachgeprüft, woran das liegt.
- Ob agent-desktop in einem Container ohne Bildschirm überhaupt etwas sieht,
  ist nicht gemessen. Der Linux-Skill sagt: ein Container ohne Bus sieht keine
  Anwendungen.
