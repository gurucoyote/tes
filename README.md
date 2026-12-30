# tes

[![build](https://github.com/gurucoyote/tes/actions/workflows/build.yaml/badge.svg)](https://github.com/gurucoyote/tes/actions/workflows/build.yaml)
[![release](https://img.shields.io/github/v/release/gurucoyote/tes?include_prereleases&sort=semver)](https://github.com/gurucoyote/tes/releases)

tes reads Windows windows.

It prints the accessibility (UI Automation) tree of a window as text, reads the
text that is not in the tree, and reads the content of Word and Excel. It does
this without a keyboard, without a click and without taking the focus. When it
is allowed to act, it presses, toggles and types under a confirmation policy,
and it verifies the result instead of assuming it.

Named after card 14 of a deck: the bat, Ohtek name TEs - "neither bird nor
mouse". A sense that works without light, which is what this tool is for: seeing
what the screen says while nobody is looking at it. The tool grew up as `chen`
inside a larger workspace and moved to its own repository in December 2026.

Status: 0.0.11, a working prototype. The interfaces may still change.

## What it is

A single Go binary for Windows (32-bit, no cgo). It starts as a command line
tool and can build small windows of its own from a JavaScript file.

- Read: window list, accessibility tree, text through the TextPattern, dialogs
  with their fields and buttons, notifications and toasts, focus, changes.
- Act: press, toggle, select, expand, collapse, close, type into fields, send
  keystrokes, bring a window to the front. Every action is checked afterwards.
- Office: read Excel sheets, ranges and formats, write a cell; read a Word
  document, its paragraphs and fonts, append a paragraph.
- Browser: start a Chromium with its own profile, drive the page over the
  DevTools protocol, embed its window, or talk to Playwright's Firefox and
  WebKit builds over their pipes.
- Automate: JSON orders on stdin, JavaScript macros with goja, a recording of
  the user's own clicks and action keys, and a GUI builder for probe windows.
- Check: save a window image and compare a later one against it, save paragraph
  formats as a baseline and diff against it, measure how long tree reads take.

## Who it is for

- Screen reader users who need to read what is on the screen, including dialogs
  and toasts that cannot be reached with the keyboard, and who do not want
  their focus pulled away.
- Agents and scripts that have to read and operate legacy Windows programs.
  There is no RPA suite behind this, only UI Automation, COM and two browser
  protocols.
- Testers who need a window's state as text or as a checked image, without a
  person in front of it.

## What it cannot do

- Only Windows. Linux (AT-SPI) and macOS (AX) are planned directions, not code.
- No clicking by coordinates and no screenshot as the basis of an action.
  Images are for checking only.
- No scrolling and no drag and drop; UI Automation has no usable pattern for
  them here.
- No clipboard, no free text capture, no secrets. Typing refuses password and
  secret fields even with `--yes`. The one exception is a page in the tes
  browser: an order to `act` fills a password field with `"yes": true`.
- It sees only what the UI Automation provider offers. Excel cell contents and
  terminal text need their own paths (COM, TextPattern). `find` cannot see cells.
- 32-bit on purpose: some windows are only readable from a 32-bit process, and
  some endpoint protection blocks fresh 64-bit Go binaries. There is no 64-bit
  release.
- Toasts live for a few seconds. Reading one has to happen in the same moment,
  or the expiration time has to be raised.
- The pure part (argument parsing, verdict and exit code, line splitting, layout
  arithmetic) is covered by `go test` on any host, Windows or not. The program
  itself is accepted on a live window: output and exit code in one call. The
  tree walks also run against a UIA tree of Go structs
  (`GOOS=windows GOARCH=386 go test`, needs Windows, opens no window).

## Download

A release is one zip: [releases](https://github.com/gurucoyote/tes/releases)
carries `tes-v0.0.11-windows-386.zip` and a `SHA256SUMS` file beside it. The zip
holds a directory of the same name with `tes32.exe`, `LICENSE`, `README.md` and
`NOTICE`; unpack it anywhere and run the exe, there is nothing to install.

Only windows/386 is published. 32-bit is not a fallback here: some windows are
only readable from a 32-bit process. Every release is tagged, and the binary
reports the number of its tag (`tes 0.0.11`); a build from a working copy says
`dev`. How the number is set, why there is no 64-bit cut, and how a release is
cut are in `docs/release.md`.

## Requirements

- Windows 10 or 11. Developed and measured on Windows 11.
- Nothing to install for the binary itself. No runtime, no shared libraries.
- For reading Excel or Word: the application open with the document.
- For the browser commands: Chrome, Edge or Chromium for the default engine;
  the Playwright builds for the `firefox` and `webkit` engines.
- To build: Go 1.27.5 or newer (the version named in `go.mod`), on any host. Cross-compiling from Linux works.

## Build and run

```
./scripts/build-tes.sh            # reads VERSION, writes tes32.exe
./scripts/build-tes.sh --debug    # with symbols for stack traces
./tes32.exe version               # tes 0.0.11
./tes32.exe                       # list the open windows
```

The script sets `GOOS=windows GOARCH=386 CGO_ENABLED=0`, generates the resource
from `scripts/tes.exe.manifest`, and strips the binary. A plain `go build`
works but writes `dev` as the version; the script is the canonical way.

From WSL the binary runs directly through Windows interop. It does not need a
copy under `/mnt/c`.

## First steps

```
tes                                   # the open windows, with PID and process
tes read "Notepad"                    # the tree of a window, by title part
tes read --pick 4 6 30                # window 4, depth 6, 30 seconds
tes read --text --pick 4              # the text of window 4
tes read --dialogs                    # every open dialog, in reading order
tes focused                           # what the user is working in
tes notifications                     # dialogs, tooltips, toasts, popups
tes find "Speichern"                  # where is an element with this name
```

Every command has its own help: `tes read --help`, `tes press --help`. `tes
--help` lists all commands.

Read-only by default: nothing is clicked, typed or focused. The commands that
can act are `press`, `toggle`, `select`, `expand`, `collapse`, `default`,
`close`, `type`, `send-text`, `focus`, `act` and `macro`; `record` only listens.

## Commands

Reading:

- `windows` - all top-level windows with kind, title, PID and process. `>` marks
  the foreground window, `*` dialogs, tooltips, toasts and popups.
- `read [WINDOW]` - the tree, one element per line: kind, name, AutomationId,
  class, offscreen. `--text` reads through the TextPattern; `--dialogs` prints
  every dialog with texts, fields and buttons.
- `focused` - the foreground window and the focused child.
- `find NEEDLE` - an element by name in every window (not cell contents).
- `notifications` - everything that looks like a notification.
- `watch [WINDOW]` - read a tree several times and print the difference.
- `events [SECONDS]` - UI events as JSON lines: dialog-appeared, dialog-gone,
  focus, structure, property.
- `observe` - changes in the windows behind the one in front, as JSON lines.
- `latency` - how long a tree walk takes, round after round, with p50 and p95.

Acting:

- `press NAME` - a button or menu item, with `--in WINDOW`.
- `toggle NAME` - a check box or switch; `select`, `expand`, `collapse` follow
  the same shape.
- `default NAME` - the legacy layer's default action.
- `close [WINDOW]` - close a window; the focus stays where it is.
- `type TEXT --field NAME --in WINDOW --yes` - write through the ValuePattern
  and read the value back.
- `send-text TEXT --in WINDOW --yes` - keystrokes for windows without a
  ValuePattern; the window must already be in front.
- `focus [TITLE]` - bring a window to the front and say whether it worked.
- `check NAME` - the patterns and state of an element, plus the default button
  flag; look before acting instead of guessing the way.
- `patterns NAME` - which patterns an element offers.

Office:

- `excel` - the open workbook: active cell and format; `--sheets`, `--names`,
  `--range A1:D20`, `--json`, `--set A1=42`, `--workbook TEXT`.
- `word` - the document body, paragraphs, styles and font; `--append TEXT`,
  `--json`.
- `attrs [WINDOW]` - font and paragraph attributes of the selection.
- `formats [WINDOW]` - font and format per paragraph; `--save` and `--against`
  keep and compare a baseline.
- `dump-attributes [WINDOW]` - which attribute ids Word answers for a paragraph.

Browser:

- `browser --url URL` - start a browser with its own profile and show it. The
  default keeps it as its own window, which a screen reader reads as a page;
  `--embed` puts it inside a tes window, `--overlay` lays it over, `--toolbar`
  adds back, forward, reload and an address field. `--attach PID` takes over a
  running window; `--engine chromium|firefox|webkit` chooses the transport.
  `--headless` opens no window at all and keeps the page for `act` and `wk`.
- `wk` - one command to a running WebKit window: navigate, eval, text, type,
  press, click.
- `act` also drives the page: navigate, click, type, text.

Automation:

- `act` - action orders as JSON lines on stdin, one JSON answer each.
- `macro FILE.js` - a goja macro that may read and act; `macro-from-log` builds
  one from an action log.
- `record --allow TEXT --for 30s --out FILE` - the user's own clicks and action
  keys in allowed windows. No typed text, nothing in password fields.
- `gui FILE.js` - build a real Win32 window from a script: labels, fields,
  buttons, lists, tables, trees, menus, toolbar, status bar, tray, timers and
  event callbacks. Values named in the script come back as JSON.
  `--no-activate` shows the window without taking the focus, `--hidden` never
  shows it.

Checking:

- `shot [WINDOW]` - an image through PrintWindow, with a plausibility check;
  `--diff REFERENCE` compares against an earlier image.
- `formats --save` / `--against` - baseline comparison for paragraph formats.
- `latency` - answer time of the tree over a longer run.

Global flags before any command: `--sink FILE`, `--act-log FILE`, and
`--desktop NAME`, which runs the command on a separate desktop that is never
shown. `--filter` belongs to `events`, `--coords` and `--reading-order` to the
tree of `read`.

## Safety

Acting is a policy, not a habit. Five stages:

- `free` - toggle, select, expand, collapse: reversible, acts at once.
- `bound` - press, close, legacy default: only inside a named window or a
  dialog.
- `locked` - names that carry a consequence (save, delete, send, exit, cancel,
  and their German equivalents) need `--yes`, even inside a dialog.
- `background` - the target window is not in front: the legacy layer is tried
  first, which changes the element without raising the window. Only the
  fallback raises it, and that needs `--yes`.
- `type` - the strictest: a named field and a named window, ValuePattern only,
  never a password or secret field, at most 2000 characters, always `--yes`.

Every action is verified afterwards: the state is read back and compared. The
answer is `confirmed`, `not confirmed`, `unverifiable` or `refused`, not "sent".
`--dry-run` shows what would be hit. A background action without a window
binding is refused, because nothing says which window was meant.

Every action also writes one line to the action log: what was done, at which
element in which window, under which stage, with which result. It never contains
typed text, field contents or the mouse position.

## Exit codes

- `0` - executed and verified (or read complete).
- `1` - error.
- `2` - arguments, unknown flag, a flag from the wrong mode.
- `3` - refused, or nothing delivered, or ambiguous target.
- `4` - delivered, effect not verified.
- `5` - not found.

`shot --diff` has its own set: `0` equal, `1` differences found, `2` not
comparable, `3` capture failed or picture blank. A plain `shot` also ends with
`3` when the picture is blank.

## How it is built

- One cobra command tree; one `cmd_*.go` per command, all in `package main`.
- UI Automation through `github.com/hnakamur/w32uiautomation`, with a small
  vtable shim (`uia_shim.go`) for what the 2021 library does not cover.
- Text through the TextPattern; documents through COM (`go-ole`) for Excel and
  Word; the legacy layer as the background path.
- Browsers without a third-party library: a WebSocket client for Chromium's
  DevTools protocol, and the pipe protocols of Playwright's Firefox (Juggler)
  and WebKit builds (Inspector), in `cdp.go` and the `cmd_browser_*.go` files.
- Windows and menus through `github.com/lxn/walk`, so the controls are real
  Win32 controls and appear in the tree.
- Scripts through `github.com/dop251/goja`.
- Every run carries a time budget and reports an incomplete read as incomplete,
  instead of presenting it as the whole window.

## Documentation

- `docs/handbuch.md` - the German operating manual: all measurements, limits
  and examples from the first months.
- `docs/` - measurement notes and analyses, one file per question (German).
- `PLAN.md` - the decision log, with the questions that were decided and the
  ones deliberately left open (German).
- `NOTICE` - the dependencies with versions and copyright lines.
- `docs/release.md` - version scheme, what a release archive holds, and how one
  is cut (German).

## Status

Version 0.0.11. 146 tickets so far, 138 closed, 8 open: two P1 bugs around
focus when a browser is embedded (walk takes the focus on every layout;
Playwright's Chromium raises its window for two seconds before embedding), the
WebKit engine command and an x/text bump as P2, and four smaller ones (Firefox
without CDP, a twin-window probe, the untested Windows entry points, and the
GUID/vet cleanup). Electron windows are untested.

## Licence

BSD-3-Clause, see `LICENSE`. A shipped binary carries the notices of its
dependencies; `NOTICE` names them with their fixed versions.
