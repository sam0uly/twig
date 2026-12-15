package ui

import (
	"testing"

	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
	"samouly.fun/twig/internal/ui/components/diffview"
	"samouly.fun/twig/internal/ui/components/filelist"
)

func blockRaceEntries(aTime, bTime int64) []filelist.Entry {
	return []filelist.Entry{
		{Status: git.FileStatus{Path: "a.txt", Letter: "M", ModTime: aTime}},
		{Status: git.FileStatus{Path: "b.txt", Letter: "M", ModTime: bTime}},
	}
}

func blockRacePaths(entries []filelist.Entry) []string {
	paths := make([]string, len(entries))
	for i, entry := range entries {
		paths[i] = entry.Status.Path
	}
	return paths
}

func TestBlockRefreshUnionSurvivesDisjointAndShrinkingWorksets(t *testing.T) {
	for _, tt := range []struct {
		name       string
		aTime      int64
		bTime      int64
		nextBTime  int64
		changedByA int
	}{
		{name: "disjoint", aTime: 2, bTime: 1, nextBTime: 2, changedByA: 1},
		{name: "shrinking", aTime: 2, bTime: 2, nextBTime: 3, changedByA: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := testModel(100, 24)
			m.loaded = true
			m.allChanges = true
			m.cfg.Watch = false
			initial := blockRaceEntries(1, 1)
			m.files.SetFiles(nil, []git.FileStatus{initial[0].Status, initial[1].Status})
			m.allEntries = m.files.OrderedEntries()
			m.allSides = blockSides(m.cfg, m.allEntries, 0, len(m.allEntries))
			m.allGen = 3
			base := []*diff.File{readRaceDiff("a.txt", "base"), readRaceDiff("b.txt", "base")}
			m.view.SetDocument(func(i int) *diff.File { return base[i] })
			m.view.AppendBlocksSided(base, m.allSides)
			if changed := m.changedFiles(m.allEntries); len(changed) != 0 {
				t.Fatalf("initial status reported changes: %v", blockRacePaths(changed))
			}

			entriesA := blockRaceEntries(tt.aTime, tt.bTime)
			changesA := m.changedFiles(entriesA)
			if len(changesA) != tt.changedByA {
				t.Fatalf("A changes = %v, want %d", blockRacePaths(changesA), tt.changedByA)
			}
			if cmd := m.reloadBlocksCmd(changesA, filelist.Entry{}); cmd == nil {
				t.Fatal("A refresh was not scheduled")
			}
			seqA := m.blockSeq
			ctxA := m.currentRead(blockRead)

			entriesB := blockRaceEntries(tt.aTime, tt.nextBTime)
			changesB := m.changedFiles(entriesB)
			if got := blockRacePaths(changesB); len(got) != 1 || got[0] != "b.txt" {
				t.Fatalf("B changes = %v, want only b.txt", got)
			}
			if cmd := m.reloadBlocksCmd(changesB, filelist.Entry{}); cmd == nil {
				t.Fatal("B refresh was not scheduled")
			}
			seqB := m.blockSeq
			assertReadContextCanceled(t, ctxA)
			if len(m.blockWork) != 2 {
				t.Fatalf("replacement workset has %d blocks, want both dirty blocks", len(m.blockWork))
			}
			if changed := m.changedFiles(entriesB); len(changed) != 0 {
				t.Fatalf("advanced stat baselines unexpectedly reported %v", blockRacePaths(changed))
			}

			freshB := readRaceDiff("b.txt", "fresh B")
			next, _ := m.Update(blockUpdateMsg{
				gen: m.allGen, seq: seqB,
				updates:   []diffview.BlockUpdate{{Index: 1, File: freshB}},
				remembers: []liveSide{{path: "b.txt", file: freshB}},
			})
			m = next.(model)
			if m.blockBusy {
				t.Fatal("current B completion left the refresh busy")
			}
			_, pendingA := m.blockWork[livePath{path: "a.txt"}]
			_, pendingB := m.blockWork[livePath{path: "b.txt"}]
			if !pendingA || pendingB || len(m.blockWork) != 1 {
				t.Fatalf("completed work cleared the wrong entries: %+v", m.blockWork)
			}

			staleA := diff.Generate("a.txt", diff.Modified, "before\n", "stale A\nextra\n", diff.GenerateOptions{})
			next, _ = m.Update(blockUpdateMsg{
				gen: m.allGen, seq: seqA,
				updates:   []diffview.BlockUpdate{{Index: 0, File: staleA}},
				remembers: []liveSide{{path: "a.txt", file: staleA}},
			})
			m = next.(model)
			if adds, dels := m.view.DocCounts(); adds != 2 || dels != 2 {
				t.Fatalf("late A restored stale content counts +%d -%d", adds, dels)
			}
			if _, ok := m.blockWork[livePath{path: "a.txt"}]; !ok || len(m.blockWork) != 1 {
				t.Fatal("late A cleared the outstanding a.txt repair")
			}
			if changed := m.changedFiles(entriesB); len(changed) != 0 {
				t.Fatalf("stat baseline offered another change for repair: %v", blockRacePaths(changed))
			}

			seqBeforeRepair := m.blockSeq
			m.repoFingerprint = "unchanged"
			next, repair := m.Update(statusLoadedMsg{fingerprint: "unchanged"})
			m = next.(model)
			if repair == nil {
				t.Fatal("unchanged status did not schedule the outstanding a.txt repair")
			}
			if !m.blockBusy || m.blockSeq <= seqBeforeRepair {
				t.Fatal("unchanged status did not start a new repair sequence")
			}
			if _, ok := m.blockWork[livePath{path: "a.txt"}]; !ok {
				t.Fatal("scheduling repair dropped the outstanding a.txt entry")
			}
		})
	}
}

func TestCommittedMessageReplacesPrecommitStatus(t *testing.T) {
	m := testModel(100, 24)
	m.loaded = true
	m.cfg.Watch = false
	m.repoFingerprint = "before-write"
	m.reloadStatus(false)
	precommitSeq := m.statusSeq
	precommitCtx := m.currentRead(statusRead)

	next, cmd := m.Update(committedMsg{hash: "abcdef1"})
	m = next.(model)
	if cmd == nil {
		t.Fatal("successful commit did not schedule post-write reads")
	}
	postcommitSeq := m.statusSeq
	if postcommitSeq <= precommitSeq || !m.statusPending {
		t.Fatal("commit did not force a replacement status with a pending marker")
	}
	assertReadContextCanceled(t, precommitCtx)

	next, _ = m.Update(statusLoadedMsg{
		seq: precommitSeq, fingerprint: "precommit",
		unstaged: []git.FileStatus{{Path: "precommit.txt", Letter: "M"}},
	})
	m = next.(model)
	if !m.statusPending || m.repoFingerprint != "before-write" {
		t.Fatal("precommit status cleared or overwrote the post-commit request")
	}

	next, _ = m.Update(statusLoadedMsg{
		seq: postcommitSeq, fingerprint: "postcommit",
		unstaged: []git.FileStatus{{Path: "postcommit.txt", Letter: "M"}},
	})
	m = next.(model)
	if m.statusPending || m.repoFingerprint != "postcommit" {
		t.Fatal("post-commit status was not applied")
	}
	paths := listedPaths(m)
	if len(paths) != 1 || paths[0] != "postcommit.txt" {
		t.Fatalf("post-commit listing = %v", paths)
	}
}
