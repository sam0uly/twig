package crayon

import (
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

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
}

// fenceTag maps a fenced code block's info tag to a table without allocating.
// An unknown or missing tag returns nil, which leaves the body plain.
func fenceTag(tag string) *Language {
	if len(tag) == 0 || len(tag) > 32 {
		return nil
	}
	hasUpper := false
	for i := range len(tag) {
		if c := tag[i]; 'A' <= c && c <= 'Z' {
			hasUpper = true
			break
		}
	}
	if hasUpper {
		var buf [32]byte
		for i := range len(tag) {
			buf[i] = lowerASCII(tag[i])
		}
		tag = string(buf[:len(tag)])
	}
	switch tag {
	case "go", "golang":
		return goLang
	case "rust", "rs":
		return rustLang
	case "python", "py", "python3", "py3", "starlark":
		return pythonLang
	case "js", "javascript", "jsx", "mjs", "cjs":
		return javascriptLang
	case "ts", "typescript", "mts", "cts":
		return typescriptLang
	case "tsx":
		return typescriptJSX
	case "sh", "bash", "shell", "zsh", "fish", "ksh", "console", "dotenv", "env", "gitignore":
		return shellLang
	case "dockerfile", "docker", "containerfile":
		return dockerfileLang
	case "makefile", "make", "mk", "just", "justfile":
		return makefileLang
	case "cmake":
		return cmakeLang
	case "json", "jsonc", "json5", "jsonl", "ndjson":
		return jsonLang
	case "yaml", "yml":
		return yamlLang
	case "toml":
		return tomlLang
	case "sql", "postgresql", "postgres", "mysql", "sqlite":
		return sqlLang
	case "html", "htm":
		return htmlLang
	case "vue":
		return vueLang
	case "svelte":
		return svelteLang
	case "css", "scss", "sass", "less":
		return cssLang
	case "c", "h":
		return cLang
	case "cpp", "c++", "cc", "cxx", "hpp":
		return cppLang
	case "java":
		return javaLang
	case "cs", "csharp", "c#":
		return csharpLang
	case "kotlin", "kt", "kts":
		return kotlinLang
	case "swift":
		return swiftLang
	case "scala":
		return scalaLang
	case "dart":
		return dartLang
	case "groovy", "gradle":
		return groovyLang
	case "ruby", "rb", "rake":
		return rubyLang
	case "php":
		return phpLang
	case "phtml", "php-html":
		return phpPageLang
	case "lua":
		return luaLang
	case "haskell", "hs":
		return haskellLang
	case "elm":
		return elmLang
	case "elixir", "ex", "exs":
		return elixirLang
	case "eex", "heex", "leex":
		return eexLang
	case "erlang", "erl":
		return erlangLang
	case "ocaml", "ml":
		return ocamlLang
	case "clojure", "clj", "cljs", "edn":
		return clojureLang
	case "zig":
		return zigLang
	case "r":
		return rLang
	case "julia", "jl":
		return juliaLang
	case "perl", "pl":
		return perlLang
	case "powershell", "ps1", "pwsh":
		return powershellLang
	case "hcl", "terraform", "tf", "tofu":
		return hclLang
	case "proto", "protobuf":
		return protoLang
	case "graphql", "gql":
		return graphqlLang
	case "nix":
		return nixLang
	case "solidity", "sol":
		return solidityLang
	case "asm", "nasm":
		return asmLang
	case "ini", "conf", "cfg", "properties", "gitconfig", "editorconfig":
		return iniLang
	case "xml", "svg":
		return xmlLang
	case "markdown", "md", "mdx":
		return markdownLang
	case "d", "di":
		return dLang
	case "nim":
		return nimLang
	case "crystal", "cr":
		return crystalLang
	case "objc", "objective-c", "objectivec":
		return objcLang
	case "cuda", "cu", "cuh":
		return cudaLang
	case "fortran", "f90", "f95":
		return fortranLang
	case "latex", "tex":
		return latexLang
	case "verilog", "systemverilog", "sv", "svh":
		return verilogLang
	case "awk":
		return awkLang
	case "tcl":
		return tclLang
	case "batch", "bat", "cmd", "dos":
		return batchLang
	case "vim", "vimscript":
		return vimLang
	case "lisp", "scheme", "scm", "cl", "el", "elisp", "emacs-lisp":
		return lispLang
	case "fsharp", "f#", "fs":
		return fsharpLang
	case "purescript", "purs":
		return purescriptLang
	case "raku", "perl6", "p6":
		return rakuLang
	case "nginx":
		return nginxLang
	case "astro":
		return astroLang
	case "jinja", "jinja2", "j2", "njk", "nunjucks", "twig":
		return jinjaLang
	case "handlebars", "hbs", "mustache":
		return handlebarsLang
	case "erb":
		return erbLang
	case "ejs":
		return ejsLang
	case "liquid":
		return liquidLang
	case "diff", "patch":
		return diffLang
	case "rst", "restructuredtext":
		return rstLang
	case "asciidoc", "adoc":
		return asciidocLang
	case "typst", "typ":
		return typstLang
	case "mermaid", "mmd":
		return mermaidLang
	case "gleam":
		return gleamLang
	case "odin":
		return odinLang
	case "mojo":
		return mojoLang
	case "luau":
		return luauLang
	case "gdscript", "gd":
		return gdscriptLang
	case "glsl", "vert", "frag", "geom", "comp":
		return glslLang
	case "wgsl":
		return wgslLang
	case "hlsl", "fx":
		return hlslLang
	case "prisma":
		return prismaLang
	case "cue":
		return cueLang
	case "rego":
		return regoLang
	case "jsonnet", "libsonnet":
		return jsonnetLang
	case "kdl":
		return kdlLang
	case "nushell", "nu":
		return nushellLang
	case "thrift":
		return thriftLang
	case "vhdl", "vhd":
		return vhdlLang
	case "wat", "wast", "wasm":
		return watLang
	case "llvm", "ll":
		return llvmLang
	case "pascal", "pas", "delphi":
		return pascalLang
	case "vb", "vbnet", "vb.net", "vba", "vbs", "visualbasic":
		return vbLang
	}
	return nil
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

type detectSlot struct {
	key  string
	lang *Language
}

type detectSlot64 struct {
	key  uint64
	lang *Language
}

var (
	detectMapsReady   atomic.Bool
	detectMapsOnce    sync.Once
	detectFileTab     []detectSlot
	detectFileMask    uint32
	detectFileMin     int
	detectFileMax     int
	detectFileLenMask [256]uint32
	detectPrefixFirst [256]bool
	detectExt64Tab    []detectSlot64
	detectExt64Mask   uint32
	detectExtTab      []detectSlot
	detectExtMask     uint32
	detectExtMin      int
	detectExtMax      int
)

// Note: Detection hash tables are built lazily on first Detect/Lookup call;
// detectMapsReady allows a lock-free atomic fast path once initialized.
func ensureDetectMaps() {
	if detectMapsReady.Load() {
		return
	}
	detectMapsOnce.Do(func() {
		initDetectMaps()
		detectMapsReady.Store(true)
	})
}

func packExt64(s string) uint64 {
	var k uint64
	for i := len(s) - 1; i >= 0; i-- {
		k = (k << 8) | uint64(s[i])
	}
	return k
}

func buildDetectTable(entries []detectSlot) ([]detectSlot, uint32) {
	size := 16
	for size < len(entries)*3 {
		size <<= 1
	}
	tab := make([]detectSlot, size)
	mask := uint32(size - 1)
	for _, e := range entries {
		slot := wordHash(e.key) & mask
		for tab[slot].lang != nil {
			slot = (slot + 1) & mask
		}
		tab[slot] = e
	}
	return tab, mask
}

func buildDetectTable64(entries []detectSlot64) ([]detectSlot64, uint32) {
	size := 16
	for size < len(entries)*3 {
		size <<= 1
	}
	tab := make([]detectSlot64, size)
	mask := uint32(size - 1)
	for _, e := range entries {
		slot := uint32((e.key*0x9e3779b97f4a7c15)>>32) & mask
		for tab[slot].lang != nil {
			slot = (slot + 1) & mask
		}
		tab[slot] = e
	}
	return tab, mask
}

func isPathSep(c byte) bool {
	return c == '/' || c == '\\'
}

func initDetectMaps() {
	seenFile := make(map[string]struct{}, 64)
	seenExt := make(map[string]struct{}, 224)
	files := make([]detectSlot, 0, 64)
	exts64 := make([]detectSlot64, 0, 224)
	exts := make([]detectSlot, 0, 16)
	detectFileMin = 1 << 30
	detectExtMin = 1 << 30
	for _, c := range []byte{'d', 'D', 'c', 'C', '.', 'm', 'M'} {
		detectPrefixFirst[c] = true
	}
	for _, l := range languages {
		for _, name := range l.files {
			lo := strings.ToLower(name)
			if _, exists := seenFile[lo]; !exists {
				seenFile[lo] = struct{}{}
				files = append(files, detectSlot{key: lo, lang: l})
				if len(lo) > 0 && len(lo) < 32 {
					bit := uint32(1) << len(lo)
					detectFileLenMask[lo[0]] |= bit
					if 'a' <= lo[0] && lo[0] <= 'z' {
						detectFileLenMask[lo[0]-'a'+'A'] |= bit
					}
				}
				if len(lo) < detectFileMin {
					detectFileMin = len(lo)
				}
				if len(lo) > detectFileMax {
					detectFileMax = len(lo)
				}
			}
		}
		for _, ext := range l.exts {
			lo := strings.ToLower(ext)
			if _, exists := seenExt[lo]; !exists {
				seenExt[lo] = struct{}{}
				if len(lo) <= 8 {
					exts64 = append(exts64, detectSlot64{key: packExt64(lo), lang: l})
				} else {
					exts = append(exts, detectSlot{key: lo, lang: l})
				}
				if len(lo) < detectExtMin {
					detectExtMin = len(lo)
				}
				if len(lo) > detectExtMax {
					detectExtMax = len(lo)
				}
			}
		}
	}
	detectFileTab, detectFileMask = buildDetectTable(files)
	detectExt64Tab, detectExt64Mask = buildDetectTable64(exts64)
	detectExtTab, detectExtMask = buildDetectTable(exts)
}

func lookupDetectStr(tab []detectSlot, mask uint32, key string) *Language {
	for slot := wordHash(key) & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e.lang == nil {
			return nil
		}
		if e.key == key {
			return e.lang
		}
	}
}

func lookupDetectBytes(tab []detectSlot, mask uint32, key []byte) *Language {
	for slot := wordHashBytes(key) & mask; ; slot = (slot + 1) & mask {
		e := tab[slot]
		if e.lang == nil {
			return nil
		}
		if equalStrBytes(e.key, key) {
			return e.lang
		}
	}
}

// Detect returns the [Language] matching path and optional firstLine, or nil
// if unrecognized. It checks exact filenames, file extensions, prefix/suffix
// conventions (Dockerfile.*, Containerfile.*, .env.*, Makefile.*), overloaded
// header/module extensions (.h, .m, .pp), and firstLine shebangs, headers, or
// Vim/Emacs modelines, accepting both '/' and '\' separators. Once detection
// tables are initialized, Detect allocates zero bytes.
func Detect(path, firstLine string) *Language {
	ensureDetectMaps()
	end := len(path)
	for end > 0 && (path[end-1] == '/' || path[end-1] == '\\') {
		end--
	}
	if end > 0 {
		// Phase 1: scan the short extension suffix up to '.' or a separator,
		// packing <=8-byte lowercased extensions into extKey on the fly.
		var extKey uint64
		dot := -1
		i := end - 1
		for i >= 0 {
			c := path[i]
			if c == '.' {
				if end-i <= 8 {
					extKey = (extKey << 8) | '.'
				}
				dot = i
				i--
				break
			}
			if c == '/' || c == '\\' {
				goto foundSep
			}
			if c-'A' < 26 {
				c += 'a' - 'A'
			}
			if end-i <= 8 {
				extKey = (extKey << 8) | uint64(c)
			}
			i--
		}
		// Phase 2: scan the remaining basename bytes for a path separator.
		for i >= 0 && path[i] != '/' && path[i] != '\\' {
			i--
		}
	foundSep:
		baseStart := i + 1
		base := path[baseStart:end]
		if len(base) < 32 && detectFileLenMask[base[0]]&(1<<uint(len(base))) != 0 {
			var buf [32]byte
			hasUpper := false
			for j := range len(base) {
				c := base[j]
				if c-'A' < 26 {
					hasUpper = true
					c += 'a' - 'A'
				}
				buf[j] = c
			}
			if !hasUpper {
				if l := lookupDetectStr(detectFileTab, detectFileMask, base); l != nil {
					return l
				}
			} else if l := lookupDetectBytes(detectFileTab, detectFileMask, buf[:len(base)]); l != nil {
				return l
			}
		}
		if dot >= baseStart {
			extLen := end - dot
			if extLen <= 8 {
				for slot := uint32((extKey*0x9e3779b97f4a7c15)>>32) & detectExt64Mask; ; slot = (slot + 1) & detectExt64Mask {
					e := detectExt64Tab[slot]
					if e.key == extKey {
						if firstLine == "" {
							return e.lang
						}
						return disambiguateFirstLine(e.lang, path[dot:end], firstLine)
					}
					if e.lang == nil {
						break
					}
				}
			} else if extLen <= detectExtMax && extLen <= 32 {
				var buf [32]byte
				for j := range extLen {
					buf[j] = lowerASCII(path[dot+j])
				}
				if l := lookupDetectBytes(detectExtTab, detectExtMask, buf[:extLen]); l != nil {
					return l
				}
			}
			if detectPrefixFirst[base[0]] {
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
// non-empty line. Once initialized, DetectContent allocates zero bytes.
func DetectContent(path, head string) *Language {
	ensureDetectMaps()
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
			t := trimLeadingSpaceBOM(firstLine)
			if len(t) > 0 && (t[0] == '%' || strings.HasPrefix(t, "function ") || strings.HasPrefix(t, "function\t")) {
				return nil
			}
		}
	case pascalLang:
		if len(ext) == 3 && lowerASCII(ext[1]) == 'p' && lowerASCII(ext[2]) == 'p' {
			t := trimLeadingSpaceBOM(firstLine)
			if len(t) > 0 && t[0] == '#' {
				return nil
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
		switch {
		case hasVersionedPrefix(field, "python"):
			return pythonLang
		case field == "ts-node" || field == "tsx":
			return typescriptLang
		case hasVersionedPrefix(field, "node") || field == "nodejs" || field == "deno" || field == "bun":
			return javascriptLang
		case hasVersionedPrefix(field, "ruby"):
			return rubyLang
		case hasVersionedPrefix(field, "lua") || strings.HasPrefix(field, "luajit"):
			return luaLang
		case hasVersionedPrefix(field, "perl"):
			return perlLang
		case hasVersionedPrefix(field, "php"):
			return phpPageLang
		case field == "awk" || field == "gawk" || field == "mawk" || field == "nawk":
			return awkLang
		case field == "pwsh" || field == "powershell":
			return powershellLang
		case field == "elixir":
			return elixirLang
		case hasVersionedPrefix(field, "julia"):
			return juliaLang
		case field == "rscript":
			return rLang
		case field == "crystal":
			return crystalLang
		case field == "raku" || field == "rakudo":
			return rakuLang
		case field == "mojo":
			return mojoLang
		case field == "luau":
			return luauLang
		case field == "nu" || field == "nushell":
			return nushellLang
		case hasVersionedPrefix(field, "tclsh") || hasVersionedPrefix(field, "wish"):
			return tclLang
		case field == "sh" || hasVersionedPrefix(field, "bash") || field == "zsh" || field == "dash" ||
			field == "fish" || field == "ksh" || field == "ash" || field == "mksh":
			return shellLang
		}
		return nil
	}
	return nil
}

// Languages returns a fresh slice of all built-in [*Language] definitions,
// sorted by [Language.Name]. Both standalone PHP code and HTML-embedded PHP
// pages are registered under the name "php", so that name appears twice.
func Languages() []*Language {
	out := make([]*Language, len(languages))
	copy(out, languages)
	slices.SortStableFunc(out, func(a, b *Language) int {
		return strings.Compare(a.name, b.name)
	})
	return out
}

// words returns the total number of reserved words across all language tables.
func words() int {
	n := 0
	for _, l := range languages {
		n += len(strings.Fields(l.keywords)) + len(strings.Fields(l.types)) +
			len(strings.Fields(l.consts)) + len(strings.Fields(l.bools)) +
			len(strings.Fields(l.builtins))
	}
	return n
}
