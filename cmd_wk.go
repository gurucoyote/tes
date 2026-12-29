//go:build windows

package main

// tes wk: send one command to a running WebKit window through the relay that
// `tes browser --engine webkit` keeps open in its profile directory.

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
)

var wkFlags struct {
	profile string
	op      string
	url     string
	script  string
	text    string
	key     string
	x       float64
	y       float64
}

func newWkCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "wk",
		Short: "Send one command to a running WebKit browser window",
		Long: "Talks to the relay of a tes browser window started with --engine webkit.\n" +
			"Ops: navigate, back, forward, reload, eval, text, title, href, type, press, click.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWk()
		},
	}
	f := cmd.Flags()
	f.StringVar(&wkFlags.profile, "profile", "", "profile directory of the running WebKit window")
	f.StringVar(&wkFlags.op, "op", "text", "command: navigate, back, forward, reload, eval, text, title, href, type, press, click")
	f.StringVar(&wkFlags.url, "url", "", "target for op navigate")
	f.StringVar(&wkFlags.script, "script", "", "script for op eval")
	f.StringVar(&wkFlags.text, "text", "", "text for op type")
	f.StringVar(&wkFlags.key, "key", "", "key for op press, e.g. enter, tab, a")
	f.Float64Var(&wkFlags.x, "x", 0, "x coordinate for op click")
	f.Float64Var(&wkFlags.y, "y", 0, "y coordinate for op click")
	return cmd
}

func runWk() error {
	profile := wkFlags.profile
	if profile == "" {
		return fmt.Errorf("wk: --profile is required")
	}
	client, err := dialWebkitRelay(profile)
	if err != nil {
		return fmt.Errorf("wk: %w", err)
	}
	req := wkRequest{
		Op:     wkFlags.op,
		URL:    wkFlags.url,
		Script: wkFlags.script,
		Text:   wkFlags.text,
		Key:    wkFlags.key,
		X:      wkFlags.x,
		Y:      wkFlags.y,
	}
	ans, err := client.call(req, 20*time.Second)
	if err != nil {
		return fmt.Errorf("wk: %w", err)
	}
	if ans.Error != "" {
		fmt.Fprintln(os.Stderr, "wk:", ans.Error)
		os.Exit(1)
	}
	if ans.Value != "" {
		fmt.Println(ans.Value)
	}
	return nil
}
