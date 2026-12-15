package git

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"samouly.fun/twig/internal/diff"
)

// snapshot is one coherent view of the repository state, produced by a
// single `git status --porcelain=v2` run: the staged changes (HEAD vs index)
// and the worktree changes (index vs disk). Everything else reads from it,
// so no operation re-runs a status.
type snapshot struct {
	staged   []FileStatus
	unstaged []FileStatus
	files    map[string]*snapFile
	// stamp fingerprints the index and HEAD, fp the whole view.
	stamp string
	fp    string
}

// snapFile is what a diff needs to know about one path.
type snapFile struct {
	path      string
	oldPath   string
	staged    bool
	untracked bool

	stagedKind   diff.ChangeKind
	unstagedKind diff.ChangeKind

	// a file whose mode changed but whose content did not still counts as a
	// change, exactly like git's "old mode / new mode" output.
	modeChanged bool

	headOID  string
	indexOID string

	// headMode, indexMode and workMode are the modes of the three sides.
	headMode  string
	indexMode string
	workMode  string
}

// snapshotFor returns a snapshot, computing it when missing (or always when
// force is set, which is what a refresh does). Readers that only need the
// current state (a block being re-materialised while painting) take the
// cached pointer without waiting for a status run that is already in flight.
func (rc *repoContext) snapshotFor(force bool) (*snapshot, error) {
	return rc.snapshotForContext(context.Background(), force)
}

func (rc *repoContext) snapshotForContext(ctx context.Context, force bool) (*snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !force {
		if snap := rc.snapshot.Load(); snap != nil {
			return snap, nil
		}
	}

	if err := rc.lockSnapshot(ctx); err != nil {
		return nil, err
	}
	defer rc.unlockSnapshot()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !force {
		if snap := rc.snapshot.Load(); snap != nil {
			return snap, nil
		}
	}

	snap, err := rc.buildSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	rc.snapshot.Store(snap)
	return snap, nil
}

// buildSnapshot runs one status pass and parses it. The porcelain v2 format
// carries the index and HEAD blob ids and file modes directly, so the two
// sides of every diff are identified without walking the object database.
func (rc *repoContext) buildSnapshot(ctx context.Context) (*snapshot, error) {
	out, err := rc.gitContext(ctx, "status", "--porcelain=v2", "-z",
		"--untracked-files=all", "--find-renames")
	if err != nil {
		return nil, fmt.Errorf("status: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	snap := &snapshot{files: make(map[string]*snapFile)}
	stamp := rc.stamp()

	// With -z, each record is NUL-terminated as one token; a rename record
	// is followed by a second token holding the original path.
	tokens := strings.Split(out, "\x00")
	for i := 0; i < len(tokens); i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		tok := tokens[i]
		switch {
		case strings.HasPrefix(tok, "1 "):
			parseOrdinary(snap, strings.SplitN(tok, " ", 9))
		case strings.HasPrefix(tok, "2 "):
			origPath := ""
			if i+1 < len(tokens) {
				origPath = tokens[i+1]
				i++
			}
			parseRename(snap, strings.SplitN(tok, " ", 10), origPath)
		case strings.HasPrefix(tok, "? "):
			path := tok[2:]
			if path == "" {
				continue
			}
			snap.add(path, &snapFile{
				path: path, untracked: true, unstagedKind: diff.Added,
			})
		case strings.HasPrefix(tok, "u "):
			parseUnmerged(snap, strings.SplitN(tok, " ", 11))
		}
	}

	for _, f := range snap.files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if f.staged {
			snap.staged = append(snap.staged, FileStatus{
				Path:    f.path,
				OldPath: f.oldPath,
				Letter:  letterFor(f.stagedKind),
				Staged:  true,
			})
		}
	}
	for _, f := range snap.files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if f.untracked {
			snap.unstaged = append(snap.unstaged, FileStatus{
				Path: f.path, Letter: "?", Untracked: true,
			})
			continue
		}
		switch f.unstagedKind {
		case diff.Modified, diff.Added, diff.Deleted, diff.Unmerged:
			snap.unstaged = append(snap.unstaged, FileStatus{
				Path:   f.path,
				Letter: letterFor(f.unstagedKind),
			})
		}
	}

	sortStatus(snap.staged)
	sortStatus(snap.unstaged)

	fp, err := snapshotFingerprint(ctx, rc.root, stamp, snap.staged, snap.unstaged)
	if err != nil {
		return nil, err
	}
	rc.snapStamp = stamp
	snap.stamp = stamp
	snap.fp = fp
	return snap, nil
}

// snapshotFingerprint identifies the state a snapshot describes. The index and
// HEAD mtimes cover everything staged or committed; the stat signature of each
// listed path covers edits to the worktree, which never touch .git. A refresh
// that produces the same fingerprint has nothing new to show, so it is dropped
// without repainting instead of rebuilding the view.
func snapshotFingerprint(ctx context.Context, root, stamp string, staged, unstaged []FileStatus) (string, error) {
	// a hash write reports an error it can never return
	h := fnv.New64a()
	_, _ = io.WriteString(h, stamp)

	var buf [32]byte
	for i := range unstaged {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		f := unstaged[i]
		_, _ = io.WriteString(h, f.Path)
		_, _ = io.WriteString(h, f.Letter)
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(f.Path))); err == nil {
			h.Write(strconv.AppendInt(buf[:0], info.Size(), 10))
			h.Write(strconv.AppendInt(buf[:0], info.ModTime().UnixNano(), 10))
			// Keep the stat with the row: the view needs the same numbers to
			// tell which file changed, and reading them twice per refresh is
			// one filesystem sweep too many.
			unstaged[i].Size, unstaged[i].ModTime = info.Size(), info.ModTime().UnixNano()
		} else {
			_, _ = io.WriteString(h, "missing")
		}
		h.Write([]byte{0})
	}
	for _, f := range staged {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		_, _ = io.WriteString(h, f.Path)
		_, _ = io.WriteString(h, f.OldPath)
		_, _ = io.WriteString(h, f.Letter)
		h.Write([]byte{0})
	}
	return strconv.FormatUint(h.Sum64(), 16), nil
}

// submoduleOID mode marks a gitlink entry: a submodule, never diffable text.
const submoduleMode = "160000"

// parseOrdinary handles "1" records: one path, index and worktree status
// letters, and the modes and blob ids of all three sides.
func parseOrdinary(snap *snapshot, f []string) {
	if len(f) < 9 {
		return
	}
	xy, mH, mI, mW, hH, hI, path := f[1], f[3], f[4], f[5], f[6], f[7], f[8]
	if path == "" || mH == submoduleMode || mI == submoduleMode {
		return
	}

	// X is the index side: the staged change, if any.
	switch x := xy[0]; x {
	case 'A':
		snap.add(path, &snapFile{
			path: path, staged: true, stagedKind: diff.Added, indexOID: hI,
		})
	case 'D':
		snap.add(path, &snapFile{
			path: path, staged: true, stagedKind: diff.Deleted, headOID: hH,
		})
	case 'R', 'C':
		kind := diff.Renamed
		if x == 'C' {
			kind = diff.Copied
		}
		snap.add(path, &snapFile{
			path: path, staged: true, stagedKind: kind,
			headOID: hH, indexOID: hI,
		})
	case 'M':
		snap.add(path, &snapFile{
			path: path, staged: true, stagedKind: diff.Modified,
			headOID: hH, indexOID: hI, modeChanged: mH != mI,
		})
	}

	// Y is the worktree side: the unstaged change, if any.
	switch y := xy[1]; y {
	case 'M':
		// mW is 000000 when the file is gone from the worktree, which the
		// D branch below reports instead.
		modeChanged := mW != "000000" && mW != mI
		snap.add(path, &snapFile{
			path: path, unstagedKind: diff.Modified,
			indexOID: hI, modeChanged: modeChanged,
		})
	case 'D':
		snap.add(path, &snapFile{
			path: path, unstagedKind: diff.Deleted, indexOID: hI,
		})
	}

	// The index mode is kept even when the index did not change: it is the old
	// side of a chmod.
	if f, ok := snap.files[path]; ok {
		if mH != "000000" {
			f.headMode = mH
		}
		if mI != "000000" {
			f.indexMode = mI
		}
		if xy[1] != '.' && mW != "000000" {
			f.workMode = mW
		}
	}
}

// parseUnmerged handles "u" records: a path left in pieces by a merge.
func parseUnmerged(snap *snapshot, f []string) {
	if len(f) < 11 {
		return
	}
	path, mW := f[10], f[6]
	if path == "" {
		return
	}
	entry := &snapFile{path: path, unstagedKind: diff.Unmerged}
	if mW != "000000" {
		entry.workMode = mW
	}
	snap.add(path, entry)
}

// parseRename handles "2" records: the path in the record, the original path
// in the following token.
func parseRename(snap *snapshot, f []string, origPath string) {
	if len(f) < 10 || origPath == "" {
		return
	}
	xy, mH, mI, hH, hI, path := f[1], f[3], f[4], f[6], f[7], f[9]
	if path == "" || mH == submoduleMode || mI == submoduleMode {
		return
	}

	if x := xy[0]; x == 'R' || x == 'C' {
		kind := diff.Renamed
		if x == 'C' {
			kind = diff.Copied
		}
		snap.add(path, &snapFile{
			path: path, oldPath: origPath, staged: true, stagedKind: kind,
			headOID: hH, indexOID: hI,
		})
	}

	switch y := xy[1]; y {
	case 'M':
		snap.add(path, &snapFile{path: path, unstagedKind: diff.Modified, indexOID: hI})
	case 'D':
		snap.add(path, &snapFile{path: path, unstagedKind: diff.Deleted, indexOID: hI})
	}

	if f, ok := snap.files[path]; ok {
		if mI != "000000" {
			f.indexMode = mI
		}
		if xy[1] != '.' {
			f.workMode = mI
		}
	}
}

// add stores or merges a file entry. A path can be staged and unstaged at
// the same time.
func (s *snapshot) add(path string, f *snapFile) {
	if existing, ok := s.files[path]; ok {
		if f.staged {
			existing.staged = true
			existing.stagedKind = f.stagedKind
			existing.headOID = f.headOID
			existing.indexOID = f.indexOID
			existing.oldPath = f.oldPath
		} else {
			existing.untracked = existing.untracked || f.untracked
			if f.unstagedKind != 0 {
				existing.unstagedKind = f.unstagedKind
			}
		}
		if f.modeChanged {
			existing.modeChanged = true
		}
		if f.indexMode != "" {
			existing.indexMode = f.indexMode
		}
		if f.workMode != "" {
			existing.workMode = f.workMode
		}
		return
	}
	s.files[path] = f
}

// fileFor returns the diff inputs for one path.
func (s *snapshot) fileFor(path string, staged bool) (*snapFile, bool) {
	f, ok := s.files[path]
	if !ok {
		return nil, false
	}
	if staged && !f.staged {
		return nil, false
	}
	if !staged && f.stagedOnly() {
		return nil, false
	}
	return f, true
}

func (f *snapFile) stagedOnly() bool {
	return f.staged && !f.untracked && f.unstagedKind == 0
}

// workSig identifies the worktree side of an unstaged diff. Blob ids never
// change, but the file on disk does and the diff is built from it: without the
// signature in the cache key an edit would keep serving the diff of the
// previous save for the rest of the session.
func workSig(root, path string) string {
	info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(path)))
	if err != nil {
		return "missing"
	}
	return strconv.FormatInt(info.Size(), 10) + ":" + strconv.FormatInt(info.ModTime().UnixNano(), 10)
}

// diffJob is one file's diff with both sides already read and the cache
// consulted: the parts that touch the repository are done, so the generation
// itself can run on any goroutine.
type diffJob struct {
	// key is the cache key the finished diff is stored under.
	key string
	// file is a cache hit, which leaves nothing to generate.
	file *diff.File
	// cost is the work the generation will take: both sides' bytes.
	cost int

	path        string
	kind        diff.ChangeKind
	oldText     string
	newText     string
	opts        diff.GenerateOptions
	staged      bool
	oldPath     string
	modeChanged bool
	oldMode     string
	newMode     string
}

// build generates the diff a job describes.
func (j diffJob) build(ctx context.Context) (*diff.File, error) {
	file, err := diff.GenerateContext(ctx, j.path, j.kind, j.oldText, j.newText, j.opts)
	if err != nil {
		return nil, err
	}
	file.OldPath = j.path
	file.NewPath = j.path
	if j.staged && j.oldPath != "" {
		file.OldPath = j.oldPath
	}
	// State both modes when they differ, and the one side that exists.
	switch {
	case j.oldMode != j.newMode && j.oldMode != "" && j.newMode != "":
		file.OldMode, file.NewMode = j.oldMode, j.newMode
	case j.kind == diff.Added:
		file.NewMode = j.newMode
	case j.kind == diff.Deleted:
		file.OldMode = j.oldMode
	}
	if j.modeChanged && len(file.Hunks) == 0 {
		file.Lines = append(file.Lines, diff.Line{
			Kind: diff.NoNewline,
			Text: "file mode changed",
		})
	}
	return file, nil
}

// prepareDiff reads both sides of one snapshot entry and answers from the diff
// cache when the same contents were already diffed.
func (rc *repoContext) prepareDiff(ctx context.Context, f *snapFile, staged bool, opts Options) (diffJob, error) {
	if err := ctx.Err(); err != nil {
		return diffJob{}, err
	}
	kind := f.unstagedKind
	if staged {
		kind = f.stagedKind
	}
	if kind == 0 {
		return diffJob{}, fmt.Errorf("%w for %q", ErrNoChange, f.path)
	}

	oldOID, newOID := f.indexOID, ""
	if staged {
		oldOID, newOID = f.headOID, f.indexOID
	}

	newSide := newOID
	if !staged {
		newSide = workSig(rc.root, f.path)
	}

	// The modes a patch would state, so a chmod shows in the diff.
	oldMode, newMode := f.indexMode, f.workMode
	if staged {
		oldMode, newMode = f.headMode, f.indexMode
	}
	if newMode == "" && kind == diff.Added {
		// Git reports no mode for a path it has never tracked.
		newMode = workModeOf(filepath.Join(rc.root, f.path))
	}

	j := diffJob{
		key: fmt.Sprintf("%s|%s|%d|%t|%s|%t|%d|%s|%s", oldOID, newSide, opts.Context,
			opts.IgnoreWhitespace, f.path, staged, kind, oldMode, newMode),
		path:        f.path,
		kind:        kind,
		opts:        generateOptions(opts),
		staged:      staged,
		oldPath:     f.oldPath,
		modeChanged: f.modeChanged,
		oldMode:     oldMode,
		newMode:     newMode,
	}
	if cached, ok := rc.diffs.get(j.key); ok {
		j.file = cached
		return j, nil
	}
	if err := ctx.Err(); err != nil {
		return diffJob{}, err
	}

	var err error
	if staged {
		if j.oldText, err = rc.blobContext(ctx, oldOID); err != nil {
			return diffJob{}, err
		}
		if j.newText, err = rc.blobContext(ctx, newOID); err != nil {
			return diffJob{}, err
		}
	} else {
		if j.oldText, err = rc.blobContext(ctx, oldOID); err != nil {
			return diffJob{}, err
		}
		if kind == diff.Deleted {
			j.newText = ""
		} else if j.newText, err = rc.worktreeContentContext(ctx, f.path); err != nil {
			// An unreadable file is an error, not an empty file: showing the
			// whole content as deleted would be a lie.
			return diffJob{}, fmt.Errorf("read %q: %w", f.path, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return diffJob{}, err
	}
	j.cost = len(j.oldText) + len(j.newText)
	return j, nil
}

// diffFile builds (or returns cached) the diff of one snapshot entry.
func (rc *repoContext) diffFile(ctx context.Context, f *snapFile, staged bool, opts Options) (*diff.File, error) {
	j, err := rc.prepareDiff(ctx, f, staged, opts)
	if err != nil {
		return nil, err
	}
	if j.file != nil {
		return j.file, nil
	}
	file, err := rc.buildDiffFile(ctx, j)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rc.diffs.put(j.key, file)
	return file, nil
}

func (rc *repoContext) buildDiffFile(ctx context.Context, j diffJob) (*diff.File, error) {
	if rc.buildDiff != nil {
		return rc.buildDiff(ctx, j)
	}
	return j.build(ctx)
}

// buildJobs generates prepared diffs, keeping the order they came in and
// spending the cores on the largest first so one huge file does not finish
// alone after everything else.
func (rc *repoContext) buildJobs(ctx context.Context, jobs []diffJob) ([]*diff.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	files := make([]*diff.File, len(jobs))
	work := make([]int, 0, len(jobs))
	for i := range jobs {
		if jobs[i].file != nil {
			files[i] = jobs[i].file
			continue
		}
		work = append(work, i)
	}
	sort.Slice(work, func(a, b int) bool { return jobs[work[a]].cost > jobs[work[b]].cost })
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var next atomic.Int64
	next.Store(-1)
	build := func() {
		for {
			if ctx.Err() != nil {
				return
			}
			n := int(next.Add(1))
			if n >= len(work) || ctx.Err() != nil {
				return
			}
			i := work[n]
			file, err := rc.buildDiffFile(ctx, jobs[i])
			if err != nil || ctx.Err() != nil {
				return
			}
			rc.diffs.put(jobs[i].key, file)
			files[i] = file
		}
	}

	workers := min(runtime.GOMAXPROCS(0), len(work))
	if workers <= 1 {
		build()
	} else {
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				build()
			}()
		}
		wg.Wait()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return files, nil
}

// workModeOf is the mode of a worktree file, in git's six digit form.
func workModeOf(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return "120000"
	case info.Mode().Perm()&0o111 != 0:
		return "100755"
	default:
		return "100644"
	}
}

// statusFiles diffs one column of the snapshot.
func (rc *repoContext) statusFiles(ctx context.Context, staged bool, opts Options) ([]*diff.File, error) {
	snap, err := rc.snapshotForContext(ctx, false)
	if err != nil {
		return nil, err
	}

	var files []*diff.File
	for _, f := range snap.files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if staged != f.staged {
			continue
		}
		if !staged && (f.untracked || f.unstagedKind == 0) {
			continue
		}
		if f.unstagedKind == diff.Unmerged {
			files = append(files, rc.mergedFile(ctx, f))
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			continue
		}
		file, err := rc.diffFile(ctx, f, staged, opts)
		if isContextError(err) {
			return nil, err
		}
		if err != nil {
			continue
		}
		files = append(files, file)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	sortFiles(files)
	return files, nil
}

func (rc *repoContext) worktreeFiles(ctx context.Context, opts Options) ([]*diff.File, error) {
	return rc.statusFiles(ctx, false, opts)
}

func (rc *repoContext) stagedFiles(ctx context.Context, opts Options) ([]*diff.File, error) {
	return rc.statusFiles(ctx, true, opts)
}

// mergedFile shows a conflicted path as it stands: both sides between markers.
func (rc *repoContext) mergedFile(ctx context.Context, f *snapFile) *diff.File {
	file := &diff.File{Kind: diff.Unmerged, OldPath: f.path, NewPath: f.path}
	file.OldMode, file.NewMode = f.indexMode, f.workMode
	file.Lines = append(file.Lines, diff.Line{
		Kind: diff.NoNewline,
		Text: "unmerged: the working tree, conflict markers and all",
	})

	text, err := rc.worktreeContentContext(ctx, f.path)
	if err != nil {
		file.Lines = append(file.Lines, diff.Line{Kind: diff.NoNewline, Text: err.Error()})
		return file
	}
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return file
	}
	for i, line := range strings.Split(text, "\n") {
		file.Lines = append(file.Lines, diff.Line{Kind: diff.Context, Text: " " + line, New: i + 1})
	}
	return file
}

// letterFor names a change the way git's listing does.
func letterFor(kind diff.ChangeKind) string {
	switch kind {
	case diff.Added:
		return "A"
	case diff.Deleted:
		return "D"
	case diff.Renamed:
		return "R"
	case diff.Copied:
		return "C"
	case diff.Unmerged:
		return "U"
	default:
		return "M"
	}
}

// ---------------------------------------------------------------- commits

// rawChange is one diff-tree entry: two modes, two blob ids, a status letter
// and up to two paths.
type rawChange struct {
	fromMode, toMode string
	fromOID, toOID   string
	status           string
	path, oldPath    string
}

// parseRaw splits NUL-delimited diff-tree output into entries. Each entry is
// one token of five space-separated fields, terminated by a NUL that is
// immediately followed by the path (and, for renames and copies, a second
// token with the original path). The first token of a single-commit run is
// the commit id itself, which carries no colon and is skipped.
func parseRaw(out string) []rawChange {
	var changes []rawChange
	tokens := strings.Split(out, "\x00")
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		if !strings.HasPrefix(tok, ":") {
			continue
		}
		f := strings.SplitN(tok, " ", 5)
		if len(f) < 5 || i+1 >= len(tokens) {
			continue
		}
		c := rawChange{
			fromMode: strings.TrimPrefix(f[0], ":"),
			toMode:   f[1],
			fromOID:  f[2],
			toOID:    f[3],
			status:   f[4],
			path:     tokens[i+1],
		}
		i++
		if strings.HasPrefix(c.status, "R") || strings.HasPrefix(c.status, "C") {
			if i+1 < len(tokens) {
				c.oldPath = c.path
				c.path = tokens[i+1]
				i++
			}
		}
		changes = append(changes, c)
	}
	return changes
}

// patchFiles turns raw diff-tree output into diff files. A file whose
// content is missing locally (a shallow or blobless partial clone) becomes a
// one-line band instead of failing the whole view: the listing is still
// true, and the reason is visible where the diff would be.
func (rc *repoContext) patchFiles(ctx context.Context, out string, opts Options) ([]*diff.File, error) {
	var files []*diff.File
	for _, c := range parseRaw(out) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if c.path == "" {
			continue
		}
		if c.fromMode == submoduleMode || c.toMode == submoduleMode {
			files = append(files, diff.Unavailable(c.path, "submodule"))
			continue
		}

		kind := diff.Modified
		oldPath := c.path
		switch {
		case isZeroOID(c.fromOID):
			kind = diff.Added
		case isZeroOID(c.toOID):
			kind = diff.Deleted
		case c.oldPath != "" && c.oldPath != c.path:
			kind = diff.Renamed
			oldPath = c.oldPath
		}

		oldText, err := rc.blobContext(ctx, c.fromOID)
		if isContextError(err) {
			return nil, err
		}
		if err != nil {
			files = append(files, unavailableBlob(c.path, err))
			continue
		}
		newText, err := rc.blobContext(ctx, c.toOID)
		if isContextError(err) {
			return nil, err
		}
		if err != nil {
			files = append(files, unavailableBlob(c.path, err))
			continue
		}

		f, err := diff.GenerateContext(ctx, c.path, kind, oldText, newText, generateOptions(opts))
		if err != nil {
			return nil, err
		}
		f.OldPath = oldPath
		f.NewPath = c.path
		if c.fromMode != c.toMode && len(f.Hunks) == 0 {
			f.Lines = append(f.Lines, diff.Line{
				Kind: diff.NoNewline,
				Text: "file mode changed",
			})
		}
		files = append(files, f)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	sortFiles(files)
	return files, nil
}

// unavailableBlob is the stand-in for a file whose content is not in the
// local object database: a shallow or partial (blobless) clone, or a deleted
// object. One path must not take the whole view down.
func unavailableBlob(path string, err error) *diff.File {
	if isMissingObject(err) {
		return diff.Unavailable(path, "content not present locally")
	}
	return diff.Unavailable(path, err.Error())
}

// isMissingObject reports whether a cat-file failure means the blob is not
// in the local object database, as opposed to a repository-level problem.
func isMissingObject(err error) bool {
	msg := err.Error()
	for _, marker := range []string{
		"bad file",
		"bad object",
		"not a valid object",
		"unable to read",
		"missing blob",
		"does not exist",
		"could not be read",
	} {
		if strings.Contains(msg, marker) {
			return true
		}
	}
	return false
}
