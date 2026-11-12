# Klickt den Knopf "Zaehlen" der Hakenprobe ueber die echte Fensterlage (Win32),
# nicht ueber die Rechteckangabe aus UIA. Gibt Fensterrechteck, Knopfrechteck,
# Cursorposition und das getroffene Fenster aus.
Add-Type -TypeDefinition @"
using System;
using System.Text;
using System.Runtime.InteropServices;
public class Probe {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left, Top, Right, Bottom; }
  public delegate bool EnumProc(IntPtr h, IntPtr p);
  [DllImport("user32.dll")] public static extern bool EnumWindows(EnumProc cb, IntPtr p);
  [DllImport("user32.dll")] public static extern bool EnumChildWindows(IntPtr parent, EnumProc cb, IntPtr p);
  [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern int GetWindowTextW(IntPtr h, StringBuilder s, int n);
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
  [DllImport("user32.dll")] public static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr after, int x, int y, int cx, int cy, uint f);
  [DllImport("user32.dll")] public static extern IntPtr WindowFromPoint(POINT p);
  [DllImport("user32.dll")] public static extern IntPtr GetAncestor(IntPtr h, uint f);
  [StructLayout(LayoutKind.Sequential)] public struct POINT { public int x, y; }
  [DllImport("user32.dll")] public static extern void mouse_event(uint f, uint dx, uint dy, uint d, int e);
}
"@
$found = [IntPtr]::Zero
$cb = [Probe+EnumProc]{
  param($h, $p)
  if (-not [Probe]::IsWindowVisible($h)) { return $true }
  $sb = New-Object System.Text.StringBuilder 256
  [void][Probe]::GetWindowTextW($h, $sb, 256)
  if ($sb.ToString() -eq "Hakenprobe") { $script:found = $h; return $false }
  return $true
}
[void][Probe]::EnumWindows($cb, [IntPtr]::Zero)
if ($found -eq [IntPtr]::Zero) { "kein Fenster Hakenprobe"; exit 1 }
[void][Probe]::SetForegroundWindow($found)
# Ueber alles legen: das Terminal ist topmost und deckt die Probe sonst zu
# (gemessen 23:14: der Treffer an der Knopfposition war das Terminal).
[void][Probe]::SetWindowPos($found, [IntPtr](-1), 0, 0, 0, 0, 0x0001 -bor 0x0002)
Start-Sleep -Milliseconds 400

$wr = New-Object Probe+RECT
[void][Probe]::GetWindowRect($found, [ref]$wr)
"fenster: $($wr.Left),$($wr.Top) bis $($wr.Right),$($wr.Bottom)"

$btn = [IntPtr]::Zero
$cbc = [Probe+EnumProc]{
  param($h, $p)
  $sb = New-Object System.Text.StringBuilder 256
  [void][Probe]::GetWindowTextW($h, $sb, 256)
  # Umlaute meiden: PowerShell 5.1 liest die Datei ohne BOM als ANSI, dann
  # kommt "Zaehlen" nie als "Zählen" an. Der Knopf endet auf "hlen".
  if ($sb.ToString().EndsWith("hlen")) { $script:btn = $h; return $false }
  return $true
}
[void][Probe]::EnumChildWindows($found, $cbc, [IntPtr]::Zero)
if ($btn -eq [IntPtr]::Zero) { "kein Knopf Zählen"; exit 1 }

$br = New-Object Probe+RECT
[void][Probe]::GetWindowRect($btn, [ref]$br)
"knopf: $($br.Left),$($br.Top) bis $($br.Right),$($br.Bottom)"

$cx = [int](($br.Left + $br.Right) / 2)
$cy = [int](($br.Top + $br.Bottom) / 2)
[void][Probe]::SetCursorPos($cx, $cy)
Start-Sleep -Milliseconds 250
Add-Type -AssemblyName System.Windows.Forms
$pos = [System.Windows.Forms.Cursor]::Position
"cursor: $($pos.X),$($pos.Y)"

$pt = New-Object Probe+POINT
$pt.x = $cx; $pt.y = $cy
$hit = [Probe]::WindowFromPoint($pt)
$hitRoot = [Probe]::GetAncestor($hit, 2)
$hs = New-Object System.Text.StringBuilder 256
[void][Probe]::GetWindowTextW($hitRoot, $hs, 256)
"treffer bei $cx,$cy : " + $hs.ToString()

[Probe]::mouse_event(0x0002, 0, 0, 0, 0)
Start-Sleep -Milliseconds 90
[Probe]::mouse_event(0x0004, 0, 0, 0, 0)
"geklickt auf $cx,$cy"
