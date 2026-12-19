package semantic_test

import (
	"slices"
	"strings"
	"testing"

	"samouly.fun/twig/crayon"
	"samouly.fun/twig/crayon/semantic"
	"samouly.fun/twig/crayon/theme"
)

func TestDefaultLegendAndValidation(t *testing.T) {
	legend := semantic.DefaultLegend()
	wantTypes := []string{
		"keyword", "type", "function", "variable", "string", "number",
		"comment", "operator", "namespace", "parameter", "property", "macro",
		"modifier", "decorator", "label", "regexp",
	}
	if !slices.Equal(legend.TokenTypes, wantTypes) {
		t.Fatalf("DefaultLegend TokenTypes = %v, want %v", legend.TokenTypes, wantTypes)
	}
	wantMods := []string{
		"declaration", "definition", "readonly", "static", "deprecated",
		"abstract", "async", "modification", "documentation", "defaultLibrary",
	}
	if !slices.Equal(legend.TokenModifiers, wantMods) {
		t.Fatalf("DefaultLegend TokenModifiers = %v, want %v", legend.TokenModifiers, wantMods)
	}
	if err := legend.Validate(); err != nil {
		t.Fatalf("DefaultLegend Validate error: %v", err)
	}

	// DefaultLegend must return fresh slices on each call.
	legend.TokenTypes[0] = "mutated"
	if semantic.DefaultLegend().TokenTypes[0] != "keyword" {
		t.Fatalf("DefaultLegend returned shared mutable slice")
	}

	if semantic.Keyword != semantic.TokenTypeKeyword || semantic.Type != semantic.TokenTypeType ||
		semantic.Function != semantic.TokenTypeFunction || semantic.Variable != semantic.TokenTypeVariable ||
		semantic.String != semantic.TokenTypeString || semantic.Number != semantic.TokenTypeNumber ||
		semantic.Comment != semantic.TokenTypeComment || semantic.Operator != semantic.TokenTypeOperator ||
		semantic.Namespace != semantic.TokenTypeNamespace || semantic.Parameter != semantic.TokenTypeParameter ||
		semantic.Property != semantic.TokenTypeProperty || semantic.Macro != semantic.TokenTypeMacro ||
		semantic.Modifier != semantic.TokenTypeModifier || semantic.Decorator != semantic.TokenTypeDecorator ||
		semantic.Label != semantic.TokenTypeLabel || semantic.Regexp != semantic.TokenTypeRegexp {
		t.Fatalf("token type aliases do not match TokenType constants")
	}

	invalid := []semantic.Legend{
		{},
		{TokenTypes: []string{""}},
		{TokenTypes: []string{"keyword", "keyword"}},
		{TokenTypes: []string{"keyword"}, TokenModifiers: []string{""}},
		{TokenTypes: []string{"keyword"}, TokenModifiers: []string{"readonly", "readonly"}},
	}
	for i, l := range invalid {
		if err := l.Validate(); err == nil {
			t.Fatalf("invalid legend %d validated successfully: %+v", i, l)
		}
	}
	if err := (semantic.Legend{TokenTypes: []string{"keyword"}}).Validate(); err != nil {
		t.Fatalf("legend without modifiers should be valid: %v", err)
	}
}

func TestMapClass(t *testing.T) {
	tests := []struct {
		class crayon.Class
		typ   semantic.TokenType
		mods  []string
	}{
		{crayon.Keyword, semantic.TokenTypeKeyword, nil},
		{crayon.Type, semantic.TokenTypeType, nil},
		{crayon.Function, semantic.TokenTypeFunction, nil},
		{crayon.String, semantic.TokenTypeString, nil},
		{crayon.Escape, semantic.TokenTypeString, nil},
		{crayon.Number, semantic.TokenTypeNumber, nil},
		{crayon.Constant, semantic.TokenTypeVariable, []string{"readonly"}},
		{crayon.Boolean, semantic.TokenTypeKeyword, nil},
		{crayon.Key, semantic.TokenTypeProperty, nil},
		{crayon.Tag, semantic.TokenTypeType, nil},
		{crayon.Comment, semantic.TokenTypeComment, nil},
		{crayon.Doc, semantic.TokenTypeComment, []string{"documentation"}},
		{crayon.Operator, semantic.TokenTypeOperator, nil},
		{crayon.Punct, semantic.TokenTypeOperator, nil},
		{crayon.Directive, semantic.TokenTypeMacro, nil},
		{crayon.Attribute, semantic.TokenTypeDecorator, nil},
		{crayon.Builtin, semantic.TokenTypeVariable, []string{"defaultLibrary"}},
		{crayon.Heading, semantic.TokenTypeKeyword, nil},
		{crayon.Macro, semantic.TokenTypeMacro, nil},
		{crayon.Label, semantic.TokenTypeLabel, nil},
		{crayon.Regex, semantic.TokenTypeRegexp, nil},
		{crayon.Property, semantic.TokenTypeProperty, nil},
	}
	for _, tt := range tests {
		got, ok := semantic.MapClass(tt.class)
		if !ok {
			t.Fatalf("MapClass(%s) not mapped", tt.class)
		}
		if got.Type != tt.typ || !slices.Equal(got.Modifiers, tt.mods) {
			t.Fatalf("MapClass(%s) = (%s, %v), want (%s, %v)", tt.class, got.Type, got.Modifiers, tt.typ, tt.mods)
		}
	}
	for _, omitted := range []crayon.Class{crayon.Plain, crayon.ClassCount, crayon.Class(200)} {
		if got, ok := semantic.MapClass(omitted); ok {
			t.Fatalf("MapClass(%d) should be omitted, got %+v", omitted, got)
		}
	}
	// Modifier slices returned by MapClass must be independent.
	first, _ := semantic.MapClass(crayon.Constant)
	first.Modifiers[0] = "mutated"
	second, _ := semantic.MapClass(crayon.Constant)
	if second.Modifiers[0] != "readonly" {
		t.Fatalf("MapClass returned shared modifier slice: %v", second.Modifiers)
	}
}

func TestEncoderUTF16AndDeltaEncoding(t *testing.T) {
	legend := semantic.DefaultLegend()
	typeIdx := legendIndex(t, legend.TokenTypes, "keyword")
	typeStr := legendIndex(t, legend.TokenTypes, "string")
	typeFn := legendIndex(t, legend.TokenTypes, "function")
	typeProp := legendIndex(t, legend.TokenTypes, "property")
	typeNum := legendIndex(t, legend.TokenTypes, "number")

	enc, err := semantic.NewEncoder(legend)
	if err != nil {
		t.Fatalf("NewEncoder error: %v", err)
	}
	// "a😀b": UTF-16 columns are a=0, 😀=1 (2 units), b=3; total 4 units.
	line0 := "a😀b"
	if err := enc.AddLine(0, line0, []crayon.Span{
		{Start: 0, End: 1, Class: crayon.Keyword},
		{Start: 1, End: 5, Class: crayon.String},
		{Start: 5, End: 6, Class: crayon.Function},
	}); err != nil {
		t.Fatalf("AddLine(0) error: %v", err)
	}
	// "éx": UTF-16 columns are é=0 (byte 2), x=1 (byte 2); total 2 units.
	line2 := "éx"
	if err := enc.AddLine(2, line2, []crayon.Span{
		{Start: 0, End: 2, Class: crayon.Property},
		{Start: 2, End: 3, Class: crayon.Number},
	}); err != nil {
		t.Fatalf("AddLine(2) error: %v", err)
	}

	want := []int{
		0, 0, 1, typeIdx, 0,
		0, 1, 2, typeStr, 0,
		0, 2, 1, typeFn, 0,
		2, 0, 1, typeProp, 0,
		0, 1, 1, typeNum, 0,
	}
	got := enc.Tokens()
	if !slices.Equal(got, want) {
		t.Fatalf("Tokens = %v, want %v", got, want)
	}
	// Tokens returns a copy.
	got[0] = 99
	if enc.Tokens()[0] != 0 {
		t.Fatalf("Tokens returned internal slice")
	}

	decoded := decodeLSP(t, enc.Tokens())
	if len(decoded) != 5 {
		t.Fatalf("decoded %d tokens, want 5", len(decoded))
	}
	if decoded[1].line != 0 || decoded[1].start != 1 || decoded[1].length != 2 {
		t.Fatalf("emoji token decoded = %+v", decoded[1])
	}
	if decoded[4].line != 2 || decoded[4].start != 1 || decoded[4].length != 1 {
		t.Fatalf("accented token decoded = %+v", decoded[4])
	}

	var nilEnc *semantic.Encoder
	if err := nilEnc.AddLine(0, "x", nil); err == nil {
		t.Fatalf("nil Encoder AddLine should error")
	}
	if got := nilEnc.Tokens(); len(got) != 0 {
		t.Fatalf("nil Encoder Tokens = %v", got)
	}
}

func TestEncoderClippingOverlapsModifiersAndErrors(t *testing.T) {
	legend := semantic.DefaultLegend()
	typeIdx := legendIndex(t, legend.TokenTypes, "keyword")

	enc, err := semantic.NewEncoder(legend)
	if err != nil {
		t.Fatalf("NewEncoder error: %v", err)
	}
	// Unsorted, out-of-range, overlapping, empty, Plain, and unknown spans.
	if err := enc.AddLine(0, "abcdef", []crayon.Span{
		{Start: 4, End: 10, Class: crayon.Keyword},
		{Start: 0, End: 3, Class: crayon.String},
		{Start: 2, End: 5, Class: crayon.Number},
		{Start: 0, End: 0, Class: crayon.Function},
		{Start: -5, End: 2, Class: crayon.Property},
		{Start: 0, End: 2, Class: crayon.Plain},
		{Start: 0, End: 2, Class: crayon.Class(200)},
	}); err != nil {
		t.Fatalf("AddLine error: %v", err)
	}
	decoded := decodeLSP(t, enc.Tokens())
	if len(decoded) != 4 {
		t.Fatalf("decoded %d tokens, want 4: %+v", len(decoded), decoded)
	}
	wantSpans := []struct {
		start, length int
		typ           semantic.TokenType
	}{
		{0, 2, semantic.TokenTypeProperty},
		{2, 1, semantic.TokenTypeString},
		{3, 2, semantic.TokenTypeNumber},
		{5, 1, semantic.TokenTypeKeyword},
	}
	for i, want := range wantSpans {
		if decoded[i].start != want.start || decoded[i].length != want.length {
			t.Fatalf("token %d = %+v, want start=%d length=%d", i, decoded[i], want.start, want.length)
		}
		wantType := legendIndex(t, legend.TokenTypes, string(want.typ))
		if decoded[i].typ != wantType {
			t.Fatalf("token %d type = %d, want %d", i, decoded[i].typ, wantType)
		}
	}
	if decoded[0].mods != 0 {
		t.Fatalf("property modifiers = %d, want 0", decoded[0].mods)
	}

	// Spans ending or starting inside a rune are snapped or dropped.
	enc2, err := semantic.NewEncoder(legend)
	if err != nil {
		t.Fatalf("NewEncoder error: %v", err)
	}
	if err := enc2.AddLine(0, "é", []crayon.Span{
		{Start: 0, End: 1, Class: crayon.Keyword}, // ends mid-rune: dropped
		{Start: 1, End: 2, Class: crayon.Keyword}, // starts mid-rune: dropped
		{Start: 0, End: 2, Class: crayon.Keyword}, // full rune: length 1 UTF-16 unit
	}); err != nil {
		t.Fatalf("AddLine UTF-8 error: %v", err)
	}
	if got := enc2.Tokens(); !slices.Equal(got, []int{0, 0, 1, typeIdx, 0}) {
		t.Fatalf("UTF-8 snapped tokens = %v", got)
	}

	// Plan/unknown spans do not consume overlap ranges.
	encPlain, err := semantic.NewEncoder(legend)
	if err != nil {
		t.Fatalf("NewEncoder error: %v", err)
	}
	if err := encPlain.AddLine(0, "abcd", []crayon.Span{
		{Start: 0, End: 3, Class: crayon.Plain},
		{Start: 1, End: 3, Class: crayon.Keyword},
	}); err != nil {
		t.Fatalf("AddLine Plain error: %v", err)
	}
	if got := encPlain.Tokens(); !slices.Equal(got, []int{0, 1, 2, typeIdx, 0}) {
		t.Fatalf("Plain overlap tokens = %v", got)
	}

	// Line ordering and negative lines are rejected.
	if err := enc.AddLine(0, "x", nil); err == nil {
		t.Fatalf("non-increasing line should error")
	}
	if err := enc.AddLine(-1, "x", nil); err == nil {
		t.Fatalf("negative line should error")
	}
	if err := enc.AddLine(1, "x", nil); err != nil {
		t.Fatalf("increasing line after skipped line should succeed: %v", err)
	}

	// Missing modifier names are ignored; custom token type order is honored.
	custom := semantic.Legend{TokenTypes: []string{"number", "keyword"}}
	encCustom, err := semantic.NewEncoder(custom)
	if err != nil {
		t.Fatalf("NewEncoder custom error: %v", err)
	}
	if err := encCustom.AddLine(0, "xy", []crayon.Span{
		{Start: 0, End: 1, Class: crayon.Keyword},
		{Start: 1, End: 2, Class: crayon.Doc}, // comment not in legend: error
	}); err == nil {
		t.Fatalf("missing legend token type should error")
	}
	if got := encCustom.Tokens(); len(got) != 0 {
		t.Fatalf("failed AddLine mutated tokens: %v", got)
	}

	// Modifier bits use legend positions; absent modifiers are ignored.
	modLegend := semantic.Legend{
		TokenTypes:     []string{"comment", "variable"},
		TokenModifiers: []string{"defaultLibrary", "documentation", "readonly"},
	}
	encMods, err := semantic.NewEncoder(modLegend)
	if err != nil {
		t.Fatalf("NewEncoder mods error: %v", err)
	}
	if err := encMods.AddLine(0, "abc", []crayon.Span{
		{Start: 0, End: 1, Class: crayon.Doc},
		{Start: 1, End: 2, Class: crayon.Constant},
		{Start: 2, End: 3, Class: crayon.Builtin},
	}); err != nil {
		t.Fatalf("AddLine modifiers error: %v", err)
	}
	if got := encMods.Tokens(); !slices.Equal(got, []int{
		0, 0, 1, 0, 1 << 1, // Doc: documentation bit 1
		0, 1, 1, 1, 1 << 2, // Constant: readonly bit 2
		0, 1, 1, 1, 1 << 0, // Builtin: defaultLibrary bit 0
	}) {
		t.Fatalf("modifier tokens = %v", got)
	}
}

func TestEncodeLSPNilEmptyErrorsAndScanner(t *testing.T) {
	legend := semantic.DefaultLegend()
	lang := crayon.Lookup("go")

	for _, tc := range []struct {
		name string
		lang *crayon.Language
		src  string
	}{
		{"nil lang empty src", nil, ""},
		{"nil lang nonempty", nil, "package main\n"},
		{"empty src", lang, ""},
	} {
		got, err := semantic.EncodeLSP(tc.lang, tc.src, legend)
		if err != nil {
			t.Fatalf("%s: error: %v", tc.name, err)
		}
		if len(got) != 0 {
			t.Fatalf("%s: tokens = %v, want empty", tc.name, got)
		}
	}

	if _, err := semantic.EncodeLSP(lang, "", semantic.Legend{}); err == nil {
		t.Fatalf("invalid legend should error")
	}

	src := "package main\n\nvar s = \"😀\"\n"
	tokens, err := semantic.EncodeLSP(lang, src, legend)
	if err != nil {
		t.Fatalf("EncodeLSP error: %v", err)
	}
	if len(tokens) == 0 || len(tokens)%5 != 0 {
		t.Fatalf("EncodeLSP tokens malformed: len=%d %v", len(tokens), tokens)
	}
	decoded := decodeLSP(t, tokens)
	kwIdx := legendIndex(t, legend.TokenTypes, "keyword")
	first := decoded[0]
	if first.line != 0 || first.start != 0 || first.length != 7 || first.typ != kwIdx || first.mods != 0 {
		t.Fatalf("first token = %+v, want package keyword on line 0", first)
	}
	// Validate every token is ordered, non-overlapping, within its line, and
	// uses indexes present in the legend.
	lineLens := strings.Split(src, "\n")
	for i, tok := range decoded {
		if tok.length <= 0 || tok.typ < 0 || tok.typ >= len(legend.TokenTypes) {
			t.Fatalf("token %d invalid: %+v", i, tok)
		}
		if tok.line < 0 || tok.line >= len(lineLens) {
			t.Fatalf("token %d line out of range: %+v", i, tok)
		}
		if tok.start < 0 || tok.start+tok.length > utf16Len(lineLens[tok.line]) {
			t.Fatalf("token %d outside line bounds: %+v (line %q)", i, tok, lineLens[tok.line])
		}
		if i > 0 {
			prev := decoded[i-1]
			if tok.line < prev.line || (tok.line == prev.line && tok.start < prev.start+prev.length) {
				t.Fatalf("tokens overlap or out of order: %+v then %+v", prev, tok)
			}
		}
	}

	// The emoji string literal occupies 4 UTF-16 units (" + 2 + ").
	foundEmoji := false
	strIdx := legendIndex(t, legend.TokenTypes, "string")
	for _, tok := range decoded {
		if tok.line == 2 && tok.typ == strIdx && tok.length == 4 {
			foundEmoji = true
		}
	}
	if !foundEmoji {
		t.Fatalf("missing UTF-16 length-4 string token for emoji literal: %+v", decoded)
	}

	// CRLF input and multiline comments stay aligned across lines.
	crlf := "/* a\r\nb */\r\nvar x = 1\r\n"
	if tokens, err := semantic.EncodeLSP(lang, crlf, legend); err != nil || len(tokens) == 0 || len(tokens)%5 != 0 {
		t.Fatalf("EncodeLSP CRLF = %v, err=%v", tokens, err)
	}
}

func TestThemeHelpers(t *testing.T) {
	if got := semantic.RoleForClass(crayon.Keyword); got != crayon.Keyword {
		t.Fatalf("RoleForClass(Keyword) = %v", got)
	}
	if got := semantic.RoleForClass(crayon.Property); got != crayon.Property {
		t.Fatalf("RoleForClass(Property) = %v", got)
	}
	if got := semantic.RoleForClass(crayon.Class(200)); got != crayon.Plain {
		t.Fatalf("RoleForClass(out of range) = %v, want Plain", got)
	}
	if got := semantic.StyleForClass(nil, crayon.Keyword); got != theme.Default.Style(crayon.Keyword) {
		t.Fatalf("StyleForClass(nil, Keyword) = %+v", got)
	}
	if got := semantic.StyleForClass(theme.GitHubDark, crayon.Keyword); got != theme.GitHubDark.Style(crayon.Keyword) {
		t.Fatalf("StyleForClass(GitHubDark, Keyword) = %+v", got)
	}
	if got := semantic.ColorForClass(theme.GitHubDark, crayon.Keyword); got.Hex() != "#ff7b72" {
		t.Fatalf("ColorForClass(GitHubDark, Keyword) = %s, want #ff7b72", got.Hex())
	}
	if got := semantic.ColorForClass(nil, crayon.Keyword); got != theme.Default.Style(crayon.Keyword).Foreground {
		t.Fatalf("ColorForClass(nil, Keyword) = %+v", got)
	}
	if got := semantic.ColorForClass(theme.Default, crayon.Plain); !got.Set || got != theme.Default.Foreground() {
		t.Fatalf("ColorForClass(Plain) = %+v, want theme foreground", got)
	}
}

type lspToken struct {
	line, start, length, typ, mods int
}

func decodeLSP(t *testing.T, tokens []int) []lspToken {
	t.Helper()
	if len(tokens)%5 != 0 {
		t.Fatalf("encoded tokens length %d is not a multiple of 5", len(tokens))
	}
	var out []lspToken
	line, start := 0, 0
	for i := 0; i < len(tokens); i += 5 {
		dl, ds, length, typ, mods := tokens[i], tokens[i+1], tokens[i+2], tokens[i+3], tokens[i+4]
		if dl < 0 || ds < 0 {
			t.Fatalf("negative delta in token %d: %v", i/5, tokens[i:i+5])
		}
		line += dl
		if dl == 0 {
			start += ds
		} else {
			start = ds
		}
		out = append(out, lspToken{line: line, start: start, length: length, typ: typ, mods: mods})
	}
	return out
}

func legendIndex(t *testing.T, types []string, want string) int {
	t.Helper()
	for i, typ := range types {
		if typ == want {
			return i
		}
	}
	t.Fatalf("token type %q not in legend %v", want, types)
	return -1
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}
