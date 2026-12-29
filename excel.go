//go:build windows

package main

// Read the live state of Excel and Word: not the saved state, but what is in
// the application right now. The way is the same one NVDA goes:
// AccessibleObjectFromWindow with OBJID_NATIVEOM returns the IDispatch
// interface of the running application, then late binding through the
// object names.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	wa "github.com/hnakamur/w32uiautomation"
)

const (
	OBJID_NATIVEOM = 0xFFFFFFF0
)

var (
	procEnumChildWindows = user32.NewProc("EnumChildWindows")

	oleacc                   = syscall.NewLazyDLL("oleacc.dll")
	procAccessibleFromWindow = oleacc.NewProc("AccessibleObjectFromWindow")

	IID_IDispatch = &ole.GUID{0x00020400, 0x0000, 0x0000, [8]byte{0xc0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
)

// nativeDispatch fetches the IDispatch interface that lies behind the window.
func nativeDispatch(hwnd uintptr) (*ole.IDispatch, uintptr) {
	var punk unsafe.Pointer
	hr, _, _ := procAccessibleFromWindow.Call(
		hwnd,
		uintptr(OBJID_NATIVEOM),
		uintptr(unsafe.Pointer(IID_IDispatch)),
		uintptr(unsafe.Pointer(&punk)))
	if hr != 0 || punk == nil {
		return nil, hr
	}
	return (*ole.IDispatch)(punk), 0
}

var (
	enumChildClass string
	enumChildMatch uintptr
)

// One callback per program run, shared state instead of a closure: a
// syscall.NewCallback per call leaks the small callback pool (tes-69d, A5).
var enumChildCallback = syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
	var buf [256]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
	if n > 0 && strings.EqualFold(syscall.UTF16ToString(buf[:n]), enumChildClass) {
		enumChildMatch = hwnd
		return 0
	}
	return 1
})

// childWindowOfClass searches for the first child window of this class. Excel
// does not hand out the native object model at the main window, but at the
// grid window.
func childWindowOfClass(parent uintptr, class string) uintptr {
	enumChildClass = class
	enumChildMatch = 0
	procEnumChildWindows.Call(parent, enumChildCallback, 0)
	return enumChildMatch
}

// appDispatch fetches the running application in two ways: first through the
// native object model of the window (like NVDA), and if that fails on the bit
// width, through the running object table. The second way goes through COM
// marshalling and therefore also from a 32-bit process to 64-bit Office.
func appDispatch(hwnd uintptr, progID string) (*ole.IDispatch, string) {
	if g := childWindowOfClass(hwnd, "EXCEL7"); g != 0 {
		if d, _ := nativeDispatch(g); d != nil {
			if app := sub(d, "Application"); app != nil {
				return app, "grid window EXCEL7"
			}
			return d, "grid window EXCEL7 (without Application)"
		}
	}
	if d, _ := nativeDispatch(hwnd); d != nil {
		return d, "window object at the main window"
	}
	clsid, err := ole.CLSIDFromProgID(progID)
	if err != nil {
		return nil, "ProgID not found: " + err.Error()
	}
	unk, err := ole.GetActiveObject(clsid, ole.IID_IDispatch)
	if err != nil {
		return nil, "GetActiveObject gescheitert: " + err.Error()
	}
	return (*ole.IDispatch)(unsafe.Pointer(unk)), "laufende Anwendung (Running Object Table)"
}

// findWindowByClass searches for a top-level window with this window class.
func findWindowByClass(root *wa.IUIAutomationElement, walker *wa.IUIAutomationTreeWalker, class string) uintptr {
	var matches uintptr
	scanWindows(root, walker, func(w winRef) bool {
		if strings.EqualFold(w.node.class, class) {
			hwnd, _ := w.elem.Get_CurrentNativeWindowHandle()
			matches = uintptr(hwnd)
			return false
		}
		return true
	})
	return matches
}

// put sets a property through COM. Reading goes through prop(); a cell or a
// paragraph is only written through a property put or a method call.
func put(disp *ole.IDispatch, name string, params ...any) error {
	_, err := oleutil.PutProperty(disp, name, params...)
	return err
}

// modeExcelSet writes one cell and reads it back. The way is COM, not
// ValuePattern: writing a cell through UIA stored the value but pulled the
// window to the front (measured 12.11.2026, docs/messmatrix-2026-11-12.md).
func modeExcelSet(setExpr, workbookChoice string) verdict {
	defer guardForeground()()
	cell, value, ok := strings.Cut(setExpr, "=")
	cell = strings.TrimSpace(cell)
	if !ok || cell == "" {
		fmt.Fprintln(os.Stderr, "expected CELL=VALUE, for example A1=42")
		os.Exit(2)
	}
	hwnd := findWindowByClassWin32("XLMAIN")
	if hwnd == 0 {
		fmt.Fprintln(os.Stderr, "no Excel window open (class XLMAIN not found).")
		os.Exit(1)
	}
	app, via := appDispatch(hwnd, "Excel.Application")
	if app == nil {
		fmt.Fprintln(os.Stderr, "no connection to the running application:", via)
		os.Exit(1)
	}
	// The named workbook is written directly. Activating it first switched the
	// workbook under the hands of a user who was typing in another one.
	book := sub(app, "ActiveWorkbook")
	if workbookChoice != "" {
		var err error
		if book, err = findWorkbook(app, workbookChoice); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	if book == nil {
		fmt.Fprintln(os.Stderr, "no workbook open.")
		os.Exit(1)
	}
	sheet := sub(book, "ActiveSheet")
	if sheet == nil {
		fmt.Fprintln(os.Stderr, "no sheet in the workbook.")
		os.Exit(1)
	}
	v, err := oleutil.GetProperty(sheet, "Range", cell)
	if err != nil || v == nil {
		fmt.Fprintln(os.Stderr, "range", cell, "not reachable:", err)
		os.Exit(1)
	}
	rng := v.ToIDispatch()
	if err := put(rng, "Value", typedValue(value)); err != nil {
		fmt.Fprintln(os.Stderr, "write failed:", err)
		os.Exit(1)
	}
	back := prop(rng, "Text")
	fmt.Printf("wrote %s = %q via %s\n", cell, strings.TrimSpace(value), via)
	if cellHolds(value, prop(rng, "Formula"), back) {
		fmt.Println("check: confirmed - read back", back)
		return deliveredVerified
	}
	fmt.Printf("check: unverifiable - written, read back as %q\n", back)
	return deliveredUnverified
}

// modeWordAppend writes one paragraph at the end of the document through COM
// without touching the caret or the window.
func modeWordAppend(text string) verdict {
	defer guardForeground()()
	app, via, err := wordApplication()
	if err != nil {
		fmt.Fprintln(os.Stderr, "word not reachable:", err)
		os.Exit(1)
	}
	docs := sub(app, "Documents")
	if docs == nil || prop(docs, "Count") == "0" {
		// Without a document, ActiveDocument hands back an invalid dispatch and
		// the next call crashes the process (measured 12.11.2026: access
		// violation in getIDsOfName).
		fmt.Fprintln(os.Stderr, "no document open.")
		os.Exit(1)
	}
	doc := sub(app, "ActiveDocument")
	if doc == nil {
		fmt.Fprintln(os.Stderr, "no document open.")
		os.Exit(1)
	}
	content := sub(doc, "Content")
	if content == nil {
		fmt.Fprintln(os.Stderr, "document body not reachable.")
		os.Exit(1)
	}
	end, err := strconv.Atoi(prop(content, "End"))
	if err != nil || end < 1 {
		fmt.Fprintln(os.Stderr, "document end not readable.")
		os.Exit(1)
	}
	point, err := oleutil.CallMethod(doc, "Range", end-1, end-1)
	if err != nil || point == nil {
		fmt.Fprintln(os.Stderr, "insertion point not reachable:", err)
		os.Exit(1)
	}
	if _, err := oleutil.CallMethod(point.ToIDispatch(), "InsertAfter", text); err != nil {
		fmt.Fprintln(os.Stderr, "insert failed:", err)
		os.Exit(1)
	}
	fmt.Printf("appended to %s via %s\n", prop(doc, "Name"), via)
	if endsWithText(prop(sub(doc, "Content"), "Text"), text) {
		fmt.Println("check: confirmed - the text is at the end of the document")
		return deliveredVerified
	}
	fmt.Println("check: unverifiable - the document does not end with the text")
	return deliveredUnverified
}

// prop reads a property through COM, as text.
func prop(disp *ole.IDispatch, name string, params ...any) string {
	if disp == nil {
		return ""
	}
	v, err := oleutil.GetProperty(disp, name, params...)
	if err != nil || v == nil {
		return ""
	}
	defer v.Clear()
	if text, ok := officeNumber(uint16(v.VT), v.Val); ok {
		return text
	}
	switch v.VT {
	case ole.VT_BSTR:
		return v.ToString()
	case ole.VT_BOOL:
		if b, ok := v.Value().(bool); ok && b {
			return "yes"
		}
		return "no"
	case ole.VT_EMPTY, ole.VT_NULL:
		return "(not set)"
	}
	return fmt.Sprint(v.Value())
}

// sub reads a sub-object property, for example Font or Interior.
func sub(disp *ole.IDispatch, name string) *ole.IDispatch {
	if disp == nil {
		return nil
	}
	v, err := oleutil.GetProperty(disp, name)
	if err != nil || v == nil {
		return nil
	}
	return v.ToIDispatch()
}

// cellRange reads a range cell by cell. Whole sheets would be faster through
// the object model, but cell by cell stays predictable for small ranges and
// returns display and format per cell.
type cellValue struct {
	Address      string `json:"address"`
	Text         string `json:"text"`
	Value        string `json:"value"`
	NumberFormat string `json:"numberFormat"`
	Bold         bool   `json:"bold"`
	Fill         string `json:"fill"`
	FontColor    string `json:"fontColor"`
}

type areaData struct {
	Workbook string      `json:"workbook"`
	Path     string      `json:"path"`
	Sheet    string      `json:"sheet"`
	Saved    bool        `json:"saved"`
	Range    string      `json:"range"`
	Cells    []cellValue `json:"cells"`
}

// cellRangeQuiet collects the cells; with json=true without output per cell,
// so that stdout stays pure JSON.
func cellRangeQuiet(sheet *ole.IDispatch, area string, maxCells int, jsonOut bool) ([]cellValue, error) {
	v, err := oleutil.GetProperty(sheet, "Range", area)
	if err != nil {
		return nil, fmt.Errorf("range %s not readable: %w", area, err)
	}
	r := v.ToIDispatch()
	if r == nil {
		return nil, fmt.Errorf("range %s not readable", area)
	}
	// Rows, Columns and Item only know the first area of A1:B2,D4.
	if n := propNumber(r, "Areas", "Count"); n > 1 {
		return nil, fmt.Errorf("range %s has %d areas, name them one by one", area, n)
	}
	rows := propNumber(r, "Rows", "Count")
	columns := propNumber(r, "Columns", "Count")
	if rows == 0 || columns == 0 {
		return nil, fmt.Errorf("size of range %s not readable", area)
	}
	if !jsonOut {
		fmt.Printf("range %s: %d rows, %d columns\n", area, rows, columns)
	}
	if n := cellCount(rows, columns); n > int64(maxCells) {
		return nil, fmt.Errorf("range %s is too large (%d cells), limit is %d", area, n, maxCells)
	}
	collect := []cellValue{}
	for i := 1; i <= rows; i++ {
		for j := 1; j <= columns; j++ {
			// Excel refuses calls while a cell is being edited. A cell left out
			// without a word would look like an empty one.
			cv, err := oleutil.GetProperty(r, "Item", i, j)
			if err != nil {
				return nil, fmt.Errorf("cell %d,%d of %s not readable: %w", i, j, area, err)
			}
			c := cv.ToIDispatch()
			if c == nil {
				return nil, fmt.Errorf("cell %d,%d of %s not readable", i, j, area)
			}
			text := prop(c, "Text")
			// Raw value next to the display: for the comparison with the file,
			// which also knows the raw value (the display would be formatted).
			rawValue := prop(c, "Value")
			format := prop(c, "NumberFormat")
			isBold := false
			if f := sub(c, "Font"); f != nil {
				if prop(f, "Bold") == "yes" {
					isBold = true
				}
			}
			// The address comes from Excel itself. Computed by hand it would be
			// wrong for a range that does not start at A1: H1160
			// was reported as A1 (found on 09.11.2026).
			address := strings.ReplaceAll(prop(c, "Address"), "$", "")
			fill := colorHex(c, "Interior")
			font := colorHex(c, "Font")
			if !jsonOut {
				bold := ""
				if isBold {
					bold = "  bold"
				}
				fmt.Printf("  %-6s %q  %s%s  fill %s  font %s\n",
					address, text, format, bold, fill, font)
			}
			collect = append(collect, cellValue{
				Address:      address,
				Text:         text,
				Value:        rawValue,
				NumberFormat: format,
				Bold:         isBold,
				Fill:         fill,
				FontColor:    font,
			})
		}
	}
	return collect, nil
}

// activateWorkbook brings a named workbook to the front. Only the macro path
// still uses it; reading and writing take the workbook from findWorkbook and
// switch nothing (tes-edx, review F3).
func activateWorkbook(app *ole.IDispatch, name string) error {
	wb, err := findWorkbook(app, name)
	if err != nil {
		return err
	}
	_, err = oleutil.CallMethod(wb, "Activate")
	return err
}

// findWorkbook returns the one workbook whose name fits the wanted part,
// without calling Workbook.Activate: Activate is what pulled the workbook - and
// with it the Excel window - to the front while tes was only reading
// (tes-edx, review F3). Reading goes through the returned dispatch instead.
func findWorkbook(app *ole.IDispatch, name string) (*ole.IDispatch, error) {
	list := sub(app, "Workbooks")
	if list == nil {
		return nil, fmt.Errorf("no workbook list")
	}
	v, err := oleutil.GetProperty(list, "Count")
	if err != nil || v == nil {
		return nil, fmt.Errorf("no workbook list")
	}
	n, _ := v.Value().(int32)
	var books []*ole.IDispatch
	var names []string
	for i := 1; i <= int(n); i++ {
		entry, err := oleutil.GetProperty(list, "Item", int32(i))
		if err != nil || entry == nil {
			continue
		}
		wb := entry.ToIDispatch()
		if wb == nil {
			continue
		}
		books = append(books, wb)
		names = append(names, prop(wb, "Name"))
	}
	i, err := pickName(names, name)
	if err != nil {
		return nil, fmt.Errorf("workbook: %w", err)
	}
	return books[i], nil
}

// activeCell is the active cell of the chosen workbook. Application.ActiveCell
// belongs to the workbook in front, whatever workbook was asked for.
func activeCell(app, chosen *ole.IDispatch) *ole.IDispatch {
	if chosen == nil {
		return sub(app, "ActiveCell")
	}
	windows := sub(chosen, "Windows")
	if windows == nil {
		return nil
	}
	v, err := oleutil.GetProperty(windows, "Item", int32(1))
	if err != nil || v == nil {
		return nil
	}
	w := v.ToIDispatch()
	if w == nil {
		return nil
	}
	return sub(w, "ActiveCell")
}

// colorHex reads the colour of a sub-object (Interior or Font) and turns
// Excel's BGR into the usual order RRGGBB.
func colorHex(c *ole.IDispatch, object string) string {
	o := sub(c, object)
	if o == nil {
		return "?"
	}
	if object == "Interior" {
		if pv, perr := oleutil.GetProperty(o, "Pattern"); perr == nil && pv != nil {
			if pn, ok := pv.Value().(int32); ok && pn == -4142 {
				return "none"
			}
		}
	}
	v, err := oleutil.GetProperty(o, "Color")
	if err != nil || v == nil {
		return "?"
	}
	// Excel returns the colour per cell either as an integer or as a double
	// (VT_R8, found on 09.11.2026: 1.6777215e+07 instead of 16777215).
	var n int64
	switch w := v.Value().(type) {
	case int32:
		n = int64(w)
	case int64:
		n = w
	case float64:
		n = int64(w)
	default:
		return "?"
	}
	if n < 0 { // automatic or system colour
		switch n {
		case -4105, -4142, -16776961:
			return "automatic"
		}
		return fmt.Sprintf("%d", n)
	}
	r := n & 0xFF
	g := (n >> 8) & 0xFF
	b := (n >> 16) & 0xFF
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

// propZahl reads a number from a sub-object, for example Rows.Count.
func propNumber(disp *ole.IDispatch, object string, field string) int {
	o := sub(disp, object)
	if o == nil {
		return 0
	}
	v, err := oleutil.GetProperty(o, field)
	if err != nil || v == nil {
		return 0
	}
	if n, ok := v.Value().(int32); ok {
		return int(n)
	}
	if n, ok := v.Value().(int64); ok {
		return int(n)
	}
	return 0
}

// sheetList shows the sheets of a workbook with their used range.
func sheetList(workbook *ole.IDispatch, jsonOut bool) error {
	list := sub(workbook, "Worksheets")
	if list == nil {
		return errors.New("sheet list not readable")
	}
	n := 0
	if v, err := oleutil.GetProperty(list, "Count"); err == nil && v != nil {
		if k, ok := v.Value().(int32); ok {
			n = int(k)
		}
	}
	if !jsonOut {
		fmt.Printf("sheets: %d\n", n)
	}
	type sheetInfo struct {
		Index  int    `json:"index"`
		Name   string `json:"name"`
		Active bool   `json:"active"`
		Used   string `json:"used"`
	}
	var rows []sheetInfo
	for i := 1; i <= n; i++ {
		v, err := oleutil.GetProperty(list, "Item", i)
		if err != nil || v == nil {
			continue
		}
		ws := v.ToIDispatch()
		if ws == nil {
			continue
		}
		marker := ""
		if a := sub(workbook, "ActiveSheet"); a != nil && prop(a, "Name") == prop(ws, "Name") {
			marker = "  (active)"
		}
		used := ""
		if u := sub(ws, "UsedRange"); u != nil {
			used = prop(u, "Address")
		}
		if jsonOut {
			rows = append(rows, sheetInfo{Index: i, Name: prop(ws, "Name"), Active: marker != "", Used: used})
			continue
		}
		fmt.Printf("  %d. %s%s  used: %s\n", i, prop(ws, "Name"), marker, used)
	}
	if jsonOut {
		if rows == nil {
			rows = []sheetInfo{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(map[string]any{"workbook": prop(workbook, "Name"), "sheets": rows})
	}
	return nil
}

// nameList shows the named ranges of the workbook. A name can afterwards
// be used directly as a range: --excel --range "MeinBereich".
func nameList(workbook *ole.IDispatch, jsonOut bool) error {
	list := sub(workbook, "Names")
	if list == nil {
		return errors.New("name list not readable")
	}
	v, err := oleutil.GetProperty(list, "Count")
	if err != nil || v == nil {
		return errors.New("name list not readable")
	}
	n, _ := v.Value().(int32)
	type nameInfo struct {
		Name     string `json:"name"`
		RefersTo string `json:"refersTo"`
	}
	var rows []nameInfo
	if !jsonOut {
		fmt.Printf("named ranges: %d\n", n)
	}
	for i := 1; i <= int(n); i++ {
		// The name list has no named Item member; through late binding the
		// single entry is not reachable (proven on 09.11.2026: "member not
		// found"). Therefore only the count - a name can still be read directly
		// as a range, because Excel resolves it itself in Range():
		// --excel --range "MeinName".
		entry, err := oleutil.GetProperty(list, "Item", int32(i))
		if err != nil || entry == nil {
			continue
		}
		def := entry.ToIDispatch()
		if def == nil {
			continue
		}
		if jsonOut {
			rows = append(rows, nameInfo{Name: prop(def, "Name"), RefersTo: prop(def, "RefersTo")})
			continue
		}
		fmt.Printf("  %-24s %s\n", prop(def, "Name"), prop(def, "RefersTo"))
	}
	if jsonOut {
		if rows == nil {
			rows = []nameInfo{}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(map[string]any{"workbook": prop(workbook, "Name"), "count": n, "names": rows})
	}
	return nil
}

// modeExcel reads the running Excel application: active cell, sheets or
// a named range.
func modeExcel(area string, blaetter bool, namen bool, jsonOut bool, workbookChoice string) error {
	defer guardForeground()()
	hwnd := findWindowByClassWin32("XLMAIN")
	if hwnd == 0 {
		return errors.New("no Excel window open (class XLMAIN not found)")
	}
	if !jsonOut {
		fmt.Printf("excel window: 0x%x\n\n", hwnd)
	}

	app, via := appDispatch(hwnd, "Excel.Application")
	var chosen *ole.IDispatch
	if app != nil && workbookChoice != "" {
		// Without a switch tes always reads the last active workbook, even
		// when another one is meant (observed on 09.11.2026: two test files
		// open, the older one was read). The workbook is now taken from the
		// list instead of being activated (tes-edx, review F3).
		wb, err := findWorkbook(app, workbookChoice)
		if err != nil {
			return err
		}
		chosen = wb
	}
	if app == nil {
		return fmt.Errorf("no connection to the running application: %s", via)
	}
	if !jsonOut {
		fmt.Println("application reached via:", via)
	}

	workbook := chosen
	if workbook == nil {
		workbook = sub(app, "ActiveWorkbook")
	}
	if workbook == nil {
		return errors.New("no workbook readable: none is open, or it sits in protected view")
	}
	if !jsonOut {
		fmt.Printf("workbook: %s\n", prop(workbook, "Name"))
		fmt.Printf("path:     %s\n", prop(workbook, "FullName"))
		fmt.Printf("modified: saved=%s\n", prop(workbook, "Saved"))
	}
	if blaetter {
		return sheetList(workbook, jsonOut)
	}
	if namen {
		return nameList(workbook, jsonOut)
	}

	ws := sub(workbook, "ActiveSheet")
	if ws != nil && !jsonOut {
		fmt.Printf("sheet:    %s\n", prop(ws, "Name"))
	}

	if area != "" {
		if ws == nil {
			return errors.New("no sheet readable")
		}
		if !jsonOut {
			fmt.Println()
		}
		cells, err := cellRangeQuiet(ws, area, 200, jsonOut)
		if err != nil {
			return err
		}
		if jsonOut {
			d := areaData{
				Workbook: prop(workbook, "Name"),
				Path:     prop(workbook, "FullName"),
				Sheet:    prop(ws, "Name"),
				Saved:    prop(workbook, "Saved") == "yes",
				Range:    area,
				Cells:    cells,
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)
			return enc.Encode(d)
		}
		return nil
	}

	// JSON without a range: the state of the active cell, so a calling script
	// never has to parse the human layout.
	if jsonOut && area == "" {
		cell := activeCell(app, chosen)
		if cell == nil {
			return errors.New("active cell not readable")
		}
		state := map[string]any{
			"workbook":     prop(workbook, "Name"),
			"path":         prop(workbook, "FullName"),
			"sheet":        prop(ws, "Name"),
			"saved":        prop(workbook, "Saved") == "yes",
			"address":      prop(cell, "Address"),
			"text":         prop(cell, "Text"),
			"value":        prop(cell, "Formula"),
			"numberFormat": prop(cell, "NumberFormat"),
			"alignment":    prop(cell, "HorizontalAlignment"),
		}
		if f := sub(cell, "Font"); f != nil {
			state["font"] = map[string]any{
				"name":   prop(f, "Name"),
				"size":   prop(f, "Size"),
				"bold":   prop(f, "Bold"),
				"italic": prop(f, "Italic"),
				"color":  colorFromNumber(prop(f, "Color")),
			}
		}
		if in := sub(cell, "Interior"); in != nil {
			state["fill"] = map[string]any{
				"pattern": prop(in, "Pattern"),
				"color":   colorFromNumber(prop(in, "Color")),
			}
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		return enc.Encode(state)
	}

	cell := activeCell(app, chosen)
	if cell == nil {
		return errors.New("active cell not readable")
	}
	fmt.Printf("\ncell:     %s\n", prop(cell, "Address"))
	fmt.Printf("display:  %q\n", prop(cell, "Text"))
	fmt.Printf("content:  %q\n", prop(cell, "Formula"))
	fmt.Printf("number format: %q\n", prop(cell, "NumberFormat"))
	fmt.Printf("alignment: horizontal %s\n", prop(cell, "HorizontalAlignment"))

	if f := sub(cell, "Font"); f != nil {
		fmt.Printf("\nfont:     %s, %s pt, bold=%s, italic=%s, underline=%s, color=%s\n",
			prop(f, "Name"), prop(f, "Size"), prop(f, "Bold"), prop(f, "Italic"),
			prop(f, "Underline"), prop(f, "Color"))
	}
	if in := sub(cell, "Interior"); in != nil {
		fmt.Printf("fill:     pattern=%s, color=%s\n", prop(in, "Pattern"), prop(in, "Color"))
	}
	if b := sub(cell, "Borders"); b != nil {
		if e := sub(b, "Item"); e != nil {
			fmt.Printf("border:   line style=%s, weight=%s\n", prop(e, "LineStyle"), prop(e, "Weight"))
		}
	}
	return nil
}
