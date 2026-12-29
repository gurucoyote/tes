//go:build windows

package main

// Command tree. Every mode of tes is a subcommand; the argument and flag
// handling sits in the cmd_*.go files next to their modes, not in one switch.
// Shape follows the other tools in this workspace (colliope, roderik,
// ptyshare): one file per command, Use with the argument form, short and long
// help from cobra instead of a hand written usage text.

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/go-ole/go-ole"
	wa "github.com/hnakamur/w32uiautomation"
	"github.com/spf13/cobra"
)

// The UIA objects every command works on. Filled by prepareUIA.
var (
	uiaAuto   *wa.IUIAutomation
	uiaWalker *wa.IUIAutomationTreeWalker
	uiaRoot   *wa.IUIAutomationElement
)

// Options that are valid before every subcommand.
var (
	actLogPath string
	sinkPath   string
	eventSink  string
)

func main() {
	if err := newRootCmd().Execute(); err != nil {
		os.Exit(exitCodeFor(err, commandStarted))
	}
}

// commandStarted is set once cobra has accepted the command line.
var commandStarted bool

// checkGlobalFlags refuses a shared flag on a command that would ignore it: an
// unfiltered list that was asked for with --filter is a wrong answer.
func checkGlobalFlags(command string) error {
	switch {
	case filterText != "" && command != "events":
		return errors.New("--filter belongs to events")
	case coordsMode && command != "read":
		return errors.New("--coords belongs to read")
	case readingOrder && command != "read":
		return errors.New("--reading-order belongs to read")
	}
	return nil
}

const rootLong = `tes reads the accessibility (UIA) tree of Windows windows and prints it as
text. It reads dialogs, toasts, Excel and Word without a keyboard, a click or
a focus change.

"tes read" prints the tree; --text and --dialogs are the other two views of
the same window, with the same depth and time flags. "tes" alone lists the
open windows.

Read only by default: nothing is clicked, typed or focused. --help on a
subcommand shows its own arguments and examples.`

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "tes",
		Short:   "Read and operate Windows windows through UI Automation",
		Long:    rootLong,
		Version: buildVersion,
		Example: `  tes                          list the open windows
  tes read "Notepad"           tree of a window, by title part
  tes read --pick 3 6          tree of window 3, depth 6
  tes read --text hermes       the text of a terminal
  tes read --dialogs           dialogs on screen
  tes press "OK" --in "Setup"  press a button
  tes gui probe.js             run a probe window from a script`,
		SilenceUsage:  true,
		SilenceErrors: false,
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) > 0 {
				// Not reachable: with subcommands cobra refuses an unknown
				// first word before RunE ("unknown command"). That is the
				// wanted behaviour, because "tes report" must not silently
				// become a window lookup for the title "report"
				// (measured 15.11.2026, so the old "tes TITEL" shortcut was
				// never in effect, tes-rbz).
				return fmt.Errorf("unknown command %q, list the windows with \"tes\"", args[0])
			}
			listWindows(uiaRoot, uiaWalker)
			return nil
		},
		PersistentPreRunE: func(c *cobra.Command, args []string) error {
			if err := checkGlobalFlags(c.Name()); err != nil {
				return err
			}
			commandStarted = true
			if c.Annotations["noUIA"] == "true" {
				// No UIA tree, but COM may still be needed: the Excel and Word
				// readers reach their application over COM (tes-edx).
				if c.Annotations["needsCOM"] == "true" {
					if err := prepareCOM(); err != nil {
						return err
					}
				}
			} else if err := prepareUIA(); err != nil {
				return err
			}
			eventFilter = filterText
			if actLogPath != "" {
				if err := openActLog(actLogPath); err != nil {
					return err
				}
			}
			if sinkPath != "" {
				if c.Name() == "events" {
					eventSink = sinkPath
				} else {
					openSink(sinkPath)
				}
			}
			return nil
		},
		PersistentPostRun: func(c *cobra.Command, args []string) {
			if actLogPath != "" {
				closeActLog()
			}
		},
	}

	pf := cmd.PersistentFlags()
	pf.StringVar(&filterText, "filter", "", "events only: print only lines that contain TEXT")
	pf.BoolVar(&coordsMode, "coords", false, "read --tree only: append [left,top WxH] to every line")
	pf.BoolVar(&readingOrder, "reading-order", false, "read --tree only: sort siblings in reading order")
	pf.StringVar(&actLogPath, "act-log", "", "write one JSON line per action to FILE")
	pf.StringVar(&sinkPath, "sink", "", "append the output to FILE")

	addDesktopFlag(cmd)
	cmd.SetVersionTemplate("tes {{.Version}}\n")
	cmd.AddCommand(
		newWindowsCmd(),
		newReadCmd(),
		newWatchCmd(),
		newEventsCmd(),
		newLatencyCmd(),
		newBrowserCmd(),
		newWkCmd(),
		newFocusedCmd(),
		newNotificationsCmd(),
		newFindCmd(),
		newPressCmd(),
		newToggleCmd(),
		newSelectCmd(),
		newExpandCmd(),
		newCollapseCmd(),
		newDefaultCmd(),
		newCloseCmd(),
		newActCmd(),
		newObserveCmd(),
		newFocusCmd(),
		newRecordCmd(),
		newCheckCmd(),
		newPatternsCmd(),
		newTypeCmd(),
		newSendTextCmd(),
		newExcelCmd(),
		newWordCmd(),
		newAttrsCmd(),
		newFormatsCmd(),
		newDumpAttributesCmd(),
		newShotCmd(),
		newMacroCmd(),
		newMacroFromLogCmd(),
		newGuiCmd(),
		newVersionCmd(),
	)
	return cmd
}

// prepareUIA sets up COM and the automation objects. COM in an STA requires
// that all calls stay on the thread that initialised, otherwise Go hands the
// goroutine to another thread between calls and events crash.
// prepareCOM pins the thread and initializes COM without touching UI
// Automation. The Excel and Word readers need it and nothing else (tes-edx).
func prepareCOM() error {
	runtime.LockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		return fmt.Errorf("CoInitializeEx: %w", err)
	}
	return nil
}

func prepareUIA() error {
	if err := prepareCOM(); err != nil {
		return err
	}

	var err error
	if uiaAuto, err = wa.NewUIAutomation(); err != nil {
		return fmt.Errorf("NewUIAutomation: %w", err)
	}
	if uiaWalker, err = wa.NewTreeWalker(uiaAuto); err != nil {
		return fmt.Errorf("NewTreeWalker: %w", err)
	}
	if uiaRoot, err = uiaAuto.GetRootElement(); err != nil {
		return fmt.Errorf("GetRootElement: %w", err)
	}
	if cache, err = createCacheRequest(uiaAuto); err != nil {
		return fmt.Errorf("CreateCacheRequest: %w", err)
	}
	for _, id := range []wa.PROPERTYID{
		wa.UIA_NamePropertyId,
		wa.UIA_AutomationIdPropertyId,
		wa.UIA_ClassNamePropertyId,
		wa.UIA_ControlTypePropertyId,
		wa.UIA_ProcessIdPropertyId,
		wa.UIA_IsOffscreenPropertyId,
	} {
		if err := addCachedProperty(cache, id); err != nil {
			return fmt.Errorf("AddProperty: %w", err)
		}
	}
	return nil
}
