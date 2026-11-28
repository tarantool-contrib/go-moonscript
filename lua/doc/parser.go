package doc

import (
	"fmt"
	"strings"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
)

// The doc parser: a port of emmylua-analyzer-rust 0.25.1's LuaDocParser
// (crates/emmylua_parser/src/parser/lua_doc_parser.rs) and of its grammar
// (crates/emmylua_parser/src/grammar/doc), building the typed tree of
// types.go and tags.go instead of a rowan tree. The functions keep
// emmylua's names and order, so that the two can be read side by side.

// otok is a token of a comment block as emmylua's parser hands it to the
// doc parser: a comment, a line break or white space.
type otok struct {
	kind       tk
	start, end int
}

// ltok is a token the parser consumed (emmylua's EatToken event).
type ltok struct {
	kind       tk
	start, end int
}

func (t ltok) trivia() bool {
	return t.kind == tkWhitespace || t.kind == tkEndOfLine || t.kind == tkDocContinue
}

type pstate uint8

const (
	psNormal pstate = iota
	psMapped
	psExtends
)

type parser struct {
	src     []byte
	toks    []otok
	lx      lexer
	cur     tk
	cs, ce  int // the span of the current token
	oi      int // origin_token_index
	state   pstate
	log     []ltok
	errs    []*Error
	free    []*Description // descriptions after a tag that are not its own
	started bool           // the first token was read
	depth   int            // the nesting of the types being parsed
}

func newParser(src []byte, toks []otok) *parser {
	p := &parser{src: src, toks: toks}
	if len(toks) > 0 {
		p.bump()
	} else {
		p.cur = tkEOF
	}
	return p
}

func (p *parser) bump() {
	if p.cur != tkNone && p.cur != tkEOF {
		p.log = append(p.log, ltok{p.cur, p.cs, p.ce})
	}
	p.calcNext()
}

func (p *parser) calcNext() {
	p.cur, p.cs, p.ce = p.lexToken()
	if p.cur == tkEOF {
		return
	}
	switch p.lx.state {
	case stNormal, stVersion, stMapped, stExtends:
		for p.cur == tkDocContinue || p.cur == tkEndOfLine || p.cur == tkWhitespace {
			p.eatAndLexNext()
		}
	case stFieldStart, stSee, stSource, stAttributeUse, stCastExpr:
		for p.cur == tkWhitespace {
			p.eatAndLexNext()
		}
	case stInit:
		for p.cur == tkEndOfLine || p.cur == tkWhitespace {
			p.eatAndLexNext()
		}
	}
}

func (p *parser) eatAndLexNext() {
	p.log = append(p.log, ltok{p.cur, p.cs, p.ce})
	k, s, e := p.lexToken()
	p.cur = k
	if s != e {
		p.cs, p.ce = s, e
	}
}

func (p *parser) lexToken() (tk, int, int) {
	for {
		if p.lx.invalid() {
			// emmylua starts at token 0 when oi == 0 and cur is None,
			// which an empty first token would repeat forever
			next := p.oi + 1
			if !p.started {
				next, p.started = 0, true
			}
			if next >= len(p.toks) {
				return tkEOF, p.ce, p.ce
			}
			t := p.toks[next]
			p.oi = next
			if t.kind == tkEndOfLine || t.kind == tkWhitespace || t.kind == tkShebang {
				return t.kind, t.start, t.end
			}
			p.lx.reset(p.src, t.kind, t.start, t.end)
		}
		if k := p.lx.lex(); k != tkEOF {
			s, e := p.lx.tokenRange()
			return k, s, e
		}
	}
}

func (p *parser) text() string { return string(p.src[p.cs:p.ce]) }

func (p *parser) setState(s lexState) {
	switch s {
	case stDescription:
		switch p.cur {
		case tkWhitespace, tkEndOfLine, tkEOF, tkDocContinueOr, tkNormalStart,
			tkLongCommentStart, tkDocStart, tkDocLongStart, tkLongCommentEnd:
		default:
			p.recalcDetail()
		}
	case stTrivia:
		switch p.cur {
		case tkWhitespace, tkEndOfLine, tkEOF, tkDocContinueOr:
		default:
			p.cur = tkDocTrivia
		}
	case stNormal:
		if p.lx.state == stCastExpr {
			p.recalcCastType()
		}
	}
	p.lx.state = s
}

// recalcDetail reads the rest of the comment from the current token as a
// description (re_calc_detail).
func (p *parser) recalcDetail() {
	p.cur = tkDocDetail
	if p.lx.invalid() {
		return
	}
	p.cur = tkNone
	t := p.toks[p.oi]
	p.lx.reset(p.src, t.kind, p.cs, t.end)
	p.lx.state = stDescription
	p.bump()
}

// recalcCastType reads the current token again in the Normal state, where
// a name may hold dots (re_calc_cast_type).
func (p *parser) recalcCastType() {
	if p.lx.invalid() {
		return
	}
	t := p.toks[p.oi]
	p.lx.reset(p.src, t.kind, p.cs, t.end)
	p.lx.state = stNormal
	k, s, e := p.lexToken()
	p.cur = k
	if s != e {
		p.cs, p.ce = s, e
	}
}

func (p *parser) bumpToEnd() {
	p.setState(stTrivia)
	p.eatAndLexNext()
	p.setState(stInit)
	p.bump()
}

// mark returns the position of the next token consumed: a node made of
// the tokens from there (spanFrom).
func (p *parser) mark() int { return len(p.log) }

// spanFrom returns the span of the tokens consumed since the mark,
// without the trivia at either end, as rowan's nodes are.
// trimmed returns the first and the last token consumed since the mark
// that are not trivia, -1 if none.
func (p *parser) trimmed(m int) (first, last int) {
	first = -1
	for i := m; i < len(p.log); i++ {
		if !p.log[i].trivia() {
			first = i
			break
		}
	}
	if first < 0 {
		return -1, -1
	}
	for last = len(p.log) - 1; p.log[last].trivia(); last-- {
	}
	return first, last
}

func (p *parser) spanFrom(m int) ast.Span {
	first, last := p.trimmed(m)
	if first < 0 {
		return ast.Span{Start: p.cs, End: p.cs}
	}
	return ast.Span{Start: p.log[first].start, End: p.log[last].end}
}

func (p *parser) syntaxError(format string, args ...any) *Error {
	return &Error{Span: ast.Span{Start: p.cs, End: p.ce}, Message: fmt.Sprintf(format, args...), Kind: SyntaxError}
}

func (p *parser) docError(msg string, s ast.Span) *Error {
	return &Error{Span: s, Message: msg, Kind: DocSyntaxError}
}

func (p *parser) curSpan() ast.Span { return ast.Span{Start: p.cs, End: p.ce} }

func (p *parser) expect(k tk) *Error {
	if p.cur == k {
		p.bump()
		return nil
	}
	return p.syntaxError("expected %v, but get %v", k, p.cur)
}

func (p *parser) ifBump(k tk) bool {
	if p.cur == k {
		p.bump()
		return true
	}
	return false
}

// ident consumes the current token as an Ident.
func (p *parser) ident() *Ident {
	id := &Ident{Span: p.curSpan(), Name: p.text()}
	p.bump()
	return id
}

func (p *parser) expectIdent(k tk) (*Ident, *Error) {
	if p.cur != k {
		return nil, p.syntaxError("expected %v, but get %v", k, p.cur)
	}
	return p.ident(), nil
}

// ---------------------------------------------------------------- comment

// parseComment parses the tokens of a comment block (parse_comment).
func (p *parser) parseComment(b *Block) {
	for p.cur != tkEOF {
		switch p.cur {
		case tkDocStart, tkDocLongStart:
			p.setState(stTag)
			p.bump()
			p.parseTag(b)
		case tkNormalStart:
			p.setState(stNormalDescription)
			m := p.mark()
			p.bump()
			p.ifBump(tkWhitespace)
			if p.cur == tkDocRegion || p.cur == tkDocEndRegion {
				p.bump()
				m = p.mark()
			}
			for p.cur == tkDocDetail || p.cur == tkEndOfLine || p.cur == tkWhitespace ||
				p.cur == tkDocContinue || p.cur == tkNormalStart {
				p.bump()
			}
			if d := p.description(m); d != nil {
				b.Descs = append(b.Descs, d)
			}
		case tkLongCommentStart:
			p.setState(stLongDescription)
			p.bump()
			if d := p.parseDescription(); d != nil {
				b.Descs = append(b.Descs, d)
			}
		default:
			p.bump()
		}
		if p.lx.valid && !p.lx.r.isEOF() && p.cur != tkDocStart && p.cur != tkDocLongStart {
			p.bumpToEnd()
			continue
		}
		p.setState(stInit)
	}
}

// parseDescription parses a description (parse_description); nil if it
// has no text.
func (p *parser) parseDescription() *Description {
	m := p.mark()
	for p.cur == tkDocDetail || p.cur == tkEndOfLine || p.cur == tkWhitespace ||
		p.cur == tkDocContinue || p.cur == tkNormalStart {
		p.bump()
	}
	return p.description(m)
}

// description makes the description of the tokens consumed since the
// mark: get_description_text of emmylua's DocDescription node, whose
// tokens are those without the trivia at either end.
func (p *parser) description(m int) *Description {
	first, last := p.trimmed(m)
	if first < 0 {
		return nil
	}
	var sb strings.Builder
	for _, t := range p.log[first : last+1] {
		switch t.kind {
		case tkDocDetail:
			sb.Write(p.src[t.start:t.end])
		case tkEndOfLine:
			sb.WriteByte('\n')
		case tkNormalStart, tkDocContinue:
			n := 0
			for _, c := range p.src[t.start:t.end] {
				switch c {
				case ' ':
					n++
				case '\t':
					n += 4
				}
			}
			for ; n > 0; n-- {
				sb.WriteByte(' ')
			}
		}
	}
	return &Description{Span: ast.Span{Start: p.log[first].start, End: p.log[last].end}, Text: sb.String()}
}

// ---------------------------------------------------------------- tags

func (p *parser) parseTag(b *Block) {
	var t Tag
	var err *Error
	switch p.cur {
	case tkTagClass, tkTagInterface:
		t, err = p.parseTagClass()
	case tkTagEnum:
		t, err = p.parseTagEnum()
	case tkTagAlias:
		t, err = p.parseTagAlias()
	case tkTagField:
		t, err = p.parseTagField()
	case tkTagType:
		t, err = p.parseTagType()
	case tkTagParam:
		t, err = p.parseTagParam()
	case tkTagReturn:
		t, err = p.parseTagReturn()
	case tkTagReturnOverload:
		t, err = p.parseTagReturnOverload()
	case tkTagReturnCast:
		t, err = p.parseTagReturnCast()
	case tkTagModule:
		t, err = p.parseTagModule()
	case tkTagSee:
		t, err = p.parseTagSee()
	case tkTagGeneric:
		t, err = p.parseTagGeneric()
	case tkTagAs:
		t, err = p.parseTagAs()
	case tkTagOverload:
		t, err = p.parseTagOverload()
	case tkTagCast:
		t, err = p.parseTagCast()
	case tkTagSource:
		t, err = p.parseTagPath(stSource, &SourceTag{})
	case tkTagSchema:
		t, err = p.parseTagPath(stSource, &SchemaTag{})
	case tkTagDiagnostic:
		t, err = p.parseTagDiagnostic()
	case tkTagVersion:
		t, err = p.parseTagVersion()
	case tkTagOperator:
		t, err = p.parseTagOperator()
	case tkTagMapping, tkTagLanguage:
		t, err = p.parseTagName(true, true)
	case tkTagNamespace, tkTagUsing:
		t, err = p.parseTagName(true, false)
	case tkTagMeta:
		t, err = p.parseTagName(false, false)
	case tkDocAttributeUse:
		t, err = p.parseTagAttributeUse()
	case tkCallGeneric:
		t, err = p.parseTagCallGeneric()
	case tkTagVisibility, tkTagReadonly, tkTagDeprecated, tkTagAsync, tkTagNodiscard, tkTagOther:
		t, err = p.parseTagSimple()
	default:
		return
	}
	if err != nil {
		p.errs = append(p.errs, err)
		t.Base().Err = err
	}
	b.Tags = append(b.Tags, t)
	b.Descs = append(b.Descs, p.free...)
	p.free = p.free[:0]
}

// start consumes the tag word of a tag and returns the mark of the tag.
func (p *parser) start(t *TagBase) int {
	m := p.mark()
	t.Tag = p.text()
	t.TagSpan = p.curSpan()
	p.bump()
	return m
}

// fail ends a tag on an error.
func (p *parser) fail(t Tag, m int, err *Error) (Tag, *Error) {
	t.Base().span = p.spanFrom(m)
	return t, err
}

// end ends a tag and parses its description.
// end ends a tag and parses the description after it. The description
// is the tag's if it starts on the tag's line, as emmylua's analyzer takes
// it (find_inline_description); one that starts on a later line (after a
// type that ends a line) is a description of the block.
func (p *parser) end(t Tag, m int) (Tag, *Error) {
	b := t.Base()
	b.span = p.spanFrom(m)
	p.setState(stDescription)
	if d := p.parseDescription(); d != nil {
		if d.Span.Start >= b.span.End && hasLineBreak(p.src[b.span.End:d.Span.Start]) {
			p.free = append(p.free, d)
		} else {
			b.Desc = d
		}
	}
	return t, nil
}

func hasLineBreak(b []byte) bool {
	for _, c := range b {
		if c == '\n' || c == '\r' {
			return true
		}
	}
	return false
}

func (p *parser) parseTagSimple() (Tag, *Error) {
	t := &SimpleTag{Unknown: p.cur == tkTagOther}
	m := p.start(&t.TagBase)
	return p.end(t, m)
}

func (p *parser) parseTagClass() (Tag, *Error) {
	p.setState(stNormal)
	t := &ClassTag{Interface: p.cur == tkTagInterface}
	m := p.start(&t.TagBase)
	var err *Error
	if p.cur == tkLeftParen {
		if t.Flags, err = p.parseTypeFlag(); err != nil {
			return p.fail(t, m, err)
		}
	}
	if t.Name, err = p.expectIdent(tkName); err != nil {
		return p.fail(t, m, err)
	}
	if p.cur == tkLt {
		if t.Generics, err = p.parseGenericDeclList(true); err != nil {
			return p.fail(t, m, err)
		}
	}
	if p.cur == tkColon {
		p.bump()
		if t.Supers, err = p.parseTypeList(); err != nil {
			return p.fail(t, m, err)
		}
	}
	return p.end(t, m)
}

func (p *parser) parseTypeFlag() (*Flags, *Error) {
	m := p.mark()
	f := &Flags{}
	p.bump()
	id, err := p.expectIdent(tkName)
	if err != nil {
		f.Span = p.spanFrom(m)
		return f, err
	}
	f.Names = append(f.Names, id)
	for p.cur == tkComma {
		p.bump()
		if id, err = p.expectIdent(tkName); err != nil {
			f.Span = p.spanFrom(m)
			return f, err
		}
		f.Names = append(f.Names, id)
	}
	err = p.expect(tkRightParen)
	f.Span = p.spanFrom(m)
	return f, err
}

func (p *parser) parseGenericDeclList(angles bool) ([]*GenericParam, *Error) {
	if angles {
		if err := p.expect(tkLt); err != nil {
			return nil, err
		}
	}
	var list []*GenericParam
	g, err := p.parseGenericParam()
	if g != nil {
		list = append(list, g)
	}
	if err != nil {
		return list, err
	}
	for p.cur == tkComma {
		p.bump()
		g, err = p.parseGenericParam()
		if g != nil {
			list = append(list, g)
		}
		if err != nil {
			return list, err
		}
	}
	if angles {
		if err := p.expect(tkGt); err != nil {
			return list, err
		}
	}
	return list, nil
}

func (p *parser) parseGenericParam() (*GenericParam, *Error) {
	m := p.mark()
	g := &GenericParam{}
	done := func(err *Error) (*GenericParam, *Error) {
		g.Span = p.spanFrom(m)
		if g.Name == nil {
			return nil, err
		}
		return g, err
	}
	if p.cur == tkName && p.text() == "const" {
		s := p.curSpan()
		p.cur = tkDocConst
		p.bump()
		g.Const = true
		if p.cur != tkName {
			return done(p.docError("Identifier expected. 'const' is a reserved word that cannot be used here.", s))
		}
	}
	var err *Error
	if g.Name, err = p.expectIdent(tkName); err != nil {
		return done(err)
	}
	if p.cur == tkDots {
		p.bump()
		g.Variadic = true
	}
	if p.cur == tkColon || p.cur == tkDocExtends {
		p.bump()
		if g.Constraint, err = p.parseType(); err != nil {
			return done(err)
		}
	}
	if p.cur == tkDocMatch {
		p.bump()
		if g.Default, err = p.parseType(); err != nil {
			return done(err)
		}
	}
	return done(nil)
}

func (p *parser) parseTagEnum() (Tag, *Error) {
	p.setState(stNormal)
	t := &EnumTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if p.cur == tkLeftParen {
		if t.Flags, err = p.parseTypeFlag(); err != nil {
			return p.fail(t, m, err)
		}
	}
	if t.Name, err = p.expectIdent(tkName); err != nil {
		return p.fail(t, m, err)
	}
	if p.cur == tkColon {
		p.bump()
		if t.BaseType, err = p.parseType(); err != nil {
			return p.fail(t, m, err)
		}
	}
	for p.cur == tkDocContinueOr {
		p.bump()
		fm := p.mark()
		f := &EnumField{}
		if p.cur == tkName || p.cur == tkString || p.cur == tkInt {
			f.Value = p.text()
			p.bump()
		}
		if p.cur == tkDocDetail {
			f.Detail = p.text()
			p.bump()
		}
		f.Span = p.spanFrom(fm)
		t.Fields = append(t.Fields, f)
	}
	return p.end(t, m)
}

func (p *parser) parseTagAlias() (Tag, *Error) {
	p.setState(stNormal)
	t := &AliasTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if p.cur == tkLeftParen {
		if t.Flags, err = p.parseTypeFlag(); err != nil {
			return p.fail(t, m, err)
		}
	}
	if t.Name, err = p.expectIdent(tkName); err != nil {
		return p.fail(t, m, err)
	}
	if p.cur == tkLt {
		if t.Generics, err = p.parseGenericDeclList(true); err != nil {
			return p.fail(t, m, err)
		}
	}
	p.ifBump(tkDocDetail)
	if t.Type, err = p.parseType(); err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseTagModule() (Tag, *Error) {
	p.setState(stNormal)
	t := &NameTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Name, err = p.expectIdent(tkString); err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseTagField() (Tag, *Error) {
	p.setState(stFieldStart)
	t := &FieldTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if p.cur == tkLeftParen {
		if t.Flags, err = p.parseTypeFlag(); err != nil {
			return p.fail(t, m, err)
		}
	}
	p.setState(stNormal)
	if p.cur == tkDocVisibility {
		t.Visibility = p.ident()
	}
	switch p.cur {
	case tkName:
		t.Key = &FieldKey{Kind: KeyName, Span: p.curSpan(), Text: p.text()}
		p.bump()
	case tkLeftBracket:
		p.bump()
		if p.cur == tkInt || p.cur == tkString {
			kind := KeyInt
			if p.cur == tkString {
				kind = KeyString
			}
			t.Key = &FieldKey{Kind: kind, Span: p.curSpan(), Text: p.text()}
			p.bump()
		} else {
			typ, err := p.parseType()
			if typ != nil {
				t.Key = &FieldKey{Kind: KeyType, Span: typ.Span(), Type: typ}
			}
			if err != nil {
				return p.fail(t, m, err)
			}
		}
		if err = p.expect(tkRightBracket); err != nil {
			return p.fail(t, m, err)
		}
	default:
		return p.fail(t, m, p.docError(fmt.Sprintf("expect field name or '[', but get %v", p.cur), p.curSpan()))
	}
	t.Optional = p.ifBump(tkDocQuestion)
	if t.Type, err = p.parseType(); err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseTagType() (Tag, *Error) {
	p.setState(stNormal)
	t := &TypeTag{}
	m := p.start(&t.TagBase)
	typ, err := p.parseType()
	if typ != nil {
		t.Types = append(t.Types, typ)
	}
	if err != nil {
		return p.fail(t, m, err)
	}
	for p.cur == tkComma {
		p.bump()
		typ, err = p.parseType()
		if typ != nil {
			t.Types = append(t.Types, typ)
		}
		if err != nil {
			return p.fail(t, m, err)
		}
	}
	return p.end(t, m)
}

func (p *parser) parseTagParam() (Tag, *Error) {
	p.setState(stNormal)
	t := &ParamTag{}
	m := p.start(&t.TagBase)
	if p.cur != tkName && p.cur != tkDots {
		return p.fail(t, m, p.docError(fmt.Sprintf("expect param name or '...', but get %v", p.cur), p.curSpan()))
	}
	t.Vararg = p.cur == tkDots
	t.Name = p.ident()
	t.Optional = p.ifBump(tkDocQuestion)
	var err *Error
	if t.Type, err = p.parseType(); err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseTagReturn() (Tag, *Error) {
	p.setState(stNormal)
	t := &ReturnTag{}
	m := p.start(&t.TagBase)
	for first := true; first || p.cur == tkComma; first = false {
		if !first {
			p.bump()
		}
		typ, err := p.parseType()
		if typ != nil {
			t.Returns = append(t.Returns, &ReturnItem{Type: typ})
		}
		if err != nil {
			return p.fail(t, m, err)
		}
		if p.cur == tkName {
			t.Returns[len(t.Returns)-1].Name = p.ident()
		}
	}
	return p.end(t, m)
}

func (p *parser) parseTagReturnOverload() (Tag, *Error) {
	p.setState(stNormal)
	t := &ReturnOverloadTag{}
	m := p.start(&t.TagBase)
	for first := true; first || p.cur == tkComma; first = false {
		if !first {
			p.bump()
		}
		typ, err := p.parseType()
		if typ != nil {
			t.Types = append(t.Types, typ)
		}
		if err != nil {
			return p.fail(t, m, err)
		}
	}
	return p.end(t, m)
}

func (p *parser) parseTagReturnCast() (Tag, *Error) {
	p.setState(stNormal)
	t := &ReturnCastTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Name, err = p.expectIdent(tkName); err != nil {
		return p.fail(t, m, err)
	}
	if t.Type, err = p.parseOpType(); err != nil {
		return p.fail(t, m, err)
	}
	if p.cur == tkDocElse {
		p.bump()
		if t.Else, err = p.parseOpType(); err != nil {
			return p.fail(t, m, err)
		}
	}
	return p.end(t, m)
}

func (p *parser) parseTagGeneric() (Tag, *Error) {
	p.setState(stNormal)
	t := &GenericTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Params, err = p.parseGenericDeclList(false); err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseTagSee() (Tag, *Error) {
	p.setState(stSee)
	t := &SeeTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Content, err = p.expectIdent(tkDocSeeContent); err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseTagAs() (Tag, *Error) {
	p.setState(stNormal)
	t := &AsTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Type, err = p.parseType(); err != nil {
		return p.fail(t, m, err)
	}
	p.ifBump(tkLongCommentEnd)
	return p.end(t, m)
}

func (p *parser) parseTagOverload() (Tag, *Error) {
	p.setState(stNormal)
	t := &OverloadTag{}
	m := p.start(&t.TagBase)
	f, err := p.parseFunType()
	if f != nil {
		t.Func = f
	}
	if err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseTagCast() (Tag, *Error) {
	p.setState(stCastExpr)
	t := &CastTag{}
	m := p.start(&t.TagBase)
	if p.cur == tkName {
		t.Target = append(t.Target, p.ident())
		for p.cur == tkDot {
			p.bump()
			if p.cur == tkName {
				t.Target = append(t.Target, p.ident())
			}
		}
	}
	for first := true; first || p.cur == tkComma; first = false {
		if !first {
			p.bump()
		}
		op, err := p.parseOpType()
		if op != nil {
			t.Types = append(t.Types, op)
		}
		if err != nil {
			return p.fail(t, m, err)
		}
	}
	return p.end(t, m)
}

func (p *parser) parseOpType() (*OpType, *Error) {
	p.setState(stNormal)
	m := p.mark()
	o := &OpType{}
	var err *Error
	if p.cur == tkPlus || p.cur == tkMinus {
		o.Op = p.src[p.cs]
		p.bump()
		if p.cur == tkDocQuestion {
			p.bump()
		} else {
			o.Type, err = p.parseType()
		}
	} else {
		o.Type, err = p.parseType()
	}
	o.Span = p.spanFrom(m)
	if o.Op == 0 && o.Type == nil {
		return nil, err
	}
	return o, err
}

// parseTagPath parses @source and @schema: a path, and no description.
func (p *parser) parseTagPath(state lexState, t Tag) (Tag, *Error) {
	p.setState(state)
	m := p.start(t.Base())
	id, err := p.expectIdent(tkDocPath)
	switch t := t.(type) {
	case *SourceTag:
		t.Path = id
	case *SchemaTag:
		t.Path = id
	}
	if err != nil {
		return p.fail(t, m, err)
	}
	t.Base().span = p.spanFrom(m)
	return t, nil
}

func (p *parser) parseTagDiagnostic() (Tag, *Error) {
	p.setState(stNormal)
	t := &DiagnosticTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Action, err = p.expectIdent(tkName); err != nil {
		return p.fail(t, m, err)
	}
	if p.cur == tkColon {
		p.bump()
		for first := true; first || p.cur == tkComma; first = false {
			if !first {
				p.bump()
			}
			id, err := p.expectIdent(tkName)
			if err != nil {
				return p.fail(t, m, err)
			}
			t.Codes = append(t.Codes, id)
		}
	}
	t.span = p.spanFrom(m)
	return t, nil
}

func (p *parser) parseTagVersion() (Tag, *Error) {
	p.setState(stVersion)
	t := &VersionTag{}
	m := p.start(&t.TagBase)
	for first := true; first || p.cur == tkComma; first = false {
		if !first {
			p.bump()
		}
		vm := p.mark()
		v := &Version{}
		if p.cur == tkLt || p.cur == tkGt {
			v.Op = p.text()
			p.bump()
		}
		if p.cur == tkName {
			v.Frame = p.text()
			p.bump()
		}
		if p.cur != tkDocVersionNumber {
			v.Span = p.spanFrom(vm)
			if v.Op != "" || v.Frame != "" {
				t.Versions = append(t.Versions, v)
			}
			return p.fail(t, m, p.syntaxError("expected %v, but get %v", tkDocVersionNumber, p.cur))
		}
		v.Number = p.text()
		p.bump()
		v.Span = p.spanFrom(vm)
		t.Versions = append(t.Versions, v)
	}
	return p.end(t, m)
}

func (p *parser) parseTagOperator() (Tag, *Error) {
	p.setState(stNormal)
	t := &OperatorTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Name, err = p.expectIdent(tkName); err != nil {
		return p.fail(t, m, err)
	}
	if p.cur == tkLeftParen {
		p.bump()
		if t.Params, err = p.parseTypeList(); err != nil {
			return p.fail(t, m, err)
		}
		if err = p.expect(tkRightParen); err != nil {
			return p.fail(t, m, err)
		}
	}
	if p.cur == tkColon {
		p.bump()
		if t.Return, err = p.parseType(); err != nil {
			return p.fail(t, m, err)
		}
	}
	return p.end(t, m)
}

// parseTagName parses @mapping, @language (a name and a description),
// @namespace, @using (a name) and @meta (an optional name).
func (p *parser) parseTagName(required, desc bool) (Tag, *Error) {
	p.setState(stNormal)
	t := &NameTag{}
	m := p.start(&t.TagBase)
	if !required {
		if p.cur == tkName {
			t.Name = p.ident()
		}
		t.span = p.spanFrom(m)
		return t, nil
	}
	var err *Error
	if t.Name, err = p.expectIdent(tkName); err != nil {
		return p.fail(t, m, err)
	}
	if !desc {
		t.span = p.spanFrom(m)
		return t, nil
	}
	return p.end(t, m)
}

func (p *parser) parseTagAttributeUse() (Tag, *Error) {
	t := &AttributeTag{}
	m := p.start(&t.TagBase)
	for p.cur == tkName {
		am := p.mark()
		a := &Attribute{}
		typ, err := p.parseType()
		a.Type = typ
		if err == nil && p.cur == tkLeftParen {
			err = p.parseAttributeArgs(a)
		}
		a.Span = p.spanFrom(am)
		if typ != nil {
			t.Attrs = append(t.Attrs, a)
		}
		if err != nil {
			return p.fail(t, m, err)
		}
		if p.cur != tkComma {
			break
		}
		p.bump()
	}
	if err := p.expect(tkRightBracket); err != nil {
		return p.fail(t, m, err)
	}
	return p.end(t, m)
}

func (p *parser) parseAttributeArgs(a *Attribute) *Error {
	p.bump()
	if p.cur != tkRightParen {
		for p.cur != tkEOF {
			switch p.cur {
			case tkInt, tkFloat, tkNil, tkTrue, tkFalse, tkDots, tkString:
				a.Args = append(a.Args, p.ident())
			default:
				return p.docError("Expected attribute argument value", p.curSpan())
			}
			if p.cur != tkComma {
				break
			}
			p.bump()
			if p.cur == tkRightParen {
				break
			}
		}
	}
	return p.expect(tkRightParen)
}

func (p *parser) parseTagCallGeneric() (Tag, *Error) {
	p.setState(stNormal)
	t := &CallGenericTag{}
	m := p.start(&t.TagBase)
	var err *Error
	if t.Types, err = p.parseTypeList(); err != nil {
		return p.fail(t, m, err)
	}
	if err = p.expect(tkGt); err != nil {
		return p.fail(t, m, err)
	}
	t.span = p.spanFrom(m)
	return t, nil
}
