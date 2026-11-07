//go:build windows

package proc

import (
	"errors"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// NtResumeProcess resumes every thread of a suspended process. It isn't in
// x/sys/windows, and os.StartProcess doesn't expose the main thread's handle.
var ntResumeProcess = windows.NewLazySystemDLL("ntdll.dll").NewProc("NtResumeProcess")

// sysGroup is a Job Object. Processes started by a process in a job join the
// same job, and closing the job's last handle kills them all, so even if
// Cubby itself crashes nothing is left running.
type sysGroup struct {
	job windows.Handle
}

// prepare starts the program suspended, so it can't start any children
// before attach has put it in the job.
func prepare(attr *syscall.SysProcAttr) {
	attr.CreationFlags |= windows.CREATE_SUSPENDED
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
