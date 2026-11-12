# Focus the OK button of the chen gui probe window and send Enter, so the
# "Enter activates the focused button" behaviour can be tested without a human
# at the keyboard.
#
# Usage: powershell -ExecutionPolicy Bypass -File press-enter.ps1 -Title "chen gui Beispiel" -Button "OK"

param(
  [string]$Title = "chen gui Beispiel",
  [string]$ButtonText = "OK"
)

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;

public class Presser {
    [DllImport("user32.dll", CharSet=CharSet.Unicode)]
    public static extern IntPtr FindWindowW(string cls, string title);
    [DllImport("user32.dll", CharSet=CharSet.Unicode)]
    public static extern IntPtr FindWindowExW(IntPtr parent, IntPtr after, string cls, string title);
    [DllImport("user32.dll")]
    public static extern bool SetForegroundWindow(IntPtr h);
    [DllImport("user32.dll")]
    public static extern IntPtr SetFocus(IntPtr h);
    [DllImport("user32.dll", CharSet=CharSet.Unicode)]
    public static extern int GetWindowTextW(IntPtr h, StringBuilder sb, int max);
    [DllImport("user32.dll")]
    public static extern bool EnumChildWindows(IntPtr parent, EnumProc proc, IntPtr param);
    [DllImport("user32.dll")]
    public static extern uint SendInput(uint n, INPUT[] inputs, int size);
    [DllImport("user32.dll", CharSet=CharSet.Unicode)]
    public static extern IntPtr SendMessageW(IntPtr h, uint msg, IntPtr w, IntPtr l);
    [DllImport("user32.dll")]
    public static extern IntPtr GetForegroundWindow();
    [DllImport("user32.dll")]
    public static extern IntPtr GetFocus();

    public static IntPtr GetForeground() { return GetForegroundWindow(); }

    public delegate bool EnumProc(IntPtr h, IntPtr param);

    [StructLayout(LayoutKind.Sequential)]
    public struct INPUT {
        public uint type;
        public KEYBDINPUT ki;
        public uint pad1, pad2;
    }
    [StructLayout(LayoutKind.Sequential)]
    public struct KEYBDINPUT {
        public ushort wVk, wScan;
        public uint dwFlags, time;
        public IntPtr dwExtraInfo;
    }

    public static IntPtr FindButton(IntPtr parent, string text) {
        IntPtr found = IntPtr.Zero;
        EnumChildWindows(parent, delegate(IntPtr child, IntPtr p) {
            var sb = new StringBuilder(256);
            GetWindowTextW(child, sb, 256);
            if (sb.ToString() == text) { found = child; return false; }
            return true;
        }, IntPtr.Zero);
        return found;
    }

    public static bool PressEnter() {
        var inp = new INPUT[2];
        inp[0].type = 1; inp[0].ki.wVk = 0x0D;
        inp[1].type = 1; inp[1].ki.wVk = 0x0D; inp[1].ki.dwFlags = 2; // KEYEVENTF_KEYUP
        return SendInput(2, inp, Marshal.SizeOf(typeof(INPUT))) == 2;
    }
}
'@

$win = [Presser]::FindWindowW([NullString]::Value, $Title)
if ($win -eq [IntPtr]::Zero) {
    "FAIL: window not found, listing candidates:"
    [Presser]::EnumChildWindows([IntPtr]::Zero, [Presser+EnumProc]{
        param($h, $p)
        $sb = New-Object System.Text.StringBuilder 256
        [void][Presser]::GetWindowTextW($h, $sb, 256)
        if ($sb.Length -gt 0) { "  [$h] $($sb.ToString())" }
        return $true
    }, [IntPtr]::Zero) | Out-Null
    exit 1
}
"window: $win"

[void][Presser]::SetForegroundWindow($win)
Start-Sleep -Milliseconds 600
"foreground now: $([Presser]::GetForeground())  (window=$win)"

$btn = [Presser]::FindButton($win, $ButtonText)
if ($btn -eq [IntPtr]::Zero) { "FAIL: button '$ButtonText' not found"; exit 1 }
"button: $btn"

[void][Presser]::SetFocus($btn)
Start-Sleep -Milliseconds 300
"focus now: $([Presser]::GetFocus())  (button=$btn)"
"focus set, sending Enter"
[void][Presser]::PressEnter()
Start-Sleep -Milliseconds 400

# Direct path: a WM_KEYDOWN for VK_RETURN sent to the button itself. This is
# what the subclass in chen gui handles; it works without foreground rights.
"direct WM_KEYDOWN to the button"
[void][Presser]::SendMessageW($btn, 0x0100, [IntPtr]0x0D, [IntPtr]::Zero)
Start-Sleep -Milliseconds 600
"sent"
