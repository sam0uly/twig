package harness

import (
	"path/filepath"

	"github.com/alecthomas/chroma/v2"
	chromalexers "github.com/alecthomas/chroma/v2/lexers"
	"github.com/odvcencio/gotreesitter/grammars"
	"samouly.fun/twig/crayon"
	"tuios.dev/glint"
)

// EngineNames is the canonical engine order used in tables and JSON.
var EngineNames = [...]string{"crayon", "glint", "chroma", "tree-sitter"}

const (
	EngineCrayon = iota
	EngineGlint
	EngineChroma
	EngineTreeSitter
	EngineCount
)

// tsEntryFor resolves the gotreesitter grammar and highlight query for f the
// same way the original harness did: by filename, with an nginx convention and
// a shebang fallback. A missing query means the language cannot be scored.
func tsEntryFor(f *File) *grammars.LangEntry {
	if f.TSLang != "" {
		e := tsGrammarByName(f.TSLang)
		if e == nil || e.HighlightQuery == "" {
			return nil
		}
		return e
	}
	base := filepath.Base(f.Path)
	e := grammars.DetectLanguage(base)
	if e == nil && base == "nginx.conf" {
		e = grammars.DetectLanguageByName("nginx")
	}
	if e == nil && f.FirstLine != "" {
		e = grammars.DetectLanguageByShebang(f.FirstLine)
	}
	if e == nil || e.HighlightQuery == "" {
		return nil
	}
	return e
}

// tsGrammarByName resolves a grammar by name through the full grammar list.
// grammars.DetectLanguageByName applies filename heuristics, which would
// mis-resolve names such as "puppet" or "scss".
func tsGrammarByName(name string) *grammars.LangEntry {
	for _, e := range grammars.AllLanguages() {
		if e.Name == name {
			ec := e
			return &ec
		}
	}
	return nil
}

func crayonLangFor(f *File) *crayon.Language {
	l := crayon.Detect(f.Path, f.FirstLine)
	if l == nil && f.Lang != "" {
		l = crayon.Lookup(f.Lang)
	}
	return l
}

func glintLangFor(f *File) glint.Lang {
	l := glint.Detect(f.Path, f.FirstLine)
	if l == 0 && f.Lang != "" {
		l = glint.ByName(f.Lang)
	}
	return l
}

func chromaLangFor(f *File) chroma.Lexer {
	l := chromalexers.Match(filepath.Base(f.Path))
	if l == nil && f.Lang != "" {
		l = chromalexers.Get(f.Lang)
	}
	if l == nil {
		l = chromalexers.Analyse(f.Src)
	}
	return l
}

// Grid returns the per-byte coarse class grid for one engine over f, and
// whether that engine recognizes the language. Unemitted bytes are Plain.
func Grid(engine int, f *File) ([]Coarse, bool) {
	switch engine {
	case EngineCrayon:
		return crayonGrid(f)
	case EngineGlint:
		return glintGrid(f)
	case EngineChroma:
		return chromaGrid(f)
	case EngineTreeSitter:
		return treeSitterGrid(f)
	}
	return nil, false
}

func crayonGrid(f *File) ([]Coarse, bool) {
	l := crayonLangFor(f)
	if l == nil {
		return nil, false
	}
	grid := make([]Coarse, len(f.Src))
	sc := crayon.NewScanner(l)
	var spans []crayon.Span
	off := 0
	for _, ln := range f.Lines {
		spans = sc.ScanLine(spans[:0], ln)
		for _, sp := range spans {
			c := FromCrayon(sp.Class)
			for j := int(sp.Start); j < int(sp.End) && off+j < len(grid); j++ {
				grid[off+j] = c
			}
		}
		off += len(ln) + 1
	}
	return grid, true
}

func glintGrid(f *File) ([]Coarse, bool) {
	l := glintLangFor(f)
	if l == 0 {
		return nil, false
	}
	grid := make([]Coarse, len(f.Src))
	var st glint.State
	var toks []glint.Token
	off := 0
	for _, ln := range f.Lines {
		st, toks = l.Line(st, ln, toks[:0])
		for s, tk := range glint.Spans(toks) {
			c := FromGlint(tk.Class())
			for j := s; j < tk.End() && off+j < len(grid); j++ {
				grid[off+j] = c
			}
		}
		off += len(ln) + 1
	}
	return grid, true
}

func chromaGrid(f *File) ([]Coarse, bool) {
	l := chromaLangFor(f)
	if l == nil {
		return nil, false
	}
	it, err := chroma.Coalesce(l).Tokenise(nil, f.Src)
	if err != nil {
		return nil, false
	}
	grid := make([]Coarse, len(f.Src))
	off := 0
	for t := it(); t != chroma.EOF; t = it() {
		c := FromChroma(t.Type)
		end := off + len(t.Value)
		if end > len(grid) {
			end = len(grid)
		}
		for j := off; j < end; j++ {
			grid[j] = c
		}
		off += len(t.Value)
	}
	return grid, true
}

func treeSitterGrid(f *File) ([]Coarse, bool) {
	e := tsEntryFor(f)
	if e == nil {
		return nil, false
	}
	hl, err := e.NewHighlighter()
	if err != nil {
		return nil, false
	}
	grid := make([]Coarse, len(f.Src))
	for _, r := range hl.Highlight([]byte(f.Src)) {
		c := FromTreeSitterCapture(r.Capture)
		if c == Plain {
			continue
		}
		end := int(r.EndByte)
		if end > len(grid) {
			end = len(grid)
		}
		for i := int(r.StartByte); i < end; i++ {
			grid[i] = c
		}
	}
	return grid, true
}

// Tokenizer returns a closure that tokenizes f with one engine, plus whether
// the engine recognizes the language. Each call to the closure must tokenize
// from scratch, so callers can time and allocate-count it repeatedly.
func Tokenizer(engine int, f *File) (func() int, bool) {
	lines := len(f.Lines)
	switch engine {
	case EngineCrayon:
		l := crayonLangFor(f)
		if l == nil {
			return nil, false
		}
		sc := crayon.NewScanner(l)
		buf := make([]crayon.Span, 0, 256)
		return func() int {
			sc.Reset()
			for _, ln := range f.Lines {
				buf = sc.ScanLine(buf[:0], ln)
			}
			return lines
		}, true
	case EngineGlint:
		l := glintLangFor(f)
		if l == 0 {
			return nil, false
		}
		buf := make([]glint.Token, 0, 256)
		return func() int {
			var st glint.State
			for _, ln := range f.Lines {
				st, buf = l.Line(st, ln, buf[:0])
			}
			return lines
		}, true
	case EngineChroma:
		l := chromaLangFor(f)
		if l == nil {
			return nil, false
		}
		lexer := chroma.Coalesce(l)
		text := f.Src + "\n"
		return func() int {
			it, err := lexer.Tokenise(nil, text)
			if err != nil {
				return lines
			}
			for t := it(); t != chroma.EOF; t = it() {
			}
			return lines
		}, true
	case EngineTreeSitter:
		e := tsEntryFor(f)
		if e == nil {
			return nil, false
		}
		hl, err := e.NewHighlighter()
		if err != nil {
			return nil, false
		}
		src := []byte(f.Src)
		return func() int {
			_ = hl.Highlight(src)
			return lines
		}, true
	}
	return nil, false
}

// LanguageCounts reports how many languages each engine's registry exposes:
// crayon and glint count their own tables, chroma counts its lexer registry,
// and tree-sitter reports the number of grammars that ship highlight queries.
func LanguageCounts() [EngineCount]int {
	var counts [EngineCount]int
	counts[EngineCrayon] = len(crayon.Languages())
	for range glint.Langs() {
		counts[EngineGlint]++
	}
	counts[EngineChroma] = len(chromalexers.GlobalLexerRegistry.Lexers)
	for _, e := range grammars.AllLanguages() {
		if e.HighlightQuery != "" {
			counts[EngineTreeSitter]++
		}
	}
	return counts
}
