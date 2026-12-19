package crayon

// Line comment preset indices for Language.lineCmt.
const (
	cmtNone uint8 = iota
	cmtSlash
	cmtSemiHash
	cmtHash
	cmtBang
	cmtDash
	cmtDblSemi
	cmtSemi
	cmtPercent
	cmtBatch
	cmtQuote
	cmtVB
	cmtSlashHash
	cmtHashSlash
	cmtDotDot
	cmtDblPercent
	cmtBackslash
	cmtDashHash
)

var lineCmtPairs = [...][2]string{
	cmtNone:       {},
	cmtSlash:      {"//", ""},
	cmtSemiHash:   {";", "#"},
	cmtHash:       {"#", ""},
	cmtBang:       {"!", ""},
	cmtDash:       {"--", ""},
	cmtDblSemi:    {";;", ""},
	cmtSemi:       {";", ""},
	cmtPercent:    {"%", ""},
	cmtBatch:      {"::", "REM"},
	cmtQuote:      {"\"", ""},
	cmtVB:         {"'", "REM"},
	cmtSlashHash:  {"//", "#"},
	cmtHashSlash:  {"#", "//"},
	cmtDotDot:     {"..", ""},
	cmtDblPercent: {"%%", ""},
	cmtBackslash:  {"\\ ", ""},
	cmtDashHash:   {"--", "#"},
}

// Doc comment preset indices for Language.docCmt.
const (
	docNone uint8 = iota
	docRust
	docTripleSlash
	docQuadSlash
	docDblHash
)

var docCmtPairs = [...][2]string{
	docNone:        {},
	docRust:        {"///", "//!"},
	docTripleSlash: {"///", ""},
	docQuadSlash:   {"////", "///"},
	docDblHash:     {"##", ""},
}

// Block comment preset indices for Language.block and Language.blockAlt.
const (
	blkNone uint8 = iota
	blkC
	blkD
	blkNim
	blkWat
	blkPascal
	blkML
	blkLua
	blkHTML
	blkHaskell
	blkJulia
	blkPS
	blkLisp
	blkCMake
	blkForth
)

var blockPairs = [...][2]string{
	blkNone:    {},
	blkC:       {"/*", "*/"},
	blkD:       {"/+", "+/"},
	blkNim:     {"#[", "]#"},
	blkWat:     {"(;", ";)"},
	blkPascal:  {"{", "}"},
	blkML:      {"(*", "*)"},
	blkLua:     {"--[[", "]]"},
	blkHTML:    {"<!--", "-->"},
	blkHaskell: {"{-", "-}"},
	blkJulia:   {"#=", "=#"},
	blkPS:      {"<#", "#>"},
	blkLisp:    {"#|", "|#"},
	blkCMake:   {"#[[", "]]"},
	blkForth:   {"( ", ")"},
}

// String rule preset indices for Language.strRule.
const (
	strNone uint8 = iota
	strSet1
	strSet2
	strSet3
	strSet4
	strSet5
	strSet6
	strSet7
	strSet8
	strSet9
	strSet10
	strSet11
	strSet12
	strSet13
	strSet14
	strSet15
	strSet16
	strSet17
	strSet18
	strSet19
	strSet20
	strSet21
	strSet22
	strSet23
	strSet24
	strSet25
	strSet26
	strSet27
	strSet28
	strSet29
	strSet30
	strSet31
	strSet32
	strSet33
	strSet34
	strSet35
	strSet36
	strSet37
)

var strRulePool = [...]stringRule{
	{Quote: '"', Escape: '\\'},
	{Quote: '\'', Escape: '\\'},
	{Quote: '`', MultiLine: true},
	{Quote: '"', Escape: '\\', MultiLine: true},
	{Quote: '"', Escape: '\\'},
	{Quote: '\'', Escape: '\\'},
	{Quote: '"', Escape: '\\', Repeat: true},
	{Quote: '\'', Escape: '\\'},
	{Quote: '"', Escape: '\\', Interp: interpHashBrace},
	{Quote: '\'', Escape: '\\'},
	{Quote: '\'', DoubleEscape: true},
	{Quote: '"', DoubleEscape: true},
	{Quote: '"', Escape: '\\'},
	{Quote: '"', Escape: '\\', Repeat: true},
	{Quote: '\'', Escape: '\\', Repeat: true},
	{Quote: '"', DoubleEscape: true},
	{Quote: '\'', DoubleEscape: true},
	{Quote: '"', Escape: '\\', MultiLine: true, Interp: interpHashBrace},
	{Quote: '\'', Escape: '\\', MultiLine: true},
	{Quote: '"', Escape: '\\', MultiLine: true, Interp: interpShell},
	{Quote: '\'', MultiLine: true},
	{Quote: '"', Escape: '\\', Repeat: true, Interp: interpDollarVar},
	{Quote: '\'', Escape: '\\'},
	{Quote: '"', Escape: '\\', Repeat: true, Interp: interpBackslash},
	{Quote: '"', Escape: '\\', Repeat: true, Interp: interpDollarVar},
	{Quote: '\'', Escape: '\\', Repeat: true, Interp: interpDollarVar},
	{Quote: '"', Escape: '\\', Repeat: true, Interp: interpHashBrace},
	{Quote: '\'', Escape: '\\'},
	{Quote: '"', MultiLine: true},
	{Quote: '\'', MultiLine: true},
	{Quote: '"', Escape: '\\', Repeat: true},
	{Quote: '"', Escape: '\\', Interp: interpDollarVar},
	{Quote: '\'', Escape: '\\'},
	{Quote: '"', Escape: '`', Interp: interpShell},
	{Quote: '\'', DoubleEscape: true},
	{Quote: '"', Escape: '\\', Repeat: true, Interp: interpDollarVar},
	{Quote: '\'', Escape: '\\', Repeat: true},
	{Quote: '"'},
	{Quote: '"', Escape: '\\'},
	{Quote: '\'', DoubleEscape: true},
	{Quote: '"', Escape: '\\'},
	{Quote: '\'', Escape: '\\'},
	{Quote: '`', Escape: '\\', Interp: interpBraceLuau},
	{Quote: '"', Escape: '\\'},
	{Quote: '\''},
	{Quote: '`'},
	{Quote: '"', Escape: '\\'},
	{Quote: '\'', Escape: '\\'},
	{Quote: '`', Escape: '\\', MultiLine: true, Interp: interpDollarBrace},
	{Quote: '"', Escape: '\\', MultiLine: true, Interp: interpDollarVar},
	{Quote: '\'', Escape: '\\', MultiLine: true},
	{Quote: '"', Escape: '\\', Interp: interpDollarBrace},
	{Quote: '"', Escape: '\\'},
	{Quote: '\''},
	{Quote: '\'', MultiLine: true, DoubleEscape: true},
	{Quote: '"', DoubleEscape: true},
	{Quote: '"', Escape: '\\', Repeat: true},
	{Quote: '\'', Repeat: true},
	{Quote: '"', Escape: '\\', Interp: interpDollarBrace},
	{Quote: '\'', MultiLine: true, Pair: true, Interp: interpDollarBrace},
	{Quote: '`', Repeat: true},
	{Quote: '"'},
	{Quote: '\''},
	{Quote: '"', Escape: '\\', MultiLine: true},
	{Quote: '`', Repeat: true},
	{Quote: '"', Escape: '\\', Repeat: true, Interp: interpBackslash},
	{Quote: '\'', Escape: '\\', Repeat: true, Interp: interpBackslash},
	{Quote: '"', Escape: '\\'},
	{Quote: '`', MultiLine: true},
}

var strRuleSpans = [...][2]uint8{
	strNone:  {0, 0},
	strSet1:  {0, 3},
	strSet2:  {3, 4},
	strSet3:  {4, 6},
	strSet4:  {6, 8},
	strSet5:  {8, 10},
	strSet6:  {10, 12},
	strSet7:  {12, 13},
	strSet8:  {13, 15},
	strSet9:  {15, 16},
	strSet10: {16, 17},
	strSet11: {17, 19},
	strSet12: {19, 21},
	strSet13: {21, 23},
	strSet14: {23, 24},
	strSet15: {24, 26},
	strSet16: {26, 28},
	strSet17: {28, 30},
	strSet18: {30, 31},
	strSet19: {31, 33},
	strSet20: {33, 35},
	strSet21: {35, 37},
	strSet22: {37, 38},
	strSet23: {38, 40},
	strSet24: {40, 43},
	strSet25: {43, 46},
	strSet26: {46, 49},
	strSet27: {49, 51},
	strSet28: {51, 52},
	strSet29: {52, 54},
	strSet30: {54, 56},
	strSet31: {56, 58},
	strSet32: {58, 60},
	strSet33: {60, 61},
	strSet34: {61, 63},
	strSet35: {63, 65},
	strSet36: {65, 67},
	strSet37: {67, 69},
}

// Embedded language preset indices for Language.embed.
const (
	embNone uint8 = iota
	embEEx
	embPHP
	embHtml
	embAstro
	embJinja
	embHandlebars
	embErb
	embEjs
	embLiquid
	embFence
	embBacktickFence
)

var (
	fenceEmbeds         = []embedRule{{Fence: true}}
	backtickFenceEmbeds = []embedRule{{Fence: true, BacktickOnly: true}}
	eexEmbeds           = []embedRule{
		{Open: "<%#", Close: "%>", Lang: nil, OpenClass: Punct, CloseClass: Punct},
		{Open: "<%=", Close: "%>", Lang: elixirLang, OpenClass: Punct, CloseClass: Punct},
		{Open: "<%", Close: "%>", Lang: elixirLang, OpenClass: Punct, CloseClass: Punct},
		{Open: "<script", Close: "</script", Lang: javascriptLang},
		{Open: "<style", Close: "</style", Lang: cssLang},
	}
	phpPageEmbeds = []embedRule{
		{Open: "<?php", Close: "?>", Lang: phpLang},
		{Open: "<?=", Close: "?>", Lang: phpLang},
		{Open: "<?", Close: "?>", Lang: phpLang},
		{Open: "<script", Close: "</script", Lang: javascriptLang},
		{Open: "<style", Close: "</style", Lang: cssLang},
	}
)

//go:noinline
func (l *Language) embeds() []embedRule {
	switch l.embed {
	case embEEx:
		return eexEmbeds
	case embPHP:
		return phpPageEmbeds
	case embHtml:
		return htmlEmbeds
	case embAstro:
		return astroEmbeds
	case embJinja:
		return jinjaEmbeds
	case embHandlebars:
		return handlebarsEmbeds
	case embErb:
		return erbEmbeds
	case embEjs:
		return ejsEmbeds
	case embLiquid:
		return liquidEmbeds
	case embFence:
		return fenceEmbeds
	case embBacktickFence:
		return backtickFenceEmbeds
	}
	return nil
}

// Contextual keyword rule preset indices for Language.ctxRule.
const (
	ctxNone uint8 = iota
	ctxJava
	ctxJs
)

//go:noinline
func (l *Language) ctxRules() []ctxRule {
	switch l.ctxRule {
	case ctxJava:
		return javaContextual
	case ctxJs:
		return jsContextual
	}
	return nil
}

//go:noinline
func (l *Language) lineCmts() [2]string { return lineCmtPairs[l.lineCmt] }

//go:noinline
func (l *Language) docCmts() [2]string { return docCmtPairs[l.docCmt] }

//go:noinline
func (l *Language) blockPair() [2]string    { return blockPairs[l.block] }
func (l *Language) blockAltPair() [2]string { return blockPairs[l.blockAlt] }

//go:noinline
func (l *Language) stringRules() []stringRule {
	r := strRuleSpans[l.strRule]
	return strRulePool[r[0]:r[1]]
}
func (l *Language) hasFlag(f langFlags) bool { return l.flags&f != 0 }
