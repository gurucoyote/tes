# Test for chen --send-text: brings the Word window to the front itself (the
# test does this, not chen), then runs chen twice - dry run and real - and prints
# what chen said. Afterwards the terminal is put back in front.
$ErrorActionPreference = "Stop"
$chen = "\\wsl.localhost\golang\root\esar\tools\go\chen\chen32.exe"
$wshell = New-Object -ComObject WScript.Shell

$title = $null
foreach ($p in Get-Process WINWORD -ErrorAction SilentlyContinue) {
  if ($p.MainWindowTitle) { $title = $p.MainWindowTitle }
}
if (-not $title) { Write-Output "no Word window found"; exit 1 }
Write-Output "activating: $title"
# A background process may not take the foreground; the Alt press makes this
# process the owner of the input queue, then SetForegroundWindow works.
Add-Type @"
using System;
using System.Runtime.InteropServices;
public class Win {
  [DllImport("user32.dll")] public static extern void keybd_event(byte vk, byte scan, uint flags, UIntPtr extra);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hwnd);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
}
"@
$word = Get-Process WINWORD | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
[Win]::keybd_event(0x12, 0, 0, [UIntPtr]::Zero)
[Win]::keybd_event(0x12, 0, 2, [UIntPtr]::Zero)
Start-Sleep -Milliseconds 200
$ok = [Win]::SetForegroundWindow($word.MainWindowHandle)
Start-Sleep -Milliseconds 1200
Write-Output "appactivate: $ok"
Write-Output "=== focused now"
& $chen --focused 2>&1 | ForEach-Object { "  $_" }

Write-Output "=== dry-run"
& $chen --send-text "Hallo aus chen" --in Word --dry-run --yes 2>&1 | ForEach-Object { "  $_" }
Write-Output "=== focused before real"
& $chen --focused 2>&1 | ForEach-Object { "  $_" }
Write-Output "=== real"
& $chen --send-text "Hallo aus chen" --in Word --yes 2>&1 | ForEach-Object { "  $_" }

Start-Sleep -Milliseconds 300
[void]$wshell.AppActivate("Terminal")
