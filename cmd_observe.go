//go:build windows

package main

// chen observe shows what happens in the windows that are not in front: a
// dialog opening in Excel, a window disappearing, a program starting.
// It is the command line face of the observer; chen gui shows the same events.

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
)

func newObserveCmd() *cobra.Command {
	var forDuration time.Duration
	var debugWindows bool
	var tick time.Duration
	cmd := &cobra.Command{
		Use:   "observe",
		Short: "Report what changes in the windows behind the one in front",
		Long: `Watch every top-level window and print the changes as JSON lines: a dialog that
opened, a window that appeared or vanished. Repeated events on the same window
are merged, so a busy window does not drown the output.

The observer runs on its own thread with its own automation object and skips a
window the actor is working on. It never brings a window to the front.`,
		Example: `  chen observe
  chen observe --for 20s`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			locks := &windowLocks{}
			obs := newObserver(locks)
			obs.debug = debugWindows
			if tick > 0 {
				obs.interval = tick
			}
			if err := obs.start(); err != nil {
				return fmt.Errorf("observer: %w", err)
			}
			defer obs.stopNow()

			condensed := condense(obs.events(), 300*time.Millisecond, 5*time.Second)
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)

			var deadline <-chan time.Time
			if forDuration > 0 {
				deadline = time.After(forDuration)
			}
			for {
				select {
				case e, ok := <-condensed:
					if !ok {
						return nil
					}
					enc.Encode(e)
				case <-deadline:
					return nil
				}
			}
		},
	}
	cmd.Flags().DurationVar(&forDuration, "for", 0, "stop after this time; default runs until interrupted")
	cmd.Flags().DurationVar(&tick, "interval", 0, "how often to look; default 1500ms")
	cmd.Flags().BoolVar(&debugWindows, "debug", false, "print the number of windows seen on every tick")
	return cmd
}
