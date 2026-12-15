//go:build windows

package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func startupTestTree(cmd *exec.Cmd) (*gitProcessTree, *atomic.Int32) {
	tree := newGitProcessTree(cmd)
	var resumes atomic.Int32
	resume := tree.resumeThread
	tree.resumeThread = func(thread windows.Handle) (uint32, error) {
		resumes.Add(1)
		return resume(thread)
	}
	return tree, &resumes
}

func runStartupTestCommand(ctx context.Context, cmd *exec.Cmd, tree *gitProcessTree) <-chan error {
	result := make(chan error, 1)
	go func() { result <- runGitCommandWithTree(ctx, cmd, tree) }()
	return result
}

func waitStartupResult(t *testing.T, result <-chan error) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("startup command did not return")
		return nil
	}
}

func assertStartupHandlesClosed(t *testing.T, tree *gitProcessTree) {
	t.Helper()
	if tree.process != 0 || tree.thread != 0 || tree.job != 0 {
		t.Fatalf("handles remained open: process=%v thread=%v job=%v", tree.process, tree.thread, tree.job)
	}
}

func TestStartupGateAssignsJobBeforeImmediateDescendant(t *testing.T) {
	listener := installFakeGit(t)
	t.Setenv(fakeGitTreeEnvironment, "1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "status")
	cmd.Env = os.Environ()
	tree, resumes := startupTestTree(cmd)
	assigned := make(chan struct{})
	resume := make(chan struct{})
	tree.beforeResume = func() {
		if tree.job == 0 || tree.process == 0 || tree.thread == 0 {
			t.Error("primary thread reached resume without all startup handles")
		}
		close(assigned)
		<-resume
	}
	result := runStartupTestCommand(ctx, cmd, tree)
	select {
	case <-assigned:
		close(resume)
	case err := <-result:
		t.Fatalf("startup ended before job assignment gate: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("startup did not reach job assignment gate")
	}

	first := acceptFakeProcess(t, listener)
	second := acceptFakeProcess(t, listener)
	processes := map[string]fakeProcess{first.role: first, second.role: second}
	if processes["parent"].conn == nil || processes["descendant"].conn == nil {
		t.Fatalf("process roles = %q and %q", first.role, second.role)
	}
	cancel()
	if err := waitStartupResult(t, result); err == nil {
		t.Fatal("canceled startup returned no error")
	}
	if got := resumes.Load(); got != 1 {
		t.Fatalf("primary resumes = %d, want 1", got)
	}
	if !tree.jobTerminated {
		t.Fatal("cancellation did not terminate the assigned job")
	}
	assertStartupHandlesClosed(t, tree)
	waitFakeProcessDeath(t, processes["parent"])
	waitFakeProcessDeath(t, processes["descendant"])
}

func TestStartupGateEarlyCancelSkipsResume(t *testing.T) {
	installFakeGit(t)
	ctx, cancel := context.WithCancel(context.Background())
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "status")
	cmd.Env = os.Environ()
	tree, resumes := startupTestTree(cmd)
	tree.beforeResume = func() {
		if tree.job == 0 || tree.process == 0 || tree.thread == 0 {
			t.Error("early cancellation reached an incomplete job setup")
		}
		cancel()
	}
	result := runStartupTestCommand(ctx, cmd, tree)
	if err := waitStartupResult(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("startup error = %v, want context cancellation", err)
	}
	if got := resumes.Load(); got != 0 {
		t.Fatalf("primary resumes = %d after early cancellation, want 0", got)
	}
	if !tree.jobTerminated {
		t.Fatal("early cancellation did not terminate the assigned job")
	}
	assertStartupHandlesClosed(t, tree)
}

func TestStartupGateResumeFailureClosesHandles(t *testing.T) {
	installFakeGit(t)
	ctx := context.Background()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, executable, "status")
	cmd.Env = os.Environ()
	tree := newGitProcessTree(cmd)
	var resumes atomic.Int32
	resumeErr := errors.New("forced resume failure")
	tree.resumeThread = func(windows.Handle) (uint32, error) {
		resumes.Add(1)
		return 0, resumeErr
	}
	result := runStartupTestCommand(ctx, cmd, tree)
	if err := waitStartupResult(t, result); !errors.Is(err, resumeErr) {
		t.Fatalf("startup error = %v, want forced resume failure", err)
	}
	if got := resumes.Load(); got != 1 {
		t.Fatalf("primary resume attempts = %d, want 1", got)
	}
	if !tree.jobTerminated {
		t.Fatal("resume failure did not terminate the assigned job")
	}
	assertStartupHandlesClosed(t, tree)
}
