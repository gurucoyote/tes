package main

import (
	"testing"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
)

// A witness that ran out of time names only part of the window. Two such
// readings differ without anything having changed.
func TestCutWitnessIsNoWitness(t *testing.T) {
	win := el("Window", "w", el("Text", "a"), el("Text", "b"), el("Text", "c"))
	onFakeTree(t, win, func(w *wa.IUIAutomationTreeWalker) {
		target := &actTarget{elem: win.elem(), walker: w}
		if target.windowWitness() == "" {
			t.Error("a window that was read completely has no witness")
		}
		win.kids[1].onRead = func() { time.Sleep(200 * time.Millisecond) }
		if got := target.windowWitness(); got != "" {
			t.Errorf("witness of half a window: %q", got)
		}
	})
}

// A control without a window of its own (WPF, XAML, web) in the foreground
// window: the guard must see that the target is in front already, or it fights
// the dialog the action opens.
func TestTopHandleOfWindowlessControl(t *testing.T) {
	btn := el("Button", "OK")
	onFakeTree(t, btn, func(*wa.IUIAutomationTreeWalker) {
		before := foregroundWindow()
		got := (&actTarget{elem: btn.elem(), inFront: true}).topHWND()
		if before == foregroundWindow() && got != before {
			t.Errorf("handle 0x%x, want the foreground window 0x%x", got, before)
		}
		if got := (&actTarget{elem: btn.elem()}).topHWND(); got != 0 {
			t.Errorf("background control claims handle 0x%x", got)
		}
	})
}

func TestClickThatShowedNothing(t *testing.T) {
	btn := el("Button", "Send")
	btn.hwnd = 0x7ffe7ff0
	onFakeTree(t, btn, func(*wa.IUIAutomationTreeWalker) {
		if ok, _, _ := procIsWindow.Call(uintptr(btn.hwnd)); ok != 0 {
			t.Skip("the invalid handle is a window")
		}
		target := &actTarget{elem: btn.elem(), stateBefore: -1}
		if r := target.win32Rung().run(false); !r.undelivered || target.ran {
			t.Errorf("a message nobody got counts as delivered: %+v ran=%v", r, target.ran)
		}
		// Delivered, but nothing to read back: a further step would press twice.
		if r := target.clickUnseen("background", "no change"); !r.stop || r.verdict != deliveredUnverified {
			t.Errorf("the ladder goes on after a click: %+v", r)
		}
		target.stateBefore = 0
		if r := target.clickUnseen("background", "state stayed off"); r.stop {
			t.Errorf("a state that provably did not change ends the ladder: %+v", r)
		}
	})
}
