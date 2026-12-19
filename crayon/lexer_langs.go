package crayon

// This file holds dedicated line scanners and language-specific helper
// classification for line-oriented config/query languages. Keeping these
// scanners separate keeps the hot generic loop small while giving each
// language the positional rules its syntax actually uses.

func equalFoldASCIIWord(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if lowerASCII(s[i]) != lower[i] {
			return false
		}
	}
	return true
}

func trimBounds(src string, start, end int) (int, int) {
	for start < end && (src[start] == ' ' || src[start] == '\t') {
		start++
	}
	for end > start && (src[end-1] == ' ' || src[end-1] == '\t' || src[end-1] == '\r') {
		end--
	}
	return start, end
}

// lineSpecialLang scans languages with dedicated single-line scanners. It is
// called at the top of lineJSPrepared for start == 0 and returns handled=false
// for languages that use the generic tokenizer.
func (l *Language) lineSpecialLang(dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState, bool) {
	switch l {
	case gomodLang:
		return lineGoMod(dst, src, maxEmit), 0, true
	case gitcommitLang:
		return lineGitCommit(dst, src, st, maxEmit)
	case sshconfigLang:
		return lineSSHConfig(dst, src, maxEmit), 0, true
	case caddyLang:
		return lineCaddy(l, dst, src, maxEmit), 0, true
	case ninjaLang:
		return lineNinja(dst, src, maxEmit), 0, true
	case iniLang, editorconfigLang:
		return lineINI(dst, src, maxEmit), 0, true
	case justLang:
		return lineJustSpecial(dst, src, maxEmit)
	case nushellLang:
		if len(src) >= 2 && src[0] == '#' && src[1] == '!' {
			return emitCold(dst, 0, len(src), Directive, maxEmit), st, true
		}
	case typstLang:
		return lineTypstSpecial(l, dst, src, st, maxEmit)
	case nginxLang:
		return lineNginx(l, dst, src, maxEmit), 0, true
	case elmLang:
		if st == 0 {
			if out, ok := lineElm(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case moveLang:
		if st == 0 {
			if out, ok := lineMove(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case promqlLang:
		if st == 0 {
			if out, ok := linePromQL(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case protoLang:
		if st == 0 {
			if out, ok := lineProto(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case mermaidLang:
		if st == 0 {
			return lineMermaid(dst, src, maxEmit), 0, true
		}
	case powershellLang:
		if st == 0 {
			if out, ok := linePowerShell(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case schemeLang, racketLang:
		if st == 0 {
			if out, ok := lineLispSimple(l, dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case clojureLang:
		if st == 0 {
			first := 0
			for first < len(src) && isSpaceByte(src[first]) {
				first++
			}
			if first+1 < len(src) && src[first] == '#' && src[first+1] == '!' {
				return emitCold(dst, first, len(src), Comment, maxEmit), 0, true
			}
		}
	case cudaLang:
		if st == 0 {
			if out, ok := lineCuda(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case fsharpLang:
		if st == 0 {
			if out, ok := lineFSharp(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case luaLang:
		if st == 0 {
			if out, ok := lineLua(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case tclLang:
		if st == 0 {
			if out, ok := lineTcl(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case rubyLang:
		if st == 0 {
			if out, ok := lineRuby(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case perlLang:
		if st&^(stateExpr|stateHeredoc) == 0 {
			if out, ok := linePerl(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	case adaLang:
		if st == 0 {
			if out, ok := lineAda(dst, src, maxEmit); ok {
				return out, 0, true
			}
		}
	}
	return dst, st, false
}

// ---- go.mod ----

func isGoModVersion(tok string) bool {
	if tok == "" {
		return false
	}
	if tok[0] == 'v' && len(tok) > 1 && isDigit(tok[1]) {
		return true
	}
	if isDigit(tok[0]) && (len(tok) == 1 || isDigit(tok[1]) || tok[1] == '.') {
		return true
	}
	if len(tok) > 2 && tok[0] == 'g' && tok[1] == 'o' && isDigit(tok[2]) {
		return true
	}
	return false
}

func goModKeyword(w string) bool {
	switch w {
	case "module", "go", "toolchain", "require", "exclude", "replace", "retract", "use", "tool":
		return true
	}
	return false
}

func lineGoMod(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	i := 0
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			return dst
		}
		if c == '(' || c == ')' || c == '[' || c == ']' || c == ',' {
			i++
			continue
		}
		if c == '=' && i+1 < n && src[i+1] == '>' {
			dst = emitCold(dst, i, i+2, Operator, maxEmit)
			i += 2
			continue
		}
		start := i
		for i < n && src[i] != ' ' && src[i] != '\t' && src[i] != '\r' && src[i] != '(' && src[i] != ')' &&
			src[i] != '[' && src[i] != ']' && src[i] != ',' &&
			(src[i] != '/' || i+1 >= n || src[i+1] != '/') && (src[i] != '=' || i+1 >= n || src[i+1] != '>') {
			i++
		}
		if i == start {
			i++
			continue
		}
		tok := src[start:i]
		cls := Plain
		switch {
		case goModKeyword(tok):
			cls = Keyword
		case isGoModVersion(tok):
			cls = String
		}
		if cls != Plain {
			dst = emitCold(dst, start, i, cls, maxEmit)
		}
	}
	return dst
}

// ---- git commit messages ----

func lineGitCommit(dst []Span, src string, st scanState, maxEmit int) ([]Span, scanState, bool) {
	seen := st&stateExpr != 0
	n := len(src)
	i := 0
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] == '\r' {
		if seen {
			return dst, stateExpr, true
		}
		return dst, 0, true
	}
	if src[i] == '#' {
		dst = emitCold(dst, i, n, Comment, maxEmit)
		if seen {
			return dst, stateExpr, true
		}
		return dst, 0, true
	}
	if seen {
		// Body lines stay plain.
		return dst, stateExpr, true
	}
	end := n
	for end > i && (src[end-1] == ' ' || src[end-1] == '\t' || src[end-1] == '\r') {
		end--
	}
	// Conventional commit prefix: type(scope)!: subject
	j := i
	for j < end && isASCIILetter(src[j]) {
		j++
	}
	if j > i {
		typeEnd := j
		scopeStart, scopeEnd, bang, colon := -1, -1, -1, -1
		if j < end && src[j] == '(' {
			scopeStart = j + 1
			k := scopeStart
			for k < end && src[k] != ')' {
				k++
			}
			if k < end {
				scopeEnd = k
				j = k + 1
			}
		}
		if j < end && src[j] == '!' {
			bang = j
			j++
		}
		if j < end && src[j] == ':' {
			colon = j
		}
		if colon >= 0 && (colon+1 == end || src[colon+1] == ' ') {
			dst = emitCold(dst, i, typeEnd, Keyword, maxEmit)
			if scopeStart >= 0 {
				dst = emitCold(dst, typeEnd, typeEnd+1, Punct, maxEmit)
				if scopeEnd > scopeStart {
					dst = emitCold(dst, scopeStart, scopeEnd, Type, maxEmit)
				}
				dst = emitCold(dst, scopeEnd, scopeEnd+1, Punct, maxEmit)
			}
			if bang >= 0 {
				dst = emitCold(dst, bang, bang+1, Operator, maxEmit)
			}
			dst = emitCold(dst, colon, colon+1, Punct, maxEmit)
			rest := colon + 1
			for rest < end && src[rest] == ' ' {
				rest++
			}
			if rest < end {
				dst = emitCold(dst, rest, end, Heading, maxEmit)
			}
			return dst, stateExpr, true
		}
	}
	dst = emitCold(dst, i, end, Heading, maxEmit)
	return dst, stateExpr, true
}

// ---- ssh_config ----

func sshKeywordToken(tok string) bool {
	switch {
	case equalFoldASCIIWord(tok, "addkeystoagent"), equalFoldASCIIWord(tok, "allowgroups"),
		equalFoldASCIIWord(tok, "allowusers"), equalFoldASCIIWord(tok, "authorizedkeysfile"),
		equalFoldASCIIWord(tok, "compression"), equalFoldASCIIWord(tok, "controlmaster"),
		equalFoldASCIIWord(tok, "controlpath"), equalFoldASCIIWord(tok, "controlpersist"),
		equalFoldASCIIWord(tok, "denygroups"), equalFoldASCIIWord(tok, "denyusers"),
		equalFoldASCIIWord(tok, "dynamicforward"), equalFoldASCIIWord(tok, "forwardagent"),
		equalFoldASCIIWord(tok, "hostname"), equalFoldASCIIWord(tok, "identitiesonly"),
		equalFoldASCIIWord(tok, "identityfile"), equalFoldASCIIWord(tok, "include"),
		equalFoldASCIIWord(tok, "listenaddress"), equalFoldASCIIWord(tok, "localforward"),
		equalFoldASCIIWord(tok, "logingracetime"), equalFoldASCIIWord(tok, "maxauthtries"),
		equalFoldASCIIWord(tok, "passwordauthentication"), equalFoldASCIIWord(tok, "permitrootlogin"),
		equalFoldASCIIWord(tok, "port"), equalFoldASCIIWord(tok, "proxycommand"),
		equalFoldASCIIWord(tok, "proxyjump"), equalFoldASCIIWord(tok, "pubkeyauthentication"),
		equalFoldASCIIWord(tok, "remoteforward"), equalFoldASCIIWord(tok, "serveralivecountmax"),
		equalFoldASCIIWord(tok, "serveraliveinterval"), equalFoldASCIIWord(tok, "stricthostkeychecking"),
		equalFoldASCIIWord(tok, "subsystem"), equalFoldASCIIWord(tok, "user"),
		equalFoldASCIIWord(tok, "userknownhostsfile"), equalFoldASCIIWord(tok, "x11forwarding"):
		return true
	}
	return false
}

func lineSSHConfig(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	i := 0
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] == '\r' {
		return dst
	}
	if src[i] == '#' {
		return emitCold(dst, i, n, Comment, maxEmit)
	}
	// Locate a trailing comment: '#' at token start or after whitespace.
	cmt := -1
	for j := i; j < n; j++ {
		if src[j] == '#' && (j == i || isSpaceByte(src[j-1])) {
			cmt = j
			break
		}
	}
	contentEnd := n
	if cmt >= 0 {
		contentEnd = cmt
	}
	for contentEnd > i && (src[contentEnd-1] == ' ' || src[contentEnd-1] == '\t' || src[contentEnd-1] == '\r') {
		contentEnd--
	}
	if i >= contentEnd {
		if cmt >= 0 {
			return emitCold(dst, cmt, n, Comment, maxEmit)
		}
		return dst
	}
	wEnd := i
	for wEnd < contentEnd && !isSpaceByte(src[wEnd]) {
		wEnd++
	}
	first := src[i:wEnd]
	isHost := equalFoldASCIIWord(first, "host")
	isMatch := equalFoldASCIIWord(first, "match")
	if isHost || isMatch {
		dst = emitCold(dst, i, wEnd, Type, maxEmit)
	} else if sshKeywordToken(first) {
		dst = emitCold(dst, i, wEnd, Keyword, maxEmit)
	}
	vStart := wEnd
	for vStart < contentEnd && isSpaceByte(src[vStart]) {
		vStart++
	}
	if isHost {
		for j := vStart; j < contentEnd; {
			for j < contentEnd && isSpaceByte(src[j]) {
				j++
			}
			if j >= contentEnd {
				break
			}
			k := j
			for k < contentEnd && !isSpaceByte(src[k]) {
				k++
			}
			dst = emitCold(dst, j, k, Tag, maxEmit)
			j = k
		}
	} else if vStart < contentEnd {
		tokEnd := vStart
		for tokEnd < contentEnd && !isSpaceByte(src[tokEnd]) {
			tokEnd++
		}
		firstVal := src[vStart:tokEnd]
		switch {
		case isMatch:
			dst = emitCold(dst, vStart, contentEnd, String, maxEmit)
		case equalFoldASCIIWord(firstVal, "yes") || equalFoldASCIIWord(firstVal, "no") ||
			equalFoldASCIIWord(firstVal, "true") || equalFoldASCIIWord(firstVal, "false"):
			if tokEnd == contentEnd {
				dst = emitCold(dst, vStart, contentEnd, Boolean, maxEmit)
			} else {
				dst = emitCold(dst, vStart, contentEnd, String, maxEmit)
			}
		default:
			allDigits := true
			for k := vStart; k < contentEnd; k++ {
				if !isDigit(src[k]) {
					allDigits = false
					break
				}
			}
			if allDigits {
				dst = emitCold(dst, vStart, contentEnd, Number, maxEmit)
			} else {
				dst = emitCold(dst, vStart, contentEnd, String, maxEmit)
			}
		}
	}
	if cmt >= 0 {
		dst = emitCold(dst, cmt, n, Comment, maxEmit)
	}
	return dst
}

// ---- Caddyfile ----

func lineCaddy(l *Language, dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	i := 0
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] == '\r' {
		return dst
	}
	if src[i] == '#' {
		return emitCold(dst, i, n, Comment, maxEmit)
	}
	cmt := -1
	inQuote := byte(0)
	for j := i; j < n; j++ {
		c := src[j]
		if inQuote != 0 {
			if c == '\\' && inQuote == '"' && j+1 < n {
				j++
			} else if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '`' {
			inQuote = c
			continue
		}
		if c == '#' && (j == i || isSpaceByte(src[j-1])) {
			cmt = j
			break
		}
	}
	contentEnd := n
	if cmt >= 0 {
		contentEnd = cmt
	}
	for contentEnd > i && (src[contentEnd-1] == ' ' || src[contentEnd-1] == '\t' || src[contentEnd-1] == '\r') {
		contentEnd--
	}
	if i >= contentEnd {
		if cmt >= 0 {
			return emitCold(dst, cmt, n, Comment, maxEmit)
		}
		return dst
	}
	if src[i] == '}' || src[i] == '{' {
		return emitCold(dst, i, i+1, Punct, maxEmit)
	}
	tokEnd := i
	for tokEnd < contentEnd && !isSpaceByte(src[tokEnd]) && src[tokEnd] != '{' {
		tokEnd++
	}
	tok := src[i:tokEnd]
	cls := Plain
	if c2, ok := l.prepared().lookupWord(tok); ok && c2 == Keyword {
		cls = Keyword
	}
	if cls == Keyword {
		dst = emitCold(dst, i, tokEnd, Keyword, maxEmit)
		// Remaining arguments are deliberately opaque/plain, except a block '{'.
		for j := tokEnd; j < contentEnd; j++ {
			if src[j] == '{' {
				dst = emitCold(dst, j, j+1, Punct, maxEmit)
			}
		}
	} else {
		// Site address line: the address before '{' is one String token.
		addrEnd := contentEnd
		brace := -1
		for j := i; j < contentEnd; j++ {
			if src[j] == '{' {
				addrEnd = j
				brace = j
				break
			}
		}
		for addrEnd > i && isSpaceByte(src[addrEnd-1]) {
			addrEnd--
		}
		dst = emitCold(dst, i, addrEnd, String, maxEmit)
		if brace >= 0 {
			dst = emitCold(dst, brace, brace+1, Punct, maxEmit)
		}
	}
	if cmt >= 0 {
		dst = emitCold(dst, cmt, n, Comment, maxEmit)
	}
	return dst
}

// ---- Ninja ----

func ninjaKeyword(w string) bool {
	switch w {
	case "build", "default", "dyndep", "include", "phony", "pool", "rule", "subninja":
		return true
	}
	return false
}

func emitNinjaChunk(dst []Span, src string, start, end, maxEmit int, cls Class) []Span {
	if start >= end {
		return dst
	}
	seg := start
	for i := start; i < end; {
		if src[i] != '$' {
			i++
			continue
		}
		if seg < i {
			dst = emitCold(dst, seg, i, cls, maxEmit)
		}
		dst = emitCold(dst, i, i+1, Operator, maxEmit)
		j := i + 1
		if j < end && src[j] == '$' {
			dst = emitCold(dst, j, j+1, Constant, maxEmit)
			j++
		} else if j < end && isIdentStart(src[j]) {
			k := j + 1
			for k < end && (isIdentCont(src[k]) || src[k] == '-' || src[k] == '_') {
				k++
			}
			dst = emitCold(dst, j, k, Constant, maxEmit)
			j = k
		} else if j < end {
			// Escaped char ($ , $:, $ ) stays plain.
			j++
		}
		i = j
		seg = j
	}
	if seg < end {
		dst = emitCold(dst, seg, end, cls, maxEmit)
	}
	return dst
}

func lineNinja(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	i := 0
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] == '\r' {
		return dst
	}
	if src[i] == '#' {
		return emitCold(dst, i, n, Comment, maxEmit)
	}
	cmt := -1
	for j := i; j < n; j++ {
		if src[j] == '#' && (j == 0 || src[j-1] != '$') {
			cmt = j
			break
		}
	}
	end := n
	if cmt >= 0 {
		end = cmt
	}
	for end > i && (src[end-1] == ' ' || src[end-1] == '\t' || src[end-1] == '\r') {
		end--
	}
	if i >= end {
		if cmt >= 0 {
			dst = emitCold(dst, cmt, n, Comment, maxEmit)
		}
		return dst
	}
	// First word.
	wEnd := i
	for wEnd < end && !isSpaceByte(src[wEnd]) && src[wEnd] != '=' && src[wEnd] != ':' {
		wEnd++
	}
	first := src[i:wEnd]
	if ninjaKeyword(first) {
		dst = emitCold(dst, i, wEnd, Keyword, maxEmit)
		j := wEnd
		for j < end && isSpaceByte(src[j]) {
			j++
		}
		switch first {
		case "rule", "pool":
			if j < end {
				k := j
				for k < end && !isSpaceByte(src[k]) {
					k++
				}
				dst = emitCold(dst, j, k, Function, maxEmit)
				j = k
			}
		case "include", "subninja":
			if j < end {
				dst = emitNinjaChunk(dst, src, j, end, maxEmit, String)
			}
			j = end
		default:
			// build/default/phony/dyndep: paths String, rule name after ':'
			seenColon := false
			for j < end {
				for j < end && isSpaceByte(src[j]) {
					j++
				}
				if j >= end {
					break
				}
				if src[j] == ':' {
					dst = emitCold(dst, j, j+1, Punct, maxEmit)
					j++
					seenColon = true
					continue
				}
				if src[j] == '|' {
					k := j
					for k < end && src[k] == '|' {
						k++
					}
					dst = emitCold(dst, j, k, Operator, maxEmit)
					j = k
					continue
				}
				k := j
				for k < end && !isSpaceByte(src[k]) && src[k] != ':' && src[k] != '|' {
					k++
				}
				cls := String
				if seenColon {
					cls = Function
					seenColon = false
				}
				dst = emitNinjaChunk(dst, src, j, k, maxEmit, cls)
				j = k
			}
			j = end
		}
		if j < end {
			dst = emitNinjaChunk(dst, src, j, end, maxEmit, String)
		}
	} else {
		// Binding or continuation line: LHS Constant before '=', RHS String.
		eq := -1
		for j := i; j < end; j++ {
			if src[j] == '=' {
				eq = j
				break
			}
		}
		if eq >= 0 {
			lstart, lend := trimBounds(src, i, eq)
			dst = emitCold(dst, lstart, lend, Constant, maxEmit)
			dst = emitCold(dst, eq, eq+1, Operator, maxEmit)
			rstart := eq + 1
			for rstart < end && isSpaceByte(src[rstart]) {
				rstart++
			}
			// Emit RHS chunks split around '$' expansions.
			j := rstart
			for j < end {
				for j < end && isSpaceByte(src[j]) {
					j++
				}
				if j >= end {
					break
				}
				k := j
				for k < end && !isSpaceByte(src[k]) {
					k++
				}
				dst = emitNinjaChunk(dst, src, j, k, maxEmit, String)
				j = k
			}
		} else {
			// Continuation or bare token list.
			dst = emitNinjaChunk(dst, src, i, end, maxEmit, String)
		}
	}
	if cmt >= 0 {
		dst = emitCold(dst, cmt, n, Comment, maxEmit)
	}
	return dst
}

// ---- INI / EditorConfig ----

func lineINI(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	i := 0
	for i < n && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	if i >= n || src[i] == '\r' {
		return dst
	}
	if src[i] == '#' || src[i] == ';' {
		return emitCold(dst, i, n, Comment, maxEmit)
	}
	if src[i] == '[' {
		if closeRel := indexByteFrom(src, i+1, ']'); closeRel >= 0 {
			closeAt := closeRel
			s0, s1 := trimBounds(src, i+1, closeAt)
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			if s1 > s0 {
				dst = emitCold(dst, s0, s1, Type, maxEmit)
			}
			dst = emitCold(dst, closeAt, closeAt+1, Punct, maxEmit)
			// Trailing comment after section.
			j := closeAt + 1
			for j < n && (src[j] == ' ' || src[j] == '\t' || src[j] == '\r') {
				j++
			}
			if j < n && (src[j] == '#' || src[j] == ';') {
				dst = emitCold(dst, j, n, Comment, maxEmit)
			}
			return dst
		}
	}
	eq := -1
	for j := i; j < n; j++ {
		if src[j] == '=' || src[j] == ':' {
			eq = j
			break
		}
	}
	if eq < 0 {
		return dst
	}
	s0, s1 := trimBounds(src, i, eq)
	if s1 > s0 {
		dst = emitCold(dst, s0, s1, Key, maxEmit)
	}
	dst = emitCold(dst, eq, eq+1, Operator, maxEmit)
	// Values stay plain; only a trailing comment is highlighted.
	vstart := eq + 1
	for j := vstart; j < n; j++ {
		if (src[j] == '#' || src[j] == ';') && (j == vstart || isSpaceByte(src[j-1])) {
			dst = emitCold(dst, j, n, Comment, maxEmit)
			break
		}
	}
	return dst
}

func indexByteFrom(src string, from int, c byte) int {
	for i := from; i < len(src); i++ {
		if src[i] == c {
			return i
		}
	}
	return -1
}

// ---- Just ----

func lineJustSpecial(dst []Span, src string, maxEmit int) ([]Span, scanState, bool) {
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, 0, false
	}
	if first > 0 {
		// Recipe body: suppress shell operators such as --; highlight comments,
		// quoted strings, and {{ interpolation }} delimiters only.
		i := first
		for i < n {
			c := src[i]
			if c == '#' && (i == first || isSpaceByte(src[i-1])) {
				dst = emitCold(dst, i, n, Comment, maxEmit)
				break
			}
			if c == '{' && i+1 < n && src[i+1] == '{' {
				dst = emitCold(dst, i, i+2, Operator, maxEmit)
				closeRel := indexStringFrom(src, i+2, "}}")
				if closeRel < 0 {
					break
				}
				dst = emitCold(dst, closeRel, closeRel+2, Operator, maxEmit)
				i = closeRel + 2
				continue
			}
			if c == '"' || c == '\'' {
				end := i + 1
				for end < n {
					if src[end] == '\\' && end+1 < n {
						end += 2
						continue
					}
					if src[end] == c {
						end++
						break
					}
					end++
				}
				dst = emitCold(dst, i, end, String, maxEmit)
				i = end
				continue
			}
			i++
		}
		return dst, 0, true
	}
	// Recipe header detection at column zero: name [params...]: deps
	wEnd := first
	for wEnd < n && (isIdentCont(src[wEnd]) || src[wEnd] == '-') {
		wEnd++
	}
	if wEnd == first || isDigit(src[first]) {
		return dst, 0, false
	}
	name := src[first:wEnd]
	switch name {
	case "alias", "else", "export", "if", "import", "mod", "set", "unexport":
		return dst, 0, false
	}
	j := wEnd
	for j < n && isSpaceByte(src[j]) {
		j++
	}
	if j < n && (src[j] == '=' || (src[j] == ':' && j+1 < n && src[j+1] == '=')) {
		return dst, 0, false
	}
	colon := -1
	inQuote := byte(0)
	for k := j; k < n; k++ {
		c := src[k]
		if inQuote != 0 {
			if c == '\\' && inQuote == '"' && k+1 < n {
				k++
			} else if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			continue
		}
		if c == '#' {
			break
		}
		if c == ':' {
			if k+1 < n && src[k+1] == '=' {
				return dst, 0, false
			}
			colon = k
			break
		}
	}
	if colon < 0 {
		return dst, 0, false
	}
	dst = emitCold(dst, first, wEnd, Function, maxEmit)
	dst = emitCold(dst, colon, colon+1, Punct, maxEmit)
	// Comment on header line.
	for k := colon + 1; k < n; k++ {
		if src[k] == '#' && (k == 0 || isSpaceByte(src[k-1])) {
			dst = emitCold(dst, k, n, Comment, maxEmit)
			break
		}
	}
	return dst, 0, true
}

func indexStringFrom(src string, from int, sub string) int {
	if sub == "" {
		return from
	}
	for i := from; i+len(sub) <= len(src); i++ {
		if src[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// ---- language-local line scanners ----

func lineElm(dst []Span, src string, maxEmit int) ([]Span, bool) {
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, true
	}
	if first+1 < n && src[first] == '-' && src[first+1] == '-' {
		return emitCold(dst, first, n, Comment, maxEmit), true
	}
	if strIndex(src, "{-") >= 0 || strIndexByte(src, '"') >= 0 || strIndexByte(src, '\'') >= 0 {
		return dst, false
	}
	p := elmLang.prepared()
	i := 0
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '-' && i+1 < n && src[i+1] == '-' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			break
		}
		if c == '-' && i+1 < n && isDigit(src[i+1]) {
			end := scanNumber(src, i+1, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			qualified := false
			for end+1 < n && src[end] == '.' && isIdentStart(src[end+1]) {
				qualified = true
				end = scanIdent(src, end+1, false, 0)
			}
			word := src[i:end]
			cls := Plain
			if qualified {
				cls = Function
			} else if wc, ok := p.lookupWord(word); ok {
				cls = wc
			} else if word[0] >= 'A' && word[0] <= 'Z' {
				cls = Type
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if c == ':' || c == '=' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			continue
		}
		if c == '-' && i+1 < n && src[i+1] == '>' {
			dst = emitCold(dst, i, i+2, Operator, maxEmit)
			i += 2
			continue
		}
		if c == '(' || c == ')' || c == ',' || c == '[' || c == ']' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		i++
	}
	return dst, true
}

func lineMove(dst []Span, src string, maxEmit int) ([]Span, bool) {
	if strIndex(src, "/*") >= 0 || strIndexByte(src, '"') >= 0 || strIndexByte(src, '\'') >= 0 {
		return dst, false
	}
	p := moveLang.prepared()
	n := len(src)
	i := 0
	wantFunName := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			break
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			word := src[i:end]
			cls := Plain
			if wc, ok := p.lookupWord(word); ok {
				cls = wc
			} else if wantFunName {
				cls = Function
				wantFunName = false
			} else if !movePlainWord(word) {
				cls = Plain
			}
			if word == "fun" {
				wantFunName = true
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		i++
	}
	return dst, true
}

func movePlainWord(word string) bool {
	switch word {
	case "public", "fun", "let", "mut", "entry", "acquires", "has", "key", "store",
		"copy", "drop", "abort", "assert", "spec", "native", "friend", "actor",
		"script", "const", "use", "as", "if", "else", "while", "loop", "return",
		"break", "continue", "struct", "enum":
		return true
	}
	return false
}

func promqlLabelKey(src string, end int) bool {
	n := len(src)
	j := end
	for j < n && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if j >= n {
		return false
	}
	if src[j] == '=' {
		return true
	}
	return src[j] == '!' && j+1 < n && (src[j+1] == '=' || src[j+1] == '~')
}

func linePromQL(dst []Span, src string, maxEmit int) ([]Span, bool) {
	n := len(src)
	p := promqlLang.prepared()
	i := 0
	braceDepth := 0
	groupDepth := 0
	groupPending := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '#' {
			break
		}
		if c == '"' || c == '\'' || c == '`' {
			q := c
			j := i + 1
			for j < n && src[j] != q {
				if src[j] == '\\' && q != '`' && j+1 < n {
					j += 2
					continue
				}
				j++
			}
			if j < n {
				j++
			}
			dst = emitCold(dst, i, j, String, maxEmit)
			i = j
			continue
		}
		if c == '{' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			braceDepth++
			i++
			continue
		}
		if c == '}' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			if braceDepth > 0 {
				braceDepth--
			}
			i++
			continue
		}
		if c == '(' {
			if groupPending {
				groupDepth++
				groupPending = false
			} else if groupDepth > 0 {
				groupDepth++
			}
			i++
			continue
		}
		if c == ')' {
			if groupDepth > 0 {
				groupDepth--
			}
			i++
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			for end < n && isASCIILetter(src[end]) {
				end++
			}
			i = end
			continue
		}
		if isIdentStart(c) {
			end := i + 1
			for end < n {
				if isIdentCont(src[end]) {
					end++
					continue
				}
				if src[end] == ':' && end+1 < n && (isIdentStart(src[end+1]) || isDigit(src[end+1])) {
					end++
					continue
				}
				break
			}
			word := src[i:end]
			var cls Class
			if groupDepth > 0 {
				cls = Property
			} else if braceDepth > 0 && promqlLabelKey(src, end) {
				cls = Property
			} else if wc, ok := p.lookupWord(word); ok {
				cls = wc
			} else {
				cls = Function
			}
			if groupDepth == 0 && (word == "by" || word == "without" || word == "on" ||
				word == "ignoring" || word == "group_left" || word == "group_right") {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '(' {
					groupPending = true
				}
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		i++
	}
	return dst, true
}

func protoDeclWord(word string) bool {
	switch word {
	case "message", "service", "enum", "oneof", "extend", "rpc":
		return true
	}
	return false
}

func lineProto(dst []Span, src string, maxEmit int) ([]Span, bool) {
	if strIndex(src, "/*") >= 0 {
		return dst, false
	}
	p := protoLang.prepared()
	n := len(src)
	i := 0
	firstTok := true
	expectDecl := false
	fieldTypeNext := false
	inPackage := false
	syntaxLine := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			break
		}
		if c == '"' || c == '\'' {
			q := c
			j := i + 1
			for j < n && src[j] != q {
				if src[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				j++
			}
			if j < n {
				j++
			}
			if !syntaxLine {
				dst = emitCold(dst, i, j, String, maxEmit)
			}
			firstTok = false
			i = j
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			word := src[i:end]
			cls := Plain
			if inPackage {
				cls = Type
			} else if expectDecl {
				cls = Type
				expectDecl = false
			} else if wc, ok := p.lookupWord(word); ok {
				cls = wc
				if firstTok && word == "package" {
					inPackage = true
				}
				if firstTok && word == "syntax" {
					syntaxLine = true
				}
				if protoDeclWord(word) {
					expectDecl = true
				}
				if word == "repeated" || word == "optional" || word == "required" {
					fieldTypeNext = true
				}
			} else if fieldTypeNext && word[0] >= 'A' && word[0] <= 'Z' {
				cls = Type
			} else if firstTok && word[0] >= 'A' && word[0] <= 'Z' {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j >= n || src[j] != '=' {
					cls = Type
				}
			}
			if fieldTypeNext && !protoDeclWord(word) && word != "repeated" && word != "optional" && word != "required" {
				fieldTypeNext = false
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			firstTok = false
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '{' || c == '}' || c == '(' || c == ')' || c == '[' || c == ']' || c == '<' || c == '>' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			continue
		}
		if c == ';' {
			inPackage = false
			syntaxLine = false
			firstTok = true
			i++
			continue
		}
		i++
	}
	return dst, true
}

func lineMermaid(dst []Span, src string, maxEmit int) []Span {
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first+1 < n && src[first] == '%' && src[first+1] == '%' {
		return emitCold(dst, first, n, Comment, maxEmit)
	}
	p := mermaidLang.prepared()
	i := 0
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '%' && i+1 < n && src[i+1] == '%' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			break
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, true, 0)
			word := src[i:end]
			cls := Plain
			switch word {
			case "sequenceDiagram", "participant", "Note":
				cls = Keyword
			default:
				if wc, ok := p.lookupWord(word); ok {
					cls = wc
				}
			}
			if cls == Plain {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && (src[j] == '[' || src[j] == '-' || src[j] == '=' || src[j] == '<' || src[j] == '>') {
					cls = Key
				}
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if c == ':' || c == '[' || c == ']' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if c == '-' || c == '=' || c == '<' || c == '>' {
			j := i + 1
			for j < n && (src[j] == '-' || src[j] == '=' || src[j] == '<' || src[j] == '>') {
				j++
			}
			dst = emitCold(dst, i, j, Operator, maxEmit)
			i = j
			continue
		}
		if c == '"' || c == '\'' {
			q := c
			j := i + 1
			for j < n && src[j] != q {
				j++
			}
			if j < n {
				j++
			}
			i = j
			continue
		}
		if c == '|' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			continue
		}
		i++
	}
	return dst
}

func linePowerShell(dst []Span, src string, maxEmit int) ([]Span, bool) {
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, true
	}
	if strIndex(src, "<#") >= 0 || strIndex(src, "#>") >= 0 || strIndexByte(src, '"') >= 0 {
		return dst, false
	}
	p := powershellLang.prepared()
	i := 0
	expectType := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '#' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			break
		}
		if c == '\'' {
			j := i + 1
			for j < n {
				if src[j] == '\'' {
					if j+1 < n && src[j+1] == '\'' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			dst = emitCold(dst, i, j, String, maxEmit)
			i = j
			continue
		}
		if c == '$' {
			j := i + 1
			if j < n && (src[j] == '?' || src[j] == '$' || src[j] == '^') {
				j++
			} else if j < n && (isIdentStart(src[j]) || src[j] == '_') {
				j = scanIdent(src, j, false, 0)
			}
			word := src[i:j]
			switch {
			case equalFoldASCIIWord(word, "$true"), equalFoldASCIIWord(word, "$false"):
				dst = emitCold(dst, i, j, Boolean, maxEmit)
			case equalFoldASCIIWord(word, "$null"):
				dst = emitCold(dst, i, j, Constant, maxEmit)
			default:
				if j > i+1 {
					dst = emitCold(dst, i, j, Constant, maxEmit)
				}
			}
			i = j
			continue
		}
		if c == '[' {
			if i == 0 || (!isIdentCont(src[i-1]) && src[i-1] != ')' && src[i-1] != ']' && src[i-1] != '$') {
				depth := 0
				closeAt := -1
				for j := i; j < n; j++ {
					if src[j] == '[' {
						depth++
					} else if src[j] == ']' {
						depth--
						if depth == 0 {
							closeAt = j
							break
						}
					}
				}
				if closeAt > i+1 {
					expectType = false
					j := i + 1
					for j < closeAt {
						ch := src[j]
						if isIdentStart(ch) {
							e := scanIdent(src, j, false, 0)
							if e > closeAt {
								e = closeAt
							}
							dst = emitCold(dst, j, e, Type, maxEmit)
							j = e
							continue
						}
						if ch == '(' {
							pd := 0
							for j < closeAt {
								if src[j] == '(' {
									pd++
								} else if src[j] == ')' {
									pd--
									if pd == 0 {
										j++
										break
									}
								}
								j++
							}
							continue
						}
						j++
					}
					i = closeAt + 1
					continue
				}
			}
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, true, 0)
			word := src[i:end]
			if expectType {
				dst = emitCold(dst, i, end, Type, maxEmit)
				expectType = false
				i = end
				continue
			}
			if hasHyphenByte(word) && isASCIILetter(word[0]) {
				dst = emitCold(dst, i, end, Function, maxEmit)
				i = end
				continue
			}
			if i > 0 && src[i-1] == '.' && (i < 2 || (isIdentCont(src[i-2]) || src[i-2] == ')' || src[i-2] == ']')) {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '(' {
					dst = emitCold(dst, i, end, Function, maxEmit)
				} else {
					dst = emitCold(dst, i, end, Property, maxEmit)
				}
				i = end
				continue
			}
			if i > 1 && src[i-1] == ':' && src[i-2] == ':' {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '(' {
					dst = emitCold(dst, i, end, Function, maxEmit)
				}
				i = end
				continue
			}
			if wc, ok := p.lookupWord(word); ok {
				dst = emitCold(dst, i, end, wc, maxEmit)
				if wc == Keyword && equalFoldASCIIWord(word, "class") {
					expectType = true
				}
			}
			i = end
			continue
		}
		if c == '-' {
			j := i + 1
			if j < n && isASCIILetter(src[j]) {
				k := j
				for k < n && isIdentCont(src[k]) {
					k++
				}
				if isPSOperator(src[j:k]) {
					dst = emitCold(dst, j, k, Operator, maxEmit)
				} else {
					dst = emitCold(dst, i, j, Operator, maxEmit)
					dst = emitCold(dst, j, k, Property, maxEmit)
				}
				i = k
				continue
			}
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '(' || c == ')' || c == '{' || c == '}' || c == ']' || c == ',' || c == ';' || c == '.' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if isOp(c) {
			j := i + 1
			for j < n && isOp(src[j]) {
				j++
			}
			dst = emitCold(dst, i, j, Operator, maxEmit)
			i = j
			continue
		}
		i++
	}
	return dst, true
}

func lineLispSimple(l *Language, dst []Span, src string, maxEmit int) ([]Span, bool) {
	if strIndexByte(src, ';') >= 0 || strIndexByte(src, '"') >= 0 || strIndexByte(src, '#') >= 0 || strIndexByte(src, '|') >= 0 {
		return dst, false
	}
	p := l.prepared()
	n := len(src)
	i := 0
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '(' || c == ')' || c == '[' || c == ']' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		start := i
		for i < n && !isSpaceByte(src[i]) && src[i] != '(' && src[i] != ')' && src[i] != '[' && src[i] != ']' {
			i++
		}
		word := src[start:i]
		cls := Plain
		if wc, ok := p.lookupWord(word); ok {
			cls = wc
		} else {
			k := start
			for k > 0 && (src[k-1] == ' ' || src[k-1] == '\t') {
				k--
			}
			if k > 0 && src[k-1] == '(' && (k < 2 || src[k-2] != '(') {
				cls = Function
			}
		}
		if cls != Plain {
			dst = emitCold(dst, start, i, cls, maxEmit)
		}
	}
	return dst, true
}

func lineCuda(dst []Span, src string, maxEmit int) ([]Span, bool) {
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, true
	}
	if src[first] == '#' || strIndex(src, "//") >= 0 || strIndex(src, "/*") >= 0 ||
		strIndexByte(src, '"') >= 0 || strIndexByte(src, '\'') >= 0 {
		return dst, false
	}
	p := cudaLang.prepared()
	typeLine := false
	if isIdentStart(src[first]) {
		e := scanIdent(src, first, false, 0)
		typeLine = src[first:e] == "dim3"
	}
	i := 0
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			word := src[i:end]
			cls := Plain
			if wc, ok := p.lookupWord(word); ok {
				cls = wc
			} else {
				if i > 0 && src[i-1] == '.' && (i < 2 || isIdentCont(src[i-2]) || src[i-2] == ')' || src[i-2] == ']') {
					cls = Property
				} else if !typeLine && (end < n && (src[end] == '(' || src[end] == '<')) {
					cls = Function
				}
				if cls == Plain && word[0] >= 'A' && word[0] <= 'Z' {
					cls = Type
				}
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '(' || c == ')' || c == '{' || c == '}' || c == '[' || c == ']' ||
			c == ';' || c == ',' || c == '.' {
			i++
			continue
		}
		if isOp(c) {
			j := i + 1
			for j < n && isOp(src[j]) {
				j++
			}
			dst = emitCold(dst, i, j, Operator, maxEmit)
			i = j
			continue
		}
		i++
	}
	return dst, true
}

func lineFSharp(dst []Span, src string, maxEmit int) ([]Span, bool) {
	if strIndex(src, "//") >= 0 || strIndex(src, "(*") >= 0 || strIndex(src, `"""`) >= 0 ||
		strIndexByte(src, '\'') >= 0 {
		return dst, false
	}
	p := fsharpLang.prepared()
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first >= n || src[first] == '\r' {
		return dst, true
	}
	i := 0
	wantLetName := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '"' {
			j := i + 1
			for j < n && src[j] != '"' {
				if src[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				j++
			}
			if j < n {
				j++
			}
			dst = emitCold(dst, i, j, String, maxEmit)
			i = j
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			word := src[i:end]
			cls := Plain
			if wc, ok := p.lookupWord(word); ok {
				cls = wc
				if cls == Builtin {
					cls = Function
				}
			} else if wantLetName && word != "rec" && word != "mutable" && word != "inline" &&
				word != "private" && word != "internal" && word != "static" && word != "member" {
				cls = Function
				wantLetName = false
			} else {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && isDigit(src[j]) {
					cls = Function
				}
			}
			if word == "let" {
				wantLetName = true
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '(' || c == ')' || c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ';' || c == '.' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if isOp(c) {
			j := i + 1
			for j < n && isOp(src[j]) {
				j++
			}
			dst = emitCold(dst, i, j, Operator, maxEmit)
			i = j
			continue
		}
		i++
	}
	return dst, true
}

func luaAllCaps(word string) bool {
	if len(word) < 2 {
		return false
	}
	for i := 0; i < len(word); i++ {
		c := word[i]
		if (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

func lineLua(dst []Span, src string, maxEmit int) ([]Span, bool) {
	if strIndex(src, "--") >= 0 || strIndex(src, "[[") >= 0 || strIndex(src, "]]") >= 0 ||
		strIndexByte(src, '"') >= 0 || strIndexByte(src, '\'') >= 0 ||
		strIndexByte(src, '[') >= 0 || strIndexByte(src, ']') >= 0 {
		return dst, false
	}
	p := luaLang.prepared()
	n := len(src)
	i := 0
	braceDepth := 0
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			word := src[i:end]
			cls := Plain
			if wc, ok := p.lookupWord(word); ok {
				cls = wc
			} else if i > 0 && src[i-1] == '.' && (i < 2 || src[i-2] != '.') {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '(' {
					cls = Function
				} else {
					cls = Property
				}
			} else if i > 0 && src[i-1] == ':' {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '(' {
					cls = Function
				} else {
					cls = Property
				}
			} else if word == "self" {
				cls = Builtin
			} else if luaAllCaps(word) {
				cls = Constant
			} else if word[0] >= 'A' && word[0] <= 'Z' {
				cls = Plain
			} else {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '(' {
					cls = Function
				} else if braceDepth > 0 && j < n && src[j] == '=' && (j+1 >= n || src[j+1] != '=') {
					cls = Property
				}
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '{' || c == '}' {
			dst = emitCold(dst, i, i+1, Type, maxEmit)
			if c == '{' {
				braceDepth++
			} else if braceDepth > 0 {
				braceDepth--
			}
			i++
			continue
		}
		if c == '#' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			i++
			continue
		}
		if c == '(' || c == ')' || c == ',' || c == ';' || c == '.' || c == ':' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if isOp(c) {
			j := i + 1
			for j < n && isOp(src[j]) {
				j++
			}
			dst = emitCold(dst, i, j, Operator, maxEmit)
			i = j
			continue
		}
		i++
	}
	return dst, true
}

func lineTcl(dst []Span, src string, maxEmit int) ([]Span, bool) {
	first := 0
	for first < len(src) && isSpaceByte(src[first]) {
		first++
	}
	if first >= len(src) || src[first] == '\r' || src[first] == '#' || strIndexByte(src, '\\') >= 0 {
		return dst, false
	}
	if strIndexByte(src, '{') >= 0 && strIndexByte(src, '}') < 0 {
		return dst, false
	}
	p := tclLang.prepared()
	n := len(src)
	i := 0
	bracketDepth := 0
	cmdStart := true
	afterProc := false
	procPending := false
	procParams := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '"' {
			j := i + 1
			seg := i
			for j < n && src[j] != '"' {
				if src[j] == '[' {
					if seg < j {
						dst = emitCold(dst, seg, j, String, maxEmit)
					}
					dst = emitCold(dst, j, j+1, Operator, maxEmit)
					j++
					segStart := j
					for j < n && src[j] != ']' {
						ch := src[j]
						if ch == ' ' || ch == '\t' {
							j++
							continue
						}
						if isDigit(ch) {
							e := scanNumber(src, j, 0, false)
							dst = emitCold(dst, j, e, Number, maxEmit)
							j = e
							continue
						}
						if isIdentStart(ch) {
							e := scanIdent(src, j, false, 0)
							dst = emitCold(dst, j, e, Function, maxEmit)
							j = e
							continue
						}
						j++
					}
					_ = segStart
					if j < n {
						dst = emitCold(dst, j, j+1, Operator, maxEmit)
						j++
					}
					seg = j
					continue
				}
				j++
			}
			if seg < n {
				end := j
				if end < n {
					end++
				}
				if seg < end {
					dst = emitCold(dst, seg, end, String, maxEmit)
				}
				i = end
			} else {
				i = j
			}
			continue
		}
		if c == '$' {
			j := i + 1
			if j < n && src[j] == '{' {
				if k := strIndexByte(src[j+1:], '}'); k >= 0 {
					j = j + 1 + k + 1
				} else {
					j = n
				}
			} else {
				for j < n && (isIdentCont(src[j]) || src[j] == ':') {
					j++
				}
			}
			i = j
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			for end+1 < n && src[end] == ':' && src[end+1] == ':' {
				e := scanIdent(src, end+2, false, 0)
				if e == end+2 {
					break
				}
				end = e
			}
			word := src[i:end]
			cls := Plain
			if afterProc {
				cls = Function
				afterProc = false
				procPending = true
			} else if procParams {
				cls = Plain
			} else if wc, ok := p.lookupWord(word); ok {
				cls = wc
				if word == "proc" {
					afterProc = true
				}
			} else if word == "expr" || bracketDepth > 0 || cmdStart {
				cls = Function
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			cmdStart = false
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '{' || c == '}' || c == '(' || c == ')' || c == ',' || c == ';' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			switch c {
			case '{':
				if procPending {
					procParams = true
					procPending = false
				}
				cmdStart = true
				afterProc = false
			case '}':
				procParams = false
			case ';':
				cmdStart = true
				afterProc = false
			}
			i++
			continue
		}
		if c == '[' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			bracketDepth++
			cmdStart = true
			afterProc = false
			i++
			continue
		}
		if c == ']' {
			dst = emitCold(dst, i, i+1, Operator, maxEmit)
			if bracketDepth > 0 {
				bracketDepth--
			}
			i++
			continue
		}
		if isOp(c) {
			j := i + 1
			for j < n && isOp(src[j]) {
				j++
			}
			dst = emitCold(dst, i, j, Operator, maxEmit)
			i = j
			continue
		}
		i++
	}
	return dst, true
}

func lineRuby(dst []Span, src string, maxEmit int) ([]Span, bool) {
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first >= n || src[first] == '\r' || src[first] == '#' || src[first] == '=' {
		return dst, false
	}
	if strIndexByte(src, '#') >= 0 || strIndexByte(src, '\'') >= 0 ||
		strIndexByte(src, '`') >= 0 || strIndex(src, "#{") >= 0 {
		return dst, false
	}
	if strIndex(src, "<<~") >= 0 || strIndex(src, "<<-") >= 0 {
		return dst, false
	}
	for i := 0; i+1 < n; i++ {
		if src[i] == '<' && src[i+1] == '<' && i+2 < n && src[i+2] >= 'A' && src[i+2] <= 'Z' {
			return dst, false
		}
	}
	for i := 0; i+1 < n; i++ {
		if src[i] == '/' && src[i+1] != '/' {
			return dst, false
		}
	}
	p := rubyLang.prepared()
	i := 0
	inDefParams := false
	expectDefName := false
	defParenPending := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '"' {
			j := i + 1
			for j < n && src[j] != '"' {
				if src[j] == '\\' && j+1 < n {
					j += 2
					continue
				}
				j++
			}
			if j < n {
				j++
			}
			dst = emitCold(dst, i, j, String, maxEmit)
			i = j
			continue
		}
		if c == '@' {
			j := i + 1
			if j < n && src[j] == '@' {
				j++
			}
			if j < n && isIdentStart(src[j]) {
				j = scanIdent(src, j, false, 0)
			}
			dst = emitCold(dst, i, j, Property, maxEmit)
			i = j
			continue
		}
		if c == '$' {
			j := i + 1
			if j < n && isIdentStart(src[j]) {
				j = scanIdent(src, j, false, 0)
			}
			i = j
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			if end < n && (src[end] == '?' || src[end] == '!') && (end+1 >= n || src[end+1] != '=') {
				end++
			}
			word := src[i:end]
			cls := Plain
			if expectDefName {
				cls = Function
				expectDefName = false
				defParenPending = true
			} else if inDefParams {
				cls = Plain
			} else if wc, ok := p.lookupWord(word); ok {
				cls = wc
			} else if i > 0 && src[i-1] == '.' && (i < 2 || src[i-2] != '.') {
				cls = Function
			} else if word[0] >= 'A' && word[0] <= 'Z' {
				cls = Type
			} else {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j < n && src[j] == '(' {
					cls = Function
				}
			}
			if word == "def" {
				expectDefName = true
				defParenPending = false
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, rubyLang.literals, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == ':' {
			if i+1 < n && src[i+1] == ':' {
				i += 2
				continue
			}
			if i+1 < n && isIdentStart(src[i+1]) {
				j := scanIdent(src, i+1, false, 0)
				dst = emitCold(dst, i, j, String, maxEmit)
				i = j
				continue
			}
			i++
			continue
		}
		if c == '(' {
			if defParenPending {
				inDefParams = true
				defParenPending = false
			}
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if c == ')' {
			inDefParams = false
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if c == '[' || c == ']' || c == '{' || c == '}' || c == ',' || c == ';' || c == '.' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if isOp(c) {
			j := i + 1
			for j < n && isOp(src[j]) && src[j] != ':' {
				j++
			}
			if j == i+1 && src[i] == '=' {
				dst = emitCold(dst, i, j, Operator, maxEmit)
			}
			i = j
			continue
		}
		i++
	}
	return dst, true
}

func perlSimpleLine(src string) bool {
	if strIndexByte(src, '"') >= 0 || strIndexByte(src, '\'') >= 0 ||
		strIndexByte(src, '`') >= 0 || strIndexByte(src, '#') >= 0 ||
		strIndex(src, "<<") >= 0 {
		return false
	}
	// Allow // defined-or but defer regex literals with a lone slash.
	for i := 0; i < len(src); i++ {
		if src[i] != '/' {
			continue
		}
		if i+1 < len(src) && src[i+1] == '/' {
			i++
			continue
		}
		return false
	}
	return true
}

func linePerl(dst []Span, src string, maxEmit int) ([]Span, bool) {
	n := len(src)
	first := 0
	for first < n && isSpaceByte(src[first]) {
		first++
	}
	if first >= n || src[first] == '\r' || src[first] == '#' || src[first] == '=' {
		return dst, false
	}
	if !perlSimpleLine(src) {
		return dst, false
	}
	p := perlLang.prepared()
	i := 0
	useNext := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '$' || c == '@' || c == '%' || c == '&' || c == '*' {
			j := i + 1
			if j < n && isIdentStart(src[j]) {
				j = scanIdent(src, j, false, 0)
				if src[i] == '@' && j == i+2 && src[i+1] == '_' {
					dst = emitCold(dst, i+1, j, Builtin, maxEmit)
					i = j
					continue
				}
			}
			if j > i+1 {
				dst = emitCold(dst, i, j, Constant, maxEmit)
			}
			i = j
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			word := src[i:end]
			var cls Class
			if wc, ok := p.lookupWord(word); ok {
				cls = wc
			} else if useNext {
				cls = Type
				useNext = false
			} else {
				j := end
				for j < n && (src[j] == ' ' || src[j] == '\t') {
					j++
				}
				if j+1 < n && src[j] == '=' && src[j+1] == '>' {
					cls = String
				} else if i > 0 && src[i-1] == '{' && end < n && src[end] == '}' {
					cls = String
				} else if word[0] >= 'A' && word[0] <= 'Z' {
					cls = Type
				} else {
					cls = Function
				}
			}
			if word == "use" || word == "require" {
				useNext = true
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, perlLang.literals, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == '/' && i+1 < n && src[i+1] == '/' {
			dst = emitCold(dst, i, i+2, Operator, maxEmit)
			i += 2
			continue
		}
		if c == '(' || c == ')' || c == '{' || c == '}' || c == '[' || c == ']' ||
			c == ',' || c == ';' || c == '.' {
			dst = emitCold(dst, i, i+1, Punct, maxEmit)
			i++
			continue
		}
		if isOp(c) {
			j := i + 1
			for j < n && isOp(src[j]) {
				j++
			}
			dst = emitCold(dst, i, j, Operator, maxEmit)
			i = j
			continue
		}
		i++
	}
	return dst, true
}

func lineAda(dst []Span, src string, maxEmit int) ([]Span, bool) {
	p := adaLang.prepared()
	n := len(src)
	i := 0
	inWith := false
	expectFunc := false
	for i < n {
		c := src[i]
		if c == ' ' || c == '\t' || c == '\r' {
			i++
			continue
		}
		if c == '-' && i+1 < n && src[i+1] == '-' {
			dst = emitCold(dst, i, n, Comment, maxEmit)
			break
		}
		if c == '"' {
			j := i + 1
			for j < n {
				if src[j] == '"' {
					if j+1 < n && src[j+1] == '"' {
						j += 2
						continue
					}
					j++
					break
				}
				j++
			}
			dst = emitCold(dst, i, j, String, maxEmit)
			i = j
			continue
		}
		if isIdentStart(c) {
			end := scanIdent(src, i, false, 0)
			if expectFunc {
				dst = emitCold(dst, i, end, Function, maxEmit)
				expectFunc = false
				i = end
				continue
			}
			if inWith {
				for end+1 < n && src[end] == '.' && isIdentStart(src[end+1]) {
					end = scanIdent(src, end+1, false, 0)
				}
				dst = emitCold(dst, i, end, Type, maxEmit)
				i = end
				continue
			}
			word := src[i:end]
			cls := Plain
			if wc, ok := p.lookupWord(word); ok {
				cls = wc
				if equalFoldASCIIWord(word, "with") {
					inWith = true
				}
				if equalFoldASCIIWord(word, "procedure") || equalFoldASCIIWord(word, "function") {
					expectFunc = true
				}
			}
			if cls != Plain {
				dst = emitCold(dst, i, end, cls, maxEmit)
			}
			i = end
			continue
		}
		if isDigit(c) {
			end := scanNumber(src, i, 0, false)
			dst = emitCold(dst, i, end, Number, maxEmit)
			i = end
			continue
		}
		if c == ';' {
			inWith = false
			i++
			continue
		}
		i++
	}
	return dst, true
}

// ---- shared classification helpers ----

func hasHyphenByte(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] == '-' {
			return true
		}
	}
	return false
}

func gnCallable(w string) bool {
	switch w {
	case "action", "action_foreach", "assert", "copy", "declare_args", "defined",
		"executable", "foreach", "forward_variables_from", "group", "loadable_module",
		"not_needed", "pool", "print", "rust_library", "rust_proc_macro",
		"set_default_toolchain", "set_defaults", "shared_library", "source_set",
		"static_library", "target", "template", "tool", "toolchain":
		return true
	}
	return false
}

func tclCommandPos(src string, start, first int) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k == 0 || k == first {
		return true
	}
	c := src[k-1]
	if c == '[' && k >= 2 && src[k-2] == '\\' {
		return false
	}
	switch c {
	case ';', '[':
		return true
	}
	return false
}

func tclCommandPosAllowBrace(src string, start, first int) bool {
	if tclCommandPos(src, start, first) {
		return true
	}
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k > 0 && src[k-1] == '{' {
		if k >= 2 && src[k-2] == '\\' {
			return false
		}
		return tclBlockBrace(src, k-1)
	}
	return false
}

func capnpFieldName(src string, end int) bool {
	j := end
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	return j < len(src) && (src[j] == '@' || src[j] == ':')
}

func classifyForth(word string) Class {
	switch word {
	case "dup", "drop", "swap", "over", "rot", "nip", "tuck", "pick", "roll",
		"2dup", "2drop", "2swap", "2over", "2rot", "+", "-", "*", "/", "mod",
		"abs", "negate", "min", "max", "and", "or", "xor", "invert", "lshift",
		"rshift", "1+", "1-", "2*", "2/", "=", "<>", "<", ">", "0=", "0<", "0>",
		"depth", "cell", "cells", "char", "chars", "align", "aligned", "here":
		return Operator
	case "if", "else", "then", "begin", "until", "again", "while", "repeat",
		"do", "loop", "does", "create", "variable", "constant", "value", "to",
		"is", "defer", "recurse", "exit", "leave", "unloop", "case", "of",
		"endof", "endcase", "include", "require", "immediate", "postpone",
		"compile-only", "allot", ":", ";", "literal":
		return Keyword
	case "true", "false":
		return Boolean
	}
	return Function
}

func erlangAttrWord(w string) bool {
	switch w {
	case "module", "behaviour", "behavior", "export", "export_type", "import",
		"define", "record", "spec", "type", "opaque", "callback", "include",
		"include_lib", "compile", "vsn", "ifdef", "ifndef", "else", "endif", "undef":
		return true
	}
	return false
}

func classifyErlang(src string, start, end, first int) Class {
	word := src[start:end]
	if start == first+1 && src[first] == '-' && erlangAttrWord(word) {
		return Keyword
	}
	if word[0] == '_' {
		if len(word) > 1 && word[1] >= 'A' && word[1] <= 'Z' {
			return Comment
		}
		return Plain
	}
	if word[0] >= 'A' && word[0] <= 'Z' {
		return Plain
	}
	j := end
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if j < len(src) && src[j] == ':' {
		return Type
	}
	if end+1 < len(src) && src[end] == '/' && isDigit(src[end+1]) {
		return Function
	}
	if j < len(src) && src[j] == '(' {
		return Function
	}
	if erlangModuleArg(src, start) {
		return Type
	}
	if erlangRecordField(src, start) || erlangFieldAssign(src, start, end) {
		return Property
	}
	return String
}

func erlangModuleArg(src string, start int) bool {
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k == 0 || src[k-1] != '(' {
		return false
	}
	return prevWordIs(src, k-1, "module") || prevWordIs(src, k-1, "behaviour") ||
		prevWordIs(src, k-1, "behavior") || prevWordIs(src, k-1, "record")
}

func erlangRecordField(src string, start int) bool {
	j := start
	for j > 0 && isSpaceByte(src[j-1]) {
		j--
	}
	// Field inside #{...} record literal/update.
	prev := j
	if prev == 0 || (src[prev-1] != '{' && src[prev-1] != ',') {
		return false
	}
	// Find the enclosing '{' and look for '#' + record name before it.
	brace := start
	depth := 0
	for brace > 0 {
		c := src[brace-1]
		if c == '}' {
			depth++
		} else if c == '{' {
			if depth == 0 {
				break
			}
			depth--
		}
		brace--
	}
	if brace <= 0 || src[brace-1] != '{' {
		return false
	}
	k := brace - 1
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	nameEnd := k
	for k > 0 && isIdentCont(src[k-1]) {
		k--
	}
	if k == nameEnd {
		return false
	}
	return k > 0 && src[k-1] == '#'
}

func classifyPromQL(src string, start, end int) Class {
	n := len(src)
	j := end
	for j < n && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if start > 0 && isDigit(src[start-1]) {
		return Plain // duration unit after a number (5m)
	}
	if j < n {
		if src[j] == '=' && (j+1 >= n || src[j+1] != '=') {
			return Property
		}
		if src[j] == '!' && j+1 < n && (src[j+1] == '=' || src[j+1] == '~') {
			return Property
		}
		if src[j] == ',' || src[j] == ')' {
			if promqlGroupingList(src, start) {
				return Property
			}
		}
	}
	return Function
}

func promqlGroupingList(src string, start int) bool {
	k := start
	for k > 0 {
		for k > 0 && isSpaceByte(src[k-1]) {
			k--
		}
		if k > 0 && (src[k-1] == ',' || src[k-1] == '(') {
			if src[k-1] == '(' {
				break
			}
			k--
			for k > 0 && (isIdentCont(src[k-1]) || isSpaceByte(src[k-1])) {
				k--
			}
			if k > 0 && src[k-1] == '(' {
				break
			}
			continue
		}
		break
	}
	if k == 0 || src[k-1] != '(' {
		return false
	}
	open := k - 1
	for open > 0 && isSpaceByte(src[open-1]) {
		open--
	}
	wEnd := open
	for open > 0 && isIdentCont(src[open-1]) {
		open--
	}
	w := src[open:wEnd]
	switch w {
	case "by", "without", "on", "ignoring", "group_left", "group_right":
		return true
	}
	return false
}

func classifyPuppet(src string, start, end int) Class {
	word := src[start:end]
	n := len(src)
	j := end
	for j < n && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if j+1 < n && src[j] == '=' && src[j+1] == '>' {
		return Property
	}
	if j < n && src[j] == '{' {
		return Type
	}
	if prevWordIs(src, start, "class") || prevWordIs(src, start, "define") ||
		prevWordIs(src, start, "node") {
		return Type
	}
	if prevSigIs(src, start, "::") {
		return Type
	}
	_ = word
	return Plain
}

func erlangFieldAssign(src string, start, end int) bool {
	j := end
	for j < len(src) && (src[j] == ' ' || src[j] == '\t') {
		j++
	}
	if j >= len(src) || src[j] != '=' {
		return false
	}
	if j+1 < len(src) && (src[j+1] == '=' || src[j+1] == '>') {
		return false
	}
	k := start
	for k > 0 && isSpaceByte(src[k-1]) {
		k--
	}
	if k == 0 {
		return false
	}
	return src[k-1] == '{' || src[k-1] == ','
}
