//go:build windows

package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

type gitProcessTree struct {
	mu            sync.Mutex
	job           windows.Handle
	process       windows.Handle
	thread        windows.Handle
	ready         chan struct{}
	setupDone     bool
	setupErr      error
	beforeResume  func()
	resumeThread  func(windows.Handle) (uint32, error)
	jobTerminated bool
}

func newGitProcessTree(cmd *exec.Cmd) *gitProcessTree {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_SUSPENDED
	return &gitProcessTree{
		ready:        make(chan struct{}),
		resumeThread: windows.ResumeThread,
	}
}

func (t *gitProcessTree) start(ctx context.Context, cmd *exec.Cmd) (err error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	defer func() {
		if err != nil {
			t.terminateSetupLocked()
		}
		t.setupErr = err
		t.setupDone = true
		close(t.ready)
	}()

	if err = ctx.Err(); err != nil {
		return err
	}
	if t.job, err = windows.CreateJobObject(nil, nil); err != nil {
		return err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err = windows.SetInformationJobObject(
		t.job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		return err
	}
	if t.process, err = windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE,
		false,
		uint32(cmd.Process.Pid),
	); err != nil {
		return err
	}
	if err = windows.AssignProcessToJobObject(t.job, t.process); err != nil {
		return err
	}
	if t.thread, err = openPrimaryThread(uint32(cmd.Process.Pid)); err != nil {
		return err
	}
	if t.beforeResume != nil {
		t.beforeResume()
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	_, err = t.resumeThread(t.thread)
	return err
}

func openPrimaryThread(pid uint32) (windows.Handle, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snapshot)
	entry := windows.ThreadEntry32{Size: uint32(unsafe.Sizeof(windows.ThreadEntry32{}))}
	if err := windows.Thread32First(snapshot, &entry); err != nil {
		return 0, err
	}
	for {
		if entry.OwnerProcessID == pid {
			return windows.OpenThread(windows.THREAD_SUSPEND_RESUME, false, entry.ThreadID)
		}
		entry.Size = uint32(unsafe.Sizeof(entry))
		if err := windows.Thread32Next(snapshot, &entry); err != nil {
			return 0, err
		}
	}
}

func (t *gitProcessTree) terminateSetupLocked() {
	if t.job != 0 {
		if err := windows.TerminateJobObject(t.job, 1); err == nil {
			t.jobTerminated = true
		}
	}
	if t.process != 0 {
		_ = windows.TerminateProcess(t.process, 1)
	}
}

func (t *gitProcessTree) kill(cmd *exec.Cmd) error {
	t.mu.Lock()
	if !t.setupDone {
		ready := t.ready
		t.mu.Unlock()
		<-ready
		t.mu.Lock()
	}
	defer t.mu.Unlock()
	if t.setupErr != nil {
		return os.ErrProcessDone
	}
	if t.job == 0 {
		return os.ErrProcessDone
	}
	err := windows.TerminateJobObject(t.job, 1)
	if err == nil {
		t.jobTerminated = true
		return nil
	}
	if errors.Is(err, windows.ERROR_INVALID_HANDLE) {
		return os.ErrProcessDone
	}
	_ = cmd.Process.Kill()
	return err
}

func (t *gitProcessTree) close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.setupDone {
		t.setupErr = os.ErrProcessDone
		t.setupDone = true
		close(t.ready)
	}
	if t.process != 0 {
		_ = windows.CloseHandle(t.process)
		t.process = 0
	}
	if t.thread != 0 {
		_ = windows.CloseHandle(t.thread)
		t.thread = 0
	}
	if t.job != 0 {
		_ = windows.CloseHandle(t.job)
		t.job = 0
	}
}
