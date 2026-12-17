package crayon

import "strings"

// languages is every table, in detection order.
var languages = []*Language{
	goLang, rustLang, pythonLang, javascriptLang, typescriptLang, typescriptJSX,
	cLang, cppLang, javaLang, csharpLang, rubyLang, phpLang, phpPageLang,
	shellLang, dockerfileLang, makefileLang, cmakeLang, luaLang, sqlLang, jsonLang, yamlLang, tomlLang,
	htmlLang, vueLang, svelteLang, cssLang, xmlLang, markdownLang,
	kotlinLang, swiftLang, scalaLang, dartLang, groovyLang,
	elixirLang, eexLang, erlangLang, haskellLang, elmLang, ocamlLang, clojureLang,
	zigLang, rLang, juliaLang, perlLang, powershellLang,
	asmLang, solidityLang, protoLang, graphqlLang,
	hclLang, nixLang, iniLang,
	dLang, nimLang, crystalLang, objcLang, cudaLang, fortranLang, latexLang,
	verilogLang, awkLang, tclLang, batchLang, vimLang, lispLang, fsharpLang,
	purescriptLang, rakuLang, nginxLang,
	astroLang, jinjaLang, handlebarsLang, erbLang, ejsLang, liquidLang,
	diffLang, rstLang, asciidocLang, typstLang, mermaidLang,
	gleamLang, odinLang, mojoLang, luauLang, gdscriptLang,
	glslLang, wgslLang, hlslLang,
	prismaLang, cueLang, regoLang, jsonnetLang, kdlLang, nushellLang, thriftLang,
	vhdlLang, watLang, llvmLang, pascalLang, vbLang,
	matlabLang, puppetLang, fishLang, justLang, propertiesLang, json5Lang, scssLang, lessLang,
	starlarkLang, gomodLang, gitcommitLang, gitconfigLang, gitignoreLang, sshconfigLang,
	editorconfigLang, requirementsLang, csvLang, httpLang, hurlLang, jqLang, promqlLang,
	sparqlLang, turtleLang, bicepLang, caddyLang, mesonLang, ninjaLang, earthfileLang,
	gnLang, capnpLang, textprotoLang, ronLang, pklLang, dhallLang, nickelLang,
	adaLang, cobolLang, forthLang, prologLang, schemeLang, racketLang, fennelLang, janetLang,
	hareLang, cairoLang, moveLang, hackLang, haxeLang, rescriptLang, valaLang,
}

// fenceTag maps a fenced code block's info tag to a table without allocating.
// An unknown or missing tag returns nil, which leaves the body plain.
func fenceTag(tag string) *Language {
	if tag == "" {
		return nil
	}
	for i := 0; i < len(tag); i++ {
		if c := tag[i]; (c >= 'A' && c <= 'Z') || c < 0x20 || c >= 0x7f {
			return lookupSortedDetect(fenceTagBlob, fenceTagTab[:], tag)
		}
	}
	return fenceTagLower(tag)
}

// Lookup returns the [Language] for a canonical name, alias (such as "ts",
// "c++", "golang", or "phtml"), extension (".go"), or filename ("Makefile"),
// trimming surrounding ASCII spaces and tabs. It returns nil if name is
// unknown, and performs no allocations once detection tables are initialized.
func Lookup(name string) *Language {
	start := 0
	end := len(name)
	for start < end && (name[start] == ' ' || name[start] == '\t') {
		start++
	}
	for end > start && (name[end-1] == ' ' || name[end-1] == '\t') {
		end--
	}
	if start == end {
		return nil
	}
	name = name[start:end]
	if l := fenceTag(name); l != nil {
		return l
	}
	return Detect(name, "")
}

func isPathSep(c byte) bool {
	return c == '/' || c == '\\'
}

// Detect returns the [Language] matching path and optional firstLine, or nil
// if unrecognized. It checks exact filenames, file extensions, prefix/suffix
// conventions (Dockerfile.*, Containerfile.*, .env.*, Makefile.*), overloaded
// header/module extensions (.h, .m, .pp), and firstLine shebangs, headers, or
// Vim/Emacs modelines, accepting both '/' and '\' separators.
func Detect(path, firstLine string) *Language {
	end := len(path)
	for end > 0 && (path[end-1] == '/' || path[end-1] == '\\') {
		end--
	}
	if end > 0 {
		dot := -1
		i := end - 1
		for i >= 0 {
			c := path[i]
			if c == '.' {
				dot = i
				i--
				break
			}
			if c == '/' || c == '\\' {
				goto foundSep
			}
			i--
		}
		for i >= 0 && path[i] != '/' && path[i] != '\\' {
			i--
		}
	foundSep:
		baseStart := i + 1
		base := path[baseStart:end]
		if l := lookupSortedDetect(detectFileBlob, detectFileTab[:], base); l != nil {
			return l
		}
		if dot >= baseStart {
			ext := path[dot:end]
			if l := lookupSortedDetect(detectExtBlob, detectExtTab[:], ext); l != nil {
				if firstLine == "" {
					return l
				}
				return disambiguateFirstLine(l, ext, firstLine)
			}
			switch lowerASCII(base[0]) {
			case 'd':
				if foldAt(base, 0, "dockerfile.") {
					return dockerfileLang
				}
			case 'c':
				if foldAt(base, 0, "containerfile.") {
					return dockerfileLang
				}
			case '.':
				if foldAt(base, 0, ".env.") {
					return shellLang
				}
			case 'm':
				if foldAt(base, 0, "makefile.") {
					return makefileLang
				}
			}
		}
	}
	if firstLine == "" {
		return nil
	}
	return detectFirstLine(firstLine)
}

// DetectContent returns the [Language] matching path and leading source text
// head, or nil if unrecognized. It delegates the first line to [Detect],
// inspects up to 40 lines (or 2048 bytes) to disambiguate .h headers as
// Objective-C or C++, and falls back to the first 5 lines plus the last
// non-empty line.
func DetectContent(path, head string) *Language {
	firstLine := head
	hasMore := false
	if nl := strings.IndexByte(head, '\n'); nl >= 0 {
		firstLine = head[:nl]
		hasMore = nl+1 < len(head)
	}
	if len(firstLine) > 0 && firstLine[len(firstLine)-1] == '\r' {
		firstLine = firstLine[:len(firstLine)-1]
	}
	lang := Detect(path, firstLine)
	if head == "" {
		return lang
	}
	if lang == cLang && isDotH(path) {
		scan := head
		if len(scan) > 2048 {
			scan = scan[:2048]
		}
		inBlock := false
		sawCPP := false
		off := 0
		for lines := 0; lines < 40 && off < len(scan); lines++ {
			nl := strings.IndexByte(scan[off:], '\n')
			var line string
			if nl < 0 {
				line = scan[off:]
				off = len(scan)
			} else {
				line = scan[off : off+nl]
				off += nl + 1
			}
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			var found *Language
			found, inBlock = scanHeaderLine(line, inBlock, true)
			if found == objcLang {
				return objcLang
			}
			if found == cppLang {
				sawCPP = true
			}
		}
		if sawCPP {
			return cppLang
		}
		return lang
	}
	if lang != nil && hasMore {
		if isDotMExt(path) && (lang == objcLang || lang == matlabLang) {
			if l := disambiguateDotMContent(head); l != nil {
				return l
			}
		}
		if isDotPPExt(path) && (lang == pascalLang || lang == puppetLang) {
			if l := disambiguateDotPPContent(head); l != nil {
				return l
			}
		}
	}
	if lang == nil && hasMore {
		// Check lines 2..5 (line 1 was already inspected by Detect).
		off := strings.IndexByte(head, '\n') + 1
		lastCheckedEnd := off
		for lines := 1; lines < 5 && off < len(head); lines++ {
			nl := strings.IndexByte(head[off:], '\n')
			var line string
			if nl < 0 {
				line = head[off:]
				off = len(head)
			} else {
				line = head[off : off+nl]
				off += nl + 1
			}
			lastCheckedEnd = off
			if len(line) > 0 && line[len(line)-1] == '\r' {
				line = line[:len(line)-1]
			}
			if l := detectContentLine(line); l != nil {
				return l
			}
		}
		// Check the last non-empty line if it was not already visited.
		tailEnd := len(head)
		for tailEnd > 0 && (head[tailEnd-1] == '\n' || head[tailEnd-1] == '\r') {
			tailEnd--
		}
		if tailEnd > lastCheckedEnd {
			lastStart := strings.LastIndexByte(head[:tailEnd], '\n') + 1
			if l := detectContentLine(head[lastStart:tailEnd]); l != nil {
				return l
			}
		}
	}
	return lang
}

func isDotH(path string) bool {
	end := len(path)
	for end > 0 && isPathSep(path[end-1]) {
		end--
	}
	return end >= 2 && path[end-2] == '.' && lowerASCII(path[end-1]) == 'h'
}

func isDotMExt(path string) bool {
	end := len(path)
	for end > 0 && isPathSep(path[end-1]) {
		end--
	}
	return end >= 2 && path[end-2] == '.' && lowerASCII(path[end-1]) == 'm'
}

func isDotPPExt(path string) bool {
	end := len(path)
	for end > 0 && isPathSep(path[end-1]) {
		end--
	}
	return end >= 3 && path[end-3] == '.' && lowerASCII(path[end-2]) == 'p' && lowerASCII(path[end-1]) == 'p'
}

// hasWordBoundary reports whether s contains word on identifier boundaries,
// matching ASCII case-insensitively.
func hasWordFold(s, word string) bool {
	if len(word) == 0 || len(word) > len(s) {
		return false
	}
	for i := 0; i+len(word) <= len(s); i++ {
		if !foldAt(s, i, word) {
			continue
		}
		if i > 0 && isIdentCont(s[i-1]) {
			continue
		}
		if end := i + len(word); end < len(s) && isIdentCont(s[end]) {
			continue
		}
		return true
	}
	return false
}

func hasPrefixFold(s, prefix string) bool {
	return len(s) >= len(prefix) && foldAt(s, 0, prefix)
}

func hasPrefixWordFold(s, word string) bool {
	if !hasPrefixFold(s, word) {
		return false
	}
	return len(s) == len(word) || !isIdentCont(s[len(word)])
}

// classifyDotMLine returns objcLang or matlabLang for a significant line, or nil.
func classifyDotMLine(line string) *Language {
	t := trimLeadingSpaceBOM(line)
	if t == "" || t[0] == '\r' {
		return nil
	}
	if strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || strings.HasPrefix(t, "*") {
		return nil
	}
	if t[0] == '%' {
		return matlabLang
	}
	if strings.HasPrefix(t, "#import") || hasMarker(t, "@interface", true, false) ||
		hasMarker(t, "@implementation", true, false) || hasMarker(t, "@property", true, false) ||
		hasMarker(t, "@end", true, false) || hasMarker(t, "@protocol", true, false) ||
		hasMarker(t, "NSLog", false, false) || strings.Contains(t, "[[") {
		return objcLang
	}
	if hasPrefixWordFold(t, "function") || hasPrefixWordFold(t, "classdef") ||
		hasPrefixFold(t, "disp(") || hasPrefixFold(t, "zeros(") || hasPrefixFold(t, "ones(") ||
		hasPrefixFold(t, "size(") || hasPrefixFold(t, "fprintf(") || hasPrefixFold(t, "printf(") ||
		hasPrefixWordFold(t, "end") || hasMarker(t, "disp(", false, false) ||
		hasMarker(t, "zeros(", false, false) {
		return matlabLang
	}
	return nil
}

// classifyDotPPLine returns puppetLang or pascalLang for a significant line, or nil.
func classifyDotPPLine(line string) *Language {
	t := trimLeadingSpaceBOM(line)
	if t == "" || t[0] == '\r' {
		return nil
	}
	if t[0] == '#' {
		return nil
	}
	if strings.HasPrefix(t, "//") || strings.HasPrefix(t, "/*") || t[0] == '*' {
		return nil
	}
	if strings.HasPrefix(t, "{$") || strings.HasPrefix(t, "(*") {
		return pascalLang
	}
	for _, w := range [...]string{"program", "unit", "uses", "interface", "implementation", "begin"} {
		if hasPrefixWordFold(t, w) {
			return pascalLang
		}
	}
	if strings.Contains(t, "=>") {
		return puppetLang
	}
	if p := strings.IndexByte(t, '$'); p >= 0 && p+1 < len(t) {
		j := p + 1
		for j < len(t) && (isIdentCont(t[j]) || t[j] == ':') {
			j++
		}
		for j < len(t) && (t[j] == ' ' || t[j] == '\t') {
			j++
		}
		if j < len(t) && t[j] == '=' && (j+1 >= len(t) || t[j+1] != '>') {
			return puppetLang
		}
	}
	for _, w := range [...]string{"include", "define", "plan", "site", "node"} {
		if hasPrefixWordFold(t, w) {
			return puppetLang
		}
	}
	if hasPrefixWordFold(t, "class") && strings.Contains(t, "{") {
		return puppetLang
	}
	// Puppet resource declaration: a lowercase resource type followed by '{'.
	i := 0
	for i < len(t) && (isIdentCont(t[i]) || t[i] == ':' || t[i] == '-') {
		i++
	}
	if i > 0 && !hasWordFold(t[:i], "class") && isASCIILower(t[0]) {
		j := i
		for j < len(t) && (t[j] == ' ' || t[j] == '\t') {
			j++
		}
		if j < len(t) && t[j] == '{' {
			return puppetLang
		}
	}
	return nil
}

func isASCIILower(c byte) bool { return c >= 'a' && c <= 'z' }

// disambiguateDotMContent scans head for strong ObjC or MATLAB markers.
func disambiguateDotMContent(head string) *Language {
	scan := head
	if len(scan) > 2048 {
		scan = scan[:2048]
	}
	off := 0
	inBlock := false
	found := (*Language)(nil)
	for lines := 0; lines < 40 && off < len(scan); lines++ {
		var line string
		if nl := strings.IndexByte(scan[off:], '\n'); nl >= 0 {
			line = scan[off : off+nl]
			off += nl + 1
		} else {
			line = scan[off:]
			off = len(scan)
		}
		line = strings.TrimSuffix(line, "\r")
		if inBlock {
			if k := strings.Index(line, "*/"); k >= 0 {
				inBlock = false
				line = line[k+2:]
			} else {
				continue
			}
		}
		if k := strings.Index(line, "/*"); k >= 0 {
			if closeRel := strings.Index(line[k+2:], "*/"); closeRel >= 0 {
				line = line[:k] + line[k+2+closeRel+2:]
			} else {
				line = line[:k]
				inBlock = true
			}
		}
		if l := classifyDotMLine(line); l != nil {
			if l == objcLang {
				return objcLang
			}
			if found == nil {
				found = l
			}
		}
	}
	return found
}

// disambiguateDotPPContent scans head for strong Puppet or Pascal markers.
func disambiguateDotPPContent(head string) *Language {
	scan := head
	if len(scan) > 2048 {
		scan = scan[:2048]
	}
	off := 0
	inBlock := false
	found := (*Language)(nil)
	for lines := 0; lines < 40 && off < len(scan); lines++ {
		var line string
		if nl := strings.IndexByte(scan[off:], '\n'); nl >= 0 {
			line = scan[off : off+nl]
			off += nl + 1
		} else {
			line = scan[off:]
			off = len(scan)
		}
		line = strings.TrimSuffix(line, "\r")
		if inBlock {
			if k := strings.Index(line, "*)"); k >= 0 {
				inBlock = false
				line = line[k+2:]
			} else if k := strings.Index(line, "}"); k >= 0 {
				inBlock = false
				line = line[k+1:]
			} else {
				continue
			}
		}
		if strings.HasPrefix(strings.TrimLeft(line, " \t"), "(*") {
			return pascalLang
		}
		if k := strings.Index(line, "(*"); k >= 0 {
			line = line[:k]
			if !strings.Contains(line, "*)") {
				inBlock = true
			}
		}
		if l := classifyDotPPLine(line); l != nil {
			if l == puppetLang {
				return puppetLang
			}
			if found == nil {
				found = l
			}
		}
	}
	return found
}

func trimLeadingSpaceBOM(s string) string {
	s = strings.TrimPrefix(s, "\xef\xbb\xbf")
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return s[i:]
}

func disambiguateFirstLine(lang *Language, ext, firstLine string) *Language {
	switch lang {
	case cLang:
		if len(ext) == 2 && lowerASCII(ext[1]) == 'h' {
			if l, _ := scanHeaderLine(firstLine, false, false); l != nil {
				return l
			}
		}
	case objcLang:
		if len(ext) == 2 && lowerASCII(ext[1]) == 'm' {
			if l := classifyDotMLine(firstLine); l != nil {
				return l
			}
		}
	case pascalLang:
		if len(ext) == 3 && lowerASCII(ext[1]) == 'p' && lowerASCII(ext[2]) == 'p' {
			t := trimLeadingSpaceBOM(firstLine)
			if len(t) > 0 && t[0] == '#' {
				return puppetLang
			}
			if l := classifyDotPPLine(firstLine); l != nil {
				return l
			}
		}
	}
	return lang
}

// containsFold reports whether s contains lowercase ASCII sub, matching
// ASCII case-insensitively without allocating.
func containsFold(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	if len(sub) > len(s) {
		return false
	}
	first := sub[0]
	limit := len(s) - len(sub)
	for i := 0; i <= limit; i++ {
		if lowerASCII(s[i]) == first && foldAt(s, i, sub) {
			return true
		}
	}
	return false
}

// hasMarker reports whether s contains marker on a valid left boundary (and,
// when rightBoundary is true, a non-identifier right boundary).
func hasMarker(s, marker string, rightBoundary, rejectAtDot bool) bool {
	off := 0
	for off+len(marker) <= len(s) {
		rel := strings.Index(s[off:], marker)
		if rel < 0 {
			return false
		}
		idx := off + rel
		leftOK := idx == 0 || !isIdentCont(s[idx-1])
		if leftOK && rejectAtDot && idx > 0 && (s[idx-1] == '@' || s[idx-1] == '.') {
			leftOK = false
		}
		end := idx + len(marker)
		rightOK := !rightBoundary || end == len(s) || !isIdentCont(s[end])
		if leftOK && rightOK {
			return true
		}
		off = idx + 1
	}
	return false
}

func checkHeaderSegment(seg string, multi bool) *Language {
	if len(seg) == 0 {
		return nil
	}
	if hasMarker(seg, "@interface", true, false) ||
		hasMarker(seg, "@protocol", true, false) ||
		hasMarker(seg, "@import", true, false) ||
		hasMarker(seg, "#import", true, false) {
		return objcLang
	}
	if multi && (hasMarker(seg, "@implementation", true, false) ||
		hasMarker(seg, "@property", true, false) ||
		hasMarker(seg, "NS_ASSUME_NONNULL_BEGIN", true, false)) {
		return objcLang
	}
	if hasMarker(seg, "namespace ", false, true) ||
		hasMarker(seg, "template<", false, true) ||
		hasMarker(seg, "template ", false, true) ||
		hasMarker(seg, "class ", false, true) ||
		hasMarker(seg, "using namespace", true, true) {
		return cppLang
	}
	if multi && (hasMarker(seg, "std::", false, false) ||
		hasMarker(seg, "constexpr ", false, true) ||
		hasMarker(seg, "public:", false, true) ||
		hasMarker(seg, "private:", false, true) ||
		hasMarker(seg, "protected:", false, true) ||
		strings.Contains(seg, "#include <vector>") ||
		strings.Contains(seg, "#include <string>") ||
		strings.Contains(seg, "#include <memory>") ||
		strings.Contains(seg, "#include <iostream>")) {
		return cppLang
	}
	return nil
}

// scanHeaderLine inspects one line of a .h file for Objective-C or C++ markers,
// tracking /* ... */ block comments across lines so comments do not false-match
// while Emacs/Vim modelines in comments still take effect.
func scanHeaderLine(line string, inBlock, multi bool) (*Language, bool) {
	if containsFold(line, "-*- c++ -*-") {
		return cppLang, inBlock
	}
	if ml := modelineLang(line); ml == objcLang || ml == cppLang {
		return ml, inBlock
	}
	n := len(line)
	var found *Language
	segStart := 0
	for i := 0; i < n; {
		if inBlock {
			end := strings.Index(line[i:], "*/")
			if end < 0 {
				return found, true
			}
			i += end + 2
			inBlock = false
			segStart = i
			continue
		}
		c := line[i]
		if c == '"' && (i == 0 || line[i-1] != '\'' || i+1 >= n || line[i+1] != '\'') {
			if l := checkHeaderSegment(line[segStart:i], multi); l != nil {
				if l == objcLang {
					return objcLang, false
				}
				found = l
			}
			i++
			for i < n {
				if line[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				if line[i] == '"' {
					i++
					break
				}
				i++
			}
			segStart = i
			continue
		}
		if c == '/' && i+1 < n {
			if line[i+1] == '/' {
				if l := checkHeaderSegment(line[segStart:i], multi); l != nil {
					if l == objcLang {
						return objcLang, false
					}
					found = l
				}
				return found, false
			}
			if line[i+1] == '*' {
				if l := checkHeaderSegment(line[segStart:i], multi); l != nil {
					if l == objcLang {
						return objcLang, true
					}
					found = l
				}
				i += 2
				inBlock = true
				continue
			}
		}
		i++
	}
	if !inBlock && segStart < n {
		if l := checkHeaderSegment(line[segStart:], multi); l != nil {
			if l == objcLang {
				return objcLang, false
			}
			found = l
		}
	}
	return found, inBlock
}

func detectFirstLine(line string) *Language {
	if len(line) >= 2 && line[0] == '#' && line[1] == '!' {
		if l := shebang(line); l != nil {
			return l
		}
	}
	return detectContentLine(line)
}

func detectContentLine(line string) *Language {
	t := trimLeadingSpaceBOM(line)
	if len(t) >= 5 {
		switch t[0] {
		case '<':
			switch t[1] {
			case '?':
				if foldAt(t, 0, "<?xml") && (len(t) == 5 || !isIdentCont(t[5])) {
					return xmlLang
				}
				if foldAt(t, 0, "<?php") && (len(t) == 5 || !isIdentCont(t[5])) {
					return phpPageLang
				}
			case '!':
				if foldAt(t, 0, "<!doctype html") && (len(t) == 14 || !nameByte(t[14])) {
					return htmlLang
				}
			case 'h', 'H':
				if foldAt(t, 0, "<html") && (len(t) == 5 || !nameByte(t[5])) {
					return htmlLang
				}
			}
		case 'd':
			if strings.HasPrefix(t, "diff --git ") {
				return diffLang
			}
		}
	}
	return modelineLang(line)
}

func isModelineStop(c byte) bool {
	return c == ':' || c == ' ' || c == '\t' || c == ';' || c == '\r' || c == '\n'
}

func isModelineSep(c byte) bool {
	return c == ' ' || c == '\t' || c == ':' || c == ';'
}

// modelineLang extracts a language from a Vim (vim:/vi:/ex: ft=<lang> or
// filetype=<lang>) or Emacs (-*- mode: <lang> -*- or -*- <lang> -*-) modeline
// without allocating.
func modelineLang(line string) *Language {
	if len(line) < 6 {
		return nil
	}
	// Emacs modeline: -*- ... -*-
	if start := strings.Index(line, "-*-"); start >= 0 {
		rest := line[start+3:]
		if end := strings.Index(rest, "-*-"); end >= 0 {
			if l := emacsModelineLang(rest[:end]); l != nil {
				return l
			}
		}
	}
	// Vim modeline: vim: / vi: / ex: followed by ft=<lang> or filetype=<lang>
	for i := 0; i < len(line); i++ {
		if line[i] != ':' {
			continue
		}
		matched := false
		if i >= 3 && line[i-3:i] == "vim" && (i == 3 || !isIdentCont(line[i-4])) {
			matched = true
		} else if i >= 2 && (line[i-2:i] == "vi" || line[i-2:i] == "ex") && (i == 2 || !isIdentCont(line[i-3])) {
			matched = true
		}
		if !matched {
			continue
		}
		if l := vimModelineLang(line[i+1:]); l != nil {
			return l
		}
	}
	return nil
}

func vimModelineLang(rest string) *Language {
	for i := 0; i < len(rest); i++ {
		if rest[i] != '=' {
			continue
		}
		matched := false
		if i >= 2 && rest[i-2:i] == "ft" && (i == 2 || isModelineSep(rest[i-3])) {
			matched = true
		} else if i >= 8 && rest[i-8:i] == "filetype" && (i == 8 || isModelineSep(rest[i-9])) {
			matched = true
		}
		if !matched {
			continue
		}
		valStart := i + 1
		valEnd := valStart
		for valEnd < len(rest) && !isModelineStop(rest[valEnd]) {
			valEnd++
		}
		if valEnd > valStart {
			if l := fenceTag(rest[valStart:valEnd]); l != nil {
				return l
			}
		}
	}
	return nil
}

func emacsModelineLang(inner string) *Language {
	for i := 0; i < len(inner); i++ {
		if inner[i] != ':' {
			continue
		}
		if i >= 4 && foldAt(inner, i-4, "mode") &&
			(i == 4 || inner[i-5] == ' ' || inner[i-5] == '\t' || inner[i-5] == ';') {
			valStart := i + 1
			for valStart < len(inner) && (inner[valStart] == ' ' || inner[valStart] == '\t') {
				valStart++
			}
			valEnd := valStart
			for valEnd < len(inner) && !isModelineStop(inner[valEnd]) {
				valEnd++
			}
			if valEnd > valStart {
				if l := lookupEmacsMode(inner[valStart:valEnd]); l != nil {
					return l
				}
			}
		}
	}
	seg := inner
	if semi := strings.IndexByte(seg, ';'); semi >= 0 {
		seg = seg[:semi]
	}
	start := 0
	end := len(seg)
	for start < end && (seg[start] == ' ' || seg[start] == '\t') {
		start++
	}
	for end > start && (seg[end-1] == ' ' || seg[end-1] == '\t') {
		end--
	}
	if start >= end {
		return nil
	}
	tok := seg[start:end]
	if strings.IndexByte(tok, ':') >= 0 || strings.IndexByte(tok, ' ') >= 0 || strings.IndexByte(tok, '\t') >= 0 {
		return nil
	}
	return lookupEmacsMode(tok)
}

func lookupEmacsMode(mode string) *Language {
	if l := fenceTag(mode); l != nil {
		return l
	}
	if len(mode) > 5 && foldAt(mode, len(mode)-5, "-mode") {
		return fenceTag(mode[:len(mode)-5])
	}
	return nil
}

// hasVersionedPrefix reports whether field equals prefix or starts with prefix
// followed by a version digit or dot (e.g. "ruby3.2", "lua5.4", "node20").
func hasVersionedPrefix(field, prefix string) bool {
	if !strings.HasPrefix(field, prefix) {
		return false
	}
	if len(field) == len(prefix) {
		return true
	}
	c := field[len(prefix)]
	return isDigit(c) || c == '.'
}

// shebang maps an interpreter line to a language without allocating. It begins
// right after "#!", follows `env` past flags (`-S`, `-i`, `-u VAR`, `-C DIR`,
// `-P PATH`, `--unset VAR`, `--chdir DIR`, ...) and `VAR=val` assignments, and
// stops at the first real interpreter executable so flags on unrelated binaries
// cannot false-match.
func shebang(line string) *Language {
	if !strings.HasPrefix(line, "#!") {
		return nil
	}
	n := len(line)
	viaEnv := false
	skipNext := false
	for i := 2; i < n; {
		for i < n && (line[i] == ' ' || line[i] == '\t' || line[i] == '\r' || line[i] == '\n') {
			i++
		}
		if i >= n {
			break
		}
		start := i
		for i < n && line[i] != ' ' && line[i] != '\t' && line[i] != '\r' && line[i] != '\n' {
			i++
		}
		tok := line[start:i]
		if viaEnv {
			if skipNext {
				skipNext = false
				continue
			}
			// Skip env flags (including value-taking flags) and VAR=value
			// assignments before inspecting the real interpreter command.
			if tok == "-u" || tok == "-C" || tok == "-P" || tok == "--unset" || tok == "--chdir" {
				skipNext = true
				continue
			}
			if tok[0] == '-' || strings.IndexByte(tok, '=') >= 0 {
				continue
			}
		}
		end := len(tok)
		for end > 0 && isPathSep(tok[end-1]) {
			end--
		}
		bStart := 0
		for j := end - 1; j >= 0; j-- {
			if isPathSep(tok[j]) {
				bStart = j + 1
				break
			}
		}
		raw := tok[bStart:end]
		if len(raw) == 0 || len(raw) > 32 {
			return nil
		}
		var buf [32]byte
		hasUpper := false
		for j := range len(raw) {
			c := raw[j]
			if 'A' <= c && c <= 'Z' {
				hasUpper = true
				c += 'a' - 'A'
			}
			buf[j] = c
		}
		field := raw
		if hasUpper {
			field = string(buf[:len(raw)])
		}
		if !viaEnv && field == "env" {
			viaEnv = true
			continue
		}
		if l := lookupShebang(field); l != nil {
			return l
		}
		return nil
	}
	return nil
}

type shebangRule struct {
	name      string
	lang      *Language
	versioned bool
}

var shebangRules = [...]shebangRule{
	{"python", pythonLang, true},
	{"ts-node", typescriptLang, false},
	{"tsx", typescriptLang, false},
	{"node", javascriptLang, true},
	{"nodejs", javascriptLang, false},
	{"deno", javascriptLang, false},
	{"bun", javascriptLang, false},
	{"ruby", rubyLang, true},
	{"lua", luaLang, true},
	{"perl", perlLang, true},
	{"php", phpPageLang, true},
	{"awk", awkLang, false},
	{"gawk", awkLang, false},
	{"mawk", awkLang, false},
	{"nawk", awkLang, false},
	{"pwsh", powershellLang, false},
	{"powershell", powershellLang, false},
	{"elixir", elixirLang, false},
	{"julia", juliaLang, true},
	{"rscript", rLang, false},
	{"crystal", crystalLang, false},
	{"raku", rakuLang, false},
	{"rakudo", rakuLang, false},
	{"mojo", mojoLang, false},
	{"luau", luauLang, false},
	{"nu", nushellLang, false},
	{"nushell", nushellLang, false},
	{"tclsh", tclLang, true},
	{"wish", tclLang, true},
	{"bash", shellLang, true},
	{"sh", shellLang, false},
	{"zsh", shellLang, false},
	{"dash", shellLang, false},
	{"fish", fishLang, false},
	{"racket", racketLang, false},
	{"janet", janetLang, false},
	{"ksh", shellLang, false},
	{"ash", shellLang, false},
	{"mksh", shellLang, false},
}

func lookupShebang(field string) *Language {
	if strings.HasPrefix(field, "luajit") {
		return luaLang
	}
	for i := range shebangRules {
		r := &shebangRules[i]
		if r.versioned {
			if hasVersionedPrefix(field, r.name) {
				return r.lang
			}
		} else if field == r.name {
			return r.lang
		}
	}
	return nil
}

// Languages returns a fresh slice of all built-in [*Language] definitions,
// sorted by [Language.Name]. Both standalone PHP code and HTML-embedded PHP
// pages are registered under the name "php", so that name appears twice.
func Languages() []*Language {
	out := make([]*Language, len(languages))
	copy(out, languages)
	for i := 1; i < len(out); i++ {
		cur := out[i]
		j := i
		for j > 0 && out[j-1].name > cur.name {
			out[j] = out[j-1]
			j--
		}
		out[j] = cur
	}
	return out
}

// words returns the total number of reserved words across all language tables.
func words() int {
	n := 0
	for _, l := range languages {
		s := l.words
		inWord := false
		for i := range len(s) {
			c := s[i]
			if c == ' ' || c == '|' || c == '\t' || c == '\n' {
				inWord = false
			} else if !inWord {
				inWord = true
				n++
			}
		}
	}
	return n
}
