Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

# Fenster ohne Rand und ohne Knopf: kein Titelleisten-Kreuz, keine
# Schaltflaeche im Baum. Schliessbar bleibt es nur ueber WindowPattern.Close.
# Notausstieg: es schliesst sich nach 120 Sekunden selbst.

$f = New-Object System.Windows.Forms.Form
$f.Text = "Probe ohne Rand"
$f.FormBorderStyle = [System.Windows.Forms.FormBorderStyle]::None
$f.StartPosition = "CenterScreen"
$f.Width = 380
$f.Height = 160
$f.BackColor = [System.Drawing.Color]::FromArgb(40, 40, 40)

$l = New-Object System.Windows.Forms.Label
$l.Text = "Dieses Fenster hat keinen Knopf.`nNur WindowPattern.Close schliesst es.`nNotausstieg nach 120 Sekunden."
$l.ForeColor = [System.Drawing.Color]::White
$l.Left = 20
$l.Top = 20
$l.Width = 340
$l.Height = 100
$f.Controls.Add($l)

$t = New-Object System.Windows.Forms.Timer
$t.Interval = 120000
$t.Add_Tick({ $f.Close() })
$t.Start()

[void]$f.ShowDialog()
