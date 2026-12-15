package git

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"samouly.fun/twig/internal/diff"
)

// repoContext is the shared repository session: the work tree root, the
// resolved git directory, and the caches every operation reads through.
// Repository state is read by driving the git binary through its
// machine-readable porcelain, so ignore rules, rename detection and the
// index race checks behave exactly like git itself.
type repoContext struct {
	muOnce sync.Once
	mu     chan struct{}

	cwd    string
	root   string
	gitDir string
	// common is the git directory shared by every worktree, so a linked
	// worktree can still watch the refs and logs the main repository uses.
	common string

	// snapshot is read without taking mu, so a repaint that re-materialises a
	// block never waits for a status run that is already in flight.
	snapshot atomic.Pointer[snapshot]
	// snapStamp records the mtimes of the index and HEAD at the moment the
	// snapshot was taken: a change to either means the repository was used
	// outside twig and the snapshot is stale.
	snapStamp string

	blobs     *blobCache
	work      *workCache
	diffs     *diffCache
	gitRead   func(context.Context, ...string) (string, error)
	buildDiff func(context.Context, diffJob) (*diff.File, error)

	// attrsMu guards attrs, which caches what git would do to a path's bytes
	// between the worktree and the index, plus its eviction order and config.
	attrsMu   sync.Mutex
	attrs     map[string]attributes
	attrOrder []string
	attrEpoch uint64

	// autocrlf is core.autocrlf, resolved once, and autocrlfSet says whether it
	// has been. It decides whether a file with no attributes still converts.
	autocrlf    string
	autocrlfSet bool
}

// One session per process: resolving the work tree root and git directory is
// a subprocess, so everything shares the same handles and caches.
var (
	globalMu sync.Mutex
	global   *repoContext
)

// open returns the shared repository session, opening it on first use. The
// session is bound to the working directory it was opened from, so a process
// that moves between repositories (tests do) gets a fresh one.
func open() (*repoContext, error) {
	return openContext(context.Background())
}

func openContext(ctx context.Context) (*repoContext, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cwd, _ := os.Getwd()
	// git answers with physical paths, while the process cwd can be a logical
	// one reached through a symlink (macOS /var -> /private/var, or any
	// symlinked checkout). Resolving it here keeps every path this session
	// produces in one spelling, so a watch set cannot hold the same directory
	// twice under two names.
	if resolved, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = resolved
	}

	globalMu.Lock()
	cached := global
	globalMu.Unlock()
	if cached != nil && cached.cwd == cwd {
		return cached, nil
	}

	root, err := runGitContext(ctx, cwd, "rev-parse", "--show-toplevel")
	if err != nil {
		if isContextError(err) {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %v", ErrNotARepository, err)
	}
	gitDir, err := runGitContext(ctx, cwd, "rev-parse", "--absolute-git-dir")
	if err != nil {
		if isContextError(err) {
			return nil, err
		}
		gitDir = ""
	}
	common, err := runGitContext(ctx, cwd, "rev-parse", "--git-common-dir")
	if err != nil {
		if isContextError(err) {
			return nil, err
		}
		common = ""
	}

	rc := &repoContext{
		cwd:    cwd,
		root:   strings.TrimSpace(root),
		gitDir: strings.TrimSpace(gitDir),
		common: absDir(cwd, strings.TrimSpace(common)),
		blobs:  newBlobCache(256 << 20),
		work:   newWorkCache(64 << 20),
		diffs:  newDiffCache(diffCacheBytes),
	}

	globalMu.Lock()
	defer globalMu.Unlock()
	if global != nil && global.cwd == cwd {
		return global, nil
	}
	global = rc
	return rc, nil
}

// invalidate drops cached state after staging, unstaging or committing: the
// repository changed underneath us.
func invalidate() {
	globalMu.Lock()
	defer globalMu.Unlock()
	if global != nil {
		global.invalidate()
	}
}

func (rc *repoContext) lockSnapshot(ctx context.Context) error {
	rc.muOnce.Do(func() { rc.mu = make(chan struct{}, 1) })
	select {
	case rc.mu <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (rc *repoContext) unlockSnapshot() {
	<-rc.mu
}

func (rc *repoContext) invalidate() {
	_ = rc.lockSnapshot(context.Background())
	defer rc.unlockSnapshot()
	rc.snapshot.Store(nil)
	rc.snapStamp = ""
	rc.work.reset()
	rc.attrsMu.Lock()
	rc.attrEpoch++
	rc.attrs = nil
	rc.attrOrder = nil
	rc.autocrlf = ""
	rc.autocrlfSet = false
	rc.attrsMu.Unlock()
}

// git runs a git subcommand in the session's directory and returns its
// standard output.
func (rc *repoContext) git(args ...string) (string, error) {
	return rc.gitContext(context.Background(), args...)
}

func (rc *repoContext) gitContext(ctx context.Context, args ...string) (string, error) {
	if rc.gitRead != nil {
		return rc.gitRead(ctx, args...)
	}
	return runGitContext(ctx, rc.cwd, args...)
}

func runGitContext(ctx context.Context, dir string, args ...string) (string, error) {
	out, _, err := runGitIOContext(ctx, dir, nil, false, args...)
	return out, err
}

// runGitWrite runs a command that changes the repository. It says so to git,
// which is what makes git take the real index lock rather than skip the
// optional one, and it hands back standard error even on success: git's
// warnings about what it just wrote are worth reading.
func runGitWrite(dir string, stdin []byte, args ...string) (stdout, stderr string, err error) {
	return runGitIO(dir, stdin, true, args...)
}

// runGitIO is the single place a git child is built. Stdin is only wired when
// a caller has bytes to send, so a command that reads the terminal is never
// handed an empty pipe by accident.
func runGitIO(dir string, stdin []byte, write bool, args ...string) (stdout, stderr string, err error) {
	return runGitIOContext(context.Background(), dir, stdin, write, args...)
}

func runGitIOContext(ctx context.Context, dir string, stdin []byte, write bool, args ...string) (stdout, stderr string, err error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	cmd.Env = gitEnv(write)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	if err := runGitCommand(ctx, cmd); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return "", errBuf.String(), fmt.Errorf("git %s: %w", strings.Join(args, " "), ctxErr)
		}
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" {
			msg = err.Error()
		}
		if isUnknownRef(msg) {
			return "", errBuf.String(), fmt.Errorf("%w: %s", ErrUnknownRef, msg)
		}
		return "", errBuf.String(), fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return outBuf.String(), errBuf.String(), nil
}

func isContextError(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// isUnknownRef recognises git's message for a revision that names nothing, so
// the caller can say "no such ref" instead of quoting a command line.
func isUnknownRef(stderr string) bool {
	return strings.Contains(stderr, "unknown revision") ||
		strings.Contains(stderr, "ambiguous argument") ||
		strings.Contains(stderr, "bad revision")
}

// gitEnv is the environment every git child inherits. A read-only command asks
// git not to take optional index locks, since twig may be polling while the
// user's own git is running. A writing command must not: the lock it takes is
// the whole point.
func gitEnv(write bool) []string {
	env := append(
		os.Environ(),
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
	)
	if !write {
		env = append(env, "GIT_OPTIONAL_LOCKS=0")
	}
	return env
}

// zeroOID is the all-zero object id git reports for a side that does not
// exist (an unborn HEAD, an added file, a deleted file).
const zeroOID = "0000000000000000000000000000000000000000"

func isZeroOID(oid string) bool {
	return oid == "" || oid == zeroOID
}

// blob returns a blob's contents by object id, cached. Git errors surface
// raw: callers decide whether one missing blob degrades one band or fails
// the whole view.
func (rc *repoContext) blob(oid string) (string, error) {
	return rc.blobContext(context.Background(), oid)
}

func (rc *repoContext) blobContext(ctx context.Context, oid string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if isZeroOID(oid) {
		return "", nil
	}
	if s, ok := rc.blobs.get(oid); ok {
		return s, nil
	}

	s, err := runGitContext(ctx, rc.cwd, "cat-file", "blob", oid)
	if err != nil {
		return "", err
	}
	rc.blobs.put(oid, s)
	return s, nil
}

// readString reads r into a string in one copy. A string cannot be built in
// place from a byte slice, but a builder's buffer becomes the returned string,
// so a large file costs its own size rather than twice that at peak.
func readString(r io.Reader, size int64) (string, error) {
	var b strings.Builder
	if n := int(size); n > 0 && int64(n) == size {
		b.Grow(n)
	}
	if _, err := io.Copy(&b, r); err != nil {
		return "", err
	}
	return b.String(), nil
}

// worktreeContent reads a file from the working tree, caching it by size and
// mtime so repeated selections do not hit the disk. Read errors are reported:
// an unreadable file must not look like an empty one.
func (rc *repoContext) worktreeContent(path string) (string, error) {
	return rc.worktreeContentContext(context.Background(), path)
}

func (rc *repoContext) worktreeContentContext(ctx context.Context, path string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	full := filepath.Join(rc.root, filepath.FromSlash(path))
	info, err := os.Lstat(full)
	if err != nil {
		return "", err
	}
	if e, ok := rc.work.get(path); ok && e.size == info.Size() && e.mod == info.ModTime().UnixNano() {
		return e.data, nil
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}

	f, err := os.Open(full)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	data, err := readString(contextReader{ctx: ctx, reader: f}, info.Size())
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	rc.work.put(path, workEntry{size: info.Size(), mod: info.ModTime().UnixNano(), data: data})
	return data, nil
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := r.reader.Read(p)
	if ctxErr := r.ctx.Err(); ctxErr != nil {
		return 0, ctxErr
	}
	return n, err
}

// stamp returns a fingerprint of the index and HEAD files. A repository used
// outside twig (a commit, a stage, a reset) rewrites one of them.
func (rc *repoContext) stamp() string {
	if rc.gitDir == "" {
		return ""
	}
	var b strings.Builder
	for _, name := range []string{"index", "HEAD"} {
		if info, err := os.Stat(filepath.Join(rc.gitDir, name)); err == nil {
			fmt.Fprintf(&b, "%d:%d;", info.ModTime().UnixNano(), info.Size())
		} else {
			b.WriteString("missing;")
		}
	}
	return b.String()
}

// ---------------------------------------------------------------- caches

// blobCache is a byte-bounded LRU of blob contents, keyed by object id.
type blobCache struct {
	mu    sync.Mutex
	m     map[string]string
	order []string
	bytes int
	limit int
}

func newBlobCache(limit int) *blobCache {
	return &blobCache{m: make(map[string]string), limit: limit}
}

func (c *blobCache) get(oid string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.m[oid]
	return s, ok
}

func (c *blobCache) put(oid, s string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[oid]; ok {
		return
	}
	for c.bytes+len(s) > c.limit && len(c.order) > 0 {
		old := c.order[0]
		c.order = c.order[1:]
		if v, ok := c.m[old]; ok {
			c.bytes -= len(v)
			delete(c.m, old)
		}
	}
	if len(s) > c.limit {
		return
	}
	c.m[oid] = s
	c.order = append(c.order, oid)
	c.bytes += len(s)
}

// workCache caches worktree file contents keyed by their stat signature.
type workEntry struct {
	size int64
	mod  int64
	data string
}

// maxWorkEntries bounds the cache's bookkeeping as well as its bytes: a
// repository of thousands of tiny files costs more in map entries than in
// content.
const maxWorkEntries = 1024

// workCache is a byte-bounded FIFO of worktree contents. The bound is on
// bytes because that is what actually runs out: a single large file would
// otherwise stay resident for the whole session.
type workCache struct {
	mu    sync.Mutex
	m     map[string]workEntry
	order []string
	bytes int
	limit int
}

func newWorkCache(limit int) *workCache {
	return &workCache{m: make(map[string]workEntry), limit: limit}
}

func (c *workCache) get(path string) (workEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.m[path]
	return e, ok
}

func (c *workCache) put(path string, e workEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.m[path]; ok {
		c.bytes -= len(old.data)
	} else {
		c.order = append(c.order, path)
	}
	c.m[path] = e
	c.bytes += len(e.data)

	for len(c.order) > 0 && (c.bytes > c.limit || len(c.order) > maxWorkEntries) {
		old := c.order[0]
		c.order = c.order[1:]
		if v, ok := c.m[old]; ok {
			c.bytes -= len(v.data)
			delete(c.m, old)
		}
	}
}

func (c *workCache) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.m = make(map[string]workEntry)
	c.order = nil
	c.bytes = 0
}

// diffCacheBytes bounds the diffs kept for re-display. A diff pins its rows
// (or, when paged, the sources it rebuilds them from) for as long as it is
// cached, so the bound is on bytes: counting entries alone let a handful of
// huge files hold hundreds of megabytes.
const diffCacheBytes = 64 << 20

// diffCache keys generated diffs by content ids and options, so immutable
// inputs are never diffed twice. limit is in bytes.
type diffCache struct {
	mu    sync.Mutex
	m     map[string]*diff.File
	order []string
	bytes int
	limit int
}

func newDiffCache(limit int) *diffCache {
	return &diffCache{m: make(map[string]*diff.File), limit: limit}
}

func (c *diffCache) get(key string) (*diff.File, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, ok := c.m[key]
	return f, ok
}

func (c *diffCache) put(key string, f *diff.File) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.m[key]; ok {
		return
	}
	size := f.Bytes()
	if size > c.limit {
		// A diff bigger than the whole budget would evict everything and then
		// itself. The caller holds the file it just asked for anyway.
		return
	}

	c.m[key] = f
	c.order = append(c.order, key)
	c.bytes += size
	for len(c.order) > 0 && c.bytes > c.limit {
		old := c.order[0]
		c.order = c.order[1:]
		if v, ok := c.m[old]; ok {
			c.bytes -= v.Bytes()
			delete(c.m, old)
		}
	}
}

// commonDir is the git directory shared by every worktree of this repository,
// which is where a linked worktree's refs and logs actually live.
func (rc *repoContext) commonDir() string { return rc.common }

// absDir resolves a path git reported relative to cwd into an absolute one,
// leaving an already absolute path alone.
func absDir(cwd, path string) string {
	if path == "" {
		return ""
	}
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(cwd, path)
}
