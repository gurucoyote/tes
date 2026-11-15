# Full flow for the event test: focus the Notepad window, type a sentence with
# real keystrokes, then press Ctrl+W so the "save changes?" prompt appears and
# stays open for inspection.
#
# Usage: powershell -ExecutionPolicy Bypass -File np-flow.ps1 -Title "proben-notiz"

param(
  [string]$Title = "proben-notiz",
  [int]$HoldSeconds = 12
)

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;

public class Flow {
    [DllImport("user32.dll")]
    public static extern bool EnumWindows(EnumProc proc, IntPtr param);
    [DllImport("user32.dll")]
    public static extern bool EnumChildWindows(IntPtr parent, EnumProc proc, IntPtr param);
    [DllImport("user32.dll", CharSet=CharSet.Unicode)]
    public static extern int GetWindowTextW(IntPtr h, StringBuilder sb, int max);
    [DllImport("user32.dll", CharSet=CharSet.Unicode)]
    public static extern int GetClassNameW(IntPtr h, StringBuilder sb, int max);
    [DllImport("user32.dll")]
    public static extern IntPtr GetForegroundWindow();
    [DllImport("user32.dll")]
    public static extern uint GetWindowThreadProcessId(IntPtr h, IntPtr pid);
    [DllImport("kernel32.dll")]
    public static extern uint GetCurrentThreadId();
    [DllImport("user32.dll")]
    public static extern bool AttachThreadInput(uint a, uint b, bool attach);
    [DllImport("user32.dll")]
    public static extern bool SetForegroundWindow(IntPtr h);
    [DllImport("user32.dll")]
    public static extern IntPtr SetFocus(IntPtr h);
    [DllImport("user32.dll")]
    public static extern bool BringWindowToTop(IntPtr h);
    [DllImport("user32.dll")]
    public static extern bool ShowWindow(IntPtr h, int cmd);
    public delegate bool EnumProc(IntPtr h, IntPtr param);

    public static void ForceForeground(IntPtr win) {
        IntPtr fg = GetForegroundWindow();
        uint tFg = GetWindowThreadProcessId(fg, IntPtr.Zero);
        uint tMe = GetCurrentThreadId();
        AttachThreadInput(tMe, tFg, true);
        ShowWindow(win, 9);
        BringWindowToTop(win);
        SetForegroundWindow(win);
        AttachThreadInput(tMe, tFg, false);
    }

    public static IntPtr FindEditor(IntPtr top) {
        IntPtr found = IntPtr.Zero;
        EnumChildWindows(top, delegate(IntPtr child, IntPtr p) {
            var sb = new StringBuilder(256);
            GetClassNameW(child, sb, 256);
            string c = sb.ToString();
            if (c == "RichEditD2DPT" || c == "Edit") { found = child; return false; }
            return true;
        }, IntPtr.Zero);
        return found;
    }
}
'@

$script:win = [IntPtr]::Zero
[Flow]::EnumWindows([Flow+EnumProc]{
    param($h, $p)
    $sb = New-Object System.Text.StringBuilder 512
    [void][Flow]::GetWindowTextW($h, $sb, 512)
    if ($sb.ToString() -like "*$Title*") { $script:win = $h; return $false }
    return $true
}, [IntPtr]::Zero) | Out-Null

if ($script:win -eq [IntPtr]::Zero) { "FAIL: no window with '$Title'"; exit 1 }

[Flow]::ForceForeground($script:win)
Start-Sleep -Milliseconds 600
$fg = [Flow]::GetForegroundWindow()
"foreground matches: $($fg -eq $script:win)"

$edit = [Flow]::FindEditor($script:win)
if ($edit -ne [IntPtr]::Zero) { [void][Flow]::SetFocus($edit); Start-Sleep -Milliseconds 300 }

$w = New-Object -ComObject WScript.Shell
Start-Sleep -Milliseconds 300
$w.SendKeys("Hallo Welt aus der Probe")
"typed"
Start-Sleep -Milliseconds 1200
$w.SendKeys("^w")
"ctrl+w sent"
Start-Sleep -Seconds $HoldSeconds
"holding done"
