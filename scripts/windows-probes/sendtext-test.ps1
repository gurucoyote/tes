# Test for tes --send-text: brings the Word window to the front itself (the
# test does this, not tes), then runs tes twice - dry run and real - and prints
# what tes said. Afterwards the terminal is put back in front.
param([string]$tes = "")
if (-not $tes) {
  $distro = if ($env:WSL_DISTRO_NAME) { $env:WSL_DISTRO_NAME } else { 'Ubuntu' }
  $tes = "\\wsl.localhost\$distro\root\tes\tes32.exe"
}
$ErrorActionPreference = "Stop"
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
& $tes --focused 2>&1 | ForEach-Object { "  $_" }

Write-Output "=== dry-run"
& $tes --send-text "Hallo aus tes" --in Word --dry-run --yes 2>&1 | ForEach-Object { "  $_" }
Write-Output "=== focused before real"
& $tes --focused 2>&1 | ForEach-Object { "  $_" }
Write-Output "=== real"
& $tes --send-text "Hallo aus tes" --in Word --yes 2>&1 | ForEach-Object { "  $_" }

Start-Sleep -Milliseconds 300
[void]$wshell.AppActivate("Terminal")
