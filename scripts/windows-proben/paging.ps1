# Second snapshot for the slowness question: paging, swap file, the reader
# itself, and who owns the page faults.
# Usage: powershell -ExecutionPolicy Bypass -File paging.ps1

"== Page faults per process"
Get-CimInstance Win32_PerfFormattedData_PerfProc_Process |
  Where-Object { $_.Name -notin @('_Total','Idle') } |
  Sort-Object PageFaultsPersec -Descending | Select-Object -First 10 |
  ForEach-Object { "{0,-30} {1,8} faults/s  {2,7:N0} MB private" -f $_.Name, $_.PageFaultsPersec, ($_.WorkingSetPrivate/1MB) }

"== Page file"
Get-CimInstance Win32_PageFileUsage | ForEach-Object {
  "{0}: {1:N0} MB used of {2:N0} MB, peak {3:N0} MB" -f $_.Name, $_.CurrentUsage, $_.AllocatedBaseSize, $_.PeakUsage
}
Get-CimInstance Win32_ComputerSystem | ForEach-Object {
  "automatic managed pagefile: {0}" -f $_.AutomaticManagedPagefile
}

"== Screen readers and shells"
Get-Process -Name nvda,nvda_slave,WindowsTerminal,explorer,StartMenuExperienceHost,SearchHost,ShellExperienceHost -ErrorAction SilentlyContinue |
  ForEach-Object { "{0,-26} pid {1,-7} {2,7:N0} MB  {3,6:N0} threads" -f $_.ProcessName, $_.Id, ($_.WorkingSet64/1MB), $_.Threads.Count }

"== Chrome footprint"
$chrome = Get-Process -Name chrome -ErrorAction SilentlyContinue
"chrome processes: {0}, working set total: {1:N0} MB" -f $chrome.Count, (($chrome | Measure-Object WorkingSet64 -Sum).Sum/1MB)

"== Committed by process (top 8)"
Get-CimInstance Win32_PerfFormattedData_PerfProc_Process |
  Where-Object { $_.Name -notin @('_Total','Idle') } |
  Sort-Object WorkingSetPrivate -Descending | Select-Object -First 8 |
  ForEach-Object { "{0,-30} {1,7:N0} MB private  {2,6:N0} threads" -f $_.Name, ($_.WorkingSetPrivate/1MB), $_.ThreadCount }

"== DPC and interrupt time"
Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor |
  Where-Object { $_.Name -eq '_Total' } |
  ForEach-Object { "DPC {0} %, interrupt {1} %, privileged {2} %" -f $_.PercentDPCTime, $_.PercentInterruptTime, $_.PercentPrivilegedTime }
