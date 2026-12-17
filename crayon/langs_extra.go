package crayon

// Splits & disambiguations (8).

var matlabLang = &Language{
	name:     "matlab",
	extFiles: ".mlx",
	words: "break case catch classdef continue else elseif end enumeration events for function " +
		"global if methods otherwise parfor persistent properties return spmd switch try while|" +
		"cell char double int8 int16 int32 int64 logical single string struct table uint8 " +
		"uint16 uint32 uint64|Inf NaN eps pi|true false",
	lineCmt: cmtPercent,
	strRule: strSet6,
	flags:   lfHints,
}

var puppetLang = &Language{
	name: "puppet",
	words: "and attr case class contain default define else elsif function if import in include " +
		"inherit node or plan private require site type unless|Any Array Boolean Callable " +
		"CatalogEntry Class Collection Data Default Enum Float Hash Integer Iterable Iterator " +
		"NotUndef Numeric Optional Pattern Regexp Resource Scalar Sensitive String Struct Tuple " +
		"Type Undef Variant|undef|true false",
	lineCmt: cmtHash,
	block:   blkC,
	strRule: strSet19,
	flags:   lfVars | lfHints,
}

var fishLang = &Language{
	name:     "fish",
	extFiles: ".fish",
	words: "and begin break case continue else end for function if in not or return set switch " +
		"while|||true false|abbr alias argparse bg bind block builtin cd command commandline " +
		"complete contains count dirh dirs disown echo emit eval exec exit fg fish_config " +
		"functions history jobs math nextd popd prevd printf pushd pwd random read realpath " +
		"set_color source status string test time trap type ulimit umask wait",
	lineCmt:  cmtHash,
	strRule:  strSet12,
	fastScan: fsShell,
	literals: litShell,
	flags:    lfVars | lfHashSpace,
}

var justLang = &Language{
	name:     "just",
	extFiles: ".just|Justfile .justfile",
	words:    "alias else export if import mod set unexport|||true false",
	lineCmt:  cmtHash,
	strRule:  strSet31,
	literals: litMake,
	keySep:   '=',
	flags:    lfHyphen | lfHashSpace,
}

var propertiesLang = &Language{
	name:     "properties",
	extFiles: ".properties",
	base:     iniLang,
	lineCmt:  cmtHash,
	strRule:  strSet34,
	keySep:   '=',
	flags:    lfHyphen,
}

var json5Lang = &Language{
	name:     "json5",
	extFiles: ".json5",
	base:     jsonLang,
	words:    "||Infinity NaN|",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	keySep:   ':',
}

var scssLang = &Language{
	name:     "scss",
	extFiles: ".scss",
	base:     cssLang,
	words: "and at-root content debug each else error extend for forward from function if in " +
		"include not or return through use warn while||null|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	literals: litCSS,
	keySep:   ':',
	flags:    lfDocBlock | lfVars | lfHyphen,
}

var lessLang = &Language{
	name:     "less",
	extFiles: ".less",
	base:     cssLang,
	words:    "and extend import-once not plugin when||null|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	literals: litCSS,
	keySep:   ':',
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHyphen,
}

// Config / DevOps / Data / Query (27).

var starlarkLang = &Language{
	name:     "starlark",
	extFiles: ".star .bzl .bazel|BUILD BUILD.bazel WORKSPACE WORKSPACE.bazel",
	base:     pythonLang,
	words:    "load",
	lineCmt:  cmtHash,
	strRule:  strSet8,
	fastScan: fsCode,
	rawMask:  1 << rawPython,
	flags:    lfHints,
}

var gomodLang = &Language{
	name:     "gomod",
	extFiles: "|go.mod go.work",
	words:    "module go toolchain require exclude replace retract use",
	lineCmt:  cmtSlash,
	strRule:  strSet37,
}

var gitcommitLang = &Language{
	name:     "gitcommit",
	extFiles: "|COMMIT_EDITMSG MERGE_MSG SQUASH_MSG",
	lineCmt:  cmtHash,
}

var gitconfigLang = &Language{
	name:     "gitconfig",
	extFiles: "|.gitconfig .gitmodules",
	base:     iniLang,
	lineCmt:  cmtSemiHash,
	strRule:  strSet34,
	fastScan: fsTOML,
	literals: litTOML,
	keySep:   '=',
	flags:    lfHyphen,
}

var gitignoreLang = &Language{
	name:     "gitignore",
	extFiles: "|.gitignore .gitattributes .dockerignore",
	lineCmt:  cmtHash,
	flags:    lfHashSpace,
}

var sshconfigLang = &Language{
	name:     "sshconfig",
	extFiles: "|ssh_config sshd_config",
	words: "addkeystoagent allowgroups allowusers authorizedkeysfile compression controlmaster " +
		"controlpath controlpersist denygroups denyusers dynamicforward forwardagent host " +
		"hostname identitiesonly identityfile include listenaddress localforward " +
		"logingracetime match maxauthtries passwordauthentication permitrootlogin port " +
		"proxycommand proxyjump pubkeyauthentication remoteforward serveralivecountmax " +
		"serveraliveinterval stricthostkeychecking subsystem user userknownhostsfile " +
		"x11forwarding||ask auto none|yes no",
	lineCmt: cmtHash,
	strRule: strSet7,
	flags:   lfNoCase,
}

var editorconfigLang = &Language{
	name:     "editorconfig",
	extFiles: "|.editorconfig",
	base:     iniLang,
	words:    "||unset|",
	lineCmt:  cmtSemiHash,
	strRule:  strSet34,
	fastScan: fsTOML,
	literals: litTOML,
	keySep:   '=',
	flags:    lfHyphen,
}

var requirementsLang = &Language{
	name:     "requirements",
	extFiles: "|requirements.txt constraints.txt",
	lineCmt:  cmtHash,
	flags:    lfHyphen,
}

var csvLang = &Language{
	name:     "csv",
	extFiles: ".csv .tsv",
	strRule:  strSet9,
}

var httpLang = &Language{
	name:     "http",
	extFiles: ".http .rest",
	words:    "GET POST PUT PATCH DELETE HEAD OPTIONS TRACE CONNECT",
	lineCmt:  cmtHash,
	strRule:  strSet7,
	keySep:   ':',
	flags:    lfHyphen,
}

var hurlLang = &Language{
	name:     "hurl",
	extFiles: ".hurl",
	words: "GET POST PUT PATCH DELETE HEAD OPTIONS TRACE CONNECT HTTP as base64 body bytes " +
		"certificate contains cookie count duration endsWith equals exists file header hex " +
		"includes isBoolean isCollection isDate isEmpty isFloat isInteger isIpv4 isIpv6 " +
		"isIsoDate isList isNumber isObject isString jsonpath matches md5 not nth regex " +
		"sha256 startsWith status url xpath||null|true false",
	lineCmt: cmtHash,
	strRule: strSet7,
	keySep:  ':',
	flags:   lfHyphen,
}

var jqLang = &Language{
	name:     "jq",
	extFiles: ".jq",
	words: "and as break catch def elif else end foreach if import include label module not or " +
		"reduce then try||empty infinite nan null|true false|add all any ascii_downcase " +
		"ascii_upcase booleans bsearch builtins ceil combinations contains del delpaths " +
		"endswith env error explode floor flatten from_entries fromjson getpath group_by gsub " +
		"halt halt_error has implode in index indices inputs isempty join keys keys_unsorted " +
		"last length limit ltrimstr map map_values match max max_by min min_by modulemeta " +
		"normals nth numbers objects paths range recurse recurse_down reverse rindex rtrimstr " +
		"scalars scan select setpath sort sort_by split startswith strings sub test to_entries " +
		"tojson tonumber tostring transpose type unique unique_by until utf8bytelength values " +
		"walk while",
	lineCmt: cmtHash,
	strRule: strSet14,
	flags:   lfHints,
}

var promqlLang = &Language{
	name:     "promql",
	extFiles: ".promql",
	words: "and avg bool bottomk by count count_values group group_left group_right ignoring " +
		"limitk max min offset on or quantile stddev stdvar sum topk unless without||Inf NaN||" +
		"abs absent absent_over_time avg_over_time ceil changes clamp clamp_max clamp_min " +
		"count_over_time delta deriv exp floor histogram_count histogram_fraction " +
		"histogram_quantile histogram_sum idelta increase irate label_join label_replace ln " +
		"log2 log10 max_over_time min_over_time predict_linear quantile_over_time rate resets " +
		"round scalar sort sort_desc sqrt stddev_over_time stdvar_over_time sum_over_time time " +
		"timestamp vector",
	lineCmt: cmtHash,
	strRule: strSet1,
	flags:   lfHints,
}

var sparqlLang = &Language{
	name:     "sparql",
	extFiles: ".rq .sparql",
	words: "add all as asc ask base bind by clear construct copy create data default delete " +
		"desc describe distinct drop exists filter from graph group having in insert into " +
		"limit load minus move named not offset optional order prefix reduced select service " +
		"silent to undef union using values where with|||true false",
	lineCmt: cmtHash,
	strRule: strSet8,
	flags:   lfNoCase | lfHints,
}

var turtleLang = &Language{
	name:     "turtle",
	extFiles: ".ttl",
	words:    "a base prefix|||true false",
	lineCmt:  cmtHash,
	strRule:  strSet8,
	atPrefix: atDecorator,
	flags:    lfNoCase | lfHints,
}

var bicepLang = &Language{
	name:     "bicep",
	extFiles: ".bicep .bicepparam",
	words: "as assert existing extends for func if import in metadata module output param " +
		"provider resource targetScope test type using var with|any array bool int object " +
		"string|null|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet15,
	keySep:   ':',
	atPrefix: atDecorator,
	flags:    lfHints,
}

var caddyLang = &Language{
	name:     "caddy",
	extFiles: ".caddy|Caddyfile",
	words: "abort basic_auth bind encode file_server forward_auth handle handle_errors " +
		"handle_path header import log map matcher method php_fastcgi push redir request_body " +
		"request_header respond reverse_proxy rewrite root route templates tls try_files uri " +
		"vars",
	lineCmt: cmtHash,
	strRule: strSet37,
	flags:   lfHyphen,
}

var mesonLang = &Language{
	name:     "meson",
	extFiles: "|meson.build meson_options.txt",
	words: "and break continue elif else endforeach endif foreach if in not or|||true false|" +
		"benchmark both_libraries configure_file custom_target declare_dependency dependency " +
		"error executable files find_program get_option include_directories install_data " +
		"install_headers install_man join_paths library message option project shared_library " +
		"static_library subdir summary test warning",
	lineCmt:  cmtHash,
	strRule:  strSet8,
	fastScan: fsCode,
	flags:    lfHints,
}

var ninjaLang = &Language{
	name:     "ninja",
	extFiles: ".ninja|build.ninja",
	words:    "build default dyndep include phony pool rule subninja",
	lineCmt:  cmtHash,
	strRule:  strSet3,
	keySep:   '=',
	flags:    lfVars,
}

var earthfileLang = &Language{
	name:     "earthfile",
	extFiles: "|Earthfile",
	words: "arg as build cache cmd copy do else end entrypoint env expose for from function git " +
		"healthcheck host if import in label let locally pipeline project run save set shell " +
		"user version volume wait with workdir",
	lineCmt:  cmtHash,
	strRule:  strSet12,
	literals: litDocker,
	flags:    lfVars | lfNoCase,
}

var gnLang = &Language{
	name:     "gn",
	extFiles: ".gn .gni",
	words: "action action_foreach assert copy declare_args defined else executable foreach " +
		"forward_variables_from group if import loadable_module not_needed pool print " +
		"public_deps rust_library rust_proc_macro set_default_toolchain set_defaults " +
		"shared_library source_set static_library target template tool toolchain|||true false",
	lineCmt: cmtHash,
	strRule: strSet19,
	flags:   lfVars | lfHints,
}

var capnpLang = &Language{
	name:     "capnp",
	extFiles: ".capnp",
	words: "annotation const enum extends group import in interface struct union using|AnyList " +
		"AnyPointer AnyStruct Bool Data Float32 Float64 Int8 Int16 Int32 Int64 List Text UInt8 " +
		"UInt16 UInt32 UInt64 Void||true false",
	lineCmt:  cmtHash,
	strRule:  strSet7,
	fastScan: fsCode,
	flags:    lfHints,
}

var textprotoLang = &Language{
	name:     "textproto",
	extFiles: ".textproto .txtpb .pbtxt",
	words:    "||inf nan|true false",
	lineCmt:  cmtHash,
	strRule:  strSet3,
	keySep:   ':',
}

var ronLang = &Language{
	name:     "ron",
	extFiles: ".ron",
	words:    "||NaN None Some inf|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	rawMask:  1 << rawRust,
	keySep:   ':',
	flags:    lfHints,
}

var pklLang = &Language{
	name:     "pkl",
	extFiles: ".pkl",
	words: "abstract amends as class const else extends external fixed for function hidden if " +
		"import in is let local module new nothing out outer read throw trace " +
		"typealias when|Any Boolean Duration Float Int List Listing Map Mapping Number Pair " +
		"Regex Set String UInt UInt8 UInt16 UInt32|Infinity NaN null|true false||this super",
	lineCmt:  cmtSlash,
	docCmt:   docTripleSlash,
	block:    blkC,
	strRule:  strSet14,
	fastScan: fsCode,
	atPrefix: atDecorator,
	flags:    lfHints,
}

var dhallLang = &Language{
	name:     "dhall",
	extFiles: ".dhall",
	words: "as assert else forall if in let merge missing sha256 then toMap using with|Bool " +
		"Double Integer Kind List Natural Optional Sort Text Type|Infinity NaN None Some|" +
		"True False",
	lineCmt: cmtDash,
	block:   blkHaskell,
	strRule: strSet32,
	flags:   lfNest | lfHints,
}

var nickelLang = &Language{
	name:     "nickel",
	extFiles: ".ncl",
	words: "default doc else force fun if import in let match merge not_exported optional " +
		"priority rec then|Array Bool Dyn Number Record String|null|true false",
	lineCmt: cmtHash,
	strRule: strSet7,
	keySep:  '=',
	flags:   lfHints,
}

// Programming Languages (15).

var adaLang = &Language{
	name:     "ada",
	extFiles: ".ada .adb .ads",
	words: "abort abs abstract accept access aliased all and array at begin body case constant " +
		"declare delay delta digits do else elsif end entry exception exit for function " +
		"generic goto if in interface is limited loop mod new not of or others out overriding " +
		"package pragma private procedure protected raise range record rem renames requeue " +
		"return reverse select separate some subtype synchronized tagged task terminate then " +
		"type until use when while with xor|boolean character duration float integer " +
		"long_float long_integer natural positive short_integer string wide_character " +
		"wide_string|null|true false",
	lineCmt:  cmtDash,
	strRule:  strSet9,
	literals: litChar,
	flags:    lfNoCase | lfHints,
}

var cobolLang = &Language{
	name:     "cobol",
	extFiles: ".cob .cbl .cpy",
	words: "accept add after all and are assign at before by call close comp compute " +
		"configuration continue copy data delete delimited display divide division else end " +
		"end-add end-call end-compute end-divide end-evaluate end-if end-multiply end-perform " +
		"end-read end-string end-subtract end-write environment equal evaluate every exit fd " +
		"file file-control filler for from giving go greater identification if in indexed " +
		"initialize input inspect into invalid is key length less linkage local-storage merge " +
		"move multiply next no not numeric occurs of off on open optional or organization " +
		"output perform pic picture pointer procedure program program-id read record redefines " +
		"reference relative release return returning rewrite right rounded run search section " +
		"select sentence sequential set size sort start status stop string subtract sum table " +
		"than then through thru times to until up upon usage use using value values varying " +
		"when with working-storage write||high-values low-values null space spaces zero zeros|" +
		"true false",
	strRule: strSet6,
	flags:   lfNoCase | lfHyphen,
}

var forthLang = &Language{
	name:     "forth",
	extFiles: ".fth .4th .forth",
	words: "abs again allot and begin case cell cells compile-only constant cr create defer " +
		"depth do does drop dup else emit endcase endof exit here if immediate include invert " +
		"is leave loop lshift max min mod negate nip of or over pick postpone rdrop recurse " +
		"repeat require roll rot rshift space spaces swap then to tuck type unloop until " +
		"value variable while xor|||true false",
	lineCmt: cmtBackslash,
	block:   blkForth,
	strRule: strSet7,
	flags:   lfNoCase | lfHyphen,
}

var prologLang = &Language{
	name:     "prolog",
	extFiles: ".pro .prolog",
	words: "assert asserta assertz bagof call catch cut discontiguous div dynamic " +
		"ensure_loaded fail findall forall format halt include initialization is " +
		"meta_predicate mod module multifile nl not once op public read rem repeat retract " +
		"retractall setof throw use_module write writeln xor|||true false",
	lineCmt: cmtPercent,
	block:   blkC,
	strRule: strSet3,
	flags:   lfHints,
}

var schemeLang = &Language{
	name:     "scheme",
	extFiles: ".scm .ss .sld",
	words: "and begin case case-lambda cond cond-expand define define-library " +
		"define-record-type define-syntax define-values delay delay-force do else export guard " +
		"if import include include-ci lambda let let* let-syntax let-values letrec letrec* " +
		"letrec-syntax or parameterize quasiquote quote set! syntax-case syntax-rules unless " +
		"unquote unquote-splicing when|boolean? bytevector? char? complex? eof-object? " +
		"integer? list? null? number? pair? port? procedure? rational? real? string? symbol? " +
		"vector?",
	lineCmt:  cmtSemi,
	block:    blkLisp,
	strRule:  strSet7,
	literals: litWordSuffix,
	flags:    lfNest | lfHyphen,
}

var racketLang = &Language{
	name:     "racket",
	extFiles: ".rkt .rktl",
	base:     schemeLang,
	words: "all-defined-out all-from-out class contract-out error except-in for for* hash " +
		"local match match-let module new only-in prefix-in provide raise rename-in require " +
		"send struct super-new values void with-handlers|exact? hash? inexact? struct? void?",
	lineCmt:  cmtSemi,
	block:    blkLisp,
	strRule:  strSet7,
	literals: litWordSuffix,
	flags:    lfNest | lfHyphen,
}

var fennelLang = &Language{
	name:     "fennel",
	extFiles: ".fnl",
	words: "accumulate and band bnot bor bxor case case-try collect comment do doto each " +
		"eval-compiler fn for global hashfn icollect if import-macros include lambda length " +
		"let local lshift lua macro macrodebug macros match match-try not or partial " +
		"pick-values quote rshift set set-forcibly! tset unquote values var when while " +
		"with-open||nil|true false",
	lineCmt:  cmtSemi,
	strRule:  strSet7,
	literals: litWordSuffix,
	flags:    lfHyphen,
}

var janetLang = &Language{
	name:     "janet",
	extFiles: ".janet",
	words: "and break case catch cond corofn def defglobal defmacro defn defer do each eachk " +
		"eachp eachy error fiber fn for forever generate if if-let if-not if-with import label " +
		"let loop match or prompt quasiquote quote repeat seq set short-fn splice try unless " +
		"unquote upscope use var varfn when when-let when-with while with with-dyns with-syms " +
		"with-vars yield||nil|true false",
	lineCmt: cmtHash,
	strRule: strSet7,
	flags:   lfHyphen,
}

var hareLang = &Language{
	name:     "hare",
	extFiles: ".ha",
	words: "abort align alloc append as assert break case const continue def defer delete " +
		"else enum export fn for free if insert is len let match nullable offset return static " +
		"struct switch type union use vaarg vaend vastart yield|bool f32 f64 i8 i16 i32 i64 " +
		"int never opaque rune size str u8 u16 u32 u64 uint uintptr valist void|null|" +
		"true false",
	lineCmt:  cmtSlash,
	strRule:  strSet1,
	fastScan: fsCode,
	flags:    lfHints | lfNumSuffix,
}

var cairoLang = &Language{
	name:     "cairo",
	extFiles: ".cairo",
	words: "as break const continue else enum extern fn if impl in let loop match mod move mut " +
		"nopanic of pub ref return static struct super trait type use where while|Array " +
		"Box ByteArray Nullable Option Result Self Span bool felt252 i8 i16 i32 i64 i128 u8 " +
		"u16 u32 u64 u128 u256 usize|Err None Ok Some|true false||self",
	lineCmt:  cmtSlash,
	docCmt:   docRust,
	strRule:  strSet3,
	fastScan: fsCode,
	literals: litRust,
	flags:    lfHints | lfNumSuffix,
}

var moveLang = &Language{
	name:     "move",
	extFiles: ".move",
	words: "abort acquires as break const continue copy drop else enum entry friend fun has " +
		"if inline key let loop macro match module move mut native package phantom public " +
		"return script spec store struct type use while|address bool signer u8 u16 u32 u64 " +
		"u128 u256 vector||true false",
	lineCmt:  cmtSlash,
	docCmt:   docTripleSlash,
	block:    blkC,
	strRule:  strSet7,
	fastScan: fsCode,
	flags:    lfHints | lfNumSuffix,
}

var hackLang = &Language{
	name:     "hack",
	extFiles: ".hack .hhi",
	words: "abstract as async await break case catch class clone concurrent const continue " +
		"ctx default do echo else elseif enum file final finally fn for foreach function if " +
		"implements inout instanceof interface is list match module namespace new newtype " +
		"parent private protected public readonly require return self shape static super " +
		"switch this throw trait try tuple type unset use using var where while yield|" +
		"arraykey bool dict dynamic float int keyset mixed nonnull noreturn nothing num object " +
		"string vec void|null|true false",
	lineCmt: cmtSlashHash,
	block:   blkC,
	strRule: strSet27,
	flags:   lfDocBlock | lfVars | lfHints,
}

var haxeLang = &Language{
	name:     "haxe",
	extFiles: ".hx .hxml",
	words: "abstract break case cast catch class continue default do dynamic else enum " +
		"extends extern final for function if implements import in inline interface macro new " +
		"operator overload override package private public return static switch " +
		"throw trace try typedef untyped using var while|Any Array Bool Dynamic Enum Float Int " +
		"Iterable Iterator Map Null Single String UInt Void|null|true false||this super",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	fastScan: fsCode,
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints | lfNumSuffix,
}

var rescriptLang = &Language{
	name:     "rescript",
	extFiles: ".res .resi",
	words: "and as assert async await catch constraint do downto else exception external for " +
		"if in include lazy let module mutable of open private rec switch then to try type " +
		"unpack when while with|array bigint bool char exn float int list option promise ref " +
		"result string unit|Error None Ok Some|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet26,
	atPrefix: atDecorator,
	flags:    lfJSX | lfHints,
}

var valaLang = &Language{
	name:     "vala",
	extFiles: ".vala .vapi",
	words: "abstract as async base break case catch class const construct continue default " +
		"delegate delete do dynamic else ensures enum errordomain extern finally for foreach " +
		"get global if in inline interface internal is lock namespace new out override owned " +
		"params private protected public ref requires return sealed set signal sizeof static " +
		"struct switch throw throws try typeof unowned using value var virtual void " +
		"volatile weak while yield|bool char double float int int8 int16 int32 int64 long " +
		"short size_t ssize_t string uchar uint uint8 uint16 uint32 uint64 ulong unichar " +
		"ushort|null|true false||this",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet4,
	fastScan: fsCode,
	flags:    lfDocBlock | lfHints | lfNumSuffix,
}
