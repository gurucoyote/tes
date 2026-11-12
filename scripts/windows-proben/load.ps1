# One-shot load report without performance counters: Get-Counter fails on this
# machine ("Index auf ein NULL-Array"), so the WMI formatted classes are used.
# Usage: powershell -ExecutionPolicy Bypass -File load.ps1

"== CPU"
Get-CimInstance Win32_PerfFormattedData_PerfOS_Processor |
  Where-Object { $_.Name -eq '_Total' } |
  ForEach-Object { "total: {0} %, queue: {1}" -f $_.PercentProcessorTime, $_.PercentPrivilegedTime }
Get-CimInstance Win32_PerfFormattedData_PerfOS_System |
  ForEach-Object { "processor queue length: {0}, threads: {1}" -f $_.ProcessorQueueLength, $_.Threads }

"== Memory"
Get-CimInstance Win32_PerfFormattedData_PerfOS_Memory |
  ForEach-Object {
    "available: {0:N0} MB, committed: {1:N0} MB, commit limit: {2:N0} MB" -f ($_.AvailableMBytes), ($_.CommittedBytes/1MB), ($_.CommitLimit/1MB)
    "pages/sec: {0}, page faults/sec: {1}, cache: {2:N0} MB" -f $_.PagesPersec, $_.PageFaultsPersec, ($_.CacheBytes/1MB)
  }

"== Top CPU processes"
Get-CimInstance Win32_PerfFormattedData_PerfProc_Process |
  Where-Object { $_.Name -notin @('_Total','Idle') } |
  Sort-Object PercentProcessorTime -Descending | Select-Object -First 12 |
  ForEach-Object { "{0,-30} {1,4} %  {2,7:N0} MB" -f $_.Name, $_.PercentProcessorTime, ($_.WorkingSetPrivate/1MB) }

"== Disk"
Get-CimInstance Win32_PerfFormattedData_PerfDisk_LogicalDisk |
  Where-Object { $_.Name -ne '_Total' } |
  ForEach-Object { "{0}: {1} % busy, queue {2}, {3:N1} ms/transfer, free {4:N0} GB" -f $_.Name, $_.PercentDiskTime, $_.CurrentDiskQueueLength, ($_.AvgDisksecPerTransfer*1000), ($_.FreeMegabytes/1024) }

"== Disk total"
Get-CimInstance Win32_PerfFormattedData_PerfDisk_PhysicalDisk |
  Where-Object { $_.Name -eq '_Total' } |
  ForEach-Object { "{0} % busy, queue {1}, {2:N1} ms/transfer, {3:N0} reads/s, {4:N0} writes/s" -f $_.PercentDiskTime, $_.CurrentDiskQueueLength, ($_.AvgDisksecPerTransfer*1000), $_.DiskReadsPersec, $_.DiskWritesPersec }

"== Network"
Get-CimInstance Win32_PerfFormattedData_Tcpip_NetworkInterface |
  Where-Object { $_.BytesTotalPersec -gt 0 } |
  ForEach-Object { "{0}: in {1:N0} B/s, out {2:N0} B/s" -f $_.Name, $_.BytesReceivedPersec, $_.BytesSentPersec }
