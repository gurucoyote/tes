# Minimal form for measurement runs. Several instances with distinct titles
# push a target window deeper into the enumeration order, so a scan that takes
# windows in index order has to pass them first (chen-t0x).
param([string]$Titel = "Flut")

Add-Type -AssemblyName System.Windows.Forms
$form = New-Object System.Windows.Forms.Form
$form.Text = $Titel
$form.Width = 260; $form.Height = 120
$form.StartPosition = "Manual"
$form.Left = 40; $form.Top = 40
$hinweis = New-Object System.Windows.Forms.Label
$hinweis.Text = "Messfenster, kein Inhalt"
$hinweis.Left = 10; $hinweis.Top = 10; $hinweis.Width = 230
$form.Controls.Add($hinweis)
[void]$form.ShowDialog()
$form.Dispose()
