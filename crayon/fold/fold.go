// Package fold provides opt-in lexical folding regions and a structural
// outline/breadcrumb/sticky-scroll API built on crayon tokens and bracket
// analysis.
//
// All line numbers are zero-based and regions use inclusive StartLine and
// EndLine values (StartLine <= EndLine). The package is intentionally
// heuristic and allocates only for the document being analyzed.
package fold

import (
	"sort"
	"strings"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/brackets"
)

// RegionKind identifies what kind of construct a fold region covers.
type RegionKind uint8

const (
	// RegionBlock is a multi-line brace-delimited block matched by brackets.
	RegionBlock RegionKind = iota
	// RegionComment is a multi-line block comment.
	RegionComment
	// RegionFence is a Markdown fenced code block, including its delimiters.
	RegionFence
	// RegionSection is a Markdown heading section (heading line through the
	// line before the next heading of the same or shallower level).
	RegionSection
)

// String returns the human-readable name of k.
func (k RegionKind) String() string {
	switch k {
	case RegionBlock:
		return "block"
	case RegionComment:
		return "comment"
	case RegionFence:
		return "fence"
	case RegionSection:
		return "section"
	}
	return "unknown"
}

// Region is one multi-line foldable range. StartLine and EndLine are
// zero-based inclusive line numbers, so EndLine > StartLine for every region
// returned by [Analyze].
type Region struct {
	StartLine int
	EndLine   int
	Kind      RegionKind
}

// Analyze returns all multi-line fold regions for src in lang. It combines:
//   - curly-brace pairs from [brackets.Analyze] that span multiple lines;
//   - block comments detected by tracking crayon scanner state across lines;
//   - for Markdown, fenced code blocks and heading sections.
//
// Regions are ordered by StartLine ascending, then EndLine descending (outer
// regions before nested ones), then Kind ascending. Nil lang or empty src
// returns nil.
func Analyze(lang *crayon.Language, src string) []Region {
	if lang == nil || src == "" {
		return nil
	}
	lines := sourceLines(src)
	if len(lines) == 0 {
		return nil
	}
	var regions []Region

	br := brackets.Analyze(lang, src)
	for _, pair := range br.Pairs {
		if pair.Kind == brackets.Curly && pair.Close.Line > pair.Open.Line {
			regions = append(regions, Region{
				StartLine: pair.Open.Line,
				EndLine:   pair.Close.Line,
				Kind:      RegionBlock,
			})
		}
	}

	regions = append(regions, blockCommentRegions(lang, lines)...)

	if lang.Name() == "markdown" {
		regions = append(regions, markdownRegions(lines)...)
	}

	sort.SliceStable(regions, func(i, j int) bool {
		if regions[i].StartLine != regions[j].StartLine {
			return regions[i].StartLine < regions[j].StartLine
		}
		if regions[i].EndLine != regions[j].EndLine {
			return regions[i].EndLine > regions[j].EndLine
		}
		return regions[i].Kind < regions[j].Kind
	})
	if len(regions) == 0 {
		return nil
	}
	return regions
}

// blockCommentRegions tracks scanner state across lines and records each
// maximal multi-line block comment span. Using the scanner's carried block
// state distinguishes a real multi-line block comment from adjacent line
// comments, which can look identical in token spans alone.
func blockCommentRegions(lang *crayon.Language, lines []string) []Region {
	scanner := crayon.NewScanner(lang)
	if scanner == nil {
		return nil
	}
	var regions []Region
	start := -1
	for i, line := range lines {
		scanner.SkipLine(line)
		st := scanner.StateInfo()
		inBlock := st.Block || st.BlockAlt || st.BlockDepth > 0
		if inBlock {
			if start < 0 {
				start = i
			}
			continue
		}
		if start >= 0 {
			regions = append(regions, Region{StartLine: start, EndLine: i, Kind: RegionComment})
			start = -1
		}
	}
	if start >= 0 {
		regions = append(regions, Region{
			StartLine: start,
			EndLine:   len(lines) - 1,
			Kind:      RegionComment,
		})
	}
	return regions
}

func markdownRegions(lines []string) []Region {
	type headingPos struct {
		line  int
		level int
	}
	var regions []Region
	var headings []headingPos

	inFence := false
	var fenceCh byte
	var fenceRun, fenceStart int
	for i, line := range lines {
		if inFence {
			if markdownFenceCloses(line, fenceCh, fenceRun) {
				regions = append(regions, Region{StartLine: fenceStart, EndLine: i, Kind: RegionFence})
				inFence = false
			}
			continue
		}
		if ch, run, ok := markdownFenceOpen(line); ok {
			inFence, fenceCh, fenceRun, fenceStart = true, ch, run, i
			continue
		}
		if level, ok := markdownHeadingLevel(line); ok {
			headings = append(headings, headingPos{line: i, level: level})
		}
	}
	if inFence {
		regions = append(regions, Region{StartLine: fenceStart, EndLine: len(lines) - 1, Kind: RegionFence})
	}

	for idx, h := range headings {
		end := len(lines) - 1
		for j := idx + 1; j < len(headings); j++ {
			if headings[j].level <= h.level {
				end = headings[j].line - 1
				break
			}
		}
		if end > h.line {
			regions = append(regions, Region{StartLine: h.line, EndLine: end, Kind: RegionSection})
		}
	}
	return regions
}

func markdownHeadingLevel(line string) (int, bool) {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	start := i
	for i < len(line) && line[i] == '#' {
		i++
	}
	level := i - start
	if level < 1 || level > 6 {
		return 0, false
	}
	if i < len(line) && line[i] != ' ' && line[i] != '\t' {
		return 0, false
	}
	return level, true
}

func markdownHeadingText(line string, level int) string {
	i := 0
	for i < len(line) && i < 3 && line[i] == ' ' {
		i++
	}
	i += level
	if i > len(line) {
		return ""
	}
	text := strings.TrimSpace(line[i:])
	text = strings.TrimRight(text, "#")
	return strings.TrimSpace(text)
}

func markdownFenceOpen(line string) (ch byte, run int, ok bool) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	if i >= len(line) || (line[i] != '`' && line[i] != '~') {
		return 0, 0, false
	}
	ch = line[i]
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	if j-i < 3 {
		return 0, 0, false
	}
	if ch == '`' && strings.IndexByte(line[j:], '`') >= 0 {
		return 0, 0, false
	}
	return ch, j - i, true
}

func markdownFenceCloses(line string, ch byte, minRun int) bool {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	j := i
	for j < len(line) && line[j] == ch {
		j++
	}
	if j-i < minRun {
		return false
	}
	return strings.TrimSpace(line[j:]) == ""
}

func sourceLines(src string) []string {
	trimmed := strings.TrimSuffix(src, "\n")
	lines := strings.Split(trimmed, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}
