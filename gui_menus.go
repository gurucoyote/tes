//go:build windows

//lint:file-ignore ST1001 the declarative DSL is imported dot-style on purpose

package main

// Menu, toolbar, status bar parts and tray (tes-2vo, tes-lo5).
//
// All of it consists of real Windows elements, not drawing: the menu bar and
// its items therefore end up in the UIA tree, and NVDA reads them as in any
// other program. A menu item can carry submenus, a shortcut, a check mark and a
// callback into the script.
//
// The script describes them as plain objects (labels are the script's content):
//
//	window({menu: [{text: "Datei", items: [
//	        {text: "Neu", shortcut: "Ctrl+N", onClick: ...},
//	        {separator: true},
//	        {text: "Ende", onClick: function(){ close(); }},
//	]}]})
//
// Set in gui_build.go, read in gui_script.go.

import (
	"fmt"
	"image"
	"image/color"
	"os"
	"strconv"
	"strings"

	"github.com/dop251/goja"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
)

// parseShortcut turns "Ctrl+Shift+N" or "F5" into what walk expects. Unknown
// names are an error, not a guess: a menu entry with the wrong key would act
// when somebody presses something else.
func parseShortcut(text string) (walk.Modifiers, walk.Key, error) {
	var mods walk.Modifiers
	key := walk.Key(0)
	parts := strings.Split(text, "+")
	for i, part := range parts {
		name := strings.ToLower(strings.TrimSpace(part))
		if name == "" {
			return 0, 0, fmt.Errorf("shortcut %q has an empty part", text)
		}
		last := i == len(parts)-1
		if !last {
			switch name {
			case "ctrl", "control", "strg":
				mods |= walk.ModControl
			case "shift", "umschalt":
				mods |= walk.ModShift
			case "alt":
				mods |= walk.ModAlt
			default:
				return 0, 0, fmt.Errorf("shortcut %q: unknown modifier %q", text, part)
			}
			continue
		}
		if len(name) == 1 {
			c := name[0]
			switch {
			case c >= 'a' && c <= 'z':
				key = walk.Key(c - 'a' + 'A') // virtual key codes are upper case
			case c >= '0' && c <= '9':
				key = walk.Key(c)
			default:
				// The code of a punctuation mark is another key: "." is Delete.
				return 0, 0, fmt.Errorf("shortcut %q: unknown key %q", text, part)
			}
			continue
		}
		if len(name) >= 2 && name[0] == 'f' {
			if n, err := strconv.Atoi(name[1:]); err == nil && n >= 1 && n <= 24 {
				key = walk.Key(0x70 + n - 1) // VK_F1
				continue
			}
		}
		switch name {
		case "enter", "return":
			key = walk.Key(0x0D)
		case "escape", "esc":
			key = walk.Key(0x1B)
		case "space", "leertaste":
			key = walk.Key(0x20)
		case "tab":
			key = walk.Key(0x09)
		case "delete", "entf":
			key = walk.Key(0x2E)
		case "left", "links":
			key = walk.Key(0x25)
		case "up", "oben":
			key = walk.Key(0x26)
		case "right", "rechts":
			key = walk.Key(0x27)
		case "down", "unten":
			key = walk.Key(0x28)
		default:
			return 0, 0, fmt.Errorf("shortcut %q: unknown key %q", text, part)
		}
	}
	if key == 0 {
		return 0, 0, fmt.Errorf("shortcut %q names no key", text)
	}
	return mods, key, nil
}

// runAction calls a menu, toolbar, status bar or tray callback.
func (b *guiBinder) runAction(what string, cb goja.Callable) {
	if cb != nil {
		b.state.call(what, cb)
	}
}

// menuItems turns the script's objects into declarative menu entries. A point
// with items becomes a submenu, a point with separator true becomes a line. The
// toolbar takes the same entries; where names the place in error messages.
func (b *guiBinder) menuItems(where string, specs []menuItemSpec) []MenuItem {
	out := make([]MenuItem, 0, len(specs))
	for _, s := range specs {
		if s.separator {
			out = append(out, Separator{})
			continue
		}
		if len(s.items) > 0 {
			out = append(out, Menu{Text: s.text, Items: b.menuItems(where, s.items)})
			continue
		}
		cb := s.onClick
		item := Action{
			Text:      s.text,
			Checkable: s.checkable,
			Checked:   s.checked,
			OnTriggered: func() {
				b.runAction(where+" "+s.text, cb)
			},
		}
		if s.shortcut != "" {
			mods, key, err := parseShortcut(s.shortcut)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gui: %v\n", err)
			} else {
				item.Shortcut = Shortcut{Modifiers: mods, Key: key}
			}
		}
		if s.disabled {
			item.Enabled = false
		}
		out = append(out, item)
	}
	return out
}

// statusBarItems builds the sections of the status bar. A plain string in the
// script still means one section.
func (b *guiBinder) statusBarItems(specs []statusItemSpec) []StatusBarItem {
	out := make([]StatusBarItem, 0, len(specs))
	for _, s := range specs {
		cb := s.onClick
		item := StatusBarItem{Text: s.text, ToolTipText: s.tooltip, Width: s.width}
		if cb != nil {
			item.OnClicked = func() {
				b.runAction("statusbar "+s.text, cb)
			}
		}
		out = append(out, item)
	}
	return out
}

// startTray puts the icon next to the clock. Without an icon Windows shows
// nothing at all, so a system icon is used when the script names none.
func startTray(mw *walk.MainWindow, spec *traySpec, run func(string, goja.Callable)) (*walk.NotifyIcon, error) {
	if spec == nil {
		return nil, nil
	}
	ni, err := walk.NewNotifyIcon(mw)
	if err != nil {
		return nil, fmt.Errorf("tray: %w", err)
	}
	// A drawn icon instead of a system one: NewIconFromSysDLL with the shell
	// icon failed (SHDefExtractIcon, 13.11.2026), and a tray icon without an
	// image shows nothing at all.
	icon, iconErr := trayIcon()
	if iconErr != nil {
		fmt.Fprintf(os.Stderr, "gui: tray icon: %v\n", iconErr)
	} else if err := ni.SetIcon(icon); err != nil {
		fmt.Fprintf(os.Stderr, "gui: tray icon: %v\n", err)
	}
	tip := spec.tooltip
	if tip == "" {
		tip = spec.text
	}
	if tip != "" {
		if err := ni.SetToolTip(tip); err != nil {
			fmt.Fprintf(os.Stderr, "gui: tray tooltip: %v\n", err)
		}
	}
	cb := spec.onClick
	if cb != nil {
		ni.MouseDown().Attach(func(x, y int, button walk.MouseButton) {
			if button == walk.LeftButton {
				run("tray", cb)
			}
		})
		// walk does not pass on the Enter key of the notification area, so the
		// keyboard reaches the callback through the context menu.
		open := walk.NewAction()
		label := spec.text
		if label == "" {
			label = tip
		}
		if label == "" {
			label = "Open"
		}
		if err := open.SetText(label); err != nil {
			return nil, fmt.Errorf("tray menu: %w", err)
		}
		open.Triggered().Attach(func() { run("tray", cb) })
		if err := ni.ContextMenu().Actions().Add(open); err != nil {
			return nil, fmt.Errorf("tray menu: %w", err)
		}
	}
	if err := ni.SetVisible(true); err != nil {
		return nil, fmt.Errorf("tray visible: %w", err)
	}
	return ni, nil
}

// trayIcon draws a small square with a dot: visible at 16 and 32 pixels, and
// no dependency on an icon file or a system library.
func trayIcon() (*walk.Icon, error) {
	const size = 16
	im := image.NewRGBA(image.Rect(0, 0, size, size))
	edge := color.RGBA{R: 0x33, G: 0x66, B: 0x99, A: 0xFF}
	fill := color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	mark := color.RGBA{R: 0x33, G: 0x66, B: 0x99, A: 0xFF}
	for y := range size {
		for x := range size {
			switch {
			case x == 0 || y == 0 || x == size-1 || y == size-1:
				im.Set(x, y, edge)
			case x >= 5 && x <= 10 && y >= 5 && y <= 10:
				im.Set(x, y, mark)
			default:
				im.Set(x, y, fill)
			}
		}
	}
	return walk.NewIconFromImageForDPI(im, 96)
}
