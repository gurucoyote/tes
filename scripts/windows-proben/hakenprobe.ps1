Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$form = New-Object System.Windows.Forms.Form
$form.Text = "Hakenprobe"
$form.Width = 340; $form.Height = 230
$form.StartPosition = "CenterScreen"
$haken = New-Object System.Windows.Forms.CheckBox
$haken.Text = "Testhaken"; $haken.Left = 20; $haken.Top = 20; $haken.Width = 200
$form.Controls.Add($haken)
$hakenstand = New-Object System.Windows.Forms.Label
$hakenstand.Text = "haken: False"; $hakenstand.Left = 180; $hakenstand.Top = 22; $hakenstand.Width = 120
$form.Controls.Add($hakenstand)
$haken.Add_CheckedChanged({ $hakenstand.Text = "haken: " + $haken.Checked })

$zaehler = New-Object System.Windows.Forms.Label
$zaehler.Text = "0"; $zaehler.Left = 20; $zaehler.Top = 50; $zaehler.Width = 200
$form.Controls.Add($zaehler)
$script:stand = 0
$knopf = New-Object System.Windows.Forms.Button
$knopf.Text = "Zählen"; $knopf.Left = 20; $knopf.Top = 80; $knopf.Width = 100
$knopf.Add_Click({ $script:stand++; $zaehler.Text = [string]$script:stand })
$form.Controls.Add($knopf)
$loeschen = New-Object System.Windows.Forms.Button
$loeschen.Text = "Löschen"; $loeschen.Left = 140; $loeschen.Top = 80; $loeschen.Width = 100
$loeschen.Add_Click({ $script:stand = 0; $zaehler.Text = "0" })
$form.Controls.Add($loeschen)
$dialogknopf = New-Object System.Windows.Forms.Button
$dialogknopf.Text = "Dialog"; $dialogknopf.Left = 140; $dialogknopf.Top = 130; $dialogknopf.Width = 100
$dialogknopf.Add_Click({ [void][System.Windows.Forms.MessageBox]::Show("Dialogprobe offen", "Dialogprobe") })
$form.Controls.Add($dialogknopf)
$fertig = New-Object System.Windows.Forms.Button
$fertig.Text = "Fertig"; $fertig.Left = 20; $fertig.Top = 130; $fertig.Width = 100
$fertig.Add_Click({ $form.Close() })
$form.Controls.Add($fertig)
[void]$form.ShowDialog()
