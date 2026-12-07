# Compare the startup of tes from the WSL share (\\wsl.localhost, 9p) with a
# local copy on NTFS. The copy is temporary and removed at the end.
# Alternating rounds, so the load of the machine hits both paths the same way.
# Usage: powershell -ExecutionPolicy Bypass -File compare-paths.ps1

param([string]$tes = "")
if (-not $tes) {
  $distro = if ($env:WSL_DISTRO_NAME) { $env:WSL_DISTRO_NAME } else { 'Ubuntu' }
  $tes = "\\wsl.localhost\$distro\root\tes\tes32.exe"
}
$unc = $tes
$local = Join-Path $env:TEMP 'tes32-local-test.exe'

if (-not (Test-Path $local)) {
  Copy-Item -LiteralPath $unc -Destination $local -Force
}
"size unc  : {0:N0} bytes" -f (Get-Item -LiteralPath $unc).Length
"size local: {0:N0} bytes  ({1})" -f (Get-Item -LiteralPath $local).Length, $local
""

function RunRound($label, $exe, [string[]]$args, $n) {
  $times = @()
  for ($i = 0; $i -lt $n; $i++) {
    $sw = [System.Diagnostics.Stopwatch]::StartNew()
    & $exe @args | Out-Null
    $sw.Stop()
    $times += $sw.Elapsed.TotalMilliseconds
  }
  $sorted = $times | Sort-Object
  $median = if ($sorted.Count % 2 -eq 1) { $sorted[[int](($sorted.Count - 1) / 2)] }
            else { ($sorted[$sorted.Count / 2 - 1] + $sorted[$sorted.Count / 2]) / 2 }
  "{0,-22} min {1,6:N0}  median {2,6:N0}  max {3,6:N0} ms" -f $label, $sorted[0], $median, $sorted[-1]
}

"== first touch after the copy"
RunRound 'unc   version (cold)' $unc @('version') 1
RunRound 'local version (cold)' $local @('version') 1
""

"== alternating rounds, 10 runs each"
RunRound 'unc   version' $unc @('version') 10
RunRound 'local version' $local @('version') 10
RunRound 'unc   version' $unc @('version') 10
RunRound 'local version' $local @('version') 10
""

"== the UIA work, 6 runs each (same tree, different start)"
RunRound 'unc   windows' $unc @('windows') 6
RunRound 'local windows' $local @('windows') 6
RunRound 'unc   windows' $unc @('windows') 6
RunRound 'local windows' $local @('windows') 6
""

"== dialog report, 4 runs each"
RunRound 'unc   report' $unc @('report') 4
RunRound 'local report' $local @('report') 4
""

Remove-Item -LiteralPath $local -Force -ErrorAction SilentlyContinue
"copy removed: {0}" -f (-not (Test-Path $local))
