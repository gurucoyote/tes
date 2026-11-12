//go:build windows

package main

// chen focus brings a window to the front on purpose.
//
// It exists for measurements, not for steering: a keyboard path can only be
// tested when the window really has the foreground (chen-84u). It is the same
// routine that puts the focus back after an action, so the ways through
// Windows' foreground protection are the measured ones.

import (
	"fmt"
	"strings"

	"github.com/spf13/cobra"
)

func newFocusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "focus [part of a window title]",
		Short: "Bring a window to the front and say whether it worked",
		Long: `Bring the named window to the front. The title is matched case-insensitively as
a part of the title; an exact match wins over a part of it. This is meant for
measurements - steering a program is what chen act is for, and that never moves
a window.`,
		Example: `  chen focus "chen Enterprobe"`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 0 {
				if h := foregroundWindow(); h != 0 {
					fmt.Printf("foreground handle: 0x%x\n", h)
				}
				return nil
			}
			want := strings.ToLower(strings.TrimSpace(args[0]))
			var handle uintptr
			var found string
			for key, w := range windowsThroughWin32() {
				title := strings.ToLower(w.title)
				if title == want {
					handle, found = parseHandle(key), w.title
					break
				}
				if handle == 0 && strings.Contains(title, want) {
					handle, found = parseHandle(key), w.title
				}
			}
			if handle == 0 {
				return fmt.Errorf("no window matches %q", args[0])
			}
			if !restoreFocus(handle) {
				return fmt.Errorf("%q did not come to the front", found)
			}
			fmt.Printf("foreground: %s (0x%x)\n", found, handle)
			return nil
		},
	}
	return cmd
}

// parseHandle reads the window handle from the snapshot key.
func parseHandle(key string) uintptr {
	var h uintptr
	for _, r := range key {
		if r < '0' || r > '9' {
			continue
		}
		h = h*10 + uintptr(r-'0')
	}
	return h
}
