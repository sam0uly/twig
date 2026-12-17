package harness

import (
	"fmt"
	"sort"
)

// AccuracyRow is the per-file accuracy of each tokenizer against tree-sitter's
// highlight query. Percentages are over non-whitespace bytes; white space
// (space, tab, LF, CR) is ignored on both sides.
type AccuracyRow struct {
	Suite   string               `json:"suite"`
	File    string               `json:"file"`
	Lang    string               `json:"lang"`
	Bytes   int                  `json:"bytes"`
	NonWS   int                  `json:"nonws"`
	RefPct  float64              `json:"ref_nonplain_pct"` // non-whitespace bytes the reference colors
	Percent [EngineCount]float64 `json:"percent"`          // 0..100; tree-sitter is 100 by definition
	Known   [EngineCount]bool    `json:"known"`            // engine recognized the language
}

// AccuracySummary aggregates one suite: mean percentage per engine over rows
// where tree-sitter produced a highlight grid, plus engine coverage.
type AccuracySummary struct {
	Suite         string               `json:"suite"`
	Files         int                  `json:"files"`
	Scored        int                  `json:"scored"`
	Avg           [EngineCount]float64 `json:"avg"`
	Known         [EngineCount]int     `json:"known"`
	KnownPct      [EngineCount]float64 `json:"known_pct"`
	HighCovScored int                  `json:"high_coverage_scored"`
	HighCovAvg    [EngineCount]float64 `json:"high_coverage_avg"`
}

// HighCoverageMin is the reference-query coverage threshold (percent of
// non-whitespace bytes colored by the tree-sitter query) used for the
// coverage-qualified summary. Sparse queries below this leave most tokens Plain,
// so their agreement scores are noisy evidence of lexer quality.
const HighCoverageMin = 50.0

// isWS reports whether b is excluded from the accuracy denominator.
func isWS(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

// ScoreRow scores one file. ok is false when tree-sitter has no grammar or
// highlight query for the file, in which case there is no reference to score.
func ScoreRow(f *File) (AccuracyRow, bool) {
	ref, ok := treeSitterGrid(f)
	if !ok {
		return AccuracyRow{}, false
	}
	row := AccuracyRow{
		Suite: f.Suite,
		File:  f.Name,
		Lang:  treeSitterLangName(f),
		Bytes: len(f.Src),
	}
	grids := [EngineCount][]Coarse{}
	known := [EngineCount]bool{}
	for e := 0; e < EngineCount; e++ {
		if e == EngineTreeSitter {
			grids[e], known[e] = ref, true
			continue
		}
		grids[e], known[e] = Grid(e, f)
	}
	nonws, refColored := 0, 0
	hits := [EngineCount]int{}
	for i := 0; i < len(f.Src); i++ {
		if isWS(f.Src[i]) {
			continue
		}
		nonws++
		if ref[i] != Plain {
			refColored++
		}
		for e := 0; e < EngineCount; e++ {
			if known[e] && grids[e][i] == ref[i] {
				hits[e]++
			}
		}
	}
	if nonws == 0 {
		return AccuracyRow{}, false
	}
	row.NonWS = nonws
	row.RefPct = 100 * float64(refColored) / float64(nonws)
	for e := 0; e < EngineCount; e++ {
		row.Known[e] = known[e]
		if known[e] {
			row.Percent[e] = 100 * float64(hits[e]) / float64(nonws)
		}
	}
	return row, true
}

// treeSitterLangName returns the language label for the row: the manifest
// language name when present, otherwise the grammar name, otherwise the file.
func treeSitterLangName(f *File) string {
	if f.Lang != "" {
		return f.Lang
	}
	if e := tsEntryFor(f); e != nil {
		return e.Name
	}
	return f.Name
}

// Summarize aggregates scored rows for one suite. Files with no tree-sitter
// reference are reported in Files but not in Scored.
func Summarize(suite string, rows []AccuracyRow, totalFiles int) AccuracySummary {
	sum := AccuracySummary{Suite: suite, Files: totalFiles}
	var totals, highTotals [EngineCount]float64
	for i := range rows {
		r := &rows[i]
		if r.NonWS == 0 {
			continue
		}
		sum.Scored++
		high := r.RefPct >= HighCoverageMin
		if high {
			sum.HighCovScored++
		}
		for e := 0; e < EngineCount; e++ {
			totals[e] += r.Percent[e]
			if high {
				highTotals[e] += r.Percent[e]
			}
			if r.Known[e] {
				sum.Known[e]++
			}
		}
	}
	if sum.Scored > 0 {
		for e := 0; e < EngineCount; e++ {
			sum.Avg[e] = totals[e] / float64(sum.Scored)
			sum.KnownPct[e] = 100 * float64(sum.Known[e]) / float64(sum.Scored)
		}
	}
	if sum.HighCovScored > 0 {
		for e := 0; e < EngineCount; e++ {
			sum.HighCovAvg[e] = highTotals[e] / float64(sum.HighCovScored)
		}
	}
	return sum
}

// AccuracyReport is the full output of an accuracy run.
type AccuracyReport struct {
	Rows    []AccuracyRow     `json:"rows"`
	Summary []AccuracySummary `json:"summary"`
}

// RunAccuracy scores all files and summarizes the standard suites. Files with
// no tree-sitter reference are kept out of Rows and counted in Summary.Files
// through the suite file list passed by the caller; see Report.Files.
func RunAccuracy(files []File) AccuracyReport {
	rep := AccuracyReport{}
	for i := range files {
		row, ok := ScoreRow(&files[i])
		if ok {
			rep.Rows = append(rep.Rows, row)
		}
	}
	for _, suite := range Suites {
		total := suiteFileCount(files, suite)
		if total == 0 {
			continue
		}
		var rows []AccuracyRow
		for _, r := range rep.Rows {
			if r.Suite == suite {
				rows = append(rows, r)
			}
		}
		rep.Summary = append(rep.Summary, Summarize(suite, rows, total))
	}
	// Overall combines main and longtail, the original 87-language corpus.
	var combined []AccuracyRow
	for _, r := range rep.Rows {
		if r.Suite == "main" || r.Suite == "longtail" {
			combined = append(combined, r)
		}
	}
	if len(combined) > 0 {
		total := suiteFileCount(files, "main") + suiteFileCount(files, "longtail")
		rep.Summary = append(rep.Summary, Summarize("overall", combined, total))
	}
	return rep
}

func suiteFileCount(files []File, suite string) int {
	n := 0
	for i := range files {
		if files[i].Suite == suite {
			n++
		}
	}
	return n
}

// SortRowsLowestFirst returns rows ordered by crayon accuracy ascending.
func SortRowsLowestFirst(rows []AccuracyRow) []AccuracyRow {
	out := append([]AccuracyRow(nil), rows...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Percent[EngineCrayon] != out[j].Percent[EngineCrayon] {
			return out[i].Percent[EngineCrayon] < out[j].Percent[EngineCrayon]
		}
		return out[i].File < out[j].File
	})
	return out
}

// FormatPercent renders a percent with one decimal or "n/a" when the engine
// does not know the language.
func FormatPercent(v float64, known bool) string {
	if !known {
		return "n/a"
	}
	return fmt.Sprintf("%.1f", v)
}
