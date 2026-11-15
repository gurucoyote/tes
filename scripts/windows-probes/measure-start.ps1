# Measure the startup time of a Windows executable from the Windows side.
# Usage: powershell -ExecutionPolicy Bypass -File measure-start.ps1 PATH [RUNS] [ARGS...]
param(
  [Parameter(Mandatory=$true)][string]$Path,
  [int]$Runs = 10,
  [string[]]$CmdArgs = @("version")
)
$times = @()
for ($i = 0; $i -lt $Runs; $i++) {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  & $Path @CmdArgs | Out-Null
  $sw.Stop()
  $times += $sw.Elapsed.TotalMilliseconds
}
$sorted = $times | Sort-Object
$median = if ($sorted.Count % 2 -eq 1) {
  $sorted[[int](($sorted.Count - 1) / 2)]
} else {
  ($sorted[$sorted.Count / 2 - 1] + $sorted[$sorted.Count / 2]) / 2
}
$size = (Get-Item $Path).Length
"{0}`n  runs {1}  min {2:N1} ms  median {3:N1} ms  max {4:N1} ms  size {5:N0} bytes" -f `
  (Split-Path $Path -Leaf), $Runs, $sorted[0], $median, $sorted[-1], $size
