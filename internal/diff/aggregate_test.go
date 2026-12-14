package diff

import "testing"

func aggregateFixture(path string, extra int) *File {
	old := "one\ntwo\nthree\n"
	new := "one\nTWO\nthree\n"
	for range extra {
		old += "tail\n"
		new += "tail\n"
	}
	return Generate(path, Modified, old, new, GenerateOptions{Context: 3})
}

func TestAppendMatchesAggregate(t *testing.T) {
	files := []*File{
		aggregateFixture("a.go", 0),
		aggregateFixture("b.go", 5),
		aggregateFixture("dir/c.go", 2),
	}

	want := Aggregate(files)
	got := &File{Kind: Modified}
	for _, f := range files {
		got.Append(f)
	}

	if len(got.Lines) != len(want.Lines) {
		t.Fatalf("lines = %d, want %d", len(got.Lines), len(want.Lines))
	}
	for i := range want.Lines {
		g, w := got.Lines[i], want.Lines[i]
		if g.Kind != w.Kind || g.Text != w.Text || g.Old != w.Old || g.New != w.New {
			t.Fatalf("line %d = %+v, want %+v", i, g, w)
		}
	}
	if len(got.Hunks) != len(want.Hunks) {
		t.Fatalf("hunks = %d, want %d", len(got.Hunks), len(want.Hunks))
	}
	for i := range want.Hunks {
		if got.Hunks[i].LineIndex != want.Hunks[i].LineIndex {
			t.Fatalf("hunk %d at %d, want %d", i, got.Hunks[i].LineIndex, want.Hunks[i].LineIndex)
		}
	}
	if got.Additions != want.Additions || got.Deletions != want.Deletions {
		t.Fatalf("stats = +%d -%d, want +%d -%d", got.Additions, got.Deletions, want.Additions, want.Deletions)
	}
}

// TestSegmentsMarkEachFilesRows pins the layout an aggregate records: every
// file starts at its own separator band, and the rows of one run to the next.
func TestSegmentsMarkEachFilesRows(t *testing.T) {
	files := []*File{
		aggregateFixture("a.go", 0),
		aggregateFixture("b.go", 5),
		aggregateFixture("dir/c.go", 2),
	}
	doc := Aggregate(files)

	if len(doc.Segments) != len(files) {
		t.Fatalf("segments = %d, want %d", len(doc.Segments), len(files))
	}
	for i, seg := range doc.Segments {
		if seg.Path != files[i].Path() {
			t.Fatalf("segment %d names %q, want %q", i, seg.Path, files[i].Path())
		}
		l, ok := doc.LineAt(seg.Row)
		if !ok || l.Kind != HunkHeader {
			t.Fatalf("row %d of segment %d is %+v, want its band", seg.Row, i, l)
		}
		if want := "── " + files[i].Path(); l.Text[:len(want)] != want {
			t.Fatalf("row %d starts %q, want %q", seg.Row, l.Text, want)
		}
	}
	// The last file's rows run to the end of the document.
	last := doc.Segments[len(doc.Segments)-1]
	if got := doc.NLines() - last.Row; got != 1+files[len(files)-1].NLines() {
		t.Fatalf("last segment holds %d rows, want %d", got, 1+files[len(files)-1].NLines())
	}
}

func TestAggregateSegmentSignCols(t *testing.T) {
	const combinedRaw = "diff --cc merge.go\n" +
		"index 111,222..333\n" +
		"--- a/merge.go\n" +
		"+++ b/merge.go\n" +
		"@@@ -1,1 -1,1 +1,1 @@@\n" +
		"++func merged() {}\n"
	ordinary := aggregateFixture("ordinary.go", 0)
	combined := Parse(combinedRaw).Files[0]
	if got := combined.SignCols(); got != 2 {
		t.Fatalf("combined fixture has %d sign columns, want 2", got)
	}
	doc := Aggregate([]*File{ordinary, combined})
	doc.Append(ordinary)
	if got := len(doc.Segments); got != 3 {
		t.Fatalf("segments = %d, want ordinary/combined/ordinary", got)
	}
	for segment, want := range []int{1, 2, 1} {
		if got := doc.SegmentSignCols(segment); got != want {
			t.Errorf("segment %d sign columns = %d, want %d", segment, want, want)
		}
	}
	if got := doc.SignCols(); got != 1 {
		t.Fatalf("synthetic aggregate was globally tagged combined: SignCols = %d", got)
	}
}

func TestAppendKeepsExistingPositions(t *testing.T) {
	first := aggregateFixture("a.go", 4)

	doc := &File{Kind: Modified}
	doc.Append(first)

	linesBefore := len(doc.Lines)
	firstLine := doc.Lines[0].Text
	hunksBefore := append([]Hunk(nil), doc.Hunks...)

	doc.Append(aggregateFixture("b.go", 3))

	if len(doc.Lines) <= linesBefore {
		t.Fatal("appending a second file did not grow the document")
	}
	if doc.Lines[0].Text != firstLine {
		t.Fatal("the first line moved")
	}
	for i, h := range hunksBefore {
		if doc.Hunks[i].LineIndex != h.LineIndex {
			t.Fatalf("hunk %d moved from %d to %d", i, h.LineIndex, doc.Hunks[i].LineIndex)
		}
	}
	if doc.Hunks[len(hunksBefore)].LineIndex < linesBefore {
		t.Fatal("appended hunks should point at the appended block")
	}
}
