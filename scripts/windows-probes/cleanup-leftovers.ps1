# List the leftovers found on 12.11.2026: COM host processes of the shell and
# Office processes that have no main window. Only -Stop ends them: an open
# folder window can have the same command line, and a hidden Office can hold
# unsaved work of a program that automates it.
# Usage: powershell -ExecutionPolicy Bypass -File cleanup-leftovers.ps1 [-Stop]

param([switch]$Stop)

function CommitOf($p) { ($p | Measure-Object PrivateMemorySize64 -Sum).Sum / 1MB }

"== explorer COM hosts (SeparateMultipleProcessExplorerHost)"
# The real shell runs as "C:\Windows\Explorer.EXE" without /factory.
# Everything with /factory is a per-window host; it may still have its window.
$hosts = Get-CimInstance Win32_Process -Filter "Name='explorer.exe'" |
  Where-Object { $_.CommandLine -like '*/factory,*' }
$hostProcs = $hosts | ForEach-Object { Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue }
"found {0}, commit {1:N0} MB" -f $hosts.Count, (CommitOf $hostProcs)
foreach ($h in $hosts) { "  pid {0}  started {1}" -f $h.ProcessId, $h.CreationDate }

if ($Stop) {
  $hosts | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }
  Start-Sleep -Milliseconds 800
  $left = (Get-CimInstance Win32_Process -Filter "Name='explorer.exe'" |
    Where-Object { $_.CommandLine -like '*/factory,*' }).Count
  "after: {0} left" -f $left
}

""
"== office processes without a main window"
foreach ($name in @('WINWORD', 'EXCEL')) {
  $orphans = Get-Process -Name $name -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -eq 0 }
  $withWindow = Get-Process -Name $name -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 }
  "{0}: {1} without window ({2:N0} MB), {3} with window" -f $name, $orphans.Count, (CommitOf $orphans), $withWindow.Count
  foreach ($o in $orphans) { "  pid {0}  started {1}  commit {2:N0} MB" -f $o.Id, $o.StartTime, ($o.PrivateMemorySize64/1MB) }
  if ($Stop -and $orphans.Count -gt 0) {
    $orphans | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Milliseconds 500
    $still = (Get-Process -Name $name -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -eq 0 }).Count
    "after: {0} left without window" -f $still
  }
}

""
"== summary"
$all = Get-Process
"commit total now: {0:N0} MB, processes: {1}" -f (CommitOf $all), $all.Count
"shell alive: {0}" -f ((Get-Process -Name explorer -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne 0 }).Count -gt 0)
