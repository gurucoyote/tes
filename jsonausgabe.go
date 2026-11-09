package main

// Gemeinsame JSON-Ausgabe. Die Textausgabe bleibt fuer Menschen, --json ist
// fuer Skripte und Makros; beide beschreiben denselben Befund.

import (
	"encoding/json"
	"fmt"
)

func schreibeJSON(v interface{}) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Println("{}")
		return
	}
	fmt.Println(string(b))
}
