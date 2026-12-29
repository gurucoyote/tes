//go:build windows

package main

// Shared JSON output. The text output stays for humans, --json is for
// scripts and macros; both describe the same finding.

import (
	"encoding/json"
	"fmt"
	"os"
)

func writeJSON(v any) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		// An empty object would pass for an answer.
		fmt.Fprintln(os.Stderr, "json:", err)
		os.Exit(1)
	}
	fmt.Println(string(b))
}
