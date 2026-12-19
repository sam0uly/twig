package crayon

import (
	"sort"
	"strings"
)

// StateInfo is a readable, point-in-time description of a [Scanner] or
// [Cursor] at a line boundary. Fields describe the innermost active lexical
// context (the top embedded frame when [StateInfo.EmbedDepth] is non-zero,
// otherwise the host language). [StateInfo.OpenDelimiters] sums open
// constructs across the host and every embedded frame.
type StateInfo struct {
	// Degraded reports whether the scanner overflowed a bounded table or
	// saturated a packed counter and can no longer guarantee exact state.
	Degraded bool

	// Block reports whether a block comment is open. BlockAlt reports the
	// secondary block comment (such as D's /+ +/). BlockDepth is the nested
	// block-comment depth (at least one while Block or BlockAlt is true).
	// BlockDoc reports whether the open block comment is a documentation
	// comment.
	Block      bool
	BlockAlt   bool
	BlockDepth int
	BlockDoc   bool

	// String reports whether a quoted or raw string is open. Raw reports a raw
	// string (or Lua leveled block comment). Triple reports a triple-quoted
	// string. Interp reports that the open string carries interpolation, and
	// InterpKind names the interpolation syntax when it can be determined.
	// QuoteRule is the one-based string rule index of an open non-raw string
	// (zero when none), and Quote is that rule's delimiter byte.
	String     bool
	Raw        bool
	RawKind    string
	Triple     bool
	Interp     bool
	InterpKind string
	QuoteRule  int
	Quote      byte

	// Heredoc reports whether a here-document is open, and HeredocCount is the
	// number of queued here-documents in the active context.
	Heredoc      bool
	HeredocCount int

	// Preproc reports whether a preprocessor or continuation line remains open.
	// Expr reports the expression-start hint carried by the scanner.
	Preproc bool
	Expr    bool

	// Tag reports whether a markup tag is open. JSXMode is the raw JSX mode
	// (0 js, 1 tag, 2 children, 3 expr), JSXModeName is its readable name,
	// and JSXDepth/JSXBrace report the open JSX element and expression-brace
	// depths.
	Tag         bool
	JSXMode     int
	JSXModeName string
	JSXDepth    int
	JSXBrace    int

	// EmbedDepth is the number of open embedded language regions (0, 1, or 2).
	// EmbedOverflow reports an attempt to nest past the scanner's embed stack.
	// EmbedLanguages lists the canonical language names of the open embed
	// frames from outermost to innermost; an unknown fence language is "".
	EmbedDepth     int
	EmbedOverflow  bool
	EmbedLanguages []string

	// OpenDelimiters is the number of open multi-line delimiters carried across
	// the line boundary: block comments, open strings (including raw strings),
	// heredocs, and embedded regions, summed over the host and all embed frames.
	OpenDelimiters int
}

// StateInfo returns a readable snapshot of the scanner state at the current
// line boundary. A nil scanner returns the zero StateInfo.
func (s *Scanner) StateInfo() StateInfo {
	if s == nil {
		return StateInfo{}
	}
	activeState := s.st
	activeHD := s.hd
	if s.in.depth > 0 {
		f := &s.in.frames[int(s.in.depth)-1]
		activeState = f.state
		activeHD = f.hd
	}
	return newStateInfo(s.lang, activeState, s.st, activeHD, s.hd, &s.in, s.degraded)
}

// StateInfo returns a readable snapshot of the state captured by c. The zero
// Cursor returns the zero StateInfo.
func (c Cursor) StateInfo() StateInfo {
	if c.lang == nil && c.state == 0 && !c.degraded && c.embed.depth == 0 && c.hd == nil {
		return StateInfo{}
	}
	in := c.embed
	activeState := c.state
	activeHD := c.hd
	if in.depth > 0 {
		f := &in.frames[int(in.depth)-1]
		activeState = f.state
		activeHD = f.hd
	}
	return newStateInfo(c.lang, activeState, c.state, activeHD, c.hd, &in, c.degraded)
}

func newStateInfo(lang *Language, active, host scanState, activeHD, hostHD *heredocSet, in *embedStack, degraded bool) StateInfo {
	info := StateInfo{Degraded: degraded}

	info.Block = active.inBlock()
	info.BlockAlt = active.inBlockAlt()
	if info.Block || info.BlockAlt {
		info.BlockDepth = active.cDepth()
		if info.BlockDepth < 1 {
			info.BlockDepth = 1
		}
		info.BlockDoc = active.doc()
	}

	info.String = active.inString()
	info.Raw = active.raw()
	info.Triple = active.triple()
	if info.Raw {
		info.RawKind = rawKindName(rawKind(active.rule()))
	}
	if info.String {
		info.Interp = active.isInterp()
		if info.Interp {
			info.InterpKind = interpKindOf(lang, active)
		}
		if !info.Raw && lang != nil {
			ruleIdx := active.rule()
			rules := lang.stringRules()
			if ruleIdx >= 1 && ruleIdx <= len(rules) {
				info.QuoteRule = ruleIdx
				info.Quote = rules[ruleIdx-1].Quote
			}
		}
	}

	info.HeredocCount = heredocCount(activeHD)
	info.Heredoc = active.inHeredoc() || info.HeredocCount > 0
	info.Preproc = active&statePreproc != 0
	info.Expr = active&stateExpr != 0

	info.Tag = active.inTag()
	info.JSXMode = active.mode()
	info.JSXModeName = jsxModeName(info.JSXMode)
	info.JSXDepth = active.depth()
	info.JSXBrace = active.brace()

	if in != nil {
		info.EmbedDepth = int(in.depth)
		info.EmbedOverflow = in.overflow
		if in.depth > 0 {
			info.EmbedLanguages = make([]string, int(in.depth))
			for k := 0; k < int(in.depth); k++ {
				info.EmbedLanguages[k] = in.frames[k].lang.Name()
			}
		}
	}

	info.OpenDelimiters = countOpenDelimiters(host, hostHD)
	if in != nil {
		for k := 0; k < int(in.depth); k++ {
			f := &in.frames[k]
			info.OpenDelimiters += countOpenDelimiters(f.state, f.hd)
		}
		info.OpenDelimiters += int(in.depth)
	}
	return info
}

func heredocCount(h *heredocSet) int {
	if h == nil {
		return 0
	}
	return int(h.n)
}

func countOpenDelimiters(st scanState, hd *heredocSet) int {
	n := 0
	if st.inBlock() || st.inBlockAlt() {
		n++
	}
	if st.inString() || st.raw() {
		n++
	}
	if st.inHeredoc() || (hd != nil && hd.n > 0) {
		if hd != nil && hd.n > 0 {
			n += int(hd.n)
		} else {
			n++
		}
	}
	return n
}

func jsxModeName(mode int) string {
	switch mode {
	case modeJS:
		return "js"
	case modeTag:
		return "tag"
	case modeChildren:
		return "children"
	case modeExpr:
		return "expr"
	}
	return "unknown"
}

func rawKindName(kind rawKind) string {
	switch kind {
	case rawRust:
		return "rust"
	case rawSwift:
		return "swift"
	case rawSwiftMulti:
		return "swift-multiline"
	case rawCSharpVerbatim:
		return "csharp-verbatim"
	case rawCSharpRaw:
		return "csharp-raw"
	case rawLua:
		return "lua"
	case rawCpp:
		return "cpp"
	case rawPython:
		return "python"
	case rawSQLDollar:
		return "sql-dollar"
	case rawNim:
		return "nim"
	case rawShellAnsiC:
		return "shell-ansi-c"
	case rawSingleVerbatim:
		return "verbatim"
	}
	return ""
}

func interpKindName(kind interpKind) string {
	switch kind {
	case interpDollarBrace:
		return "dollar-brace"
	case interpDollarVar:
		return "dollar-var"
	case interpShell:
		return "shell"
	case interpHashBrace:
		return "hash-brace"
	case interpBrace:
		return "brace"
	case interpBackslash:
		return "backslash"
	case interpBraceLuau:
		return "brace-luau"
	case interpNuParen:
		return "nu-paren"
	}
	return ""
}

func interpKindOf(lang *Language, st scanState) string {
	if st.raw() {
		switch rawKind(st.rule()) {
		case rawPython, rawCSharpVerbatim, rawCSharpRaw:
			return "brace"
		case rawShellAnsiC:
			return "shell"
		}
		return ""
	}
	if lang != nil {
		ruleIdx := st.rule()
		rules := lang.stringRules()
		if ruleIdx >= 1 && ruleIdx <= len(rules) {
			if name := interpKindName(rules[ruleIdx-1].Interp); name != "" {
				return name
			}
		}
		// Languages such as Python and C# mark interpolated strings with the
		// carried state flag rather than a rule-level Interp kind; both use
		// brace-delimited expression interpolation.
		if lang == pythonLang || lang == csharpLang {
			return "brace"
		}
	}
	return ""
}

// DetectionCandidate is one ranked language hypothesis returned by
// [DetectCandidates]. Higher scores are stronger; Reason describes the
// evidence that produced the candidate (for example "exact filename",
// "extension", "shebang", "content", "fence tag", or "alias").
type DetectionCandidate struct {
	Language *Language
	Score    int
	Reason   string
}

// Detection candidate reasons and weights. Exact filename matches always rank
// first, followed by filename conventions, extension/content disambiguation,
// plain extensions, shebangs, content markers, fence tags, and aliases.
const (
	scoreExactFilename = 100
	scoreFilenameConv  = 99
	scoreContentDisamb = 95
	scoreExtensionLine = 91
	scoreExtension     = 90
	scoreShebang       = 80
	scoreContent       = 70
	scoreFenceTag      = 60
	scoreAlias         = 50
)

// DetectCandidates returns deterministic, ranked language candidates for path
// and leading source text head. It consults exact filename and prefix
// conventions, file extensions, first-line shebang/content/modeline heuristics
// (via [Detect] and [DetectContent]), a leading Markdown-style fence tag, and
// canonical name/alias lookups. Each language appears at most once with its
// strongest evidence; exact filename matches rank first, ties are ordered by
// canonical language name. It returns nil when no evidence matches.
func DetectCandidates(path, head string) []DetectionCandidate {
	firstLine := head
	if nl := strIndexByte(head, '\n'); nl >= 0 {
		firstLine = head[:nl]
	}
	if len(firstLine) > 0 && firstLine[len(firstLine)-1] == '\r' {
		firstLine = firstLine[:len(firstLine)-1]
	}

	base := detectCandidateBase(path)
	var extLang *Language
	if base != "" {
		dot := -1
		for i := len(base) - 1; i >= 0; i-- {
			if base[i] == '.' {
				dot = i
				break
			}
		}
		if dot >= 0 {
			ext := base[dot+1:]
			if ext != "" {
				extLang = lookupSortedDetect(detectExtBlob, detectExtTab[:], ext)
			}
		}
	}

	var out []DetectionCandidate
	seen := make(map[*Language]int, 4)
	add := func(l *Language, score int, reason string) {
		if l == nil {
			return
		}
		if idx, ok := seen[l]; ok {
			if score > out[idx].Score {
				out[idx].Score = score
				out[idx].Reason = reason
			}
			return
		}
		seen[l] = len(out)
		out = append(out, DetectionCandidate{Language: l, Score: score, Reason: reason})
	}

	if base != "" {
		if l := lookupSortedDetect(detectFileBlob, detectFileTab[:], base); l != nil {
			add(l, scoreExactFilename, "exact filename")
		}
		lower := lowerASCIIString(base)
		switch {
		case strings.HasPrefix(lower, "dockerfile."), strings.HasPrefix(lower, "containerfile."):
			add(dockerfileLang, scoreFilenameConv, "filename convention")
		case strings.HasPrefix(lower, ".env."):
			add(shellLang, scoreFilenameConv, "filename convention")
		case strings.HasPrefix(lower, "makefile."):
			add(makefileLang, scoreFilenameConv, "filename convention")
		}
		if extLang != nil {
			add(extLang, scoreExtension, "extension")
			if firstLine != "" {
				if dot := lastDotIndex(base); dot >= 0 {
					if dl := disambiguateFirstLine(extLang, base[dot:], firstLine); dl != nil && dl != extLang {
						add(dl, scoreExtensionLine, "extension disambiguated by first line")
					}
				}
			}
		}
	}

	if lang := DetectContent(path, head); lang != nil {
		switch {
		case extLang == nil:
			add(lang, scoreContent, "content")
		case lang != extLang:
			add(lang, scoreContentDisamb, "content disambiguation")
		}
	}

	if len(firstLine) >= 2 && firstLine[0] == '#' && firstLine[1] == '!' {
		if l := shebang(firstLine); l != nil {
			add(l, scoreShebang, "shebang")
		} else if l := detectFirstLine(firstLine); l != nil {
			add(l, scoreContent, "first line")
		}
	} else if firstLine != "" {
		if l := detectFirstLine(firstLine); l != nil {
			add(l, scoreContent, "content")
		}
	}

	if tagLang := detectionFenceLanguage(head); tagLang != nil {
		add(tagLang, scoreFenceTag, "fence tag")
	}
	if base != "" && !strings.ContainsAny(base, "/\\") {
		if l := Lookup(base); l != nil {
			add(l, scoreAlias, "alias")
		}
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if ni, nj := out[i].Language.Name(), out[j].Language.Name(); ni != nj {
			return ni < nj
		}
		return out[i].Reason < out[j].Reason
	})
	if len(out) == 0 {
		return nil
	}
	return out
}

func detectCandidateBase(path string) string {
	end := len(path)
	for end > 0 && (path[end-1] == '/' || path[end-1] == '\\') {
		end--
	}
	start := end
	for start > 0 && path[start-1] != '/' && path[start-1] != '\\' {
		start--
	}
	return path[start:end]
}

func lastDotIndex(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '.' {
			return i
		}
	}
	return -1
}

func lowerASCIIString(s string) string {
	b := []byte(s)
	changed := false
	for i := range b {
		if c := lowerASCII(b[i]); c != b[i] {
			b[i] = c
			changed = true
		}
	}
	if !changed {
		return s
	}
	return string(b)
}

// detectionFenceLanguage extracts a language from the first non-blank line of
// head when that line opens a Markdown code fence (for example "```go").
func detectionFenceLanguage(head string) *Language {
	for len(head) > 0 {
		line := head
		if nl := strIndexByte(head, '\n'); nl >= 0 {
			line = head[:nl]
			head = head[nl+1:]
		} else {
			head = ""
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if strings.TrimSpace(line) == "" {
			continue
		}
		_, _, tag, ok := fenceOpen(line, false)
		if !ok || tag == "" {
			return nil
		}
		if l := fenceTag(tag); l != nil {
			return l
		}
		return Lookup(tag)
	}
	return nil
}
