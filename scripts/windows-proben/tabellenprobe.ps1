# Aligned rows: label and field on the same line. That is a table, not two
# columns, and reading order must go row by row - the counterpart to
# spaltenprobe.ps1, where the columns are staggered.
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

$form = New-Object System.Windows.Forms.Form
$form.Text = "Tabellenprobe"
$form.Width = 640
$form.Height = 320
$form.StartPosition = "CenterScreen"
$form.Font = New-Object System.Drawing.Font("Segoe UI", 11)

$rows = @(
    @("Name", "Meier"),
    @("Ort", "Bremen"),
    @("Nummer", "4711")
)

$y = 30
foreach ($r in $rows) {
    $l = New-Object System.Windows.Forms.Label
    $l.Text = $r[0]
    $l.Left = 20
    $l.Top = $y + 4
    $l.Width = 140
    $form.Controls.Add($l)

    $f = New-Object System.Windows.Forms.TextBox
    $f.Text = $r[1]
    $f.Left = 300
    $f.Top = $y
    $f.Width = 250
    $form.Controls.Add($f)

    $y += 50
}

[void]$form.ShowDialog()
