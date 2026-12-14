package crayon

var dockerfileLang = &Language{
	name:      "dockerfile",
	noCase:    true,
	vars:      true,
	hashSpace: true,
	heredoc:   hdShell,
	literals:  litDocker | litShell,
	exts:      []string{".dockerfile"},
	files:     []string{"Dockerfile", "Containerfile"},
	lineCmt:   []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', MultiLine: true, Interp: interpShell},
		{Quote: '\'', MultiLine: true},
	},
	keywords: "from run cmd label expose env add copy entrypoint volume user workdir arg onbuild stopsignal healthcheck shell as",
}

var cmakeLang = &Language{
	name:    "cmake",
	noCase:  true,
	vars:    true,
	exts:    []string{".cmake"},
	files:   []string{"CMakeLists.txt"},
	lineCmt: []string{"#"},
	block:   [2]string{"#[[", "]]"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Interp: interpDollarBrace},
	},
	keywords: "cmake_minimum_required project add_executable add_library add_subdirectory add_custom_command add_custom_target target_link_libraries target_include_directories target_compile_definitions target_compile_options target_sources find_package set unset option if elseif else endif foreach endforeach while endwhile function endfunction macro endmacro include install message return list string file math configure_file enable_testing add_test",
	bools:    "on off true false yes no",
	hints:    true,
}

var makefileLang = &Language{
	name:     "makefile",
	vars:     true,
	hyphen:   true,
	keySep:   ':',
	literals: litMake,
	exts:     []string{".mk", ".mak", ".just"},
	files:    []string{"Makefile", "GNUmakefile", "Justfile"},
	lineCmt:  []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\''},
	},
	keywords: "include sinclude undefine ifeq ifneq ifdef ifndef else endif define endef export unexport override vpath",
	hints:    true,
}

var sqlLang = &Language{
	name:    "sql",
	exts:    []string{".sql", ".psql"},
	lineCmt: []string{"--"},
	block:   [2]string{"/*", "*/"},
	raw:     []rawKind{rawSQLDollar},
	strings: []stringRule{
		{Quote: '\'', DoubleEscape: true, MultiLine: true},
		{Quote: '"', DoubleEscape: true},
	},
	keywords: "abort add all alter always analyze and any as asc authorization begin between by cache cascade case cast character check cluster coalesce collate column comment commit concurrently conflict constraint copy cost create cross current_date current_time current_timestamp cycle database deallocate declare default deferrable deferred delete desc distinct do domain drop else elsif end escape exception execute exists explain extension fetch first for foreign format freeze from full function generated grant group having header if ifnull ilike immutable in increment index inherits initially inner insert intersect into is join key language last left like limit listen loop materialized maxvalue minvalue next not nothing notice notify nulls offset on only or order outer over owned owner parallel partition percent perform prepare primary privileges procedure raise recursive references refresh reindex release rename replace restrict returning returns revoke right role rollback rows safe savepoint schema select sequence set show similar stable start stored table tablespace temp temporary then ties trigger truncate type union unique unlisten unlogged unsafe update user using vacuum values varying view virtual volatile when where while window with without zone",
	types:    "bigint bigserial blob bool boolean bytea char date decimal double int integer json jsonb numeric real serial smallint text time timestamp timestamptz uuid varchar",
	consts:   "null",
	bools:    "true false",
	// SQL spells its reserved words in any case, and the table is lowercase.
	noCase: true,
}

var jsonLang = &Language{
	name:    "json",
	bools:   "true false",
	keySep:  ':',
	exts:    []string{".json", ".jsonc", ".json5", ".jsonl", ".ndjson", ".webmanifest"},
	files:   []string{".eslintrc", ".prettierrc", ".babelrc", ".swcrc"},
	lineCmt: []string{"//"},
	block:   [2]string{"/*", "*/"},
	strings: []stringRule{{Quote: '"', Escape: '\\'}},
	consts:  "null",
}

var yamlLang = &Language{
	name:        "yaml",
	bools:       "true false True False TRUE FALSE",
	hyphen:      true,
	keySep:      ':',
	hashSpace:   true,
	blockScalar: true,
	literals:    litYAML,
	exts:        []string{".yml", ".yaml"},
	lineCmt:     []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', DoubleEscape: true},
	},
	consts: "null yes no on off",
}

var tomlLang = &Language{
	name:     "toml",
	bools:    "true false",
	hyphen:   true,
	keySep:   '=',
	literals: litTOML,
	exts:     []string{".toml"},
	files:    []string{"Cargo.lock"},
	lineCmt:  []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true},
		{Quote: '\'', Repeat: true},
	},
}

var hclLang = &Language{
	name:     "hcl",
	hyphen:   true,
	literals: litHCL,
	exts:     []string{".tf", ".tfvars", ".hcl", ".nomad", ".tofu"},
	lineCmt:  []string{"#", "//"},
	block:    [2]string{"/*", "*/"},
	strings:  []stringRule{{Quote: '"', Escape: '\\', Interp: interpDollarBrace}},
	heredoc:  hdHCL,
	keySep:   '=',
	keywords: "count data depends_on dynamic for_each import lifecycle locals module output provider resource terraform variable",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var protoLang = &Language{
	name:     "proto",
	exts:     []string{".proto"},
	lineCmt:  []string{"//"},
	block:    [2]string{"/*", "*/"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	keySep:   '=',
	keywords: "edition enum extend extensions import map message oneof option package public repeated required reserved rpc returns service stream syntax weak optional",
	types:    "bool bytes double fixed32 fixed64 float int32 int64 sfixed32 sfixed64 sint32 sint64 string uint32 uint64",
	bools:    "true false",
	hints:    true,
}

var nixLang = &Language{
	name:    "nix",
	exts:    []string{".nix"},
	lineCmt: []string{"#"},
	block:   [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Interp: interpDollarBrace},
		// '' opens the indented string; it spans lines and its own pair
		// introduces the escapes.
		{Quote: '\'', Pair: true, MultiLine: true, Interp: interpDollarBrace},
	},
	keywords: "assert else if in inherit let or rec then with import builtins derivation",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var graphqlLang = &Language{
	name:     "graphql",
	exts:     []string{".graphql", ".gql"},
	lineCmt:  []string{"#"},
	strings:  []stringRule{{Quote: '"', Escape: '\\', Repeat: true}},
	keywords: "directive enum extend fragment implements input interface mutation on query scalar schema subscription type union",
	types:    "Boolean Float ID Int String",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

// markdownLang handles Markdown via litMarkdown inline rules (scanMarkdownCode,
// scanMarkdownEmph), headings, and fenced embed blocks (plus line-start triple
// backticks when scanning via line without an enclosing Scanner embed).
var markdownLang = &Language{
	name:     "markdown",
	exts:     []string{".md", ".markdown", ".mdown", ".mdx"},
	heading:  '#',
	literals: litMarkdown,
	embed: []embedRule{
		{Fence: true},
	},
	strings: []stringRule{
		{Quote: '`', Repeat: true},
	},
}

var iniLang = &Language{
	name:      "ini",
	hyphen:    true,
	hashSpace: true,
	exts:      []string{".ini", ".cfg", ".conf", ".properties"},
	files:     []string{".gitconfig", ".gitmodules", ".editorconfig"},
	lineCmt:   []string{";", "#"},
	strings:   []stringRule{{Quote: '"'}, {Quote: '\''}},
	keySep:    '=',
	bools:     "true false yes no on off",
}

// latexLang is LaTeX: \command keywords, escaped control symbols and % comments.
var latexLang = &Language{
	name:         "latex",
	exts:         []string{".tex", ".sty", ".cls"},
	lineCmt:      []string{"%"},
	backslashCmd: true,
}

var nginxLang = &Language{
	name:    "nginx",
	files:   []string{"nginx.conf"},
	lineCmt: []string{"#"},
	vars:    true,
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "server listen root location proxy_pass upstream index try_files worker_processes events http stream include error_page rewrite return set if add_header access_log error_log keepalive_timeout sendfile tcp_nopush client_max_body_size ssl_certificate ssl_certificate_key server_name resolver map limit_req zone",
}

var diffLang = &Language{
	name:     "diff",
	exts:     []string{".diff", ".patch"},
	literals: litDiff,
}

var rstLang = &Language{
	name:         "rst",
	exts:         []string{".rst"},
	lineCmt:      []string{".."},
	commentFirst: true,
	atoms:        true,
	literals:     litMarkdown,
	strings:      []stringRule{{Quote: '`', Repeat: true}},
}

var asciidocLang = &Language{
	name:         "asciidoc",
	exts:         []string{".adoc", ".asciidoc"},
	heading:      '=',
	lineCmt:      []string{"//"},
	commentFirst: true,
	literals:     litMarkdown | litAsciiDoc,
	strings:      []stringRule{{Quote: '`', Repeat: true}},
}

var typstLang = &Language{
	name:     "typst",
	exts:     []string{".typ"},
	heading:  '=',
	lineCmt:  []string{"//"},
	block:    [2]string{"/*", "*/"},
	nest:     true,
	literals: litMarkdown,
	embed:    []embedRule{{Fence: true, BacktickOnly: true}},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', MultiLine: true},
		{Quote: '`', Repeat: true},
	},
	keywords: "and as break context continue else for if import in include let not or return set show while",
	consts:   "auto none",
	bools:    "true false",
	hints:    true,
}

var mermaidLang = &Language{
	name:     "mermaid",
	exts:     []string{".mmd", ".mermaid"},
	hyphen:   true,
	lineCmt:  []string{"%%"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	keywords: "C4Context activate alt and autonumber axisFormat block-beta break call class classDef classDiagram click critical dateFormat deactivate direction else end erDiagram flowchart gantt gitGraph graph journey left linkStyle loop mindmap Note of opt option over par participant pie quadrantChart rect requirementDiagram right sankey-beta section sequenceDiagram state stateDiagram stateDiagram-v2 style subgraph timeline title xychart-beta",
	consts:   "BT LR RL TB TD",
	bools:    "true false",
}

var prismaLang = &Language{
	name:     "prisma",
	exts:     []string{".prisma"},
	lineCmt:  []string{"//"},
	docCmt:   []string{"///"},
	atPrefix: atDecorator,
	keySep:   '=',
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	keywords: "datasource enum generator model type view",
	types:    "BigInt Boolean Bytes DateTime Decimal Float Int Json String Unsupported",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var cueLang = &Language{
	name:    "cue",
	exts:    []string{".cue"},
	lineCmt: []string{"//"},
	raw:     []rawKind{rawSwift},
	keySep:  ':',
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true, Interp: interpBackslash},
		{Quote: '\'', Escape: '\\', Repeat: true, Interp: interpBackslash},
	},
	keywords: "for if import in let match package",
	types:    "bool bytes float float32 float64 int int8 int16 int32 int64 int128 number rune string uint uint8 uint16 uint32 uint64 uint128",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var regoLang = &Language{
	name:    "rego",
	exts:    []string{".rego"},
	lineCmt: []string{"#"},
	keySep:  ':',
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '`', MultiLine: true},
	},
	keywords: "as contains default else every if import in not package some with",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var jsonnetLang = &Language{
	name:    "jsonnet",
	exts:    []string{".jsonnet", ".libsonnet"},
	lineCmt: []string{"//", "#"},
	block:   [2]string{"/*", "*/"},
	raw:     []rawKind{rawCSharpVerbatim, rawSingleVerbatim},
	keySep:  ':',
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "assert else error for function if import importbin importstr in local self super tailstrict then",
	consts:   "null std",
	bools:    "true false",
	hints:    true,
}

var kdlLang = &Language{
	name:    "kdl",
	exts:    []string{".kdl"},
	lineCmt: []string{"//"},
	block:   [2]string{"/*", "*/"},
	nest:    true,
	raw:     []rawKind{rawRust},
	hyphen:  true,
	keySep:  '=',
	strings: []stringRule{{Quote: '"', Escape: '\\', Repeat: true}},
	consts:  "null",
	bools:   "true false",
}

var thriftLang = &Language{
	name:     "thrift",
	exts:     []string{".thrift"},
	lineCmt:  []string{"//", "#"},
	block:    [2]string{"/*", "*/"},
	docBlock: true,
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "async const cpp_include enum exception extends include namespace oneway optional required senum service struct throws typedef union",
	types:    "binary bool byte double i8 i16 i32 i64 list map set slist string uuid void",
	bools:    "true false",
	hints:    true,
}
