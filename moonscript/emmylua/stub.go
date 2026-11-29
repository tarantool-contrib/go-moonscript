package emmylua

// The rendering of the stub.

import (
	"sort"
	"strconv"
	"strings"

	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
)

var luaKeywords = map[string]bool{
	"and": true, "break": true, "do": true, "else": true, "elseif": true, "end": true,
	"false": true, "for": true, "function": true, "goto": true, "if": true, "in": true,
	"local": true, "nil": true, "not": true, "or": true, "repeat": true, "return": true,
	"then": true, "true": true, "until": true, "while": true,
}

func isIdent(s string) bool {
	if s == "" || luaKeywords[s] || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isNameByte(s[i]) {
			return false
		}
	}
	return true
}

// index returns prefix.key, or prefix["key"] for a key that is not a
// name.
func index(prefix, key string) string {
	if isIdent(key) {
		return prefix + "." + key
	}
	return prefix + "[" + strconv.Quote(key) + "]"
}

// fieldName is the name of a @field: key, or ["key"].
func fieldName(key string) string {
	if isIdent(key) && !fieldWords[key] {
		return key
	}
	return "[" + strconv.Quote(key) + "]"
}

// fieldWords are the words a @field reads before its name.
var fieldWords = map[string]bool{"private": true, "protected": true, "public": true, "package": true, "readonly": true}

type writer struct {
	m      *module
	b      strings.Builder
	locals map[string]bool
	// annotate: for the compiled Lua, whose destructured parameters have
	// names the stub does not know
	annotate bool
}

func (w *writer) line(s string) {
	w.b.WriteString(s)
	w.b.WriteByte('\n')
}

func (w *writer) blank() {
	if s := w.b.String(); s != "" && !strings.HasSuffix(s, "\n\n") {
		w.b.WriteByte('\n')
	}
}

// local returns a fresh stub local name based on name.
func (w *writer) local(name string) string {
	if !isIdent(name) {
		var b strings.Builder
		for i := 0; i < len(name); i++ {
			if isNameByte(name[i]) {
				b.WriteByte(name[i])
			}
		}
		name = b.String()
		if name == "" || name[0] >= '0' && name[0] <= '9' {
			name = "_" + name
		}
	}
	for luaKeywords[name] || w.locals[name] {
		name += "_"
	}
	w.locals[name] = true
	return name
}

// written writes the lines of a written block; skip filters out the lines
// that go elsewhere.
func (w *writer) written(b *block, skip func(*docLine) bool) {
	if b == nil {
		return
	}
	w.m.used[b] = true
	for i := range b.lines {
		if skip != nil && skip(&b.lines[i]) {
			continue
		}
		w.line(b.lines[i].text)
	}
}

// withClass writes a written block that belongs to a class, with the
// generated @class line class unless the block has its own: after the
// descriptions the block starts with, before its tags (a @field must
// follow its @class).
func (w *writer) withClass(b *block, class string, skip func(*docLine) bool) {
	if b.has("class") {
		w.written(b, skip)
		return
	}
	lead := 0
	if b != nil {
		for lead < len(b.lines) && b.lines[lead].tag == "" {
			lead++
		}
	}
	w.written(b, func(l *docLine) bool { return l.index >= lead || skip != nil && skip(l) })
	w.line(class)
	w.written(b, func(l *docLine) bool { return l.index < lead || skip != nil && skip(l) })
}

// param is a parameter of a function.
type param struct {
	name         string // "..." for the varargs
	optional     bool
	destructured bool // a table destructured: named arg<position>
}

// docKeywords are the words of emmylua's doc lexer that cannot be the
// name of a @param.
var docKeywords = map[string]bool{
	"true": true, "false": true, "keyof": true, "extends": true, "as": true, "in": true,
	"and": true, "or": true, "else": true, "new": true, "infer": true,
}

func params(fn *ast.Node) []param {
	var out []param
	args := asNode(fn.At(2))
	for i, a := range args.Items {
		arg := asNode(a)
		if arg == nil {
			continue
		}
		p := param{optional: arg.At(2) != nil}
		switch t := arg.At(1).(type) {
		case string:
			p.name = t
		case *ast.Node:
			if t.Kind() == "self" || t.Kind() == "self_class" {
				p.name, _ = t.At(2).(string)
			} else {
				p.name = "arg" + strconv.Itoa(i+1)
				p.destructured = true
			}
		}
		out = append(out, p)
	}
	return out
}

// valueParams returns the parameters of a function value outside a class:
// a fat arrow takes self first.
func valueParams(fn *ast.Node) []param {
	ps := params(fn)
	if fn.At(4) == "fat" {
		ps = append([]param{{name: "self"}}, ps...)
	}
	return ps
}

// valueSelf is the generated @param of the self of a function value
// outside a class: a fat arrow's, of no known type.
func valueSelf(fn *ast.Node) []docLine {
	if fn.At(4) == "fat" {
		return []docLine{selfParam("any")}
	}
	return nil
}

func paramList(ps []param) string {
	names := make([]string, len(ps))
	for i, p := range ps {
		names[i] = p.name
	}
	return strings.Join(names, ", ")
}

// returns counts the values a function returns: the most of its return
// statements and of its implicit return (0 when it returns nothing), and
// whether one of them ends in a call or ..., which returns a number of
// values more that is not known.
func returns(fn *ast.Node) (n int, more bool) {
	body := asNode(fn.At(5))
	add := func(k int, m bool) {
		n = max(n, k)
		more = more || m
	}
	var walk func(v any)
	walk = func(v any) {
		s, ok := v.(*ast.Node)
		if !ok || s == nil {
			return
		}
		switch s.Kind() {
		case "fndef", "class":
			return
		case "return":
			if e, ok := s.At(2).(*ast.Node); ok {
				one := e
				if e.Kind() == "explist" && e.Len() == 2 {
					if n := asNode(e.At(2)); n != nil {
						one = n
					}
				}
				switch one.Kind() {
				case "if", "unless", "switch":
					// return if ...: each branch returns its values
					if k, m, ok := tail(one); ok {
						add(k, m)
					}
				default:
					add(results(e))
				}
			}
			return
		}
		for _, it := range s.Items {
			walk(it)
		}
	}
	if body == nil {
		return 0, false
	}
	for _, s := range body.Items {
		walk(s)
	}
	if body.Len() > 0 {
		if k, m, ok := tail(body.Last()); ok {
			add(k, m)
		}
	}
	return n, more
}

// results counts the values of an expression or of an explist, and tells
// whether the last one is a call or ..., which gives a number of values
// that is not known (none counted for it).
func results(e any) (n int, more bool) {
	if l := asNode(e); l != nil && l.Kind() == "explist" {
		n = l.Len() - 1
		if n > 0 && multiValued(l.Last()) {
			return n - 1, true
		}
		return n, false
	}
	if multiValued(e) {
		return 0, true
	}
	return 1, false
}

// multiValued reports whether an expression gives all its values to the
// list it ends: a call (not in parentheses) or ....
func multiValued(e any) bool {
	if s, ok := e.(string); ok {
		return s == "..."
	}
	n := asNode(e)
	if n == nil || n.Kind() != "chain" {
		return false
	}
	last := asNode(n.Last())
	return last != nil && last.Kind() == "call"
}

// implicitValue reports whether the last statement of a body returns a
// value implicitly.
func implicitValue(v any) bool {
	_, _, ok := tail(v)
	return ok
}

// tail counts the values the last statement of a body returns implicitly
// as results does; ok is false when it returns none.
func tail(v any) (n int, more, ok bool) {
	if s, isStr := v.(string); isStr {
		// @, @@ and ...
		n, more = results(s)
		return n, more, true
	}
	s, isNode := v.(*ast.Node)
	if !isNode || s == nil {
		return 0, false, false
	}
	branch := func(b *ast.Node) {
		if b == nil || b.Len() == 0 {
			return
		}
		if k, m, o := tail(b.Last()); o {
			n, more, ok = max(n, k), more || m, true
		}
	}
	switch s.Kind() {
	case "if", "unless":
		for _, it := range s.Rest(3) {
			b := asNode(it)
			if b != nil && (b.Kind() == "elseif" || b.Kind() == "else") {
				b = asNode(b.Last())
			}
			branch(b)
		}
		return n, more, ok
	case "switch":
		for _, it := range asNode(s.At(3)).Items {
			if c := asNode(it); c != nil {
				branch(asNode(c.Last()))
			}
		}
		return n, more, ok
	case "do":
		branch(asNode(s.At(2)))
		return n, more, ok
	case "with":
		// its subject, unless its block ends with a return
		if body := asNode(s.At(3)); body != nil && body.Len() > 0 {
			if last := asNode(body.Last()); last != nil && last.Kind() == "return" {
				return 0, false, false
			}
		}
		return 1, false, true
	case "class":
		return 1, false, true
	case "decorated":
		dec := asNode(s.At(3))
		if dec != nil && (dec.Kind() == "if" || dec.Kind() == "unless") {
			return tail(s.At(2))
		}
		return 0, false, false
	case "explist":
		n, more = results(s)
		return n, more, true
	}
	if isExpression(s) {
		n, more = results(s)
		return n, more, true
	}
	return 0, false, false
}

// funcDoc writes the annotations of a function: the written ones as they
// are, then the generated ones they do not replace (each @param a written
// @param of the same name replaces, the @return lines all written @return
// lines replace).
func (w *writer) funcDoc(doc *block, fn *ast.Node, pre []docLine) {
	w.funcDocs(doc, fn, pre, true)
}

// funcDocs is funcDoc, without the generated @return lines unless rets
// (a constructor's values are dropped).
func (w *writer) funcDocs(doc *block, fn *ast.Node, pre []docLine, rets bool) {
	w.written(doc, nil)
	w.generated(doc, fn, pre, rets)
}

// generated writes the generated annotations of a function that the
// written block doc does not replace: pre (self), the parameters and,
// with rets, the results.
func (w *writer) generated(doc *block, fn *ast.Node, pre []docLine, rets bool) {
	for _, l := range pre {
		if doc.find(l.tag, l.name) == nil {
			w.line(l.text)
		}
	}
	for _, p := range params(fn) {
		if doc.find("param", p.name) != nil || docKeywords[p.name] || p.destructured && w.annotate {
			continue
		}
		opt := ""
		if p.optional {
			opt = "?"
		}
		w.line("---@param " + p.name + opt + " any")
	}
	if rets && !doc.has("return") {
		n, more := returns(fn)
		for range n {
			w.line("---@return any")
		}
		if more {
			w.line("---@return any ...")
		}
	}
}

// fieldType is the type of a value member: the @type of its block, or
// any.
func fieldType(doc *block) string {
	if l := doc.find("type", ""); l != nil && l.typ != "" {
		return l.typ
	}
	return "any"
}

// Stub renders the stub of the module.
func (m *module) stub(opts Options) string {
	w := &writer{m: m, locals: map[string]bool{}}
	// no module name: emmylua (0.25.1) registers a file that names its
	// module after the module's other files, so the compiled Lua of the
	// module, when it is visible too, would win over the stub
	w.line("---@meta")
	for _, name := range m.globals {
		w.locals[name] = true
		if v := m.gvals[name].val; v.kind == itemClass && !v.cls.global {
			v.cls.global = true
			v.cls.clocal = name
		}
	}
	for _, b := range m.free {
		if b.definesTypes() {
			w.blank()
			w.written(b, nil)
		}
	}
	for _, c := range m.classes {
		w.class(c)
	}
	for _, name := range m.globals {
		w.global(name, m.gvals[name].val)
	}
	var ret string
	if m.ret != nil {
		ret = w.ret(m.ret, opts.Module)
	}
	// the type declarations bound to what the stub does not declare
	for _, b := range m.sortedDocs() {
		if !m.used[b] && b.definesTypes() {
			w.blank()
			w.written(b, nil)
		}
	}
	if ret != "" {
		w.blank()
		w.line("return " + ret)
	}
	return w.b.String()
}

func (m *module) sortedDocs() []*block {
	var out []*block
	for _, b := range m.docs {
		out = append(out, b)
	}
	sortBlocks(out)
	return out
}

// sortBlocks sorts blocks in source order.
func sortBlocks(bs []*block) {
	sort.Slice(bs, func(i, j int) bool { return bs[i].first < bs[j].first })
}

// capture returns the lines f writes.
func (w *writer) capture(f func()) []string {
	saved := w.b
	w.b = strings.Builder{}
	f()
	out := strings.Split(strings.TrimSuffix(w.b.String(), "\n"), "\n")
	w.b = saved
	if len(out) == 1 && out[0] == "" {
		return nil
	}
	return out
}

func (w *writer) lines(ls []string) {
	for _, l := range ls {
		w.line(l)
	}
}

// classDocs returns the annotations of a class's instances and of its
// class object. For the compiled Lua (annotate), the values of the base
// are left to the table that holds them.
func (w *writer) classDocs(c *class, annotate bool) (instance, object []string) {
	m := w.m
	statics := map[string]bool{}
	for _, s := range c.statics {
		statics[s.key] = true
	}
	// the written lines of the class block about the class object: the
	// constructor's overloads and the fields of class variables
	var classLines []docLine
	routed := map[*docLine]bool{}
	if c.doc != nil {
		var unit []*docLine
		flush := func() {
			if len(unit) > 0 && (unit[0].tag == "overload" || unit[0].tag == "field" && statics[unit[0].name]) {
				for _, l := range unit {
					classLines = append(classLines, *l)
					routed[l] = true
				}
			}
			unit = nil
		}
		for i := range c.doc.lines {
			l := &c.doc.lines[i]
			if len(unit) > 0 && (l.tag == "|" || l.tag == "" && unit[0].tag != "") {
				unit = append(unit, l)
				continue
			}
			flush()
			unit = []*docLine{l}
		}
		flush()
	}
	written := func(name string) bool { return c.doc.find("field", name) != nil }
	fieldLine := func(mem *member, opt string) {
		w.line("---@field " + fieldName(mem.key) + opt + " " + fieldType(mem.doc))
		if mem.doc != nil {
			m.used[mem.doc] = true
		}
	}

	instance = w.capture(func() {
		super := ""
		switch {
		case c.parent != nil:
			super = ": " + c.parent.typ
		case c.extern != "":
			super = ": " + c.extern
		}
		w.withClass(c.doc, "---@class "+c.typ+super, func(l *docLine) bool { return routed[l] })
		for _, f := range c.fields {
			if !written(f.key) {
				opt := ""
				if f.optional {
					opt = "?"
				}
				fieldLine(f, opt)
			}
		}
		for _, f := range c.methods {
			switch {
			case written(f.key):
			case f.shadowed:
				// a field of the instances may hide the method
				w.line("---@field " + fieldName(f.key) + " any")
			case f.fn == nil && !annotate:
				fieldLine(f, optMark(f))
			}
		}
		if !written("__class") {
			w.line("---@field __class " + c.classType())
		}
	})

	object = w.capture(func() {
		super := ""
		switch {
		case c.parent != nil:
			super = ": " + c.parent.classType()
		case c.extern != "":
			super = ": " + c.extern + ".Class"
		}
		w.line("---@class " + c.classType() + super)
		hasOverload := false
		for _, l := range classLines {
			w.line(l.text)
			hasOverload = hasOverload || l.tag == "overload"
		}
		if !hasOverload {
			w.line("---@overload " + w.ctorType(c))
		}
		for _, s := range c.statics {
			switch {
			case written(s.key):
			case s.fn == nil:
				fieldLine(s, optMark(s))
			case annotate:
				// the compiled Lua assigns the function to the class
				// object, which does not declare a member
				self := ""
				if s.fn.At(4) == "fat" {
					self = c.classType()
				}
				w.line("---@field " + fieldName(s.key) + " " + funcType(s.fn, s.doc, self))
			}
		}
		// the machinery, unless the class sets it
		machinery := func(name, typ string) {
			if !statics[name] && !written(name) {
				w.line("---@field " + name + " " + typ)
			}
		}
		if !c.unnamed {
			machinery("__name", "string")
		}
		machinery("__base", c.typ)
		switch {
		case c.parent != nil:
			machinery("__parent", c.parent.classType())
		case c.extern != "":
			machinery("__parent", c.extern+".Class")
		}
		if (c.ctor == nil || annotate || c.inherited()) && !statics["__init"] {
			w.line("---@field __init " + w.initType(c))
		}
		if !written("__inherited") && !statics["__inherited"] {
			w.line("---@field __inherited? fun(self: " + c.classType() + ", child: table)")
		}
	})
	return instance, object
}

// optMark is "?" for an optional member.
func optMark(m *member) string {
	if m.optional {
		return "?"
	}
	return ""
}

func (w *writer) class(c *class) {
	c.local = w.local(c.name)
	if !c.global {
		c.clocal = w.local(c.name + "Class")
	}
	instance, object := w.classDocs(c, false)

	// the instances
	w.blank()
	w.lines(instance)
	w.line("local " + c.local + " = {}")
	for _, f := range c.methods {
		if f.fn == nil || f.shadowed {
			continue
		}
		w.blank()
		w.funcDoc(f.doc, f.fn, nil)
		w.method(c.local, f.key, f.fn, f.fn.At(4) == "fat")
	}

	// the class object
	w.blank()
	w.lines(object)
	if c.global {
		w.line(c.clocal + " = {}")
	} else {
		w.line("local " + c.clocal + " = {}")
	}
	if c.ctor != nil && !c.inherited() {
		w.blank()
		w.funcDocs(c.ctor.doc, c.ctor.fn, []docLine{selfParam(c.typ)}, false)
		ps := append([]param{{name: "self"}}, params(c.ctor.fn)...)
		w.line("function " + c.clocal + ".__init(" + paramList(ps) + ") end")
	}
	for _, s := range c.statics {
		if s.fn == nil {
			continue
		}
		w.blank()
		w.funcDoc(s.doc, s.fn, nil)
		w.method(c.clocal, s.key, s.fn, s.fn.At(4) == "fat")
	}
}

func selfParam(typ string) docLine {
	return docLine{text: "---@param self " + typ, tag: "param", name: "self"}
}

// funcName reports whether target can be the name of a function
// declaration (a.b.c, no index).
func funcName(target string) bool { return !strings.ContainsAny(target, `["`) }

// method writes the declaration of a function member.
func (w *writer) method(owner, key string, fn *ast.Node, fat bool) {
	ps := params(fn)
	switch {
	case isIdent(key) && fat:
		w.line("function " + owner + ":" + key + "(" + paramList(ps) + ") end")
	case isIdent(key):
		w.line("function " + owner + "." + key + "(" + paramList(ps) + ") end")
	default:
		if fat {
			ps = append([]param{{name: "self"}}, ps...)
		}
		w.line(index(owner, key) + " = function(" + paramList(ps) + ") end")
	}
}

// signature returns the parameter list of a function type for fn's
// parameters, typed by the written @param lines of doc.
func signature(fn *ast.Node, doc *block) []string {
	var out []string
	for _, p := range params(fn) {
		typ, opt := "any", p.optional
		if l := doc.find("param", p.name); l != nil {
			if l.typ != "" {
				typ = l.typ
			}
			opt = opt || l.optional
		}
		if p.name == "..." {
			out = append(out, "...: "+typ)
			continue
		}
		q := ""
		if opt {
			q = "?"
		}
		name := p.name
		if docKeywords[name] {
			// the names of a function type are free
			name = "_" + name
		}
		out = append(out, name+q+": "+typ)
	}
	return out
}

// funcType is the function type of fn, typed by the written annotations
// of doc, with a first parameter self of type self ("" for none).
func funcType(fn *ast.Node, doc *block, self string) string {
	ps := signature(fn, doc)
	if self != "" {
		ps = append([]string{"self: " + self}, ps...)
	}
	var rets []string
	if doc.has("return") {
		for _, l := range doc.lines {
			if l.tag == "return" {
				typ := l.typ
				if typ == "" {
					typ = "any"
				}
				rets = append(rets, typ)
			}
		}
	} else {
		n, more := returns(fn)
		for range n {
			rets = append(rets, "any")
		}
		if more {
			rets = append(rets, "any...")
		}
	}
	t := "fun(" + strings.Join(ps, ", ") + ")"
	if len(rets) > 0 {
		t += ": " + strings.Join(rets, ", ")
	}
	return t
}

// ctorType is the type of the constructor call, the class object's
// overload.
func (w *writer) ctorType(c *class) string {
	ctor, known := c.ctorFn()
	switch {
	case ctor != nil:
		return "fun(" + strings.Join(signature(ctor.fn, ctor.doc), ", ") + "): " + c.typ
	case !known:
		return "fun(...: any): " + c.typ
	}
	return "fun(): " + c.typ
}

// initType is the type of __init when the class has no new, or an
// __inherited may replace it.
func (w *writer) initType(c *class) string {
	if c.inherited() {
		return "function"
	}
	ctor, known := c.ctorFn()
	ps := []string{"self: " + c.typ}
	switch {
	case ctor != nil:
		ps = append(ps, signature(ctor.fn, ctor.doc)...)
	case !known:
		ps = append(ps, "...: any")
	}
	return "fun(" + strings.Join(ps, ", ") + ")"
}

// global declares an exported global.
func (w *writer) global(name string, v *item) {
	switch v.kind {
	case itemClass:
		v.local = v.cls.clocal
	case itemFunc:
		w.blank()
		w.funcDoc(v.doc, v.fn, valueSelf(v.fn))
		w.line("function " + name + "(" + paramList(valueParams(v.fn)) + ") end")
		v.local = name
	case itemTable:
		w.blank()
		w.written(v.doc, nil)
		w.line(name + " = {}")
		v.local = name
		w.fields(name, v, 0)
	case itemRequire:
		w.blank()
		w.line(name + " = " + requireExpr(v))
		v.local = name
	default:
		w.blank()
		w.valueDoc(v.doc)
		w.line(name + " = nil")
		v.local = name
	}
}

func requireExpr(v *item) string {
	e := "require(" + strconv.Quote(v.mod) + ")"
	for _, p := range v.path {
		e = index(e, p)
	}
	return e
}

// valueDoc writes the annotations of a value: the written block and, unless
// it has a @type, ---@type any.
func (w *writer) valueDoc(doc *block) {
	w.written(doc, nil)
	if !doc.has("type") {
		w.line("---@type any")
	}
}

const maxDepth = 8

// fields declares the fields of a table item held by prefix.
func (w *writer) fields(prefix string, t *item, depth int) {
	for _, f := range t.fields {
		target := index(prefix, f.key)
		v := f.item
		doc := f.doc
		if doc == nil {
			doc = v.doc
		}
		switch {
		case v.local != "":
			w.blank()
			w.line(target + " = " + v.local)
		case v.kind == itemClass:
			w.blank()
			w.line(target + " = " + v.cls.clocal)
		case v.kind == itemFunc:
			w.blank()
			w.funcDoc(doc, v.fn, valueSelf(v.fn))
			if funcName(target) {
				w.line("function " + target + "(" + paramList(valueParams(v.fn)) + ") end")
			} else {
				w.line(target + " = function(" + paramList(valueParams(v.fn)) + ") end")
			}
			v.local = target
		case v.kind == itemTable && depth < maxDepth:
			w.blank()
			w.written(doc, nil)
			w.line(target + " = {}")
			v.local = target
			w.fields(target, v, depth+1)
		case v.kind == itemRequire:
			w.blank()
			w.line(target + " = " + requireExpr(v))
		default:
			w.blank()
			w.valueDoc(doc)
			w.line(target + " = nil")
		}
	}
}

// ret declares the value the module returns and returns its expression.
func (w *writer) ret(v *item, module string) string {
	switch {
	case v.local != "":
		return v.local
	case v.kind == itemClass:
		return v.cls.clocal
	case v.kind == itemRequire:
		return requireExpr(v)
	}
	name := w.local("M")
	w.blank()
	switch v.kind {
	case itemFunc:
		w.funcDoc(v.doc, v.fn, valueSelf(v.fn))
		w.line("local function " + name + "(" + paramList(valueParams(v.fn)) + ") end")
	case itemTable:
		if t := typeName(module); module != "" && !w.m.types[t] {
			w.withClass(v.doc, "---@class "+t, nil)
		} else {
			w.written(v.doc, nil)
		}
		w.line("local " + name + " = {}")
		v.local = name
		w.fields(name, v, 0)
	default:
		w.valueDoc(v.doc)
		w.line("local " + name)
	}
	v.local = name
	return name
}
