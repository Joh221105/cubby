//go:build windows

package proc

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	// NtResumeProcess resumes every thread of a suspended process. It isn't
	// in x/sys/windows, and os.StartProcess doesn't expose the main thread.
	ntResumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

	user32          = windows.NewLazySystemDLL("user32.dll")
	postMessage     = user32.NewProc("PostMessageW")
	isWindowVisible = user32.NewProc("IsWindowVisible")
)

const wmClose = 0x0010

// sysGroup is a Job Object. Processes started by a process in a job join the
// same job, and closing the job's last handle kills them all, so even if
// Cubby itself crashes nothing is left running.
type sysGroup struct {
	job windows.Handle
}

// prepare starts the program suspended, so it can't start any children
// before attach has put it in the job, and without a console window, which
// Windows would otherwise open for a console program because Cubby has no
// console to share. Its children share its hidden console.
//
// CREATE_NO_WINDOW only affects consoles. A windowed app still shows its
// windows, so terminate can still close them; hiding the program's first
// window instead (SysProcAttr.HideWindow) would hide the app itself.
func prepare(attr *syscall.SysProcAttr) {
	attr.CreationFlags |= windows.CREATE_SUSPENDED | windows.CREATE_NO_WINDOW
}

func (s *sysGroup) attach(p *os.Process) (err error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("creating a job object: %w", err)
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, windows.CloseHandle(job))
		}
	}()

	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return fmt.Errorf("configuring the job object: %w", err)
	}

	process, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_SUSPEND_RESUME, false, uint32(p.Pid))
	if err != nil {
		return fmt.Errorf("opening process %d: %w", p.Pid, err)
	}
	defer windows.CloseHandle(process) //nolint:errcheck // only used inside attach

	if err := windows.AssignProcessToJobObject(job, process); err != nil {
		return fmt.Errorf("adding process %d to its job: %w", p.Pid, err)
	}
	if status, _, _ := ntResumeProcess.Call(uintptr(process)); status != 0 {
		return fmt.Errorf("resuming process %d: NTSTATUS %#x", p.Pid, status)
	}
	s.job = job
	return nil
}

// terminate asks the job's apps to quit by closing their visible windows,
// as clicking the close button would. Console programs such as web servers
// have no windows, so there's no polite way to ask them and the caller kills
// the job straight away.
func (s *sysGroup) terminate(int) error {
	pids, err := s.pids(0)
	if err != nil {
		return err
	}
	windowsToClose := visibleWindowsOf(pids)
	if len(windowsToClose) == 0 {
		return errNoGracefulStop
	}
	for _, hwnd := range windowsToClose {
		_, _, _ = postMessage.Call(uintptr(hwnd), wmClose, 0, 0) // a window that's already gone is fine
	}
	return nil
}

// kill terminates every process in the job.
func (s *sysGroup) kill(int) error {
	if s.job == 0 {
		return nil
	}
	return windows.TerminateJobObject(s.job, 1)
}

func (s *sysGroup) release() {
	if s.job != 0 {
		_ = windows.CloseHandle(s.job) // nothing useful to do if closing fails
		s.job = 0
	}
}

// empty reports whether no process is left in the job.
func (s *sysGroup) empty(int) bool {
	pids, err := s.pids(0)
	return err == nil && len(pids) == 0
}

// pids lists the processes in the job.
func (s *sysGroup) pids(int) ([]int, error) {
	if s.job == 0 {
		return nil, nil
	}
	// JOBOBJECT_BASIC_PROCESS_ID_LIST: how many processes there are and how
	// many are listed, as uint32s, and then the list.
	type counts struct{ assigned, listed uint32 }
	const word = unsafe.Sizeof(uintptr(0))
	const header = unsafe.Sizeof(counts{}) / word
	for room := uintptr(1024); ; room *= 2 {
		buf := make([]uintptr, header+room)
		err := windows.QueryInformationJobObject(s.job, windows.JobObjectBasicProcessIdList,
			uintptr(unsafe.Pointer(&buf[0])), uint32(uintptr(len(buf))*word), nil)
		if errors.Is(err, windows.ERROR_MORE_DATA) {
			continue
		}
		if err != nil {
			return nil, err
		}
		listed := (*counts)(unsafe.Pointer(&buf[0])).listed
		pids := make([]int, listed)
		for i, pid := range buf[header : header+uintptr(listed)] {
			pids[i] = int(pid)
		}
		return pids, nil
	}
}

// visibleWindowsOf finds the visible top-level windows belonging to pids.
// EnumWindows takes a callback, and Windows allows only so many callbacks per
// process, so one is shared under a lock.
func visibleWindowsOf(pids []int) []windows.HWND {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumTargets = make(map[uint32]bool, len(pids))
	for _, pid := range pids {
		enumTargets[uint32(pid)] = true
	}
	enumFound = nil
	_ = windows.EnumWindows(enumCallback, nil) // stops early only if the callback says so
	return enumFound
}

var (
	enumMu       sync.Mutex
	enumTargets  map[uint32]bool
	enumFound    []windows.HWND
	enumCallback = syscall.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var pid uint32
		if _, err := windows.GetWindowThreadProcessId(hwnd, &pid); err == nil && enumTargets[pid] {
			if visible, _, _ := isWindowVisible.Call(uintptr(hwnd)); visible != 0 {
				enumFound = append(enumFound, hwnd)
			}
		}
		return 1 // keep enumerating
	})
)

// StartTime is when the OS started the process with this PID. Together with
// the PID it identifies a process even after the PID is reused.
func StartTime(pid int) (time.Time, error) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return time.Time{}, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // query-only handle
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return time.Time{}, err
	}
	return time.Unix(0, created.Nanoseconds()), nil
}

// KillLeftover ends a program that an earlier Cubby started and then quit
// without stopping. Closing Cubby closes its Job Objects, which kills their
// processes, so this rarely finds anything; it checks the start time so a
// reused PID is never touched. It reports whether it killed anything.
func KillLeftover(pid int, started time.Time) (bool, error) {
	leaderStarted, err := StartTime(pid)
	if err != nil || !sameStart(leaderStarted, started) {
		return false, nil // gone, or the PID now belongs to another process
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // terminate-only handle
	return true, windows.TerminateProcess(h, 1)
}
