// The page scripts of the browser orders: text in, text out, so they are tested
// with goja against a stand-in document (see pure_browserorder_test.go).

package main

import (
	"encoding/json"
)

// jsString quotes a value for a page script, with the escaping done by the JSON
// encoder instead of by hand.
func jsString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

// cutText shortens a text to limit characters, never inside one.
func cutText(s string, limit int) string {
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "..."
	}
	return s
}

// pageStateScript is the witness of a click: address and visible text.
const pageStateScript = `(() => location.href+'\n'+(document.body?document.body.innerText:''))()`

// clickScript clicks the one visible link or button that carries the text. The
// rule is the one for windows: the whole text, and two hits are a refusal. A
// part of the text used to be enough, and "Konto" pressed "Konto löschen".
func clickScript(text string) string {
	return `(() => {const low=` + jsString(text) + `.trim().toLowerCase();` +
		`const txt=x=>(x.innerText||x.value||'').trim();` +
		`const els=[...document.querySelectorAll('a,button,[role=button],input[type=submit]')]` +
		`.filter(x=>x.getClientRects().length>0);` +
		`let hit=els.filter(x=>txt(x).toLowerCase()===low);` +
		// A button inside a link carries the same text twice: the inner one counts.
		`hit=hit.filter(x=>!hit.some(y=>y!==x&&x.contains(y)));` +
		`if(!hit.length){const near=els.map(txt).filter(t=>low&&t.toLowerCase().includes(low));` +
		`return 'notfound: '+near.slice(0,5).map(t=>t.slice(0,60)).join(', ');}` +
		`if(hit.length>1) return 'ambiguous: '+hit.length;` +
		`if(hit[0].disabled) return 'disabled: '+txt(hit[0]).slice(0,60);` +
		`hit[0].click();return 'clicked: '+txt(hit[0]).slice(0,60);})()`
}

// typeScript sets a field and compares what it holds afterwards. The setter
// comes from the prototype: React puts its own on the element and takes a value
// that went through it for one it already knows, so the page never learns it.
func typeScript(selector, value string) string {
	return `(() => {const e=document.querySelector(` + jsString(selector) + `);` +
		`if(!e) return 'notfound';` +
		`if((e.type||'').toLowerCase()==='password') return 'password';` +
		`if(!('value' in e)||e.readOnly||e.disabled) return 'locked';` +
		`const v=` + jsString(value) + `;e.focus();` +
		`const d=Object.getOwnPropertyDescriptor(Object.getPrototypeOf(e),'value');` +
		`if(d&&d.set) d.set.call(e,v); else e.value=v;` +
		`e.dispatchEvent(new Event('input',{bubbles:true}));` +
		`e.dispatchEvent(new Event('change',{bubbles:true}));return e.value===v?'typed':'other';})()`
}
