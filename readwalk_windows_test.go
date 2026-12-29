package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	wa "github.com/hnakamur/w32uiautomation"
)

// deepThenBody is the shape that hides things: a branch that is too deep comes
// first (a ribbon), the part that matters comes after it.
func deepThenBody() *fakeElem {
	body := el("Edit", "body")
	body.text = "the document"
	return el("Window", "w", el("Pane", "ribbon", el("Pane", "group", el("Pane", "too deep"))), body)
}

func wantAll(t *testing.T, out string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(out, w) {
			t.Errorf("%q is missing in:\n%s", w, out)
		}
	}
}

func wantNone(t *testing.T, out string, bad ...string) {
	t.Helper()
	for _, b := range bad {
		if strings.Contains(out, b) {
			t.Errorf("%q must not be in:\n%s", b, out)
		}
	}
}

// A deep branch ends on its own, in every reader.
func TestDeepBranchHidesNothing(t *testing.T) {
	root := deepThenBody()
	out := onFakeTree(t, root, func(w *wa.IUIAutomationTreeWalker) {
		printTree(root.elem(), 2, newBudget(20))
	})
	wantAll(t, out, `"body"`, "incomplete: depth limit 2")

	out = onFakeTree(t, root, func(w *wa.IUIAutomationTreeWalker) {
		dumpText(root.elem(), w, 2, newBudget(20))
	})
	wantAll(t, out, "| the document")

	out = onFakeTree(t, root, func(w *wa.IUIAutomationTreeWalker) {
		dumpCompact(root.elem(), w, 2, newBudget(20), "")
	})
	wantAll(t, out, "Edit body", "the document")

	onFakeTree(t, root, func(w *wa.IUIAutomationTreeWalker) {
		snap, _ := snapshot(root.elem(), w, 2, nil)
		if len(snap) != 3 {
			t.Errorf("snapshot has %d nodes, want 3: %v", len(snap), snap)
		}
	})

	prompt := el("Window", "Popup", el("Pane", "", el("Pane", "", el("Pane", ""))),
		el("Text", "Do you want to save?"), el("Button", "Save"), el("Button", "Cancel"))
	onFakeTree(t, prompt, func(w *wa.IUIAutomationTreeWalker) {
		if !looksLikeContentDialog(prompt.elem(), w, 2, nil) {
			t.Error("a prompt behind a deep branch was not recognised")
		}
	})
}

// "Complete" and "incomplete" are both claims, and both have to be true.
func TestPrintTreeCompleteness(t *testing.T) {
	run := func(root *fakeElem, depth int) string {
		return onFakeTree(t, root, func(*wa.IUIAutomationTreeWalker) {
			printTree(root.elem(), depth, newBudget(20))
		})
	}
	// The deepest elements sit exactly on the limit: nothing was cut.
	wantNone(t, run(el("Window", "w", el("Pane", "p", el("Text", "leaf"))), 2), "incomplete")

	// Time runs out after a depth cut: the time is what hid the rest.
	slow := deepThenBody()
	slow.kids[0].kids[0].onRead = func() { time.Sleep(300 * time.Millisecond) }
	out := onFakeTree(t, slow, func(*wa.IUIAutomationTreeWalker) {
		printTree(slow.elem(), 2, newBudgetFor(200*time.Millisecond))
	})
	wantAll(t, out, "time limit 200ms reached")

	broken := el("Window", "w", el("Pane", "p"), el("Text", "t"))
	broken.kids[0].kidsErr = hrTimeOut
	wantAll(t, run(broken, 8), "1 elements could not be read")

	broken = el("Window", "w", el("Pane", "p"), el("Text", "t"))
	broken.kids[0].nextErr = hrTimeOut
	wantAll(t, run(broken, 8), "1 elements could not be read")

	kids := make([]*fakeElem, 5001)
	for i := range kids {
		kids[i] = el("Text", "row")
	}
	wantAll(t, run(el("Window", "w", kids...), 8), "sibling limit 5000 reached")
}

func TestDialogReportOnFake(t *testing.T) {
	report := func(w *wa.IUIAutomationTreeWalker, root *fakeElem, b *budget) ([]*dialog, bool) {
		return collectDialogs(root.elem(), w, 8, b)
	}
	// The desktop itself breaks off after the first window.
	desk := el("Pane", "desktop", el("Window", "one"), el("Window", "two"))
	desk.kids[0].nextErr = hrTimeOut
	onFakeTree(t, desk, func(w *wa.IUIAutomationTreeWalker) {
		if _, complete := report(w, desk, newBudget(20)); complete {
			t.Error("a window list that broke off was called complete")
		}
	})

	// Time runs out inside the dialog: every element takes 20 ms.
	kids := make([]*fakeElem, 100)
	for i := range kids {
		kids[i] = el("Text", fmt.Sprint("line ", i))
		kids[i].onRead = func() { time.Sleep(20 * time.Millisecond) }
	}
	dlg := el("Window", "slow", kids...)
	dlg.class = "#32770"
	desk = el("Pane", "desktop", dlg)
	onFakeTree(t, desk, func(w *wa.IUIAutomationTreeWalker) {
		start := time.Now()
		_, complete := report(w, desk, newBudgetFor(200*time.Millisecond))
		if d := time.Since(start); d > time.Second || complete {
			t.Errorf("a 200 ms budget took %v, complete=%v", d, complete)
		}
	})

	// More texts than the report shows: it says so.
	for _, k := range kids {
		k.onRead = nil
	}
	onFakeTree(t, desk, func(w *wa.IUIAutomationTreeWalker) {
		list, _ := report(w, desk, newBudget(20))
		if got := list[0].Texts[len(list[0].Texts)-1]; got != "... 40 more texts" {
			t.Errorf("last text is %q", got)
		}
	})
}

func TestFindOnFake(t *testing.T) {
	find := func(root *fakeElem, needle string, depth int) (string, int) {
		n := 0
		out := onFakeTree(t, root, func(w *wa.IUIAutomationTreeWalker) {
			n = findElements(root.elem(), w, needle, depth, 20, 0, "")
		})
		return out, n
	}
	desk := el("Pane", "desktop", deepThenBody())
	out, n := find(desk, "nowhere", 2)
	wantAll(t, out, "incomplete", "depth")
	if n != 0 {
		t.Errorf("%d matches", n)
	}
	out, _ = find(desk, "nowhere", 9)
	wantNone(t, out, "incomplete")

	kids := make([]*fakeElem, 60)
	for i := range kids {
		kids[i] = el("Text", "row")
	}
	out, _ = find(el("Pane", "desktop", el("Window", "w", kids...)), "row", 9)
	wantAll(t, out, "50 matches", "step limit 50 reached")
}

func TestZeroSecondsIsOver(t *testing.T) {
	if !newBudget(0).over() {
		t.Error("a limit of 0 seconds never ends")
	}
	var none *budget
	if none.over() {
		t.Error("no budget means no limit")
	}
}

// The library answers with the localized system text, which names no HRESULT.
func TestReadErrorKeepsItsOutcome(t *testing.T) {
	for hr, want := range map[uintptr]readOutcome{
		hrGone: outcomeGone, hrTimeOut: outcomeRetry, hrNoInterface: outcomeAbsent, 0x80004005: outcomeTerminal,
	} {
		f := el("Button", "b")
		f.cacheErr = hr
		onFakeTree(t, f, func(*wa.IUIAutomationTreeWalker) {
			_, err := cachedNode(f.elem())
			if got := classifyReadError(err); got != want {
				t.Errorf("0x%08x is %v, want %v (%v)", hr, got, want, err)
			}
			if !strings.Contains(err.Error(), fmt.Sprintf("0x%08x", hr)) {
				t.Errorf("the error does not name 0x%08x: %v", hr, err)
			}
		})
	}
}

// The refusal offers the numbers --pick takes, not a count of its own.
func TestAmbiguousWindowNamesPickNumbers(t *testing.T) {
	desk := el("Pane", "desktop", el("Pane", "Taskbar"), el("Window", "a.txt - Editor"), el("Window", "b.txt - Editor"))
	onFakeTree(t, desk, func(*wa.IUIAutomationTreeWalker) {
		_, err := resolveWindow("editor", 0)
		if exitCodeFor(err, true) != 3 {
			t.Fatalf("err = %v, want exit 3", err)
		}
		wantAll(t, err.Error(), "[2] Window  a.txt", "[3] Window  b.txt")
		wantNone(t, err.Error(), "Taskbar")

		if _, err = resolveWindow("nowhere", 0); exitCodeFor(err, true) != exitNotFound {
			t.Errorf("err = %v, want exit 5", err)
		}
		e, err := resolveWindow("editor", 3)
		if err != nil {
			t.Fatal(err)
		}
		if nd, _ := cachedNode(e); nd.name != "b.txt - Editor" {
			t.Errorf("--pick 3 is %q", nd.name)
		}
		e.Release()
	})
}

// A window title is foreign text. A web page chooses it, and an escape
// sequence in it would reach the terminal.
func TestForeignTextStaysOnItsLine(t *testing.T) {
	const evil = "x\x1b[2J\rpid=1\u009bZ"
	btn := el("Button", evil)
	edit := el("Edit", evil)
	edit.text = "one\x1b[2J\ntwo"
	dlg := el("Window", evil, el("Text", evil), btn, edit)
	dlg.class = "#32770"
	btn.id, btn.class = evil, evil
	desk := el("Pane", "desktop", dlg)
	out := onFakeTree(t, desk, func(w *wa.IUIAutomationTreeWalker) {
		listWindows(desk.elem(), w)
		modeNotifications(desk.elem(), w, 8, 20)
		modeReport(desk.elem(), w, 8, 20, false)
		findElements(desk.elem(), w, "x", 8, 20, 0, "")
		dumpText(desk.elem(), w, 8, nil)
		printTree(desk.elem(), 8, nil)
	})
	wantAll(t, out, "two")
	for _, line := range strings.Split(out, "\n") {
		if strings.ContainsAny(line, "\x1b\r\u009b") {
			t.Errorf("control character in %q", line)
		}
	}
}

func TestReportJSONHasNoNull(t *testing.T) {
	dlg := el("Window", "empty")
	dlg.class = "#32770"
	desk := el("Pane", "desktop", dlg)
	out := onFakeTree(t, desk, func(w *wa.IUIAutomationTreeWalker) {
		modeReport(desk.elem(), w, 8, 20, true)
	})
	if !json.Valid([]byte(out)) || strings.Contains(out, "null") {
		t.Errorf("a reader has to check for null in:\n%s", out)
	}
}

// A dialog number stands for its default button, never for a guess.
func TestDialogWithoutDefaultButton(t *testing.T) {
	bar := el("TitleBar", "", el("Button", "Schließen"))
	dlg := el("Window", "q", bar, el("Button", "Replace all"), el("Button", "Skip"))
	dlg.class = "#32770"
	desk := el("Pane", "desktop", dlg)
	onFakeTree(t, desk, func(w *wa.IUIAutomationTreeWalker) {
		list, _ := collectDialogs(desk.elem(), w, 8, newBudget(20))
		if got := defaultButton(list[0]); got != "" {
			t.Errorf("default button %q, but the dialog names none", got)
		}
		dlg.kids[2].name = "OK"
		list, _ = collectDialogs(desk.elem(), w, 8, newBudget(20))
		if got := defaultButton(list[0]); got != "OK" {
			t.Errorf("default button %q, want OK", got)
		}
	})
}

// The browser goroutines and the actor both list windows.
func TestProcessNamesFromManyThreads(t *testing.T) {
	var wg sync.WaitGroup
	for g := int32(0); g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := int32(1); i < 3000; i++ {
				processName(2000000000 + i*8 + g)
			}
		}()
	}
	wg.Wait()
}
