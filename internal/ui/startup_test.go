package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"samouly.fun/twig/internal/config"
	"samouly.fun/twig/internal/diff"
	"samouly.fun/twig/internal/git"
)

func TestShowAllChangesSelectsStartupDocument(t *testing.T) {
	for _, tc := range []struct {
		name    string
		showAll bool
	}{
		{name: "default single file"},
		{name: "all changes", showAll: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.Watch = false
			m := newModel(Options{
				Config:         cfg,
				Source:         git.Source{Kind: git.SourceWorktree},
				ShowAllChanges: tc.showAll,
			}, "main", "twig")
			m.width, m.height = 120, 30
			m.setSize()
			status := []git.FileStatus{
				{Path: "a.go", Letter: "M"},
				{Path: "b.go", Letter: "M"},
			}

			next, cmd := m.Update(statusLoadedMsg{fingerprint: "initial", unstaged: status})
			m = next.(model)
			if cmd == nil {
				t.Fatal("the first status load did not load a diff")
			}
			if m.allChanges != tc.showAll {
				t.Fatalf("allChanges = %v, want %v", m.allChanges, tc.showAll)
			}

			blocks, _ := m.view.DocBlocks()
			if !tc.showAll {
				if blocks != 0 {
					t.Fatalf("default startup created %d document blocks, want a single-file load", blocks)
				}
				if m.allLoading {
					t.Fatal("default startup started the all-changes loader")
				}
				if m.seq == 0 {
					t.Fatal("default startup did not select a file diff")
				}
				file := diff.Generate("a.go", diff.Modified, "alpha old\n", "alpha new\n", diff.GenerateOptions{Context: 3})
				next, _ = m.Update(fileLoadedMsg{file: file, path: "a.go", seq: m.seq})
				m = next.(model)
				if m.view.File() == nil || m.view.File().Path() != "a.go" {
					t.Fatal("default startup did not show the selected single file")
				}
				return
			}

			if len(m.allEntries) != 2 || m.allGen == 0 {
				t.Fatalf("all-changes startup has %d entries at generation %d, want 2 entries and a new load", len(m.allEntries), m.allGen)
			}
			if !m.allLoading {
				t.Fatal("all-changes startup did not start the streaming loader")
			}
			files := []*diff.File{
				diff.Generate("a.go", diff.Modified, "alpha old\n", "alpha new\n", diff.GenerateOptions{Context: 3}),
				diff.Generate("b.go", diff.Modified, "beta old\n", "beta new\n", diff.GenerateOptions{Context: 3}),
			}
			next, _ = m.Update(allChunkMsg{
				entries: m.files.OrderedEntries(),
				files:   files,
				gen:     m.allGen,
				done:    true,
			})
			m = next.(model)
			blocks, _ = m.view.DocBlocks()
			if blocks != 2 {
				t.Fatalf("loaded document has %d blocks, want 2", blocks)
			}
			view := ansi.Strip(m.view.View())
			for _, want := range []string{"a.go", "alpha new", "b.go", "beta new"} {
				if !strings.Contains(view, want) {
					t.Errorf("all-changes view is missing %q:\n%s", want, view)
				}
			}
		})
	}
}

func TestShowAllChangesLeavesPinnedStartupAlone(t *testing.T) {
	cfg := config.Default()
	cfg.Watch = false
	m := newModel(Options{
		Config:         cfg,
		Source:         git.Source{Kind: git.SourceCommit, Ref1: "HEAD"},
		ShowAllChanges: true,
	}, "main", "twig")
	if m.allChanges {
		t.Fatal("a pinned diff opted into the live all-changes loader")
	}
	if m.Init() == nil {
		t.Fatal("the pinned document was not loaded")
	}
}
