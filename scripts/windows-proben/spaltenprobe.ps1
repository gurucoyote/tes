# Two columns of text, deliberately staggered: the right column starts lower and
# its lines do not line up with the left ones. A pure "top, then left" sort
# interleaves both columns line by line; reading order should walk the left
# column first and the right column after it.
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Spaltenprobe"
$form.Width = 700
$form.Height = 460
$form.StartPosition = "CenterScreen"
$form.Font = New-Object System.Drawing.Font("Segoe UI", 11)

$left = @("Links eins", "Links zwei", "Links drei", "Links vier")
$right = @("Rechts eins", "Rechts zwei", "Rechts drei", "Rechts vier")

$y = 50
foreach ($t in $right) {
    $l = New-Object System.Windows.Forms.Label
    $l.Text = $t
    $l.Left = 320
    $l.Top = $y
    $l.Width = 240
    $form.Controls.Add($l)
    $y += 44
}

$y = 20
foreach ($t in $left) {
    $l = New-Object System.Windows.Forms.Label
    $l.Text = $t
    $l.Left = 20
    $l.Top = $y
    $l.Width = 240
    $form.Controls.Add($l)
    $y += 44
}

$foot = New-Object System.Windows.Forms.Label
$foot.Text = "Fusszeile ueber beide Spalten"
$foot.Left = 20
$foot.Top = 260
$foot.Width = 560
$form.Controls.Add($foot)

[void]$form.ShowDialog()
