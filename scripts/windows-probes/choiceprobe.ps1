Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Choice probe"
$form.Width = 360; $form.Height = 200
$form.StartPosition = "CenterScreen"

$combo = New-Object System.Windows.Forms.ComboBox
$combo.Name = "Color"
$combo.AccessibleName = "Color"
$combo.Left = 20; $combo.Top = 20; $combo.Width = 200
[void]$combo.Items.Add("Red")
[void]$combo.Items.Add("Green")
[void]$combo.Items.Add("Blue")
$form.Controls.Add($combo)

$status = New-Object System.Windows.Forms.Label
$status.Text = "-"
$status.Left = 20; $status.Top = 70; $status.Width = 300
$form.Controls.Add($status)

$combo.Add_SelectedIndexChanged({ $status.Text = "chosen: " + $combo.SelectedItem })

$list = New-Object System.Windows.Forms.ListBox
$list.Left = 20; $list.Top = 100; $list.Width = 200; $list.Height = 80
[void]$list.Items.Add("Choice A")
[void]$list.Items.Add("Choice B")
[void]$list.Items.Add("Choice C")
$form.Controls.Add($list)
$form.Height = 320


[void]$form.ShowDialog()
