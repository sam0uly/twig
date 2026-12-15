package ui

import (
	"context"
	"testing"
	"time"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/ui/components/diffview"
	"samouly.fun/twig/internal/ui/components/filelist"
)

func readRaceDiff(path, text string) *diff.File {
	return diff.Generate(path, diff.Modified, "before\n", text+"\n", diff.GenerateOptions{})
}

func TestLateFileSuccessCannotReplaceAllChanges(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.files.SetFiles(nil, []git.FileStatus{{Path: "file.txt", Letter: "M"}})
	next, _ := m.showFile("file.txt", false)
	m = next.(model)
	seq := m.seq
	ctx := m.currentRead(fileRead)

	next, _ = m.toggleAllChanges()
	m = next.(model)
	if m.seq <= seq {
		t.Fatal("entering all changes did not advance the file sequence")
	}
	assertReadContextCanceled(t, ctx)
	late := readRaceDiff("file.txt", "late single file")
	next, cmd := m.Update(fileLoadedMsg{file: late, path: "file.txt", seq: seq})
	m = next.(model)
	if cmd != nil {
		t.Fatal("late file result scheduled follow-up work")
	}
	if !m.allContentActive() {
		t.Fatal("all-changes mode was left by the late result")
	}
	if m.view.File() == late {
		t.Fatal("late file result replaced the all-changes document")
	}
	if adds, dels := m.view.DocCounts(); adds != 0 || dels != 0 {
		t.Fatalf("late file result changed all-changes counts to +%d -%d", adds, dels)
	}
}

func TestLateFileSuccessCannotReplaceCommitMode(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.logLoaded = true
	m.files.SetFiles(nil, []git.FileStatus{{Path: "file.txt", Letter: "M"}})
	m.files.SetCommits([]git.Commit{{Hash: "commit", Short: "commit"}})
	next, _ := m.showFile("file.txt", false)
	m = next.(model)
	seq := m.seq
	ctx := m.currentRead(fileRead)

	next, _ = m.switchTab(filelist.TabCommits)
	m = next.(model)
	if m.seq <= seq {
		t.Fatal("entering commits did not advance the file sequence")
	}
	assertReadContextCanceled(t, ctx)
	late := readRaceDiff("file.txt", "late file")
	next, _ = m.Update(fileLoadedMsg{file: late, path: "file.txt", seq: seq})
	m = next.(model)
	if !m.commitContentActive() {
		t.Fatal("commit mode was left by the late file result")
	}
	if m.view.File() == late {
		t.Fatal("late file result replaced the commit view")
	}
}

func TestLateCommitSuccessCannotReplaceFileMode(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.logLoaded = true
	m.files.SetFiles(nil, []git.FileStatus{{Path: "file.txt", Letter: "M"}})
	commit := git.Commit{Hash: "commit", Short: "commit"}
	m.files.SetCommits([]git.Commit{commit})
	m.files.SetTab(filelist.TabCommits)
	next, _ := m.showCommit(commit)
	m = next.(model)
	seq := m.commitSeq
	ctx := m.currentRead(commitRead)

	next, _ = m.switchTab(filelist.TabFiles)
	m = next.(model)
	if m.commitSeq <= seq {
		t.Fatal("leaving commits did not advance the commit sequence")
	}
	assertReadContextCanceled(t, ctx)
	changes := []git.CommitChange{{Path: "commit.txt", Kind: diff.Modified}}
	next, cmd := m.Update(commitListMsg{commit: commit, changes: changes, seq: seq})
	m = next.(model)
	if cmd != nil {
		t.Fatal("late commit list started a diff in file mode")
	}
	late := readRaceDiff("commit.txt", "late commit")
	next, _ = m.Update(commitLoadedMsg{commit: commit, file: late, files: []*diff.File{late}, seq: seq})
	m = next.(model)
	if !m.fileContentActive() {
		t.Fatal("file mode was left by the late commit result")
	}
	if m.view.File() == late {
		t.Fatal("late commit result replaced the file view")
	}
}

func TestLateCommitChunkCannotAppendToAllChanges(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.logLoaded = true
	m.allChanges = true
	m.files.SetFiles(nil, []git.FileStatus{{Path: "file.txt", Letter: "M"}})
	commit := git.Commit{Hash: "commit", Short: "commit"}
	m.files.SetCommits([]git.Commit{commit})
	m.files.SetTab(filelist.TabCommits)
	next, _ := m.showCommit(commit)
	m = next.(model)
	seq := m.commitSeq
	changes := make([]git.CommitChange, commitEagerFiles+1)
	for i := range changes {
		changes[i] = git.CommitChange{Path: "commit.txt", Kind: diff.Modified}
	}
	next, _ = m.Update(commitListMsg{commit: commit, changes: changes, seq: seq})
	m = next.(model)
	ctx := m.currentRead(commitRead)

	next, _ = m.switchTab(filelist.TabFiles)
	m = next.(model)
	assertReadContextCanceled(t, ctx)
	late := readRaceDiff("commit.txt", "late commit chunk")
	next, cmd := m.Update(commitChunkMsg{commit: commit, changes: changes, files: []*diff.File{late}, seq: seq})
	m = next.(model)
	if cmd != nil {
		t.Fatal("late commit chunk scheduled another chunk in all-changes mode")
	}
	if !m.allContentActive() {
		t.Fatal("all-changes mode was left by the late commit chunk")
	}
	if adds, dels := m.view.DocCounts(); adds != 0 || dels != 0 {
		t.Fatalf("late commit chunk appended +%d -%d", adds, dels)
	}
}

func TestBlockRefreshSequenceDropsOlderCompletion(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.allChanges = true
	m.files.SetFiles(nil, []git.FileStatus{{Path: "file.txt", Letter: "M"}})
	m.allEntries = m.files.OrderedEntries()
	m.allSides = blockSides(m.cfg, m.allEntries, 0, len(m.allEntries))
	m.allGen = 4
	base := readRaceDiff("file.txt", "base")
	m.view.SetDocument(func(int) *diff.File { return base })
	m.view.AppendBlocksSided([]*diff.File{base}, m.allSides)
	changed := []filelist.Entry{m.allEntries[0]}

	if cmd := m.reloadBlocksCmd(changed, filelist.Entry{}); cmd == nil {
		t.Fatal("first block refresh was not scheduled")
	}
	oldSeq := m.blockSeq
	oldCtx := m.currentRead(blockRead)
	if cmd := m.reloadBlocksCmd(changed, filelist.Entry{}); cmd == nil {
		t.Fatal("second block refresh was not scheduled")
	}
	newSeq := m.blockSeq
	if newSeq <= oldSeq {
		t.Fatal("new block refresh did not advance the sequence")
	}
	assertReadContextCanceled(t, oldCtx)

	newer := diff.Generate("file.txt", diff.Modified, "before\n", "newer\nextra\n", diff.GenerateOptions{})
	next, _ := m.Update(blockUpdateMsg{
		gen: m.allGen, seq: newSeq,
		updates: []diffview.BlockUpdate{{Index: 0, File: newer}},
	})
	m = next.(model)
	if adds, dels := m.view.DocCounts(); adds != 2 || dels != 1 {
		t.Fatalf("newer refresh counts = +%d -%d, want +2 -1", adds, dels)
	}
	older := readRaceDiff("file.txt", "older")
	next, _ = m.Update(blockUpdateMsg{
		gen: m.allGen, seq: oldSeq,
		updates: []diffview.BlockUpdate{{Index: 0, File: older}},
	})
	m = next.(model)
	if adds, dels := m.view.DocCounts(); adds != 2 || dels != 1 {
		t.Fatalf("older completion restored stale counts +%d -%d", adds, dels)
	}

	newCtx := m.currentRead(blockRead)
	next, _ = m.startAllChanges()
	m = next.(model)
	if m.blockSeq <= newSeq {
		t.Fatal("restarting all changes did not invalidate block refreshes")
	}
	assertReadContextCanceled(t, newCtx)
}

func TestStaleCanceledStatusKeepsReplacementPending(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.cfg.Watch = false
	m.reloadStatus(false)
	oldSeq := m.statusSeq
	oldCtx := m.currentRead(statusRead)
	m.reloadStatus(false)
	newSeq := m.statusSeq
	if newSeq <= oldSeq || !m.statusPending {
		t.Fatal("replacement status does not own the pending token")
	}
	assertReadContextCanceled(t, oldCtx)
	if cmd := m.requestStatus(false); cmd != nil {
		t.Fatal("replacement status allowed a second pending request")
	}

	next, cmd := m.Update(statusLoadedMsg{seq: oldSeq, err: context.Canceled, fingerprint: "old"})
	m = next.(model)
	if cmd != nil {
		t.Fatal("stale status cancellation scheduled work")
	}
	if !m.statusPending || m.statusSeq != newSeq {
		t.Fatal("stale status cancellation cleared the replacement pending token")
	}
	if m.repoFingerprint == "old" || m.err != nil || m.state == stateFatal {
		t.Fatal("stale status cancellation applied payload or error state")
	}
	next, _ = m.Update(statusLoadedMsg{seq: newSeq, fingerprint: "new"})
	m = next.(model)
	if m.statusPending {
		t.Fatal("current status did not clear its pending token")
	}
}

func TestStatusResultsApplyOnlyInSequenceOrder(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.cfg.Watch = false
	m.reloadStatus(false)
	oldSeq := m.statusSeq
	m.reloadStatus(false)
	newSeq := m.statusSeq

	next, _ := m.Update(statusLoadedMsg{
		seq: newSeq, fingerprint: "new", cost: 3 * time.Second,
		unstaged: []git.FileStatus{{Path: "new.txt", Letter: "M"}},
	})
	m = next.(model)
	if m.statusPending || m.repoFingerprint != "new" || m.statusCost != 3*time.Second {
		t.Fatal("current status result was not applied")
	}
	next, _ = m.Update(statusLoadedMsg{
		seq: oldSeq, fingerprint: "old", cost: time.Second,
		unstaged: []git.FileStatus{{Path: "old.txt", Letter: "M"}},
	})
	m = next.(model)
	if m.repoFingerprint != "new" || m.statusCost != 3*time.Second {
		t.Fatal("late older status replaced current metadata")
	}
	paths := listedPaths(m)
	if len(paths) != 1 || paths[0] != "new.txt" {
		t.Fatalf("late older status replaced listing with %v", paths)
	}
}
