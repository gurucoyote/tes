//go:build windows

package main

// Shared JSON output. The text output stays for humans, --json is for
// scripts and macros; both describe the same finding.

import (
	"encoding/json"
	"fmt"
)

func writeJSON(v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Println("{}")
		return
	}
	fmt.Println(string(b))
}
