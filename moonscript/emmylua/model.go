package emmylua

// The model of a module: what the stub declares, read from the parse tree
// (the structure MoonScript compiles: classes, functions, the exported
// globals and the value the file returns).

import (
	"maps"
	"strings"

	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
)

type itemKind int

const (
	itemAny     itemKind = iota
	itemFunc             // fn
	itemClass            // cls
	itemTable            // fields
	itemRequire          // mod, path
)

// item is a value the stub declares.
type item struct {
	kind   itemKind
	fn     *ast.Node // fndef
	cls    *class
	fields []*field
	mod    string   // require: the module name
	path   []string // require: the fields read from the module
	doc    *block

	// the stub local (or global, or field) holding it, once declared
	local string
}

type field struct {
	key  string
	item *item
	doc  *block
}

func (it *item) field(key string) *field {
	for _, f := range it.fields {
		if f.key == key {
			return f
		}
	}
	return nil
}

func (it *item) setField(key string, v *item, doc *block) {
	if f := it.field(key); f != nil {
		f.item, f.doc = v, doc
		return
	}
	it.fields = append(it.fields, &field{key: key, item: v, doc: doc})
}

// member is a member of a class.
type member struct {
	key      string
	fn       *ast.Node // fndef, nil for a value
	doc      *block
	optional bool // instance fields assigned outside new
}

// class is a class declaration.
type class struct {
	node   *ast.Node
	name   string // the class name (__name)
	typ    string // the instance type; the class object's is typ + ".Class"
	doc    *block
	parent *class  // a class of the module
	extern string  // or the name of a class of another module
	ctor   *member // new
	// instances: methods and values of the base, fields
	methods []*member
	fields  []*member
	// the class object: class variables and functions
	statics []*member

	global bool
	local  string // the stub local of the instance table
	clocal string // the stub local (or global) of the class object
}

func (c *class) classType() string { return c.typ + ".Class" }

// module is the model of a module.
type module struct {
	src     *source
	docs    map[any]*block
	free    []*block
	used    map[*block]bool
	classes []*class
	types   map[string]bool // instance type names taken

	name    string           // the module's name, "" when unknown
	syms    map[string]*item // top-level locals
	globals []string         // exported names, in order
	gvals   map[string]*item
	ret     *item // the value the file returns, nil for none
}

// newModule reads the module of tree; name is its name ("" unknown),
// which an anonymous class the module returns is named after.
func newModule(src *source, tree *ast.Node, name string) *module {
	docs, free := bind(src, tree)
	m := &module{
		src: src, docs: docs, free: free, used: map[*block]bool{},
		types: map[string]bool{}, syms: map[string]*item{}, gvals: map[string]*item{},
		name: name,
	}
	m.statements(tree)
	return m
}

func (m *module) doc(n any) *block {
	if n == nil {
		return nil
	}
	return m.docs[n]
}

// exportMode is the state of `export`: names exported so far, and
// export * / export ^.
type exportMode struct {
	names map[string]bool
	all   string // "", "*" or "^"
}

func (e *exportMode) exported(name string) bool {
	switch {
	case e.names[name]:
		return true
	case e.all == "*":
		return true
	case e.all == "^":
		return name != "" && name[0] >= 'A' && name[0] <= 'Z'
	}
	return false
}

func (m *module) statements(tree *ast.Node) {
	m.block(tree.Items, &exportMode{names: map[string]bool{}}, true)
}

// block reads the statements of the file (root) or of a do block in it,
// whose exports are the module's too.
func (m *module) block(stms []any, exp *exportMode, root bool) {
	for i, s := range stms {
		stm, ok := s.(*ast.Node)
		if !ok {
			continue
		}
		last := root && i == len(stms)-1
		doc := m.doc(stm)
		switch stm.Kind() {
		case "do":
			// its locals are its own
			syms := m.syms
			m.syms = maps.Clone(syms)
			inner := &exportMode{names: maps.Clone(exp.names), all: exp.all}
			if body := asNode(stm.At(2)); body != nil {
				m.block(body.Items, inner, false)
			}
			m.syms = syms
		case "class":
			anon := ""
			if last && stm.At(2) == false {
				anon = m.name
			}
			c := m.addClass(stm, doc, anon)
			if c == nil {
				break
			}
			if _, ok := stm.At(2).(string); ok {
				m.syms[c.name] = &item{kind: itemClass, cls: c}
			}
			if exp.exported(c.name) {
				m.setGlobal(c.name, &item{kind: itemClass, cls: c})
			}
			if last {
				m.ret = &item{kind: itemClass, cls: c}
			}
		case "assign":
			m.assign(stm, doc, exp)
		case "export":
			m.export(stm, doc, exp)
		case "import":
			m.importStm(stm)
		case "return":
			if e := stm.At(2); e != nil && e != "" {
				if en, ok := e.(*ast.Node); ok && en.Kind() == "explist" {
					e = en.At(2)
				}
				m.ret = m.returned(e, doc)
			}
		case "with":
			if last {
				m.ret = m.withValue(stm, doc)
			}
		default:
			if last && isExpression(stm) {
				m.ret = m.returned(stm, doc)
			}
		}
	}
}

// returned is the item of the value the file returns, nil for nil. An
// anonymous class is named after the module.
func (m *module) returned(v any, doc *block) *item {
	if name, ok := refName(v); ok && name == "nil" {
		return nil
	}
	if n := asNode(v); n != nil && n.Kind() == "class" && n.At(2) == false {
		if c := m.addClass(n, doc, m.name); c != nil {
			return &item{kind: itemClass, cls: c}
		}
	}
	return m.value(v, doc)
}

// isExpression reports whether a statement is a value the file returns
// when it is the last one (the root's implicit return).
func isExpression(stm *ast.Node) bool {
	switch stm.Kind() {
	case "ref", "chain", "table", "string", "number", "fndef", "exp", "parens", "self",
		"comprehension", "tblcomprehension", "minus", "not", "length", "bitnot":
		return true
	}
	return false
}

// withValue is the value of `with x` as the last statement: x.
func (m *module) withValue(stm *ast.Node, doc *block) *item {
	subject := stm.At(2)
	if a, ok := subject.(*ast.Node); ok && a.Kind() == "assign" {
		names, values := asNode(a.At(2)), asNode(a.At(3))
		if names.Len() == 1 && values.Len() == 1 {
			v := m.value(values.At(1), doc)
			if name, ok := refName(names.At(1)); ok {
				m.syms[name] = v
			}
			m.withFields(v, stm)
			return v
		}
		return &item{}
	}
	v := m.value(subject, doc)
	m.withFields(v, stm)
	return v
}

// withFields records the `.name = value` assignments of a with block on
// the table it is about.
func (m *module) withFields(v *item, stm *ast.Node) {
	if v.kind != itemTable {
		return
	}
	body, _ := stm.At(3).(*ast.Node)
	if body == nil {
		return
	}
	for _, s := range body.Items {
		a, ok := s.(*ast.Node)
		if !ok || a.Kind() != "assign" {
			continue
		}
		names, values := asNode(a.At(2)), asNode(a.At(3))
		for i, t := range names.Items {
			c, ok := t.(*ast.Node)
			if !ok || c.Kind() != "chain" || c.Len() != 2 {
				continue
			}
			if d, ok := c.At(2).(*ast.Node); ok && d.Kind() == "dot" {
				key, _ := d.At(2).(string)
				var val *item
				doc := m.doc(a)
				if i < values.Len() {
					val = m.value(values.At(i+1), doc)
				} else {
					val = &item{}
				}
				v.setField(key, val, doc)
			}
		}
	}
}

func asNode(v any) *ast.Node { n, _ := v.(*ast.Node); return n }

func refName(v any) (string, bool) {
	n, ok := v.(*ast.Node)
	if !ok || n.Kind() != "ref" {
		return "", false
	}
	s, ok := n.At(2).(string)
	return s, ok
}

func (m *module) setGlobal(name string, v *item) {
	if _, ok := m.gvals[name]; !ok {
		m.globals = append(m.globals, name)
	}
	m.gvals[name] = v
}

func (m *module) assign(stm *ast.Node, doc *block, exp *exportMode) {
	names, values := asNode(stm.At(2)), asNode(stm.At(3))
	for i, t := range names.Items {
		var v any
		if i < values.Len() {
			v = values.At(i + 1)
		}
		if name, ok := refName(t); ok {
			var val *item
			if cn, ok := v.(*ast.Node); ok && cn.Kind() == "class" {
				c := m.addClass(cn, doc, name)
				if c == nil {
					continue
				}
				val = &item{kind: itemClass, cls: c}
			} else if v != nil {
				val = m.value(v, doc)
			} else {
				val = &item{}
			}
			if names.Len() > 1 {
				// a, b = f!: one value each, typed by nothing
				if values.Len() != names.Len() {
					val = &item{}
				}
			}
			m.syms[name] = val
			if exp.exported(name) {
				m.setGlobal(name, val)
			}
			continue
		}
		// M.name = value on a table of the module
		c, ok := t.(*ast.Node)
		if !ok || c.Kind() != "chain" || c.Len() != 3 {
			continue
		}
		base, ok := refName(c.At(2))
		if !ok {
			continue
		}
		tbl := m.syms[base]
		if gv, ok := m.gvals[base]; ok && tbl == nil {
			tbl = gv
		}
		d, ok := c.At(3).(*ast.Node)
		if tbl == nil || tbl.kind != itemTable || !ok || d.Kind() != "dot" {
			continue
		}
		key, _ := d.At(2).(string)
		val := &item{}
		if v != nil {
			val = m.value(v, doc)
		}
		tbl.setField(key, val, doc)
	}
}

func (m *module) export(stm *ast.Node, doc *block, exp *exportMode) {
	switch k := stm.At(2).(type) {
	case string:
		switch k {
		case "class":
			cn := asNode(stm.At(3))
			c := m.addClass(cn, doc, "")
			if c != nil {
				m.setGlobal(c.name, &item{kind: itemClass, cls: c})
			}
		case "*", "^":
			exp.all = k
		}
	case *ast.Node:
		values := asNode(stm.At(3))
		for i, n := range k.Items {
			name, ok := n.(string)
			if !ok {
				continue
			}
			exp.names[name] = true
			if values == nil {
				continue
			}
			var val *item
			if v := values.At(i + 1); v != nil {
				if cn, ok := v.(*ast.Node); ok && cn.Kind() == "class" {
					c := m.addClass(cn, doc, name)
					if c == nil {
						continue
					}
					val = &item{kind: itemClass, cls: c}
				} else {
					val = m.value(v, doc)
				}
			} else {
				val = &item{}
			}
			m.syms[name] = val
			m.setGlobal(name, val)
		}
	}
}

// importStm: import a, b from x reads fields of x.
func (m *module) importStm(stm *ast.Node) {
	names := asNode(stm.At(2))
	src := m.value(stm.At(3), nil)
	for _, n := range names.Items {
		var name string
		switch t := n.(type) {
		case string:
			name = t
		case *ast.Node:
			name, _ = t.At(2).(string) // \name
		}
		if name == "" {
			continue
		}
		m.syms[name] = m.fieldOf(src, name)
	}
}

// fieldOf is the value of v.name.
func (m *module) fieldOf(v *item, name string) *item {
	switch v.kind {
	case itemRequire:
		return &item{kind: itemRequire, mod: v.mod, path: append(append([]string(nil), v.path...), name)}
	case itemTable:
		if f := v.field(name); f != nil {
			return f.item
		}
	}
	return &item{}
}

// value is the item of an expression.
func (m *module) value(v any, doc *block) *item {
	n, ok := v.(*ast.Node)
	if !ok || n == nil {
		return &item{}
	}
	switch n.Kind() {
	case "fndef":
		return &item{kind: itemFunc, fn: n, doc: doc}
	case "class":
		if c := m.addClass(n, doc, ""); c != nil {
			return &item{kind: itemClass, cls: c}
		}
	case "table":
		t := &item{kind: itemTable, doc: doc}
		if items, ok := n.At(2).(*ast.Node); ok {
			for _, it := range items.Items {
				tp, ok := it.(*ast.Node)
				if !ok || tp.Len() != 2 {
					continue
				}
				key := keyName(tp.At(1))
				if key == "" {
					continue
				}
				fdoc := m.doc(tp)
				t.setField(key, m.value(tp.At(2), fdoc), fdoc)
			}
		}
		return t
	case "ref":
		name, _ := n.At(2).(string)
		if s, ok := m.syms[name]; ok {
			return s
		}
		if g, ok := m.gvals[name]; ok {
			return g
		}
	case "parens":
		return m.value(n.At(2), doc)
	case "chain":
		return m.chainValue(n)
	}
	return &item{doc: doc}
}

// chainValue: require "x", require("x").a.b, M.field.
func (m *module) chainValue(n *ast.Node) *item {
	var cur *item
	i := 3
	if name, ok := refName(n.At(2)); ok && name == "require" && m.syms["require"] == nil {
		call := asNode(n.At(3))
		if call == nil || call.Kind() != "call" {
			return &item{}
		}
		args := asNode(call.At(2))
		if args.Len() != 1 {
			return &item{}
		}
		mod, ok := stringValue(args.At(1))
		if !ok {
			return &item{}
		}
		cur = &item{kind: itemRequire, mod: mod}
		i = 4
	} else {
		cur = m.value(n.At(2), nil)
	}
	for ; i <= n.Len(); i++ {
		d := asNode(n.At(i))
		if d == nil || d.Kind() != "dot" {
			return &item{}
		}
		key, _ := d.At(2).(string)
		cur = m.fieldOf(cur, key)
	}
	return cur
}

// stringValue is the value of a string literal without interpolation.
func stringValue(v any) (string, bool) {
	n, ok := v.(*ast.Node)
	if !ok || n.Kind() != "string" || n.Len() > 3 {
		return "", false
	}
	if n.Len() == 2 {
		return "", true
	}
	s, ok := n.At(3).(string)
	if !ok {
		return "", false
	}
	if d, _ := n.At(2).(string); d == `"` || d == `'` {
		if strings.ContainsRune(s, '\\') {
			return "", false
		}
	}
	return s, true
}

// keyName is the name of a table or class key: a name, a self name or a
// string; "" for an expression.
func keyName(k any) string {
	n, ok := k.(*ast.Node)
	if !ok {
		return ""
	}
	switch n.Kind() {
	case "key_literal", "self", "self_class":
		s, _ := n.At(2).(string)
		return s
	case "string":
		s, _ := stringValue(n)
		return s
	}
	return ""
}

// --- classes ------------------------------------------------------------------

// addClass records a class declaration; name is the name of the
// variable an anonymous class is assigned to.
func (m *module) addClass(n *ast.Node, doc *block, assigned string) *class {
	for _, c := range m.classes {
		if c.node == n {
			return c
		}
	}
	name := assigned
	switch t := n.At(2).(type) {
	case string:
		name = t
	case *ast.Node:
		if r, ok := refName(t); ok {
			name = r
		} else if d := asNode(t.Last()); t.Kind() == "chain" && d != nil && d.Kind() == "dot" {
			// class a.B: B
			name, _ = d.At(2).(string)
		}
	}
	c := &class{node: n, name: name, doc: doc}
	if c.name == "" {
		c.name = "Class"
	}

	switch p := n.At(3).(type) {
	case *ast.Node:
		if name, ok := refName(p); ok {
			if s, ok := m.syms[name]; ok && s.kind == itemClass {
				c.parent = s.cls
			} else {
				c.extern = name
			}
		} else if p.Kind() == "chain" {
			if d := asNode(p.Last()); d != nil && d.Kind() == "dot" {
				c.extern, _ = d.At(2).(string)
			}
		}
	}

	// the instance type: the written @class name, or the class name made a
	// type name that is none of emmylua's, of another class of the module
	// nor of the parent class of another module
	typ := typeName(c.name)
	if l := doc.find("class", ""); l != nil && l.name != "" {
		typ = l.name
	}
	base := typ
	for k := 2; m.types[typ] || typ == c.extern; k++ {
		typ = base + "_" + itoa(k)
	}
	m.types[typ] = true
	c.typ = typ

	body, _ := n.At(4).(*ast.Node)
	if body != nil {
		for _, it := range body.Items {
			li, ok := it.(*ast.Node)
			if !ok {
				continue
			}
			switch li.Kind() {
			case "props":
				for _, tp := range li.Rest(2) {
					t, ok := tp.(*ast.Node)
					if !ok {
						continue
					}
					m.classProp(c, t)
				}
			case "stm":
				m.classStatement(c, asNode(li.At(2)))
			}
		}
	}
	m.instanceFields(c)
	m.classes = append(m.classes, c)
	return c
}

func (m *module) classProp(c *class, t *ast.Node) {
	key, val := t.At(1), t.At(2)
	kn := asNode(key)
	name := keyName(key)
	if name == "" {
		return
	}
	mem := &member{key: name, doc: m.doc(t)}
	if f := asNode(val); f != nil && f.Kind() == "fndef" {
		mem.fn = f
	}
	switch {
	case kn.Kind() == "self":
		// @name: a class variable
		addMember(&c.statics, mem)
	case kn.Kind() == "key_literal" && name == "new":
		if mem.fn != nil {
			c.ctor = mem
		}
	default:
		addMember(&c.methods, mem)
	}
}

// classStatement: @name = value in the class body sets a class
// variable.
func (m *module) classStatement(c *class, stm *ast.Node) {
	if stm == nil || stm.Kind() != "assign" {
		return
	}
	names, values := asNode(stm.At(2)), asNode(stm.At(3))
	for i, t := range names.Items {
		s := asNode(t)
		if s == nil || s.Kind() != "self" {
			continue
		}
		name, _ := s.At(2).(string)
		mem := &member{key: name, doc: m.doc(stm)}
		if f := asNode(values.At(i + 1)); f != nil && f.Kind() == "fndef" && names.Len() == values.Len() {
			mem.fn = f
		}
		addMember(&c.statics, mem)
	}
}

func addMember(list *[]*member, mem *member) {
	for i, o := range *list {
		if o.key == mem.key {
			(*list)[i] = mem
			return
		}
	}
	*list = append(*list, mem)
}

// instanceFields collects the fields assigned to @name: in new (and its
// @name arguments), and, optional, in the other methods.
func (m *module) instanceFields(c *class) {
	// the machinery's names are declared apart
	seen := map[string]bool{"__class": true, "__index": true}
	for _, mm := range c.methods {
		seen[mm.key] = true
	}
	add := func(name string, doc *block, optional bool) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		c.fields = append(c.fields, &member{key: name, doc: doc, optional: optional})
	}
	if c.ctor != nil {
		for _, a := range asNode(c.ctor.fn.At(2)).Items {
			if s := asNode(asNode(a).At(1)); s.Kind() == "self" {
				name, _ := s.At(2).(string)
				add(name, nil, false)
			}
		}
		m.selfAssigns(asNode(c.ctor.fn.At(5)), func(name string, doc *block) { add(name, doc, false) })
	}
	for _, mm := range c.methods {
		if mm.fn != nil && mm.fn.At(4) == "fat" {
			m.selfAssigns(asNode(mm.fn.At(5)), func(name string, doc *block) { add(name, doc, true) })
		}
	}
}

// selfAssigns calls f for the @name = ... assignments of a function body,
// outside the functions with their own self (fat arrows) and classes.
func (m *module) selfAssigns(body *ast.Node, f func(name string, doc *block)) {
	var walk func(v any)
	walk = func(v any) {
		n, ok := v.(*ast.Node)
		if !ok || n == nil {
			return
		}
		switch n.Kind() {
		case "fndef":
			if n.At(4) == "fat" {
				return
			}
		case "class":
			return
		case "assign":
			for _, t := range asNode(n.At(2)).Items {
				if s := asNode(t); s != nil && s.Kind() == "self" {
					name, _ := s.At(2).(string)
					f(name, m.doc(n))
				}
			}
		}
		for _, it := range n.Items {
			walk(it)
		}
	}
	if body != nil {
		for _, s := range body.Items {
			walk(s)
		}
	}
}

// ctorParams returns the constructor of a class, inherited from a class
// of the module; nil and false for an unknown one (another module's).
func (c *class) ctorFn() (fn *member, known bool) {
	for k := c; k != nil; k = k.parent {
		if k.ctor != nil {
			return k.ctor, true
		}
		if k.extern != "" {
			return nil, false
		}
	}
	return nil, true
}

// builtinTypes are the type names emmylua declares (builtin names and the
// aliases of its std/builtin.lua).
var builtinTypes = map[string]bool{
	"unknown": true, "never": true, "nil": true, "void": true, "any": true, "userdata": true,
	"thread": true, "boolean": true, "bool": true, "string": true, "integer": true, "int": true,
	"number": true, "io": true, "self": true, "global": true, "function": true, "table": true,
	"namespace": true, "TypeGuard": true, "Language": true, "Merge": true, "Partial": true,
	"Exclude": true, "Extract": true, "Parameters": true, "ReturnType": true,
	"ConstructorParameters": true, "Attribute": true, "std": true,
}

// typeName makes a name (a class or module name) a type name: each dotted
// part an identifier, not one of emmylua's types.
func typeName(s string) string {
	parts := strings.Split(s, ".")
	for i, p := range parts {
		var b strings.Builder
		for j := 0; j < len(p); j++ {
			if c := p[j]; isNameByte(c) {
				b.WriteByte(c)
			} else {
				b.WriteByte('_')
			}
		}
		p = b.String()
		if p == "" || p[0] >= '0' && p[0] <= '9' {
			p = "_" + p
		}
		parts[i] = p
	}
	s = strings.Join(parts, ".")
	if builtinTypes[parts[0]] || luaKeywords[parts[0]] {
		s = parts[0] + "_" + strings.TrimPrefix(s, parts[0])
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
