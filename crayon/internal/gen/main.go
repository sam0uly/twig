// Command gen emits the static prepared-language registry and pool capacities
// for the crayon package. It parses the language tables with go/parser so it
// never links into (or is imported by) the crayon package itself.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

type langDef struct {
	varName  string
	name     string
	words    string
	base     string
	flags    int64
	fastScan string
	ctxRule  string
}

type constVal struct {
	value int64
	expr  ast.Expr
}

func main() {
	_, file, _, _ := runtime.Caller(0)
	pkgDir := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	outPath := filepath.Join(pkgDir, "prepared_gen.go")

	entries, err := os.ReadDir(pkgDir)
	if err != nil {
		panic(err)
	}
	fset := token.NewFileSet()
	var files []*ast.File
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "prepared_gen.go" {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(pkgDir, name), nil, 0)
		if err != nil {
			panic(err)
		}
		files = append(files, f)
	}

	// Evaluate package-level integer constants (iota and simple bit shifts/ORs).
	consts := map[string]constVal{}
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			var last ast.Expr
			iotaVal := int64(-1)
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				iotaVal++
				for i, n := range vs.Names {
					expr := last
					if i < len(vs.Values) {
						expr = vs.Values[i]
						last = expr
					} else if expr == nil {
						expr = last
					}
					if expr == nil {
						continue
					}
					v, ok := evalInt(expr, consts, iotaVal)
					if !ok {
						continue
					}
					consts[n.Name] = constVal{value: v, expr: expr}
				}
			}
		}
	}

	var langs []langDef
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				for i, v := range vs.Values {
					u, ok := v.(*ast.UnaryExpr)
					if !ok || u.Op != token.AND {
						continue
					}
					cl, ok := u.X.(*ast.CompositeLit)
					if !ok {
						continue
					}
					id, ok := cl.Type.(*ast.Ident)
					if !ok || id.Name != "Language" {
						continue
					}
					def := langDef{varName: vs.Names[i].Name}
					for _, el := range cl.Elts {
						kv, ok := el.(*ast.KeyValueExpr)
						if !ok {
							continue
						}
						key := kv.Key.(*ast.Ident).Name
						switch key {
						case "name":
							def.name = evalStr(kv.Value)
						case "words":
							def.words = evalStr(kv.Value)
						case "base":
							def.base = identName(kv.Value)
						case "flags":
							def.flags, _ = evalInt(kv.Value, consts, 0)
						case "fastScan":
							def.fastScan = identName(kv.Value)
						case "ctxRule":
							def.ctxRule = identName(kv.Value)
						}
					}
					if def.name == "" {
						panic("language without name: " + def.varName)
					}
					langs = append(langs, def)
				}
			}
		}
	}
	sort.SliceStable(langs, func(i, j int) bool { return langs[i].varName < langs[j].varName })

	// Map contextual-rule preset constants to their slice variable names.
	ctxSlices := map[string]string{}
	for _, f := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "ctxRules" || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				cc, ok := n.(*ast.CaseClause)
				if !ok {
					return true
				}
				for _, e := range cc.List {
					cid := identName(e)
					for _, st := range cc.Body {
						if ret, ok := st.(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
							if sid := identName(ret.Results[0]); sid != "" {
								ctxSlices[cid] = sid
							}
						}
					}
				}
				return true
			})
		}
	}
	ctxWords := map[string][]string{}
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				for i, v := range vs.Values {
					cl, ok := v.(*ast.CompositeLit)
					if !ok {
						continue
					}
					at, ok := cl.Type.(*ast.ArrayType)
					if !ok {
						continue
					}
					elt, ok := at.Elt.(*ast.Ident)
					if !ok || elt.Name != "ctxRule" {
						continue
					}
					var words []string
					for _, el := range cl.Elts {
						kv, ok := el.(*ast.CompositeLit)
						if !ok {
							continue
						}
						for _, field := range kv.Elts {
							fkv, ok := field.(*ast.KeyValueExpr)
							if !ok {
								continue
							}
							if fkv.Key.(*ast.Ident).Name == "word" {
								words = append(words, evalStr(fkv.Value))
							}
						}
					}
					ctxWords[vs.Names[i].Name] = words
				}
			}
		}
	}

	lfNoCase := consts["lfNoCase"].value
	hotNames := map[string]bool{
		"go": true, "rust": true, "python": true, "javascript": true,
		"typescript": true, "tsx": true, "shell": true, "json": true,
		"yaml": true, "toml": true, "markdown": true, "c": true, "cpp": true,
		"java": true, "html": true, "css": true,
	}

	byVar := map[string]langDef{}
	for _, l := range langs {
		byVar[l.varName] = l
	}

	fastSlots, tabSlots, sortedEntries := 0, 0, 0
	for _, l := range langs {
		noCase := l.flags&lfNoCase != 0
		ctx := ctxWords[ctxSlices[l.ctxRule]]
		var srcs []string
		if l.base != "" {
			b, ok := byVar[l.base]
			if !ok {
				panic("unknown base " + l.base + " for " + l.varName)
			}
			if b.words != "" {
				srcs = append(srcs, b.words)
			}
		}
		if l.words != "" {
			srcs = append(srcs, l.words)
		}
		if len(srcs) == 0 && len(ctx) == 0 {
			continue
		}
		hot := (hotNames[l.name] || l.ctxRule != "" && l.ctxRule != "ctxNone") && !noCase && len(srcs) <= 1
		if hot {
			useFast := l.fastScan == "fsCode" || l.fastScan == "fsJS" || l.fastScan == "fsShell"
			var sw []string
			for _, s := range srcs {
				sw = append(sw, strings.FieldsFunc(s, func(r rune) bool {
					return r == ' ' || r == '|' || r == '\t' || r == '\n'
				})...)
			}
			sw = append(sw, ctx...)
			nShort, nLong := 0, 0
			for _, w := range sw {
				if len(w) > 31 {
					continue
				}
				if useFast && len(w) <= 7 {
					nShort++
				} else {
					nLong++
				}
			}
			if nShort > 0 {
				fsize := 8
				for fsize < nShort*2+1 {
					fsize <<= 1
				}
				fastSlots += fsize
			}
			if nLong > 0 {
				tsize := 8
				for tsize < nLong*2+1 {
					tsize <<= 1
				}
				tabSlots += tsize
			}
		} else {
			for _, s := range srcs {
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
					if i-start <= 31 && sec < 6 {
						sortedEntries++
					}
				}
			}
			for _, w := range ctx {
				if len(w) > 0 && len(w) <= 31 {
					panic("non-hot contextual language: " + l.varName)
				}
			}
		}
	}
	// Keep counts conservative and deterministic.
	if fastSlots == 0 || tabSlots == 0 || sortedEntries == 0 {
		panic("unexpected empty pool")
	}

	var b strings.Builder
	b.WriteString("// Code generated by crayon/internal/gen; DO NOT EDIT.\n\npackage crayon\n\n")
	fmt.Fprintf(&b, "const (\n\tpreparedLangCount   = %d\n\tstaticFastSlots     = %d\n\tstaticTabSlots      = %d\n\tstaticSortedEntries = %d\n)\n\n", len(langs), fastSlots, tabSlots, sortedEntries)
	b.WriteString("// preparedLangList lists every language table, including internal template\n// expression tables, in deterministic order.\nvar preparedLangList = [...]*Language{\n")
	for _, l := range langs {
		fmt.Fprintf(&b, "\t%s,\n", l.varName)
	}
	b.WriteString("}\n")
	if err := os.WriteFile(outPath, []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
	fmt.Printf("generated %s: %d languages, fast=%d, tab=%d, sorted=%d\n", outPath, len(langs), fastSlots, tabSlots, sortedEntries)
}

func identName(e ast.Expr) string {
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func evalStr(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			s, err := strconv.Unquote(x.Value)
			if err == nil {
				return s
			}
		}
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return evalStr(x.X) + evalStr(x.Y)
		}
	case *ast.ParenExpr:
		return evalStr(x.X)
	}
	return ""
}

func evalInt(e ast.Expr, consts map[string]constVal, iotaVal int64) (int64, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.INT {
			v, err := strconv.ParseInt(x.Value, 0, 64)
			if err == nil {
				return v, true
			}
		}
	case *ast.Ident:
		if x.Name == "iota" {
			return iotaVal, true
		}
		c, ok := consts[x.Name]
		if ok {
			return c.value, true
		}
	case *ast.ParenExpr:
		return evalInt(x.X, consts, iotaVal)
	case *ast.UnaryExpr:
		v, ok := evalInt(x.X, consts, iotaVal)
		if !ok {
			return 0, false
		}
		switch x.Op {
		case token.SUB:
			return -v, true
		case token.XOR:
			return ^v, true
		}
	case *ast.BinaryExpr:
		a, ok := evalInt(x.X, consts, iotaVal)
		if !ok {
			return 0, false
		}
		bb, ok := evalInt(x.Y, consts, iotaVal)
		if !ok {
			return 0, false
		}
		switch x.Op {
		case token.ADD:
			return a + bb, true
		case token.SUB:
			return a - bb, true
		case token.OR:
			return a | bb, true
		case token.AND:
			return a & bb, true
		case token.XOR:
			return a ^ bb, true
		case token.SHL:
			if bb < 0 || bb >= 64 {
				return 0, false
			}
			return a << uint(bb), true
		case token.SHR:
			if bb < 0 || bb >= 64 {
				return 0, false
			}
			return a >> uint(bb), true
		}
	}
	return 0, false
}
