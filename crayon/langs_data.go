package crayon

var dockerfileLang = &Language{
	name:     "dockerfile",
	extFiles: ".dockerfile|Dockerfile Containerfile",
	words: "from run cmd label expose env add copy entrypoint volume user workdir arg onbuild " +
		"stopsignal healthcheck shell as",
	lineCmt:  cmtHash,
	strRule:  strSet12,
	literals: litDocker | litShell,
	heredoc:  hdShell,
	flags:    lfVars | lfHashSpace | lfNoCase,
}

var cmakeLang = &Language{
	name:     "cmake",
	extFiles: ".cmake|CMakeLists.txt",
	words: "cmake_minimum_required project add_executable add_library add_subdirectory " +
		"add_custom_command add_custom_target target_link_libraries " +
		"target_include_directories target_compile_definitions target_compile_options " +
		"target_sources find_package set unset option if elseif else endif foreach " +
		"endforeach while endwhile function endfunction macro endmacro include install " +
		"message return list string file math configure_file enable_testing add_test|||on " +
		"off true false yes no",
	lineCmt: cmtHash,
	block:   blkCMake,
	strRule: strSet28,
	flags:   lfVars | lfHints | lfNoCase,
}

var makefileLang = &Language{
	name:     "makefile",
	extFiles: ".mk .mak|Makefile GNUmakefile",
	words: "include sinclude undefine ifeq ifneq ifdef ifndef else endif define endef export " +
		"unexport override vpath",
	lineCmt:  cmtHash,
	strRule:  strSet29,
	literals: litMake,
	keySep:   ':',
	flags:    lfVars | lfHyphen | lfHints,
}

var sqlLang = &Language{
	name:     "sql",
	extFiles: ".sql .psql",
	words: "abort add all alter always analyze and any as asc authorization begin between by " +
		"cache cascade case cast character check cluster coalesce collate column comment " +
		"commit concurrently conflict constraint copy cost create cross current_date " +
		"current_time current_timestamp cycle database deallocate declare default deferrable " +
		"deferred delete desc distinct do domain drop else elsif end escape exception " +
		"execute exists explain extension fetch first for foreign format freeze from full " +
		"function generated grant group having header if ifnull ilike immutable in increment " +
		"index inherits initially inner insert intersect into is join key language last left " +
		"like limit listen loop materialized maxvalue minvalue next not nothing notice " +
		"notify nulls offset on only or order outer over owned owner parallel partition " +
		"percent perform prepare primary privileges procedure raise recursive references " +
		"refresh reindex release rename replace restrict returning returns revoke right role " +
		"rollback rows safe savepoint schema select sequence set show similar stable start " +
		"stored table tablespace temp temporary then ties trigger truncate type union unique " +
		"unlisten unlogged unsafe update user using vacuum values varying view virtual " +
		"volatile when where while window with without zone|bigint bigserial blob bool " +
		"boolean bytea char date decimal double int integer json jsonb numeric real serial " +
		"smallint text time timestamp timestamptz uuid varchar|null|true false",
	lineCmt: cmtDash,
	block:   blkC,
	strRule: strSet30,
	rawMask: 1 << rawSQLDollar,
	flags:   lfNoCase,
}

var jsonLang = &Language{
	name:     "json",
	extFiles: ".json .jsonc .jsonl .ndjson .webmanifest|.eslintrc .prettierrc .babelrc .swcrc",
	words:    "||null|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet7,
	fastScan: fsJSON,
	keySep:   ':',
}

var yamlLang = &Language{
	name:     "yaml",
	extFiles: ".yml .yaml",
	words:    "||null yes no on off|true false True False TRUE FALSE",
	lineCmt:  cmtHash,
	strRule:  strSet23,
	fastScan: fsYAML,
	literals: litYAML,
	keySep:   ':',
	flags:    lfHyphen | lfHashSpace | lfBlockScalar,
}

var tomlLang = &Language{
	name:     "toml",
	extFiles: ".toml|Cargo.lock",
	words:    "|||true false",
	lineCmt:  cmtHash,
	strRule:  strSet31,
	fastScan: fsTOML,
	literals: litTOML,
	keySep:   '=',
	flags:    lfHyphen,
}

var hclLang = &Language{
	name:     "hcl",
	extFiles: ".tf .tfvars .hcl .nomad .tofu",
	words: "count data depends_on dynamic for_each import lifecycle locals module output " +
		"provider resource terraform variable||null|true false",
	lineCmt:  cmtHashSlash,
	block:    blkC,
	strRule:  strSet28,
	literals: litHCL,
	keySep:   '=',
	heredoc:  hdHCL,
	flags:    lfHyphen | lfHints,
}

var protoLang = &Language{
	name:     "proto",
	extFiles: ".proto",
	words: "edition enum extend extensions import map message oneof option package public " +
		"repeated required reserved rpc returns service stream syntax weak optional|bool " +
		"bytes double fixed32 fixed64 float int32 int64 sfixed32 sfixed64 sint32 sint64 " +
		"string uint32 uint64||true false",
	lineCmt: cmtSlash,
	block:   blkC,
	strRule: strSet7,
	keySep:  '=',
	flags:   lfHints,
}

var nixLang = &Language{
	name:     "nix",
	extFiles: ".nix",
	words: "assert else if in inherit let or rec then with import builtins derivation||null|" +
		"true false",
	lineCmt: cmtHash,
	block:   blkC,
	strRule: strSet32,
	flags:   lfHints,
}

var graphqlLang = &Language{
	name:     "graphql",
	extFiles: ".graphql .gql",
	words: "directive enum extend fragment implements input interface mutation on query scalar " +
		"schema subscription type union|Boolean Float ID Int String|null|true false",
	lineCmt:  cmtHash,
	strRule:  strSet18,
	atPrefix: atDecorator,
	flags:    lfHints,
}

// markdownLang handles Markdown via litMarkdown inline rules (scanMarkdownCode,
// scanMarkdownEmph), headings, and fenced embed blocks (plus line-start triple
// backticks when scanning via line without an enclosing Scanner embed).
var markdownLang = &Language{
	name:     "markdown",
	extFiles: ".md .markdown .mdown .mdx",
	strRule:  strSet33,
	embed:    embFence,
	fastScan: fsMarkdown,
	literals: litMarkdown,
	heading:  '#',
}

var iniLang = &Language{
	name:     "ini",
	extFiles: ".ini .cfg .conf",
	words:    "|||true false yes no on off",
	lineCmt:  cmtSemiHash,
	strRule:  strSet34,
	keySep:   '=',
	flags:    lfHyphen | lfHashSpace,
}

// latexLang is LaTeX: \command keywords, escaped control symbols and % comments.
var latexLang = &Language{
	name:     "latex",
	extFiles: ".tex .sty .cls",
	lineCmt:  cmtPercent,
	flags:    lfBackslashCmd,
}

var nginxLang = &Language{
	name:     "nginx",
	extFiles: "|nginx.conf",
	words: "server listen root location proxy_pass upstream index try_files worker_processes " +
		"worker_connections worker_rlimit_nofile worker_shutdown_timeout pid user daemon " +
		"master_process multi_accept use accept_mutex events http stream include error_page " +
		"rewrite return set if add_header add_trailer access_log error_log keepalive_timeout " +
		"keepalive_requests sendfile sendfile_max_chunk tcp_nopush tcp_nodelay " +
		"client_max_body_size client_body_timeout client_header_timeout client_body_temp_path " +
		"client_header_buffer_size large_client_header_buffers default_type types charset " +
		"gzip gzip_types gzip_min_length gzip_comp_level server_name resolver map limit_req " +
		"limit_req_zone limit_conn limit_conn_zone zone ssl_certificate ssl_certificate_key " +
		"ssl_protocols ssl_ciphers ssl_prefer_server_ciphers ssl_session_cache " +
		"ssl_session_timeout ssl_dhparam proxy_set_header proxy_http_version proxy_read_timeout " +
		"proxy_connect_timeout proxy_buffering proxy_buffers proxy_cache autoindex expires " +
		"alias auth_basic auth_basic_user_file fastcgi_pass fastcgi_param fastcgi_index " +
		"real_ip_header set_real_ip_from allow deny",
	lineCmt: cmtHash,
	strRule: strSet3,
	flags:   lfVars,
}

var diffLang = &Language{
	name:     "diff",
	extFiles: ".diff .patch",
	literals: litDiff,
}

var rstLang = &Language{
	name:     "rst",
	extFiles: ".rst",
	lineCmt:  cmtDotDot,
	strRule:  strSet33,
	literals: litMarkdown,
	flags:    lfAtoms | lfCommentFirst,
}

var asciidocLang = &Language{
	name:     "asciidoc",
	extFiles: ".adoc .asciidoc",
	lineCmt:  cmtSlash,
	strRule:  strSet33,
	literals: litMarkdown | litAsciiDoc,
	heading:  '=',
	flags:    lfCommentFirst,
}

var typstLang = &Language{
	name:     "typst",
	extFiles: ".typ",
	words: "and as break context continue else for if import in include let not or return set " +
		"show while||auto none|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet35,
	literals: litMarkdown,
	heading:  '=',
	flags:    lfHints | lfNest,
}

var mermaidLang = &Language{
	name:     "mermaid",
	extFiles: ".mmd .mermaid",
	words: "C4Context activate alt and autonumber axisFormat block-beta break call class " +
		"classDef classDiagram click critical dateFormat deactivate direction else end " +
		"erDiagram flowchart gantt gitGraph graph journey left linkStyle loop mindmap Note " +
		"of opt option over par participant pie quadrantChart rect requirementDiagram right " +
		"sankey-beta section sequenceDiagram state stateDiagram stateDiagram-v2 style " +
		"subgraph timeline title xychart-beta||BT LR RL TB TD|true false",
	lineCmt: cmtDblPercent,
	strRule: strSet7,
	flags:   lfHyphen,
}

var prismaLang = &Language{
	name:     "prisma",
	extFiles: ".prisma",
	words: "datasource enum generator model type view|BigInt Boolean Bytes DateTime Decimal " +
		"Float Int Json String Unsupported|null|true false",
	lineCmt:  cmtSlash,
	docCmt:   docTripleSlash,
	strRule:  strSet7,
	keySep:   '=',
	atPrefix: atDecorator,
	flags:    lfHints,
}

var cueLang = &Language{
	name:     "cue",
	extFiles: ".cue",
	words: "for if import in let match package|bool bytes float float32 float64 int int8 int16 " +
		"int32 int64 int128 number rune string uint uint8 uint16 uint32 uint64 uint128|null|" +
		"true false",
	lineCmt: cmtSlash,
	strRule: strSet36,
	rawMask: 1 << rawSwift,
	keySep:  ':',
	flags:   lfHints,
}

var regoLang = &Language{
	name:     "rego",
	extFiles: ".rego",
	words:    "as contains default else every if import in not package some with||null|true false",
	lineCmt:  cmtHash,
	strRule:  strSet37,
	keySep:   ':',
	flags:    lfHints,
}

var jsonnetLang = &Language{
	name:     "jsonnet",
	extFiles: ".jsonnet .libsonnet",
	words: "assert else error for function if import importbin importstr in local self super " +
		"tailstrict then||null std|true false",
	lineCmt: cmtSlashHash,
	block:   blkC,
	strRule: strSet3,
	rawMask: 1<<rawCSharpVerbatim | 1<<rawSingleVerbatim,
	keySep:  ':',
	flags:   lfHints,
}

var kdlLang = &Language{
	name:     "kdl",
	extFiles: ".kdl",
	words:    "||null|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet18,
	rawMask:  1 << rawRust,
	keySep:   '=',
	flags:    lfHyphen | lfNest,
}

var thriftLang = &Language{
	name:     "thrift",
	extFiles: ".thrift",
	words: "async const cpp_include enum exception extends include namespace oneway optional " +
		"required senum service struct throws typedef union|binary bool byte double i8 i16 " +
		"i32 i64 list map set slist string uuid void||true false",
	lineCmt:  cmtSlashHash,
	block:    blkC,
	strRule:  strSet3,
	flags:    lfDocBlock | lfHints,
	fastScan: fsCode,
}
