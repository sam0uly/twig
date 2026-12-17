package harness

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type langPair struct {
	lang string
	ts   string
}

// upstreamDirLangs maps an upstream test tree's language directory to the
// crayon language name and the gotreesitter grammar name.
var upstreamDirLangs = map[string]langPair{
	// tree-sitter test/highlight directories.
	"c":          {"c", "c"},
	"cpp":        {"cpp", "cpp"},
	"csharp":     {"csharp", "c_sharp"},
	"css":        {"css", "css"},
	"elixir":     {"elixir", "elixir"},
	"heex":       {"heex", "heex"},
	"html":       {"html", "html"},
	"java":       {"java", "java"},
	"javascript": {"javascript", "javascript"},
	"lua":        {"lua", "lua"},
	"nix":        {"nix", "nix"},
	"php":        {"php", "php"},
	"python":     {"python", "python"},
	"ruby":       {"ruby", "ruby"},
	"scala":      {"scala", "scala"},
	"swift":      {"swift", "swift"},
	"toml":       {"toml", "toml"},
	"yaml":       {"yaml", "yaml"},
	// nvim-treesitter and sublimehq/Packages directories.
	"bash":        {"shell", "bash"},
	"clojure":     {"clojure", "clojure"},
	"d":           {"d", "d"},
	"erlang":      {"erlang", "erlang"},
	"go":          {"go", "go"},
	"groovy":      {"groovy", "groovy"},
	"haskell":     {"haskell", "haskell"},
	"json":        {"json", "json"},
	"julia":       {"julia", "julia"},
	"lisp":        {"lisp", "commonlisp"},
	"makefile":    {"makefile", "make"},
	"markdown":    {"markdown", "markdown"},
	"objective-c": {"objc", "objc"},
	"ocaml":       {"ocaml", "ocaml"},
	"perl":        {"perl", "perl"},
	"proto":       {"proto", "proto"},
	"r":           {"r", "r"},
	"rust":        {"rust", "rust"},
	"shellscript": {"shell", "bash"},
	"solidity":    {"solidity", "solidity"},
	"sql":         {"sql", "sql"},
	"tcl":         {"tcl", "tcl"},
	"typescript":  {"typescript", "typescript"},
	"xml":         {"xml", "xml"},
}

// upstreamTestLangs maps the real-world benchmark inputs under
// testdata/upstream/bench to languages and grammars.
var upstreamBenchLangs = map[string]langPair{
	"syntect_highlight_test.erb":            {"erb", "embedded_template"},
	"syntect_jquery.js":                     {"javascript", "javascript"},
	"syntect_parser.rs":                     {"rust", "rust"},
	"vscode_JavaScript.tmLanguage.json.txt": {"json", "json"},
	"vscode_bootstrap.css.txt":              {"css", "css"},
	"vscode_bootstrap.min.css.txt":          {"css", "css"},
	"vscode_large.js.txt":                   {"javascript", "javascript"},
	"vscode_large.min.js.txt":               {"javascript", "javascript"},
	"vscode_main.08642f99.css.txt":          {"css", "css"},
	"vscode_minified.js.txt":                {"javascript", "javascript"},
	"vscode_vscode.d.ts.txt":                {"typescript", "typescript"},
}

// conformanceLangs maps the multi-feature conformance fixtures to languages
// and grammars.
var conformanceLangs = map[string]langPair{
	"astro_conformance.astro":      {"astro", "astro"},
	"css_scss_conformance.scss":    {"scss", "scss"},
	"erb_conformance.erb":          {"erb", "embedded_template"},
	"go_conformance.go.txt":        {"go", "go"},
	"heex_conformance.heex":        {"heex", "heex"},
	"html_embeds_conformance.html": {"html", "html"},
	"jinja_conformance.jinja2":     {"jinja", "jinja2"},
	"luau_conformance.luau":        {"luau", "luau"},
	"markdown_conformance.md":      {"markdown", "markdown"},
	"pascal_conformance.pas":       {"pascal", "pascal"},
	"php_conformance.php":          {"php", "php"},
	"prisma_conformance.prisma":    {"prisma", "prisma"},
	"python_conformance.py":        {"python", "python"},
	"ruby_conformance.rb":          {"ruby", "ruby"},
	"rust_conformance.rs":          {"rust", "rust"},
	"shell_conformance.sh":         {"shell", "bash"},
	"sql_conformance.sql":          {"sql", "sql"},
	"tsx_conformance.tsx":          {"tsx", "tsx"},
	"wat_conformance.wat":          {"wat", "wat"},
	"wgsl_conformance.wgsl":        {"wgsl", "wgsl"},
	"yaml_conformance.yaml":        {"yaml", "yaml"},
}

// LoadUpstream loads the pinned upstream suites and the conformance suite:
//
//   - suite "upstream": every file under upstreamRoot/treesitter,
//     upstreamRoot/nvim_treesitter, and upstreamRoot/sublime, mapped by language
//     directory (and by extension for the multi-language dirs).
//   - suite "bench": the real-world benchmark inputs under upstreamRoot/bench.
//   - suite "conformance": the multi-feature fixtures under conformanceRoot.
//
// Files whose language has no gotreesitter grammar are skipped.
func LoadUpstream(upstreamRoot, conformanceRoot string) ([]File, error) {
	var out []File
	for _, src := range []string{"treesitter", "nvim_treesitter", "sublime"} {
		base := filepath.Join(upstreamRoot, src)
		dirs, err := os.ReadDir(base)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", base, err)
		}
		for _, d := range dirs {
			if !d.IsDir() {
				continue
			}
			langDir := d.Name()
			var paths []string
			if err := walkFiles(filepath.Join(base, langDir), &paths); err != nil {
				return nil, err
			}
			for _, p := range paths {
				pair, ok := upstreamPairFor(src, langDir, p)
				if !ok {
					continue
				}
				f, err := ReadFile("upstream", p)
				if err != nil {
					return nil, err
				}
				f.Lang, f.TSLang = pair.lang, pair.ts
				out = append(out, f)
			}
		}
	}
	if err := appendNamedSuite(&out, "bench", filepath.Join(upstreamRoot, "bench"), upstreamBenchLangs); err != nil {
		return nil, err
	}
	if err := appendNamedSuite(&out, "conformance", conformanceRoot, conformanceLangs); err != nil {
		return nil, err
	}
	return out, nil
}

func walkFiles(dir string, dst *[]string) error {
	return filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			*dst = append(*dst, path)
		}
		return nil
	})
}

func upstreamPairFor(src, langDir, path string) (langPair, bool) {
	if src == "nvim_treesitter" && langDir == "ecma" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".js":
			return langPair{"javascript", "javascript"}, true
		case ".ts":
			return langPair{"typescript", "typescript"}, true
		}
		return langPair{}, false
	}
	if src == "sublime" && langDir == "cpp" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".c":
			return langPair{"c", "c"}, true
		case ".cpp", ".h":
			return langPair{"cpp", "cpp"}, true
		}
		return langPair{}, false
	}
	pair, ok := upstreamDirLangs[langDir]
	return pair, ok
}

func appendNamedSuite(out *[]File, suite, dir string, langs map[string]langPair) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read %s: %w", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		pair, ok := langs[e.Name()]
		if !ok {
			continue
		}
		f, err := ReadFile(suite, filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		f.Lang, f.TSLang = pair.lang, pair.ts
		*out = append(*out, f)
	}
	return nil
}
