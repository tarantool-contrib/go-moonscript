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
	key string
	fn  *ast.Node // fndef, nil for a value
	doc *block
	// instance fields not assigned on every path of new; values that may
	// be nil
	optional bool
	// a method an instance field of the same name may hide: declared a
	// field of any type
	shadowed bool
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

	// unnamed: an anonymous class not assigned to a name, whose __name
	// is nil
	unnamed bool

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

	name    string   // the module's name, "" when unknown
	sc      *scope   // the scope of the statements read
	with    *item    // the subject of the with block read, nil outside one
	globals []string // exported names, in order
	gvals   map[string]*binding
	ret     *item // the value the file returns, nil for none
}

// binding is a variable: a local of a scope or an exported global.
type binding struct{ val *item }

// scope is a block's locals, in the scope of its parent's.
type scope struct {
	names  map[string]*binding
	parent *scope
}

func newScope(parent *scope) *scope { return &scope{names: map[string]*binding{}, parent: parent} }

func (s *scope) lookup(name string) *binding {
	for ; s != nil; s = s.parent {
		if b, ok := s.names[name]; ok {
			return b
		}
	}
	return nil
}

// declare makes name a new local of s (local x, a loop variable).
func (s *scope) declare(name string, v *item) { s.names[name] = &binding{val: v} }

// newModule reads the module of tree; name is its name ("" unknown),
// which an anonymous class the module returns is named after.
func newModule(src *source, tree *ast.Node, name string) *module {
	docs, free := bind(src, tree)
	m := &module{
		src: src, docs: docs, free: free, used: map[*block]bool{},
		types: map[string]bool{}, sc: newScope(nil), gvals: map[string]*binding{},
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

func (e *exportMode) clone() *exportMode {
	return &exportMode{names: maps.Clone(e.names), all: e.all}
}

// lookup is the value of the variable name: a local of the scope read, an
// exported global; nil for none.
func (m *module) lookup(name string) *item {
	if b := m.sc.lookup(name); b != nil {
		return b.val
	}
	if b := m.gvals[name]; b != nil {
		return b.val
	}
	return nil
}

// write assigns name, as MoonScript does: the local of that name in scope,
// else the exported global, else a new local of the block.
func (m *module) write(name string, v *item, exp *exportMode) {
	if b := m.sc.lookup(name); b != nil {
		b.val = v
		return
	}
	if exp.exported(name) {
		m.setGlobal(name, v)
		return
	}
	m.sc.declare(name, v)
}

func (m *module) setGlobal(name string, v *item) {
	b := m.gvals[name]
	if b == nil {
		b = &binding{}
		m.gvals[name] = b
		m.globals = append(m.globals, name)
	}
	b.val = v
}

func (m *module) statements(tree *ast.Node) {
	m.block(tree.Items, &exportMode{names: map[string]bool{}}, true)
	// module(...) or setfenv: the globals the file assigns are another
	// table's, which require may return
	if m.lookup("module") == nil && callsGlobal(tree, "module") || m.lookup("setfenv") == nil && callsGlobal(tree, "setfenv") {
		m.globals, m.gvals = nil, map[string]*binding{}
		m.ret = &item{}
		return
	}
	// a return in a branch or a loop: the file's value is any of them
	for _, s := range tree.Items {
		if n := asNode(s); n != nil && n.Kind() != "return" && hasReturn(n) {
			m.ret = &item{}
			break
		}
	}
}

// callsGlobal reports whether the file's code (not its functions')
// calls name.
func callsGlobal(n *ast.Node, name string) bool {
	switch n.Kind() {
	case "fndef", "class":
		return false
	case "chain":
		if r, ok := refName(n.At(2)); ok && r == name {
			if c := asNode(n.At(3)); c != nil && c.Kind() == "call" {
				return true
			}
		}
	}
	for _, it := range n.Items {
		if c := asNode(it); c != nil && callsGlobal(c, name) {
			return true
		}
	}
	return false
}

// hasReturn reports whether a statement holds a return, outside the
// functions and classes in it.
func hasReturn(n *ast.Node) bool {
	switch n.Kind() {
	case "return":
		return true
	case "fndef", "class":
		return false
	}
	for _, it := range n.Items {
		if c := asNode(it); c != nil && hasReturn(c) {
			return true
		}
	}
	return false
}

// inScope reads statements in a new scope of the one read (a do or a with
// block), whose exports are its own too.
func (m *module) inScope(stms []any, exp *exportMode) {
	outer := m.sc
	m.sc = newScope(outer)
	m.block(stms, exp.clone(), false)
	m.sc = outer
}

// block reads the statements of the file (root) or of a block that runs
// once, in order, in the scope read.
func (m *module) block(stms []any, exp *exportMode, root bool) {
	returned := false
	for i, s := range stms {
		stm, ok := s.(*ast.Node)
		if !ok {
			continue
		}
		if returned {
			// after a statement that may return: these may run or not
			m.maybe(stm, m.sc, exp)
			continue
		}
		returned = root && stm.Kind() != "return" && hasReturn(stm)
		last := root && i == len(stms)-1
		doc := m.doc(stm)
		m.exprBlocks(stm, exp)
		switch stm.Kind() {
		case "update":
			// x += 1: a value of no known type
			if name, ok := refName(stm.At(2)); ok {
				m.write(name, &item{}, exp)
			} else if tbl, key, ok := m.fieldTarget(stm.At(2), m.sc); ok {
				tbl.setField(key, &item{}, nil)
			}
		case "do":
			if body := asNode(stm.At(2)); body != nil {
				m.inScope(body.Items, exp)
			}
			if last && implicitValue(stm) {
				m.ret = &item{}
			}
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
				m.write(c.name, &item{kind: itemClass, cls: c}, exp)
			}
			if last {
				m.ret = &item{kind: itemClass, cls: c}
			}
		case "assign":
			m.assign(stm, doc, exp)
		case "export":
			m.export(stm, doc, exp)
		case "import":
			m.importStm(stm, exp)
		case "declare_with_shadows":
			// local x: a new local from here on
			for _, name := range asNode(stm.At(2)).Items {
				if s, ok := name.(string); ok {
					m.sc.declare(s, &item{})
				}
			}
		case "return":
			if e := stm.At(2); e != nil && e != "" {
				if en, ok := e.(*ast.Node); ok && en.Kind() == "explist" {
					e = en.At(2)
				}
				m.ret = m.returned(e, doc)
			}
		case "with":
			v := m.withStm(stm, doc, exp)
			if last {
				m.ret = v
			}
		case "if", "unless", "switch", "decorated", "while", "for", "foreach":
			// what a branch or a loop assigns may be assigned or not
			m.maybe(stm, m.sc, exp)
			if last && implicitValue(stm) {
				m.ret = &item{}
			}
		default:
			if last && isExpression(stm) {
				m.ret = m.returned(stm, doc)
			}
		}
	}
}

// withStm reads a with statement and returns its subject: the value of x
// in `with x` or `with x = value` (x a local of the block unless it is
// declared), whose `.name = value` assignments in the block are fields of
// it.
func (m *module) withStm(stm *ast.Node, doc *block, exp *exportMode) *item {
	outer, outerWith := m.sc, m.with
	m.sc = newScope(outer)
	inner := exp.clone()
	subject := stm.At(2)
	var v *item
	if a, ok := subject.(*ast.Node); ok && a.Kind() == "assign" {
		m.assign(a, doc, inner)
		names, values := asNode(a.At(2)), asNode(a.At(3))
		v = &item{}
		if names.Len() == 1 && values.Len() == 1 {
			if name, ok := refName(names.At(1)); ok {
				if l := m.lookup(name); l != nil {
					v = l
				}
			}
		}
	} else {
		v = m.value(subject, doc)
	}
	if body := asNode(stm.At(3)); body != nil {
		m.with = v
		m.block(body.Items, inner, false)
	}
	m.sc, m.with = outer, outerWith
	return v
}

// exprBlocks reads the blocks in the expressions of a statement read in
// order (x = if c then y = 1 ...), which may run or not.
func (m *module) exprBlocks(stm *ast.Node, exp *exportMode) {
	var exprs []any
	switch stm.Kind() {
	case "assign":
		exprs = asNode(stm.At(3)).Items
	case "export":
		if values := asNode(stm.At(3)); values != nil {
			exprs = values.Items
		}
	case "return", "update":
		exprs = []any{stm.Rest(2)}
	case "with":
		if a := asNode(stm.At(2)); a != nil && a.Kind() == "assign" {
			exprs = asNode(a.At(3)).Items
		} else {
			exprs = []any{stm.At(2)}
		}
	case "do", "class", "import", "declare_with_shadows", "declare_glob",
		"if", "unless", "switch", "decorated", "while", "for", "foreach":
		// read as statements, or no expression
	default:
		exprs = []any{stm}
	}
	for _, e := range exprs {
		switch v := e.(type) {
		case []any:
			for _, x := range v {
				m.maybeExpr(x, exp)
			}
		default:
			m.maybeExpr(v, exp)
		}
	}
}

// maybeExpr reads the blocks of an expression (not a class: its body is
// its own).
func (m *module) maybeExpr(v any, exp *exportMode) {
	if n := asNode(v); n != nil && n.Kind() != "class" {
		m.maybe(n, m.sc, exp)
	}
}

// maybe reads a statement that may run or not, or more than once (a
// branch, a loop, the statement of a decorated one), or an expression
// that holds such blocks, in scope sc: what it may assign, of the
// variables and the tables of the module, is of no known type. The blocks
// in it have scopes of their own, so that their locals (local x, loop
// variables, the names they assign first) hide the outer ones, and export
// modes of their own; a local of theirs that is another variable (a = M)
// or a with block's subject is that table, whose fields an assignment
// through it may set.
func (m *module) maybe(v any, sc *scope, exp *exportMode) {
	n := asNode(v)
	if n == nil {
		return
	}
	list := func(b *ast.Node, vars ...string) {
		inner := newScope(sc)
		for _, name := range vars {
			inner.declare(name, &item{})
		}
		e := exp.clone()
		if b != nil {
			for _, s := range b.Items {
				m.maybe(s, inner, e)
			}
		}
	}
	switch n.Kind() {
	case "fndef":
		return
	case "class":
		if name, ok := n.At(2).(string); ok {
			m.maybeWrite(name, nil, sc, exp)
		}
		return
	case "declare_with_shadows":
		for _, name := range asNode(n.At(2)).Items {
			if s, ok := name.(string); ok {
				sc.declare(s, &item{})
			}
		}
		return
	case "assign":
		for _, v := range asNode(n.At(3)).Items {
			m.maybe(v, sc, exp)
		}
		names, values := asNode(n.At(2)), asNode(n.At(3))
		for i, t := range names.Items {
			var v any
			if names.Len() == values.Len() {
				v = values.At(i + 1)
			}
			m.maybeTarget(t, v, sc, exp)
		}
		return
	case "import":
		for _, name := range importNames(n) {
			m.maybeWrite(name, nil, sc, exp)
		}
		return
	case "update":
		m.maybeTarget(n.At(2), nil, sc, exp)
		m.maybe(n.At(4), sc, exp)
		return
	case "export":
		switch k := n.At(2).(type) {
		case string:
			switch k {
			case "*", "^":
				exp.all = k
			case "class":
				if c := asNode(n.At(3)); c != nil {
					if name, ok := c.At(2).(string); ok {
						m.setGlobal(name, &item{})
					}
				}
			}
		case *ast.Node:
			for _, name := range k.Items {
				if s, ok := name.(string); ok {
					exp.names[s] = true
					if n.At(3) != nil {
						m.setGlobal(s, &item{})
					}
				}
			}
		}
		if values := asNode(n.At(3)); values != nil {
			for _, v := range values.Items {
				m.maybe(v, sc, exp)
			}
		}
		return
	case "if", "unless":
		m.maybe(n.At(2), sc, exp)
		for _, it := range n.Rest(3) {
			b := asNode(it)
			switch {
			case b == nil:
			case b.Kind() == "elseif":
				m.maybe(b.At(2), sc, exp)
				list(asNode(b.At(3)))
			case b.Kind() == "else":
				list(asNode(b.At(2)))
			default:
				list(b)
			}
		}
		return
	case "while":
		m.maybe(n.At(2), sc, exp)
		list(asNode(n.At(3)))
		return
	case "for":
		m.maybe(n.At(3), sc, exp)
		name, _ := n.At(2).(string)
		list(asNode(n.At(4)), name)
		return
	case "foreach":
		m.maybe(n.At(3), sc, exp)
		var vars []string
		for _, it := range asNode(n.At(2)).Items {
			if s, ok := it.(string); ok {
				vars = append(vars, s)
			}
		}
		list(asNode(n.At(4)), vars...)
		return
	case "switch":
		m.maybe(n.At(2), sc, exp)
		for _, it := range asNode(n.At(3)).Items {
			c := asNode(it)
			switch {
			case c == nil:
			case c.Kind() == "case":
				m.maybe(c.At(2), sc, exp)
				list(asNode(c.At(3)))
			case c.Kind() == "else":
				list(asNode(c.At(2)))
			}
		}
		return
	case "with":
		// with x = v declares x in the block, unless declared
		inner := newScope(sc)
		subject := n.At(2)
		if a := asNode(subject); a != nil && a.Kind() == "assign" {
			m.maybe(a, inner, exp)
			if names := asNode(a.At(2)); names.Len() == 1 {
				subject = names.At(1)
			}
		} else {
			m.maybe(subject, sc, exp)
		}
		outer := m.with
		m.with = m.aliasValue(subject, inner)
		e := exp.clone()
		if b := asNode(n.At(3)); b != nil {
			for _, s := range b.Items {
				m.maybe(s, inner, e)
			}
		}
		m.with = outer
		return
	case "do":
		list(asNode(n.At(2)))
		return
	case "decorated":
		m.maybe(n.At(3), sc, exp)
		list(ast.New(n.At(2)))
		return
	}
	for _, it := range n.Items {
		m.maybe(it, sc, exp)
	}
}

// maybeTarget: an assignment of the target t (a name, a field, a
// destructuring pattern) that may run, of the value v (nil unknown), in
// scope sc.
func (m *module) maybeTarget(t any, v any, sc *scope, exp *exportMode) {
	if name, ok := refName(t); ok {
		m.maybeWrite(name, v, sc, exp)
		return
	}
	if p := asNode(t); p != nil && p.Kind() == "table" {
		for _, sub := range patternTargets(p) {
			m.maybeTarget(sub, nil, sc, exp)
		}
		return
	}
	if tbl, key, ok := m.fieldTarget(t, sc); ok {
		tbl.setField(key, &item{}, nil)
	}
}

// maybeWrite: an assignment of name that may run, of the value v (nil
// unknown), in scope sc. A new local of the block that is another
// variable is its value: the fields assigned through it are that table's.
func (m *module) maybeWrite(name string, v any, sc *scope, exp *exportMode) {
	switch b := sc.lookup(name); {
	case b != nil:
		b.val = &item{}
	case exp.exported(name):
		m.setGlobal(name, &item{})
	default:
		sc.declare(name, m.aliasValue(v, sc))
	}
}

// aliasValue is the value of v when it is a variable or a field of one
// (read in scope sc), else of no known type.
func (m *module) aliasValue(v any, sc *scope) *item {
	n := asNode(v)
	if n == nil {
		return &item{}
	}
	switch n.Kind() {
	case "ref", "chain", "parens":
		outer := m.sc
		m.sc = sc
		defer func() { m.sc = outer }()
		return m.value(n, nil)
	}
	return &item{}
}

// patternTargets returns the targets a destructuring pattern assigns: the
// names, fields and patterns in its values.
func patternTargets(p *ast.Node) []any {
	var out []any
	items := asNode(p.At(2))
	if items == nil {
		return nil
	}
	for _, it := range items.Items {
		tp := asNode(it)
		if tp == nil {
			continue
		}
		out = append(out, tp.Last())
	}
	return out
}

// fieldTarget returns the table of the module and the key an assignment
// target M.name or M["name"] sets, M a variable of scope sc; .name in a
// with block is a field of its subject.
func (m *module) fieldTarget(t any, sc *scope) (*item, string, bool) {
	c := asNode(t)
	if c == nil || c.Kind() != "chain" {
		return nil, "", false
	}
	var tbl *item
	switch c.Len() {
	case 2:
		// .name in with
		tbl = m.with
	case 3:
		base, ok := refName(c.At(2))
		if !ok {
			return nil, "", false
		}
		if b := sc.lookup(base); b != nil {
			tbl = b.val
		} else if b := m.gvals[base]; b != nil {
			tbl = b.val
		}
	default:
		return nil, "", false
	}
	if tbl == nil || tbl.kind != itemTable {
		return nil, "", false
	}
	if key, ok := indexKey(c.Last()); ok {
		return tbl, key, true
	}
	return nil, "", false
}

// indexKey is the key of an index of a chain: .name, or ["name"] with a
// string without interpolation.
func indexKey(v any) (string, bool) {
	d := asNode(v)
	if d == nil {
		return "", false
	}
	switch d.Kind() {
	case "dot":
		key, ok := d.At(2).(string)
		return key, ok
	case "index":
		return stringValue(d.At(2))
	}
	return "", false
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
	case "ref", "chain", "table", "string", "number", "fndef", "exp", "parens", "self", "self_class",
		"comprehension", "tblcomprehension", "minus", "not", "length", "bitnot":
		return true
	}
	return false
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

func (m *module) assign(stm *ast.Node, doc *block, exp *exportMode) {
	names, values := asNode(stm.At(2)), asNode(stm.At(3))
	// the values first: a, b = b, a reads both before it writes either
	type write struct {
		name string // a name, or
		tbl  *item  // the table of a field
		key  string
		val  *item
	}
	var writes []write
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
			writes = append(writes, write{name: name, val: val})
			continue
		}
		if p := asNode(t); p != nil && p.Kind() == "table" {
			// {:a, b: M.x} = v: values of no known type
			for _, sub := range patternTargets(p) {
				m.destructured(sub, exp)
			}
			continue
		}
		// M.name = value on a table of the module
		tbl, key, ok := m.fieldTarget(t, m.sc)
		if !ok {
			continue
		}
		val := &item{}
		if v != nil {
			val = m.value(v, doc)
		}
		writes = append(writes, write{tbl: tbl, key: key, val: val})
	}
	// a target written twice: which value it gets is the VM's order
	type target struct {
		tbl  *item
		name string
	}
	count := map[target]int{}
	for _, w := range writes {
		count[target{w.tbl, w.name + "\x00" + w.key}]++
	}
	for _, w := range writes {
		if count[target{w.tbl, w.name + "\x00" + w.key}] > 1 {
			w.val = &item{}
		}
		if w.tbl != nil {
			w.tbl.setField(w.key, w.val, doc)
			continue
		}
		m.write(w.name, w.val, exp)
	}
}

// destructured assigns the target t of a destructuring pattern a value of
// no known type.
func (m *module) destructured(t any, exp *exportMode) {
	if name, ok := refName(t); ok {
		m.write(name, &item{}, exp)
		return
	}
	if p := asNode(t); p != nil && p.Kind() == "table" {
		for _, sub := range patternTargets(p) {
			m.destructured(sub, exp)
		}
		return
	}
	if tbl, key, ok := m.fieldTarget(t, m.sc); ok {
		tbl.setField(key, &item{}, nil)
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
			m.setGlobal(name, val)
		}
	}
}

// importNames returns the names an import statement assigns.
func importNames(stm *ast.Node) []string {
	var out []string
	for _, n := range asNode(stm.At(2)).Items {
		var name string
		switch t := n.(type) {
		case string:
			name = t
		case *ast.Node:
			name, _ = t.At(2).(string) // \name
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// importStm: import a, b from x reads fields of x.
func (m *module) importStm(stm *ast.Node, exp *exportMode) {
	src := m.value(stm.At(3), nil)
	for _, name := range importNames(stm) {
		m.write(name, m.fieldOf(src, name), exp)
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
		if v := m.lookup(name); v != nil {
			return v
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
	if name, ok := refName(n.At(2)); ok && name == "require" && m.lookup("require") == nil {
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
		key, ok := indexKey(n.At(i))
		if !ok {
			return &item{}
		}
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
	// a class gets its name from its declaration or the name it is
	// assigned to; the module's name and "Class" are the stub's
	c.unnamed = n.At(2) == false && (assigned == "" || assigned == m.name)
	if c.name == "" {
		c.name = "Class"
	}

	switch p := n.At(3).(type) {
	case *ast.Node:
		if name, ok := refName(p); ok {
			if s := m.lookup(name); s != nil && s.kind == itemClass {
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
	if kn.Kind() == "key_literal" && name == "__index" {
		// the compiled class sets its base's __index to the base
		return
	}
	mem := &member{key: name, doc: m.doc(t)}
	if f := asNode(val); f != nil && f.Kind() == "fndef" {
		mem.fn = f
	}
	// a value that may be nil: no such member
	mem.optional = mem.fn == nil && !known(val, mem.doc)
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
		var v any
		if last := values.Len() - 1; i < last || i == last && (names.Len() == values.Len() || !multiValued(values.At(i+1))) {
			v = values.At(i + 1)
		}
		if f := asNode(v); f != nil && f.Kind() == "fndef" && names.Len() == values.Len() {
			mem.fn = f
		}
		mem.optional = mem.fn == nil && !known(v, mem.doc)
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
// @name arguments) and in the other methods. A field is optional unless an
// instance always has it once new returns: new's body assigns it a value
// that is not nil, by a statement of its own before any statement that
// may return, and nothing assigns it one that may be nil after. A field of
// the name of a method hides it: the method is declared a field of any
// type.
func (m *module) instanceFields(c *class) {
	// the machinery's names are declared apart
	skip := map[string]bool{"__class": true, "__index": true}
	methods := map[string]*member{}
	for _, mm := range c.methods {
		methods[mm.key] = mm
	}
	var order []string
	docs := map[string]*block{}
	present := map[string]bool{}
	seen := map[string]bool{}
	// set records an assignment of name: always (on every path of new,
	// last so far) or not, of a value that is not nil or may be
	set := func(name string, doc *block, always, notNil bool) {
		if name == "" || skip[name] {
			return
		}
		if !seen[name] {
			seen[name] = true
			order = append(order, name)
			docs[name] = doc
		}
		switch {
		case always:
			present[name] = notNil
		case !notNil:
			present[name] = false
		}
	}
	if c.ctor != nil {
		for _, a := range asNode(c.ctor.fn.At(2)).Items {
			arg := asNode(a)
			if s := asNode(arg.At(1)); s.Kind() == "self" {
				name, _ := s.At(2).(string)
				// the argument, or its default
				set(name, nil, true, arg.At(2) != nil && notNil(arg.At(2)))
			}
		}
		m.selfAssigns(asNode(c.ctor.fn.At(5)), set)
	}
	for _, mm := range c.methods {
		if mm.fn != nil && mm.fn.At(4) == "fat" {
			m.selfAssigns(asNode(mm.fn.At(5)), func(name string, doc *block, _, notNil bool) {
				set(name, doc, false, notNil)
			})
		}
	}
	for _, name := range order {
		if mm := methods[name]; mm != nil {
			mm.shadowed = mm.fn != nil
			continue
		}
		c.fields = append(c.fields, &member{key: name, doc: docs[name], optional: !present[name]})
	}
}

// selfAssigns calls f, in order, for the @name = value assignments of a
// function body, outside the functions with their own self (fat arrows)
// and classes: always for one by a statement of the body before any that
// may return, notNil for a value that is not nil. The assignments of the
// functions of the body come last: they may run at any time after.
func (m *module) selfAssigns(body *ast.Node, f func(name string, doc *block, always, notNil bool)) {
	var deferred []*ast.Node
	var walk func(v any, always bool)
	walk = func(v any, always bool) {
		n, ok := v.(*ast.Node)
		if !ok || n == nil {
			return
		}
		switch n.Kind() {
		case "fndef":
			// a function of the body may run later, or never
			if n.At(4) != "fat" {
				deferred = append(deferred, n)
			}
			return
		case "class":
			return
		case "assign":
			names, values := asNode(n.At(2)), asNode(n.At(3))
			// the values run first
			for _, it := range values.Items {
				walk(it, false)
			}
			count := map[string]int{}
			for _, t := range names.Items {
				if s := asNode(t); s != nil && s.Kind() == "self" {
					name, _ := s.At(2).(string)
					count[name]++
				}
			}
			for i, t := range names.Items {
				if s := asNode(t); s != nil && s.Kind() == "self" {
					name, _ := s.At(2).(string)
					// the value of the name: none past the values, unknown
					// from a call that ends them
					var v any
					if last := values.Len() - 1; i < last || i == last && (names.Len() == values.Len() || !multiValued(values.At(i+1))) {
						v = values.At(i + 1)
					}
					// @a, @a = x, y: which one stays is the VM's order; a
					// written @type is the author's word for the value
					f(name, m.doc(n), always && count[name] == 1, count[name] == 1 && known(v, m.doc(n)))
				}
			}
			return
		}
		for _, it := range n.Items {
			walk(it, false)
		}
	}
	if body == nil {
		return
	}
	returned := false
	for _, s := range body.Items {
		n := asNode(s)
		if n == nil {
			continue
		}
		walk(n, !returned)
		returned = returned || hasReturn(n)
	}
	for len(deferred) > 0 {
		fn := deferred[0]
		deferred = deferred[1:]
		if b := asNode(fn.At(5)); b != nil {
			for _, s := range b.Items {
				walk(s, false)
			}
		}
	}
}

// known reports whether a value assigned is never nil: notNil, or typed
// by a written @type (the author's word) and not nil.
func known(v any, doc *block) bool {
	return v != nil && (notNil(v) || doc.has("type") && !isNilRef(v))
}

func isNilRef(v any) bool {
	name, ok := refName(v)
	return ok && name == "nil"
}

// notNil reports whether an expression's value is never nil: a literal, a
// function, a table, a comparison, not, or an operation of literal
// operands (another one may have a metamethod that returns nil).
func notNil(v any) bool {
	n := asNode(v)
	if n == nil {
		return false
	}
	switch n.Kind() {
	case "number", "string", "table", "fndef", "class", "comprehension", "tblcomprehension", "not":
		return true
	case "minus", "length", "bitnot":
		return literal(n.At(2))
	case "self":
		return n.Len() == 1
	case "ref":
		name, _ := n.At(2).(string)
		return name == "true" || name == "false"
	case "parens":
		return notNil(n.At(2))
	case "exp":
		ops := n.Rest(2)
		compare := true
		for i := 1; i < len(ops); i += 2 {
			switch ops[i] {
			case "==", "~=", "!=", "<", "<=", ">", ">=":
			default:
				compare = false
			}
		}
		if compare {
			// in Lua 5.1 a comparison is a boolean
			return true
		}
		for i := 0; i < len(ops); i += 2 {
			if !literal(ops[i]) {
				return false
			}
		}
		for i := 1; i < len(ops); i += 2 {
			if ops[i] == "and" || ops[i] == "or" {
				return false
			}
		}
		return true
	}
	return false
}

// literal reports whether an operand is a number or a string literal, or
// an operation of such (no metamethod).
func literal(v any) bool {
	n := asNode(v)
	if n == nil {
		return false
	}
	switch n.Kind() {
	case "number", "string":
		return true
	case "parens":
		return literal(n.At(2))
	case "minus":
		return literal(n.At(2))
	case "exp":
		ops := n.Rest(2)
		for i := 0; i < len(ops); i += 2 {
			if !literal(ops[i]) {
				return false
			}
		}
		for i := 1; i < len(ops); i += 2 {
			if ops[i] == "and" || ops[i] == "or" {
				return false
			}
		}
		return true
	}
	return false
}

// inherited reports whether a class of the module c extends, directly or
// not, has an __inherited: the compiled class calls it with c when c is
// made, and it may replace c's __init (with a function of its own that
// calls the old one, to change the instances). The class's __init is then
// a function of any signature; the constructor call keeps new's.
func (c *class) inherited() bool {
	for k := c.parent; k != nil; k = k.parent {
		for _, ms := range [][]*member{k.methods, k.statics} {
			for _, mm := range ms {
				if mm.key == "__inherited" {
					return true
				}
			}
		}
	}
	return false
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
