package crayon

var pythonLang = &Language{
	name:     "python",
	extFiles: ".py .pyi .pyw|SConstruct SConscript",
	words: "and as assert async await break class continue def del elif else except finally for " +
		"from global if import in is lambda nonlocal not or pass raise return try while with " +
		"yield match case|int float complex str bytes bool list dict set tuple frozenset " +
		"range object type self cls|None NotImplemented Ellipsis|True False",
	lineCmt:  cmtHash,
	strRule:  strSet8,
	fastScan: fsCode,
	rawMask:  1 << rawPython,
	literals: litPrintf,
	atPrefix: atDecorator,
	flags:    lfHints | lfNumSuffix,
}

var javaContextual = []ctxRule{
	{word: "var", class: Keyword, pos: ctxDeclStart | ctxAfterOpen, follow: ctxFollowIdent},
	{word: "record", class: Keyword, pos: ctxDeclStart, follow: ctxFollowIdent},
	{word: "sealed", class: Keyword, pos: ctxDeclStart | ctxAfterIdent, follow: ctxFollowIdent},
	{word: "permits", class: Keyword, pos: ctxAfterIdent | ctxAfterClose, follow: ctxFollowIdent},
	{word: "yield", class: Keyword, pos: ctxDeclStart | ctxAfterArrow, follow: ctxFollowIdent},
}

var javaLang = &Language{
	name:     "java",
	extFiles: ".java",
	words: "abstract assert break case catch class const continue default do else enum extends " +
		"final finally for goto if implements import instanceof interface native new package " +
		"private protected public return static strictfp switch synchronized " +
		"throw throws transient try void volatile while|boolean byte char double float int " +
		"long short string String Integer Long Double Float Boolean Character Byte Short " +
		"Number Math Object Class Record StringBuilder StringBuffer Thread Runnable Iterable " +
		"Comparable ArrayList LinkedList HashMap HashSet LinkedHashSet LinkedHashMap TreeMap " +
		"ArrayDeque PriorityQueue Optional Stream Collectors Arrays Collections Objects " +
		"System Exception RuntimeException IOException Error Throwable Process Package Void|" +
		"null|true false||this super",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet4,
	fastScan: fsCode,
	ctxRule:  ctxJava,
	literals: litPrintf | litJava,
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints | lfNumSuffix,
}

var csharpLang = &Language{
	name:     "csharp",
	extFiles: ".cs .csx",
	words: "abstract add and as ascending async await base break by case catch checked class " +
		"const continue default delegate descending do else enum equals event explicit " +
		"extern file finally fixed for foreach from get global goto group if implicit in " +
		"init internal into is join let lock managed nameof namespace new not notnull on " +
		"operator or orderby out override params partial private protected public readonly " +
		"record ref remove required return scoped sealed select set sizeof stackalloc static " +
		"struct switch throw try typeof unchecked unmanaged unsafe using var virtual " +
		"void volatile when where while with|bool byte char decimal double dynamic float int " +
		"long nint nuint object sbyte short string uint ulong ushort Int32 Int64 Double " +
		"String Boolean Object List Dictionary HashSet Task|null|true false||this",
	lineCmt:  cmtSlash,
	docCmt:   docTripleSlash,
	block:    blkC,
	strRule:  strSet3,
	fastScan: fsCode,
	rawMask:  1<<rawCSharpVerbatim | 1<<rawCSharpRaw,
	flags:    lfDocBlock | lfHints | lfInterp | lfNumSuffix,
}

var rubyLang = &Language{
	name:     "ruby",
	extFiles: ".rb .rake .gemspec|Gemfile Rakefile Vagrantfile Podfile Fastfile Brewfile",
	words: "alias and begin break case class def defined do else elsif end ensure for if in " +
		"module next not or redo rescue retry return then undef unless until when " +
		"while yield include extend|String Integer Float Array Hash Symbol Proc Range Struct|nil|true false|" +
		"require require_relative attr_accessor attr_reader attr_writer|self super",
	lineCmt:  cmtHash,
	strRule:  strSet11,
	literals: litRuby | litPrintf,
	heredoc:  hdRuby,
	flags:    lfAtoms | lfHints | lfRegex | lfNumSuffix,
}

var shellLang = &Language{
	name:     "shell",
	extFiles: ".sh .bash .zsh .ksh|.env .env.example .env.local .envrc .bashrc .bash_profile .zshrc .zprofile .profile",
	words: "if then else elif fi for while until do done case esac in function select local " +
		"readonly declare coproc typeset alias time return break continue exit|||true false|" +
		"echo printf read readarray mapfile cd pwd pushd popd dirs let eval trap source set " +
		"unset export shift exec wait jobs bg fg kill ulimit umask getopts shopt disown " +
		"enable hash help type bind complete compgen builtin command unalias",
	lineCmt:  cmtHash,
	strRule:  strSet12,
	fastScan: fsShell,
	literals: litShell | litPrintf,
	heredoc:  hdShell,
	flags:    lfVars | lfHashSpace,
}

var luaLang = &Language{
	name:     "lua",
	extFiles: ".lua",
	words: "and break do else elseif end for function goto if in local not or repeat return " +
		"then until while||nil|true false",
	lineCmt: cmtDash,
	block:   blkLua,
	strRule: strSet3,
	rawMask: 1 << rawLua,
	flags:   lfHints,
}

var kotlinLang = &Language{
	name:     "kotlin",
	extFiles: ".kt .kts",
	words: "as break by catch class companion const constructor continue crossinline data " +
		"delegate do dynamic else enum expect external field file finally for fun get if " +
		"import in infix init inline inner interface internal is lateinit noinline object " +
		"open operator out override package private protected public reified return sealed " +
		"set suspend tailrec throw try typealias val var vararg when where while|" +
		"Any Array Boolean Byte Char Double Float Int List Long Map Nothing Number Pair Set " +
		"Short String Triple Unit LongRange|null|true false||this super",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet13,
	fastScan: fsCode,
	literals: litRawTriple,
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints | lfNest | lfNumSuffix,
}

var swiftLang = &Language{
	name:     "swift",
	extFiles: ".swift",
	words: "associatedtype borrowing class consuming deinit defer do else enum extension " +
		"fileprivate for func get guard if import in init inout internal is let mutating " +
		"nonmutating open operator private protocol public repeat required rethrows return " +
		"set static struct subscript switch throw try typealias var where while " +
		"override convenience final lazy weak unowned async await as case catch continue " +
		"default break fallthrough throws some any|Any AnyObject Array Bool Character Data " +
		"Dictionary Double Error Float Int Optional Result Set String UInt Void|nil|" +
		"true false||self super",
	lineCmt:  cmtSlash,
	docCmt:   docTripleSlash,
	block:    blkC,
	strRule:  strSet14,
	fastScan: fsCode,
	rawMask:  1 << rawSwift,
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints | lfNest | lfNumSuffix,
}

var scalaLang = &Language{
	name:     "scala",
	extFiles: ".scala .sc",
	words: "abstract case catch class def derives do else end enum erased export extends " +
		"extension final finally for forSome given if implicit import infix inline lazy " +
		"match new object opaque open override package private protected return sealed super " +
		"then this throw trait transparent try type using val var while with yield|Any " +
		"AnyRef Boolean Byte Char Double Float Int List Long Map Nothing Option Set Short " +
		"String Unit Vector|null|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet4,
	literals: litRawTriple,
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints | lfNest | lfNumSuffix,
}

var dartLang = &Language{
	name:     "dart",
	extFiles: ".dart",
	words: "abstract as assert async await break case catch class const continue covariant " +
		"default deferred do dynamic else enum export extends extension external factory " +
		"final finally for get hide if implements import in interface is late library mixin " +
		"new on operator part required rethrow return set show static switch sync " +
		"throw try typedef var void while with yield|bool double int num Object String List " +
		"Map Set Future Stream Iterable Never|null|true false||this super",
	lineCmt:  cmtSlash,
	docCmt:   docTripleSlash,
	block:    blkC,
	strRule:  strSet15,
	fastScan: fsCode,
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints | lfNest,
}

var elixirLang = &Language{
	name:     "elixir",
	extFiles: ".ex .exs",
	words: "after alias and case catch cond def defguard defimpl defmacro defmodule defp " +
		"defprotocol defstruct do else end fn for if import in not or quote raise receive " +
		"require rescue reraise super throw try unless unquote use when with|Atom BitString " +
		"Float Function Integer List Map PID Port Range Reference Tuple|nil|true false",
	lineCmt:  cmtHash,
	strRule:  strSet16,
	keySep:   ':',
	atPrefix: atDecorator,
	flags:    lfAtoms | lfHints,
	fastScan: fsCode,
}

// eexLang is Elixir EEx / Phoenix HEEx templates: HTML that embeds Elixir
// expressions inside <%= ... %>, <% ... %>, and <%# ... %> comment tags, plus
// <script>/<style> embeds.
var eexLang = &Language{
	name:     "heex",
	extFiles: ".eex .heex .leex",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embEEx,
	flags:    lfMarkup | lfHyphen,
}

// erlangLang is Erlang. A leading colon is the remote-call separator in
// `lists:reverse`, not an atom marker, so the table does not read `:name` as a
// literal the way ruby and elixir do.
var erlangLang = &Language{
	name:     "erlang",
	extFiles: ".erl .hrl",
	words: "after begin case catch cond end fun if let of query receive try when and andalso " +
		"band bnot bor bsl bsr bxor div not or orelse rem xor||nil|true false",
	lineCmt:  cmtPercent,
	strRule:  strSet7,
	literals: litBase | litDollar,
	flags:    lfHints,
}

var haskellLang = &Language{
	name:     "haskell",
	extFiles: ".hs .lhs",
	words: "as case class data default deriving do else family forall foreign hiding if import " +
		"in infix infixl infixr instance let mdo module newtype qualified then type where|" +
		"Bool Char Double Either Float IO Int Integer List Maybe Ordering String Word|" +
		"Nothing|True False otherwise",
	lineCmt:  cmtDash,
	block:    blkHaskell,
	strRule:  strSet7,
	literals: litChar,
	flags:    lfDocBlock | lfHints | lfNest,
	fastScan: fsCode,
}

// elmLang is Elm. Its comments nest like Haskell's.
var elmLang = &Language{
	name:     "elm",
	extFiles: ".elm",
	words: "alias as case else exposing if import in infix infixl infixr let module of port " +
		"then type where|Array Bool Char Cmd Dict Float Int List Maybe Never Program Result " +
		"Set String Sub Task|Nothing|True False",
	lineCmt:  cmtDash,
	block:    blkHaskell,
	strRule:  strSet18,
	literals: litChar,
	flags:    lfDocBlock | lfHints | lfNest,
	fastScan: fsCode,
}

var ocamlLang = &Language{
	name:     "ocaml",
	extFiles: ".ml .mli",
	words: "and as assert begin class constraint do done downto else end exception external for " +
		"fun function functor if in include inherit initializer lazy let match method module " +
		"mutable new nonrec object of open private rec sig struct then to try type val " +
		"virtual when while with|bool char float int int32 int64 list option string unit " +
		"bytes array|None|true false",
	block:   blkML,
	strRule: strSet7,
	flags:   lfHints | lfNest,
}

var clojureLang = &Language{
	name:     "clojure",
	extFiles: ".clj .cljs .cljc .edn",
	words: "case catch cond def defmacro defmethod defmulti defn defonce defprotocol defrecord " +
		"defstruct deftype do doseq dotimes fn for future if if-let if-not import in let " +
		"letfn loop ns quote recur refer require set! throw try use var when when-let " +
		"when-not while||nil|true false",
	lineCmt:  cmtSemi,
	strRule:  strSet7,
	literals: litWordSuffix,
	flags:    lfAtoms | lfHyphen | lfHints,
}

var rLang = &Language{
	name:     "r",
	extFiles: ".r",
	words: "break else for function if in next repeat require library return switch while|" +
		"character complex double integer list logical matrix numeric vector factor|NULL Inf " +
		"NaN NA NA_integer_ NA_real_ NA_character_|TRUE FALSE T F",
	lineCmt:  cmtHash,
	strRule:  strSet3,
	flags:    lfHints | lfNumSuffix,
	fastScan: fsCode,
}

// juliaLang is Julia. Single quotes are character literals ('a'), not
// multi-character strings, so matrix transpose A' stays an operator.
var juliaLang = &Language{
	name:     "julia",
	extFiles: ".jl",
	words: "abstract baremodule begin break catch const continue do else elseif end export " +
		"finally for function global if import let local macro module quote return struct " +
		"try using where while in isa mutable primitive type|Any AnyRef Bool Char Dict " +
		"Float32 Float64 Int Int8 Int16 Int32 Int64 Nothing String Symbol Tuple Union|" +
		"missing nothing|true false",
	lineCmt:  cmtHash,
	block:    blkJulia,
	strRule:  strSet18,
	literals: litChar,
	flags:    lfHints | lfNest | lfNumSuffix,
}

var perlLang = &Language{
	name:     "perl",
	extFiles: ".pl .pm .t",
	words: "BEGIN END and cmp continue do else elsif eq for foreach ge gt if last le local lt " +
		"my ne next no not or our package redo require return sub unless until use while||" +
		"undef||chomp chop chr crypt defined delete each exists grep hex index int join keys " +
		"lc lcfirst length map oct ord pack pop pos print printf push quotemeta rand reverse " +
		"rindex say scalar shift sort splice split sprintf sqrt substr uc ucfirst unshift " +
		"values wantarray warn open close read write seek tell eof binmode die exit eval",
	lineCmt: cmtHash,
	strRule: strSet19,
	heredoc: hdPerl,
	flags:   lfVars | lfHints | lfRegex,
}

var powershellLang = &Language{
	name:     "powershell",
	extFiles: ".ps1 .psm1 .psd1",
	words: "begin break catch class continue data do dynamicparam else elseif end enum exit " +
		"filter finally for foreach from function if in param process return switch throw " +
		"trap try until using var while workflow|bool byte char decimal double float int " +
		"long object string|$null|$true $false",
	lineCmt: cmtHash,
	block:   blkPS,
	strRule: strSet20,
	flags:   lfVars | lfHyphen | lfHints | lfNoCase,
}

var groovyLang = &Language{
	name:     "groovy",
	extFiles: ".groovy .gradle .gvy|Jenkinsfile",
	words: "abstract as assert break case catch class const continue def default do else enum " +
		"extends final finally for if implements import in instanceof interface native new " +
		"package private protected public return static strictfp super switch synchronized " +
		"this throw throws trait transient try var volatile while yield|boolean byte char " +
		"double float int long short void BigDecimal BigInteger Boolean Byte Character " +
		"Closure Double Float Integer List Long Map Object Set Short String|null|true false",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet21,
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints,
}

// awkLang is awk. The built-in record and field variables are conventional
// constants, and $ name is a variable like a shell's.
var awkLang = &Language{
	name:     "awk",
	extFiles: ".awk",
	words: "BEGIN END if else while for do break continue delete function return next exit " +
		"print printf getline in nextfile||NR NF FS OFS RS ORS ARGC ARGV FILENAME FNR SUBSEP",
	lineCmt: cmtHash,
	strRule: strSet7,
	flags:   lfVars | lfHints | lfRegex,
}

// tclLang is Tcl. # only opens a comment after a space or at the start of a
// line here, which is close to Tcl's "start of a command" rule.
var tclLang = &Language{
	name:     "tcl",
	extFiles: ".tcl .tk .exp .itcl",
	words: "proc return global upvar set unset if then else elseif for foreach while switch " +
		"catch error eval source namespace variable uplevel list lappend lindex llength " +
		"lrange lset array dict incr append string regexp package require after file " +
		"open close format scan subst join split break continue",
	lineCmt: cmtHash,
	strRule: strSet7,
	flags:   lfVars | lfHashSpace | lfBraceStr | lfHints,
}

var batchLang = &Language{
	name:     "batch",
	extFiles: ".bat .cmd",
	words: "if else for in do exist not defined errorlevel setlocal endlocal goto call exit equ " +
		"neq geq lss leq gtr||||echo set pause shift start title cls color type findstr " +
		"choice timeout del copy move mkdir rmdir cd pushd popd",
	lineCmt: cmtBatch,
	strRule: strSet22,
	flags:   lfNoCase,
}

// vimLang is Vim script. Its " is both a comment and the string quote, so the
// marker only counts as a comment as the first non-blank byte of a line:
// `" a comment` is a comment, `echo "hi"` is a string.
var vimLang = &Language{
	name:     "vim",
	extFiles: ".vim|.vimrc vimrc",
	words: "if else elseif endif for endfor while endwhile function endfunction let set call " +
		"return try catch finally endtry augroup autocmd command normal execute echo echom " +
		"map nmap imap vmap unmap source runtime setlocal setglobal syntax highlight " +
		"nnoremap inoremap vnoremap abbreviate",
	lineCmt: cmtQuote,
	strRule: strSet23,
	flags:   lfCommentFirst | lfHints,
}

// lispLang is Common Lisp and Emacs Lisp, whose :keywords and lists share one
// shape. Scheme uses its own table (schemeLang).
var lispLang = &Language{
	name:     "lisp",
	extFiles: ".lisp .el",
	words: "define define-syntax syntax-rules lambda let let* letrec if cond else and or not " +
		"begin do quote quasiquote unquote unquote-splicing set! delay force cons car cdr " +
		"list reverse append length map apply eval display error defun defmacro defvar " +
		"defparameter defconstant setq setf progn when unless loop dolist dotimes catch " +
		"throw block return-from return||nil",
	lineCmt:  cmtSemi,
	block:    blkLisp,
	strRule:  strSet7,
	literals: litWordSuffix,
	flags:    lfAtoms | lfHyphen | lfHints | lfNest,
}

// fsharpLang is F#: OCaml-shaped comments that nest, .NET-adjacent types,
// character literals ('a' without swallowing generic type parameters 'a), and
// triple-quoted strings.
var fsharpLang = &Language{
	name:     "fsharp",
	extFiles: ".fs .fsi .fsx",
	words: "abstract and as assert begin class default delegate do done downcast downto elif " +
		"else end exception extern finally for fun function global if in inherit inline " +
		"interface internal lazy let match member module mutable namespace new not of open " +
		"or override private public rec return static struct then to try type upcast use val " +
		"void when while with yield|int int8 int16 int32 int64 uint8 uint16 uint32 uint64 " +
		"float float32 decimal bool byte char string unit list array seq option obj Map Set " +
		"Result|null|true false",
	lineCmt:  cmtSlash,
	block:    blkML,
	strRule:  strSet18,
	rawMask:  1 << rawCSharpVerbatim,
	literals: litChar | litRawTriple,
	flags:    lfHints | lfNest,
	fastScan: fsCode,
}

// purescriptLang is PureScript, whose block comments nest like Haskell's.
var purescriptLang = &Language{
	name:     "purescript",
	extFiles: ".purs",
	words: "case class data default deriving do else foreign if import in infix infixl infixr " +
		"instance let module newtype of then type where as forall|Int Number String Boolean " +
		"Char Unit Array List Maybe Either Map Set Tuple Record|Nothing|true false",
	lineCmt:  cmtDash,
	block:    blkHaskell,
	strRule:  strSet18,
	literals: litChar,
	flags:    lfHints | lfNest,
	fastScan: fsCode,
}

var rakuLang = &Language{
	name:     "raku",
	extFiles: ".raku .rakumod .p6 .pl6 .pm6",
	words: "use need module class role sub method my our has is does but if elsif else unless " +
		"for loop while until given when default where with orwith without return state " +
		"constant enum grammar token regex rule proto multi package begin react whenever " +
		"async await start supply emit done say print put warn fail die exit open close " +
		"slurp spurt CATCH CONTROL unit|Int Int8 Int16 Int32 Int64 Num Rat Bool Str Array " +
		"Hash List Map Set Pair Junction Complex|Nil|True False",
	lineCmt: cmtHash,
	strRule: strSet3,
	flags:   lfVars | lfHints,
}

var luauLang = &Language{
	name:     "luau",
	extFiles: ".luau",
	words: "and break continue do else elseif end export for function if in local not or repeat " +
		"return then type typeof until while|any boolean buffer never number string thread " +
		"unknown userdata vector|nil|true false",
	lineCmt: cmtDash,
	block:   blkLua,
	strRule: strSet24,
	rawMask: 1 << rawLua,
	flags:   lfHints,
}

var gdscriptLang = &Language{
	name:     "gdscript",
	extFiles: ".gd",
	words: "and as assert await break breakpoint class class_name const continue elif else enum " +
		"extends for func if in is match namespace not or pass preload return self signal " +
		"static super trait var while yield|Array Basis Callable Color Dictionary Node " +
		"Node2D Node3D NodePath Object PackedByteArray Quaternion Rect2 RefCounted Resource " +
		"Signal String StringName Transform2D Transform3D Variant Vector2 Vector2i Vector3 " +
		"Vector3i Vector4 Vector4i bool float int void|INF NAN PI TAU null|true false",
	lineCmt:  cmtHash,
	docCmt:   docDblHash,
	strRule:  strSet8,
	atPrefix: atDecorator,
	flags:    lfHints,
	fastScan: fsCode,
}

var nushellLang = &Language{
	name:     "nushell",
	extFiles: ".nu",
	words: "alias break catch const continue def do else export extern for hide if in let loop " +
		"match module mut overlay return source try use where while|any binary bool " +
		"cell-path closure datetime directory duration filesize float glob int list nothing " +
		"number path range record string table|null|true false",
	lineCmt: cmtHash,
	strRule: strSet25,
	keySep:  ':',
	flags:   lfVars | lfHyphen | lfHashSpace | lfHints,
}

var vbLang = &Language{
	name:     "vb",
	extFiles: ".vb .vbs .bas",
	words: "addhandler addressof alias and andalso as byref byval call case catch class const " +
		"continue declare default delegate dim directcast do each else elseif end endif enum " +
		"erase error event exit finally for friend function get gettype global gosub goto " +
		"handles if implements imports in inherits interface is isnot let lib like loop me " +
		"mod module mustinherit mustoverride mybase myclass namespace narrowing new next not " +
		"notinheritable notoverridable of on operator option optional or orelse out " +
		"overloads overridable overrides paramarray partial private property protected " +
		"public raiseevent readonly redim removehandler resume return select set shadows " +
		"shared static step stop structure sub synclock then throw to try trycast typeof " +
		"using when while widening with withevents writeonly xor|boolean byte char date " +
		"decimal double integer long object sbyte short single string uinteger ulong ushort " +
		"variant|nothing|true false",
	lineCmt: cmtVB,
	strRule: strSet9,
	flags:   lfHints | lfNoCase,
}
