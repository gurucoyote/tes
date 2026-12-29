//go:build windows

package main

// Orders that write content through COM: one paragraph at the end of the open
// Word document, one cell in the running Excel.
//
// These exist so the GUI can do the whole job through act({...}) instead of
// having to call a second command (tes-p64's acceptance in tes-mrp). The
// window itself is never touched, which is why raised stays false: COM talks to
// the program, not to its window.
//
// The checks mirror the command line forms in word.go and excel.go, including
// the Documents.Count guard - without it a Word at its start screen hands back
// an invalid dispatch and the next call takes the process down with an access
// violation (measured 12.11.2026).

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/go-ole/go-ole/oleutil"
	wa "github.com/hnakamur/w32uiautomation"
)

// isOfficeOrder names the content orders that go through COM.
func isOfficeOrder(action string) bool {
	switch action {
	case "word-append", "excel-set":
		return true
	}
	return false
}

// officeOrder runs one content order and answers in the same shape as the rest.
// Element carries the text for word-append and CELL=VALUE for excel-set.
func officeOrder(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	r actRequest, started time.Time) actReply {
	out := actReply{Num: r.Num, Action: r.Action, Element: r.Element}
	switch r.Action {
	case "word-append":
		out.Path, out.Verdict, out.Finding = wordAppendOrder(root, walker, r.Element)
	case "excel-set":
		out.Path, out.Verdict, out.Finding = excelSetOrder(root, walker, r.Element)
	}
	out.Ms = time.Since(started).Milliseconds()
	return out
}

// wordAppendOrder writes r.Element at the end of the active document and reads
// the body back.
func wordAppendOrder(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	text string) (string, string, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", "refused", "no text to append"
	}
	app, via, err := wordApplication()
	if err != nil {
		return "", "notfound", "no Word window: " + err.Error()
	}
	docs := sub(app, "Documents")
	if docs == nil || prop(docs, "Count") == "0" {
		return "", "refused", "no document open in Word"
	}
	doc := sub(app, "ActiveDocument")
	if doc == nil {
		return "", "refused", "no document open in Word"
	}
	content := sub(doc, "Content")
	if content == nil {
		return "", "error", "document body not reachable"
	}
	end, err := strconv.Atoi(prop(content, "End"))
	if err != nil || end < 1 {
		return "", "error", "document end not readable"
	}
	point, err := oleutil.CallMethod(doc, "Range", end-1, end-1)
	if err != nil || point == nil {
		return "", "error", "insertion point not reachable"
	}
	if _, err := oleutil.CallMethod(point.ToIDispatch(), "InsertAfter", text); err != nil {
		return "", "error", "insert failed: " + err.Error()
	}
	name := prop(doc, "Name")
	where := fmt.Sprintf("document %q via %s", name, via)
	// The text alone proves nothing, it may have stood there before; the
	// document has to have grown as well.
	after := sub(doc, "Content")
	if after == nil {
		return where, "unverifiable", "the call went through, but the body is not readable"
	}
	grown, _ := strconv.Atoi(prop(after, "End"))
	if grown > end && endsWithText(prop(after, "Text"), text) {
		return where, "confirmed", "the text is at the end of the document"
	}
	return where, "unverifiable", "the call went through, but the document does not end with the text"
}

// excelSetOrder writes CELL=VALUE into the active sheet and reads it back.
func excelSetOrder(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker,
	expr string) (string, string, string) {
	cell, value, ok := strings.Cut(expr, "=")
	cell = strings.TrimSpace(cell)
	if !ok || cell == "" {
		return "", "refused", "expected CELL=VALUE, for example A1=42"
	}
	hwnd := findWindowByClass(root, walker, "XLMAIN")
	if hwnd == 0 {
		return "", "notfound", "no Excel window open"
	}
	app, via := appDispatch(hwnd, "Excel.Application")
	if app == nil {
		return "", "error", "no connection to the running Excel: " + via
	}
	book := sub(app, "ActiveWorkbook")
	if book == nil {
		return "", "refused", "no workbook open in Excel"
	}
	sheet := sub(book, "ActiveSheet")
	if sheet == nil {
		return "", "refused", "no sheet in the workbook"
	}
	rng, err := oleutil.GetProperty(sheet, "Range", cell)
	if err != nil || rng == nil {
		return "", "error", "cell " + cell + " not reachable"
	}
	if err := put(rng.ToIDispatch(), "Value", typedValue(value)); err != nil {
		return "", "error", "write failed: " + err.Error()
	}
	back := prop(rng.ToIDispatch(), "Text")
	if cellHolds(value, prop(rng.ToIDispatch(), "Formula"), back) {
		return "cell " + cell + " via " + via, "confirmed", "read back " + back
	}
	return "cell " + cell + " via " + via, "unverifiable", "wrote " + value + ", read back " + back
}
