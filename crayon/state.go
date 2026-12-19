package crayon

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
const ctxSentinel = Class(31)

// Fast per-byte dispatch classes precomputed for each Language in prepared.
const (
	dispOther uint8 = iota
	dispSpace
	dispIdent
	dispDigit
	dispPunct
	dispOp
	dispSlash
	dispHash
	dispQuote
	dispSpecial
)

// Packed boolean flags in prepared.flags. Bits 0..22 mirror langFlags 1:1 so
// initPreparedConfig copies all language flags in one assignment.
const (
	pfDocBlock         = uint64(lfDocBlock)
	pfMarkup           = uint64(lfMarkup)
	pfAtoms            = uint64(lfAtoms)
	pfJSX              = uint64(lfJSX)
	pfVars             = uint64(lfVars)
	pfHyphen           = uint64(lfHyphen)
	pfAttrs            = uint64(lfAttrs)
	pfHashSpace        = uint64(lfHashSpace)
	pfBraceStr         = uint64(lfBraceStr)
	pfCmtFirst         = uint64(lfCommentFirst)
	pfHints            = uint64(lfHints)
	pfNest             = uint64(lfNest)
	pfNoCase           = uint64(lfNoCase)
	pfRegex            = uint64(lfRegex)
	pfPreproc          = uint64(lfPreproc)
	pfMustache         = uint64(lfMustache)
	pfVue              = uint64(lfVue)
	pfSvelte           = uint64(lfSvelte)
	pfInterp           = uint64(lfInterp)
	pfBlockScalar      = uint64(lfBlockScalar)
	pfBackslashCmd     = uint64(lfBackslashCmd)
	pfNumSuffix        = uint64(lfNumSuffix)
	pfLineStrBackslash = uint64(lfLineStrBackslash)
	pfNeutralPunct     = uint64(lfNeutralPunct)
)

const (
	pfFastIdent uint64 = 1 << (24 + iota)
	pfHasLineStart
	pfHasLitCheck
	pfHasRaw
	pfHasBlock
	pfHasBlockAlt
	pfNestAlt
	pfLuaBlock
	pfLcSlash
	pfLcHash
	pfHasCBlock
	pfRawPython
	pfHeex
	pfAstro
	pfCWideStr
	pfIsLisp
	pfNoSpaceCall
	pfHasInlineEmbed
	pfPlainHooks
	pfIsPerl
	pfCsGenerics
	pfCtxRule
	pfDotProp
	pfSglSimple
	pfSlashCmt
	pfHashCmt
	pfBlankNoop
)

// Precomputed per-language classification hooks. Each language has at most one
// positional pre-call rule and one fallback rule, so the classifier avoids
// walking a long chain of language pointer comparisons on every identifier.
const (
	preHookNone uint8 = iota
	preGraphQL
	preHLSLField
	preProto
	preNushell
	preCField
	preOCaml
	prePureScript
	preErlangAttr
	preGN
	prePowerShell
	preTcl
	prePuppet
)

const (
	lookupPreNone uint8 = iota
	prePsLookup
	preGNLookup
)

const (
	postNone uint8 = iota
	postForth
	postErlang
	postPromQL
)

const (
	fbNone uint8 = iota
	fbErlang
	fbPerl
	fbPowerShell
	fbCapnp
	fbPuppet
	fbTcl
	fbRuby
	fbScala
	fbLua
	fbCue
	fbGraphQL
	fbProto
	fbOCaml
	fbPureScript
	fbTypst
	fbRust
)

// Bit layout for each 32-bit slot in prepared.wordTab (0 marks an empty slot):
//
//	bits 0..4   (5 bits): Class (1..22, or 31 = ctxSentinel)
//	bits 5..9   (5 bits): word length (1..31)
//	bits 10..25 (16 bits): byte offset in wordBase, or ctx rule index when Class == ctxSentinel
//	bit  26     (1 bit):  wsTypeDecl (1 if word can introduce a lowercase type name)
//	bits 27..31 (5 bits): high 5 bits of wordHash
const (
	wsLenShift = 5
	wsOffShift = 10
	wsOffMask  = 0xffff
	wsTypeDecl = uint32(1) << 26
	wsTagShift = 27
	wsTagLenM  = uint32(0x1f)<<wsTagShift | uint32(0x1f)<<wsLenShift
)

// Bit layout for each 64-bit slot in prepared.fastTab (0 marks an empty slot),
// holding case-sensitive 1..7-byte keywords inline so lookup needs no string
// slice or memequal call:
//
//	bits 0..55  (56 bits): up to 7 word bytes packed little-endian, zero-padded
//	bits 56..60 (5 bits):  Class (1..22, or 31 = ctxSentinel)
//	bit  61     (1 bit):   fastTypeDecl (1 if word can introduce a lowercase type name)
const (
	fastKeyMask  = uint64(0x00ffffffffffffff)
	fastFibMul   = uint64(0x9e3779b185ebca87)
	fastFibMul2  = uint64(0xc2b2ae3d27d4eb4f)
	fastClsShift = 56
	fastTypeDecl = uint64(1) << 61
)

var fastLenMask = [8]uint64{
	0,
	0x00000000000000ff,
	0x000000000000ffff,
	0x0000000000ffffff,
	0x00000000ffffffff,
	0x000000ffffffffff,
	0x0000ffffffffffff,
	0x00ffffffffffffff,
}

func wordLenBit(n int) uint16 {
	if n > 15 {
		n = 15
	}
	return uint16(1) << uint(n)
}

func packWord7(s string) uint64 {
	var k uint64
	for i := len(s) - 1; i >= 0; i-- {
		k = (k << 8) | uint64(s[i])
	}
	return k
}

// Sorted-word entry layout (32 bits):
//
//	bits 0..15  offset in the source words string
//	bits 16..20 word length (1..31)
//	bits 21..25 Class (1..22, or 31 = ctxSentinel)
//	bit  26     wsTypeDecl
//	bit  27     word comes from the inherited base language's words string
const (
	weOffMask  = 0xffff
	weLenShift = 16
	weLenMask  = 0x1f << weLenShift
	weClsShift = 21
	weClsMask  = 0x1f << weClsShift
	weDecl     = uint32(1) << 26
	weBase     = uint32(1) << 27
)

// Static backing pools for prepared word tables and the prepared records
// themselves. They live in package data (BSS) and are filled once by init, so
// per-language lookup setup never allocates on the heap and emits no large
// pointer-rich lookup tables into the binary.
var (
	fastPool       [staticFastSlots]uint64
	wordTabPool    [staticTabSlots]uint32
	wordSortedPool [staticSortedEntries]uint32
	preparedStore  [preparedLangCount]prepared
	fastScratch    [256][2]uint64
)

// Derived fast-scanner profile bits cached per language in prepared.scanProf
// so hot line entry points load one immutable word instead of re-deriving
// language pointer comparisons and flag combinations on every line.
const (
	spLocalClass uint64 = 1 << iota
	spVerilog
	spCppLike
	spPromQL
)

// Fast-scanner language families: one shared switch per identifier replaces
// the chain of per-language checks in lineCodeFast.
const (
	skOther uint8 = iota
	skC
	skJava
	skObjc
	skHaskell
)

// prepared holds precomputed lookup tables for a [Language]. Its persistent
// fields are initialized once at package init into preparedStore; lookups are
// immutable afterwards and safe across goroutines.
type prepared struct {
	dispatch     [256]uint8
	wordLenMask  [64]uint16
	fastTab      []uint64
	wordTab      []uint32
	wordSorted   []uint32
	wordBase     string
	fastSeed     uint64
	flags        uint64
	scanProf     uint64
	l            *Language
	scanKind     uint8
	lcFirst      asciiSet
	docFirst     asciiSet
	rawFirst     asciiSet
	lits         literalFlags
	rawMask      uint16
	hd           heredocKind
	atPrefix     atKind
	docTag       Class
	keySep       byte
	heading      byte
	quoteDbl     int8
	quoteSgl     int8
	quoteTick    int8
	preHook      uint8
	lookupPre    uint8
	lookupPost   uint8
	fbHook       uint8
	strMask      uint8
	lc           [2]string
	blockOpen    string
	blockClose   string
	blockAltOpen string
}

func (p *prepared) has(f uint64) bool { return p.flags&f != 0 }

func (p *prepared) quoteRule(c byte) int8 {
	switch c {
	case '"':
		return p.quoteDbl
	case '\'':
		return p.quoteSgl
	case '`':
		return p.quoteTick
	}
	return 0
}

var emptyStringRule stringRule

func init() {
	fastUsed, tabUsed, sortedUsed := 0, 0, 0
	for i, l := range preparedLangList {
		p := &preparedStore[i]
		*p = prepared{}
		p.l = l
		initWordTables(p, l, &fastUsed, &tabUsed, &sortedUsed)
		initPreparedConfig(p, l)
		l.p = p
	}
}

// prepared returns the language's immutable lookup tables.
func (l *Language) prepared() *prepared {
	return l.p
}

func initPreparedConfig(p *prepared, l *Language) {
	flags := uint64(l.flags)
	noCase := flags&pfNoCase != 0
	lineCmts := l.lineCmts()
	p.lc = lineCmts
	for _, m := range lineCmts {
		if m != "" {
			p.lcFirst.set(m[0])
			if noCase && isASCIILetter(m[0]) {
				p.lcFirst.set(lowerASCII(m[0]))
				p.lcFirst.set(lowerASCII(m[0]) - 'a' + 'A')
			}
			switch m {
			case "//":
				flags |= pfLcSlash
			case "#":
				flags |= pfLcHash
			}
		}
	}
	docCmts := l.docCmts()
	for _, m := range docCmts {
		if m != "" {
			p.docFirst.set(m[0])
		}
	}
	bp := l.blockPair()
	blockOpen, blockClose := bp[0], bp[1]
	hasBlock := blockOpen != "" && blockClose != ""
	hasCBlock := blockOpen == "/*" && blockClose == "*/"
	luaBlock := blockOpen == "--[["
	bap := l.blockAltPair()
	blockAltOpen, blockAltCls := bap[0], bap[1]
	p.blockOpen = blockOpen
	p.blockClose = blockClose
	p.blockAltOpen = blockAltOpen
	hasBlockAlt := blockAltOpen != "" && blockAltCls != ""
	if hasBlock {
		flags |= pfHasBlock
	}
	if hasCBlock {
		flags |= pfHasCBlock
	}
	if luaBlock {
		flags |= pfLuaBlock
	}
	if hasBlockAlt {
		flags |= pfHasBlockAlt
	}
	strRules := l.stringRules()
	for i, r := range strRules {
		if i >= int(stateRule)-1 {
			break
		}
		v := int8(i + 1)
		switch r.Quote {
		case '"':
			if p.quoteDbl == 0 {
				p.quoteDbl = v
			}
		case '\'':
			if p.quoteSgl == 0 {
				p.quoteSgl = v
			}
		case '`':
			if p.quoteTick == 0 {
				p.quoteTick = v
			}
		}
	}
	if p.quoteSgl != 0 {
		r := strRules[p.quoteSgl-1]
		if r.Escape == '\\' && !r.MultiLine && !r.Repeat && !r.Pair && !r.DoubleEscape && r.Interp == interpNone {
			flags |= pfSglSimple
		}
	}
	p.keySep = l.keySep
	p.heading = l.heading
	p.rawMask = l.rawMask
	if p.rawMask != 0 {
		for k := rawRust; k <= rawSingleVerbatim; k++ {
			if p.rawMask&(1<<uint(k)) == 0 {
				continue
			}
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
				flags |= pfRawPython
				for _, ch := range []byte{'r', 'R', 'f', 'F', 'b', 'B', 'u', 'U'} {
					p.rawFirst.set(ch)
				}
			case rawSQLDollar:
				p.rawFirst.set('$')
			}
		}
	}
	nestAlt := flags&pfNest != 0 || blockAltOpen == "/+"
	cWideStr := l == cLang || l == cppLang || l == cudaLang
	isLisp := l == lispLang || l == clojureLang || l == watLang || l == schemeLang || l == racketLang || l == fennelLang || l == janetLang
	noSpaceCall := isLisp || l == haskellLang || l == ocamlLang || l == elmLang || l == fsharpLang || l == purescriptLang
	p.lits = l.literals
	if nestAlt {
		flags |= pfNestAlt
	}
	p.hd = l.heredoc
	if l == eexLang {
		flags |= pfHeex
	}
	if l == astroLang {
		flags |= pfAstro
	}
	if cWideStr {
		flags |= pfCWideStr
		p.rawFirst.set('L')
		p.rawFirst.set('u')
		p.rawFirst.set('U')
	}
	if isLisp {
		flags |= pfIsLisp
	}
	if noSpaceCall {
		flags |= pfNoSpaceCall
	}
	if flags&pfInterp != 0 {
		// An interpolated string opens on the raw rule's gate, so one
		// byte test per character covers both.
		p.rawFirst.set('$')
	}
	hasRaw := p.rawMask != 0 || flags&pfInterp != 0 || cWideStr
	if hasRaw {
		flags |= pfHasRaw
	}
	p.atPrefix = l.atPrefix
	if l == perlLang {
		flags |= pfIsPerl
	}
	if l == csharpLang {
		flags |= pfCsGenerics
	}
	switch {
	case p.lits&litJava != 0:
		p.docTag = Tag
	case p.lits&litJS != 0:
		p.docTag = Key
	}
	if l.ctxRule != ctxNone && l != javaLang {
		flags |= pfPlainHooks
	}
	if l.ctxRule != ctxNone {
		flags |= pfCtxRule
	}
	if isDotPropLang(l) {
		flags |= pfDotProp
	}
	switch l {
	case graphqlLang:
		p.preHook = preGraphQL
	case hlslLang:
		p.preHook = preHLSLField
	case protoLang:
		p.preHook = preProto
	case nushellLang:
		p.preHook = preNushell
	case cLang, cppLang, objcLang, cudaLang:
		p.preHook = preCField
	case ocamlLang:
		p.preHook = preOCaml
	case purescriptLang:
		p.preHook = prePureScript
	case erlangLang:
		p.preHook = preErlangAttr
	case gnLang:
		p.preHook = preGN
	case powershellLang:
		p.preHook = prePowerShell
	case tclLang:
		p.preHook = preTcl
	case puppetLang:
		p.preHook = prePuppet
	}
	switch l {
	case powershellLang:
		p.lookupPre = prePsLookup
	case gnLang:
		p.lookupPre = preGNLookup
	}
	switch l {
	case forthLang:
		p.lookupPost = postForth
	case erlangLang:
		p.lookupPost = postErlang
	case promqlLang:
		p.lookupPost = postPromQL
	}
	switch {
	case l == erlangLang:
		p.fbHook = fbErlang
	case l == perlLang:
		p.fbHook = fbPerl
	case l == powershellLang:
		p.fbHook = fbPowerShell
	case l == capnpLang:
		p.fbHook = fbCapnp
	case l == puppetLang:
		p.fbHook = fbPuppet
	case l == tclLang:
		p.fbHook = fbTcl
	case l == rubyLang:
		p.fbHook = fbRuby
	case l == scalaLang:
		p.fbHook = fbScala
	case l == luaLang:
		p.fbHook = fbLua
	case l == cueLang:
		p.fbHook = fbCue
	case l == graphqlLang:
		p.fbHook = fbGraphQL
	case l == protoLang:
		p.fbHook = fbProto
	case l == ocamlLang:
		p.fbHook = fbOCaml
	case l == purescriptLang:
		p.fbHook = fbPureScript
	case l == typstLang:
		p.fbHook = fbTypst
	case p.lits&litRust != 0:
		p.fbHook = fbRust
	}
	if !l.hasFlag(lfHyphen) && !noCase && l != perlLang && p.lits&(litDocker|litShell|litWordSuffix|litMake|litCSS|litYAML) == 0 {
		flags |= pfFastIdent
	}
	if p.heading != 0 || l.hasFlag(lfLineStrBackslash) || l.hasFlag(lfPreproc) || p.lits&(litYAML|litTOML|litDiff|litAsciiDoc) != 0 ||
		l == rubyLang || l == perlLang || l == csvLang || l == gitignoreLang || l == propertiesLang || l == httpLang || l == hurlLang {
		flags |= pfHasLineStart
	}
	if p.lits&(litChar|litRust|litJS|litRuby|litCSS|litYAML|litMarkdown|litSized|litDollar) != 0 {
		flags |= pfHasLitCheck
	}
	for _, em := range l.embeds() {
		if isInlineEmbed(em.Open) {
			flags |= pfHasInlineEmbed
			break
		}
	}
	if flags&pfLcSlash != 0 && !p.docFirst.has('/') && flags&pfCmtFirst == 0 {
		flags |= pfSlashCmt
	}
	if flags&pfLcHash != 0 && !p.docFirst.has('#') && flags&(pfAttrs|pfPreproc|pfCmtFirst) == 0 &&
		(!hasBlock || blockOpen[0] != '#') && (!hasBlockAlt || blockAltOpen[0] != '#') &&
		!p.rawFirst.has('#') && p.lits&(litRust|litJS|litCSS) == 0 {
		flags |= pfHashCmt
	}
	if l.fastScan != fsNone || flags&pfMarkup != 0 {
		flags |= pfBlankNoop
	}
	p.flags = flags
	plainHooks := flags&pfPlainHooks != 0
	cWide := flags&pfCWideStr != 0
	var prof uint64
	localClass := (!plainHooks && flags&pfHints != 0 && p.lookupPost != postPromQL &&
		(p.fbHook == fbNone || p.fbHook == fbRust)) || cWide
	if localClass {
		prof |= spLocalClass
	}
	if l == verilogLang {
		prof |= spVerilog
	}
	if l == cppLang || l == cudaLang {
		prof |= spCppLike
	}
	if p.lookupPost == postPromQL {
		prof |= spPromQL
	}
	p.scanProf = prof
	switch {
	case cWide:
		p.scanKind = skC
	case l == javaLang:
		p.scanKind = skJava
	case l == objcLang:
		p.scanKind = skObjc
	case l == haskellLang:
		p.scanKind = skHaskell
	}
	mask := smDbl | smBackslash
	if p.lits&litPrintf != 0 {
		mask |= smPercent
	}
	if p.lits&litBraceFmt != 0 {
		mask |= smBrace
	}
	p.strMask = mask

	// Build the per-language 256-byte fast dispatch table so normal
	// identifiers (including non-ASCII bytes 128..255), whitespace, digits,
	// punctuation, and operators jump straight to their handler in one load.
	for c := range 128 {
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
	for c := 128; c < 256; c++ {
		p.dispatch[c] = dispIdent
	}
	setDisp := func(c byte) {
		if c < 128 {
			p.dispatch[c] = dispSpecial
		}
	}
	if hasBlock {
		setDisp(blockOpen[0])
	}
	if hasBlockAlt {
		setDisp(blockAltOpen[0])
	}
	if luaBlock {
		p.dispatch['-'] = dispSpecial
	}
	for _, m := range docCmts {
		if m != "" {
			setDisp(m[0])
		}
	}
	for _, m := range lineCmts {
		if m != "" {
			setDisp(m[0])
			if noCase && isASCIILetter(m[0]) {
				p.dispatch[lowerASCII(m[0])] = dispSpecial
				p.dispatch[lowerASCII(m[0])-'a'+'A'] = dispSpecial
			}
		}
	}
	if l.hasFlag(lfBlockScalar) {
		p.dispatch['|'] = dispSpecial
		p.dispatch['>'] = dispSpecial
	}
	if l.hasFlag(lfBackslashCmd) || l.hasFlag(lfBraceStr) || l == markdownLang || p.lits&(litShell|litDocker) != 0 {
		p.dispatch['\\'] = dispSpecial
	}
	if l.hasFlag(lfBraceStr) {
		p.dispatch['{'] = dispSpecial
	}
	if l.atPrefix != atNone {
		p.dispatch['@'] = dispSpecial
	}
	if p.lits&litRust != 0 {
		p.dispatch['#'] = dispSpecial
		p.dispatch['\''] = dispSpecial
	}
	if hasRaw {
		for c := range 128 {
			if p.rawFirst.has(byte(c)) && (flags&pfFastIdent == 0 || charClass[c]&ccLetter == 0) {
				p.dispatch[c] = dispSpecial
			}
		}
	}
	if p.lits&litMarkdown != 0 {
		p.dispatch['`'] = dispSpecial
		p.dispatch['*'] = dispSpecial
		p.dispatch['_'] = dispSpecial
	}
	for _, r := range strRules {
		if r.Quote < 128 {
			p.dispatch[r.Quote] = dispSpecial
		}
	}
	if l.hasFlag(lfAtoms) {
		p.dispatch[':'] = dispSpecial
	}
	if l.hasFlag(lfVars) || p.lits&(litShell|litMake|litDollar) != 0 {
		p.dispatch['$'] = dispSpecial
	}
	if p.lits&(litChar|litSized) != 0 {
		p.dispatch['\''] = dispSpecial
	}
	if l == sqlLang || l == verilogLang {
		p.dispatch['@'] = dispSpecial
	}
	if l == sqlLang {
		p.dispatch['`'] = dispSpecial
		p.dispatch['['] = dispSpecial
	}
	if l == verilogLang {
		p.dispatch['$'] = dispSpecial
	}
	if p.lits&(litJS|litCSS) != 0 {
		p.dispatch['#'] = dispSpecial
	}
	if p.lits&(litRuby|litCSS) != 0 {
		p.dispatch['@'] = dispSpecial
	}
	if p.lits&litRuby != 0 {
		p.dispatch['?'] = dispSpecial
		p.dispatch['%'] = dispSpecial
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
	if l.hasFlag(lfJSX) {
		p.dispatch['<'] = dispSpecial
		p.dispatch['{'] = dispSpecial
		p.dispatch['}'] = dispSpecial
	}
	if l.hasFlag(lfRegex) {
		p.dispatch['/'] = dispSpecial
	}
	if p.hd != hdNone {
		p.dispatch['<'] = dispSpecial
	}
	// Promote common comment and double-quote openers to inline fast dispatch
	// when no conflicting special rule applies.
	if flags&pfLcSlash != 0 && flags&(pfRegex|pfHasBlockAlt|pfCmtFirst) == 0 && p.lits&litCSS == 0 {
		p.dispatch['/'] = dispSlash
	}
	if flags&pfLcHash != 0 && flags&(pfAttrs|pfHashSpace|pfPreproc|pfCmtFirst) == 0 && (!hasBlock || blockOpen[0] != '#') && l != lispLang && p.lits&(litRust|litJS|litCSS) == 0 && !p.rawFirst.has('#') {
		p.dispatch['#'] = dispHash
	}
	if p.quoteDbl != 0 && flags&pfCmtFirst == 0 {
		dr := &strRules[p.quoteDbl-1]
		if dr.Escape == '\\' && !dr.Pair && !dr.DoubleEscape && dr.Interp == interpNone {
			p.dispatch['"'] = dispQuote
		}
	}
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

func wordHashFold(s string) uint32 {
	n := len(s)
	h := uint32(lowerASCII(s[0])) | uint32(lowerASCII(s[n-1]))<<8 | uint32(n)<<16
	if n > 2 {
		h ^= uint32(lowerASCII(s[1]))<<4 ^ uint32(lowerASCII(s[n>>1]))<<12
	}
	x := h * 0x9e3779b1
	return x ^ (x >> 16)
}

func equalFoldLower(lowerStr, word string) bool {
	if len(lowerStr) != len(word) {
		return false
	}
	for i := range len(word) {
		if lowerStr[i] != lowerASCII(word[i]) {
			return false
		}
	}
	return true
}

var wordSectionClass = [6]Class{Keyword, Type, Constant, Boolean, Function, Builtin}

func slotWord(base string, ctx []ctxRule, slot uint32) string {
	off := (slot >> wsOffShift) & wsOffMask
	if Class(slot&0x1f) == ctxSentinel {
		return ctx[off].word
	}
	ln := (slot >> wsLenShift) & 31
	return base[off : off+ln]
}

// isHotWordLang reports whether l uses a compact open-addressed hash table
// (inline 1..7-byte fastTab plus wordTab) instead of the sorted long-tail
// table. Only the main languages and contextual-keyword languages justify the
// static hash slots.
func isHotWordLang(l *Language) bool {
	if l.ctxRule != ctxNone {
		return true
	}
	switch l.name {
	case "go", "rust", "python", "javascript", "typescript", "tsx", "shell",
		"json", "yaml", "toml", "markdown", "c", "cpp", "java", "html", "css":
		return true
	}
	return false
}

func setWordLenMask(mask *[64]uint16, ch byte, ln int, noCase bool) {
	bit := wordLenBit(ln)
	mask[ch&63] |= bit
	if noCase && isASCIILetter(ch) {
		lo := lowerASCII(ch)
		mask[lo&63] |= bit
		mask[(lo-32)&63] |= bit
	}
}

// fastSlotPair returns the two cuckoo slots for key in a table of mask size.
func fastSlotPair(key, seed, mask uint64) (uint64, uint64) {
	h := (key ^ seed) * fastFibMul
	return (h >> 32) & mask, ((h * fastFibMul2) >> 32) & mask
}

func insertFastEntry(tab []uint64, key, val, seed uint64) bool {
	mask := uint64(len(tab) - 1)
	curKey, curVal := key, val
	for kicks := 0; kicks < 64; kicks++ {
		s1, s2 := fastSlotPair(curKey, seed, mask)
		if e := tab[s1]; e&fastKeyMask == curKey {
			tab[s1] = curVal
			return true
		}
		if e := tab[s2]; e&fastKeyMask == curKey {
			tab[s2] = curVal
			return true
		}
		if tab[s1] == 0 {
			tab[s1] = curVal
			return true
		}
		if tab[s2] == 0 {
			tab[s2] = curVal
			return true
		}
		slot := s1
		if kicks&1 != 0 {
			slot = s2
		}
		old := tab[slot]
		tab[slot] = curVal
		curKey, curVal = old&fastKeyMask, old
	}
	return false
}

// fastLookupTab probes the two cuckoo slots for key and returns its class,
// type-declaration flag, and hit status. ftab is non-empty with a power-of-two
// length, so deriving the mask from len keeps both slot accesses bounds-check
// free at inlined call sites.
func fastLookupTab(ftab []uint64, seed, key uint64) (Class, bool, bool) {
	n := len(ftab)
	if n == 0 {
		return Plain, false, false
	}
	mask := uint64(n - 1)
	h := (key ^ seed) * fastFibMul
	e := ftab[(h>>32)&mask]
	if e&fastKeyMask == key {
		return Class((e >> fastClsShift) & 0x1f), e&fastTypeDecl != 0, true
	}
	e = ftab[((h*fastFibMul2)>>32)&mask]
	if e&fastKeyMask == key {
		return Class((e >> fastClsShift) & 0x1f), e&fastTypeDecl != 0, true
	}
	return Plain, false, false
}

func insertWordSlot(tab []uint32, mask uint32, base string, ctx []ctxRule, w string, cls Class, isDecl bool, off int) {
	ln := len(w)
	h := wordHash(w)
	packed := uint32(cls) | uint32(ln)<<wsLenShift | uint32(off)<<wsOffShift | (h>>wsTagShift)<<wsTagShift
	if isDecl {
		packed |= wsTypeDecl
	}
	for slot := h & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e == 0 || slotWord(base, ctx, e) == w {
			tab[slot] = packed
			return
		}
	}
}

func insertCtxSlot(tab []uint32, mask uint32, base string, ctx []ctxRule, k int) {
	w := ctx[k].word
	h := wordHash(w)
	packed := uint32(ctxSentinel) | uint32(len(w))<<wsLenShift | uint32(k)<<wsOffShift | (h>>wsTagShift)<<wsTagShift
	for slot := h & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e == 0 || slotWord(base, ctx, e) == w {
			tab[slot] = packed
			return
		}
	}
}

// initWordTables fills the static word-lookup representation for l. Hot
// languages share static hash-table pools matching the original open-addressed
// layout; the long tail stores compact sorted entries that reference l.words
// (or l.base.words) directly, avoiding duplicated word strings.
func initWordTables(p *prepared, l *Language, fastUsed, tabUsed, sortedUsed *int) {
	noCase := l.hasFlag(lfNoCase)
	ctx := l.ctxRules()

	var srcs [2]string
	nsrc := 0
	if l.base != nil && l.base.words != "" {
		srcs[nsrc] = l.base.words
		nsrc++
	}
	if l.words != "" {
		srcs[nsrc] = l.words
		nsrc++
	}
	if nsrc == 0 && len(ctx) == 0 {
		return
	}

	hot := isHotWordLang(l) && !noCase && nsrc <= 1
	if hot {
		initHashWordTables(p, l, srcs[:nsrc], ctx, fastUsed, tabUsed)
		return
	}
	initSortedWordTables(p, l, srcs[:nsrc], noCase, sortedUsed)
}

func initHashWordTables(p *prepared, l *Language, srcs []string, ctx []ctxRule, fastUsed, tabUsed *int) {
	noCase := false
	useFast := l.fastScan == fsCode || l.fastScan == fsJS || l.fastScan == fsShell
	wordBase := ""
	if len(srcs) == 1 {
		wordBase = srcs[0]
	}
	p.wordBase = wordBase

	nShort, nLong := 0, 0
	for si := range srcs {
		s := srcs[si]
		for i := 0; i < len(s); {
			c := s[i]
			if c == ' ' || c == '|' || c == '\t' || c == '\n' {
				i++
				continue
			}
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '|' && s[i] != '\t' && s[i] != '\n' {
				i++
			}
			if useFast && i-start <= 7 {
				nShort++
			} else {
				nLong++
			}
		}
	}
	for k := range ctx {
		if len(ctx[k].word) == 0 || len(ctx[k].word) > 31 {
			continue
		}
		if useFast && len(ctx[k].word) <= 7 {
			nShort++
		} else {
			nLong++
		}
	}
	if nShort == 0 && nLong == 0 {
		return
	}

	if nShort > 0 {
		fsize := uint64(8)
		fneed := uint64(nShort*2 + 1)
		for fsize < fneed {
			fsize <<= 1
		}
		p.fastTab = fastPool[*fastUsed : *fastUsed+int(fsize)]
		*fastUsed += int(fsize)
	}
	var mask uint32
	if nLong > 0 {
		size := uint32(8)
		need := uint32(nLong*2 + 1)
		for size < need {
			size <<= 1
		}
		mask = size - 1
		p.wordTab = wordTabPool[*tabUsed : *tabUsed+int(size)]
		*tabUsed += int(size)
	}

	nFast := 0
	for si := range srcs {
		s := srcs[si]
		sec := 0
		for i := 0; i < len(s); {
			c := s[i]
			if c == '|' {
				sec++
				i++
				continue
			}
			if c == ' ' || c == '\t' || c == '\n' {
				i++
				continue
			}
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '|' && s[i] != '\t' && s[i] != '\n' {
				i++
			}
			ln := i - start
			if ln == 0 || ln > 31 || sec >= len(wordSectionClass) {
				continue
			}
			w := s[start:i]
			cls := wordSectionClass[sec]
			isDecl := (cls == Keyword || (l == pythonLang && w == "type")) && isTypeDeclWord(w)
			if useFast && ln <= 7 {
				key := packWord7(w)
				val := key | uint64(cls)<<fastClsShift
				if isDecl {
					val |= fastTypeDecl
				}
				fastScratch[nFast][0], fastScratch[nFast][1] = key, val
				nFast++
			} else {
				insertWordSlot(p.wordTab, mask, wordBase, ctx, w, cls, isDecl, start)
			}
			setWordLenMask(&p.wordLenMask, w[0], ln, noCase)
		}
	}
	for k := range ctx {
		w := ctx[k].word
		if w == "" || len(w) > 31 {
			continue
		}
		if useFast && len(w) <= 7 {
			key := packWord7(w)
			fastScratch[nFast][0] = key
			fastScratch[nFast][1] = key | uint64(ctxSentinel)<<fastClsShift
			nFast++
		} else {
			insertCtxSlot(p.wordTab, mask, wordBase, ctx, k)
		}
		setWordLenMask(&p.wordLenMask, w[0], len(w), noCase)
	}
	if nFast > 0 {
		seed := uint64(0x9e3779b97f4a7c15)
		for attempt := 0; ; attempt++ {
			clear(p.fastTab)
			ok := true
			for j := 0; j < nFast; j++ {
				if !insertFastEntry(p.fastTab, fastScratch[j][0], fastScratch[j][1], seed) {
					ok = false
					break
				}
			}
			if ok {
				p.fastSeed = seed
				break
			}
			if attempt == 63 {
				panic("crayon: no collision-free fast word table seed")
			}
			seed = seed*0x9e3779b97f4a7c15 + 0xbf58476d1ce4e5b9
		}
	}
}

func initSortedWordTables(p *prepared, l *Language, srcs []string, noCase bool, sortedUsed *int) {
	// Count entries exactly as they will be stored.
	n := 0
	for si := range srcs {
		s := srcs[si]
		sec := 0
		for i := 0; i < len(s); {
			c := s[i]
			if c == '|' {
				sec++
				i++
				continue
			}
			if c == ' ' || c == '\t' || c == '\n' {
				i++
				continue
			}
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '|' && s[i] != '\t' && s[i] != '\n' {
				i++
			}
			if i-start <= 31 && sec < len(wordSectionClass) {
				n++
			}
		}
	}
	if n == 0 {
		return
	}
	startIdx := *sortedUsed
	p.wordSorted = wordSortedPool[startIdx : startIdx+n]
	*sortedUsed = startIdx + n

	idx := 0
	for si := range srcs {
		s := srcs[si]
		baseBit := uint32(0)
		if l.base != nil && l.base.words == s {
			baseBit = weBase
		}
		sec := 0
		for i := 0; i < len(s); {
			c := s[i]
			if c == '|' {
				sec++
				i++
				continue
			}
			if c == ' ' || c == '\t' || c == '\n' {
				i++
				continue
			}
			start := i
			for i < len(s) && s[i] != ' ' && s[i] != '|' && s[i] != '\t' && s[i] != '\n' {
				i++
			}
			ln := i - start
			if ln == 0 || ln > 31 || sec >= len(wordSectionClass) {
				continue
			}
			w := s[start:i]
			cls := wordSectionClass[sec]
			isDecl := (cls == Keyword || (l == pythonLang && w == "type")) && isTypeDeclWord(w)
			e := uint32(start) | uint32(ln)<<weLenShift | uint32(cls)<<weClsShift | baseBit
			if isDecl {
				e |= weDecl
			}
			p.wordSorted[idx] = e
			idx++
			setWordLenMask(&p.wordLenMask, w[0], ln, noCase)
		}
	}
	if len(p.wordSorted) > 1 {
		sortWordEntries(p.wordSorted, l, noCase)
	}
}

func wordEntryString(l *Language, e uint32) string {
	src := l.words
	if e&weBase != 0 {
		src = l.base.words
	}
	off := int(e & weOffMask)
	ln := int((e >> weLenShift) & 0x1f)
	return src[off : off+ln]
}

func wordEntryLess(l *Language, a, b uint32, noCase bool) bool {
	wa := wordEntryString(l, a)
	wb := wordEntryString(l, b)
	n := min(len(wa), len(wb))
	for i := range n {
		ca, cb := wa[i], wb[i]
		if noCase {
			ca, cb = lowerASCII(ca), lowerASCII(cb)
		}
		if ca != cb {
			return ca < cb
		}
	}
	if len(wa) != len(wb) {
		return len(wa) < len(wb)
	}
	// Own words sort before inherited base words so an override wins.
	ab, bb := a&weBase, b&weBase
	if ab != bb {
		return ab == 0
	}
	return a < b
}

func siftWordEntries(tab []uint32, root, n int, l *Language, noCase bool) {
	for {
		child := root*2 + 1
		if child >= n {
			return
		}
		if child+1 < n && wordEntryLess(l, tab[child], tab[child+1], noCase) {
			child++
		}
		if !wordEntryLess(l, tab[root], tab[child], noCase) {
			return
		}
		tab[root], tab[child] = tab[child], tab[root]
		root = child
	}
}

// sortWordEntries is a non-allocating heapsort over a language's compact word
// entries.
func sortWordEntries(tab []uint32, l *Language, noCase bool) {
	n := len(tab)
	for i := n/2 - 1; i >= 0; i-- {
		siftWordEntries(tab, i, n, l, noCase)
	}
	for end := n - 1; end > 0; end-- {
		tab[0], tab[end] = tab[end], tab[0]
		siftWordEntries(tab, 0, end, l, noCase)
	}
}

func isTypeDeclWord(w string) bool {
	if len(w) < 4 || len(w) > 9 {
		return false
	}
	switch w {
	case "class", "data", "default", "enum", "impl", "interface", "namespace",
		"newtype", "protocol", "record", "struct", "trait", "type", "union":
		return true
	}
	return false
}

// lookupWordProbe continues probing wordTab from (h+1)&mask after a first-slot
// hash collision or handles a ctxSentinel match on the first slot.
//
//go:noinline
func (p *prepared) lookupWordProbe(word string, h uint32) (Class, bool, bool) {
	tab := p.wordTab
	if len(tab) == 0 {
		return Plain, false, false
	}
	n := len(word)
	mask := uint32(len(tab) - 1)
	base := p.wordBase
	tagLen := (h>>wsTagShift)<<wsTagShift | uint32(n)<<wsLenShift
	for slot := h & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e == 0 {
			return Plain, false, false
		}
		if e&wsTagLenM == tagLen {
			cls := Class(e & 0x1f)
			off := (e >> wsOffShift) & wsOffMask
			if cls == ctxSentinel {
				if p.l.ctxRules()[off].word == word {
					return ctxSentinel, false, true
				}
				continue
			}
			if base[off:off+uint32(n)] == word {
				return cls, e&wsTypeDecl != 0, true
			}
		}
	}
}

// compareFoldWord compares candidate (which may contain uppercase ASCII)
// against keyLower, returning -1, 0, or 1 in lexicographic order.
//
//go:noinline
func compareFoldWord(candidate, keyLower string) int {
	n := min(len(candidate), len(keyLower))
	for i := range n {
		ca, cb := lowerASCII(candidate[i]), keyLower[i]
		if ca != cb {
			if ca < cb {
				return -1
			}
			return 1
		}
	}
	if len(candidate) < len(keyLower) {
		return -1
	}
	if len(candidate) > len(keyLower) {
		return 1
	}
	return 0
}

// lookupWordSorted binary-searches the compact sorted word entries used by
// long-tail languages. Contextual entries surface as ctxSentinel.
func (p *prepared) lookupWordSorted(word string) (Class, bool, bool) {
	tab := p.wordSorted
	if len(tab) == 0 || len(word) == 0 || len(word) > 31 {
		return Plain, false, false
	}
	l := p.l
	noCase := p.has(pfNoCase)
	key := word
	if noCase {
		var lowerBuf [32]byte
		for i := range len(word) {
			lowerBuf[i] = lowerASCII(word[i])
		}
		key = string(lowerBuf[:len(word)])
	}
	lo, hi := 0, len(tab)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		e := tab[mid]
		cand := wordEntryString(l, e)
		var cmp int
		if noCase {
			cmp = compareFoldWord(cand, key)
		} else if cand < word {
			cmp = -1
		} else if cand > word {
			cmp = 1
		}
		if cmp < 0 {
			lo = mid + 1
		} else if cmp > 0 {
			hi = mid
		} else {
			cls := Class((e >> weClsShift) & 0x1f)
			if cls == ctxSentinel {
				return ctxSentinel, false, true
			}
			return cls, e&weDecl != 0, true
		}
	}
	return Plain, false, false
}

// lookupWordFast probes a case-sensitive language's word table directly,
// returning (class, hit). Contextual entries return (ctxSentinel, true).
func (p *prepared) lookupWordFast(word string) (Class, bool) {
	n := len(word)
	if n <= 7 && len(p.fastTab) > 0 {
		key := packWord7(word)
		cls, _, hit := fastLookupTab(p.fastTab, p.fastSeed, key)
		return cls, hit
	}
	if len(p.wordTab) == 0 {
		if len(p.wordSorted) > 0 {
			cls, _, hit := p.lookupWordSorted(word)
			return cls, hit
		}
		return Plain, false
	}
	cls, _, hit := p.lookupWordProbe(word, wordHash(word))
	return cls, hit
}

// lookupWord looks up word in p's word tables using the per-first-byte length
// bitmask to reject non-keywords without hashing. Contextual entries count as misses.
func (p *prepared) lookupWord(word string) (Class, bool) {
	n := len(word)
	if n == 0 || n > 31 || p.wordLenMask[word[0]&63]&wordLenBit(n) == 0 {
		return Plain, false
	}
	if p.has(pfNoCase) {
		return p.lookupWordNoCase(word)
	}
	cls, hit := p.lookupWordFast(word)
	if !hit || cls == ctxSentinel {
		return Plain, false
	}
	return cls, true
}

// lookupWordCtx is like lookupWord, except contextual keyword entries return
// (ctxSentinel, true) so positional rules can classify them.
func (p *prepared) lookupWordCtx(word string) (Class, bool) {
	n := len(word)
	if n == 0 || n > 31 || p.wordLenMask[word[0]&63]&wordLenBit(n) == 0 {
		return Plain, false
	}
	if p.has(pfNoCase) {
		return p.lookupWordNoCase(word)
	}
	return p.lookupWordFast(word)
}

func (p *prepared) lookupWordNoCase(word string) (Class, bool) {
	cls, _, hit := p.lookupWordNoCaseProbe(word)
	if !hit || cls == ctxSentinel {
		return Plain, false
	}
	return cls, true
}

// lookupWordNoCaseProbe is lookupWordNoCase optionally reporting the
// type-declaration flag and surfacing contextual entries as ctxSentinel.
func (p *prepared) lookupWordNoCaseProbe(word string) (Class, bool, bool) {
	n := len(word)
	tab := p.wordTab
	if n == 0 || n > 31 {
		return Plain, false, false
	}
	if len(tab) == 0 {
		if len(p.wordSorted) > 0 {
			return p.lookupWordSorted(word)
		}
		return Plain, false, false
	}
	h := wordHashFold(word)
	mask := uint32(len(tab) - 1)
	base := p.wordBase
	tagLen := (h>>wsTagShift)<<wsTagShift | uint32(n)<<wsLenShift
	for slot := h & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e == 0 {
			return Plain, false, false
		}
		if e&wsTagLenM == tagLen {
			cls := Class(e & 0x1f)
			off := (e >> wsOffShift) & wsOffMask
			if cls == ctxSentinel {
				if equalFoldLower(p.l.ctxRules()[off].word, word) {
					return ctxSentinel, false, true
				}
				continue
			}
			if equalFoldLower(base[off:off+uint32(n)], word) {
				return cls, e&wsTypeDecl != 0, true
			}
		}
	}
}
