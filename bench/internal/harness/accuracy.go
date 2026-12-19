package harness

import (
	"fmt"
	"sort"
)

// CoarseCount is the number of coarse token classes.
const CoarseCount = int(Heading) + 1

// ConfusionCell aggregates mismatched non-whitespace bytes between the
// reference grid and one engine, keyed by coarse reference and engine classes.
type ConfusionCell struct {
	Engine int    `json:"engine"`
	Ref    string `json:"ref"`
	Got    string `json:"got"`
	Bytes  int    `json:"bytes"`
}

// MismatchSpan is one contiguous run of non-whitespace bytes where crayon's
// coarse class differs from the tree-sitter reference. Offsets are byte
// offsets into the normalized source and End is exclusive. Ref and Got are
// CoarseName values (the tree-sitter capture already mapped through
// FromTreeSitterCapture), not raw query capture names.
type MismatchSpan struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Bytes int    `json:"bytes"`
	Ref   string `json:"ref"`
	Got   string `json:"got"`
}

// topMismatchLimit is the number of longest mismatch spans retained per row.
const topMismatchLimit = 3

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

	// Reference colored-byte counts and per-engine non-Plain coverage/matches.
	// MatchedNonPlain is the true-positive count: ref != Plain and engine == ref
	// (which implies engine != Plain). EngineNonPlain is every non-Plain engine
	// byte, so EngineNonPlain - MatchedNonPlain is the false-positive set and
	// RefColoredBytes - MatchedNonPlain is the false-negative set for
	// precision/recall over colored bytes.
	RefColoredBytes int                  `json:"ref_colored_bytes"`
	ColoredPct      [EngineCount]float64 `json:"colored_pct"`      // 0..100; engine non-Plain bytes / nonws
	MatchedNonPlain [EngineCount]int     `json:"matched_nonplain"` // TP: ref non-Plain and engine == ref
	EngineNonPlain  [EngineCount]int     `json:"engine_nonplain"`  // all engine non-Plain bytes

	// PercentCoarse is agreement after Coarse.Fallback() folds classes whose
	// distinction queries/lexers commonly disagree on.
	PercentCoarse [EngineCount]float64 `json:"percent_coarse"`
	// TopMismatches holds the longest contiguous crayon-vs-reference mismatch
	// spans for this row, sorted by Bytes descending then Start ascending.
	TopMismatches []MismatchSpan `json:"top_mismatches,omitempty"`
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

	// Coverage and colored-byte precision/recall/F1. CoverageMean is the mean
	// of per-row ColoredPct over scored rows (unknown-language rows count 0,
	// matching Avg). RefCoverageMean is the mean reference query coverage.
	// Precision, Recall, F1, and the raw counts are micro-averaged over bytes
	// across scored rows; a zero denominator yields 0.
	RefCoverageMean  float64              `json:"ref_coverage_avg"`
	CoverageMean     [EngineCount]float64 `json:"colored_coverage_avg"`
	RefColoredBytes  int                  `json:"ref_colored_bytes"`
	MatchedNonPlain  [EngineCount]int     `json:"matched_nonplain"`
	EngineNonPlain   [EngineCount]int     `json:"engine_nonplain"`
	Precision        [EngineCount]float64 `json:"precision"`
	Recall           [EngineCount]float64 `json:"recall"`
	F1               [EngineCount]float64 `json:"f1"`
	AvgCoarse        [EngineCount]float64 `json:"avg_coarse"`
	HighCovAvgCoarse [EngineCount]float64 `json:"high_coverage_avg_coarse"`
}

// HighCoverageMin is the reference-query coverage threshold (percent of
// non-whitespace bytes colored by the tree-sitter query) used for the
// coverage-qualified summary. Sparse queries below this leave most tokens Plain,
// so their agreement scores are noisy evidence of lexer quality.
const HighCoverageMin = 50.0

// isWS reports whether b is excluded from the accuracy denominator.
func isWS(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

type confusionKey struct {
	engine int
	ref    Coarse
	got    Coarse
}

// ScoreRow scores one file. ok is false when tree-sitter has no grammar or
// highlight query for the file, in which case there is no reference to score.
func ScoreRow(f *File) (AccuracyRow, bool) {
	row, _, ok := scoreRow(f)
	return row, ok
}

// scoreRow is ScoreRow plus the row's confusion-pair byte counts.
func scoreRow(f *File) (AccuracyRow, map[confusionKey]int, bool) {
	ref, ok := treeSitterGrid(f)
	if !ok {
		return AccuracyRow{}, nil, false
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
	coarseHits := [EngineCount]int{}
	engineNonPlain := [EngineCount]int{}
	matchedNonPlain := [EngineCount]int{}
	var conf map[confusionKey]int

	var top []MismatchSpan
	var cur MismatchSpan
	curActive := false
	flushRun := func() {
		if curActive {
			top = insertMismatch(top, cur, topMismatchLimit)
			curActive = false
		}
	}

	for i := 0; i < len(f.Src); i++ {
		if isWS(f.Src[i]) {
			flushRun()
			continue
		}
		nonws++
		refClass := ref[i]
		refPlain := refClass == Plain
		if !refPlain {
			refColored++
		}
		for e := 0; e < EngineCount; e++ {
			if !known[e] {
				continue
			}
			got := grids[e][i]
			if got == refClass {
				hits[e]++
				if !refPlain {
					matchedNonPlain[e]++
				}
			} else if e != EngineTreeSitter {
				if conf == nil {
					conf = make(map[confusionKey]int)
				}
				conf[confusionKey{e, refClass, got}]++
			}
			if got != Plain {
				engineNonPlain[e]++
			}
			if got.Fallback() == refClass.Fallback() {
				coarseHits[e]++
			}
		}
		if known[EngineCrayon] {
			got := grids[EngineCrayon][i]
			if got != refClass {
				refName, gotName := refClass.CoarseName(), got.CoarseName()
				if curActive && cur.Ref == refName && cur.Got == gotName && cur.End == i {
					cur.End = i + 1
					cur.Bytes++
				} else {
					flushRun()
					cur = MismatchSpan{Start: i, End: i + 1, Bytes: 1, Ref: refName, Got: gotName}
					curActive = true
				}
			} else {
				flushRun()
			}
		}
	}
	flushRun()
	if nonws == 0 {
		return AccuracyRow{}, nil, false
	}
	row.NonWS = nonws
	row.RefColoredBytes = refColored
	row.RefPct = 100 * float64(refColored) / float64(nonws)
	for e := 0; e < EngineCount; e++ {
		row.Known[e] = known[e]
		row.MatchedNonPlain[e] = matchedNonPlain[e]
		row.EngineNonPlain[e] = engineNonPlain[e]
		if known[e] {
			row.Percent[e] = 100 * float64(hits[e]) / float64(nonws)
			row.PercentCoarse[e] = 100 * float64(coarseHits[e]) / float64(nonws)
			row.ColoredPct[e] = 100 * float64(engineNonPlain[e]) / float64(nonws)
		}
	}
	if len(top) > 0 {
		row.TopMismatches = top
	}
	return row, conf, true
}

// insertMismatch keeps top sorted by Bytes descending then Start ascending and
// truncated to limit, without allocating in the common no-replacement case.
func insertMismatch(top []MismatchSpan, span MismatchSpan, limit int) []MismatchSpan {
	if span.Bytes == 0 {
		return top
	}
	if len(top) >= limit {
		worst := top[len(top)-1]
		if span.Bytes < worst.Bytes || (span.Bytes == worst.Bytes && span.Start >= worst.Start) {
			return top
		}
	}
	top = append(top, span)
	for i := len(top) - 1; i > 0; i-- {
		a, b := top[i-1], top[i]
		if b.Bytes > a.Bytes || (b.Bytes == a.Bytes && b.Start < a.Start) {
			top[i-1], top[i] = b, a
			continue
		}
		break
	}
	if len(top) > limit {
		top = top[:limit]
	}
	return top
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
	var totals, highTotals, coarseTotals, highCoarseTotals, covTotals [EngineCount]float64
	var refCovTotal float64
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
		refCovTotal += r.RefPct
		sum.RefColoredBytes += r.RefColoredBytes
		for e := 0; e < EngineCount; e++ {
			totals[e] += r.Percent[e]
			coarseTotals[e] += r.PercentCoarse[e]
			covTotals[e] += r.ColoredPct[e]
			sum.MatchedNonPlain[e] += r.MatchedNonPlain[e]
			sum.EngineNonPlain[e] += r.EngineNonPlain[e]
			if high {
				highTotals[e] += r.Percent[e]
				highCoarseTotals[e] += r.PercentCoarse[e]
			}
			if r.Known[e] {
				sum.Known[e]++
			}
		}
	}
	if sum.Scored > 0 {
		sum.RefCoverageMean = refCovTotal / float64(sum.Scored)
		for e := 0; e < EngineCount; e++ {
			sum.Avg[e] = totals[e] / float64(sum.Scored)
			sum.AvgCoarse[e] = coarseTotals[e] / float64(sum.Scored)
			sum.CoverageMean[e] = covTotals[e] / float64(sum.Scored)
			sum.KnownPct[e] = 100 * float64(sum.Known[e]) / float64(sum.Scored)
			if sum.EngineNonPlain[e] > 0 {
				sum.Precision[e] = 100 * float64(sum.MatchedNonPlain[e]) / float64(sum.EngineNonPlain[e])
			}
			if sum.RefColoredBytes > 0 {
				sum.Recall[e] = 100 * float64(sum.MatchedNonPlain[e]) / float64(sum.RefColoredBytes)
			}
			if sum.Precision[e]+sum.Recall[e] > 0 {
				sum.F1[e] = 2 * sum.Precision[e] * sum.Recall[e] / (sum.Precision[e] + sum.Recall[e])
			}
		}
	}
	if sum.HighCovScored > 0 {
		for e := 0; e < EngineCount; e++ {
			sum.HighCovAvg[e] = highTotals[e] / float64(sum.HighCovScored)
			sum.HighCovAvgCoarse[e] = highCoarseTotals[e] / float64(sum.HighCovScored)
		}
	}
	return sum
}

// AccuracyReport is the full output of an accuracy run.
type AccuracyReport struct {
	Rows           []AccuracyRow     `json:"rows"`
	Summary        []AccuracySummary `json:"summary"`
	Confusion      []ConfusionCell   `json:"confusion"`
	SuiteConfusion []SuiteConfusion  `json:"suite_confusion,omitempty"`
}

// SuiteConfusion holds the confusion pairs for one suite.
type SuiteConfusion struct {
	Suite     string          `json:"suite"`
	Confusion []ConfusionCell `json:"confusion"`
}

// RunAccuracy scores all files and summarizes the standard suites. Files with
// no tree-sitter reference are kept out of Rows and counted in Summary.Files
// through the suite file list passed by the caller; see Report.Files.
func sortedConfusion(totals map[confusionKey]int) []ConfusionCell {
	out := []ConfusionCell{}
	for k, n := range totals {
		if n == 0 {
			continue
		}
		out = append(out, ConfusionCell{
			Engine: k.engine,
			Ref:    k.ref.CoarseName(),
			Got:    k.got.CoarseName(),
			Bytes:  n,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Bytes != b.Bytes {
			return a.Bytes > b.Bytes
		}
		if a.Engine != b.Engine {
			return a.Engine < b.Engine
		}
		if a.Ref != b.Ref {
			return a.Ref < b.Ref
		}
		return a.Got < b.Got
	})
	return out
}

func RunAccuracy(files []File) AccuracyReport {
	rep := AccuracyReport{Confusion: []ConfusionCell{}}
	confTotals := map[confusionKey]int{}
	suiteTotals := map[string]map[confusionKey]int{}
	for i := range files {
		row, conf, ok := scoreRow(&files[i])
		if !ok {
			continue
		}
		rep.Rows = append(rep.Rows, row)
		if len(conf) > 0 {
			st := suiteTotals[row.Suite]
			if st == nil {
				st = map[confusionKey]int{}
				suiteTotals[row.Suite] = st
			}
			for k, n := range conf {
				confTotals[k] += n
				st[k] += n
			}
		}
	}
	rep.Confusion = sortedConfusion(confTotals)
	for _, suite := range append(append([]string{}, Suites[:]...), "overall") {
		totals := suiteTotals[suite]
		if suite == "overall" {
			totals = map[confusionKey]int{}
			for _, sub := range []string{"main", "longtail"} {
				for k, n := range suiteTotals[sub] {
					totals[k] += n
				}
			}
		}
		if len(totals) == 0 {
			continue
		}
		rep.SuiteConfusion = append(rep.SuiteConfusion, SuiteConfusion{
			Suite:     suite,
			Confusion: sortedConfusion(totals),
		})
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
