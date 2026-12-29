package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/dop251/goja"
)

const standInPage = `
var clicked=[];
function el(text, more){var o={innerText:text, getClientRects:()=>[1], contains(y){return y===this||y===this.inner}, click(){clicked.push(text)}};
 return Object.assign(o, more||{});}
class Field{constructor(t){this.type=t;this._v='';this.events=0} get value(){return this._v} set value(v){this._v=v} focus(){} dispatchEvent(){this.events++}}
var inner=el('Weiter');
var els=[el('Konto löschen'), el('Weiter',{inner:inner}), inner, el('OK'), el('OK'), el('Hilfe',{getClientRects:()=>[]}), el('Senden',{disabled:true})];
var react=new Field('text'); Object.defineProperty(react,'value',{get(){return this._v},set(v){throw new Error('tracked setter')}});
var fields={'#name':new Field('text'),'#pw':new Field('password'),'#ro':Object.assign(new Field('text'),{readOnly:true}),'#div':{type:undefined,focus(){}},'#react':react};
var document={querySelectorAll:()=>els, querySelector:s=>fields[s]||null};
function Event(){}
`

func runInFakePage(t *testing.T, script string) (string, string) {
	t.Helper()
	vm := goja.New()
	if _, err := vm.RunString(standInPage); err != nil {
		t.Fatal(err)
	}
	v, err := vm.RunString(script)
	if err != nil {
		t.Fatal(err)
	}
	clicked, _ := vm.RunString("clicked.join()")
	return v.String(), clicked.String()
}

func TestClickScript(t *testing.T) {
	cases := []struct{ text, answer, clicked string }{
		{"Konto", "notfound: Konto löschen", ""}, // a part is no hit
		{"konto löschen", "clicked: Konto löschen", "Konto löschen"},
		{"Weiter", "clicked: Weiter", "Weiter"}, // link around a button
		{"OK", "ambiguous: 2", ""},
		{"Hilfe", "notfound: ", ""}, // not visible
		{"Senden", "disabled: Senden", ""},
		{`'); clicked.push("x"); ('`, "notfound: ", ""},
	}
	for _, c := range cases {
		if answer, clicked := runInFakePage(t, clickScript(c.text)); answer != c.answer || clicked != c.clicked {
			t.Errorf("click %q: %q, clicked %q, want %q, %q", c.text, answer, clicked, c.answer, c.clicked)
		}
	}
}

func TestTypeScript(t *testing.T) {
	cases := map[string]string{
		"#name": "typed", "#react": "typed", "#pw": "password", "#ro": "locked", "#div": "locked", "#none": "notfound",
	}
	for selector, want := range cases {
		answer, _ := runInFakePage(t, typeScript(selector, "geheim", false))
		if answer != want {
			t.Errorf("type into %s: %q, want %q", selector, answer, want)
		}
		if strings.Contains(answer, "geheim") {
			t.Errorf("type into %s gives the text back", selector)
		}
	}
	for selector, want := range map[string]string{"#pw": "typed password", "#name": "typed", "#ro": "locked"} {
		if answer, _ := runInFakePage(t, typeScript(selector, "geheim", true)); answer != want {
			t.Errorf("type with yes into %s: %q, want %q", selector, answer, want)
		}
	}
}

func TestCutText(t *testing.T) {
	if got := shorten("äöü😀x", 4); got != "äöü😀..." || !utf8.ValidString(got) {
		t.Errorf("shorten = %q", got)
	}
	if got := shorten("äöü", 3); got != "äöü" {
		t.Errorf("shorten = %q", got)
	}
}
