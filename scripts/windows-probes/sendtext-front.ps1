# Holds the Word window in front for a few seconds while chen32.exe runs from
# WSL. chen is started on the Linux side on purpose: a Windows console started
# from PowerShell would steal the foreground itself, and chen would then refuse
# - correctly - to type.
$ErrorActionPreference = "Stop"
$ready = "/mnt/c/Users/Public/chen-front.ready"
if (Test-Path $ready) { Remove-Item $ready }
$winReady = "C:\Users\Public\chen-front.ready"

Add-Type @"
using System;
using System.Runtime.InteropServices;
public class Win {
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hwnd);
  [DllImport("user32.dll")] public static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr hwnd, IntPtr pid);
  [DllImport("kernel32.dll")] public static extern uint GetCurrentThreadId();
  [DllImport("user32.dll")] public static extern bool AttachThreadInput(uint attach, uint attachTo, bool doAttach);
}
"@

$word = Get-Process WINWORD | Where-Object { $_.MainWindowHandle -ne 0 } | Select-Object -First 1
if (-not $word) { Write-Output "no Word window"; exit 1 }
# AttachThreadInput is the workaround for the foreground lock and, unlike a
# synthetic Alt press, it does not open the task switcher.
$fg = [Win]::GetForegroundWindow()
$fgThread = [Win]::GetWindowThreadProcessId($fg, [IntPtr]::Zero)
$self = [Win]::GetCurrentThreadId()
[void][Win]::AttachThreadInput($self, $fgThread, $true)
$ok = [Win]::SetForegroundWindow($word.MainWindowHandle)
[void][Win]::AttachThreadInput($self, $fgThread, $false)
Write-Output "setForeground: $ok for $($word.MainWindowTitle)"

Set-Content -Path $winReady -Value "ready"
Start-Sleep -Seconds 20

$wshell = New-Object -ComObject WScript.Shell
[void]$wshell.AppActivate("Terminal")
Write-Output "done"
