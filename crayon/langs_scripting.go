package crayon

var pythonLang = &Language{
	name:      "python",
	bools:     "True False",
	exts:      []string{".py", ".pyi", ".pyw", ".bzl", ".bazel", ".star"},
	files:     []string{"BUILD", "BUILD.bazel", "WORKSPACE", "WORKSPACE.bazel", "SConstruct", "SConscript"},
	lineCmt:   []string{"#"},
	raw:       []rawKind{rawPython},
	atPrefix:  atDecorator,
	numSuffix: true,
	literals:  litPrintf,
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true},
		{Quote: '\'', Escape: '\\', Repeat: true},
	},
	keywords: "and as assert async await break class continue def del elif else except finally for from global if import in is lambda nonlocal not or pass raise return try while with yield match case",
	types:    "int float complex str bytes bool list dict set tuple frozenset range object type self cls",
	consts:   "None NotImplemented Ellipsis",
	hints:    true,
}

var javaContextual = []ctxRule{
	{word: "var", class: Keyword, pos: ctxDeclStart | ctxAfterOpen, follow: ctxFollowIdent},
	{word: "record", class: Keyword, pos: ctxDeclStart, follow: ctxFollowIdent},
	{word: "sealed", class: Keyword, pos: ctxDeclStart | ctxAfterIdent, follow: ctxFollowIdent},
	{word: "permits", class: Keyword, pos: ctxAfterIdent | ctxAfterClose, follow: ctxFollowIdent},
	{word: "yield", class: Keyword, pos: ctxDeclStart | ctxAfterArrow, follow: ctxFollowIdent},
}

var javaLang = &Language{
	name:       "java",
	bools:      "true false",
	docBlock:   true,
	atPrefix:   atDecorator,
	numSuffix:  true,
	literals:   litPrintf | litJava,
	contextual: javaContextual,
	exts:       []string{".java"},
	lineCmt:    []string{"//"},
	block:      [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "abstract assert break case catch class const continue default do else enum extends final finally for goto if implements import instanceof interface native new package private protected public return static strictfp super switch synchronized this throw throws transient try void volatile while",
	types:    "boolean byte char double float int long short string String Integer Long Double Float Boolean Character Byte Short Number Math Object Class Record StringBuilder StringBuffer Thread Runnable Iterable Comparable ArrayList LinkedList HashMap HashSet LinkedHashSet LinkedHashMap TreeMap ArrayDeque PriorityQueue Optional Stream Collectors Arrays Collections Objects System Exception RuntimeException IOException Error Throwable Process Package Void",
	consts:   "null",
	hints:    true,
}

var csharpLang = &Language{
	name:      "csharp",
	bools:     "true false",
	docCmt:    []string{"///"},
	docBlock:  true,
	numSuffix: true,
	exts:      []string{".cs", ".csx"},
	lineCmt:   []string{"//"},
	block:     [2]string{"/*", "*/"},
	raw:       []rawKind{rawCSharpVerbatim, rawCSharpRaw},
	interp:    true,
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "abstract add and as ascending async await base break by case catch checked class const continue default delegate descending do else enum equals event explicit extern file finally fixed for foreach from get global goto group if implicit in init internal into is join let lock managed nameof namespace new not notnull on operator or orderby out override params partial private protected public readonly record ref remove required return scoped sealed select set sizeof stackalloc static struct switch this throw try typeof unchecked unmanaged unsafe using var virtual void volatile when where while with",
	types:    "bool byte char decimal double dynamic float int long nint nuint object sbyte short string uint ulong ushort Int32 Int64 Double String Boolean Object List Dictionary HashSet Task",
	consts:   "null",
	hints:    true,
}

var rubyLang = &Language{
	name:      "ruby",
	atoms:     true,
	regex:     true,
	heredoc:   hdRuby,
	numSuffix: true,
	literals:  litRuby | litPrintf,
	bools:     "true false",
	exts:      []string{".rb", ".rake", ".gemspec"},
	files:     []string{"Gemfile", "Rakefile", "Vagrantfile", "Podfile", "Fastfile", "Brewfile"},
	lineCmt:   []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', MultiLine: true, Interp: interpHashBrace},
		{Quote: '\'', Escape: '\\', MultiLine: true},
	},
	keywords: "alias and begin break case class def defined do else elsif end ensure for if in module next not or redo rescue retry return self super then undef unless until when while yield require require_relative attr_accessor attr_reader attr_writer include extend",
	types:    "String Integer Float Array Hash Symbol Proc Range Struct",
	consts:   "nil",
	hints:    true,
}

var shellLang = &Language{
	name:      "shell",
	bools:     "true false",
	heredoc:   hdShell,
	vars:      true,
	hashSpace: true,
	literals:  litShell | litPrintf,
	exts:      []string{".sh", ".bash", ".zsh", ".fish", ".ksh"},
	files:     []string{".gitignore", ".gitattributes", ".dockerignore", ".env", ".env.example", ".env.local", ".envrc", ".bashrc", ".bash_profile", ".zshrc", ".zprofile", ".profile"},
	lineCmt:   []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', MultiLine: true, Interp: interpShell},
		// POSIX shell single quotes are strictly raw: backslashes are literal.
		{Quote: '\'', MultiLine: true},
	},
	keywords: "if then else elif fi for while until do done case esac in function select local readonly declare coproc typeset alias time return break continue exit",
	builtins: "echo printf read readarray mapfile cd pwd pushd popd dirs let eval trap source set unset export shift exec wait jobs bg fg kill ulimit umask getopts shopt disown enable hash help type bind complete compgen builtin command unalias",
}

var luaLang = &Language{
	name:    "lua",
	exts:    []string{".lua"},
	lineCmt: []string{"--"},
	block:   [2]string{"--[[", "]]"},
	raw:     []rawKind{rawLua},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "and break do else elseif end for function goto if in local not or repeat return then until while",
	consts:   "nil",
	bools:    "true false",
	hints:    true,
}

var kotlinLang = &Language{
	name:      "kotlin",
	exts:      []string{".kt", ".kts"},
	lineCmt:   []string{"//"},
	docBlock:  true,
	nest:      true,
	atPrefix:  atDecorator,
	numSuffix: true,
	literals:  litRawTriple,
	block:     [2]string{"/*", "*/"},
	strings:   []stringRule{{Quote: '"', Escape: '\\', Repeat: true, Interp: interpDollarVar}, {Quote: '\'', Escape: '\\'}},
	keywords:  "as break by catch class companion const constructor continue crossinline data delegate do dynamic else enum expect external field file finally for fun get if import in infix init inline inner interface internal is lateinit noinline object open operator out override package private protected public reified return sealed set super suspend tailrec this throw try typealias val var vararg when where while",
	types:     "Any Array Boolean Byte Char Double Float Int List Long Map Nothing Number Pair Set Short String Triple Unit LongRange",
	consts:    "null",
	bools:     "true false",
	hints:     true,
}

var swiftLang = &Language{
	name:      "swift",
	exts:      []string{".swift"},
	lineCmt:   []string{"//"},
	docCmt:    []string{"///"},
	docBlock:  true,
	nest:      true,
	atPrefix:  atDecorator,
	numSuffix: true,
	block:     [2]string{"/*", "*/"},
	raw:       []rawKind{rawSwift},
	strings:   []stringRule{{Quote: '"', Escape: '\\', Repeat: true, Interp: interpBackslash}},
	keywords:  "associatedtype borrowing class consuming deinit defer do else enum extension fileprivate for func get guard if import in init inout internal is let mutating nonmutating open operator private protocol public repeat required rethrows return set static struct subscript super switch throw try typealias var where while override convenience final lazy weak unowned async await as case catch continue default break fallthrough throws some any",
	types:     "Any AnyObject Array Bool Character Data Dictionary Double Error Float Int Optional Result Set String UInt Void",
	consts:    "nil self",
	bools:     "true false",
	hints:     true,
}

var scalaLang = &Language{
	name:      "scala",
	docBlock:  true,
	nest:      true,
	atPrefix:  atDecorator,
	numSuffix: true,
	literals:  litRawTriple,
	exts:      []string{".scala", ".sc"},
	lineCmt:   []string{"//"},
	block:     [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "abstract case catch class def derives do else end enum erased export extends extension final finally for forSome given if implicit import infix inline lazy match new object opaque open override package private protected return sealed super then this throw trait transparent try type using val var while with yield",
	types:    "Any AnyRef Boolean Byte Char Double Float Int List Long Map Nothing Option Set Short String Unit Vector",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var dartLang = &Language{
	name:     "dart",
	docCmt:   []string{"///"},
	docBlock: true,
	atPrefix: atDecorator,
	exts:     []string{".dart"},
	lineCmt:  []string{"//"},
	nest:     true,
	block:    [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true, Interp: interpDollarVar},
		{Quote: '\'', Escape: '\\', Repeat: true, Interp: interpDollarVar},
	},
	keywords: "abstract as assert async await break case catch class const continue covariant default deferred do dynamic else enum export extends extension external factory final finally for get hide if implements import in interface is late library mixin new on operator part required rethrow return set show static super switch sync this throw try typedef var void while with yield",
	types:    "bool double int num Object String List Map Set Future Stream Iterable Never",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var elixirLang = &Language{
	name:     "elixir",
	atoms:    true,
	atPrefix: atDecorator,
	exts:     []string{".ex", ".exs"},
	lineCmt:  []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true, Interp: interpHashBrace},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "after alias and case catch cond def defguard defimpl defmacro defmodule defp defprotocol defstruct do else end fn for if import in not or quote raise receive require rescue reraise super throw try unless unquote use when with",
	types:    "Atom BitString Float Function Integer List Map PID Port Range Reference Tuple",
	consts:   "nil",
	bools:    "true false",
	hints:    true,
}

// eexLang is Elixir EEx / Phoenix HEEx templates: HTML that embeds Elixir
// expressions inside <%= ... %>, <% ... %>, and <%# ... %> comment tags, plus
// <script>/<style> embeds.
var eexLang = &Language{
	name: "heex",
	embed: []embedRule{
		{Open: "<%#", Close: "%>", Lang: nil},
		{Open: "<%=", Close: "%>", Lang: elixirLang},
		{Open: "<%", Close: "%>", Lang: elixirLang},
		htmlEmbeds[0],
		htmlEmbeds[1],
	},
	markup: true,
	hyphen: true,
	exts:   []string{".eex", ".heex", ".leex"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// erlangLang is Erlang. A leading colon is the remote-call separator in
// `lists:reverse`, not an atom marker, so the table does not read `:name` as a
// literal the way ruby and elixir do.
var erlangLang = &Language{
	name:     "erlang",
	exts:     []string{".erl", ".hrl"},
	lineCmt:  []string{"%"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	literals: litBase | litDollar,
	keywords: "after begin case catch cond end fun if let of query receive try when and andalso band bnot bor bsl bsr bxor div not or orelse rem xor",
	consts:   "nil",
	bools:    "true false",
	hints:    true,
}

var haskellLang = &Language{
	name:     "haskell",
	docBlock: true,
	nest:     true,
	exts:     []string{".hs", ".lhs"},
	lineCmt:  []string{"--"},
	block:    [2]string{"{-", "-}"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	literals: litChar,
	hints:    true,
	keywords: "as case class data default deriving do else family forall foreign hiding if import in infix infixl infixr instance let mdo module newtype qualified then type where",
	types:    "Bool Char Double Either Float IO Int Integer List Maybe Ordering String Word",
	consts:   "Nothing",
	bools:    "True False",
}

// elmLang is Elm. Its comments nest like Haskell's.
var elmLang = &Language{
	name:     "elm",
	nest:     true,
	exts:     []string{".elm"},
	lineCmt:  []string{"--"},
	docBlock: true,
	block:    [2]string{"{-", "-}"},
	strings:  []stringRule{{Quote: '"', Escape: '\\', Repeat: true}},
	literals: litChar,
	keywords: "alias as case else exposing if import in infix infixl infixr let module of port then type where",
	types:    "Array Bool Char Cmd Dict Float Int List Maybe Never Program Result Set String Sub Task",
	consts:   "Nothing",
	bools:    "True False",
	hints:    true,
}

var ocamlLang = &Language{
	name:     "ocaml",
	nest:     true,
	exts:     []string{".ml", ".mli"},
	block:    [2]string{"(*", "*)"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	keywords: "and as assert begin class constraint do done downto else end exception external for fun function functor if in include inherit initializer lazy let match method module mutable new nonrec object of open private rec sig struct then to try type val virtual when while with",
	types:    "bool char float int int32 int64 list option string unit bytes array",
	consts:   "None",
	bools:    "true false",
	hints:    true,
}

var clojureLang = &Language{
	name:     "clojure",
	atoms:    true,
	hyphen:   true,
	literals: litWordSuffix,
	exts:     []string{".clj", ".cljs", ".cljc", ".edn"},
	lineCmt:  []string{";"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	keywords: "case catch cond def defmacro defmethod defmulti defn defonce defprotocol defrecord defstruct deftype do doseq dotimes fn for future if if-let if-not import in let letfn loop ns quote recur refer require set! throw try use var when when-let when-not while",
	consts:   "nil",
	bools:    "true false",
	hints:    true,
}

var rLang = &Language{
	name:      "r",
	numSuffix: true,
	exts:      []string{".r"},
	lineCmt:   []string{"#"},
	strings:   []stringRule{{Quote: '"', Escape: '\\'}, {Quote: '\'', Escape: '\\'}},
	keywords:  "break else for function if in next repeat require library return switch while",
	types:     "character complex double integer list logical matrix numeric vector factor",
	consts:    "NULL Inf NaN NA NA_integer_ NA_real_ NA_character_",
	bools:     "TRUE FALSE T F",
	hints:     true,
}

// juliaLang is Julia. Single quotes are character literals ('a'), not
// multi-character strings, so matrix transpose A' stays an operator.
var juliaLang = &Language{
	name:      "julia",
	nest:      true,
	numSuffix: true,
	literals:  litChar,
	exts:      []string{".jl"},
	lineCmt:   []string{"#"},
	block:     [2]string{"#=", "=#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true},
	},
	keywords: "abstract baremodule begin break catch const continue do else elseif end export finally for function global if import let local macro module quote return struct try using where while in isa mutable primitive type",
	types:    "Any AnyRef Bool Char Dict Float32 Float64 Int Int8 Int16 Int32 Int64 Nothing String Symbol Tuple Union",
	consts:   "missing nothing",
	bools:    "true false",
	hints:    true,
}

var perlLang = &Language{
	name:     "perl",
	regex:    true,
	exts:     []string{".pl", ".pm", ".t"},
	heredoc:  hdPerl,
	lineCmt:  []string{"#"},
	strings:  []stringRule{{Quote: '"', Escape: '\\', Interp: interpDollarVar}, {Quote: '\'', Escape: '\\'}},
	vars:     true,
	keywords: "BEGIN END and cmp continue do else elsif eq for foreach ge gt if last le local lt my ne next no not or our package redo require return sub unless until use while",
	consts:   "undef",
	builtins: "chomp chop chr crypt defined delete each exists grep hex index int join keys lc lcfirst length map oct ord pack pop pos print printf push quotemeta rand reverse rindex say scalar shift sort splice split sprintf sqrt substr uc ucfirst unshift values wantarray warn open close read write seek tell eof binmode die exit eval",
	hints:    true,
}

var powershellLang = &Language{
	name:     "powershell",
	exts:     []string{".ps1", ".psm1", ".psd1"},
	lineCmt:  []string{"#"},
	block:    [2]string{"<#", "#>"},
	strings:  []stringRule{{Quote: '"', Escape: '`', Interp: interpShell}, {Quote: '\'', DoubleEscape: true}},
	hyphen:   true,
	noCase:   true,
	vars:     true,
	keywords: "begin break catch class continue data do dynamicparam else elseif end enum exit filter finally for foreach from function if in param process return switch throw trap try until using var while workflow",
	types:    "bool byte char decimal double float int long object string",
	consts:   "$null",
	bools:    "$true $false",
	hints:    true,
}

var groovyLang = &Language{
	name:     "groovy",
	atPrefix: atDecorator,
	exts:     []string{".groovy", ".gradle", ".gvy"},
	files:    []string{"Jenkinsfile"},
	lineCmt:  []string{"//"},
	docBlock: true,
	block:    [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true, Interp: interpDollarVar},
		{Quote: '\'', Escape: '\\', Repeat: true},
	},
	keywords: "abstract as assert break case catch class const continue def default do else enum extends final finally for if implements import in instanceof interface native new package private protected public return static strictfp super switch synchronized this throw throws trait transient try var volatile while yield",
	types:    "boolean byte char double float int long short void BigDecimal BigInteger Boolean Byte Character Closure Double Float Integer List Long Map Object Set Short String",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

// awkLang is awk. The built-in record and field variables are conventional
// constants, and $ name is a variable like a shell's.
var awkLang = &Language{
	name:     "awk",
	regex:    true,
	exts:     []string{".awk"},
	lineCmt:  []string{"#"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	keywords: "BEGIN END if else while for do break continue delete function return next exit print printf getline in nextfile",
	consts:   "NR NF FS OFS RS ORS ARGC ARGV FILENAME FNR SUBSEP",
	vars:     true,
	hints:    true,
}

// tclLang is Tcl. # only opens a comment after a space or at the start of a
// line here, which is close to Tcl's "start of a command" rule.
var tclLang = &Language{
	name:      "tcl",
	exts:      []string{".tcl", ".tk", ".exp", ".itcl"},
	lineCmt:   []string{"#"},
	hashSpace: true,
	braceStr:  true,
	strings:   []stringRule{{Quote: '"', Escape: '\\'}},
	keywords:  "proc return global upvar set unset if then else elseif for foreach while switch expr catch error eval source namespace variable uplevel list lappend lindex llength lrange lset array dict incr append string regexp puts package require after file open close format scan subst join split break continue",
	vars:      true,
	hints:     true,
}

var batchLang = &Language{
	name:     "batch",
	noCase:   true,
	exts:     []string{".bat", ".cmd"},
	lineCmt:  []string{"::", "REM"},
	strings:  []stringRule{{Quote: '"'}},
	builtins: "echo set pause shift start title cls color type findstr choice timeout del copy move mkdir rmdir cd pushd popd",
	keywords: "if else for in do exist not defined errorlevel setlocal endlocal goto call exit equ neq geq lss leq gtr",
}

// vimLang is Vim script. Its " is both a comment and the string quote, so the
// marker only counts as a comment as the first non-blank byte of a line:
// `" a comment` is a comment, `echo "hi"` is a string.
var vimLang = &Language{
	name:         "vim",
	exts:         []string{".vim"},
	files:        []string{".vimrc", "vimrc"},
	lineCmt:      []string{"\""},
	commentFirst: true,
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', DoubleEscape: true},
	},
	keywords: "if else elseif endif for endfor while endwhile function endfunction let set call return try catch finally endtry augroup autocmd command normal execute echo echom map nmap imap vmap unmap source runtime setlocal setglobal syntax highlight nnoremap inoremap vnoremap abbreviate",
	hints:    true,
}

// lispLang is Scheme, Common Lisp and Emacs Lisp, whose :keywords and lists
// share one shape, so one table serves the three.
var lispLang = &Language{
	name:     "lisp",
	atoms:    true,
	hyphen:   true,
	nest:     true,
	literals: litWordSuffix,
	exts:     []string{".scm", ".lisp", ".el"},
	lineCmt:  []string{";"},
	block:    [2]string{"#|", "|#"},
	strings:  []stringRule{{Quote: '"', Escape: '\\'}},
	keywords: "define define-syntax syntax-rules lambda let let* letrec if cond else and or not begin do quote quasiquote unquote unquote-splicing set! delay force cons car cdr list reverse append length map apply eval display error defun defmacro defvar defparameter defconstant setq setf progn when unless loop dolist dotimes catch throw block return-from return",
	consts:   "nil",
	hints:    true,
}

// fsharpLang is F#: OCaml-shaped comments that nest, .NET-adjacent types,
// character literals ('a' without swallowing generic type parameters 'a), and
// triple-quoted strings.
var fsharpLang = &Language{
	name:     "fsharp",
	nest:     true,
	literals: litChar | litRawTriple,
	raw:      []rawKind{rawCSharpVerbatim},
	exts:     []string{".fs", ".fsi", ".fsx"},
	lineCmt:  []string{"//"},
	block:    [2]string{"(*", "*)"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true},
	},
	keywords: "abstract and as assert begin class default delegate do done downcast downto elif else end exception extern finally for fun function global if in inherit inline interface internal lazy let match member module mutable namespace new not of open or override private public rec return static struct then to try type upcast use val void when while with yield",
	types:    "int int8 int16 int32 int64 uint8 uint16 uint32 uint64 float float32 decimal bool byte char string unit list array seq option obj Map Set Result",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

// purescriptLang is PureScript, whose block comments nest like Haskell's.
var purescriptLang = &Language{
	name:     "purescript",
	nest:     true,
	literals: litChar,
	exts:     []string{".purs"},
	lineCmt:  []string{"--"},
	block:    [2]string{"{-", "-}"},
	strings:  []stringRule{{Quote: '"', Escape: '\\', Repeat: true}},
	keywords: "case class data default deriving do else foreign if import in infix infixl infixr instance let module newtype of then type where as forall",
	types:    "Int Number String Boolean Char Unit Array List Maybe Either Map Set Tuple Record",
	consts:   "Nothing",
	bools:    "true false",
	hints:    true,
}

var rakuLang = &Language{
	name:    "raku",
	exts:    []string{".raku", ".rakumod", ".p6", ".pl6", ".pm6"},
	lineCmt: []string{"#"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "use need module class role sub method my our has is does but if elsif else unless for loop while until given when default where with orwith without return state constant enum grammar token regex rule proto multi package begin react whenever async await start supply emit done say print put warn fail die exit open close slurp spurt CATCH CONTROL unit",
	types:    "Int Int8 Int16 Int32 Int64 Num Rat Bool Str Array Hash List Map Set Pair Junction Complex",
	consts:   "Nil",
	bools:    "True False",
	vars:     true,
	hints:    true,
}

var luauLang = &Language{
	name:    "luau",
	exts:    []string{".luau"},
	lineCmt: []string{"--"},
	block:   [2]string{"--[[", "]]"},
	raw:     []rawKind{rawLua},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
		{Quote: '`', Escape: '\\', Interp: interpBraceLuau},
	},
	keywords: "and break continue do else elseif end export for function if in local not or repeat return then type typeof until while",
	types:    "any boolean buffer never number string thread unknown userdata vector",
	consts:   "nil",
	bools:    "true false",
	hints:    true,
}

var gdscriptLang = &Language{
	name:     "gdscript",
	exts:     []string{".gd"},
	lineCmt:  []string{"#"},
	docCmt:   []string{"##"},
	atPrefix: atDecorator,
	strings: []stringRule{
		{Quote: '"', Escape: '\\', Repeat: true},
		{Quote: '\'', Escape: '\\', Repeat: true},
	},
	keywords: "and as assert await break breakpoint class class_name const continue elif else enum extends for func if in is match namespace not or pass preload return self signal static super trait var while yield",
	types:    "Array Basis Callable Color Dictionary Node Node2D Node3D NodePath Object PackedByteArray Quaternion Rect2 RefCounted Resource Signal String StringName Transform2D Transform3D Variant Vector2 Vector2i Vector3 Vector3i Vector4 Vector4i bool float int void",
	consts:   "INF NAN PI TAU null",
	bools:    "true false",
	hints:    true,
}

var nushellLang = &Language{
	name:      "nushell",
	exts:      []string{".nu"},
	lineCmt:   []string{"#"},
	vars:      true,
	hyphen:    true,
	hashSpace: true,
	keySep:    ':',
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\''},
		{Quote: '`'},
	},
	keywords: "alias break catch const continue def do else export extern for hide if in let loop match module mut overlay return source try use where while",
	types:    "any binary bool cell-path closure datetime directory duration filesize float glob int list nothing number path range record string table",
	consts:   "null",
	bools:    "true false",
	hints:    true,
}

var vbLang = &Language{
	name:     "vb",
	noCase:   true,
	exts:     []string{".vb", ".vbs", ".bas"},
	lineCmt:  []string{"'", "REM"},
	strings:  []stringRule{{Quote: '"', DoubleEscape: true}},
	keywords: "addhandler addressof alias and andalso as byref byval call case catch class const continue declare default delegate dim directcast do each else elseif end endif enum erase error event exit finally for friend function get gettype global gosub goto handles if implements imports in inherits interface is isnot let lib like loop me mod module mustinherit mustoverride mybase myclass namespace narrowing new next not notinheritable notoverridable of on operator option optional or orelse out overloads overridable overrides paramarray partial private property protected public raiseevent readonly redim removehandler resume return select set shadows shared static step stop structure sub synclock then throw to try trycast typeof using when while widening with withevents writeonly xor",
	types:    "boolean byte char date decimal double integer long object sbyte short single string uinteger ulong ushort variant",
	consts:   "nothing",
	bools:    "true false",
	hints:    true,
}
