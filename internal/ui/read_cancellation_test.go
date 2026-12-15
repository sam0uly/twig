package ui

import (
	"context"
	"errors"
	"testing"

	tea "charm.land/bubbletea/v2"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/ui/components/filelist"
)

func canceledTestContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t.Cleanup(cancel)
	return ctx
}

func readMessageError(msg tea.Msg) error {
	switch msg := msg.(type) {
	case statusLoadedMsg:
		return msg.err
	case repoInfoMsg:
		return msg.err
	case fileLoadedMsg:
		return msg.err
	case commitLoadedMsg:
		return msg.err
	case pinnedLoadedMsg:
		return msg.err
	case commitListMsg:
		return msg.err
	case commitChunkMsg:
		return msg.err
	case logLoadedMsg:
		return msg.err
	case allChunkMsg:
		return msg.err
	default:
		return nil
	}
}

func TestPreCanceledReadCommandsDoNoRepositoryWork(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	ctx := canceledTestContext(t)
	commit := git.Commit{Hash: "missing"}
	entries := []filelist.Entry{{Status: git.FileStatus{Path: "one.txt"}}}
	changes := []git.CommitChange{{Path: "one.txt", Kind: diff.Modified}}

	tests := []struct {
		name string
		cmd  tea.Cmd
	}{
		{name: "status", cmd: loadStatusCmd(ctx, 1, false)},
		{name: "repository information", cmd: loadRepoInfoCmd(ctx)},
		{name: "file", cmd: loadFileDiffCmd(ctx, "one.txt", false, git.Options{}, 1)},
		{name: "commit", cmd: loadCommitDiffCmd(ctx, commit, git.Options{}, 1)},
		{name: "pinned", cmd: loadPinnedCmd(ctx, git.Source{Kind: git.SourceCommit, Ref1: "missing"}, git.Options{})},
		{name: "commit list", cmd: loadCommitListCmd(ctx, commit, 1)},
		{name: "commit chunk", cmd: loadCommitChunkCmd(ctx, commit, changes, 0, 1, git.Options{})},
		{name: "log", cmd: loadLogCmd(ctx, 10)},
		{name: "all changes", cmd: loadAllChangesCmd(ctx, entries, nil, 1, git.Options{})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := tt.cmd()
			if err := readMessageError(msg); !errors.Is(err, context.Canceled) {
				t.Fatalf("message %T error = %v, want cancellation", msg, err)
			}
		})
	}
}

func TestStatusRequestUsesModelReadContext(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	m := testModel(100, 24)
	m.readOwner = newReadOwnership(ctx)
	cmd := m.requestStatus(false)
	if cmd == nil {
		t.Fatal("status request was not scheduled")
	}
	cancel()
	raw := cmd()
	msg, ok := raw.(statusLoadedMsg)
	if !ok {
		t.Fatalf("bound status command returned %T", raw)
	}
	if !errors.Is(msg.err, context.Canceled) {
		t.Fatalf("status error = %v, want cancellation", msg.err)
	}
}

func assertReadContextCanceled(t *testing.T, ctx context.Context) {
	t.Helper()
	select {
	case <-ctx.Done():
		if !errors.Is(ctx.Err(), context.Canceled) {
			t.Fatalf("context error = %v, want cancellation", ctx.Err())
		}
	default:
		t.Fatal("read context is still active")
	}
}

func TestFileSelectionCancelsSupersededReadOnCacheHit(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	m := testModel(100, 24)
	next, firstCmd := m.showFile("first.txt", false)
	m = next.(model)
	first := m.currentRead(fileRead)
	cached := diff.Generate("second.txt", diff.Modified, "old\n", "new\n", diff.GenerateOptions{})
	m.cache.Put(fileCacheKey("second.txt", false, m.cfg), cacheEntry{file: cached})

	next, secondCmd := m.showFile("second.txt", false)
	m = next.(model)
	if secondCmd != nil {
		t.Fatal("cache hit scheduled another read")
	}
	assertReadContextCanceled(t, first)
	msg := firstCmd()
	if err := readMessageError(msg); !errors.Is(err, context.Canceled) {
		t.Fatalf("superseded read error = %v, want cancellation", err)
	}
	if m.view.File() == nil {
		t.Fatal("cache hit did not install the selected file")
	}
}

func TestCommitSelectionCancelsSupersededReads(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", t.TempDir())
	m := testModel(100, 24)
	firstCommit := git.Commit{Hash: "first", Short: "first"}
	next, firstCmd := m.showCommit(firstCommit)
	m = next.(model)
	first := m.currentRead(commitRead)

	cachedFile := diff.Generate("second.txt", diff.Modified, "old\n", "new\n", diff.GenerateOptions{})
	secondCommit := git.Commit{Hash: "second", Short: "second"}
	m.cache.Put(commitCacheKey(secondCommit.Hash, m.cfg), cacheEntry{file: cachedFile, files: []*diff.File{cachedFile}})
	next, secondCmd := m.showCommit(secondCommit)
	m = next.(model)
	if secondCmd != nil {
		t.Fatal("cache hit scheduled another commit read")
	}
	assertReadContextCanceled(t, first)
	msg := firstCmd()
	if err := readMessageError(msg); !errors.Is(err, context.Canceled) {
		t.Fatalf("superseded commit read error = %v, want cancellation", err)
	}
	if got := m.cache; got == nil {
		t.Fatal("cache was lost during selection")
	}
}

func TestPrefetchBatchCancellation(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	m := testModel(100, 24)
	m.files.SetFiles(nil, []git.FileStatus{
		{Path: "one.txt", Letter: "M"},
		{Path: "two.txt", Letter: "M"},
		{Path: "three.txt", Letter: "M"},
	})
	next, firstCmd := m.prefetchNeighbors()
	m = next
	first := m.currentRead(prefetchRead)
	if !m.files.MoveSelectable(1) {
		t.Fatal("selection did not move")
	}
	next, _ = m.prefetchNeighbors()
	m = next
	assertReadContextCanceled(t, first)

	raw := firstCmd()
	batch, ok := raw.(tea.BatchMsg)
	if !ok || len(batch) == 0 {
		t.Fatalf("prefetch returned %T, want work", raw)
	}
	for _, cmd := range batch {
		raw := cmd()
		msg, ok := raw.(prefetchedMsg)
		if !ok {
			t.Fatalf("prefetch child returned %T", raw)
		}
		if !errors.Is(msg.err, context.Canceled) {
			t.Fatalf("prefetch error = %v, want cancellation", msg.err)
		}
	}
}

func TestAllGenerationCancellationStopsStreams(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.allChanges = true
	m.files.SetFiles(nil, []git.FileStatus{{Path: "one.txt", Letter: "M"}})
	next, _ := m.startAllChanges()
	m = next.(model)
	oldCtx := m.currentRead(allRead)
	oldGen := m.allGen
	next, _ = m.startAllChanges()
	m = next.(model)
	assertReadContextCanceled(t, oldCtx)
	if !m.allLoading {
		t.Fatal("replacement generation is not loading")
	}

	m.message = "unchanged"
	next, cmd := m.Update(allChunkMsg{ctx: oldCtx, gen: oldGen, err: context.Canceled})
	m = next.(model)
	if cmd != nil {
		t.Fatal("stale canceled generation scheduled another command")
	}
	if !m.allLoading {
		t.Fatal("stale cancellation stopped the replacement generation")
	}
	if m.message != "unchanged" {
		t.Fatalf("stale cancellation changed message to %q", m.message)
	}

	ctx := m.currentRead(allRead)
	next, cmd = m.Update(allChunkMsg{ctx: ctx, gen: m.allGen, err: context.Canceled})
	m = next.(model)
	if cmd != nil {
		t.Fatal("canceled generation scheduled another chunk")
	}
	if m.allLoading {
		t.Fatal("canceled generation stayed busy")
	}
	if m.message != "unchanged" {
		t.Fatalf("cancellation changed message to %q", m.message)
	}
}

func TestCanceledReadMessagesAreSilent(t *testing.T) {
	tests := []struct {
		name string
		msg  func(model) tea.Msg
	}{
		{name: "status", msg: func(model) tea.Msg { return statusLoadedMsg{err: context.Canceled} }},
		{name: "repository information", msg: func(model) tea.Msg { return repoInfoMsg{branch: "wrong", err: context.Canceled} }},
		{name: "log", msg: func(model) tea.Msg { return logLoadedMsg{err: context.Canceled} }},
		{name: "file", msg: func(m model) tea.Msg { return fileLoadedMsg{seq: m.seq, err: context.Canceled} }},
		{name: "commit list", msg: func(m model) tea.Msg { return commitListMsg{seq: m.commitSeq, err: context.Canceled} }},
		{name: "commit chunk", msg: func(m model) tea.Msg {
			return commitChunkMsg{seq: m.commitSeq, changes: []git.CommitChange{{Path: "one.txt"}}, err: context.Canceled}
		}},
		{name: "commit", msg: func(m model) tea.Msg { return commitLoadedMsg{seq: m.commitSeq, err: context.Canceled} }},
		{name: "pinned", msg: func(model) tea.Msg { return pinnedLoadedMsg{err: context.Canceled} }},
		{name: "all changes", msg: func(m model) tea.Msg { return allChunkMsg{gen: m.allGen, err: context.Canceled} }},
		{name: "all blocks", msg: func(m model) tea.Msg { return blockUpdateMsg{gen: m.allGen, err: context.Canceled} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel(100, 24)
			m.loaded = true
			m.allChanges = true
			m.branch = "current"
			m.message = "unchanged"
			next, cmd := m.Update(tt.msg(m))
			m = next.(model)
			if m.message != "unchanged" {
				t.Fatalf("message = %q, want unchanged", m.message)
			}
			if m.err != nil || m.state == stateFatal {
				t.Fatalf("canceled read surfaced error %v", m.err)
			}
			if m.branch != "current" {
				t.Fatalf("branch = %q, want unchanged", m.branch)
			}
			if cmd != nil {
				t.Fatal("canceled read scheduled follow-up work")
			}
		})
	}
}

func TestFinalModelCleanupCancelsCopiedReadContexts(t *testing.T) {
	m := testModel(100, 24)
	file := m.beginRead(fileRead)
	commit := m.beginRead(commitRead)
	all := m.beginRead(allRead)
	status := m.beginRead(statusRead)
	root := m.readContext()
	copied := m
	shutdownModel(copied, m)

	for name, ctx := range map[string]context.Context{
		"file": file, "commit": commit, "all changes": all, "status": status, "root": root,
	} {
		t.Run(name, func(t *testing.T) { assertReadContextCanceled(t, ctx) })
	}
	assertReadContextCanceled(t, copied.beginRead(prefetchRead))
}
