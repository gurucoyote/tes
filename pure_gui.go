package main

// The parts of tes gui that need no window, so they can be tested on any host.

import "strings"

// crlf gives a text the line ends a Windows edit field shows as line breaks.
func crlf(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
}
