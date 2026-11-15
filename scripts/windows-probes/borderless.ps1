Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

# A window without a border and without a button: no title-bar close box, no
# button in the tree. It stays closable only through WindowPattern.Close.
# Emergency exit: it closes itself after 120 seconds.

$f = New-Object System.Windows.Forms.Form
$f.Text = "Borderless probe"
$f.FormBorderStyle = [System.Windows.Forms.FormBorderStyle]::None
$f.StartPosition = "CenterScreen"
$f.Width = 380
$f.Height = 160
$f.BackColor = [System.Drawing.Color]::FromArgb(40, 40, 40)

$l = New-Object System.Windows.Forms.Label
$l.Text = "This window has no button.`nOnly WindowPattern.Close closes it.`nEmergency exit after 120 seconds."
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
