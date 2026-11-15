# Who holds the memory. PrivateMemorySize64 is the commit a process asked for
# (Private Bytes), WorkingSet64 is what is resident right now. The commit sum
# is what shows up against the commit limit.
# Usage: powershell -ExecutionPolicy Bypass -File memory.ps1 [TOP]

param([int]$Top = 20)

$all = Get-Process | Where-Object { $_.PrivateMemorySize64 -gt 0 }
$sumPrivate = ($all | Measure-Object PrivateMemorySize64 -Sum).Sum / 1GB
$sumWs = ($all | Measure-Object WorkingSet64 -Sum).Sum / 1GB
"processes with memory: {0}" -f $all.Count
"commit (private bytes) total: {0:N2} GB" -f $sumPrivate
"working set total:            {0:N2} GB" -f $sumWs
""

"== top {0} by commit" -f $Top
$all | Sort-Object PrivateMemorySize64 -Descending | Select-Object -First $Top |
  ForEach-Object { "{0,-34} {1,8:N0} MB commit {2,8:N0} MB resident  {3,5} threads" -f $_.ProcessName, ($_.PrivateMemorySize64/1MB), ($_.WorkingSet64/1MB), $_.Threads.Count }

""
"== grouped by program"
$all | Group-Object ProcessName |
  Select-Object Name, Count, @{n='CommitMB';e={[math]::Round((($_.Group | Measure-Object PrivateMemorySize64 -Sum).Sum)/1MB)}} |
  Sort-Object CommitMB -Descending | Select-Object -First 15 |
  ForEach-Object { "{0,-34} {1,4} procs {2,8:N0} MB" -f $_.Name, $_.Count, $_.CommitMB }

""
"== the named suspects"
foreach ($n in @('Memory Compression','vmmemWSL','vmmem','MsMpEng','guardxservice_x64','chrome','msedgewebview2','OUTLOOK','WINWORD','EXCEL','nvda','explorer')) {
  $p = Get-Process -Name $n -ErrorAction SilentlyContinue
  if ($p) {
    "{0,-26} {1,4} procs {2,8:N0} MB commit {3,8:N0} MB resident" -f $n, $p.Count, ((($p | Measure-Object PrivateMemorySize64 -Sum).Sum)/1MB), ((($p | Measure-Object WorkingSet64 -Sum).Sum)/1MB)
  }
}

""
"== commit limit"
Get-CimInstance Win32_OperatingSystem | ForEach-Object {
  "commit limit: {0:N0} MB, commit charge: {1:N0} MB, physical: {2:N0} MB" -f ($_.TotalVirtualMemorySize), ($_.TotalVirtualMemorySize - $_.FreeVirtualMemory), $_.TotalVisibleMemorySize
}
