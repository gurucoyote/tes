Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$form = New-Object System.Windows.Forms.Form
$form.Text = "Button probe"
$form.Width = 340; $form.Height = 230
$form.StartPosition = "CenterScreen"
$check = New-Object System.Windows.Forms.CheckBox
$check.Text = "TestCheck"; $check.Left = 20; $check.Top = 20; $check.Width = 200
$form.Controls.Add($check)
$checkstate = New-Object System.Windows.Forms.Label
$checkstate.Text = "check: false"; $checkstate.Left = 180; $checkstate.Top = 22; $checkstate.Width = 120
$form.Controls.Add($checkstate)
$check.Add_CheckedChanged({ $checkstate.Text = "check: " + $check.Checked })

$counter = New-Object System.Windows.Forms.Label
$counter.Text = "0"; $counter.Left = 20; $counter.Top = 50; $counter.Width = 200
$form.Controls.Add($counter)
$script:count = 0
$countButton = New-Object System.Windows.Forms.Button
$countButton.Text = "Count"; $countButton.Left = 20; $countButton.Top = 80; $countButton.Width = 100
$countButton.Add_Click({ $script:count++; $counter.Text = [string]$script:count })
$form.Controls.Add($countButton)
$resetButton = New-Object System.Windows.Forms.Button
$resetButton.Text = "Delete"; $resetButton.Left = 140; $resetButton.Top = 80; $resetButton.Width = 100
$resetButton.Add_Click({ $script:count = 0; $counter.Text = "0" })
$form.Controls.Add($resetButton)
$dialogButton = New-Object System.Windows.Forms.Button
$dialogButton.Text = "Dialog"; $dialogButton.Left = 140; $dialogButton.Top = 130; $dialogButton.Width = 100
$dialogButton.Add_Click({ [void][System.Windows.Forms.MessageBox]::Show("Dialog probe open", "Dialog probe") })
$form.Controls.Add($dialogButton)
$doneButton = New-Object System.Windows.Forms.Button
$doneButton.Text = "Done"; $doneButton.Left = 20; $doneButton.Top = 130; $doneButton.Width = 100
$doneButton.Add_Click({ $form.Close() })
$form.Controls.Add($doneButton)
[void]$form.ShowDialog()
