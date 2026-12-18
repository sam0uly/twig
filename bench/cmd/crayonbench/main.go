// Command crayonbench compares the crayon, glint, chroma, and tree-sitter
// (gotreesitter) tokenizers on a fixed corpus. It reports per-line speed and
// heap allocations, per-byte agreement with tree-sitter highlight queries, and
// stripped binary size / retained heap footprints.
//
// Every engine is driven through its own public API. The mapping from each
// engine's token classes to the shared coarse classes is documented in
// internal/harness/coarse_map.go and README.md.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/alecthomas/chroma/v2"
	chromalexers "github.com/alecthomas/chroma/v2/lexers"
	"samouly.fun/twig/bench/internal/harness"
	"samouly.fun/twig/crayon"
	"tuios.dev/glint"
)

type meta struct {
	GoVersion  string            `json:"go_version"`
	GOMAXPROCS int               `json:"gomaxprocs"`
	Runs       int               `json:"runs,omitempty"`
	Time       string            `json:"time"`
	Deps       map[string]string `json:"deps"`
	Corpus     map[string]int    `json:"corpus_files"`
	Languages  map[string]int    `json:"languages"`
}

type report struct {
	Meta      meta                    `json:"meta"`
	Speed     *harness.SpeedReport    `json:"speed,omitempty"`
	Accuracy  *harness.AccuracyReport `json:"accuracy,omitempty"`
	Footprint *footprintReport        `json:"footprint,omitempty"`
}

type footprintReport struct {
	EmptyBytes int64            `json:"empty_bytes"`
	DeltaBytes map[string]int64 `json:"binary_delta_bytes"`
	HeapBytes  map[string]int64 `json:"retained_heap_bytes"`
}

func main() {
	mode := flag.String("mode", "all", "speed | accuracy | all | footprint | heap")
	corpus := flag.String("corpus", "testdata/corpus", "corpus root containing main/, longtail/, and overrides.json")
	speedSet := flag.String("speed-set", "main", "speed files: main | all")
	speedDir := flag.String("speed-dir", "", "directory of files for speed runs (overrides -speed-set)")
	accSet := flag.String("accuracy-set", "all", "accuracy suites: all | main | longtail | conformance | bench | upstream")
	upstreamDir := flag.String("upstream", "testdata/upstream", "pinned upstream corpus root")
	conformanceDir := flag.String("conformance", "testdata/conformance", "conformance fixtures root")
	runs := flag.Int("runs", 6, "median sample count for speed")
	target := flag.Duration("target", 120*time.Millisecond, "target time per median sample")
	jsonOut := flag.String("json", "", "write the JSON report to this file")
	engine := flag.String("engine", "", "engine for -mode heap")
	flag.Parse()

	runtime.GOMAXPROCS(1)

	if *mode == "heap" {
		n, err := measureHeap(*corpus, *engine)
		if err != nil {
			fatal(err)
		}
		fmt.Println(n)
		return
	}

	files, err := harness.LoadCorpus(*corpus)
	if err != nil {
		fatal(err)
	}
	extra, err := harness.LoadUpstream(*upstreamDir, *conformanceDir)
	if err != nil {
		fatal(err)
	}
	files = append(files, extra...)

	rep := report{Meta: buildMeta(files, *runs)}

	switch *mode {
	case "speed":
		speedFiles, err := selectSpeedFiles(*corpus, files, *speedSet, *speedDir)
		if err != nil {
			fatal(err)
		}
		sr := harness.RunSpeed(speedFiles, *runs, *target)
		rep.Speed = &sr
		printSpeed(sr, *runs, *target)
	case "accuracy":
		accFiles := selectAccuracyFiles(files, *accSet)
		ar := harness.RunAccuracy(accFiles)
		rep.Accuracy = &ar
		printAccuracy(ar)
	case "all":
		speedFiles, err := selectSpeedFiles(*corpus, files, *speedSet, *speedDir)
		if err != nil {
			fatal(err)
		}
		sr := harness.RunSpeed(speedFiles, *runs, *target)
		accFiles := selectAccuracyFiles(files, *accSet)
		ar := harness.RunAccuracy(accFiles)
		rep.Speed = &sr
		rep.Accuracy = &ar
		printSpeed(sr, *runs, *target)
		fmt.Println()
		printAccuracy(ar)
	case "footprint":
		fp, err := measureFootprint(*corpus)
		if err != nil {
			fatal(err)
		}
		rep.Footprint = fp
		printFootprint(fp)
	default:
		fatal(fmt.Errorf("unknown -mode %q", *mode))
	}

	printMeta(rep.Meta)

	if *jsonOut != "" {
		b, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			fatal(err)
		}
		if err := os.WriteFile(*jsonOut, b, 0o644); err != nil {
			fatal(err)
		}
		fmt.Printf("\nJSON report: %s\n", *jsonOut)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "crayonbench:", err)
	os.Exit(1)
}

func buildMeta(files []harness.File, runs int) meta {
	m := meta{
		GoVersion:  runtime.Version(),
		GOMAXPROCS: runtime.GOMAXPROCS(0),
		Runs:       runs,
		Time:       time.Now().UTC().Format(time.RFC3339),
		Deps:       map[string]string{},
		Corpus:     map[string]int{},
	}
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, d := range info.Deps {
			switch d.Path {
			case "samouly.fun/twig", "tuios.dev/glint", "github.com/alecthomas/chroma/v2", "github.com/odvcencio/gotreesitter":
				ver := d.Version
				if d.Replace != nil {
					ver = d.Replace.Version + " (replace " + d.Replace.Path + ")"
				}
				m.Deps[d.Path] = ver
			}
		}
	}
	for i := range files {
		m.Corpus[files[i].Suite]++
	}
	counts := harness.LanguageCounts()
	m.Languages = map[string]int{}
	for e, name := range harness.EngineNames {
		m.Languages[name] = counts[e]
	}
	return m
}

func selectSpeedFiles(corpusRoot string, all []harness.File, set, dir string) ([]harness.File, error) {
	_ = corpusRoot
	if dir != "" {
		return harness.LoadDir("custom", dir)
	}
	switch set {
	case "all":
		out := make([]harness.File, 0, len(all))
		for i := range all {
			if all[i].Suite != "upstream" {
				out = append(out, all[i])
			}
		}
		return out, nil
	case "main":
		return filterSuite(all, "main"), nil
	default:
		for _, s := range harness.Suites {
			if set == s {
				return filterSuite(all, s), nil
			}
		}
		return nil, fmt.Errorf("unknown -speed-set %q", set)
	}
}

func filterSuite(all []harness.File, suite string) []harness.File {
	out := make([]harness.File, 0, len(all))
	for i := range all {
		if all[i].Suite == suite {
			out = append(out, all[i])
		}
	}
	return out
}

func selectAccuracyFiles(all []harness.File, set string) []harness.File {
	if set == "all" {
		return all
	}
	return filterSuite(all, set)
}

func printSpeed(rep harness.SpeedReport, runs int, target time.Duration) {
	fmt.Printf("=== SPEED (ns per line; GOMAXPROCS=1, median of %d, %s samples, allocations per line) ===\n",
		runs, target)
	fmt.Printf("%-16s %5s %9s %9s %9s %12s %8s %8s %8s %8s\n",
		"File", "Lines", "crayon", "glint", "chroma", "tree-sitter", "crAlloc", "glAlloc", "chAlloc", "tsAlloc")
	for _, r := range rep.Rows {
		fmt.Printf("%-16s %5d %9s %9s %9s %12s %8s %8s %8s %8s\n",
			r.File, r.Lines,
			cell(r.NS[harness.EngineCrayon], r.Known[harness.EngineCrayon]),
			cell(r.NS[harness.EngineGlint], r.Known[harness.EngineGlint]),
			cell(r.NS[harness.EngineChroma], r.Known[harness.EngineChroma]),
			cell(r.NS[harness.EngineTreeSitter], r.Known[harness.EngineTreeSitter]),
			allocCell(r.Alloc[harness.EngineCrayon], r.Known[harness.EngineCrayon]),
			allocCell(r.Alloc[harness.EngineGlint], r.Known[harness.EngineGlint]),
			allocCell(r.Alloc[harness.EngineChroma], r.Known[harness.EngineChroma]),
			allocCell(r.Alloc[harness.EngineTreeSitter], r.Known[harness.EngineTreeSitter]))
	}
	fmt.Println("Geometric mean of (engine ns/line / crayon ns/line), files known to both; < 1 means engine faster:")
	for e := 1; e < harness.EngineCount; e++ {
		if rep.OverlapFiles[e] == 0 {
			fmt.Printf("  %-12s n/a\n", harness.EngineNames[e])
			continue
		}
		fmt.Printf("  %-12s %.2fx (%d files)\n", harness.EngineNames[e], rep.GeometricMeanRatio[e], rep.OverlapFiles[e])
	}
}

func cell(v float64, known bool) string {
	if !known {
		return "n/a"
	}
	return fmt.Sprintf("%.1f", v)
}

func allocCell(v float64, known bool) string {
	if !known {
		return "n/a"
	}
	return fmt.Sprintf("%.2f", v)
}

func prfCell(s harness.AccuracySummary, e int) string {
	return fmt.Sprintf("%.1f/%.1f/%.1f", s.Precision[e], s.Recall[e], s.F1[e])
}

func printAccuracy(rep harness.AccuracyReport) {
	fmt.Println("=== ACCURACY vs tree-sitter highlight queries (per-byte agreement over non-whitespace bytes) ===")
	fmt.Printf("%-10s %6s %7s %9s %9s %9s %11s\n", "Suite", "Files", "Scored", "crayon", "glint", "chroma", "known(c/g/ch/ts)")
	for _, s := range rep.Summary {
		fmt.Printf("%-10s %6d %7d %8.2f%% %8.2f%% %8.2f%% %5d/%d/%d/%d\n",
			s.Suite, s.Files, s.Scored,
			s.Avg[harness.EngineCrayon], s.Avg[harness.EngineGlint], s.Avg[harness.EngineChroma],
			s.Known[harness.EngineCrayon], s.Known[harness.EngineGlint],
			s.Known[harness.EngineChroma], s.Known[harness.EngineTreeSitter])
	}
	fmt.Println("(tree-sitter is the reference and therefore 100% by definition; only files with a gotreesitter grammar and highlight query are scored)")
	var highSuites []harness.AccuracySummary
	for _, s := range rep.Summary {
		if s.HighCovScored > 0 {
			highSuites = append(highSuites, s)
		}
	}
	if len(highSuites) > 0 {
		fmt.Printf("\nRows with reference query coverage >= %.0f%% (sparse-query rows excluded):\n", harness.HighCoverageMin)
		fmt.Printf("%-10s %6s %9s %9s %9s\n", "Suite", "Scored", "crayon", "glint", "chroma")
		for _, s := range highSuites {
			fmt.Printf("%-10s %6d %8.2f%% %8.2f%% %8.2f%%\n", s.Suite, s.HighCovScored,
				s.HighCovAvg[harness.EngineCrayon], s.HighCovAvg[harness.EngineGlint],
				s.HighCovAvg[harness.EngineChroma])
		}
	}
	fmt.Println("\nColored-byte coverage and precision/recall/F1 (mean colored coverage % per row; P/R/F1 micro-averaged over non-whitespace bytes; unknown languages count 0):")
	fmt.Printf("%-10s %6s %8s %8s %8s %8s %9s %-17s %-17s %-17s\n",
		"Suite", "Scored", "refCov%", "crCov%", "glCov%", "chCov%", "crCoarse%", "crayon P/R/F1", "glint P/R/F1", "chroma P/R/F1")
	for _, s := range rep.Summary {
		fmt.Printf("%-10s %6d %7.2f%% %7.2f%% %7.2f%% %7.2f%% %8.2f%% %-17s %-17s %-17s\n",
			s.Suite, s.Scored, s.RefCoverageMean,
			s.CoverageMean[harness.EngineCrayon], s.CoverageMean[harness.EngineGlint],
			s.CoverageMean[harness.EngineChroma], s.AvgCoarse[harness.EngineCrayon],
			prfCell(s, harness.EngineCrayon), prfCell(s, harness.EngineGlint), prfCell(s, harness.EngineChroma))
	}
	fmt.Println("Coarse rollup accuracy (AvgCoarse; Attribute folds into Directive, Builtin into Function):")
	fmt.Printf("%-10s %6s %9s %9s %9s\n", "Suite", "Scored", "crayon", "glint", "chroma")
	for _, s := range rep.Summary {
		fmt.Printf("%-10s %6d %8.2f%% %8.2f%% %8.2f%%\n",
			s.Suite, s.Scored,
			s.AvgCoarse[harness.EngineCrayon], s.AvgCoarse[harness.EngineGlint], s.AvgCoarse[harness.EngineChroma])
	}
	var crayonConf []harness.ConfusionCell
	for _, c := range rep.Confusion {
		if c.Engine == harness.EngineCrayon {
			crayonConf = append(crayonConf, c)
		}
	}
	if len(crayonConf) > 0 {
		total := 0
		for _, c := range crayonConf {
			total += c.Bytes
		}
		n := min(12, len(crayonConf))
		fmt.Printf("\nTop %d crayon-vs-reference confusion pairs (non-whitespace bytes where coarse classes differ):\n", n)
		fmt.Printf("%-14s -> %-14s %10s %7s\n", "ref", "crayon", "bytes", "share")
		for _, c := range crayonConf[:n] {
			share := 0.0
			if total > 0 {
				share = 100 * float64(c.Bytes) / float64(total)
			}
			fmt.Printf("%-14s -> %-14s %10d %6.1f%%\n", c.Ref, c.Got, c.Bytes, share)
		}
	}
	low := harness.SortRowsLowestFirst(rep.Rows)
	n := min(15, len(low))
	if n > 0 {
		fmt.Printf("\nLowest %d crayon scores:\n", n)
		for _, r := range low[:n] {
			fmt.Printf("  %-20s %-14s crayon=%5.1f%%  glint=%5s  chroma=%5s  ref=%4.1f%%\n",
				r.Lang, r.Suite+"/"+r.File, r.Percent[harness.EngineCrayon],
				harness.FormatPercent(r.Percent[harness.EngineGlint], r.Known[harness.EngineGlint]),
				harness.FormatPercent(r.Percent[harness.EngineChroma], r.Known[harness.EngineChroma]),
				r.RefPct)
		}
	}
	var thin []harness.AccuracyRow
	for _, r := range rep.Rows {
		if r.RefPct < 50 {
			thin = append(thin, r)
		}
	}
	if len(thin) > 0 {
		fmt.Println("\nFiles where the tree-sitter query colors under 50% of non-whitespace bytes (scores there mostly measure query sparsity):")
		for _, r := range thin {
			fmt.Printf("  %-14s %-18s ref=%4.1f%%\n", r.Lang, r.Suite+"/"+r.File, r.RefPct)
		}
	}
	counts := harness.LanguageCounts()
	fmt.Printf("\nLanguage registries: crayon=%d glint=%d chroma=%d tree-sitter(query-bearing grammars)=%d\n",
		counts[harness.EngineCrayon], counts[harness.EngineGlint], counts[harness.EngineChroma], counts[harness.EngineTreeSitter])
}

func printFootprint(rep *footprintReport) {
	fmt.Println("=== FOOTPRINT (stripped binary delta vs empty binary; retained heap after main suite) ===")
	names := []string{"crayon", "glint", "chroma", "tree-sitter"}
	for _, name := range names {
		delta, ok := rep.DeltaBytes[name]
		if !ok {
			continue
		}
		heap, hasHeap := rep.HeapBytes[name]
		heapStr := "n/a"
		if hasHeap {
			heapStr = fmt.Sprintf("%d B", heap)
		}
		fmt.Printf("  %-12s binary delta %7d B (%5d KB)   retained heap %s\n", name, delta, delta/1024, heapStr)
	}
	if rep.EmptyBytes > 0 {
		fmt.Printf("  (empty binary: %d B; build: go build -trimpath -ldflags=\"-s -w\")\n", rep.EmptyBytes)
	}
}

func printMeta(m meta) {
	fmt.Printf("\nmeta: go=%s gomaxprocs=%d corpus=%v\n", m.GoVersion, m.GOMAXPROCS, m.Corpus)
	keys := make([]string, 0, len(m.Deps))
	for k := range m.Deps {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"@"+m.Deps[k])
	}
	fmt.Printf("deps: %s\n", strings.Join(parts, " "))
}

// Probe sources for the footprint measurement. Each probe is a minimal program
// that imports exactly one engine and tokenizes a tiny Go snippet so the
// binary-size delta shows the engine's own footprint.
var probes = map[string]string{
	"empty": `package main
import "fmt"
func main() { fmt.Println("hi") }
`,
	"crayon": `package main
import (
	"fmt"
	"samouly.fun/twig/crayon"
)
func main() {
	l := crayon.Detect("a.go", "")
	fmt.Println(len(crayon.Tokenize(l, "x := 1")))
}
`,
	"glint": `package main
import (
	"fmt"
	"tuios.dev/glint"
)
func main() {
	l := glint.Detect("a.go", "")
	_, toks := l.Line(glint.State{}, "x := 1", nil)
	fmt.Println(len(toks))
}
`,
	"chroma": `package main
import (
	"fmt"
	"github.com/alecthomas/chroma/v2/lexers"
)
func main() {
	l := lexers.Match("a.go")
	it, _ := l.Tokenise(nil, "x := 1")
	fmt.Println(it().Value)
}
`,
	"tree-sitter": `package main
import (
	"fmt"
	"github.com/odvcencio/gotreesitter/grammars"
)
func main() {
	e := grammars.DetectLanguage("a.go")
	hl, err := e.NewHighlighter()
	if err != nil {
		panic(err)
	}
	fmt.Println(len(hl.Highlight([]byte("x := 1"))))
}
`,
}

func measureFootprint(corpusRoot string) (*footprintReport, error) {
	wd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	tmp, err := os.MkdirTemp(wd, ".footprint-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	probeDir := filepath.Join(tmp, "probes")
	binDir := filepath.Join(tmp, "bins")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(probes))
	for name := range probes {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		dir := filepath.Join(probeDir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(probes[name]), 0o644); err != nil {
			return nil, err
		}
	}
	sizes := map[string]int64{}
	for _, name := range names {
		rel, err := filepath.Rel(wd, filepath.Join(probeDir, name))
		if err != nil {
			return nil, err
		}
		out := filepath.Join(binDir, name+".bin")
		cmd := exec.Command("go", "build", "-trimpath", "-ldflags=-s -w", "-o", out, "./"+filepath.ToSlash(rel))
		cmd.Dir = wd
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("build %s probe: %w\n%s", name, err, msg)
		}
		fi, err := os.Stat(out)
		if err != nil {
			return nil, err
		}
		sizes[name] = fi.Size()
	}
	rep := &footprintReport{
		EmptyBytes: sizes["empty"],
		DeltaBytes: map[string]int64{},
		HeapBytes:  map[string]int64{},
	}
	for _, name := range []string{"crayon", "glint", "chroma", "tree-sitter"} {
		if sz, ok := sizes[name]; ok {
			rep.DeltaBytes[name] = sz - sizes["empty"]
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"crayon", "glint", "chroma"} {
		cmd := exec.Command(exe, "-mode", "heap", "-engine", name, "-corpus", corpusRoot)
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("heap probe %s: %w", name, err)
		}
		var v int64
		if _, err := fmt.Sscan(strings.TrimSpace(string(out)), &v); err != nil {
			return nil, fmt.Errorf("heap probe %s output %q: %w", name, out, err)
		}
		rep.HeapBytes[name] = v
	}
	return rep, nil
}

// measureHeap runs one engine over the main suite in a fresh process and
// prints the retained heap delta in bytes after GC and FreeOSMemory. The
// caller keeps the corpus files alive with runtime.KeepAlive so the number
// reflects what the engine itself keeps, not the input strings.
func measureHeap(corpusRoot, engine string) (uint64, error) {
	files, err := harness.LoadDir("main", filepath.Join(corpusRoot, "main"))
	if err != nil {
		return 0, err
	}
	runtime.GC()
	debug.FreeOSMemory()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)

	switch engine {
	case "crayon":
		buf := make([]crayon.Span, 0, 128)
		for i := range files {
			f := &files[i]
			l := crayon.Detect(f.Path, f.FirstLine)
			if l == nil {
				continue
			}
			sc := crayon.NewScanner(l)
			for _, ln := range f.Lines {
				buf = sc.ScanLine(buf[:0], ln)
			}
		}
		_ = buf
	case "glint":
		buf := make([]glint.Token, 0, 128)
		for i := range files {
			f := &files[i]
			l := glint.Detect(f.Path, f.FirstLine)
			if l == 0 {
				return 0, errors.New("glint did not detect " + f.Name)
			}
			var st glint.State
			for _, ln := range f.Lines {
				st, buf = l.Line(st, ln, buf[:0])
			}
		}
		_ = buf
	case "chroma":
		var n int
		for i := range files {
			f := &files[i]
			l := chromalexers.Match(filepath.Base(f.Path))
			if l == nil {
				continue
			}
			it, err := chroma.Coalesce(l).Tokenise(nil, f.Src)
			if err != nil {
				return 0, err
			}
			for t := it(); t != chroma.EOF; t = it() {
				n += len(t.Value)
			}
		}
		_ = n
	default:
		return 0, fmt.Errorf("unknown heap engine %q", engine)
	}

	runtime.GC()
	debug.FreeOSMemory()
	runtime.GC()
	runtime.ReadMemStats(&after)
	var delta uint64
	if after.HeapAlloc > before.HeapAlloc {
		delta = after.HeapAlloc - before.HeapAlloc
	}
	runtime.KeepAlive(files)
	return delta, nil
}
