//go:build windows

package main

import (
	"fmt"

	"github.com/spf13/cobra"
)

// The gui command builds probe windows from a script. It is the opposite side
// of the reader: chen creates real Win32 controls, another chen call reads
// them back. The two never share a process - a message loop and a UIA run in
// one process would fight over the thread.
//
// Design (PLAN, "Proben-GUI aus goja"): goja exposes probe.window,
// probe.button, probe.edit, probe.list, probe.checkbox and probe.dialog; the
// Win32 side (CreateWindowEx, message loop) stays in Go. Only real controls
// are worth probing, they are what the UIA proxy and NVDA can see.

func newGuiCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:         "gui FILE.js",
		Short:       "Build probe windows from a script",
		Annotations: map[string]string{"noUIA": "true"},
		Long: `Build probe windows from a JavaScript file, so a test can create its own
dialog instead of starting PowerShell.

Not built yet: this command is reserved. The script API (probe.window,
probe.button, probe.edit, probe.list, probe.checkbox, probe.dialog) is
described in PLAN.md, ticket chen-dzx.`,
		Example: `  chen gui probe.js`,
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return fmt.Errorf("gui: not built yet, see PLAN.md and ticket chen-dzx")
		},
	}
	return cmd
}
