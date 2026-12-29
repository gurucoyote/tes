//go:build windows

package main

import (
	"strconv"

	"github.com/spf13/cobra"
)

// Options of watch, events, notifications and find.
var (
	watchPick     int
	watchDepth    int
	watchInterval int
	watchRounds   int

	eventsSeconds int

	notifyDepth   int
	notifySeconds int

	findPick    int
	findIn      string
	findDepth   int
	findSeconds int
)

func newWatchCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "watch [WINDOW]",
		Short: "Repeat a tree read and report what changed",
		Long: `Read the tree of one window several times and print the difference between
the rounds. This is about structure, not events: it tells what appeared or
disappeared inside the window. For a stream of changes use "tes events".`,
		Example: `  tes watch "Setup" --rounds 10 --interval 2
  tes watch --pick 3 10 2 6`,
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			title := ""
			if len(args) > 0 {
				title = args[0]
			}
			if len(args) > 1 {
				positional(&watchInterval, args[1])
			}
			if len(args) > 2 {
				positional(&watchRounds, args[2])
			}
			if len(args) > 3 {
				positional(&watchDepth, args[3])
			}
			if title == "" && watchPick == 0 {
				return errNeedTarget()
			}
			target, err := resolveWindow(title, watchPick)
			if err != nil {
				return err
			}
			defer target.Release()
			modeWatch(target, uiaWalker, watchDepth, watchInterval, watchRounds)
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVar(&watchPick, "pick", 0, "window number from the window list")
	f.IntVarP(&watchDepth, "depth", "d", 10, "maximum depth of the tree")
	f.IntVar(&watchInterval, "interval", 2, "seconds between two reads")
	f.IntVar(&watchRounds, "rounds", 10, "number of reads")
	return cmd
}

func newEventsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "events [SECONDS]",
		Short: "Stream UI events as JSON lines",
		Long: `Watch the desktop and write events as JSON lines: dialog-appeared,
dialog-gone, focus, structure, property. The stream works without a window;
with --pick it is limited to that window.

Use --sink FILE to write into a file and --filter TEXT to narrow the stream.
Without --pick the structure and property events stay quiet, otherwise the
whole desktop would flood the output.

--pick binds to a window: a number from the window list, a part of its title,
or pid:N. A number is a snapshot and shifts while a program starts, the other
two stay stable. When the bound window closes and the program keeps another
one (Outlook closes the mail window and keeps the main window), the stream
moves on to that window instead of ending.

Focus events come from the whole desktop, because UIA offers no per-window
subscription for them; with --pick only focus changes of the watched process
reach the stream. Dialogs are searched in that process too (2026-11-12).`,
		Example: `  tes events 60 --sink "\\\\wsl.localhost\\Ubuntu\\root\\events.jsonl"
  tes events --pick 3 --filter Setup 120`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) > 0 {
				positional(&eventsSeconds, args[0])
			}
			// root.go sets the filter only together with --sink.
			eventFilter = filterText
			target := uiaRoot
			if eventsPickSpec != "" {
				e, err := resolveWindowSpec(uiaRoot, uiaWalker, eventsPickSpec)
				if err != nil {
					return refuseAmbiguous(err)
				}
				if e != nil {
					target = e
				}
			}
			modeEvents(uiaAuto, uiaRoot, uiaWalker, target, eventsSeconds, eventSink)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&eventsPickSpec, "pick", "", "bind to a window: number, title part, or pid:N")
	f.IntVarP(&eventsSeconds, "seconds", "s", 60, "how long to watch")
	return cmd
}

// eventsPickSpec is a window number, a title part or "pid:N". The number is a
// snapshot and shifts while a program starts; the other two are stable.
var eventsPickSpec string

func newNotificationsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "notifications",
		Short: "Show dialogs, tooltips, toasts and popups",
		Long: `Collect everything that looks like a notification: dialogs, tooltips,
toasts and popups, with their buttons and texts. This is the fastest way to
see what just appeared on the desktop.`,
		Example: `  tes notifications
  tes notifications --depth 6 --seconds 10`,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, args []string) error {
			modeNotifications(uiaRoot, uiaWalker, notifyDepth, notifySeconds)
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVarP(&notifyDepth, "depth", "d", 10, "maximum depth of the tree")
	f.IntVarP(&notifySeconds, "seconds", "s", 20, "time limit")
	return cmd
}

func newFindCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "find NEEDLE",
		Short: "Find an element by name in every window",
		Long: `Look for an element whose name contains NEEDLE. Cell contents do not count:
Excel does not put cells into the tree as named elements, use "tes excel" for
those. Text from terminals and rich edit controls comes through "tes read --text".

Prefix the needle with "id:" to look for the AutomationId instead of the name,
and match it exactly. That is the same form press takes, and it is the one that
survives a name that moves.`,
		Example: `  tes find "error"
  tes find "Speichern" --depth 16
  tes find "id:Body" --in "einrueckung.docx"`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modeFind(uiaRoot, uiaWalker, args[0], findDepth, findSeconds, findPick, findIn)
			return nil
		},
	}
	f := cmd.Flags()
	f.IntVar(&findPick, "pick", 0, "limit the search to this window number")
	f.StringVar(&findIn, "in", "", "only look in this window (title part or pid:N)")
	f.IntVarP(&findDepth, "depth", "d", 12, "maximum search depth")
	f.IntVarP(&findSeconds, "seconds", "s", 30, "time limit")
	return cmd
}

// positional writes a number from the arguments into a flag value, if it is
// one. Old calls put depth and seconds positionally, the flags stay the
// clearer way.
func positional(dst *int, s string) {
	if v, err := strconv.Atoi(s); err == nil {
		*dst = v
	}
}
