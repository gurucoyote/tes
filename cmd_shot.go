//go:build windows

package main

import (
	"strconv"

	"github.com/spf13/cobra"
)

// Options of the screenshot command.
var (
	shotIn        string
	shotPick      int
	shotOut       string
	shotJSON      bool
	shotDiff      string
	shotCrop      string
	shotCropBody  bool
	shotTile      int
	shotThreshold float64
)

func newShotCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "shot [WINDOW]",
		Short: "Take a check image of a window or compare one",
		Long: `Take a check image through PrintWindow(PW_RENDERFULLCONTENT). Office and
WinForms answer with useful images, also when the window is covered. Without
--out the image lands in the Windows temp folder.

The binary runs on the Windows side, so a WSL path like /home/user/bild.png does
not exist for it: --out needs a Windows path, for example
\\wsl.localhost\Ubuntu\root\shot.png (replace Ubuntu with your distribution).

With --diff the new image is compared against a reference: tiles of 16 pixels,
mean colour difference above the threshold counts as different. Exit code 0
equal, 1 different, 2 not comparable, 3 capture failed or picture blank (also
without --diff). Only the visible part is compared; the caller sets zoom and scroll position.`,
		Example: `  tes shot "Bericht.docx"
  tes shot --in "Bericht.docx" --out "\\\\wsl.localhost\\Ubuntu\\root\\shot.png"
  tes shot --in "Bericht.docx" --diff base.png --crop-body`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			title := shotIn
			if title == "" && len(args) > 0 {
				title = args[0]
			}
			// modeShot still parses its own argument list; the flags are
			// translated here so the command line stays cobra shaped.
			raw := []string{}
			if title != "" {
				raw = append(raw, title)
			}
			if shotPick > 0 {
				raw = append(raw, "--pick", strconv.Itoa(shotPick))
			}
			if shotOut != "" {
				raw = append(raw, "--out", shotOut)
			}
			if shotJSON {
				raw = append(raw, "--json")
			}
			if shotDiff != "" {
				raw = append(raw, "--diff", shotDiff)
			}
			if shotCrop != "" {
				raw = append(raw, "--crop", shotCrop)
			}
			if shotCropBody {
				raw = append(raw, "--crop-body")
			}
			if shotTile > 0 {
				raw = append(raw, "--tile", strconv.Itoa(shotTile))
			}
			if shotThreshold >= 0 {
				raw = append(raw, "--threshold", strconv.FormatFloat(shotThreshold, 'f', -1, 64))
			}
			modeShot(uiaRoot, uiaWalker, raw)
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&shotIn, "in", "", "window to capture (title part)")
	f.IntVar(&shotPick, "pick", 0, "window number from the window list")
	f.StringVar(&shotOut, "out", "", "where to write the image (Windows path)")
	f.BoolVar(&shotJSON, "json", false, "print the result as JSON")
	f.StringVar(&shotDiff, "diff", "", "reference image to compare against")
	f.StringVar(&shotCrop, "crop", "", "compare only this rectangle: x,y,w,h")
	f.BoolVar(&shotCropBody, "crop-body", false, "compare only the document body")
	f.IntVar(&shotTile, "tile", 16, "tile size for the comparison")
	f.Float64Var(&shotThreshold, "threshold", 8, "mean colour difference that counts as different")
	return cmd
}
