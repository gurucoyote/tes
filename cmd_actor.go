//go:build windows

package main

// tes act runs orders from standard input and answers one JSON line each.
// It is the testable face of the actor: the GUI uses the same actor object
// directly, this command only speaks JSON to it.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

func newActCmd() *cobra.Command {
	var pretty bool
	cmd := &cobra.Command{
		Use:   "act",
		Short: "Run action orders from standard input, one JSON line each",
		Long: "Reads orders as JSON lines, one per line, and answers each with one\n" +
			"JSON line. Orders run one after another on a single thread.\n\n" +
			"Each order: {\"num\":1,\"action\":\"press\",\"element\":\"OK\",\"window\":\"Title\",\"yes\":true}\n" +
			"Actions: toggle, select, expand, collapse, press, default, close.\n" +
			"A type order with a window writes a field:\n" +
			"  {\"num\":2,\"action\":\"type\",\"element\":\"Feld\",\"window\":\"Title\",\"value\":\"text\",\"yes\":true}\n" +
			"Without a window, type, click, navigate and text go to the browser page.\n\n" +
			"Example:\n" +
			"  echo '{\"num\":1,\"action\":\"press\",\"element\":\"OK\",\"window\":\"Setup\",\"yes\":true}' | tes act",
		RunE: func(c *cobra.Command, args []string) error {
			a := newActor()
			if err := a.start(); err != nil {
				return err
			}
			defer a.shutdown()
			enc := json.NewEncoder(os.Stdout)
			enc.SetEscapeHTML(false)
			if pretty {
				enc.SetIndent("", "  ")
			}
			in := bufio.NewScanner(os.Stdin)
			in.Buffer(make([]byte, 0, 64*1024), 1024*1024)
			for in.Scan() {
				line := in.Bytes()
				if len(line) == 0 {
					continue
				}
				var req actRequest
				// Unknown keys are refused, not ignored: a misspelled switch
				// used to act for real (dryRun was ignored and a button in a
				// Word dialog was really pressed, tes-ykb, 13.11.2026).
				dec := json.NewDecoder(bytes.NewReader(line))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&req); err != nil {
					fmt.Fprintf(os.Stderr, "act: bad order: %v\n", err)
					enc.Encode(actReply{Verdict: "error", Error: err.Error()})
					continue
				}
				enc.Encode(a.submit(req))
			}
			return in.Err()
		},
	}
	cmd.Flags().BoolVar(&pretty, "pretty", false, "indent the JSON output")
	return cmd
}
