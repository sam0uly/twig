package git

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"samouly.fun/twig/internal/diff"
)

const (
	fakeGitProcessEnvironment    = "GIT_READ_LIFECYCLE_FAKE_PROCESS"
	fakeGitAddressEnvironment    = "GIT_READ_LIFECYCLE_READY_ADDRESS"
	fakeGitTreeEnvironment       = "GIT_READ_LIFECYCLE_PROCESS_TREE"
	fakeGitDescendantEnvironment = "GIT_READ_LIFECYCLE_DESCENDANT"
	fakeGitStatusEnvironment     = "GIT_READ_LIFECYCLE_STATUS_OUTPUT"
)

func TestMain(m *testing.M) {
	if os.Getenv(fakeGitProcessEnvironment) == "1" {
		os.Exit(runFakeGit())
	}
	os.Exit(m.Run())
}

func runFakeGit() int {
	args := os.Args[1:]
	if len(args) == 2 && args[0] == "rev-parse" {
		cwd, err := os.Getwd()
		if err != nil {
			return 2
		}
		switch args[1] {
		case "--show-toplevel":
			fmt.Println(cwd)
			return 0
		case "--absolute-git-dir":
			fmt.Println(filepath.Join(cwd, ".git"))
			return 0
		case "--git-common-dir":
			fmt.Println(".git")
			return 0
		}
	}
	if len(args) > 0 && args[0] == "status" {
		if os.Getenv(fakeGitTreeEnvironment) == "1" && os.Getenv(fakeGitDescendantEnvironment) != "1" {
			executable, err := os.Executable()
			if err != nil {
				return 2
			}
			child := exec.Command(executable, args...)
			child.Env = append(os.Environ(), fakeGitDescendantEnvironment+"=1")
			child.Stdout = os.Stdout
			child.Stderr = os.Stderr
			if err := child.Start(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 2
			}
			return blockFakeGit("parent")
		}
		role := "parent"
		if os.Getenv(fakeGitDescendantEnvironment) == "1" {
			role = "descendant"
		}
		return blockFakeGit(role)
	}
	fmt.Fprintf(os.Stderr, "unexpected fake arguments: %v\n", args)
	return 2
}

func blockFakeGit(role string) int {
	conn, err := net.Dial("tcp", os.Getenv(fakeGitAddressEnvironment))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	defer func() { _ = conn.Close() }()
	if _, err := fmt.Fprintf(conn, "%s %d\n", role, os.Getpid()); err != nil {
		return 2
	}
	var b [1]byte
	_, _ = conn.Read(b[:])
	if encoded := os.Getenv(fakeGitStatusEnvironment); encoded != "" {
		out, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return 2
		}
		if _, err := os.Stdout.Write(out); err != nil {
			return 2
		}
	}
	return 0
}

type fakeProcess struct {
	conn net.Conn
	role string
	pid  int
}

func installFakeGit(t *testing.T) *net.TCPListener {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	fakeDir := t.TempDir()
	name := "git"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	fakeGit := filepath.Join(fakeDir, name)
	if err := os.Symlink(executable, fakeGit); err != nil {
		data, readErr := os.ReadFile(executable)
		if readErr != nil {
			t.Fatal(readErr)
		}
		if writeErr := os.WriteFile(fakeGit, data, 0o755); writeErr != nil {
			t.Fatal(writeErr)
		}
	}
	t.Setenv("PATH", fakeDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(fakeGitProcessEnvironment, "1")

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	tcp := listener.(*net.TCPListener)
	if err := tcp.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		_ = listener.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	t.Setenv(fakeGitAddressEnvironment, listener.Addr().String())
	return tcp
}

func acceptFakeProcess(t *testing.T, listener *net.TCPListener) fakeProcess {
	t.Helper()
	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept child readiness: %v", err)
	}
	if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	var p fakeProcess
	p.conn = conn
	if _, err := fmt.Fscan(conn, &p.role, &p.pid); err != nil {
		_ = conn.Close()
		t.Fatalf("read child identity: %v", err)
	}
	t.Cleanup(func() {
		_ = conn.Close()
		if process, err := os.FindProcess(p.pid); err == nil {
			_ = process.Kill()
		}
	})
	return p
}

func waitFakeProcessDeath(t *testing.T, p fakeProcess) {
	t.Helper()
	if err := p.conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	n, err := p.conn.Read(b[:])
	if n != 0 || err == nil {
		t.Fatalf("%s is still alive after the read returned", p.role)
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		t.Fatalf("%s is still alive after the read returned", p.role)
	}
	if !errors.Is(err, io.EOF) {
		return
	}
}

func TestWorkingTreeCancellationKillsGitChild(t *testing.T) {
	listener := installFakeGit(t)
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := WorkingTreeContext(ctx)
		result <- err
	}()
	child := acceptFakeProcess(t, listener)
	if child.role != "parent" {
		t.Fatalf("role = %q, want parent", child.role)
	}

	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("read error = %v, want context cancellation", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("read did not return after cancellation")
	}
	waitFakeProcessDeath(t, child)
}

func TestWorkingTreeCancellationKillsProcessTree(t *testing.T) {
	listener := installFakeGit(t)
	t.Setenv(fakeGitTreeEnvironment, "1")
	t.Chdir(t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := WorkingTreeContext(ctx)
		result <- err
	}()
	first := acceptFakeProcess(t, listener)
	second := acceptFakeProcess(t, listener)
	processes := map[string]fakeProcess{first.role: first, second.role: second}
	if processes["parent"].conn == nil || processes["descendant"].conn == nil {
		t.Fatalf("process roles = %q and %q", first.role, second.role)
	}

	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("read error = %v, want context cancellation", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("read exceeded the bounded cancellation window")
	}
	waitFakeProcessDeath(t, processes["parent"])
	waitFakeProcessDeath(t, processes["descendant"])
}

func TestInvalidateCannotResurrectBlockedSnapshot(t *testing.T) {
	h := newRepoHarness(t)
	h.write("a.txt", "committed\n")
	h.commitAll("initial")
	h.write("a.txt", "old\n")
	oldStatus := h.gitOutput("status", "--porcelain=v2", "-z", "--untracked-files=all", "--find-renames")
	h.write("a.txt", "fresh\n")
	rc, err := open()
	if err != nil {
		t.Fatal(err)
	}
	listener := installFakeGit(t)
	t.Setenv(fakeGitStatusEnvironment, base64.StdEncoding.EncodeToString([]byte(oldStatus)))

	readDone := make(chan error, 1)
	go func() {
		_, err := WorkingTree()
		readDone <- err
	}()
	child := acceptFakeProcess(t, listener)
	invalidateStarted := make(chan struct{})
	invalidateDone := make(chan struct{})
	go func() {
		close(invalidateStarted)
		invalidate()
		close(invalidateDone)
	}()
	<-invalidateStarted
	_ = child.conn.Close()

	select {
	case err := <-readDone:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("blocked status did not finish")
	}
	select {
	case <-invalidateDone:
	case <-time.After(5 * time.Second):
		t.Fatal("invalidate did not finish")
	}
	if snap := rc.snapshot.Load(); snap != nil {
		t.Fatalf("old snapshot was cached after invalidation: %+v", snap)
	}
	if rc.snapStamp != "" {
		t.Fatalf("snapshot stamp survived invalidation: %q", rc.snapStamp)
	}
}

func TestReadErrorsPreserveContext(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, expire := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer expire()

	for _, tt := range []struct {
		ctx  context.Context
		want error
	}{
		{ctx: canceled, want: context.Canceled},
		{ctx: expired, want: context.DeadlineExceeded},
	} {
		if _, err := WorkingTreeContext(tt.ctx); !errors.Is(err, tt.want) {
			t.Errorf("working tree error = %v, want %v", err, tt.want)
		}
		if _, err := LogContext(tt.ctx, 1); !errors.Is(err, tt.want) {
			t.Errorf("log error = %v, want %v", err, tt.want)
		}
	}
}

func TestDiffTargetsWrapperMatchesContext(t *testing.T) {
	newTestRepo(t)
	targets := []DiffTarget{
		{Path: "a.txt"},
		{Path: "b.txt", Staged: true},
	}
	opts := Options{Context: 3}
	legacy, err := DiffTargets(targets, opts)
	if err != nil {
		t.Fatal(err)
	}
	contextual, err := DiffTargetsContext(context.Background(), targets, opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(legacy) != len(targets) || len(contextual) != len(targets) {
		t.Fatalf("result lengths = %d and %d, want %d", len(legacy), len(contextual), len(targets))
	}
	for i := range targets {
		if legacy[i].Path() != contextual[i].Path() ||
			legacy[i].Additions != contextual[i].Additions ||
			legacy[i].Deletions != contextual[i].Deletions {
			t.Errorf("result %d differs: %+v versus %+v", i, legacy[i], contextual[i])
		}
	}
}

func TestBuildJobsDoesNotStartCanceledWork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	rc := &repoContext{diffs: newDiffCache(diffCacheBytes)}
	jobs := []diffJob{
		{path: "first", oldText: "old\n", newText: "new\n"},
		{path: "second", oldText: "old\n", newText: "new\n"},
	}
	files, err := rc.buildJobs(ctx, jobs)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("build error = %v, want context cancellation", err)
	}
	if files != nil {
		t.Fatalf("canceled build returned %d files", len(files))
	}
	if len(rc.diffs.m) != 0 {
		t.Fatal("canceled build generated a diff")
	}
}

func TestBuildJobsJoinsCanceledActiveBuild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	canceling := make(chan struct{})
	release := make(chan struct{})
	rc := &repoContext{diffs: newDiffCache(diffCacheBytes)}
	rc.buildDiff = func(ctx context.Context, _ diffJob) (*diff.File, error) {
		close(started)
		<-ctx.Done()
		close(canceling)
		<-release
		return nil, ctx.Err()
	}
	type result struct {
		err      error
		filesNil bool
	}
	finished := make(chan result, 1)
	go func() {
		files, err := rc.buildJobs(ctx, []diffJob{{path: "file", oldText: "old\n", newText: "new\n"}})
		finished <- result{err: err, filesNil: files == nil}
	}()
	<-started
	cancel()
	<-canceling
	select {
	case got := <-finished:
		t.Fatalf("build returned before its active job finished: %+v", got)
	default:
	}
	close(release)
	select {
	case got := <-finished:
		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf("build error = %v, want context cancellation", got.err)
		}
		if !got.filesNil {
			t.Fatal("canceled build returned files")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("build did not return after its active job finished")
	}
	if len(rc.diffs.m) != 0 {
		t.Fatal("canceled build cached a partial diff")
	}
}
