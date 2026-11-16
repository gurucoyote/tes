package main

// ffprobe: erster Juggler-Gruss an Firefox ueber die geerbten fds 3 und 4.
// Firefox rahmt wie Chromium: 4 Byte Laenge little endian, dann UTF-8-JSON.

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func ff(cmdline string) {
	logPathFix()
	wW, rR := spawnWithPipes(cmdline)
	if wW == 0 {
		logf("start fehlgeschlagen")
		return
	}
	time.Sleep(4 * time.Second)

	// Juggler-Ablauf: erst Browser.enable, dann Browser.getInfo, dann zu.
	exchange := func(wW, rR windows.Handle, id int, method string, params map[string]any) string {
		msg := map[string]any{"id": id, "method": method, "params": params}
		data, _ := json.Marshal(msg)
		var frame []byte
		if os.Getenv("PROBE_FRAME") == "len" {
			frame = make([]byte, 4+len(data))
			binary.LittleEndian.PutUint32(frame, uint32(len(data)))
			copy(frame[4:], data)
		} else {
			frame = append(data, 0)
		}
		var wrote uint32
		if err := windows.WriteFile(wW, frame, &wrote, nil); err != nil {
			return "schreiben: " + err.Error()
		}
		done := make(chan string, 1)
		go func() {
			buf := make([]byte, 65536)
			var got uint32
			if err := windows.ReadFile(rR, buf, &got, nil); err != nil || got == 0 {
				done <- ""
				return
			}
			done <- string(buf[:got])
		}()
		select {
		case b := <-done:
			return b
		case <-time.After(12 * time.Second):
			return "(keine Antwort)"
		}
	}

	logf("enable: %q", exchange(wW, rR, 1, "Browser.enable", map[string]any{
		"attachToDefaultContext": false,
		"userPrefs":              []any{},
	}))
	logf("info:   %q", exchange(wW, rR, 2, "Browser.getInfo", map[string]any{}))
	logf("close:  %q", exchange(wW, rR, -9999, "Browser.close", map[string]any{}))
}

func logPathFix() {}
