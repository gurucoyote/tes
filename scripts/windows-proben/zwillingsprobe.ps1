# Zwillinge: zwei gleichnamige Knoepfe und ein Knopf mit wechselndem Namen.
#
# Zweck: die beiden Vorbedingungen aus docs/umsetzungsplan-lehren-2026-11-13.md
# pruefbar machen.
#
# Erster Teil, Mehrdeutigkeit: zwei Knoepfe mit identischen stabilen Feldern.
# Beide heissen als Text "OK" und tragen als Control.Name "zwilling", also
# dieselbe AutomationId. Einer liegt direkt im Formular, einer in einer
# GroupBox, sie haben also verschiedene Tiefe und verschiedenen Pfad. Damit
# ist geprueft, ob Tiefe und Pfad als Identitaet missbraucht werden.
#
# Zweiter Teil, wechselnder Name: ein Knopf, dessen Text zwischen "Seite 1" und
# "Seite 2" pendelt, waehrend die AutomationId "Body" bleibt. Das ist Words
# Dokumentkoerper nachgestellt: der Name wechselt mit der Seitenzahl, die
# Kennung nicht. Eine Suche, die sich am Namen festmacht, verliert ihn.
#
# Kontrolle: ein Knopf "Eindeutig", der sich normal verhaelt. Er zeigt, dass ein
# Fehlschlag bei den Zwillingen nicht einfach "chen kann nichts" bedeutet.
#
# Der Zaehler oben ist die einzige lesbare Wirkung. Er zeigt A, B und C. Welche
# Zahl sich bewegt, sagt, welcher Knopf getroffen wurde. Bewegen sich keine,
# wurde verweigert.
#
# Ablauf (in einer zweiten Shell, waehrend dieses Fenster offen ist):
#
#   chen32.exe windows
#       erwartet: ein Fenster "Zwillinge", mit Nummer
#
#   chen32.exe read Zwillinge
#       erwartet: im Baum zwei Mal  Button "OK" [id=zwilling], einmal direkt
#                 unter dem Fenster und einmal in der Gruppe tiefer; dazu
#                 Button "Eindeutig" und Button "Seite 1" [id=Body]
#
#   chen32.exe press OK --in Zwillinge --dry-run
#       heute:        "found:" mit genau einem Pfad, ohne Hinweis auf den
#                     zweiten. chen haelt den ersten Treffer fuer den einzigen.
#       nach Phase 2: Verweigerung mit beiden Pfaden, nichts gedrueckt
#
#   chen32.exe press OK --in Zwillinge --yes
#       heute:        drueckt den ersten, eine Zahl im Zaehler geht hoch.
#                     Welche, ist nicht vorhersagbar, und das ist der Fehler.
#
#   chen32.exe press Eindeutig --in Zwillinge --dry-run
#       erwartet: "found:" mit einem Pfad. Die Kontrolle.
#
#   chen32.exe press id:Body --in Zwillinge --dry-run
#       drei Mal, mit etwa einer Sekunde Abstand
#       erwartet: alle drei Male gefunden, obwohl der Name sich aendert
#
#   chen32.exe press "Seite 1" --in Zwillinge --dry-run
#       zwei Mal, mit etwa einer Sekunde Abstand
#       erwartet: ein Mal gefunden, ein Mal "no press ...". Das ist der
#                 Fehler, den die Kennung verhindert, und er ist hier sichtbar.
#
# Hinweis: find und press nehmen beide das Praefix id: und beide die
# Fensterbindung --in. find sucht Text im Namen, ein id: wird exakt verglichen.
# Am 14.11.2026 konnte find noch keins von beidem (chen-6ot).
#
# Gemessen am 14.11.2026 mit chen32.exe (386), Stand vor Phase 2:
#
#   read Zwillinge
#       zwei Mal Button "OK" [id=zwilling], einmal unter /Group, einmal direkt
#       unter dem Fenster. Die Zwillinge sind also wirklich gleich.
#
#   press OK --in Zwillinge --dry-run
#       found: /Group/Button. Der zweite Zwilling taucht nicht auf, es gibt
#       keinen Hinweis auf Mehrdeutigkeit.
#
#   press OK --in Zwillinge --yes
#       drueckt /Group/Button, Zaehler danach A=1 B=0 C=0. Der falsche Knopf,
#       ohne Nachfrage. Das Urteil im act-Log lautet "unverifiable - window set
#       unchanged (legacy layer, no readable state)", also wenigstens nicht
#       "gedrueckt".
#
#   press id:Body --in Zwillinge --dry-run, drei Mal
#       alle drei Male gefunden, waehrend der Name zwischen "Seite 1" und
#       "Seite 2" wechselte.
#
#   find id:Body --in Zwillinge
#       ein Treffer, exakt. Vorher kannte find weder id: noch --in.
#
#   find OK --in Zwillinge
#       zwei Treffer mit beiden Pfaden. find zeigt die Mehrdeutigkeit, press
#       verschweigt sie noch.
#
# Das Gate nach Phase 2: press OK nennt beide Pfade und verweigert, und A, B
# und C bleiben auf 0.
#
# Encoding: Die Datei hat ein UTF-8-BOM, sonst liest PowerShell 5 die Umlaute
# als ANSI und die Namen kommen verstuemmelt im Baum an.

Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Zwillinge"
$form.Width = 420
$form.Height = 340
$form.StartPosition = "CenterScreen"

$zaehler = New-Object System.Windows.Forms.Label
$zaehler.Name = "zaehler"
$zaehler.Text = "A=0 B=0 C=0"
$zaehler.Left = 20; $zaehler.Top = 20; $zaehler.Width = 360
$form.Controls.Add($zaehler)

$script:a = 0
$script:b = 0
$script:c = 0
function Show-Counts {
    $zaehler.Text = "A=" + $script:a + " B=" + $script:b + " C=" + $script:c
}

$gruppe = New-Object System.Windows.Forms.GroupBox
$gruppe.Text = "Zwillinge"
$gruppe.Left = 20; $gruppe.Top = 60; $gruppe.Width = 360; $gruppe.Height = 80
$form.Controls.Add($gruppe)

# Zwilling A, tiefer, in der Gruppe.
$zwillingA = New-Object System.Windows.Forms.Button
$zwillingA.Name = "zwilling"
$zwillingA.Text = "OK"
$zwillingA.Left = 20; $zwillingA.Top = 25; $zwillingA.Width = 120
$zwillingA.Add_Click({ $script:a++; Show-Counts })
$gruppe.Controls.Add($zwillingA)

# Zwilling B, flacher, direkt im Formular. Gleiche stabilen Felder wie A.
$zwillingB = New-Object System.Windows.Forms.Button
$zwillingB.Name = "zwilling"
$zwillingB.Text = "OK"
$zwillingB.Left = 20; $zwillingB.Top = 160; $zwillingB.Width = 120
$zwillingB.Add_Click({ $script:b++; Show-Counts })
$form.Controls.Add($zwillingB)

# Kontrolle: eindeutig benannt und eindeutig gekennzeichnet.
$eindeutig = New-Object System.Windows.Forms.Button
$eindeutig.Name = "eindeutig"
$eindeutig.Text = "Eindeutig"
$eindeutig.Left = 160; $eindeutig.Top = 160; $eindeutig.Width = 120
$eindeutig.Add_Click({ $script:c++; Show-Counts })
$form.Controls.Add($eindeutig)

# Wechselnder Name, feste Kennung: Words Dokumentkoerper nachgestellt.
$wechsel = New-Object System.Windows.Forms.Button
$wechsel.Name = "Body"
$wechsel.Text = "Seite 1"
$wechsel.Left = 20; $wechsel.Top = 210; $wechsel.Width = 260
$wechsel.Add_Click({ $script:c++; Show-Counts })
$form.Controls.Add($wechsel)

$script:seite = 1
$takt = New-Object System.Windows.Forms.Timer
$takt.Interval = 800
$takt.Add_Tick({
    if ($script:seite -eq 1) { $script:seite = 2 } else { $script:seite = 1 }
    $wechsel.Text = "Seite " + $script:seite
})
$takt.Start()

Write-Host "Zwillinge laeuft."
Write-Host "  Zaehler:   A=Zwilling in der Gruppe, B=Zwilling im Formular, C=Kontrolle"
Write-Host "  Takte:     der Knopf mit id=Body heisst abwechselnd Seite 1 und Seite 2"
Write-Host "  Schliessen mit dem Fensterkreuz oder Alt+F4."

[void]$form.ShowDialog()
