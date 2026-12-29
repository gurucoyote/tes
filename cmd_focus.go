//go:build windows

package main

// tes focus brings a window to the front on purpose.
//
// It exists for measurements, not for steering: a keyboard path can only be
// tested when the window really has the foreground (tes-84u). It is the same
// routine that puts the focus back after an action, so the ways through
// Windows' foreground protection are the measured ones.

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newFocusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "focus [part of a window title]",
		Short: "Bring a window to the front and say whether it worked",
		Long: `Bring the named window to the front. The title is matched case-insensitively as
a part of the title; an exact match wins over a part of it, and several matches
are refused. This is meant for
measurements - steering a program is what tes act is for, and that never moves
a window.`,
		Example: `  tes focus "tes Enterprobe"`,
		Args:    cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 0 {
				if h := foregroundWindow(); h != 0 {
					fmt.Printf("foreground handle: 0x%x\n", h)
				}
				return nil
			}
			var keys, titles []string
			for key, w := range windowsThroughWin32() {
				keys, titles = append(keys, key), append(titles, w.title)
			}
			idx, hits := pickTitle(titles, args[0])
			if len(hits) > 1 {
				fmt.Printf("refused: %q matches %d windows\n", args[0], len(hits))
				for _, i := range hits {
					fmt.Printf("  %q\n", titles[i])
				}
				os.Exit(3)
			}
			if idx < 0 {
				fmt.Fprintf(os.Stderr, "no window matches %q\n", args[0])
				os.Exit(exitNotFound)
			}
			handle, found := parseHandle(keys[idx]), titles[idx]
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
