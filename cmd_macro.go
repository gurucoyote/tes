//go:build windows

package main

import (
	"github.com/spf13/cobra"
)

// Options of the two macro commands.
var (
	macroJSON bool
	macroOut  string
)

func newMacroCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "macro FILE.js",
		Short: "Run a goja macro",
		Long: `Run a macro: JavaScript that may read and operate dialogs, but write nothing.
The engine is the same as in ebenezer and roderik: not thread safe, LockOSThread
before every COM call, a time limit per step, no file system and no shell in
the sandbox.

A macro that changes Excel cells is deliberately not offered.`,
		Example: `  chen macro scripts/dialog-cleanup.js
  chen macro probe.js --json`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modeMacro(uiaRoot, uiaWalker, args[0], macroJSON)
			return nil
		},
	}
	cmd.Flags().BoolVar(&macroJSON, "json", false, "print the result as JSON")
	return cmd
}

func newMacroFromLogCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "macro-from-log LOG.jsonl",
		Short: "Build a macro from an action log",
		Long: `Build a goja macro from an action log (.jsonl, written with --act-log).
Only steps with result "confirmed" are taken, each own step gets an assert
before and after, steps that cannot be replayed stay as a comment.

Texts are never logged, so the macro never carries them.`,
		Example: `  chen macro-from-log log.jsonl --out cleanup.js`,
		Args:    cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			modeMacroFromLog(args[0], macroOut)
			return nil
		},
	}
	cmd.Flags().StringVarP(&macroOut, "out", "o", "", "write the macro into this file")
	return cmd
}
