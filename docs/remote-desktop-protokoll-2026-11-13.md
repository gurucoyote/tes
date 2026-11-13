# chen-remote: fremde Desktops erreichen, Wirt und Protokoll

Stand: 13. November 2026. Bezug: docs/agent-desktop-bestand-2026-11-13.md.

Entscheidung, die diesem Memo zugrunde liegt (Martin, 13.11.2026): chen bleibt
Windows. Es soll aber über Plattformgrenzen hinweg mit anderen Desktops reden,
und für Linux und macOS ist die Einbindung der agent-desktop-Bibliothek der
sinnvollste Weg.

Nichts davon ist gebaut. Dies ist ein Entwurf, kein Bericht.

## Der Schnitt in einem Bild

  chen (Windows, 32 Bit)          chen-inside (Linux oder macOS)
  ├─ UIA, COM, goja, GUI          ├─ lädt libagent_desktop_ffi
  ├─ eigene Aktionen              ├─ beobachtet AT-SPI oder AX
  └─ spricht das Protokoll   <--> └─ führt Aktionen aus
        über TCP oder Socket          (im Container oder im WSL-Bild)

Drei Sätze, die die Architektur bestimmen:

- FFI lässt sich nicht über ein Netz aufrufen. Die Bibliothek wird ins eigene
  Prozessabbild geladen, ein Adapterzeiger ist prozesslokal. "FFI über TCP" gibt
  es nicht.
- Also braucht es einen Wirt: ein kleines Programm im Container, das die
  Bibliothek lädt und nach außen JSON spricht. Das ist chen-inside.
- chen und das NVDA-Plugin sprechen nur mit diesem Wirt, nie mit der
  Bibliothek. Damit ist das Protokoll eine Transportfrage und an keine Sprache
  gebunden.

## Was das Protokoll nicht erfinden muss

Der Umschlag existiert schon. Die Bibliothek liefert für die Kommandos fertiges
JSON mit ok, command, data, error, Fehlercode, disposition.retry und
recovery.strategy.

Vier Aufrufe reichen für den Anfang, und alle gibt es:

  ad_init(7)                  Handshake auf die ABI-Hauptversion
  ad_adapter_create_with_session(id)
                              Sitzung, damit Bezüge in einem Namensraum landen
                              und ein Trace geschrieben werden kann
  ad_snapshot                 Baum, snapshot_id, qualifizierte Bezüge; die
                              Refmap wird unter dem Zustandsverzeichnis abgelegt
  ad_execute_by_ref           Ref, Aktion, Politik (0 ohne Vordergrund,
                              2 mit Vordergrund), Ergebnis
  ad_execute_by_ref_timeout   wie oben, mit timeout_ms: -1 Vorgabe 5000,
                              0 ein einziger Versuch ohne Warten

Dazu ad_wait, ad_status, ad_permissions, ad_find_exact für den Rest.

Mein Rat: den Umschlag unverändert durchreichen. Die Fehlercodes nicht in
chens eigene Stufen übersetzen. Sonst gibt es zwei Vokabulare, die
auseinanderlaufen; agent-desktop warnt an anderer Stelle selbst davor, dass eine
zweite Rangordnung neben der ersten driftet.

## Was das Protokoll tragen muss

Längenangabe vor jedem Rahmen, nicht nur Zeilenumbrüche. Bäume werden groß, und
ein Zeilenleser bricht an einem eingebetteten Umbruch in einem Elementnamen.

Korrelationsnummer pro Auftrag. chen hat das Muster schon: actChan und resChan
mit laufender Nummer. Dieselbe Idee eine Schicht tiefer.

Zeitbudget als Feld im Auftrag, nicht als Socket-Zeitüberschreitung. Das sind
zwei verschiedene Fehlerklassen: eine Socket-Zeitüberschreitung heißt "ich weiß
nicht, ob es angekommen ist", ein erschöpftes Budget heißt "die Beobachtung ist
unvollständig". Wer sie zusammenwirft, verliert genau die Unterscheidung, die
agent-desktop mit complete: false und delivered_unverified eingeführt hat.

Bezüge als undurchsichtige Zeichenketten. chen darf @s8f3k2p9:e5 nie zerlegen,
nur weiterreichen. Auf Linux ist der Bezug ohnehin kein Zeiger, sondern ein
Prädikat, das über das ganze Fenster gezählt wird.

Fehler durchgereicht, samt Wiederholbarkeit. Nicht neu bewerten.

Ein Feld für den Charakter des Endpunkts. Siehe unten.

Und eine Priorität, sobald Sprache im Spiel ist. Siehe
docs/remote-screenreader-2026-11-13.md.

## Die eine semantische Verschiebung, die entschieden werden muss

chens Stufe "disruptive" existiert, weil eine Aktion ein Fenster nach vorn holt
und Martin den Blick verliert. In einem Container sitzt niemand davor. Die Stufe
verliert dort ihren Grund.

Sie verliert aber nicht ihre Mechanik: auf X11 braucht ein Fenster Aktivierung,
damit Eingaben ankommen. Die Stufe darf also nicht abgeschaltet, sie muss neu
hergeleitet werden.

Vorschlag: das Endgerät meldet seinen Charakter, und chens Politik liest ihn.

  attended-here        ein Mensch sitzt davor und sieht es (Martins Rechner,
                       ein WSLg-Programm auf seinem Bildschirm)
  attended-elsewhere   jemand anderes sieht es (fremder Mac)
  unattended           niemand sieht es (Container ohne Bildschirm)

Damit bleibt eine Regel mit einem Eingang mehr, statt zwei Regelwerke
nebeneinander. Auf attended-here gilt --yes wie heute, auf unattended fällt die
Stufe weg, aber die Mechanik der Fensteraktivierung bleibt.

## Fallen beim Bau

Alpine geht nicht ohne eigenen Bau. Die ausgelieferte Linux-Bibliothek verlangt
glibc 2.35 oder neuer. Ein Alpine-Container mit musl braucht einen Quellbau,
sonst lädt die .so nicht.

Bauen mit dem Profil release-ffi, nicht mit release. Das normale Release setzt
panic auf abort und schaltet die Panik-Fallen an der C-Grenze ab, ohne
Fehlermeldung.

Auf Linux muss agent-desktop-linux-clipboard-owner neben der Bibliothek liegen,
auf macOS der agent-desktop-macos-helper.

Zwei Dinge nicht verwechseln: Aufrufe dürfen von jedem Thread kommen, native
Zeiger sind threadgebunden und müssen auf demselben Thread freigegeben werden.
Ein Wirt, der mehrere Aufträge nebenläufig bedient, sollte deshalb über Bezüge
arbeiten und keine Zeiger über die Leitung schicken. Das Protokoll braucht also
gar keine Zeigerübergabe. Das ist ein Glück und sollte so bleiben.

Ein Mutationssperrwerk gibt es schon, maschinenweit über das Zustandsverzeichnis.
Wenn chen, ein NVDA-Plugin und ein Agent gleichzeitig auf denselben Desktop
greifen, serialisiert das die Bibliothek selbst. Keine eigene Sperre bauen.

Bitzahl ist über TCP kein Thema. chen ist 32 Bit, moderne NVDA 64 Bit, über
einen Socket ist das egal. Nur bei COM im gleichen Prozess wäre es eins. Die
NVDA-Bitzahl ist trotzdem zu prüfen, bevor man sich darauf verlässt; ich habe
sie nicht nachgesehen.

Bilder nicht durch den Steuerkanal. Ein Bildschirmfoto als Base64 im selben
Rahmen blockiert alles andere. Entweder der Wirt schreibt die Datei und gibt
einen Pfad zurück (wenn ein Verzeichnis geteilt ist), oder es gibt einen eigenen
großen Rahmen.

## macOS

Ein Container ist dort keine Option, das gibt es nicht. "Remote-macOS" heißt:
ein echter Mac oder eine virtuelle Maschine, dort derselbe Wirt, einmalig die
Bedienungshilfen-Freigabe.

Zwei Unterschiede zu Linux, die das Protokoll nicht ändern, aber der Wirt
beachten muss:
- Der Adapter hält echte Elementzeiger. Die Thread-Regel ist dort strenger, und
  der Wirt sollte konsequent über Bezüge arbeiten.
- Ereignisse kommen über einen Beobachter mit Benachrichtigungen, nicht über
  D-Bus. Der Ereigniskanal ist also plattformabhängig, das Protokoll nicht.

## WSLg

Ein Linux-Programm auf Martins Bildschirm, mit der Bedienungshilfen-Schnittstelle
in der WSL-Verteilung. Das ist derselbe Fall wie ein Container, nur mit anderem
Charakter: attended-here, weil er es sieht.

Der Wirt läuft dann als Dienst in der Verteilung, nicht in einem Container. Das
ändert am Protokoll nichts.

## Chrome im Container: CDP, nicht AT-SPI

Für einen Browser im Container ist der Bedienungshilfen-Weg der teurere.

Belege aus dem Linux-Skill von agent-desktop:
- Ein Container ohne Bus sieht keine Anwendungen.
- Chromium erscheint nur mit --force-renderer-accessibility auf dem Bus.
- In einer Sitzung ohne Desktop-Einstellungsdienst (Container, CI, blankes
  Xvfb) braucht es zusätzlich XDG_CURRENT_DESKTOP, sonst tritt der Browser dem
  Bus nie bei.

Das sind vier bewegliche Teile, alle im Container, und der Wirt müsste mit dem
Bus sprechen.

Der kürzere Weg: CDP über einen veröffentlichten Debug-Port. Kein Bus, kein
Bildschirm, kein Bedienungshilfen-Flag, und es funktioniert auch von Windows aus.

chen hat diesen Kanal schon in cdp.go: Anschluss über DevToolsActivePort,
WebSocket-Aufbau, Aufruf, JavaScript-Auswertung, Navigation, Wert lesen,
aktuelle Adresse.

Windows-fest ist daran nur das Drumherum: das Einbetten per SetParent, der
Titelzeilen-Versatz über UIA, das Lesen des Baums über UIA. Der CDP-Teil selbst
ist reines WebSocket mit JSON.

Also: für Chrome im Container braucht chen den Wirt nicht. Ein CDP-Modus gegen
einen entfernten Port, geschätzt ein bis zwei Tage. Das ist der billigste
Plattformgewinn, den chen haben kann.

## Der Wirt: was ich zuerst bauen würde

Ein eigenes kleines Programm, nicht Teil von chen. Damit bleibt chen ohne cgo
und ohne die glibc-Fessel.

1. Wirt mit ad_init, Sitzung, snapshot und execute_by_ref, der die Antworten
   unverändert als Rahmen ausgibt. Kein chen-Code darin.
2. chen bekommt einen Unterbefehl gegen eine Adresse, zuerst nur lesend:
   Fensterliste, Bericht, Baum. Damit ist der Container-Fall prüfbar, ohne eine
   einzige Aktion zu wagen.
3. Erst danach Aktionen, mit dem Charakter-Feld.
4. CDP daneben, unabhängig vom Wirt.

## Was vor dem Bau zu messen ist

Ob AT-SPI in einem Container überhaupt antwortet. Das ist die eine Annahme, auf
der alles ruht, und ich habe sie nicht geprüft.

Messung: Container mit dbus, at-spi2-core, einem Xvfb und einer GTK-Anwendung,
XDG_CURRENT_DESKTOP gesetzt. Dann fragen: sieht der Bus die Anwendung, liefert
er einen Baum, wie lange dauert ein Baum?

Wenn das scheitert, ist der Wirt für Container tot, und chen bleibt bei CDP.
Dann ist die Frage, ob Linux nur für WSLg und echte Rechner gebaut wird.

## Unsicher

- Ob man den Wirt in Go mit cgo oder in Rust schreibt. In Rust wäre er am
  dünnsten, in Go in chens Sprache. Nicht entschieden.
- Wie lange ein Baum über AT-SPI in einem Container braucht. Nicht gemessen.
- Ob das Sperrwerk des Zustandsverzeichnisses in einem Container mit
  geteiltem, aber schreibgeschütztem Verzeichnis korrekt verweigert. Nicht
  geprüft.
- Ob NVDA 64 Bit ist. Nicht nachgesehen, nur angenommen.
