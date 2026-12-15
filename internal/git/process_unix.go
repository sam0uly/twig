//go:build aix || android || darwin || dragonfly || freebsd || illumos || ios || linux || netbsd || openbsd || solaris

package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"syscall"
)

type gitProcessTree struct{}

func newGitProcessTree(cmd *exec.Cmd) *gitProcessTree {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	return &gitProcessTree{}
}

func (t *gitProcessTree) start(context.Context, *exec.Cmd) error { return nil }

func (t *gitProcessTree) kill(cmd *exec.Cmd) error {
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return os.ErrProcessDone
	}
	return err
}

func (t *gitProcessTree) close() {}
