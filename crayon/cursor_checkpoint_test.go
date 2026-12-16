package crayon

import (
	"path/filepath"
	"strings"
	"testing"
)

func requireCursorMatch(t *testing.T, context string, got, want Cursor) {
	t.Helper()
	if got.Language() != want.Language() {
		t.Fatalf("%s: cursor language = %v, want %v", context, name(got.Language()), name(want.Language()))
	}
	if got.Degraded() != want.Degraded() {
		t.Fatalf("%s: cursor degraded = %v, want %v", context, got.Degraded(), want.Degraded())
	}
	if !want.Degraded() && !got.Equal(want) {
		t.Fatalf("%s: restored cursor differs from saved cursor", context)
	}
}

func TestCursorIdentityAndDegradedStates(t *testing.T) {
	if !(Cursor{}).Equal(Cursor{}) {
		t.Fatal("zero cursors must compare equal")
	}

	goStart := NewScanner(goLang).Cursor()
	rustStart := NewScanner(rustLang).Cursor()
	if goStart.Language() != goLang || rustStart.Language() != rustLang {
		t.Fatal("cursor language identity was not captured")
	}
	if goStart.Equal(rustStart) {
		t.Fatal("fresh cursors from different languages must not compare equal")
	}

	crossLanguage := NewScanner(rustLang)
	crossLanguage.SetCursor(goStart)
	cursor := crossLanguage.Cursor()
	if !cursor.Degraded() {
		t.Fatal("cross-language restore was not marked degraded")
	}
	if cursor.Equal(cursor) {
		t.Fatal("degraded cursor must not compare equal, even to itself")
	}

	t.Run("nested comment saturation", func(t *testing.T) {
		s := NewScanner(rustLang)
		s.ScanLine(nil, strings.Repeat("/*", 8))
		cursor := s.Cursor()
		if !cursor.Degraded() {
			t.Fatal("saturated nested-comment depth was not marked degraded")
		}
		if cursor.Equal(cursor) {
			t.Fatal("saturated cursor compared equal to itself")
		}
	})

	t.Run("JSX return stack saturation", func(t *testing.T) {
		state := scanState(0).pushJSXFrame(0, 0, false).pushJSXFrame(1, 1, false)
		if !stateIsSaturated(state) {
			t.Fatal("a full JSX return stack must be treated as saturated")
		}
	})
}

func checkpointFixturePaths(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("testdata/sample.*")
	if err != nil {
		t.Fatalf("glob fixtures: %v", err)
	}
	const wantFixtures = 93
	if len(paths) != wantFixtures {
		t.Fatalf("found %d sample fixtures, want %d", len(paths), wantFixtures)
	}
	return paths
}

func TestCursorResumeEveryFixtureLine(t *testing.T) {
	for _, path := range checkpointFixturePaths(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			lines := loadFile(t, path)
			lang := Detect(path, "")
			if lang == nil {
				t.Fatalf("no language detected for %s", path)
			}

			full := NewIndexBuilderCap(lang, len(lines))
			for i, line := range lines {
				full.Add(line, i+1)
			}
			fullIndex := full.Build()
			fullFinal := full.Cursor()

			for split := 0; split <= len(lines); split++ {
				prefix := NewIndexBuilderCap(lang, split)
				for i := 0; i < split; i++ {
					prefix.Add(lines[i], i+1)
				}
				checkpoint := prefix.Cursor()

				resumed := NewIndexBuilderCap(lang, len(lines)-split)
				resumed.SetCursor(checkpoint)
				requireCursorMatch(t, "immediate restore", resumed.Cursor(), checkpoint)

				for i := split; i < len(lines); i++ {
					resumed.Add(lines[i], i+1)
					got := spansOf(resumed.Build().Line(i+1), lines[i])
					want := spansOf(fullIndex.Line(i+1), lines[i])
					if !equalTokens(got, want) {
						t.Fatalf("split %d, line %d: resumed tokens = %v, cold tokens = %v", split, i+1, got, want)
					}
				}

				requireCursorMatch(t, "final cursor", resumed.Cursor(), fullFinal)
			}
		})
	}
}

func TestCursorEmitAndSkipParity(t *testing.T) {
	for _, path := range checkpointFixturePaths(t) {
		t.Run(filepath.Base(path), func(t *testing.T) {
			lines := loadFile(t, path)
			lang := Detect(path, "")
			emitIdx, skipIdx := NewIndexBuilder(lang), NewIndexBuilder(lang)
			emitScan, skipScan := NewScanner(lang), NewScanner(lang)

			for i, line := range lines {
				lineNumber := i + 1
				emitIdx.Add(line, lineNumber)
				skipIdx.Skip(line)
				requireCursorMatch(t, "Add versus Skip", emitIdx.Cursor(), skipIdx.Cursor())

				emitScan.ScanLine(nil, line)
				skipScan.SkipLine(line)
				requireCursorMatch(t, "ScanLine versus SkipLine", emitScan.Cursor(), skipScan.Cursor())

				if skipIdx.Build().Line(lineNumber) != nil {
					t.Fatalf("line %d: Skip stored tokens", lineNumber)
				}
			}
		})
	}
}

func TestMatchUncommentedManyHiddenOpeners(t *testing.T) {
	var scriptEmbed *embedRule
	embeds := htmlLang.embeds()
	for i := range embeds {
		if embeds[i].Open == "<script" {
			scriptEmbed = &embeds[i]
			break
		}
	}
	if scriptEmbed == nil {
		t.Fatal("HTML script embed is missing")
	}

	const decoys = 1500
	tests := []struct {
		name string
		src  string
	}{
		{"comment", "<!-- " + strings.Repeat("<script> ", decoys) + "--><script>const x = 1</script>"},
		{"attributes", strings.Repeat(`<input placeholder="<script>"> `, decoys) + `<script type="text/typescript">const x = 1</script>`},
		{"CDATA", "<![CDATA[" + strings.Repeat("<script> ", decoys) + "]]><script>const x = 1</script>"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			picked, _, _, at, matched := scriptEmbed.matchUncommented(htmlLang, test.src, false, false, len(test.src))
			if !matched {
				t.Fatal("visible script opener was not found")
			}
			if want := strings.LastIndex(test.src, "<script"); at != want {
				t.Fatalf("matched opener at %d, want %d", at, want)
			}
			wantLang := javascriptLang
			if test.name == "attributes" {
				wantLang = typescriptLang
			}
			if picked != wantLang {
				t.Fatalf("picked language %v, want %v", name(picked), name(wantLang))
			}
		})
	}
}
