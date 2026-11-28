package doc

// The type grammar: a port of crates/emmylua_parser/src/grammar/doc/types.rs.
// A function returns the type it parsed and, on an error, the error and
// nil (the tag keeps what it read before).

import "github.com/tarantool-contrib/go-moonscript/lua/ast"

// The priorities of the binary operators (lua_type_operator_kind.rs):
// left and right are the same for each.
func binaryPriority(op BinaryOp) int {
	switch op {
	case OpUnion:
		return 1
	case OpIntersection:
		return 2
	case OpIn:
		return 3
	case OpExtends:
		return 4
	case OpAdd, OpSub:
		return 6
	}
	return 0
}

const unaryPriority = 7

func binaryOpOf(k tk) BinaryOp {
	switch k {
	case tkDocOr:
		return OpUnion
	case tkDocAnd:
		return OpIntersection
	case tkIn:
		return OpIn
	case tkDocExtends:
		return OpExtends
	case tkPlus:
		return OpAdd
	case tkMinus:
		return OpSub
	}
	return 0
}

// isNameKind tells a type that emmylua's grammar sees as a TypeName: a
// name, or "...T" (whose node is a TypeName too).
func isNameKind(t Type) bool {
	switch t.(type) {
	case *NameType, *VarargNameType:
		return true
	}
	return false
}

func (p *parser) parseType() (Type, *Error) {
	if p.cur == tkDocContinueOr {
		return p.parseMultiLineUnion()
	}
	m := p.mark()
	t, err := p.parseSubType(0)
	if err != nil {
		return nil, err
	}
loop:
	for {
		switch p.cur {
		case tkDocQuestion:
			p.bump()
			t = &NullableType{typeBase{p.spanFrom(m)}, t}
		case tkDocExtends:
			t, err = p.parseExtendsConditional(t, m)
			if err != nil {
				return nil, err
			}
			break loop
		case tkDots:
			if _, ok := t.(*VariadicType); ok {
				break loop
			}
			p.bump()
			t = &VariadicType{typeBase{p.spanFrom(m)}, t}
			break loop
		default:
			break loop
		}
	}
	return t, nil
}

func (p *parser) parseExtendsConditional(check Type, m int) (Type, *Error) {
	extendsSpan := p.curSpan()
	prev := p.lx.state
	p.setState(stExtends)
	p.bump()
	p.setState(prev)

	prevState := p.state
	p.state = psExtends
	ext, err := p.parseSubType(binaryPriority(OpExtends))
	p.state = prevState
	if err != nil {
		p.errs = append(p.errs, p.docError("binary operator not followed by type", extendsSpan))
		return nil, err
	}
	cond := &BinaryType{typeBase{p.spanFrom(m)}, OpExtends, check, ext}
	if p.cur != tkAnd {
		return nil, p.docError(`expected "and"`, p.curSpan())
	}
	p.bump()
	yes, err := p.parseType()
	if err != nil {
		return nil, err
	}
	if p.cur != tkOr {
		return nil, p.docError(`expected "or"`, p.curSpan())
	}
	p.bump()
	no, err := p.parseType()
	if err != nil {
		return nil, err
	}
	return &ConditionalType{typeBase{p.spanFrom(m)}, cond, yes, no}, nil
}

// maxDepth bounds the nesting of types, which emmylua does not bound (it
// overflows its stack).
const maxDepth = 200

func (p *parser) parseSubType(limit int) (Type, *Error) {
	if p.depth >= maxDepth {
		return nil, p.docError("type nested too deeply", p.curSpan())
	}
	p.depth++
	defer func() { p.depth-- }()
	m := p.mark()
	var t Type
	var op UnaryOp
	switch p.cur {
	case tkDocKeyOf:
		op = OpKeyof
	case tkMinus:
		op = OpNeg
	}
	if op != 0 {
		s := p.curSpan()
		p.bump()
		elem, err := p.parseSubType(unaryPriority)
		if err != nil {
			p.errs = append(p.errs, p.docError("unary operator not followed by type", s))
			return nil, err
		}
		t = &UnaryType{typeBase{p.spanFrom(m)}, op, elem}
	} else {
		var err *Error
		if t, err = p.parseSimpleType(); err != nil {
			return nil, err
		}
	}
	return p.parseBinary(t, m, limit)
}

func (p *parser) parseBinary(t Type, m, limit int) (Type, *Error) {
	op := binaryOpOf(p.cur)
	for op != 0 && op != OpExtends && binaryPriority(op) > limit {
		s := p.curSpan()
		p.bump()
		var right Type
		if p.cur != tkDocQuestion {
			var err *Error
			right, err = p.parseSubType(binaryPriority(op))
			if err != nil {
				p.errs = append(p.errs, p.docError("binary operator not followed by type", s))
				return nil, err
			}
		} else {
			right = &LiteralType{typeBase{p.curSpan()}, LitNil, "?"}
			p.bump()
		}
		t = &BinaryType{typeBase{p.spanFrom(m)}, op, t, right}
		op = binaryOpOf(p.cur)
	}
	return t, nil
}

func (p *parser) parseTypeList() ([]Type, *Error) {
	var list []Type
	t, err := p.parseType()
	if err != nil {
		return list, err
	}
	list = append(list, t)
	for p.cur == tkComma {
		p.bump()
		if t, err = p.parseType(); err != nil {
			return list, err
		}
		list = append(list, t)
	}
	return list, nil
}

func (p *parser) parseSimpleType() (Type, *Error) {
	m := p.mark()
	t, err := p.parsePrimaryType()
	if err != nil {
		return nil, err
	}
	return p.parseSuffixed(t, m)
}

func (p *parser) parsePrimaryType() (Type, *Error) {
	switch p.cur {
	case tkLeftBrace:
		return p.parseObjectOrMapped()
	case tkLeftBracket:
		return p.parseTuple()
	case tkLeftParen:
		p.bump()
		t, err := p.parseType()
		if err != nil {
			return nil, err
		}
		if err := p.expect(tkRightParen); err != nil {
			return nil, err
		}
		return t, nil
	case tkString, tkInt, tkTrue, tkFalse:
		kind := LitString
		switch p.cur {
		case tkInt:
			kind = LitInt
		case tkTrue:
			kind = LitTrue
		case tkFalse:
			kind = LitFalse
		}
		t := &LiteralType{typeBase{p.curSpan()}, kind, p.text()}
		p.bump()
		return t, nil
	case tkName:
		if p.state == psExtends && p.text() == "infer" {
			m := p.mark()
			p.cur = tkDocInfer
			p.bump()
			name, err := p.expectIdent(tkName)
			if err != nil {
				return nil, err
			}
			return &InferType{typeBase{p.spanFrom(m)}, name}, nil
		}
		switch p.text() {
		case "fun", "async", "sync":
			f, err := p.parseFunType()
			if err != nil {
				return nil, err
			}
			return f, nil
		}
		t := &NameType{typeBase{p.curSpan()}, p.text()}
		p.bump()
		return t, nil
	case tkStringTemplateType:
		t := &TemplateType{typeBase{p.curSpan()}, p.text()}
		p.bump()
		return t, nil
	case tkDots:
		m := p.mark()
		p.bump()
		// parse_vararg_type: "..." and a name type, whatever the token.
		name := &NameType{typeBase{p.curSpan()}, p.text()}
		if p.cur == tkEOF {
			name.span = ast.Span{Start: p.cs, End: p.cs}
			name.Name = ""
		}
		p.bump()
		return &VarargNameType{typeBase{p.spanFrom(m)}, name}, nil
	case tkDocNew:
		return p.parseConstructor()
	}
	return nil, p.docError("expect type", p.curSpan())
}

func (p *parser) parseMappedType(m int) (Type, *Error) {
	p.state = psMapped
	t := &MappedType{}
	switch p.cur {
	case tkPlus, tkMinus:
		sign := p.text()
		p.bump()
		if err := p.expect(tkDocReadonly); err != nil {
			return nil, err
		}
		t.Readonly = sign + "readonly"
	case tkDocReadonly:
		p.bump()
		t.Readonly = "readonly"
	case tkLeftBracket:
	default:
		return nil, p.docError("expect mapped field", p.curSpan())
	}
	if err := p.expect(tkLeftBracket); err != nil {
		return nil, err
	}
	var err *Error
	if t.Param, err = p.expectIdent(tkName); err != nil {
		return nil, err
	}
	if err = p.expect(tkIn); err != nil {
		return nil, err
	}
	if t.In, err = p.parseType(); err != nil {
		return nil, err
	}
	if p.cur == tkDocAs {
		p.bump()
		if t.As, err = p.parseType(); err != nil {
			return nil, err
		}
	}
	if err = p.expect(tkRightBracket); err != nil {
		return nil, err
	}
	switch p.cur {
	case tkPlus, tkMinus:
		sign := p.text()
		p.bump()
		if err = p.expect(tkDocQuestion); err != nil {
			return nil, err
		}
		t.Optional = sign + "?"
	case tkDocQuestion:
		p.bump()
		t.Optional = "?"
	}
	if err = p.expect(tkColon); err != nil {
		return nil, err
	}
	if t.Value, err = p.parseType(); err != nil {
		return nil, err
	}
	if p.cur == tkSemicolon {
		p.bump()
	} else if p.cur != tkRightBrace {
		if err = p.expect(tkSemicolon); err != nil {
			return nil, err
		}
	}
	if err = p.expect(tkRightBrace); err != nil {
		return nil, err
	}
	p.state = psNormal
	t.span = p.spanFrom(m)
	return t, nil
}

func (p *parser) parseObjectOrMapped() (Type, *Error) {
	p.setState(stMapped)
	m := p.mark()
	p.bump()
	p.setState(stNormal)
	t := &ObjectType{}
	if p.cur != tkRightBrace {
		switch p.cur {
		case tkPlus, tkMinus, tkDocReadonly:
			return p.parseMappedType(m)
		case tkLeftBracket:
			if p.isMappedType() {
				return p.parseMappedType(m)
			}
		}
		f, err := p.parseTypedField()
		if err != nil {
			return nil, err
		}
		t.Fields = append(t.Fields, f)
		for p.cur == tkComma {
			p.bump()
			if p.cur == tkRightBrace {
				break
			}
			if f, err = p.parseTypedField(); err != nil {
				return nil, err
			}
			t.Fields = append(t.Fields, f)
		}
	}
	if err := p.expect(tkRightBrace); err != nil {
		return nil, err
	}
	t.span = p.spanFrom(m)
	return t, nil
}

// isMappedType looks ahead, on a copy of the lexer, for an "in" before a
// bracket in the rest of the comment (is_mapped_type).
func (p *parser) isMappedType() bool {
	l := p.lx
	for {
		switch l.lex() {
		case tkIn:
			return true
		case tkLeftBracket, tkRightBracket, tkEOF:
			return false
		}
	}
}

func (p *parser) parseTypedField() (*ObjectField, *Error) {
	m := p.mark()
	f := &ObjectField{}
	switch p.cur {
	case tkName:
		f.Name = p.text()
		p.bump()
		f.Optional = p.ifBump(tkDocQuestion)
	case tkLeftBracket:
		p.bump()
		k, err := p.parseType()
		if err != nil {
			return nil, err
		}
		f.Key = k
		if err := p.expect(tkRightBracket); err != nil {
			return nil, err
		}
		f.Optional = p.ifBump(tkDocQuestion)
	default:
		return nil, p.docError("expect name or [<number>] or [<string>]", p.curSpan())
	}
	if p.cur == tkColon {
		p.bump()
		t, err := p.parseType()
		if err != nil {
			return nil, err
		}
		f.Type = t
	}
	f.Span = p.spanFrom(m)
	return f, nil
}

func (p *parser) parseTuple() (Type, *Error) {
	m := p.mark()
	p.bump()
	t := &TupleType{}
	if p.cur != tkRightBracket {
		list, err := p.parseTypeList()
		if err != nil {
			return nil, err
		}
		t.Elems = list
	}
	if err := p.expect(tkRightBracket); err != nil {
		return nil, err
	}
	t.span = p.spanFrom(m)
	return t, nil
}

func (p *parser) parseFunType() (*FuncType, *Error) {
	m := p.mark()
	f := &FuncType{}
	if t := p.text(); p.cur != tkEOF && (t == "async" || t == "sync") {
		f.Async = t
		p.bump()
	}
	if p.cur == tkEOF || p.text() != "fun" {
		return nil, p.docError("expect fun", p.curSpan())
	}
	p.bump()
	var err *Error
	if p.cur == tkLt {
		if f.Generics, err = p.parseGenericDeclList(true); err != nil {
			return nil, err
		}
	}
	if err = p.expect(tkLeftParen); err != nil {
		return nil, err
	}
	if p.cur != tkRightParen {
		for first := true; first || p.cur == tkComma; first = false {
			if !first {
				p.bump()
			}
			fp, err := p.parseTypedParam()
			if err != nil {
				return nil, err
			}
			f.Params = append(f.Params, fp)
		}
	}
	if err = p.expect(tkRightParen); err != nil {
		return nil, err
	}
	if p.cur == tkColon {
		p.bump()
		f.HasReturns = true
		if p.cur == tkLeftParen {
			p.bump()
			f.ParenReturns = true
		}
		for first := true; first || p.cur == tkComma; first = false {
			if !first {
				p.bump()
			}
			r, err := p.parseFunReturn()
			if err != nil {
				return nil, err
			}
			f.Returns = append(f.Returns, r)
		}
		if f.ParenReturns {
			if err = p.expect(tkRightParen); err != nil {
				return nil, err
			}
		}
	}
	f.span = p.spanFrom(m)
	return f, nil
}

func (p *parser) parseFunReturn() (*FuncReturn, *Error) {
	m := p.mark()
	r := &FuncReturn{}
	if p.cur == tkDots {
		p.bump()
		r.Vararg = true
		r.Span = p.spanFrom(m)
		return r, nil
	}
	t, err := p.parseType()
	if err != nil {
		return nil, err
	}
	r.Type = t
	if n, ok := t.(*NameType); ok && p.cur == tkColon {
		p.bump()
		if r.Type, err = p.parseType(); err != nil {
			return nil, err
		}
		r.Name = n.Name
	} else if _, ok := t.(*VarargNameType); ok && p.cur == tkColon {
		p.bump()
		if r.Type, err = p.parseType(); err != nil {
			return nil, err
		}
	}
	r.Span = p.spanFrom(m)
	return r, nil
}

func (p *parser) parseTypedParam() (*FuncParam, *Error) {
	m := p.mark()
	fp := &FuncParam{}
	switch p.cur {
	case tkName, tkDots:
		fp.Vararg = p.cur == tkDots
		fp.Name = p.text()
		p.bump()
		fp.Optional = p.ifBump(tkDocQuestion)
	default:
		return nil, p.docError("expect name or ...", p.curSpan())
	}
	if p.cur == tkColon {
		p.bump()
		t, err := p.parseType()
		if err != nil {
			return nil, err
		}
		fp.Type = t
	}
	fp.Span = p.spanFrom(m)
	return fp, nil
}

func (p *parser) parseSuffixed(t Type, m int) (Type, *Error) {
	onlyArray := false
	for {
		switch p.cur {
		case tkLeftBracket:
			p.bump()
			var index Type
			if p.cur == tkString || p.cur == tkInt || p.cur == tkName {
				var err *Error
				if index, err = p.parseType(); err != nil {
					return nil, err
				}
			}
			if err := p.expect(tkRightBracket); err != nil {
				return nil, err
			}
			if index != nil {
				t = &IndexType{typeBase{p.spanFrom(m)}, t, index}
			} else {
				t = &ArrayType{typeBase{p.spanFrom(m)}, t}
			}
			onlyArray = true
		case tkLt:
			if onlyArray || !isNameKind(t) {
				return t, nil
			}
			p.bump()
			args, err := p.parseTypeList()
			if err != nil {
				return nil, err
			}
			if err := p.expect(tkGt); err != nil {
				return nil, err
			}
			t = &GenericType{typeBase{p.spanFrom(m)}, t, args}
		case tkDots:
			if onlyArray || !isNameKind(t) {
				return t, nil
			}
			p.bump()
			return &VariadicType{typeBase{p.spanFrom(m)}, t}, nil
		default:
			return t, nil
		}
	}
}

func (p *parser) parseMultiLineUnion() (Type, *Error) {
	m := p.mark()
	u := &MultiLineUnionType{}
	for p.cur == tkDocContinueOr {
		p.bump()
		im := p.mark()
		t, err := p.parseSubType(1)
		if err != nil {
			return nil, err
		}
		item := &UnionItem{Type: t}
		item.Span = p.spanFrom(im)
		if p.cur != tkDocContinueOr {
			p.setState(stDescription)
			item.Desc = p.parseDescription()
			p.setState(stNormal)
		}
		u.Items = append(u.Items, item)
	}
	u.span = p.spanFrom(m)
	return u, nil
}

func (p *parser) parseConstructor() (Type, *Error) {
	newSpan := p.curSpan()
	if err := p.expect(tkDocNew); err != nil {
		return nil, err
	}
	t, err := p.parseSubType(0)
	if err != nil {
		return nil, err
	}
	f, ok := t.(*FuncType)
	if !ok {
		err := p.docError("new keyword must be followed by function type", newSpan)
		p.errs = append(p.errs, err)
		return nil, err
	}
	f.New = true
	f.span.Start = newSpan.Start
	return f, nil
}
