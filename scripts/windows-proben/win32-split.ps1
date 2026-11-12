# Feasibility probe: a plain Win32 window (no WinForms, no toolkit) with a
# SysTreeView32 on the left and a SysListView32 on the right, both resized in
# WM_SIZE. This is the shape of an explorer-like dialog, and it answers
# whether chen can build such a thing and whether the UIA tree shows it.
#
# Run: powershell -ExecutionPolicy Bypass -File win32-split.ps1 [-Seconds 20]
param([int]$Seconds = 20)

Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;

public class SplitProbe {
    [DllImport("user32.dll", SetLastError=true, CharSet=CharSet.Unicode)]
    static extern IntPtr CreateWindowExW(uint ex, string cls, string name, uint style,
        int x, int y, int w, int h, IntPtr parent, IntPtr menu, IntPtr inst, IntPtr param);
    [DllImport("user32.dll")] static extern IntPtr DefWindowProc(IntPtr h, uint m, IntPtr w, IntPtr l);
    [DllImport("user32.dll")] static extern bool DestroyWindow(IntPtr h);
    [DllImport("user32.dll")] static extern bool GetClientRect(IntPtr h, out RECT r);
    [DllImport("user32.dll")] static extern bool SetWindowPos(IntPtr h, IntPtr after, int x, int y, int w, int h2, uint flags);
    [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern IntPtr SendMessageW(IntPtr h, uint msg, IntPtr w, IntPtr l);
    [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern IntPtr SendMessageW(IntPtr h, uint msg, IntPtr w, string l);
    [DllImport("user32.dll")] static extern IntPtr GetStockObject(int i);
    [DllImport("user32.dll")] static extern IntPtr LoadCursor(IntPtr inst, IntPtr name);
    [DllImport("kernel32.dll")] static extern IntPtr GetModuleHandle(string name);
    [DllImport("comctl32.dll")] static extern bool InitCommonControlsEx(ref INITCOMMONCONTROLSEX icc);
    [DllImport("user32.dll")] static extern IntPtr SetTimer(IntPtr h, IntPtr id, uint ms, IntPtr proc);

    [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
    [StructLayout(LayoutKind.Sequential, CharSet=CharSet.Unicode)] public struct WNDCLASS {
        public uint style; public IntPtr lpfnWndProc; public int cbClsExtra, cbWndExtra;
        public IntPtr hInstance, hIcon, hCursor, hbrBackground; public string lpszMenuName, lpszClassName;
    }
    [StructLayout(LayoutKind.Sequential)] public struct INITCOMMONCONTROLSEX { public uint size, icc; }

    delegate IntPtr WndProcDelegate(IntPtr h, uint m, IntPtr w, IntPtr l);
    static WndProcDelegate keepAlive;   // must not be garbage collected

    const uint WS_OVERLAPPEDWINDOW = 0x00CF0000, WS_CHILD = 0x40000000, WS_VISIBLE = 0x10000000;
    const uint WS_BORDER = 0x00800000, WM_SIZE = 0x0005, WM_TIMER = 0x0113, WM_DESTROY = 0x0002;
    const uint TVS_HASBUTTONS = 0x0001, TVS_HASLINES = 0x0002, TVS_LINESATROOT = 0x0004;
    const uint LVS_REPORT = 0x0001, LVM_INSERTCOLUMNW = 0x1061, TVM_INSERTITEMW = 0x1100;
    const uint SWP_NOZORDER = 0x0004;
    const int DEFAULT_GUI_FONT = 17;

    static IntPtr tree, list, frame;

    public static void Run(int seconds) {
        var icc = new INITCOMMONCONTROLSEX();
        icc.size = (uint)Marshal.SizeOf(icc);
        icc.icc = 0x0000FFFF;   // all common controls: tree view, list view, ...
        InitCommonControlsEx(ref icc);

        IntPtr inst = GetModuleHandle(null);
        keepAlive = new WndProcDelegate(Proc);
        var wc = new WNDCLASS();
        wc.style = 0x0002;      // CS_HREDRAW | CS_VREDRAW
        wc.lpfnWndProc = Marshal.GetFunctionPointerForDelegate(keepAlive);
        wc.hInstance = inst;
        wc.hCursor = LoadCursor(IntPtr.Zero, (IntPtr)32512);
        wc.hbrBackground = (IntPtr)6;
        wc.lpszClassName = "chenSplitProbe";
        if (!RegisterClassW(ref wc))
            throw new Exception("RegisterClassW failed: " + Marshal.GetLastWin32Error());

        frame = CreateWindowExW(0, "chenSplitProbe", "chen win32 split probe",
            WS_OVERLAPPEDWINDOW, 200, 120, 820, 480, IntPtr.Zero, IntPtr.Zero, inst, IntPtr.Zero);
        if (frame == IntPtr.Zero)
            throw new Exception("CreateWindowExW failed: " + Marshal.GetLastWin32Error());
        ShowWindow(frame, 5);   // SW_SHOW
        UpdateWindow(frame);

        // Children are created in WM_CREATE-like fashion right after the frame.
        tree = CreateWindowExW(0, "SysTreeView32", "",
            WS_CHILD | WS_VISIBLE | WS_BORDER | TVS_HASBUTTONS | TVS_HASLINES | TVS_LINESATROOT,
            0, 0, 240, 400, frame, IntPtr.Zero, inst, IntPtr.Zero);
        list = CreateWindowExW(0, "SysListView32", "",
            WS_CHILD | WS_VISIBLE | WS_BORDER | LVS_REPORT,
            250, 0, 540, 400, frame, IntPtr.Zero, inst, IntPtr.Zero);

        SendMessageW(tree, 0x0030, (IntPtr)DEFAULT_GUI_FONT, IntPtr.Zero);  // WM_SETFONT
        SendMessageW(list, 0x0030, (IntPtr)DEFAULT_GUI_FONT, IntPtr.Zero);

        for (int i = 0; i < 3; i++)
            SendMessageW(tree, TVM_INSERTITEMW, IntPtr.Zero, "Ordner " + (i + 1));
        SendMessageW(list, LVM_INSERTCOLUMNW, IntPtr.Zero, "Name");
        SendMessageW(list, LVM_INSERTCOLUMNW, (IntPtr)1, "Groesse");

        SetTimer(frame, (IntPtr)1, (uint)(seconds * 1000), IntPtr.Zero);

        MSG msg;
        while (GetMessage(out msg, IntPtr.Zero, 0, 0) > 0) {
            TranslateMessage(ref msg);
            DispatchMessage(ref msg);
        }
    }

    // Layout: the tree keeps the left 30 percent, the list takes the rest,
    // both fill the height. That is the whole of "automatic resizing" in Win32.
    static void Layout() {
        RECT r;
        GetClientRect(frame, out r);
        int w = r.R - r.L, h = r.B - r.T;
        int treeW = w * 30 / 100;
        SetWindowPos(tree, IntPtr.Zero, 0, 0, treeW, h, SWP_NOZORDER);
        SetWindowPos(list, IntPtr.Zero, treeW + 4, 0, w - treeW - 4, h, SWP_NOZORDER);
    }

    static IntPtr Proc(IntPtr h, uint m, IntPtr w, IntPtr l) {
        switch (m) {
            case WM_SIZE: Layout(); return IntPtr.Zero;
            case WM_TIMER: DestroyWindow(frame); return IntPtr.Zero;
            case WM_DESTROY: PostQuitMessage(0); return IntPtr.Zero;
        }
        return DefWindowProc(h, m, w, l);
    }

    [DllImport("user32.dll", CharSet=CharSet.Unicode)] static extern bool RegisterClassW(ref WNDCLASS wc);
    [DllImport("user32.dll")] static extern IntPtr ShowWindow(IntPtr h, int cmd);
    [DllImport("user32.dll")] static extern bool UpdateWindow(IntPtr h);
    [DllImport("user32.dll")] static extern int GetMessage(out MSG msg, IntPtr h, uint a, uint b);
    [DllImport("user32.dll")] static extern bool TranslateMessage(ref MSG msg);
    [DllImport("user32.dll")] static extern IntPtr DispatchMessage(ref MSG msg);
    [DllImport("user32.dll")] static extern void PostQuitMessage(int code);
    [StructLayout(LayoutKind.Sequential)] public struct MSG {
        public IntPtr hwnd; public uint message; public IntPtr wParam, lParam;
        public uint time; public int x, y;
    }
}
'@

[SplitProbe]::Run($Seconds)
"probe closed after $Seconds seconds"
