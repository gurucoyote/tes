// What the recorder writes: the event and its line in the log. The hooks are in
// record.go.

package main

import "strings"

// recEvent is one line of the log. The shape follows Stufe B and adds source,
// so a macro built from tes's own actions and one from human steps can be told
// apart (tes-7ek).
type recEvent struct {
	Time    string `json:"time"`
	Ms      int64  `json:"ms"`
	Source  string `json:"source"`
	Kind    string `json:"kind"`
	Key     string `json:"key,omitempty"`
	X       int32  `json:"x,omitempty"`
	Y       int32  `json:"y,omitempty"`
	Element string `json:"element,omitempty"`
	Role    string `json:"role,omitempty"`
	Path    string `json:"path,omitempty"`
	Window  string `json:"window,omitempty"`
	PID     uint32 `json:"pid,omitempty"`
	Note    string `json:"note,omitempty"`
	// hwnd is the control the event went to, not written to the log.
	hwnd uintptr
}

// recLine is one line in the format of stage B (actEntry), plus the fields that
// only a recording can have. The same generator reads both (tes-7ek).
type recLine struct {
	Time    string `json:"time"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	Window  string `json:"window"`
	PID     int32  `json:"pid"`
	Path    string `json:"path"`
	Stage   string `json:"stage"`
	Result  string `json:"result"`
	Finding string `json:"finding"`
	Source  string `json:"source"`
	Key     string `json:"key,omitempty"`
	Role    string `json:"role,omitempty"`
	X       int32  `json:"x,omitempty"`
	Y       int32  `json:"y,omitempty"`
	Ms      int64  `json:"ms,omitempty"`
}

// asLine turns an event into the line format. What a person did becomes the
// action that is closest to it: Enter and Space press the focused element, Tab
// and the arrows move between elements, Escape closes. A modifier alone has no
// playable equivalent and is marked unusable, so a generator never mistakes it
// for a step (tes-7ek).
func (e recEvent) asLine() recLine {
	line := recLine{
		Time:    e.Time,
		Window:  e.Window,
		PID:     int32(e.PID),
		Path:    e.Path,
		Stage:   "recorded",
		Result:  "confirmed",
		Finding: e.Note,
		Source:  e.Source,
		Key:     e.Key,
		Role:    e.Role,
		Ms:      e.Ms,
	}
	if line.Source == "" {
		line.Source = "human"
	}
	if e.Kind == "click" || e.Kind == "right-click" {
		line.Action = e.Kind
		line.Target = e.Element
		line.X, line.Y = e.X, e.Y
		if e.Element == "" || e.Role == "" || strings.Contains(e.Note, "not readable") ||
			// A right click opens a menu; replayed as a press it would do what
			// the person only wanted to look at.
			e.Kind == "right-click" {
			line.Result = "unusable"
		}
		return line
	}
	line.Target = e.Element
	switch e.Key {
	case "Enter", "Space":
		line.Action = "press"
		if e.Element == "" {
			// A space in a text field, or a control without a name.
			line.Result = "unusable"
		}
	case "Tab", "Left", "Right", "Up", "Down":
		line.Action = "navigate"
	case "Escape":
		line.Action = "close"
	default:
		// A modifier on its own: recorded, but nothing a macro could replay.
		line.Action = "key"
		line.Result = "unusable"
	}
	return line
}

// controlCaption is the text of a control the way a reader hears it: "&OK"
// marks the access key, "&&" is a real ampersand.
func controlCaption(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(strings.ReplaceAll(text, "&&", "\x00"), "&", ""), "\x00", "&")
}
