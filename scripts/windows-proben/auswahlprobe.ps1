Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Auswahlprobe"
$form.Width = 360; $form.Height = 200
$form.StartPosition = "CenterScreen"

$combo = New-Object System.Windows.Forms.ComboBox
$combo.Name = "Farbe"
$combo.AccessibleName = "Farbe"
$combo.Left = 20; $combo.Top = 20; $combo.Width = 200
[void]$combo.Items.Add("Rot")
[void]$combo.Items.Add("Gruen")
[void]$combo.Items.Add("Blau")
$form.Controls.Add($combo)

$status = New-Object System.Windows.Forms.Label
$status.Text = "-"
$status.Left = 20; $status.Top = 70; $status.Width = 300
$form.Controls.Add($status)

$combo.Add_SelectedIndexChanged({ $status.Text = "gewaehlt: " + $combo.SelectedItem })

$liste = New-Object System.Windows.Forms.ListBox
$liste.Left = 20; $liste.Top = 100; $liste.Width = 200; $liste.Height = 80
[void]$liste.Items.Add("Wahl A")
[void]$liste.Items.Add("Wahl B")
[void]$liste.Items.Add("Wahl C")
$form.Controls.Add($liste)
$form.Height = 320


[void]$form.ShowDialog()
