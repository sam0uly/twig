package crayon

// Soft keywords (async, get, of, set, static, as, accessor) live in jsContextual.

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
	name:     "javascript",
	extFiles: ".js .jsx .mjs .cjs",
	words: "await break case catch class const continue debugger default delete do else export " +
		"extends finally for from function if import in instanceof let new return " +
		"switch throw try typeof var void while with yield||null undefined NaN Infinity|" +
		"true false||this super",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet26,
	ctxRule:  ctxJs,
	fastScan: fsJS,
	literals: litJS,
	keySep:   ':',
	flags:    lfDocBlock | lfJSX | lfHints | lfRegex | lfNumSuffix,
}

var typescriptLang = &Language{
	name:     "typescript",
	extFiles: ".ts .mts .cts",
	words: "await break case catch class const continue debugger default delete do else export " +
		"extends finally for from function if import in instanceof let new return " +
		"switch throw try typeof var while with yield abstract assert declare enum " +
		"implements infer interface is keyof namespace out override private protected public " +
		"readonly satisfies type using|any bigint boolean never number object string symbol " +
		"unknown void Array Promise Record Partial|null undefined NaN Infinity|true false||this super",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet26,
	ctxRule:  ctxJs,
	fastScan: fsJS,
	literals: litJS,
	keySep:   ':',
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfHints | lfRegex | lfNumSuffix,
}

// typescriptJSX is TypeScript with JSX. It is a separate table because JSX
// changes what "<" means, and in plain TypeScript "<Foo>x" is a type assertion.
var typescriptJSX = &Language{
	name:     "tsx",
	extFiles: ".tsx",
	base:     typescriptLang,
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet26,
	ctxRule:  ctxJs,
	fastScan: fsJS,
	literals: litJS,
	keySep:   ':',
	atPrefix: atDecorator,
	flags:    lfDocBlock | lfJSX | lfHints | lfRegex | lfNumSuffix,
}

// phpLang highlights standalone PHP code. HTML-embedded PHP pages use phpPageLang.
//
// Note: Both phpLang and phpPageLang use name "php" so Lookup("php") and
// Markdown ```php fences scan bare PHP while Detect("index.php", "") and
// Lookup("phtml") scan HTML with <?php ... ?> embeds. Consequently Languages()
// returns two entries with Name() == "php".
var phpLang = &Language{
	name: "php",
	words: "abstract and as break callable case catch class clone const continue declare " +
		"default do echo else elseif empty enum extends final finally fn for foreach " +
		"function global goto if implements include include_once instanceof insteadof " +
		"interface isset list match namespace new or print private protected public readonly " +
		"require require_once return static switch throw trait try unset use var while xor " +
		"yield|int float string bool array object mixed void never self parent|null NULL|" +
		"true false TRUE FALSE",
	lineCmt:  cmtSlashHash,
	block:    blkC,
	strRule:  strSet27,
	literals: litPHP | litPrintf,
	heredoc:  hdPHP,
	flags:    lfVars | lfAttrs | lfHints,
}

// phpPageLang is a .php page: HTML that scaffolds PHP islands inside
// <?php ... ?> and short echo <?= ... ?> tags, plus <script>/<style> embeds.
var phpPageLang = &Language{
	name:     "php",
	extFiles: ".php .phtml",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embPHP,
	flags:    lfMarkup | lfHyphen,
}

// htmlEmbeds lists the <script> and <style> regions shared by HTML, Vue, and Svelte.
var htmlEmbeds = []embedRule{
	{
		Open: "<script", Close: "</script", Lang: javascriptLang, Attr: "lang",
		ByAttr: []attrLang{
			{"ts", typescriptLang},
			{"tsx", typescriptJSX},
			{"mts", typescriptLang},
			{"cts", typescriptLang},
			{"jsx", javascriptLang},
			{"js", javascriptLang},
		},
	},
	{
		Open: "<style", Close: "</style", Lang: cssLang, Attr: "lang",
		ByAttr: []attrLang{
			{"scss", scssLang}, {"sass", cssLang}, {"less", lessLang}, {"styl", cssLang},
		},
	},
}

// htmlLang is HTML. A name after "<" is a tag and a name inside a tag is an
// attribute, both straight from position, so the table carries no element or
// attribute word list: one would only leak into the prose between tags.
var htmlLang = &Language{
	name:     "html",
	extFiles: ".html .htm .xhtml",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embHtml,
	flags:    lfMarkup | lfHyphen | lfMustache,
}

// vueLang is a Vue component: HTML whose template carries JavaScript
// expressions in mustaches and in the values of :attr, @attr, #attr and v-
// directives.
var vueLang = &Language{
	name:     "vue",
	extFiles: ".vue",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embHtml,
	flags:    lfMarkup | lfHyphen | lfMustache | lfVue,
}

// svelteLang is a Svelte component: HTML whose template carries single-brace
// {expr} interpolations, attribute expressions (disabled={loading}), and
// {#if}/{:else}/{/if}/{@html} control blocks.
var svelteLang = &Language{
	name:     "svelte",
	extFiles: ".svelte",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embHtml,
	flags:    lfMarkup | lfHyphen | lfSvelte,
}

var cssLang = &Language{
	name:     "css",
	extFiles: ".css .sass",
	words: "charset font-face keyframes mixin namespace supports media import page container " +
		"counter-style property layer scope starting-style view-transition position-try",
	lineCmt:  cmtSlash,
	block:    blkC,
	strRule:  strSet3,
	fastScan: fsCSS,
	literals: litCSS,
	keySep:   ':',
	flags:    lfDocBlock | lfVars | lfHyphen,
}

var xmlLang = &Language{
	name:     "xml",
	extFiles: ".xml .plist .svg .xsd .xsl .rss .csproj .xaml",
	block:    blkHTML,
	strRule:  strSet17,
	flags:    lfMarkup | lfHyphen,
}

// astroEmbeds lists Astro's frontmatter (--- ... --- TypeScript) and script/style regions.
var astroEmbeds = []embedRule{
	{Open: "---", Close: "---", Lang: typescriptLang, LineFence: true},
	{
		Open: "<script", Close: "</script", Lang: typescriptLang, Attr: "lang",
		ByAttr: []attrLang{
			{"ts", typescriptLang},
			{"tsx", typescriptJSX},
			{"mts", typescriptLang},
			{"cts", typescriptLang},
			{"jsx", javascriptLang},
			{"js", javascriptLang},
		},
	},
	{
		Open: "<style", Close: "</style", Lang: cssLang, Attr: "lang",
		ByAttr: []attrLang{
			{"scss", scssLang}, {"sass", cssLang}, {"less", lessLang}, {"styl", cssLang},
		},
	},
}

// astroLang is an Astro component: TypeScript frontmatter fenced by --- lines,
// HTML markup with single-brace {expr} TypeScript expressions, and <script>/<style> blocks.
var astroLang = &Language{
	name:     "astro",
	extFiles: ".astro",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embAstro,
	flags:    lfMarkup | lfHyphen,
}

// jinjaExprLang scans expressions and control tags inside Jinja2/Nunjucks/Twig templates.
var jinjaExprLang = &Language{
	name: "jinja-expr",
	words: "and as autoescape block call context do elif else endautoescape endblock endcall " +
		"endfilter endfor endif endmacro endraw endset endtrans endwith extends filter for " +
		"from if ignore import in is macro missing namespace not only or pluralize raw " +
		"recursive scoped self set super trans with without||none None null loop|true false " +
		"True False",
	strRule: strSet3,
	flags:   lfHints,
}

var jinjaEmbeds = []embedRule{
	{Open: "{#-", Close: "#}", Lang: nil, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "{#", Close: "#}", Lang: nil, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "{%-", Close: "%}", Lang: jinjaExprLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "{%", Close: "%}", Lang: jinjaExprLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "{{-", Close: "}}", Lang: jinjaExprLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "{{", Close: "}}", Lang: jinjaExprLang, OpenClass: Keyword, CloseClass: Keyword},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

// jinjaLang is Jinja2, Django, Ansible, Nunjucks, and PHP Twig HTML templates.
var jinjaLang = &Language{
	name:     "jinja",
	extFiles: ".jinja .jinja2 .j2 .njk .twig",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embJinja,
	flags:    lfMarkup | lfHyphen,
}

// handlebarsExprLang scans expressions and block helpers inside Handlebars/Mustache tags.
var handlebarsExprLang = &Language{
	name:     "handlebars-expr",
	words:    "as each else if in let log lookup partial unless with||null undefined this|true false",
	strRule:  strSet3,
	atPrefix: atDecorator,
	flags:    lfHints,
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
	name:     "handlebars",
	extFiles: ".hbs .handlebars .mustache",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embHandlebars,
	flags:    lfMarkup | lfHyphen,
}

var erbEmbeds = []embedRule{
	{Open: "<%#", Close: "%>", Lang: nil, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%==", Close: "%>", Lang: rubyLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%=", Close: "%>", Lang: rubyLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%-", Close: "%>", Lang: rubyLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%", Close: "%>", Lang: rubyLang, OpenClass: Keyword, CloseClass: Keyword},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

var erbLang = &Language{
	name:     "erb",
	extFiles: ".erb",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embErb,
	flags:    lfMarkup | lfHyphen,
}

var ejsEmbeds = []embedRule{
	{Open: "<%#", Close: "%>", Lang: nil, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%=", Close: "%>", Lang: javascriptLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%-", Close: "%>", Lang: javascriptLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%_", Close: "%>", Lang: javascriptLang, OpenClass: Keyword, CloseClass: Keyword},
	{Open: "<%", Close: "%>", Lang: javascriptLang, OpenClass: Keyword, CloseClass: Keyword},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

var ejsLang = &Language{
	name:     "ejs",
	extFiles: ".ejs",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embEjs,
	flags:    lfMarkup | lfHyphen,
}

// liquidExprLang scans tags and filters inside Shopify/Jekyll/Eleventy Liquid templates.
var liquidExprLang = &Language{
	name: "liquid-expr",
	words: "and as assign break by capture case comment contains continue cycle decrement echo " +
		"else elsif endcapture endcase endcomment endform endfor endif endpaginate endraw " +
		"endtablerow endunless for form if in include increment layout limit liquid offset " +
		"or paginate raw render reversed section sections tablerow unless when with||nil " +
		"empty blank|true false",
	strRule: strSet3,
	flags:   lfHints,
}

var liquidEmbeds = []embedRule{
	{Open: "{%-", Close: "%}", Lang: liquidExprLang, OpenClass: Operator, CloseClass: Punct},
	{Open: "{%", Close: "%}", Lang: liquidExprLang, OpenClass: Operator, CloseClass: Punct},
	{Open: "{{-", Close: "}}", Lang: liquidExprLang, OpenClass: Operator, CloseClass: Punct},
	{Open: "{{", Close: "}}", Lang: liquidExprLang, OpenClass: Operator, CloseClass: Punct},
	htmlEmbeds[0],
	htmlEmbeds[1],
}

// liquidLang is Shopify, Jekyll, and Eleventy Liquid HTML templates.
var liquidLang = &Language{
	name:     "liquid",
	extFiles: ".liquid",
	block:    blkHTML,
	strRule:  strSet17,
	embed:    embLiquid,
	flags:    lfMarkup | lfHyphen,
}
