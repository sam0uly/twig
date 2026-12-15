//go:build !windows && !aix && !android && !darwin && !dragonfly && !freebsd && !illumos && !ios && !linux && !netbsd && !openbsd && !solaris

package git

import (
	"context"
	"os/exec"
)

type gitProcessTree struct{}

func newGitProcessTree(*exec.Cmd) *gitProcessTree { return &gitProcessTree{} }

func (t *gitProcessTree) start(context.Context, *exec.Cmd) error { return nil }

func (t *gitProcessTree) kill(cmd *exec.Cmd) error { return cmd.Process.Kill() }

func (t *gitProcessTree) close() {}
