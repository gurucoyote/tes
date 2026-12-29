//go:build windows

package main

// --desktop NAME: run a command on a desktop of its own that is never shown.
//
// Windows keeps windows, focus and foreground per desktop. A process started
// with STARTUPINFO.lpDesktop lives on the named one with everything it opens,
// so a gui window built there cannot appear on the user's screen, take the
// focus or be announced by a screen reader, and a second tes started with the
// same name still reads and presses it. SwitchDesktop is never called.
//
// The desktop has to be chosen at process start, not with SetThreadDesktop:
// UI Automation and the observer use threads of their own, and those follow
// the process. So tes starts itself once more there and waits.

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"

	"github.com/spf13/cobra"
)

var (
	kernel32Desktop              = syscall.NewLazyDLL("kernel32.dll")
	user32Desktop                = syscall.NewLazyDLL("user32.dll")
	procCreateDesktopW           = user32Desktop.NewProc("CreateDesktopW")
	procGetThreadDesktop         = user32Desktop.NewProc("GetThreadDesktop")
	procGetUserObjectInformation = user32Desktop.NewProc("GetUserObjectInformationW")
	procCreateJobObjectW         = kernel32Desktop.NewProc("CreateJobObjectW")
	procSetInformationJobObject  = kernel32Desktop.NewProc("SetInformationJobObject")
	procAssignProcessToJobObject = kernel32Desktop.NewProc("AssignProcessToJobObject")
	procResumeThread             = kernel32Desktop.NewProc("ResumeThread")
	procGetCurrentThreadID       = kernel32Desktop.NewProc("GetCurrentThreadId")
)

// desktopChildEnv marks the second start, so a desktop that did not take
// effect is an error and not an endless chain of processes.
const desktopChildEnv = "TES_DESKTOP_CHILD"

// addDesktopFlag gives every command --desktop. It has to run before UI
// Automation is prepared, hence in front of the existing PersistentPreRunE.
func addDesktopFlag(root *cobra.Command) {
	var name string
	root.PersistentFlags().StringVar(&name, "desktop", "", "run on the separate desktop NAME that is never shown; windows of the desktop you see are out of reach there")
	next := root.PersistentPreRunE
	root.PersistentPreRunE = func(c *cobra.Command, args []string) error {
		if !c.Flags().Changed("desktop") {
			return next(c, args)
		}
		if name == "" || strings.Contains(name, `\`) {
			return fmt.Errorf("--desktop needs a plain name, got %q", name)
		}
		if strings.EqualFold(currentDesktop(), name) {
			return next(c, args)
		}
		if os.Getenv(desktopChildEnv) != "" {
			return fmt.Errorf("--desktop: Windows did not start tes on %q", name)
		}
		code, err := runOnDesktop(name)
		if err != nil {
			return fmt.Errorf("--desktop %q: %w", name, err)
		}
		os.Exit(code)
		return nil
	}
}

// currentDesktop is the name of the desktop this process was started on.
func currentDesktop() string {
	tid, _, _ := procGetCurrentThreadID.Call()
	desk, _, _ := procGetThreadDesktop.Call(tid)
	var name [256]uint16
	var need uint32
	const uoiName = 2
	if ok, _, _ := procGetUserObjectInformation.Call(desk, uoiName, uintptr(unsafe.Pointer(&name)), unsafe.Sizeof(name), uintptr(unsafe.Pointer(&need))); ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(name[:])
}

// jobLimits is JOBOBJECT_EXTENDED_LIMIT_INFORMATION as the 32-bit API lays it
// out: the counters start at a multiple of 8, which Go does not do on 386.
type jobLimits struct {
	perProcessTime, perJobTime int64
	flags                      uint32
	minWorkingSet, maxWorking  uintptr
	activeProcesses            uint32
	affinity                   uintptr
	priority, scheduling       uint32
	_                          uint32
	ioCounters                 [6]uint64
	memory                     [4]uintptr
}

// runOnDesktop starts this very command line on the named desktop, waits, and
// returns its exit code. The desktop exists as long as a process uses it.
func runOnDesktop(name string) (int, error) {
	wide, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	const genericAll = 0x10000000
	if desk, _, err := procCreateDesktopW.Call(uintptr(unsafe.Pointer(wide)), 0, 0, 0, genericAll, 0); desk == 0 {
		return 0, fmt.Errorf("CreateDesktop: %w", err)
	}

	// Nobody can see or close a window that is left over there, so the child
	// ends with this process, however this process ends.
	job, _, err := procCreateJobObjectW.Call(0, 0)
	if job == 0 {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	const killOnJobClose, extendedLimits = 0x2000, 9
	limits := jobLimits{flags: killOnJobClose}
	if ok, _, err := procSetInformationJobObject.Call(job, extendedLimits, uintptr(unsafe.Pointer(&limits)), unsafe.Sizeof(limits)); ok == 0 {
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}

	self, err := os.Executable()
	if err != nil {
		return 0, err
	}
	app, err := syscall.UTF16PtrFromString(self)
	if err != nil {
		return 0, err
	}
	si := syscall.StartupInfo{Desktop: wide, Flags: syscall.STARTF_USESTDHANDLES}
	si.Cb = uint32(unsafe.Sizeof(si))
	for i, id := range []int{syscall.STD_INPUT_HANDLE, syscall.STD_OUTPUT_HANDLE, syscall.STD_ERROR_HANDLE} {
		h, _ := syscall.GetStdHandle(id)
		syscall.SetHandleInformation(h, syscall.HANDLE_FLAG_INHERIT, syscall.HANDLE_FLAG_INHERIT)
		*[]*syscall.Handle{&si.StdInput, &si.StdOutput, &si.StdErr}[i] = h
	}
	os.Setenv(desktopChildEnv, "1")
	var pi syscall.ProcessInformation
	const createSuspended = 0x4
	if err := syscall.CreateProcess(app, syscall.GetCommandLine(), nil, nil, true, createSuspended, nil, nil, &si, &pi); err != nil {
		return 0, fmt.Errorf("start: %w", err)
	}
	if ok, _, err := procAssignProcessToJobObject.Call(job, uintptr(pi.Process)); ok == 0 {
		syscall.TerminateProcess(pi.Process, 1)
		return 0, fmt.Errorf("AssignProcessToJobObject: %w", err)
	}
	procResumeThread.Call(uintptr(pi.Thread))
	if _, err := syscall.WaitForSingleObject(pi.Process, syscall.INFINITE); err != nil {
		return 0, fmt.Errorf("wait: %w", err)
	}
	var code uint32
	if err := syscall.GetExitCodeProcess(pi.Process, &code); err != nil {
		return 0, fmt.Errorf("exit code: %w", err)
	}
	return int(code), nil
}
