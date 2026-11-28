package doc

import (
	"unicode"
	"unicode/utf8"
)

// The doc lexer: a port of emmylua-analyzer-rust 0.25.1's LuaDocLexer
// (crates/emmylua_parser/src/lexer/lua_doc_lexer.rs) and of the parts of
// its text Reader it uses. The lexer reads one comment token at a time
// (reset), in a state the parser sets; the state survives a reset, which
// is how a type continues on the next "---" line.

// tk is a token kind, named as emmylua names its LuaTokenKind (the names
// are in the messages of syntax errors: "expected TkRightParen, but get
// TkColon").
type tk uint8

const (
	tkNone tk = iota
	tkEOF
	tkWhitespace
	tkEndOfLine
	tkShortComment
	tkLongComment
	tkShebang

	tkColon
	tkDot
	tkDots
	tkComma
	tkSemicolon
	tkLeftParen
	tkRightParen
	tkLeftBracket
	tkRightBracket
	tkLeftBrace
	tkRightBrace
	tkLt
	tkGt
	tkLe
	tkGe
	tkPlus
	tkMinus
	tkInt
	tkFloat
	tkString
	tkName
	tkTrue
	tkFalse
	tkNil
	tkIn
	tkAnd
	tkOr

	tkNormalStart
	tkLongCommentStart
	tkDocLongStart
	tkDocStart
	tkDocTriviaStart
	tkDocTrivia
	tkLongCommentEnd
	tkNonStdComment

	tkTagClass
	tkTagEnum
	tkTagInterface
	tkTagAlias
	tkTagModule
	tkTagField
	tkTagType
	tkTagParam
	tkTagReturn
	tkTagOverload
	tkTagGeneric
	tkTagSee
	tkTagDeprecated
	tkTagAsync
	tkTagCast
	tkTagOther
	tkTagVisibility
	tkTagReadonly
	tkTagDiagnostic
	tkTagMeta
	tkTagVersion
	tkTagAs
	tkTagNodiscard
	tkTagOperator
	tkTagMapping
	tkTagNamespace
	tkTagUsing
	tkTagSource
	tkTagReturnCast
	tkTagReturnOverload
	tkTagLanguage
	tkTagSchema
	tkCallGeneric

	tkDocOr
	tkDocAnd
	tkDocKeyOf
	tkDocExtends
	tkDocNew
	tkDocAs
	tkDocInfer
	tkDocConst
	tkDocElse
	tkDocContinue
	tkDocContinueOr
	tkDocDetail
	tkDocQuestion
	tkDocVisibility
	tkDocReadonly
	tkDocVersionNumber
	tkStringTemplateType
	tkDocMatch
	tkDocPath
	tkDocRegion
	tkDocEndRegion
	tkDocSeeContent
	tkDocAttributeUse
)

var tkNames = [...]string{
	tkNone: "None", tkEOF: "TkEof", tkWhitespace: "TkWhitespace",
	tkEndOfLine: "TkEndOfLine", tkShortComment: "TkShortComment",
	tkLongComment: "TkLongComment", tkShebang: "TkShebang",
	tkColon: "TkColon", tkDot: "TkDot", tkDots: "TkDots", tkComma: "TkComma",
	tkSemicolon: "TkSemicolon", tkLeftParen: "TkLeftParen",
	tkRightParen: "TkRightParen", tkLeftBracket: "TkLeftBracket",
	tkRightBracket: "TkRightBracket", tkLeftBrace: "TkLeftBrace",
	tkRightBrace: "TkRightBrace", tkLt: "TkLt", tkGt: "TkGt", tkLe: "TkLe",
	tkGe: "TkGe", tkPlus: "TkPlus", tkMinus: "TkMinus", tkInt: "TkInt",
	tkFloat: "TkFloat", tkString: "TkString", tkName: "TkName",
	tkTrue: "TkTrue", tkFalse: "TkFalse", tkNil: "TkNil", tkIn: "TkIn",
	tkAnd: "TkAnd", tkOr: "TkOr",
	tkNormalStart: "TkNormalStart", tkLongCommentStart: "TkLongCommentStart",
	tkDocLongStart: "TkDocLongStart", tkDocStart: "TkDocStart",
	tkDocTriviaStart: "TKDocTriviaStart", tkDocTrivia: "TkDocTrivia",
	tkLongCommentEnd: "TkLongCommentEnd", tkNonStdComment: "TKNonStdComment",
	tkTagClass: "TkTagClass", tkTagEnum: "TkTagEnum",
	tkTagInterface: "TkTagInterface", tkTagAlias: "TkTagAlias",
	tkTagModule: "TkTagModule", tkTagField: "TkTagField",
	tkTagType: "TkTagType", tkTagParam: "TkTagParam",
	tkTagReturn: "TkTagReturn", tkTagOverload: "TkTagOverload",
	tkTagGeneric: "TkTagGeneric", tkTagSee: "TkTagSee",
	tkTagDeprecated: "TkTagDeprecated", tkTagAsync: "TkTagAsync",
	tkTagCast: "TkTagCast", tkTagOther: "TkTagOther",
	tkTagVisibility: "TkTagVisibility", tkTagReadonly: "TkTagReadonly",
	tkTagDiagnostic: "TkTagDiagnostic", tkTagMeta: "TkTagMeta",
	tkTagVersion: "TkTagVersion", tkTagAs: "TkTagAs",
	tkTagNodiscard: "TkTagNodiscard", tkTagOperator: "TkTagOperator",
	tkTagMapping: "TkTagMapping", tkTagNamespace: "TkTagNamespace",
	tkTagUsing: "TkTagUsing", tkTagSource: "TkTagSource",
	tkTagReturnCast:     "TkTagReturnCast",
	tkTagReturnOverload: "TkTagReturnOverload", tkTagLanguage: "TkLanguage",
	tkTagSchema: "TKTagSchema", tkCallGeneric: "TkCallGeneric",
	tkDocOr: "TkDocOr", tkDocAnd: "TkDocAnd", tkDocKeyOf: "TkDocKeyOf",
	tkDocExtends: "TkDocExtends", tkDocNew: "TkDocNew", tkDocAs: "TkDocAs",
	tkDocInfer: "TkDocInfer", tkDocConst: "TkDocConst",
	tkDocElse: "TkDocElse", tkDocContinue: "TkDocContinue",
	tkDocContinueOr: "TkDocContinueOr", tkDocDetail: "TkDocDetail",
	tkDocQuestion: "TkDocQuestion", tkDocVisibility: "TkDocVisibility",
	tkDocReadonly: "TkDocReadonly", tkDocVersionNumber: "TkDocVersionNumber",
	tkStringTemplateType: "TkStringTemplateType", tkDocMatch: "TkDocMatch",
	tkDocPath: "TKDocPath", tkDocRegion: "TkDocRegion",
	tkDocEndRegion: "TkDocEndRegion", tkDocSeeContent: "TkDocSeeContent",
	tkDocAttributeUse: "TkDocAttributeUse",
}

func (k tk) String() string {
	if int(k) < len(tkNames) && tkNames[k] != "" {
		return tkNames[k]
	}
	return "None"
}

// lexState is the state of the doc lexer (LuaDocLexerState).
type lexState uint8

const (
	stInit lexState = iota
	stTag
	stNormal
	stFieldStart
	stDescription
	stLongDescription
	stTrivia
	stSee
	stVersion
	stSource
	stNormalDescription
	stCastExpr
	stAttributeUse
	stMapped
	stExtends
)

// eofChar is the Reader's end-of-text character, '\0': a NUL byte in a
// comment ends the reading of the comment, as it does in emmylua.
const eofChar = rune(0)

// reader reads the characters of src[start:end] (emmylua's Reader). Its
// buffer is the text of the token being read, from buf to cur.
type reader struct {
	src        []byte
	start, end int // the range read
	buf        int // start of the current token (current_buffer_byte_pos)
	pos        int // offset of the current character
	cur, next  rune
	curW       int
	nextPos    int // offset of next
	nextW      int
}

func newReader(src []byte, start, end int) reader {
	r := reader{src: src, start: start, end: end, buf: start, pos: start}
	r.cur, r.curW = r.decode(start)
	r.nextPos = start + r.curW
	r.next, r.nextW = r.decode(r.nextPos)
	return r
}

// decode returns the character at offset i and its width; at the end of
// the range eofChar. Invalid UTF-8 reads as one byte, utf8.RuneError.
func (r *reader) decode(i int) (rune, int) {
	if i >= r.end {
		return eofChar, 0
	}
	if b := r.src[i]; b < utf8.RuneSelf {
		return rune(b), 1
	}
	c, w := utf8.DecodeRune(r.src[i:r.end])
	return c, w
}

func (r *reader) bump() {
	if r.cur == eofChar {
		return
	}
	r.pos = r.nextPos
	r.cur, r.curW = r.next, r.nextW
	r.nextPos = r.pos + r.curW
	r.next, r.nextW = r.decode(r.nextPos)
}

func (r *reader) resetBuff()          { r.buf = r.pos }
func (r *reader) isEOF() bool         { return r.cur == eofChar }
func (r *reader) isStartOfLine() bool { return r.buf == r.start }
func (r *reader) text() []byte        { return r.src[r.buf:r.pos] }

// eatWhen eats the characters equal to c; consumeN at most n of them.
func (r *reader) eatWhen(c rune) int {
	n := 0
	for !r.isEOF() && r.cur == c {
		n++
		r.bump()
	}
	return n
}

func (r *reader) consumeN(c rune, max int) int {
	n := 0
	for !r.isEOF() && r.cur == c && n < max {
		n++
		r.bump()
	}
	return n
}

func (r *reader) eatWhile(f func(rune) bool) {
	for !r.isEOF() && f(r.cur) {
		r.bump()
	}
}

func (r *reader) eatAll() {
	for !r.isEOF() {
		r.bump()
	}
}

// isDocWhitespace is emmylua's is_doc_whitespace.
func isDocWhitespace(c rune) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' }

// isAlphabetic is Rust's char::is_alphabetic (the Alphabetic property).
func isAlphabetic(c rune) bool {
	if c < utf8.RuneSelf {
		return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
	}
	return unicode.IsLetter(c) || unicode.Is(unicode.Nl, c) || unicode.Is(unicode.Other_Alphabetic, c)
}

func isNameStart(c rune) bool { return isAlphabetic(c) || c == '_' }

func isNameContinue(c rune) bool {
	if c < utf8.RuneSelf {
		return isNameStart(c) || '0' <= c && c <= '9'
	}
	return isAlphabetic(c) || unicode.IsNumber(c)
}

func isASCIIDigit(c rune) bool { return '0' <= c && c <= '9' }

func isASCIIAlpha(c rune) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func isHexDigit(c rune) bool {
	return isASCIIDigit(c) || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

// lexer is LuaDocLexer.
type lexer struct {
	state  lexState
	origin tk // the kind of the comment token read: tkShortComment or tkLongComment
	r      reader
	valid  bool // a reader is set
}

func (l *lexer) invalid() bool { return !l.valid || l.r.isEOF() }

func (l *lexer) reset(src []byte, kind tk, start, end int) {
	l.r = newReader(src, start, end)
	l.origin = kind
	l.valid = true
}

// tokenRange is the span of the token just read.
func (l *lexer) tokenRange() (int, int) { return l.r.buf, l.r.pos }

func (l *lexer) lex() tk {
	r := &l.r
	r.resetBuff()
	if r.isEOF() {
		return tkEOF
	}
	switch l.state {
	case stInit:
		return l.lexInit()
	case stTag:
		return l.lexTag()
	case stNormal:
		return l.lexNormal()
	case stFieldStart:
		return l.lexFieldStart()
	case stDescription:
		return l.lexDescription()
	case stLongDescription:
		return l.lexLongDescription()
	case stTrivia:
		r.eatAll()
		return tkDocTrivia
	case stSee:
		return l.lexSee()
	case stVersion:
		return l.lexVersion()
	case stSource:
		return l.lexSource()
	case stNormalDescription:
		return l.lexNormalDescription()
	case stCastExpr:
		return l.lexCastExpr()
	case stAttributeUse:
		return l.lexAttributeUse()
	case stMapped:
		return l.lexMapped()
	case stExtends:
		return l.lexExtends()
	}
	return tkEOF
}

// lexLongStart reads the "[[" or "[==[" after the "--" of a long comment:
// TkDocLongStart if "@" follows (which it eats), else TkLongCommentStart.
func (l *lexer) lexLongStart() tk {
	r := &l.r
	r.bump()
	r.eatWhen('=')
	r.bump()
	if r.cur == '@' {
		r.bump()
		return tkDocLongStart
	}
	return tkLongCommentStart
}

func (l *lexer) lexInit() tk {
	r := &l.r
	switch {
	case r.cur == '-' && r.isStartOfLine():
		switch r.consumeN('-', 3) {
		case 2:
			if l.origin == tkLongComment {
				return l.lexLongStart()
			}
			return tkNormalStart
		case 3:
			r.eatWhile(isDocWhitespace)
			if r.cur == '@' {
				r.bump()
				return tkDocStart
			}
			return tkNormalStart
		default:
			r.eatAll()
			return tkDocTriviaStart
		}
	case r.cur == '/' && r.isStartOfLine():
		if r.consumeN('/', 3) >= 2 {
			return tkNormalStart
		}
		return tkNonStdComment
	}
	r.eatAll()
	return tkDocTrivia
}

func (l *lexer) lexTag() tk {
	r := &l.r
	switch c := r.cur; {
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case isNameStart(c):
		r.bump()
		r.eatWhile(isNameContinue)
		return tagKind(string(r.text()))
	case c == '[':
		r.bump()
		l.state = stAttributeUse
		return tkDocAttributeUse
	case c == '<':
		r.bump()
		return tkCallGeneric
	}
	r.eatAll()
	return tkDocTrivia
}

func (l *lexer) lexNormal() tk {
	r := &l.r
	c := r.cur
	switch c {
	case ' ', '\t', '\r', '\n':
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case ':':
		r.bump()
		return tkColon
	case '.':
		r.bump()
		if r.cur == '.' && r.next == '.' {
			r.bump()
			r.bump()
			return tkDots
		}
		return tkDot
	case ',':
		r.bump()
		return tkComma
	case '=':
		r.bump()
		return tkDocMatch
	case ';':
		r.bump()
		return tkSemicolon
	case '(':
		r.bump()
		return tkLeftParen
	case ')':
		r.bump()
		return tkRightParen
	case '[':
		r.bump()
		return tkLeftBracket
	case ']':
		r.bump()
		if l.origin == tkLongComment {
			switch r.cur {
			case '=':
				r.eatWhen('=')
				r.bump()
				return tkLongCommentEnd
			case ']':
				r.bump()
				return tkLongCommentEnd
			}
		}
		return tkRightBracket
	case '{':
		r.bump()
		return tkLeftBrace
	case '}':
		r.bump()
		return tkRightBrace
	case '<':
		r.bump()
		return tkLt
	case '>':
		r.bump()
		return tkGt
	case '|':
		r.bump()
		return tkDocOr
	case '&':
		r.bump()
		return tkDocAnd
	case '?':
		r.bump()
		return tkDocQuestion
	case '+':
		r.bump()
		return tkPlus
	case '-':
		switch r.eatWhen('-') {
		case 1:
			return tkMinus
		case 3:
			r.eatWhile(isDocWhitespace)
			switch r.cur {
			case '@':
				r.bump()
				return tkDocStart
			case '|':
				r.bump()
				if r.cur == '+' || r.cur == '>' {
					r.bump()
				}
				return tkDocContinueOr
			}
			return tkDocContinue
		}
		return tkDocTrivia
	case '#':
		r.eatAll()
		return tkDocDetail
	case '@':
		r.bump()
		if r.cur == '[' {
			r.bump()
			return tkDocAttributeUse
		}
		r.eatAll()
		return tkDocDetail
	case '"', '\'':
		r.bump()
		r.eatWhile(func(x rune) bool { return x != c })
		if r.cur == c {
			r.bump()
		}
		return tkString
	}
	switch {
	case isASCIIDigit(c):
		r.eatWhile(isASCIIDigit)
		return tkInt
	case isNameStart(c) || c == '`':
		text, tpl := readDocName(r)
		if tpl {
			return tkStringTemplateType
		}
		return tokenOrName(text)
	}
	r.eatAll()
	return tkDocTrivia
}

func (l *lexer) lexFieldStart() tk {
	r := &l.r
	if isNameStart(r.cur) {
		text, _ := readDocName(r)
		switch text {
		case "private", "protected", "public", "package":
			return tkDocVisibility
		case "readonly":
			return tkDocReadonly
		}
		return tkName
	}
	return l.lexNormal()
}

// lexLineStart reads the start of a comment line in the description
// states: "--", "---", "---@", "---|" (if or is set) or more dashes.
func (l *lexer) lexLineStart(or bool) tk {
	r := &l.r
	switch r.consumeN('-', 3) {
	case 2:
		if l.origin == tkLongComment {
			return l.lexLongStart()
		}
		return tkNormalStart
	case 3:
		r.eatWhile(isDocWhitespace)
		switch {
		case r.cur == '@':
			r.bump()
			return tkDocStart
		case or && r.cur == '|':
			r.bump()
			if r.cur == '+' || r.cur == '>' {
				r.bump()
			}
			return tkDocContinueOr
		}
		return tkNormalStart
	}
	r.eatAll()
	return tkDocTriviaStart
}

func (l *lexer) lexDescription() tk {
	r := &l.r
	switch {
	case isDocWhitespace(r.cur):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case r.cur == '-' && r.isStartOfLine():
		return l.lexLineStart(true)
	}
	r.eatAll()
	return tkDocDetail
}

func (l *lexer) lexLongDescription() tk {
	r := &l.r
	end := r.end
	for end > r.start && (r.src[end-1] == ']' || r.src[end-1] == '=') {
		end--
	}
	if r.pos < end {
		for r.pos < end && !r.isEOF() {
			r.bump()
		}
		return tkDocDetail
	}
	r.eatAll()
	return tkDocTrivia
}

func (l *lexer) lexSee() tk {
	r := &l.r
	if r.cur == ' ' || r.cur == '\t' {
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	}
	r.eatAll()
	return tkDocSeeContent
}

func (l *lexer) lexVersion() tk {
	r := &l.r
	switch c := r.cur; {
	case c == ',':
		r.bump()
		return tkComma
	case c == '>':
		r.bump()
		if r.cur == '=' {
			r.bump()
			return tkGe
		}
		return tkGt
	case c == '<':
		r.bump()
		if r.cur == '=' {
			r.bump()
			return tkLe
		}
		return tkLt
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case isASCIIDigit(c):
		r.eatWhile(func(x rune) bool { return isASCIIDigit(x) || x == '.' })
		return tkDocVersionNumber
	case isNameStart(c):
		if text, _ := readDocName(r); text == "JIT" {
			return tkDocVersionNumber
		}
		return tkName
	}
	return l.lexNormal()
}

func isSourceContinue(c rune) bool {
	return isNameContinue(c) || c == '.' || c == '-' || c == '/' || c == ' ' || c == ':' || c == '#' || c == '\\'
}

func (l *lexer) lexSource() tk {
	r := &l.r
	switch c := r.cur; {
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case isNameStart(c):
		r.bump()
		r.eatWhile(isSourceContinue)
		return tkDocPath
	case c == '"' || c == '\'':
		r.bump()
		r.eatWhile(func(x rune) bool { return x != '\'' && x != '"' })
		if r.cur == '\'' || r.cur == '"' {
			r.bump()
		}
		return tkDocPath
	}
	return l.lexNormal()
}

func (l *lexer) lexNormalDescription() tk {
	r := &l.r
	switch c := r.cur; {
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case isASCIIAlpha(c) || c == '#':
		if r.cur == '#' {
			r.bump()
		}
		r.eatWhile(isASCIIAlpha)
		switch string(r.text()) {
		case "region", "#region":
			return tkDocRegion
		case "endregion", "#endregion":
			return tkDocEndRegion
		}
		r.eatAll()
		return tkDocDetail
	case c == '-' && r.isStartOfLine():
		return l.lexLineStart(false)
	case c == '/' && r.isStartOfLine():
		if r.consumeN('/', 3) >= 2 {
			return tkNormalStart
		}
		return tkNonStdComment
	}
	r.eatAll()
	return tkDocDetail
}

func (l *lexer) lexCastExpr() tk {
	r := &l.r
	switch c := r.cur; {
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case c == '.':
		r.bump()
		return tkDot
	case isNameStart(c):
		r.bump()
		r.eatWhile(isNameContinue)
		return tkName
	}
	return l.lexNormal()
}

func (l *lexer) lexAttributeUse() tk {
	r := &l.r
	switch c := r.cur; {
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case c == '(':
		r.bump()
		return tkLeftParen
	case c == ')':
		r.bump()
		return tkRightParen
	case c == ',':
		r.bump()
		return tkComma
	case c == ']':
		r.bump()
		return tkRightBracket
	case c == '"' || c == '\'':
		r.bump()
		r.eatWhile(func(x rune) bool { return x != c })
		if r.cur == c {
			r.bump()
		}
		return tkString
	case c == '.' && isASCIIDigit(r.next), isASCIIDigit(c):
		return l.lexNumber()
	case isNameStart(c):
		switch text, _ := readDocName(r); text {
		case "true":
			return tkTrue
		case "false":
			return tkFalse
		case "nil":
			return tkNil
		}
		return tkName
	}
	return l.lexNormal()
}

func (l *lexer) lexMapped() tk {
	r := &l.r
	switch c := r.cur; {
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case isNameStart(c):
		if text, _ := readDocName(r); text == "readonly" {
			return tkDocReadonly
		}
		return tkName
	}
	return l.lexNormal()
}

func (l *lexer) lexExtends() tk {
	r := &l.r
	switch c := r.cur; {
	case isDocWhitespace(c):
		r.eatWhile(isDocWhitespace)
		return tkWhitespace
	case isNameStart(c):
		switch text, _ := readDocName(r); text {
		case "true":
			return tkTrue
		case "false":
			return tkFalse
		case "nil":
			return tkNil
		case "new":
			return tkDocNew
		case "keyof":
			return tkDocKeyOf
		}
		return tkName
	}
	return l.lexNormal()
}

// lexNumber reads a number of an attribute's arguments (lex_number).
func (l *lexer) lexNumber() tk {
	r := &l.r
	const (
		sInt = iota
		sFloat
		sHex
		sHexFloat
		sExpo
	)
	state := sInt
	first := r.cur
	r.bump()
	switch {
	case first == '0' && (r.cur == 'x' || r.cur == 'X'):
		r.bump()
		state = sHex
	case first == '.':
		state = sFloat
	}
	expo := func() {
		if r.next == '+' || r.next == '-' {
			r.bump()
		}
		state = sExpo
	}
	for !r.isEOF() {
		c := r.cur
		ok := false
		switch state {
		case sInt:
			switch {
			case isASCIIDigit(c):
				ok = true
			case c == '.':
				state, ok = sFloat, true
			case c == 'e' || c == 'E':
				expo()
				ok = true
			}
		case sFloat:
			switch {
			case isASCIIDigit(c):
				ok = true
			case c == 'e' || c == 'E':
				expo()
				ok = true
			}
		case sHex:
			switch {
			case isHexDigit(c):
				ok = true
			case c == '.':
				state, ok = sHexFloat, true
			case c == 'p' || c == 'P':
				expo()
				ok = true
			}
		case sHexFloat:
			switch {
			case isHexDigit(c):
				ok = true
			case c == 'p' || c == 'P':
				expo()
				ok = true
			}
		case sExpo:
			ok = isASCIIDigit(c)
		}
		if !ok {
			break
		}
		r.bump()
	}
	if state == sInt || state == sHex {
		return tkInt
	}
	return tkFloat
}

func tagKind(name string) tk {
	switch name {
	case "class":
		return tkTagClass
	case "enum":
		return tkTagEnum
	case "interface":
		return tkTagInterface
	case "alias":
		return tkTagAlias
	case "module":
		return tkTagModule
	case "field":
		return tkTagField
	case "type":
		return tkTagType
	case "param":
		return tkTagParam
	case "return":
		return tkTagReturn
	case "return_cast":
		return tkTagReturnCast
	case "return_overload":
		return tkTagReturnOverload
	case "generic":
		return tkTagGeneric
	case "see":
		return tkTagSee
	case "overload":
		return tkTagOverload
	case "async":
		return tkTagAsync
	case "cast":
		return tkTagCast
	case "deprecated":
		return tkTagDeprecated
	case "private", "protected", "public", "package", "internal":
		return tkTagVisibility
	case "readonly":
		return tkTagReadonly
	case "diagnostic":
		return tkTagDiagnostic
	case "meta":
		return tkTagMeta
	case "version":
		return tkTagVersion
	case "as":
		return tkTagAs
	case "nodiscard":
		return tkTagNodiscard
	case "operator":
		return tkTagOperator
	case "mapping":
		return tkTagMapping
	case "namespace":
		return tkTagNamespace
	case "using":
		return tkTagUsing
	case "source":
		return tkTagSource
	case "language":
		return tkTagLanguage
	case "schema":
		return tkTagSchema
	}
	return tkTagOther
}

func tokenOrName(text string) tk {
	switch text {
	case "true":
		return tkTrue
	case "false":
		return tkFalse
	case "keyof":
		return tkDocKeyOf
	case "extends":
		return tkDocExtends
	case "as":
		return tkDocAs
	case "in":
		return tkIn
	case "and":
		return tkAnd
	case "or":
		return tkOr
	case "else":
		return tkDocElse
	}
	return tkName
}

// readDocName reads a name of a type (read_doc_name): a name that may
// hold ".", "-" and "*" each followed by none of the three, and
// backticks, which make it a template (tpl).
func readDocName(r *reader) (text string, tpl bool) {
	r.bump()
	for !r.isEOF() {
		switch c := r.cur; {
		case isNameContinue(c):
			r.bump()
		case c == '.' || c == '-' || c == '*':
			if n := r.next; n == '.' || n == '-' || n == '*' {
				return string(r.text()), tpl
			}
			r.bump()
		case c == '`':
			tpl = true
			r.bump()
		default:
			return string(r.text()), tpl
		}
	}
	return string(r.text()), tpl
}
