//go:build windows

package main

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// pageDriver is what the toolbar, the relay and the debug helpers need from an
// engine. WebKit and Firefox look very different inside, but they answer the
// same questions.
type pageDriver interface {
	navigate(url string) error
	evalJS(script string) (string, error)
	href() (string, error)
	pageTitle() (string, error)
	insertText(text string) error
	pressKey(key string) error
	clickAt(x, y float64) error
	pid() int32
	close()
}

// pressKeyJS presses a key by driving the page itself.
//
// None of the engines has to provide real key events: WebKit's page target has
// no Input domain at all (measured: -32601), and a script keeps the two engines
// on one code path.
func pressKeyJS(eval func(string) (string, error), insert func(string) error, key string) error {
	switch key {
	case "enter":
		// Only the focused element counts. Falling back to the first button of
		// the page would press something nobody has chosen.
		did, err := eval(`(function(){
			var e = document.activeElement;
			if (e && (e.isContentEditable || e.tagName === "TEXTAREA")) return "newline";
			if (e && e.matches && e.matches("button, a[href], summary, input[type=button], input[type=submit], input[type=reset], input[type=image]")) { e.click(); return "click"; }
			if (e && e.form && e.form.requestSubmit) { e.form.requestSubmit(); return "submit"; }
			if (e && e.form) { e.form.submit(); return "submit"; }
			return "nothing";
		})()`)
		switch {
		case err != nil:
			return err
		case did == "newline":
			return insert("\n")
		case did == "nothing":
			return errors.New("press: enter has no effect, no field, button or link has the focus")
		}
		return nil
	case "tab":
		_, err := eval(`(function(){
			var all = Array.prototype.slice.call(document.querySelectorAll("a[href],button,input,select,textarea,[tabindex]")).filter(function(el){ return el.offsetParent !== null; });
			if (!all.length) return "none";
			var i = all.indexOf(document.activeElement);
			var next = all[(i + 1) % all.length];
			next.focus();
			return next.tagName;
		})()`)
		return err
	case "escape":
		_, err := eval(`document.activeElement && document.activeElement.blur(); "blur"`)
		return err
	}
	if utf8.RuneCountInString(key) != 1 {
		return fmt.Errorf("press: unsupported key %q", key)
	}
	return insert(key)
}

// clickAtJS clicks at page coordinates through the page itself.
func clickAtJS(eval func(string) (string, error), x, y float64) error {
	// The dispatched click event activates the element by itself; a click()
	// on top would send a form twice and turn a checkbox back.
	tag, err := eval(fmt.Sprintf(`(function(){
		var el = document.elementFromPoint(%f, %f);
		if (!el) return "none";
		["mousedown","mouseup","click"].forEach(function(t){
			el.dispatchEvent(new MouseEvent(t, {bubbles: true, cancelable: true, clientX: %f, clientY: %f}));
		});
		return el.tagName;
	})()`, x, y, x, y))
	if err == nil && tag == "none" {
		return fmt.Errorf("click: no element at %g,%g", x, y)
	}
	return err
}

// pageText is the visible text of the page, the closest thing to what a reader
// would announce.
func pageText(eval func(string) (string, error)) (string, error) {
	return eval("document.body ? document.body.innerText : ''")
}
