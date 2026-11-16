// Probe fuer Tor 3: Startet ein Kind mit CRT-Dateideskriptoren 3 und 4
// (STARTUPINFO.lpReserved2), wie es Node/libuv auf Windows tut.
package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	fopen = 0x01
	fpipe = 0x08
)

// StartupInfo bildet STARTUPINFOW ab. golang.org/x/sys/windows kennt die
// Felder cbReserved2 und lpReserved2 nicht, deshalb hier ausgeschrieben.
// Reihenfolge und Groessen muessen exakt der Win32-Struktur entsprechen.
type StartupInfo struct {
	Cb            uint32
	Reserved      *uint16
	Desktop       *uint16
	Title         *uint16
	X             uint32
	Y             uint32
	XSize         uint32
	YSize         uint32
	XCountChars   uint32
	YCountChars   uint32
	FillAttribute uint32
	Flags         uint32
	ShowWindow    uint16
	CbReserved2   uint16
	Reserved2     *byte
	StdInput      windows.Handle
	StdOutput     windows.Handle
	StdErr        windows.Handle
}

var (
	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procCreateProcess = kernel32.NewProc("CreateProcessW")
	procGetStartup    = kernel32.NewProc("GetStartupInfoW")
)

func createProcess(appName, cmdLine *uint16, inherit bool, flags uint32,
	env *uint16, dir *uint16, si *StartupInfo, pi *windows.ProcessInformation) error {
	var inheritArg uintptr
	if inherit {
		inheritArg = 1
	}
	r, _, err := procCreateProcess.Call(
		uintptr(unsafe.Pointer(appName)),
		uintptr(unsafe.Pointer(cmdLine)),
		0, 0,
		inheritArg,
		uintptr(flags),
		uintptr(unsafe.Pointer(env)),
		uintptr(unsafe.Pointer(dir)),
		uintptr(unsafe.Pointer(si)),
		uintptr(unsafe.Pointer(pi)),
	)
	if r == 0 {
		return err
	}
	return nil
}

func getStartupInfo(si *StartupInfo) {
	procGetStartup.Call(uintptr(unsafe.Pointer(si)))
}

// logf schreibt in die Datei aus PROBE_LOG, damit Eltern- und Kindausgaben
// getrennt von den umgeleiteten Standardkanaelen sichtbar bleiben.
func logf(format string, args ...any) {
	path := logPath()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
	f.Sync()
}

// logPath legt das Log neben die exe, damit kein Umgebungsweg noetig ist.
func logPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "probe.log"
	}
	dir := filepath.Dir(exe)
	return filepath.Join(dir, "probe.log")
}

func handleSize() int { return int(unsafe.Sizeof(uintptr(0))) }

// crtBuffer baut den Block, den die C-Laufzeit des Kindes als fd-Tabelle liest:
// 4 Byte Anzahl, je ein Byte Flags, dann je ein HANDLE.
func crtBuffer(handles []windows.Handle) []byte {
	n := len(handles)
	size := 4 + n + handleSize()*n
	b := make([]byte, size)
	binary.LittleEndian.PutUint32(b[0:], uint32(n))
	for i := range handles {
		// 0 bis 2 sind die Standardkanaele (NUL, also ein Geraet), ab 3 die Pipes.
		if i < 3 {
			b[4+i] = fopen | 0x40 // FDEV
		} else {
			b[4+i] = fopen | fpipe
		}
	}
	for i, h := range handles {
		off := 4 + n + handleSize()*i
		*(*uintptr)(unsafe.Pointer(&b[off])) = uintptr(h)
	}
	return b
}

// devLog oeffnet die Logdatei als erbbares Handle, damit Ausgaben und Paniken
// des Kindes nicht im NUL verschwinden.
func devLog() windows.Handle {
	path := logPath()
	name, _ := windows.UTF16PtrFromString(path)
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	h, err := windows.CreateFile(name, windows.FILE_APPEND_DATA|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, sa, windows.OPEN_ALWAYS, 0, 0)
	if err != nil {
		return devNull()
	}
	return h
}

func devNull() windows.Handle {
	name, _ := windows.UTF16PtrFromString("NUL")
	sa := &windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), InheritHandle: 1}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, sa, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		panic(err)
	}
	return h
}

func readN(h windows.Handle, n int) []byte {
	buf := make([]byte, n)
	done := 0
	for done < n {
		var got uint32
		err := windows.ReadFile(h, buf[done:], &got, nil)
		if err != nil && err != windows.ERROR_BROKEN_PIPE {
			fmt.Println("lesen fehlgeschlagen:", err)
			return buf[:done]
		}
		if got == 0 {
			break
		}
		done += int(got)
	}
	return buf[:done]
}

func writeAll(h windows.Handle, data []byte) error {
	done := 0
	for done < len(data) {
		var wrote uint32
		if err := windows.WriteFile(h, data[done:], &wrote, nil); err != nil {
			return err
		}
		done += int(wrote)
	}
	return nil
}

// child liest seine eigenen Startinformationen aus und redet ueber fd 3 und 4.
func child() {
	si := &StartupInfo{}
	si.Cb = uint32(unsafe.Sizeof(*si))
	getStartupInfo(si)
	n := int(si.CbReserved2)
	logf("kind: cbReserved2=%d", n)
	if n == 0 || si.Reserved2 == nil {
		logf("kind: kein lpReserved2 angekommen")
		os.Exit(2)
	}
	raw := unsafe.Slice(si.Reserved2, n)
	count := int(binary.LittleEndian.Uint32(raw[0:]))
	logf("kind: count=%d", count)
	if count < 5 {
		logf("kind: zu wenige fds")
		os.Exit(3)
	}
	get := func(idx int) windows.Handle {
		off := 4 + count + handleSize()*idx
		return windows.Handle(*(*uintptr)(unsafe.Pointer(&raw[off])))
	}
	fd3, fd4 := get(3), get(4)
	logf("kind: fd3=0x%x fd4=0x%x", fd3, fd4)

	head := readN(fd3, 4)
	if len(head) != 4 {
		logf("kind: Kopf unvollstaendig (%d Byte)", len(head))
		os.Exit(4)
	}
	ln := int(binary.LittleEndian.Uint32(head))
	body := readN(fd3, ln)
	logf("kind: empfangen %q", string(body))

	reply := []byte(`{"id":1,"result":{"kind":"antwort"}}`)
	head = make([]byte, 4)
	binary.LittleEndian.PutUint32(head, uint32(len(reply)))
	if err := writeAll(fd4, append(head, reply...)); err != nil {
		logf("kind: schreiben fehlgeschlagen: %v", err)
		os.Exit(5)
	}
	logf("kind: geantwortet")
}

func parent() {
	sec := &windows.SecurityAttributes{
		Length:        uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		InheritHandle: 1,
	}
	// fd3: wir schreiben, das Kind liest. fd4: das Kind schreibt, wir lesen.
	var wR, wW, rR, rW windows.Handle
	if err := windows.CreatePipe(&wR, &wW, sec, 0); err != nil {
		panic(err)
	}
	if err := windows.CreatePipe(&rR, &rW, sec, 0); err != nil {
		panic(err)
	}
	nul := devNull()
	// fd 0 bis 2 mussen mit im Block stehen, sonst kennt die C-Laufzeit
	// des Kindes die fds 3 und 4 nicht.
	buf := crtBuffer([]windows.Handle{nul, nul, nul, wR, rW})

	exe, _ := os.Executable()
	cmd, _ := windows.UTF16PtrFromString(`"` + exe + `" child`)
	out := devLog()
	logf("eltern: handles gebaut, starte das Kind")
	si := &StartupInfo{
		Cb:          uint32(unsafe.Sizeof(StartupInfo{})),
		Flags:       windows.STARTF_USESTDHANDLES,
		StdInput:    nul,
		StdOutput:   out,
		StdErr:      out,
		CbReserved2: uint16(len(buf)),
		Reserved2:   &buf[0],
	}
	pi := &windows.ProcessInformation{}
	if err := createProcess(nil, cmd, true, 0, nil, nil, si, pi); err != nil {
		logf("CreateProcess: %v", err)
		os.Exit(1)
	}
	windows.CloseHandle(pi.Thread)

	msg := []byte(`{"id":1,"method":"Probe.hallo","params":{}}`)
	head := make([]byte, 4)
	binary.LittleEndian.PutUint32(head, uint32(len(msg)))
	if err := writeAll(wW, append(head, msg...)); err != nil {
		logf("schreiben an das Kind fehlgeschlagen: %v", err)
	}

	got := readN(rR, 4)
	if len(got) < 4 {
		logf("keine Antwort, %d Byte", len(got))
		os.Exit(1)
	}
	ln := binary.LittleEndian.Uint32(got)
	body := readN(rR, int(ln))
	logf("eltern: Antwort %q", string(body))
	windows.WaitForSingleObject(pi.Process, 5000)
	logf("ELTERN_OK")
}

// spawnWithPipes startet die Engine mit den CRT-fds 3 und 4 und gibt die
// Elternseiten zurueck: Schreiben Richtung Kind und Lesen vom Kind.
func spawnWithPipes(cmdline string) (windows.Handle, windows.Handle) {
	sec := &windows.SecurityAttributes{
		Length:        uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		InheritHandle: 1,
	}
	var wR, wW, rR, rW windows.Handle
	if err := windows.CreatePipe(&wR, &wW, sec, 0); err != nil {
		logf("CreatePipe: %v", err)
		return 0, 0
	}
	if err := windows.CreatePipe(&rR, &rW, sec, 0); err != nil {
		logf("CreatePipe: %v", err)
		return 0, 0
	}
	nul := devNull()
	buf := crtBuffer([]windows.Handle{nul, nul, nul, wR, rW})
	out := devLog()
	cmd, _ := windows.UTF16PtrFromString(cmdline)
	si := &StartupInfo{
		Cb:          uint32(unsafe.Sizeof(StartupInfo{})),
		Flags:       windows.STARTF_USESTDHANDLES,
		StdInput:    nul,
		StdOutput:   out,
		StdErr:      out,
		CbReserved2: uint16(len(buf)),
		Reserved2:   &buf[0],
	}
	pi := &windows.ProcessInformation{}
	if err := createProcess(nil, cmd, true, 0, nil, nil, si, pi); err != nil {
		logf("CreateProcess: %v", err)
		return 0, 0
	}
	windows.CloseHandle(pi.Thread)
	logf("eltern: gestartet, pid %d", pi.ProcessId)
	return wW, rR
}

// run startet eine echte Engine mit den CRT-fds 3 und 4, schickt einen Befehl
// und protokolliert, was zurueckkommt.
func run(cmdline string) {
	sec := &windows.SecurityAttributes{
		Length:        uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		InheritHandle: 1,
	}
	var wR, wW, rR, rW windows.Handle
	if err := windows.CreatePipe(&wR, &wW, sec, 0); err != nil {
		logf("CreatePipe: %v", err)
		return
	}
	if err := windows.CreatePipe(&rR, &rW, sec, 0); err != nil {
		logf("CreatePipe: %v", err)
		return
	}
	nul := devNull()
	buf := crtBuffer([]windows.Handle{nul, nul, nul, wR, rW})
	out := devLog()

	cmd, _ := windows.UTF16PtrFromString(cmdline)
	si := &StartupInfo{
		Cb:          uint32(unsafe.Sizeof(StartupInfo{})),
		Flags:       windows.STARTF_USESTDHANDLES,
		StdInput:    nul,
		StdOutput:   out,
		StdErr:      out,
		CbReserved2: uint16(len(buf)),
		Reserved2:   &buf[0],
	}
	pi := &windows.ProcessInformation{}
	if err := createProcess(nil, cmd, true, 0, nil, nil, si, pi); err != nil {
		logf("CreateProcess: %v", err)
		return
	}
	windows.CloseHandle(pi.Thread)
	logf("eltern: gestartet, pid %d", pi.ProcessId)

	go func() {
		// Erst einmal roh lesen und protokollieren, ohne Annahme ueber den Rahmen.
		buf := make([]byte, 512)
		var got uint32
		if err := windows.ReadFile(rR, buf, &got, nil); err != nil {
			logf("lesen: %v", err)
			return
		}
		logf("ROH (%d Byte) als Text: %q", got, string(buf[:got]))
		logf("ROH als Hex: % x", buf[:got])
		for {
			var g2 uint32
			if err := windows.ReadFile(rR, buf, &g2, nil); err != nil || g2 == 0 {
				logf("lesen: Ende (%v)", err)
				return
			}
			logf("NACH (%d Byte): %q", g2, string(buf[:g2]))
		}
	}()

	// Der Browser meldet sich auf stderr; kurz warten, dann den ersten Befehl.
	time.Sleep(4 * time.Second)
	for _, method := range []string{"Playwright.enable", "Playwright.createContext", "Playwright.createPage"} {
		params := "{}"
		msg := []byte(`{"id":` + fmt.Sprint(len(method)) + `,"method":"` + method + `","params":` + params + `}`)
		msg = append(msg, 0)
		if err := writeAll(wW, msg); err != nil {
			logf("senden %s: %v", method, err)
		} else {
			logf("gesendet: %s", method)
		}
		time.Sleep(2 * time.Second)
	}
	time.Sleep(3 * time.Second)
	ev, _ := windows.WaitForSingleObject(pi.Process, 1)
	logf("lauf beendet, prozess noch da: %v", ev == uint32(windows.WAIT_TIMEOUT))
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "child":
			child()
			return
		case "run":
			run(os.Args[2])
			return
		case "ff":
			ff(os.Args[2])
			return
		case "web":
			web(os.Args[2], os.Args[3])
			return
		}
	}
	parent()
}
