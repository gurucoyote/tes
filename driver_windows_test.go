package main

import (
	"testing"

	"github.com/dop251/goja"
)

// fakeKeyPage runs the scripts against a page of a few elements. As in a browser,
// a dispatched click event activates the element, just like click() does.
const fakeKeyPage = `
var log = [];
function MouseEvent(type, init) { this.type = type; }
function elem(tag, form, selectors) {
	return {tagName: tag, form: form,
		matches: function(s) { return s.split(",").some(function(x) { return selectors.indexOf(x.trim()) >= 0; }); },
		dispatchEvent: function(e) { if (e.type === "click") log.push(tag); },
		click: function() { log.push(tag); }};
}
var form = {requestSubmit: function() { log.push("submit"); }};
var document = {activeElement: null,
	querySelector: function() { return elem("FIRST", null, []); },
	elementFromPoint: function(x) { return x < 0 ? null : elem("BUTTON", null, []); }};
`

func TestPageKeysAndClicks(t *testing.T) {
	inserted := ""
	run := func(focus string, act func(eval func(string) (string, error), insert func(string) error) error) (string, error) {
		vm := goja.New()
		inserted = ""
		if _, err := vm.RunString(fakeKeyPage + "document.activeElement = " + focus); err != nil {
			t.Fatal(err)
		}
		err := act(func(s string) (string, error) {
			v, err := vm.RunString(s)
			if err != nil {
				return "", err
			}
			return v.String(), nil
		}, func(s string) error { inserted += s; return nil })
		return vm.Get("log").String(), err
	}
	press := func(key string) func(func(string) (string, error), func(string) error) error {
		return func(e func(string) (string, error), i func(string) error) error { return pressKeyJS(e, i, key) }
	}

	for _, c := range []struct{ name, focus, log, inserted string }{
		{"text field", `elem("INPUT", form, [])`, "submit", ""},
		{"button in a form", `elem("CANCEL", form, ["button"])`, "CANCEL", ""},
		{"link", `elem("A", undefined, ["a[href]"])`, "A", ""},
		{"text area", `elem("TEXTAREA", form, ["textarea"])`, "", "\n"},
	} {
		if log, err := run(c.focus, press("enter")); err != nil || log != c.log || inserted != c.inserted {
			t.Errorf("enter on %s: did %q, typed %q, err %v; want %q, %q", c.name, log, inserted, err, c.log, c.inserted)
		}
	}
	if log, err := run(`elem("BODY", undefined, [])`, press("enter")); err == nil || log != "" {
		t.Errorf("enter without a focused element did %q, err %v", log, err)
	}
	if _, err := run("null", press("ü")); err != nil || inserted != "ü" {
		t.Errorf("ü: typed %q, err %v", inserted, err)
	}

	click := func(x float64) (string, error) {
		return run("null", func(e func(string) (string, error), _ func(string) error) error { return clickAtJS(e, x, 5) })
	}
	if log, err := click(5); err != nil || log != "BUTTON" {
		t.Errorf("one click activated %q, err %v", log, err)
	}
	if _, err := click(-1); err == nil {
		t.Error("a click outside the page counts as done")
	}
}
