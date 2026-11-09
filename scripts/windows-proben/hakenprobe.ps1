Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$form = New-Object System.Windows.Forms.Form
$form.Text = "Hakenprobe"
$form.Width = 320; $form.Height = 190
$form.StartPosition = "CenterScreen"
$haken = New-Object System.Windows.Forms.CheckBox
$haken.Text = "Testhaken"; $haken.Left = 20; $haken.Top = 20; $haken.Width = 200
$form.Controls.Add($haken)
$zaehler = New-Object System.Windows.Forms.Label
$zaehler.Text = "0"; $zaehler.Left = 20; $zaehler.Top = 50; $zaehler.Width = 200
$form.Controls.Add($zaehler)
$stand = 0
$knopf = New-Object System.Windows.Forms.Button
$knopf.Text = "Zaehlen"; $knopf.Left = 20; $knopf.Top = 80; $knopf.Width = 100
$knopf.Add_Click({ $script:stand++; $zaehler.Text = [string]$script:stand })
$form.Controls.Add($knopf)
$fertig = New-Object System.Windows.Forms.Button
$fertig.Text = "Fertig"; $fertig.Left = 140; $fertig.Top = 80; $fertig.Width = 100
$fertig.Add_Click({ $form.Close() })
$form.Controls.Add($fertig)
[void]$form.ShowDialog()
