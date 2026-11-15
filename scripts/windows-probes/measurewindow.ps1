# Minimal form for measurement runs. Several instances with distinct titles
# push a target window deeper into the enumeration order, so a scan that takes
# windows in index order has to pass them first (chen-t0x).
param([string]$Title = "Flood")

Add-Type -AssemblyName System.Windows.Forms
$form = New-Object System.Windows.Forms.Form
$form.Text = $Title
$form.Width = 260; $form.Height = 120
$form.StartPosition = "Manual"
$form.Left = 40; $form.Top = 40
$hint = New-Object System.Windows.Forms.Label
$hint.Text = "Measure window, no content"
$hint.Left = 10; $hint.Top = 10; $hint.Width = 230
$form.Controls.Add($hint)
[void]$form.ShowDialog()
$form.Dispose()
