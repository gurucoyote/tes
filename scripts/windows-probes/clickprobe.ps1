# Clicks the "Count" button of the button probe at the real window position
# (Win32), not at the rectangle reported by UIA. Prints the window rectangle,
# the button rectangle, the cursor position and the window hit at that point.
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
  if ($sb.ToString() -eq "Button probe") { $script:found = $h; return $false }
  return $true
}
[void][Probe]::EnumWindows($cb, [IntPtr]::Zero)
if ($found -eq [IntPtr]::Zero) { "no window 'Button probe'"; exit 1 }
[void][Probe]::SetForegroundWindow($found)
# Place it above everything: the terminal is topmost and would otherwise cover
# the probe (measured 23:14: the hit at the button position was the terminal).
[void][Probe]::SetWindowPos($found, [IntPtr](-1), 0, 0, 0, 0, 0x0001 -bor 0x0002)
Start-Sleep -Milliseconds 400

$wr = New-Object Probe+RECT
[void][Probe]::GetWindowRect($found, [ref]$wr)
"window: $($wr.Left),$($wr.Top) to $($wr.Right),$($wr.Bottom)"

$btn = [IntPtr]::Zero
$cbc = [Probe+EnumProc]{
  param($h, $p)
  $sb = New-Object System.Text.StringBuilder 256
  [void][Probe]::GetWindowTextW($h, $sb, 256)
  if ($sb.ToString() -eq "Count") { $script:btn = $h; return $false }
  return $true
}
[void][Probe]::EnumChildWindows($found, $cbc, [IntPtr]::Zero)
if ($btn -eq [IntPtr]::Zero) { "no button 'Count'"; exit 1 }

$br = New-Object Probe+RECT
[void][Probe]::GetWindowRect($btn, [ref]$br)
"button: $($br.Left),$($br.Top) to $($br.Right),$($br.Bottom)"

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
"hit at $cx,$cy : " + $hs.ToString()

[Probe]::mouse_event(0x0002, 0, 0, 0, 0)
Start-Sleep -Milliseconds 90
[Probe]::mouse_event(0x0004, 0, 0, 0, 0)
"clicked at $cx,$cy"
