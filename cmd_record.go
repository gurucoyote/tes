//go:build windows

package main

// chen record: record the person's own clicks and keys (Stufe C, chen-udt).

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"
)

func newRecordCmd() *cobra.Command {
	var (
		out    string
		forDur time.Duration
		allow  []string
	)
	cmd := &cobra.Command{
		Use:   "record",
		Short: "Record clicks and action keys in allowed windows",
		Long: `Record the person's own mouse clicks and action keys into a JSON line log.

Only windows that match an allow list are recorded (part of the title or the
program name), and the list is required - without it nothing is recorded. Keys
land in the log as an action on the focused element (Enter, Tab, Space, Escape,
the arrows and the modifiers); typed text is content and is never written. A
recording pauses while the focus sits in a password field. No clipboard, no
screenshots, no windows without a title.

A click is written as the element it hit, with its role and path. That reading
happens after the recording, because UI Automation can block and the hook must
not. A click that cannot be read keeps its coordinate and says so in the line.

The recording runs for a fixed time and stops by itself.`,
		Example: `  chen record --allow "Button probe" --for 30s --out record.jsonl`,
		RunE: func(c *cobra.Command, args []string) error {
			if out == "" {
				return fmt.Errorf("no log path: give --out FILE")
			}
			n, err := recordFor(allow, out, forDur)
			if err != nil {
				return err
			}
			fmt.Printf("recorded %d events into %s\n", n, out)
			return nil
		},
	}
	cmd.Flags().StringVar(&out, "out", "", "write the log to FILE (JSON lines)")
	cmd.Flags().DurationVar(&forDur, "for", 30*time.Second, "record for this long, for example 30s or 2m")
	cmd.Flags().StringArrayVar(&allow, "allow", nil, "record only windows whose title or program contains TEXT (repeatable, required)")
	return cmd
}
