Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Tree probe"
$form.Width = 420; $form.Height = 360
$form.StartPosition = "CenterScreen"

$list = New-Object System.Windows.Forms.ListBox
$list.Left = 20; $list.Top = 20; $list.Width = 160; $list.Height = 120
[void]$list.Items.Add("Select A")
[void]$list.Items.Add("Select B")
[void]$list.Items.Add("Select C")
$form.Controls.Add($list)

$tree = New-Object System.Windows.Forms.TreeView
$tree.Left = 200; $tree.Top = 20; $tree.Width = 180; $tree.Height = 200
$root = $tree.Nodes.Add("Root")
[void]$root.Nodes.Add("Child 1")
[void]$root.Nodes.Add("Child 2")
$branch = $root.Nodes.Add("Branch")
[void]$branch.Nodes.Add("Leaf 1")
$form.Controls.Add($tree)

$status = New-Object System.Windows.Forms.Label
$status.Text = "list: -  tree: -"
$status.Left = 20; $status.Top = 240; $status.Width = 360
$form.Controls.Add($status)

$list.Add_SelectedIndexChanged({ $script:sel = $list.SelectedItem; $status.Text = "list: $script:sel  tree: $script:tree" })
$tree.Add_AfterSelect({ $script:tree = $_.Node.Text; $status.Text = "list: $script:sel  tree: $script:tree" })

[void]$form.ShowDialog()
