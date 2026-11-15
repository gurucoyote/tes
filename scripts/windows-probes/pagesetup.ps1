# Opens a real Word dialog with two columns of fields: Seite einrichten
# (margins left/right on one line, top/bottom on another). Used to check the
# reading order against an Office dialog instead of only against probes.
$ErrorActionPreference = "Stop"
$word = New-Object -ComObject Word.Application
$word.Visible = $true
Start-Sleep -Seconds 2
try {
  $word.Dialogs.Item(178).Show() | Out-Null   # wdDialogFilePageSetup
} catch {
  Write-Output "dialog failed: $_"
}
Start-Sleep -Seconds 120
$word.Quit()
