package git

import (
	"context"
	"os/exec"
	"time"
)

const gitProcessWaitDelay = 500 * time.Millisecond

func runGitCommand(ctx context.Context, cmd *exec.Cmd) error {
	return runGitCommandWithTree(ctx, cmd, newGitProcessTree(cmd))
}

func runGitCommandWithTree(ctx context.Context, cmd *exec.Cmd, tree *gitProcessTree) error {
	cmd.Cancel = func() error { return tree.kill(cmd) }
	cmd.WaitDelay = gitProcessWaitDelay
	defer tree.close()
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := tree.start(ctx, cmd); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	return cmd.Wait()
}
