package crayon

// jsKeywords is shared by JavaScript and TypeScript (TypeScript moves "void" into types).
// Soft keywords (async, get, of, set, static, as, accessor) live in jsContextual.
const (
	jsKeywords = "await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new return super switch this throw try typeof var void while with yield"
	tsKeywords = "await break case catch class const continue debugger default delete do else export extends finally for from function if import in instanceof let new return super switch this throw try typeof var while with yield abstract assert declare enum implements infer interface is keyof namespace out override private protected public readonly satisfies type using"
)

var jsContextual = []ctxRule{
	{word: "of", class: Keyword, pos: ctxAfterIdent | ctxAfterClose, follow: ctxFollowIdent},
	{word: "as", class: Keyword, pos: ctxAfterIdent | ctxAfterClose | ctxAfterStar, follow: ctxFollowIdent},
	{word: "accessor", class: Keyword, pos: ctxAfterIdent | ctxDeclStart | ctxAfterOpen, follow: ctxFollowIdent},
	{word: "get", class: Keyword, follow: ctxFollowIdent},
	{word: "get", class: Function, follow: ctxFollowParen},
	{word: "set", class: Keyword, follow: ctxFollowIdent},
	{word: "set", class: Function, follow: ctxFollowParen},
	{word: "static", class: Keyword, follow: ctxFollowIdent},
	{word: "static", class: Function, follow: ctxFollowParen},
	{word: "async", class: Keyword, follow: ctxFollowIdent | ctxFollowParens},
	{word: "async", class: Function, follow: ctxFollowParen},
}

var javascriptLang = &Language{
	name:       "javascript",
	jsx:        true,
	regex:      true,
	bools:      "true false",
	docBlock:   true,
	keySep:     ':',
	numSuffix:  true,
	literals:   litJS,
	contextual: jsContextual,
	exts:       []string{".js", ".jsx", ".mjs", ".cjs"},
	lineCmt:    []string{"//"},
	block:      [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
		{Quote: '`', Escape: '\\', MultiLine: true, Interp: interpDollarBrace},
	},
	keywords: jsKeywords,
	consts:   "null undefined NaN Infinity",
	hints:    true,
}

var typescriptLang = &Language{
	name:       "typescript",
	regex:      true,
	bools:      "true false",
	docBlock:   true,
	keySep:     ':',
	atPrefix:   atDecorator,
	numSuffix:  true,
	literals:   litJS,
	contextual: jsContextual,
	exts:       []string{".ts", ".mts", ".cts"},
	lineCmt:    []string{"//"},
	block:      [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
		{Quote: '`', Escape: '\\', MultiLine: true, Interp: interpDollarBrace},
	},
	keywords: tsKeywords,
	types:    "any bigint boolean never number object string symbol unknown void Array Promise Record Partial",
	consts:   "null undefined NaN Infinity",
	hints:    true,
}

// typescriptJSX is TypeScript with JSX. It is a separate table because JSX
// changes what "<" means, and in plain TypeScript "<Foo>x" is a type assertion.
var typescriptJSX = &Language{
	name:       "tsx",
	bools:      "true false",
	jsx:        true,
	regex:      true,
	docBlock:   true,
	keySep:     ':',
	atPrefix:   atDecorator,
	numSuffix:  true,
	literals:   litJS,
	contextual: jsContextual,
	exts:       []string{".tsx"},
	lineCmt:    []string{"//"},
	block:      [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
		{Quote: '`', Escape: '\\', MultiLine: true, Interp: interpDollarBrace},
	},
	keywords: tsKeywords,
	types:    "any bigint boolean never number object string symbol unknown void Array Promise Record Partial",
	consts:   "null undefined NaN Infinity",
	hints:    true,
}

// phpLang highlights standalone PHP code. HTML-embedded PHP pages use phpPageLang.
//
// Note: Both phpLang and phpPageLang use name "php" so Lookup("php") and
// Markdown ```php fences scan bare PHP while Detect("index.php", "") and
// Lookup("phtml") scan HTML with <?php ... ?> embeds. Consequently Languages()
// returns two entries with Name() == "php".
var phpLang = &Language{
	name:     "php",
	bools:    "true false TRUE FALSE",
	heredoc:  hdPHP,
	docBlock: true,
	vars:     true,
	attrs:    true,
	literals: litPHP | litPrintf,
	lineCmt:  []string{"//", "#"},
	block:    [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\', MultiLine: true, Interp: interpDollarVar},
		{Quote: '\'', Escape: '\\', MultiLine: true},
	},
	keywords: "abstract and as break callable case catch class clone const continue declare default do echo else elseif empty enum extends final finally fn for foreach function global goto if implements include include_once instanceof insteadof interface isset list match namespace new or print private protected public readonly require require_once return static switch throw trait try unset use var while xor yield",
	types:    "int float string bool array object mixed void never self parent",
	consts:   "null NULL",
	hints:    true,
}

// phpPageLang is a .php page: HTML that scaffolds PHP islands inside
// <?php ... ?> and short echo <?= ... ?> tags, plus <script>/<style> embeds.
var phpPageLang = &Language{
	name: "php",
	embed: []embedRule{
		{Open: "<?php", Close: "?>", Lang: phpLang},
		{Open: "<?=", Close: "?>", Lang: phpLang},
		htmlEmbeds[0],
		htmlEmbeds[1],
	},
	markup: true,
	hyphen: true,
	exts:   []string{".php", ".phtml"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// htmlEmbeds lists the <script> and <style> regions shared by HTML, Vue, and Svelte.
var htmlEmbeds = []embedRule{
	{
		Open: "<script", Close: "</script", Lang: javascriptLang, Attr: "lang",
		ByAttr: map[string]*Language{
			"ts": typescriptLang, "tsx": typescriptJSX, "mts": typescriptLang,
			"cts": typescriptLang, "jsx": javascriptLang, "js": javascriptLang,
		},
	},
	{
		Open: "<style", Close: "</style", Lang: cssLang, Attr: "lang",
		ByAttr: map[string]*Language{
			"scss": cssLang, "sass": cssLang, "less": cssLang, "styl": cssLang,
		},
	},
}

// htmlLang is HTML. A name after "<" is a tag and a name inside a tag is an
// attribute, both straight from position, so the table carries no element or
// attribute word list: one would only leak into the prose between tags.
var htmlLang = &Language{
	name:     "html",
	embed:    htmlEmbeds,
	hyphen:   true,
	markup:   true,
	mustache: true,
	exts:     []string{".html", ".htm", ".xhtml"},
	block:    [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// vueLang is a Vue component: HTML whose template carries JavaScript
// expressions in mustaches and in the values of :attr, @attr, #attr and v-
// directives.
var vueLang = &Language{
	name:     "vue",
	embed:    htmlEmbeds,
	hyphen:   true,
	markup:   true,
	mustache: true,
	vue:      true,
	exts:     []string{".vue"},
	block:    [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// svelteLang is a Svelte component: HTML whose template carries single-brace
// {expr} interpolations, attribute expressions (disabled={loading}), and
// {#if}/{:else}/{/if}/{@html} control blocks.
var svelteLang = &Language{
	name:   "svelte",
	embed:  htmlEmbeds,
	hyphen: true,
	markup: true,
	svelte: true,
	exts:   []string{".svelte"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

var cssLang = &Language{
	name:     "css",
	hyphen:   true,
	docBlock: true,
	keySep:   ':',
	vars:     true,
	literals: litCSS,
	exts:     []string{".css", ".scss", ".sass", ".less"},
	lineCmt:  []string{"//"},
	block:    [2]string{"/*", "*/"},
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "charset font-face keyframes mixin namespace supports media import page container counter-style property layer scope starting-style view-transition position-try",
}

var xmlLang = &Language{
	name:   "xml",
	exts:   []string{".xml", ".plist", ".svg", ".xsd", ".xsl", ".rss", ".csproj", ".xaml"},
	markup: true,
	hyphen: true,
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// astroEmbeds lists Astro's frontmatter (--- ... --- TypeScript) and script/style regions.
var astroEmbeds = []embedRule{
	{Open: "---", Close: "---", Lang: typescriptLang, LineFence: true},
	{
		Open: "<script", Close: "</script", Lang: typescriptLang, Attr: "lang",
		ByAttr: map[string]*Language{
			"ts": typescriptLang, "tsx": typescriptJSX, "mts": typescriptLang,
			"cts": typescriptLang, "jsx": javascriptLang, "js": javascriptLang,
		},
	},
	{
		Open: "<style", Close: "</style", Lang: cssLang, Attr: "lang",
		ByAttr: map[string]*Language{
			"scss": cssLang, "sass": cssLang, "less": cssLang, "styl": cssLang,
		},
	},
}

// astroLang is an Astro component: TypeScript frontmatter fenced by --- lines,
// HTML markup with single-brace {expr} TypeScript expressions, and <script>/<style> blocks.
var astroLang = &Language{
	name:   "astro",
	embed:  astroEmbeds,
	hyphen: true,
	markup: true,
	exts:   []string{".astro"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// jinjaExprLang scans expressions and control tags inside Jinja2/Nunjucks/Twig templates.
var jinjaExprLang = &Language{
	name: "jinja-expr",
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "and as autoescape block call context do elif else endautoescape endblock endcall endfilter endfor endif endmacro endraw endset endtrans endwith extends filter for from if ignore import in is macro missing namespace not only or pluralize raw recursive scoped self set super trans with without",
	consts:   "none None null loop",
	bools:    "true false True False",
	hints:    true,
}

var jinjaEmbeds = []embedRule{
	{Open: "{#-", Close: "#}", Lang: nil},
	{Open: "{#", Close: "#}", Lang: nil},
	{Open: "{%-", Close: "%}", Lang: jinjaExprLang},
	{Open: "{%", Close: "%}", Lang: jinjaExprLang},
	{Open: "{{-", Close: "}}", Lang: jinjaExprLang},
	{Open: "{{", Close: "}}", Lang: jinjaExprLang},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

// jinjaLang is Jinja2, Django, Ansible, Nunjucks, and PHP Twig HTML templates.
var jinjaLang = &Language{
	name:   "jinja",
	embed:  jinjaEmbeds,
	hyphen: true,
	markup: true,
	exts:   []string{".jinja", ".jinja2", ".j2", ".njk", ".twig"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// handlebarsExprLang scans expressions and block helpers inside Handlebars/Mustache tags.
var handlebarsExprLang = &Language{
	name:     "handlebars-expr",
	atPrefix: atDecorator,
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "as each else if in let log lookup partial unless with",
	consts:   "null undefined this",
	bools:    "true false",
	hints:    true,
}

var handlebarsEmbeds = []embedRule{
	{Open: "{{!--", Close: "--}}", Lang: nil},
	{Open: "{{!", Close: "}}", Lang: nil},
	{Open: "{{{~", Close: "}}}", Lang: handlebarsExprLang},
	{Open: "{{{", Close: "}}}", Lang: handlebarsExprLang},
	{Open: "{{~", Close: "}}", Lang: handlebarsExprLang},
	{Open: "{{", Close: "}}", Lang: handlebarsExprLang},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

// handlebarsLang is Handlebars and Mustache HTML templates.
var handlebarsLang = &Language{
	name:   "handlebars",
	embed:  handlebarsEmbeds,
	hyphen: true,
	markup: true,
	exts:   []string{".hbs", ".handlebars", ".mustache"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

var erbEmbeds = []embedRule{
	{Open: "<%#", Close: "%>", Lang: nil},
	{Open: "<%==", Close: "%>", Lang: rubyLang},
	{Open: "<%=", Close: "%>", Lang: rubyLang},
	{Open: "<%-", Close: "%>", Lang: rubyLang},
	{Open: "<%", Close: "%>", Lang: rubyLang},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

var erbLang = &Language{
	name:   "erb",
	embed:  erbEmbeds,
	hyphen: true,
	markup: true,
	exts:   []string{".erb"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

var ejsEmbeds = []embedRule{
	{Open: "<%#", Close: "%>", Lang: nil},
	{Open: "<%=", Close: "%>", Lang: javascriptLang},
	{Open: "<%-", Close: "%>", Lang: javascriptLang},
	{Open: "<%_", Close: "%>", Lang: javascriptLang},
	{Open: "<%", Close: "%>", Lang: javascriptLang},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

var ejsLang = &Language{
	name:   "ejs",
	embed:  ejsEmbeds,
	hyphen: true,
	markup: true,
	exts:   []string{".ejs"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}

// liquidExprLang scans tags and filters inside Shopify/Jekyll/Eleventy Liquid templates.
var liquidExprLang = &Language{
	name: "liquid-expr",
	strings: []stringRule{
		{Quote: '"', Escape: '\\'},
		{Quote: '\'', Escape: '\\'},
	},
	keywords: "and as assign break by capture case comment contains continue cycle decrement echo else elsif endcapture endcase endcomment endform endfor endif endpaginate endraw endtablerow endunless for form if in include increment layout limit liquid offset or paginate raw render reversed section sections tablerow unless when with",
	consts:   "nil empty blank",
	bools:    "true false",
	hints:    true,
}

var liquidEmbeds = []embedRule{
	{Open: "{%-", Close: "%}", Lang: liquidExprLang},
	{Open: "{%", Close: "%}", Lang: liquidExprLang},
	{Open: "{{-", Close: "}}", Lang: liquidExprLang},
	{Open: "{{", Close: "}}", Lang: liquidExprLang},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

// liquidLang is Shopify, Jekyll, and Eleventy Liquid HTML templates.
var liquidLang = &Language{
	name:   "liquid",
	embed:  liquidEmbeds,
	hyphen: true,
	markup: true,
	exts:   []string{".liquid"},
	block:  [2]string{"<!--", "-->"},
	strings: []stringRule{
		{Quote: '"', MultiLine: true},
		{Quote: '\'', MultiLine: true},
	},
}
