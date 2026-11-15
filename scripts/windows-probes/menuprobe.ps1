Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Menu probe"
$form.Width = 420; $form.Height = 260
$form.StartPosition = "CenterScreen"

$menu = New-Object System.Windows.Forms.MenuStrip
$fileMenu = New-Object System.Windows.Forms.ToolStripMenuItem
$fileMenu.Text = "File"
$item = New-Object System.Windows.Forms.ToolStripMenuItem
$item.Text = "Item"
[void]$fileMenu.DropDownItems.Add($item)
[void]$menu.Items.Add($fileMenu)
$form.Controls.Add($menu)
$form.MainMenuStrip = $menu

$status = New-Object System.Windows.Forms.Label
$status.Text = "-"
$status.Left = 20; $status.Top = 60; $status.Width = 340
$form.Controls.Add($status)

$item.Add_Click({ $status.Text = "item chosen" })

[void]$form.ShowDialog()
