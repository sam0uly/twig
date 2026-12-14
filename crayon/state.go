package crayon

import "strings"

// scanState holds the scanner state at a line boundary: open constructs, active
// string or raw kind, block-scalar indentation, and the JSX nesting stack.
//
// Warning: Several bit ranges are intentionally aliased across mutually
// exclusive modes:
//   - bits 38..43: YAML block-scalar minimum indent (stateIndent) vs active
//     multiline string interpolation depth (stateInInterp, stateInterpBrace)
//   - bits 25..27: nested block-comment depth (stateCDepth) vs C# raw string
//     leading '$' count (interpDollars when stateRaw is active)
//   - bits 15..18: JSX expression brace depth vs multiline JSX generic depth
//     while in modeTag
//   - bit 8: expression-start hint (stateExpr) vs unified-diff in-hunk flag
//   - bit 34: C preprocessor continuation vs Dockerfile backslash continuation
//
// Any change to stateOpenMask, stateJSXMask, or mode reachability must audit
// these aliases.
type scanState uint64

const (
	stateRule        scanState = 0x0f       // bits 0-3: string rule plus one, or raw kind
	stateTriple      scanState = 1 << 4     // three quotes opened the string
	stateDoc         scanState = 1 << 5     // the open comment documents its subject
	stateTag         scanState = 1 << 6     // a markup tag is open
	stateBlock       scanState = 1 << 7     // a block comment is open
	stateExpr        scanState = 1 << 8     // an expression may start here
	stateMode        scanState = 0x3 << 9   // bits 9-10: JSX mode
	stateDepth       scanState = 0xf << 11  // bits 11-14: JSX element depth (0..15)
	stateBrace       scanState = 0xf << 15  // bits 15-18: brace depth inside an expression (0..15)
	stateReturn      scanState = 1 << 19    // a closing tag, or an expression inside one
	stateRaw         scanState = 1 << 20    // a raw string or Lua leveled block comment is open
	stateRun         scanState = 0xf << 21  // bits 21-24: hash/equal/quote run (0..15), saturating
	stateCDepth      scanState = 0x7 << 25  // bits 25-27: block comment nesting (0..7), saturating
	stateDelim       scanState = 0x1f << 28 // bits 28-32: C++ raw delimiter index plus one (0..31)
	stateHeredoc     scanState = 1 << 33    // a here-document is open
	statePreproc     scanState = 1 << 34    // a preprocessor directive continues on the next line
	stateInterp      scanState = 1 << 35    // the open string carries interpolation (e.g. f""", $@")
	stateBlockAlt    scanState = 1 << 36    // the alternate block comment (e.g. D /+ +/) is open
	stateBlockScalar scanState = 1 << 37    // a YAML | or > indented block scalar is open
	stateIndent      scanState = 0x3f << 38 // bits 38-43: minimum indent of an open block scalar (0..63)

	// Multiline string interpolation reuses bits 38..43 (which only apply to
	// YAML block scalars, never open strings): bit 38 marks an active
	// interpolation across lines, and bits 39..43 hold its brace/paren depth.
	stateInInterp    scanState = 1 << 38
	stateInterpBrace scanState = 0x1f << 39

	// Two 10-bit JSX-inside-{expr} return frames packed into bits 44..63.
	// Each frame stores: bit 9 active, bits 5..8 targetDepth, bits 1..4 savedBrace,
	// bit 0 savedReturn.
	stateJSXFrame0 scanState = 0x3ff << 44
	stateJSXFrame1 scanState = 0x3ff << 54
	stateJSXStack  scanState = stateJSXFrame0 | stateJSXFrame1

	// stateJSXMask is the JSX state preserved across an open multiline comment
	// or template literal inside a {expression}.
	stateJSXMask scanState = stateMode | stateDepth | stateBrace | stateReturn | stateJSXStack

	// stateOpenMask is the open string/comment bits cleared once that construct closes.
	stateOpenMask scanState = stateRule | stateTriple | stateDoc | stateBlock | stateBlockAlt |
		stateRaw | stateRun | stateCDepth | stateDelim | stateInterp | stateInInterp | stateInterpBrace
)

// JSX modes carried in scanState.
const (
	modeJS = iota
	modeTag
	modeChildren
	modeExpr
)

// mode is the JSX mode of the state.
func (s scanState) mode() int { return int(s&stateMode) >> 9 }

// withMode replaces the JSX mode.
func (s scanState) withMode(m int) scanState {
	return (s &^ stateMode) | scanState(m)<<9
}

// depth is how many JSX elements are open.
func (s scanState) depth() int { return int(s&stateDepth) >> 11 }

// withDepth replaces the element depth, saturating at 15.
func (s scanState) withDepth(d int) scanState {
	return (s &^ stateDepth) | scanState(min(max(d, 0), 15))<<11
}

// closing reports whether the open tag is a closing tag, which pops instead of
// descending.
func (s scanState) closing() bool { return s&stateReturn != 0 }

// exprInTag reports whether an open expression will return to a tag rather than
// to children.
func (s scanState) exprInTag() bool { return s&stateReturn != 0 }

// brace is the brace depth inside a JSX expression.
func (s scanState) brace() int { return int(s&stateBrace) >> 15 }

// withBrace replaces the brace depth, saturating at 15.
func (s scanState) withBrace(b int) scanState {
	return (s &^ stateBrace) | scanState(min(max(b, 0), 15))<<15
}

// jsxStackFull reports whether both JSX-in-{expr} stack frames are occupied.
func (s scanState) jsxStackFull() bool { return s&(1<<63) != 0 }

// pushJSXFrame pushes the enclosing {expr} state before descending into a JSX
// element opened inside that expression.
func (s scanState) pushJSXFrame(targetDepth, brace int, exprInTag bool) scanState {
	f := scanState(1<<9) | scanState(min(max(targetDepth, 0), 15))<<5 | scanState(min(max(brace, 0), 15))<<1
	if exprInTag {
		f |= 1
	}
	prev0 := (s & stateJSXFrame0) >> 44
	return (s &^ stateJSXStack) | (f << 44) | (prev0 << 54)
}

// peekJSXFrame returns the top JSX-in-{expr} frame if one is active.
func (s scanState) peekJSXFrame() (targetDepth, brace int, exprInTag, ok bool) {
	f := (s & stateJSXFrame0) >> 44
	if f&(1<<9) == 0 {
		return 0, 0, false, false
	}
	return int((f >> 5) & 0xf), int((f >> 1) & 0xf), f&1 != 0, true
}

// popJSXFrame pops the top JSX-in-{expr} frame.
func (s scanState) popJSXFrame() scanState {
	prev1 := (s & stateJSXFrame1) >> 54
	return (s &^ stateJSXStack) | (prev1 << 44)
}

// inBlock reports whether a block comment is open.
func (s scanState) inBlock() bool { return s&stateBlock != 0 }

// inBlockAlt reports whether the secondary block comment is open.
func (s scanState) inBlockAlt() bool { return s&stateBlockAlt != 0 }

// inBlockScalar reports whether a YAML indented block scalar is open.
func (s scanState) inBlockScalar() bool { return s&stateBlockScalar != 0 }

// indent is the minimum leading indentation of an open block scalar.
func (s scanState) indent() int { return int((s & stateIndent) >> 38) }

// inInterp reports whether an open multiline string is mid-interpolation.
func (s scanState) inInterp() bool { return s&stateInInterp != 0 }

// interpBrace is the nesting depth of an open multiline string interpolation.
func (s scanState) interpBrace() int { return int((s & stateInterpBrace) >> 39) }

// withInterpBrace sets the multiline interpolation flag and nesting depth.
func (s scanState) withInterpBrace(d int) scanState {
	return (s &^ (stateInInterp | stateInterpBrace)) | stateInInterp | scanState(min(max(d, 1), 31))<<39
}

// interpDollars is the leading '$' count of an open C# raw interpolated string
// (1..7, stored in the block-comment depth field while stateRaw is active).
func (s scanState) interpDollars() int {
	if d := s.cDepth(); d > 0 {
		return d
	}
	return 1
}

// withInterpDollars records the leading '$' count (1..7) on a C# raw string state.
func (s scanState) withInterpDollars(d int) scanState {
	return (s &^ stateCDepth) | scanState(min(max(d, 1), 7))<<25
}

// isInterp reports whether the open string carries interpolation.
func (s scanState) isInterp() bool { return s&stateInterp != 0 }

// triple reports whether the open string was opened with three quotes.
func (s scanState) triple() bool { return s&stateTriple != 0 }

// doc reports whether the open comment documents its subject.
func (s scanState) doc() bool { return s&stateDoc != 0 }

// inTag reports whether a markup tag is open.
func (s scanState) inTag() bool { return s&stateTag != 0 }

// rule is the one-based index of the open string rule, or zero for none. When
// stateRaw is set, it holds a rawKind value instead.
func (s scanState) rule() int { return int(s & stateRule) }

// raw reports whether the open string is a raw string rather than a table rule.
func (s scanState) raw() bool { return s&stateRaw != 0 }

// run is the raw string's hashes, equals or quotes, whichever its kind uses.
func (s scanState) run() int { return int((s & stateRun) >> 21) }

// delim is the plus-one index of the open C++ raw delimiter in the builder's
// side table, or zero.
func (s scanState) delim() int { return int((s & stateDelim) >> 28) }

// cDepth is how many block comments are open, saturating at 7.
func (s scanState) cDepth() int { return int((s & stateCDepth) >> 25) }

// inHeredoc reports whether a here-document is open.
func (s scanState) inHeredoc() bool { return s&stateHeredoc != 0 }

// inString reports whether a string is open.
func (s scanState) inString() bool { return s.rule() != 0 }

// stringState builds the state of an open string.
func stringState(rule int, triple bool) scanState {
	st := scanState(rule+1) & stateRule
	if triple {
		st |= stateTriple
	}
	return st
}

// rawStringState builds the state of an open raw string. count is the hash,
// equals or quote run and delimIdx is a plus-one C++ delimiter index.
func rawStringState(kind rawKind, count, delimIdx int) scanState {
	return stateRaw |
		scanState(kind) |
		scanState(min(max(count, 0), 15))<<21 |
		scanState(min(max(delimIdx, 0), 31))<<28
}

// blockState builds the state of an open block comment at a nesting depth of at
// least one.
func blockState(doc bool, depth int) scanState {
	st := stateBlock | scanState(min(max(depth, 1), 7))<<25
	if doc {
		st |= stateDoc
	}
	return st
}

// blockAltState builds the state of an open secondary block comment (e.g. D /+ +/).
func blockAltState(depth int) scanState {
	return stateBlockAlt | scanState(min(max(depth, 1), 7))<<25
}

// luaBlockState builds the state of an open Lua leveled block comment --[==[.
func luaBlockState(eq int) scanState {
	return stateBlock | stateRaw | scanState(min(max(eq, 0), 15))<<21
}

// blockScalarState builds the state of an open YAML | or > block scalar.
func blockScalarState(minIndent int) scanState {
	return stateBlockScalar | scanState(min(max(minIndent, 1), 63))<<38
}

// asciiSet is a compact 16-byte bitmap covering ASCII bytes 0..127.
type asciiSet [2]uint64

func (s *asciiSet) set(c byte) {
	if c < 128 {
		s[c>>6] |= 1 << (c & 63)
	}
}

func (s *asciiSet) has(c byte) bool {
	return c < 128 && s[c>>6]&(1<<(c&63)) != 0
}

// ctxSentinel marks a contextual keyword entry in wordTab so the length
// bitmask passes it to lookupWordCtx while plain lookupWord treats it as a miss.
const ctxSentinel = Class(0xff)

// wordSlot is one entry in prepared's flat open-addressed word table.
type wordSlot struct {
	word  string
	class Class
}

// Fast per-byte dispatch classes precomputed for each Language in prepared.
const (
	dispOther uint8 = iota
	dispSpace
	dispIdent
	dispDigit
	dispPunct
	dispOp
	dispSpecial
)

// prepared holds precomputed lookup tables for a [Language], built lazily on
// first use so unused languages allocate no memory at startup.
type prepared struct {
	dispatch       [256]uint8
	wordLenMask    [256]uint32
	wordTab        []wordSlot
	wordMask       uint32
	lc             []string
	doc            []string
	blockOpen      string
	blockClose     string
	blockAltOpen   string
	blockAltCls    string
	strings        []stringRule
	raw            []rawKind
	lineStr        string
	lcFirst        asciiSet
	docFirst       asciiSet
	rawFirst       asciiSet
	quote          [128]int8
	lits           literalFlags
	rawMask        uint16
	keySep         byte
	heading        byte
	hd             heredocKind
	atPrefix       atKind
	noCase         bool
	fastIdent      bool
	hasLineStart   bool
	hasLitCheck    bool
	hasRaw         bool
	hasBlock       bool
	hasBlockAlt    bool
	nestAlt        bool
	luaBlock       bool
	docBlock       bool
	lcSlash        bool
	lcHash         bool
	hasCBlock      bool
	vars           bool
	hyphen         bool
	attrs          bool
	hashSpace      bool
	cmtFirst       bool
	atoms          bool
	rawPython      bool
	nest           bool
	regex          bool
	preproc        bool
	mustache       bool
	vue            bool
	svelte         bool
	heex           bool
	astro          bool
	cWideStr       bool
	isLisp         bool
	noSpaceCall    bool
	interp         bool
	blockScalar    bool
	backslashCmd   bool
	numSuffix      bool
	hasInlineEmbed bool
	braceStr       bool
	ctxTab         []ctxRule
	plainHooks     bool
	docTag         Class
	isPerl         bool
	csGenerics     bool
}

var emptyStringRule stringRule

// prepared returns the language's lookup tables, initializing them once on
// first use.
//
// Note: The atomic pointer load provides a lock-free fast path safe for
// concurrent readers; once published by initPrepared, *prepared is immutable.
func (l *Language) prepared() *prepared {
	if p := l.p.Load(); p != nil {
		return p
	}
	return l.initPrepared()
}

func (l *Language) initPrepared() *prepared {
	l.once.Do(func() {
		p := new(prepared)
		p.noCase = l.noCase
		p.wordTab, p.wordMask, p.wordLenMask = buildWordTable(l.noCase, l.contextual, l.keywords, l.types, l.consts, l.bools, l.builtins)
		p.lc = l.lineCmt
		for _, m := range l.lineCmt {
			if m != "" {
				p.lcFirst.set(m[0])
				if l.noCase && isASCIILetter(m[0]) {
					p.lcFirst.set(lowerASCII(m[0]))
					p.lcFirst.set(lowerASCII(m[0]) - 'a' + 'A')
				}
				switch m {
				case "//":
					p.lcSlash = true
				case "#":
					p.lcHash = true
				}
			}
		}
		p.doc = l.docCmt
		for _, m := range l.docCmt {
			if m != "" {
				p.docFirst.set(m[0])
			}
		}
		p.blockOpen, p.blockClose = l.block[0], l.block[1]
		p.hasBlock = p.blockOpen != "" && p.blockClose != ""
		p.hasCBlock = p.blockOpen == "/*" && p.blockClose == "*/"
		p.luaBlock = p.blockOpen == "--[["
		p.blockAltOpen, p.blockAltCls = l.blockAlt[0], l.blockAlt[1]
		p.hasBlockAlt = p.blockAltOpen != "" && p.blockAltCls != ""
		p.docBlock = l.docBlock
		for i, r := range l.strings {
			if i >= int(stateRule)-1 {
				break
			}
			if r.Quote < 128 && p.quote[r.Quote] == 0 {
				p.quote[r.Quote] = int8(i + 1)
			}
		}
		p.strings = l.strings
		p.keySep = l.keySep
		p.vars = l.vars
		p.hyphen = l.hyphen
		p.attrs = l.attrs
		p.hashSpace = l.hashSpace
		p.braceStr = l.braceStr
		p.cmtFirst = l.commentFirst
		p.heading = l.heading
		p.atoms = l.atoms
		p.raw = l.raw
		for _, k := range l.raw {
			p.rawMask |= 1 << uint(k)
			switch k {
			case rawRust:
				p.rawFirst.set('r')
				p.rawFirst.set('b')
				p.rawFirst.set('c')
			case rawNim:
				p.rawFirst.set('r')
				p.rawFirst.set('R')
			case rawSwift:
				p.rawFirst.set('#')
			case rawCSharpVerbatim, rawSingleVerbatim:
				p.rawFirst.set('@')
			case rawCSharpRaw:
				p.rawFirst.set('"')
			case rawLua:
				p.rawFirst.set('[')
			case rawCpp:
				p.rawFirst.set('R')
				p.rawFirst.set('L')
				p.rawFirst.set('u')
				p.rawFirst.set('U')
			case rawPython:
				p.rawPython = true
				for _, ch := range []byte{'r', 'R', 'f', 'F', 'b', 'B', 'u', 'U'} {
					p.rawFirst.set(ch)
				}
			case rawSQLDollar:
				p.rawFirst.set('$')
			}
		}
		p.nest = l.nest
		p.nestAlt = l.nest || p.blockAltOpen == "/+"
		p.regex = l.regex
		p.hd = l.heredoc
		p.preproc = l.preproc
		p.lineStr = l.lineStr
		p.mustache = l.mustache
		p.vue = l.vue
		p.svelte = l.svelte
		p.heex = l == eexLang
		p.astro = l == astroLang
		p.cWideStr = l == cLang || l == cppLang || l == cudaLang
		p.isLisp = l == lispLang || l == clojureLang || l == watLang
		p.noSpaceCall = p.isLisp || l == haskellLang || l == ocamlLang || l == elmLang || l == fsharpLang || l == purescriptLang
		p.lits = l.literals
		p.interp = l.interp
		if l.interp {
			// An interpolated string opens on the raw rule's gate, so one
			// byte test per character covers both.
			p.rawFirst.set('$')
		}
		if p.cWideStr {
			p.rawFirst.set('L')
			p.rawFirst.set('u')
			p.rawFirst.set('U')
		}
		p.hasRaw = p.rawMask != 0 || p.interp || p.cWideStr
		p.blockScalar = l.blockScalar
		p.backslashCmd = l.backslashCmd
		p.atPrefix = l.atPrefix
		p.numSuffix = l.numSuffix
		p.ctxTab = l.contextual
		p.isPerl = l == perlLang
		p.csGenerics = l == csharpLang
		switch {
		case p.lits&litJava != 0 || l == phpLang:
			p.docTag = Tag
		case p.lits&litJS != 0:
			p.docTag = Key
		}
		p.plainHooks = p.ctxTab != nil || p.lits&litJava != 0 || p.cWideStr
		p.fastIdent = !p.hyphen && p.keySep == 0 && p.ctxTab == nil && !p.cWideStr && !p.isPerl && p.lits&(litRust|litDocker|litShell|litWordSuffix|litJava) == 0
		p.hasLineStart = p.heading != 0 || p.lineStr != "" || p.preproc || p.lits&(litYAML|litTOML|litDiff|litAsciiDoc) != 0 || l == rubyLang || l == perlLang
		p.hasLitCheck = p.lits&(litChar|litRust|litJS|litRuby|litCSS|litYAML|litMarkdown|litSized|litDollar) != 0
		for i := range l.embed {
			if isInlineEmbed(l.embed[i].Open) {
				p.hasInlineEmbed = true
				break
			}
		}

		// Build the per-language 256-byte fast dispatch table so normal
		// identifiers, whitespace, digits, punctuation, and operators jump
		// straight to their handler in one table load.
		for c := range 256 {
			b := byte(c)
			switch {
			case b == ' ' || b == '\t' || b == '\r':
				p.dispatch[c] = dispSpace
			case charClass[b]&ccIdentStart != 0:
				p.dispatch[c] = dispIdent
			case charClass[b]&ccDigit != 0:
				p.dispatch[c] = dispDigit
			case charClass[b]&ccPunct != 0:
				p.dispatch[c] = dispPunct
			case charClass[b]&ccOp != 0:
				p.dispatch[c] = dispOp
			default:
				p.dispatch[c] = dispOther
			}
		}
		if p.hasBlock {
			p.dispatch[p.blockOpen[0]] = dispSpecial
		}
		if p.hasBlockAlt {
			p.dispatch[p.blockAltOpen[0]] = dispSpecial
		}
		if p.luaBlock {
			p.dispatch['-'] = dispSpecial
		}
		for _, m := range p.doc {
			if m != "" {
				p.dispatch[m[0]] = dispSpecial
			}
		}
		for _, m := range p.lc {
			if m != "" {
				p.dispatch[m[0]] = dispSpecial
				if p.noCase && isASCIILetter(m[0]) {
					p.dispatch[lowerASCII(m[0])] = dispSpecial
					p.dispatch[lowerASCII(m[0])-'a'+'A'] = dispSpecial
				}
			}
		}
		if p.blockScalar {
			p.dispatch['|'] = dispSpecial
			p.dispatch['>'] = dispSpecial
		}
		if p.backslashCmd || p.braceStr || l == markdownLang || p.lits&(litShell|litDocker) != 0 {
			p.dispatch['\\'] = dispSpecial
		}
		if p.braceStr {
			p.dispatch['{'] = dispSpecial
		}
		if p.atPrefix != atNone {
			p.dispatch['@'] = dispSpecial
		}
		if p.lits&litRust != 0 {
			p.dispatch['r'] = dispSpecial
			p.dispatch['#'] = dispSpecial
			p.dispatch['\''] = dispSpecial
		}
		if p.hasRaw {
			for c := range 128 {
				if p.rawFirst.has(byte(c)) {
					p.dispatch[c] = dispSpecial
				}
			}
		}
		if p.lits&litMarkdown != 0 {
			p.dispatch['`'] = dispSpecial
			p.dispatch['*'] = dispSpecial
			p.dispatch['_'] = dispSpecial
		}
		for _, r := range p.strings {
			if r.Quote < 128 {
				p.dispatch[r.Quote] = dispSpecial
			}
		}
		if p.atoms {
			p.dispatch[':'] = dispSpecial
		}
		if p.vars || p.lits&(litShell|litMake|litDollar) != 0 {
			p.dispatch['$'] = dispSpecial
		}
		if p.lits&(litChar|litSized) != 0 {
			p.dispatch['\''] = dispSpecial
		}
		if p.lits&(litJS|litCSS) != 0 {
			p.dispatch['#'] = dispSpecial
		}
		if p.lits&(litRuby|litCSS) != 0 {
			p.dispatch['@'] = dispSpecial
		}
		if p.lits&litRuby != 0 {
			p.dispatch['?'] = dispSpecial
		}
		if p.lits&litCSS != 0 {
			p.dispatch['!'] = dispSpecial
			p.dispatch['-'] = dispSpecial
		}
		if p.lits&litYAML != 0 {
			p.dispatch['&'] = dispSpecial
			p.dispatch['*'] = dispSpecial
			p.dispatch['!'] = dispSpecial
		}
		if l.jsx {
			p.dispatch['<'] = dispSpecial
			p.dispatch['{'] = dispSpecial
			p.dispatch['}'] = dispSpecial
		}
		if p.regex {
			p.dispatch['/'] = dispSpecial
		}
		if p.hd != hdNone {
			p.dispatch['<'] = dispSpecial
		}
		l.p.Store(p)
	})
	return l.p.Load()
}

// wordHash computes a fast inline hash for short identifier lookups without
// calling into the runtime's map hash. Folding the upper bits down ensures all
// four sampled bytes and the length mix into the low mask bits.
func wordHash(s string) uint32 {
	n := len(s)
	h := uint32(s[0]) | uint32(s[n-1])<<8 | uint32(n)<<16
	if n > 2 {
		h ^= uint32(s[1])<<4 ^ uint32(s[n>>1])<<12
	}
	x := h * 0x9e3779b1
	return x ^ (x >> 16)
}

// wordHashBytes matches wordHash over a stack-lowercased byte buffer.
func wordHashBytes(b []byte) uint32 {
	n := len(b)
	h := uint32(b[0]) | uint32(b[n-1])<<8 | uint32(n)<<16
	if n > 2 {
		h ^= uint32(b[1])<<4 ^ uint32(b[n>>1])<<12
	}
	x := h * 0x9e3779b1
	return x ^ (x >> 16)
}

// equalStrBytes reports whether s equals b without allocating.
func equalStrBytes(s string, b []byte) bool {
	if len(s) != len(b) {
		return false
	}
	for i := range len(b) {
		if s[i] != b[i] {
			return false
		}
	}
	return true
}

// buildWordTable indexes the language's reserved-word lists and contextual
// entries into an open-addressed table (load factor <= 40%) and builds a
// per-first-byte length bitmask to reject mismatched lengths before hashing.
func buildWordTable(noCase bool, ctx []ctxRule, lists ...string) ([]wordSlot, uint32, [256]uint32) {
	classes := [5]Class{Keyword, Type, Constant, Boolean, Function}
	var lenMask [256]uint32
	n := 0
	for _, list := range lists {
		inWord := false
		for i := range len(list) {
			if list[i] == ' ' || list[i] == '\t' || list[i] == '\n' {
				inWord = false
			} else if !inWord {
				inWord = true
				n++
			}
		}
	}
	if n == 0 && len(ctx) == 0 {
		return nil, 0, lenMask
	}
	size := uint32(8)
	need := uint32(n*5/2 + 1 + len(ctx))
	for size < need {
		size <<= 1
	}
	mask := size - 1
	tab := make([]wordSlot, size)
	for idx, list := range lists {
		if idx >= len(classes) {
			break
		}
		cls := classes[idx]
		for i := 0; i < len(list); {
			for i < len(list) && (list[i] == ' ' || list[i] == '\t' || list[i] == '\n') {
				i++
			}
			start := i
			for i < len(list) && list[i] != ' ' && list[i] != '\t' && list[i] != '\n' {
				i++
			}
			if i == start {
				continue
			}
			w := list[start:i]
			if noCase {
				w = strings.ToLower(w)
			}
			for slot := wordHash(w) & mask; ; slot = (slot + 1) & mask {
				if tab[slot].class == Plain || tab[slot].word == w {
					tab[slot] = wordSlot{word: w, class: cls}
					break
				}
			}
			bit := uint32(1) << min(len(w), 31)
			lenMask[w[0]] |= bit
			if noCase && w[0] >= 'a' && w[0] <= 'z' {
				lenMask[w[0]-'a'+'A'] |= bit
			}
		}
	}
	for _, r := range ctx {
		if r.word == "" {
			continue
		}
		w := r.word
		if noCase {
			w = strings.ToLower(w)
		}
		for slot := wordHash(w) & mask; ; slot = (slot + 1) & mask {
			if tab[slot].class == Plain || tab[slot].word == w {
				tab[slot] = wordSlot{word: w, class: ctxSentinel}
				break
			}
		}
		bit := uint32(1) << min(len(w), 31)
		lenMask[w[0]] |= bit
		if noCase && w[0] >= 'a' && w[0] <= 'z' {
			lenMask[w[0]-'a'+'A'] |= bit
		}
	}
	return tab, mask, lenMask
}

// lookupWord looks up word in p.wordTab using the per-first-byte length bitmask
// to reject non-keywords without hashing. Contextual entries count as misses.
func (p *prepared) lookupWord(word string) (Class, bool) {
	if len(word) == 0 || p.wordLenMask[word[0]]&(uint32(1)<<min(len(word), 31)) == 0 {
		return Plain, false
	}
	if p.noCase {
		return p.lookupWordNoCase(word)
	}
	tab := p.wordTab
	mask := p.wordMask
	for slot := wordHash(word) & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e.class == Plain {
			return Plain, false
		}
		if e.word == word {
			if e.class == ctxSentinel {
				return Plain, false
			}
			return e.class, true
		}
	}
}

// lookupWordCtx is like lookupWord, except contextual keyword entries return
// (ctxSentinel, true) so positional rules can classify them.
func (p *prepared) lookupWordCtx(word string) (Class, bool) {
	if len(word) == 0 || p.wordLenMask[word[0]]&(uint32(1)<<min(len(word), 31)) == 0 {
		return Plain, false
	}
	if p.noCase {
		return p.lookupWordNoCase(word)
	}
	tab := p.wordTab
	mask := p.wordMask
	for slot := wordHash(word) & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e.class == Plain {
			return Plain, false
		}
		if e.word == word {
			return e.class, true
		}
	}
}

func (p *prepared) lookupWordNoCase(word string) (Class, bool) {
	n := len(word)
	if n > 64 {
		return Plain, false
	}
	var buf [64]byte
	for i := range n {
		buf[i] = lowerASCII(word[i])
	}
	lo := buf[:n]
	tab := p.wordTab
	mask := p.wordMask
	for slot := wordHashBytes(lo) & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e.class == Plain {
			return Plain, false
		}
		if equalStrBytes(e.word, lo) {
			if e.class == ctxSentinel {
				return Plain, false
			}
			return e.class, true
		}
	}
}
