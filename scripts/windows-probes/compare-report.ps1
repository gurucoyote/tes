# Focused A/B: dialog report from the WSL share against the local copy,
# strictly alternating, so a slow moment hits both paths.
# Usage: powershell -ExecutionPolicy Bypass -File compare-report.ps1

param([string]$tes = "")
if (-not $tes) {
  $distro = if ($env:WSL_DISTRO_NAME) { $env:WSL_DISTRO_NAME } else { 'Ubuntu' }
  $tes = "\\wsl.localhost\$distro\root\tes\tes32.exe"
}
$unc = $tes
$local = Join-Path $env:TEMP 'tes32-local-test.exe'
Copy-Item -LiteralPath $unc -Destination $local -Force

function One($exe, [string[]]$args) {
  $sw = [System.Diagnostics.Stopwatch]::StartNew()
  & $exe @args | Out-Null
  $sw.Stop()
  return [math]::Round($sw.Elapsed.TotalMilliseconds)
}

"== report, strictly alternating (unc / local)"
$uncTimes = @(); $locTimes = @()
for ($i = 0; $i -lt 6; $i++) {
  $a = One $unc @('report'); $uncTimes += $a
  $b = One $local @('report'); $locTimes += $b
  "  round {0}: unc {1,5} ms   local {2,5} ms" -f ($i+1), $a, $b
}
"unc   median {0:N0} ms" -f (($uncTimes | Sort-Object)[2..3] | Measure-Object -Average).Average
"local median {0:N0} ms" -f (($locTimes | Sort-Object)[2..3] | Measure-Object -Average).Average
""

"== how many dialogs are on screen right now"
& $unc report | Select-Object -First 3

Remove-Item -LiteralPath $local -Force -ErrorAction SilentlyContinue
"copy removed: {0}" -f (-not (Test-Path $local))
