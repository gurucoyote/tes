//go:build windows

package main

import "fmt"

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
		_, err := eval(`(function(){
			var e = document.activeElement;
			if (e && e.form && e.form.requestSubmit) { e.form.requestSubmit(); return "submit"; }
			if (e && e.form) { e.form.submit(); return "submit"; }
			var b = document.querySelector("button, input[type=submit]");
			if (b) { b.click(); return "click"; }
			return "nothing";
		})()`)
		return err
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
	if len(key) != 1 {
		return fmt.Errorf("press: unsupported key %q", key)
	}
	return insert(key)
}

// clickAtJS clicks at page coordinates through the page itself.
func clickAtJS(eval func(string) (string, error), x, y float64) error {
	_, err := eval(fmt.Sprintf(`(function(){
		var el = document.elementFromPoint(%f, %f);
		if (!el) return "none";
		["mousedown","mouseup","click"].forEach(function(t){
			el.dispatchEvent(new MouseEvent(t, {bubbles: true, cancelable: true, clientX: %f, clientY: %f}));
		});
		el.click && el.click();
		return el.tagName;
	})()`, x, y, x, y))
	return err
}

// pageText is the visible text of the page, the closest thing to what a reader
// would announce.
func pageText(eval func(string) (string, error)) (string, error) {
	return eval("document.body ? document.body.innerText : ''")
}
