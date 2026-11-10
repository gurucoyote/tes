# Fields that typing must refuse: a password field (PasswordChar set) and a
# read-only field. Run, then try: chen32.exe --type "x" --field "Passwort"
# --in Passwortprobe --yes
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Passwortprobe"
$form.Width = 520
$form.Height = 260
$form.StartPosition = "CenterScreen"
$form.Font = New-Object System.Drawing.Font("Segoe UI", 11)

$label = New-Object System.Windows.Forms.Label
$label.Text = "Passwort"
$label.Left = 20
$label.Top = 24
$label.Width = 140
$form.Controls.Add($label)

$secret = New-Object System.Windows.Forms.TextBox
$secret.Name = "Passwort"
$secret.Left = 180
$secret.Top = 20
$secret.Width = 280
$secret.UseSystemPasswordChar = $true
$form.Controls.Add($secret)

$label2 = New-Object System.Windows.Forms.Label
$label2.Text = "Fest"
$label2.Left = 20
$label2.Top = 78
$label2.Width = 140
$form.Controls.Add($label2)

$readonly = New-Object System.Windows.Forms.TextBox
$readonly.Name = "Fest"
$readonly.Text = "unveraenderlich"
$readonly.Left = 180
$readonly.Top = 74
$readonly.Width = 280
$readonly.ReadOnly = $true
$form.Controls.Add($readonly)

$normal = New-Object System.Windows.Forms.TextBox
$normal.Name = "Notiz"
$normal.Left = 180
$normal.Top = 128
$normal.Width = 280
$form.Controls.Add($normal)

$label3 = New-Object System.Windows.Forms.Label
$label3.Text = "Notiz"
$label3.Left = 20
$label3.Top = 132
$label3.Width = 140
$form.Controls.Add($label3)

[void]$form.ShowDialog()
