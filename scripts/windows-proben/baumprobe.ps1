Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Baumprobe"
$form.Width = 420; $form.Height = 360
$form.StartPosition = "CenterScreen"

$liste = New-Object System.Windows.Forms.ListBox
$liste.Left = 20; $liste.Top = 20; $liste.Width = 160; $liste.Height = 120
[void]$liste.Items.Add("Select A")
[void]$liste.Items.Add("Select B")
[void]$liste.Items.Add("Select C")
$form.Controls.Add($liste)

$baum = New-Object System.Windows.Forms.TreeView
$baum.Left = 200; $baum.Top = 20; $baum.Width = 180; $baum.Height = 200
$wurzel = $baum.Nodes.Add("Root")
[void]$wurzel.Nodes.Add("Child 1")
[void]$wurzel.Nodes.Add("Child 2")
$zweig = $wurzel.Nodes.Add("Branch")
[void]$zweig.Nodes.Add("Leaf 1")
$form.Controls.Add($baum)

$status = New-Object System.Windows.Forms.Label
$status.Text = "list: -  tree: -"
$status.Left = 20; $status.Top = 240; $status.Width = 360
$form.Controls.Add($status)

$liste.Add_SelectedIndexChanged({ $script:sel = $liste.SelectedItem; $status.Text = "list: $script:sel  tree: $script:tree" })
$baum.Add_AfterSelect({ $script:tree = $_.Node.Text; $status.Text = "list: $script:sel  tree: $script:tree" })

[void]$form.ShowDialog()
