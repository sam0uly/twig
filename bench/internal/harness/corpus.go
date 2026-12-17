package harness

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A File is one corpus input, read once and shared by every engine. Lang and
// TSLang are set from overrides.json where filename detection alone picks the
// wrong grammar or engine language.
type File struct {
	Suite     string
	Path      string
	Name      string
	Src       string
	Lines     []string
	FirstLine string
	Lang      string
	TSLang    string
}

// LoadDir reads every regular file directly inside dir, sorted by name.
func LoadDir(suite, dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		names = append(names, e.Name())
	}
	sort.Strings(names)
	files := make([]File, 0, len(names))
	for _, name := range names {
		f, err := ReadFile(suite, filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, nil
}

// ReadFile loads one file, normalizing CRLF line endings and dropping one
// trailing newline so line indexing is identical for every engine.
func ReadFile(suite, path string) (File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return File{}, err
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.TrimSuffix(s, "\n")
	lines := strings.Split(s, "\n")
	first := ""
	if len(lines) > 0 {
		first = lines[0]
	}
	return File{
		Suite:     suite,
		Path:      path,
		Name:      filepath.Base(path),
		Src:       s,
		Lines:     lines,
		FirstLine: first,
	}, nil
}

// Suites lists the corpus suites in reporting order.
var Suites = [...]string{"main", "longtail", "conformance", "bench", "upstream"}

var corpusSuites = [...]string{"main", "longtail"}

type manifestEntry struct {
	File string `json:"file"`
	Lang string `json:"lang"`
	TS   string `json:"ts"`
}

// LoadCorpus reads the standard suite directories under root: main (the 15
// headline languages) and longtail (the rest of crayon/testdata plus the 50
// added languages, with explicit engine language and grammar names from
// overrides.json where needed). Missing suite directories are errors so a
// partial corpus cannot silently produce numbers.
func LoadCorpus(root string) ([]File, error) {
	var all []File
	for _, suite := range corpusSuites {
		dir := filepath.Join(root, suite)
		files, err := LoadDir(suite, dir)
		if err != nil {
			return nil, fmt.Errorf("load %s suite: %w", suite, err)
		}
		if len(files) == 0 {
			return nil, fmt.Errorf("corpus suite %s is empty", dir)
		}
		if err := applyOverrides(files, filepath.Join(root, "overrides.json")); err != nil {
			return nil, fmt.Errorf("load overrides manifest: %w", err)
		}
		all = append(all, files...)
	}
	return all, nil
}

// applyOverrides assigns language and grammar names to matching files. The
// manifest is an override list; missing files are fine, unreadable manifests
// are not.
func applyOverrides(files []File, path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	var entries []manifestEntry
	if err := json.Unmarshal(b, &entries); err != nil {
		return err
	}
	byName := make(map[string]manifestEntry, len(entries))
	for _, e := range entries {
		byName[e.File] = e
	}
	matched := 0
	for i := range files {
		e, ok := byName[files[i].Name]
		if !ok {
			continue
		}
		files[i].Lang = e.Lang
		files[i].TSLang = e.TS
		matched++
	}
	return nil
}
