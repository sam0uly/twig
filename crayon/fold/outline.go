package fold

import (
	"strings"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/brackets"
)

// ItemKind identifies the structural role of an outline entry.
type ItemKind uint8

const (
	// ItemFunction is a function or method declaration.
	ItemFunction ItemKind = iota
	// ItemClass is a class-like declaration (class, struct, enum, trait, impl,
	// object, protocol, record, union).
	ItemClass
	// ItemType is a type or interface declaration.
	ItemType
	// ItemHeading is a document heading (for example Markdown # headings).
	ItemHeading
	// ItemImport is an import/include/use declaration.
	ItemImport
)

// String returns the human-readable name of k.
func (k ItemKind) String() string {
	switch k {
	case ItemFunction:
		return "function"
	case ItemClass:
		return "class"
	case ItemType:
		return "type"
	case ItemHeading:
		return "heading"
	case ItemImport:
		return "import"
	}
	return "unknown"
}

// Item is one structural outline entry. Line and Col are zero-based; Col is a
// byte offset within Line. Depth is the nesting level (zero at top level).
// Parent is the index of the enclosing item in the slice returned by
// [Outline], or -1 for a top-level item.
type Item struct {
	Name   string
	Kind   ItemKind
	Line   int
	Col    int
	Depth  int
	Parent int
}

// Outline extracts a structural outline from src using lexical tokens and
// lightweight declaration heuristics:
//   - Markdown documents produce heading items (name, heading level depth, and
//     nesting by heading level);
//   - other languages detect function/class/type/import declarations from
//     declaration keywords, token classes, and function-definition shapes;
//   - nesting follows curly-brace depth when the document has curly pairs, or
//     indentation depth for languages whose blocks do not use braces (such as
//     Python).
//
// The result is ordered by source line, with at most one item per line. Nil
// lang or empty src returns nil. Outline never panics on malformed input.
func Outline(lang *crayon.Language, src string) []Item {
	if lang == nil || src == "" {
		return nil
	}
	lines := sourceLines(src)
	if len(lines) == 0 {
		return nil
	}
	tokens := crayon.Tokenize(lang, src)
	isMarkdown := lang.Name() == "markdown"

	depths, hasCurly := curlyDepths(lang, src, len(lines))
	var indentStack []int
	var items []Item
	add := func(name string, kind ItemKind, line, col, depth int) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		items = append(items, Item{
			Name:   name,
			Kind:   kind,
			Line:   line,
			Col:    col,
			Depth:  depth,
			Parent: -1,
		})
	}
	itemDepth := func(line int, declLine string) int {
		if isMarkdown {
			return 0
		}
		if hasCurly {
			if line >= 0 && line < len(depths) {
				return depths[line]
			}
			return 0
		}
		indent := leadingIndent(declLine)
		for len(indentStack) > 0 && indentStack[len(indentStack)-1] >= indent {
			indentStack = indentStack[:len(indentStack)-1]
		}
		depth := len(indentStack)
		indentStack = append(indentStack, indent)
		return depth
	}

	for lineIdx, line := range lines {
		var spans []crayon.Span
		if lineIdx < len(tokens) {
			spans = tokens[lineIdx]
		}

		if isMarkdown {
			level, ok := markdownHeadingLevel(line)
			if !ok {
				continue
			}
			name := markdownHeadingText(line, level)
			col := firstNonSpace(line)
			add(name, ItemHeading, lineIdx, col, level-1)
			continue
		}

		if name, col, ok := headingToken(line, spans); ok {
			add(name, ItemHeading, lineIdx, col, 0)
			continue
		}

		masked := maskNonCode(line, spans)
		words := scanWords(masked)
		if len(words) == 0 {
			continue
		}

		// C-family "#include ..." / Objective-C "#import ...".
		if importCol, importEnd, ok := hashImport(words); ok {
			if name := importName(line, masked, spans, importEnd); validImportName(name) {
				add(name, ItemImport, lineIdx, importCol, itemDepth(lineIdx, line))
			}
			continue
		}

		first := 0
		for first < len(words) && !words[first].punct && isModifier(strings.ToLower(words[first].text)) {
			first++
		}
		if first >= len(words) {
			continue
		}

		kw := words[first]
		lowerKw := strings.ToLower(kw.text)
		if !kw.punct {
			if lowerKw == "from" {
				if name := importName(line, masked, spans, kw.col+len(kw.text)); validImportName(name) {
					add(name, ItemImport, lineIdx, kw.col, itemDepth(lineIdx, line))
				}
				continue
			}
			if isImportKeyword(lowerKw) {
				if name := importName(line, masked, spans, kw.col+len(kw.text)); validImportName(name) {
					add(name, ItemImport, lineIdx, kw.col, itemDepth(lineIdx, line))
				}
				continue
			}
			if isFunctionKeyword(lowerKw) {
				if name, ok := functionName(words, first, lowerKw); ok {
					add(name.text, ItemFunction, lineIdx, name.col, itemDepth(lineIdx, line))
					continue
				}
			}
			if isClassKeyword(lowerKw) {
				if name, ok := nextNonPunctWord(words, first+1); ok {
					add(name.text, ItemClass, lineIdx, name.col, itemDepth(lineIdx, line))
					continue
				}
			}
			if isTypeKeyword(lowerKw) {
				if name, ok := nextNonPunctWord(words, first+1); ok {
					add(name.text, ItemType, lineIdx, name.col, itemDepth(lineIdx, line))
					continue
				}
			}
		}

		if name, ok := fallbackFunction(masked, spans, words, first); ok {
			add(name.text, ItemFunction, lineIdx, name.col, itemDepth(lineIdx, line))
		}
	}

	assignParents(items)
	if len(items) == 0 {
		return nil
	}
	return items
}

// Breadcrumbs returns the chain of outline items in effect at line, from
// outermost ancestor to the last item declared at or before line. The result
// is a fresh slice; nil is returned when no item precedes line or items is
// empty. Invalid parent links are ignored.
func Breadcrumbs(items []Item, line int) []Item {
	return chainAt(items, line, true)
}

// Sticky returns the chain of outline items that should remain pinned when a
// viewport starts at line: the ancestors and current item from source lines
// strictly before line (an item declared on line itself is not yet sticky).
// The result is a fresh slice; nil is returned when no item precedes line or
// items is empty. Invalid parent links are ignored.
func Sticky(items []Item, line int) []Item {
	return chainAt(items, line, false)
}

func chainAt(items []Item, line int, inclusive bool) []Item {
	if len(items) == 0 {
		return nil
	}
	last := -1
	for i := range items {
		l := items[i].Line
		if !inclusive && l >= line {
			continue
		}
		if inclusive && l > line {
			continue
		}
		if last < 0 || l >= items[last].Line {
			last = i
		}
	}
	if last < 0 {
		return nil
	}
	var chain []Item
	seen := make(map[int]bool, 4)
	for idx := last; idx >= 0 && idx < len(items) && !seen[idx]; idx = items[idx].Parent {
		seen[idx] = true
		chain = append(chain, items[idx])
	}
	for i, j := 0, len(chain)-1; i < j; i, j = i+1, j-1 {
		chain[i], chain[j] = chain[j], chain[i]
	}
	return chain
}

func assignParents(items []Item) {
	stack := make([]int, 0, 8)
	for i := range items {
		depth := items[i].Depth
		for len(stack) > 0 && items[stack[len(stack)-1]].Depth >= depth {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			items[i].Parent = stack[len(stack)-1]
		} else {
			items[i].Parent = -1
		}
		stack = append(stack, i)
	}
}

func curlyDepths(lang *crayon.Language, src string, n int) ([]int, bool) {
	res := brackets.Analyze(lang, src)
	diff := make([]int, n+1)
	has := false
	for _, p := range res.Pairs {
		if p.Kind != brackets.Curly {
			continue
		}
		has = true
		openLine, closeLine := p.Open.Line, p.Close.Line
		if openLine < 0 || closeLine >= n || closeLine <= openLine {
			continue
		}
		diff[openLine+1]++
		diff[closeLine+1]--
	}
	depths := make([]int, n)
	cur := 0
	for i := 0; i < n; i++ {
		cur += diff[i]
		depths[i] = cur
	}
	return depths, has
}

type wordToken struct {
	text  string
	col   int
	punct bool
}

func scanWords(masked string) []wordToken {
	var words []wordToken
	for i := 0; i < len(masked); {
		c := masked[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if isIdentStartByte(c) {
			start := i
			i++
			for i < len(masked) && isIdentPartByte(masked[i]) {
				i++
			}
			words = append(words, wordToken{text: masked[start:i], col: start})
			continue
		}
		if c >= 0x80 {
			start := i
			i++
			for i < len(masked) && masked[i] >= 0x80 {
				i++
			}
			words = append(words, wordToken{text: masked[start:i], col: start})
			continue
		}
		words = append(words, wordToken{text: string(c), col: i, punct: true})
		i++
	}
	return words
}

func isIdentStartByte(c byte) bool {
	return c == '_' || c == '$' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

func isIdentPartByte(c byte) bool {
	return isIdentStartByte(c) || '0' <= c && c <= '9' || c >= 0x80
}

func maskNonCode(line string, spans []crayon.Span) string {
	if len(spans) == 0 {
		return line
	}
	b := []byte(line)
	changed := false
	for _, sp := range spans {
		switch sp.Class {
		case crayon.Comment, crayon.Doc, crayon.String, crayon.Escape, crayon.Regex:
		default:
			continue
		}
		start, end := int(sp.Start), int(sp.End)
		if start < 0 {
			start = 0
		}
		if end > len(b) {
			end = len(b)
		}
		for i := start; i < end; i++ {
			b[i] = ' '
			changed = true
		}
	}
	if !changed {
		return line
	}
	return string(b)
}

func headingToken(line string, spans []crayon.Span) (name string, col int, ok bool) {
	col = -1
	var b strings.Builder
	for _, sp := range spans {
		if sp.Class != crayon.Heading {
			continue
		}
		start, end := int(sp.Start), int(sp.End)
		if start < 0 {
			start = 0
		}
		if end > len(line) {
			end = len(line)
		}
		if start >= end {
			continue
		}
		if col < 0 {
			col = start
		}
		b.WriteString(line[start:end])
	}
	if col < 0 {
		return "", 0, false
	}
	name = strings.TrimSpace(b.String())
	if name == "" {
		return "", 0, false
	}
	return name, col, true
}

func isModifier(w string) bool {
	switch w {
	case "export", "default", "async", "pub", "public", "private", "protected",
		"internal", "static", "final", "abstract", "sealed", "open", "data",
		"inline", "extern", "unsafe", "const", "readonly", "override",
		"virtual", "packed", "declare", "ambient", "global", "local", "friend",
		"template", "synchronized", "native", "transient", "volatile",
		"strictfp", "partial", "mutating", "nonmutating", "classmethod",
		"staticmethod", "indirect":
		return true
	}
	return false
}

func isImportKeyword(w string) bool {
	switch w {
	case "import", "use", "include", "require", "using":
		return true
	}
	return false
}

func isFunctionKeyword(w string) bool {
	switch w {
	case "func", "fn", "def", "function", "fun", "proc", "sub", "method", "macro":
		return true
	}
	return false
}

func isClassKeyword(w string) bool {
	switch w {
	case "class", "struct", "object", "impl", "trait", "protocol", "record",
		"union", "enum", "actor", "module", "namespace":
		return true
	}
	return false
}

func isTypeKeyword(w string) bool {
	switch w {
	case "type", "interface":
		return true
	}
	return false
}

func isControlKeyword(w string) bool {
	switch w {
	case "if", "else", "elif", "for", "while", "switch", "select", "return",
		"case", "catch", "defer", "go", "with", "when", "match", "loop", "do",
		"try", "throw", "yield", "assert", "unless", "until":
		return true
	}
	return false
}

func hashImport(words []wordToken) (col, end int, ok bool) {
	if len(words) < 2 || words[0].text != "#" {
		return 0, 0, false
	}
	j := 1
	for j < len(words) && words[j].punct {
		j++
	}
	if j >= len(words) {
		return 0, 0, false
	}
	if !isImportKeyword(strings.ToLower(words[j].text)) {
		return 0, 0, false
	}
	return words[0].col, words[j].col + len(words[j].text), true
}

func nextNonPunctWord(words []wordToken, from int) (wordToken, bool) {
	for i := from; i < len(words); i++ {
		if !words[i].punct {
			return words[i], true
		}
	}
	return wordToken{}, false
}

func functionName(words []wordToken, kwIdx int, kw string) (wordToken, bool) {
	i := kwIdx + 1
	if kw == "func" && i < len(words) && words[i].text == "(" {
		// Go method receiver: skip "(recv Type)" and take the method name.
		depth := 0
		for i < len(words) {
			if words[i].punct {
				switch words[i].text {
				case "(":
					depth++
				case ")":
					depth--
					if depth == 0 {
						i++
						goto receiverDone
					}
				}
			}
			i++
		}
		return wordToken{}, false
	}
receiverDone:
	if i < len(words) && !words[i].punct {
		return words[i], true
	}
	return wordToken{}, false
}

func fallbackFunction(masked string, spans []crayon.Span, words []wordToken, first int) (wordToken, bool) {
	if first >= len(words) || words[first].punct {
		return wordToken{}, false
	}
	if isControlKeyword(strings.ToLower(words[first].text)) {
		return wordToken{}, false
	}
	trimmed := strings.TrimSpace(masked)
	hasBrace := strings.Contains(trimmed, "{")
	if !hasBrace && !strings.HasSuffix(trimmed, ":") {
		return wordToken{}, false
	}
	for i := first; i < len(words); i++ {
		w := words[i]
		if w.punct || tokenClass(spans, w.col) != crayon.Function {
			continue
		}
		if i+1 >= len(words) || words[i+1].text != "(" {
			continue
		}
		beforeEnd := w.col
		if beforeEnd > len(masked) {
			beforeEnd = len(masked)
		}
		if strings.IndexByte(masked[:beforeEnd], '=') >= 0 {
			continue
		}
		if i == first {
			return w, true
		}
		for _, sp := range spans {
			if int(sp.End) <= w.col && (sp.Class == crayon.Keyword || sp.Class == crayon.Type) {
				return w, true
			}
		}
	}
	return wordToken{}, false
}

func tokenClass(spans []crayon.Span, col int) crayon.Class {
	for _, sp := range spans {
		if int(sp.Start) <= col && col < int(sp.End) {
			return sp.Class
		}
	}
	return crayon.Plain
}

func importName(line, masked string, spans []crayon.Span, kwEnd int) string {
	for _, sp := range spans {
		if sp.Class != crayon.String {
			continue
		}
		start, end := int(sp.Start), int(sp.End)
		if start < 0 {
			start = 0
		}
		if end > len(line) {
			end = len(line)
		}
		if start < end {
			return trimImportString(line[start:end])
		}
	}
	rest := masked
	if kwEnd >= 0 && kwEnd <= len(masked) {
		rest = masked[kwEnd:]
	}
	rest = strings.TrimSpace(rest)
	if idx := strings.IndexByte(rest, ';'); idx >= 0 {
		rest = rest[:idx]
	}
	rest = strings.TrimSpace(rest)
	end := 0
	for end < len(rest) && rest[end] != ' ' && rest[end] != '\t' && rest[end] != ',' {
		end++
	}
	return strings.TrimSpace(rest[:end])
}

func trimImportString(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 {
		switch {
		case s[0] == '"' && s[len(s)-1] == '"',
			s[0] == '\'' && s[len(s)-1] == '\'',
			s[0] == '`' && s[len(s)-1] == '`',
			s[0] == '<' && s[len(s)-1] == '>':
			s = s[1 : len(s)-1]
		}
	}
	return strings.TrimSpace(s)
}

func validImportName(name string) bool {
	for i := 0; i < len(name); i++ {
		c := name[i]
		if 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c >= 0x80 {
			return true
		}
	}
	return false
}

func leadingIndent(line string) int {
	indent := 0
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case ' ':
			indent++
		case '\t':
			indent += 4
		default:
			return indent
		}
	}
	return indent
}

func firstNonSpace(line string) int {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	return i
}
