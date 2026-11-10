Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Menueprobe"
$form.Width = 420; $form.Height = 260
$form.StartPosition = "CenterScreen"

$menu = New-Object System.Windows.Forms.MenuStrip
$datei = New-Object System.Windows.Forms.ToolStripMenuItem
$datei.Text = "Datei"
$eintrag = New-Object System.Windows.Forms.ToolStripMenuItem
$eintrag.Text = "Eintrag"
[void]$datei.DropDownItems.Add($eintrag)
[void]$menu.Items.Add($datei)
$form.Controls.Add($menu)
$form.MainMenuStrip = $menu

$status = New-Object System.Windows.Forms.Label
$status.Text = "-"
$status.Left = 20; $status.Top = 60; $status.Width = 340
$form.Controls.Add($status)

$eintrag.Add_Click({ $status.Text = "Eintrag gewaehlt" })

[void]$form.ShowDialog()
