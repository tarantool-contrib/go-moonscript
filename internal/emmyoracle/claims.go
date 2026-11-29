// Package emmyoracle checks the claims of an EmmyLua stub of a MoonScript
// module (moonscript/emmylua) against the module's compiled Lua running
// on LuaJIT.
//
// The claims are read from the text of the stub, with lua/parse and
// lua/doc, not from the generator's model: what the stub tells a tool is
// what is checked. Check the stubs made without the written annotations
// (emmylua.StubFile of a tree without comments): an author's claim that
// does not hold is no bug of the generator.
//
// A claim is checked on the values the module gives once loaded (its
// value, the globals it sets), by the harness (harness.lua):
//
//   - func: the value is a Lua function with the stub's fixed parameters
//     (a method's self counted) and vararg (debug.getinfo "u"), and, but
//     for __init, the stub's results against the summary of its return
//     instructions (jit.util.funcbc: the most fixed values of RET0, RET1,
//     RET, RETM, whether one of them, or a tail call, CALLT, CALLMT, gives
//     all the values of a call or of ...; a tail call of a closure made
//     right there counts as the closure's summary, of the global tostring
//     as one value), which covers every path but says nothing of which are
//     reachable: N "---@return any" lines are N values, the most of the
//     returns', with "---@return any ..." at least N;
//   - table: the value is a table; same: two paths are one value (M.C =
//     CClass); string: the value is a string (__name);
//   - present: a class variable is stored in the class object (rawget);
//   - instance: an instance made by a factory of the fixtures (no factory,
//     no check) has each field the stub declares required (inst[k], the
//     class's lookup).
//
// A value the stub declares any, a field it declares optional, a claim
// about a global the environment had before the module loaded, claim
// nothing. A module that does not load is not checked: no claim of it
// holds or fails.
package emmyoracle

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
	"github.com/tarantool-contrib/go-moonscript/lua/parse"
)

// Ref is a value of the loaded module: Root ("ret" for the module's value,
// "G" for a global, Path[0] its name) and the raw fields to it.
type Ref struct {
	Root string
	Path []string
}

func (r Ref) String() string {
	var b strings.Builder
	b.WriteString(r.Root)
	for _, k := range r.Path {
		if isIdent(k) {
			b.WriteString("." + k)
		} else {
			b.WriteString("[" + strconv.Quote(k) + "]")
		}
	}
	return b.String()
}

func (r Ref) field(k string) Ref {
	return Ref{r.Root, append(append([]string(nil), r.Path...), k)}
}

// Claim is a claim of a stub about its module's values.
type Claim struct {
	Kind string // func, table, same, string, present, instance
	At   Ref
	// func: the fixed parameters and vararg; with Rets, the fixed results
	// and More (a tail of all the values of a call or ...)
	Params int
	Vararg bool
	Rets   bool
	Fixed  int
	More   bool
	// same: the other path
	Other Ref
	// instance: the class's name (__name) and its required fields
	Class  string
	Fields []string
	// Line is the stub's line of the claim.
	Line int
}

// String is the claim's text, its key in reports.
func (c Claim) String() string {
	switch c.Kind {
	case "func":
		s := fmt.Sprintf("func %s (%d%s)", c.At, c.Params, map[bool]string{true: ", ..."}[c.Vararg])
		if c.Rets {
			s += fmt.Sprintf(" -> (%d%s)", c.Fixed, map[bool]string{true: ", ..."}[c.More])
		}
		return s
	case "same":
		return fmt.Sprintf("same %s %s", c.At, c.Other)
	case "instance":
		return fmt.Sprintf("instance %s %s {%s}", c.At, c.Class, strings.Join(c.Fields, ", "))
	}
	return c.Kind + " " + c.At.String()
}

// obj is a table of the stub: a local or global table constructor.
type obj struct {
	name   string // the stub's variable
	typ    string // its @class
	fields []*fieldDoc
	ref    *Ref
	// members set by statements: key -> value
	members map[string]*val
	keys    []string
	line    int
}

type fieldDoc struct {
	key      string
	typ      string
	optional bool
}

type val struct {
	o *obj
	// alias: the member of a table the value is (M.b = M.a)
	aliasOf  *obj
	aliasKey string
	fn       *ast.FunctionExpr
	self     bool // function a:m: self first
	rets     []string
	init     bool // __init: its results are dropped
	line     int
}

func (o *obj) set(k string, v *val) {
	if o.members == nil {
		o.members = map[string]*val{}
	}
	if _, ok := o.members[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.members[k] = v
}

type reader struct {
	src     []byte
	info    *doc.Info
	locals  map[string]*val
	globals map[string]*val
	gorder  []string
	types   map[string]*obj
	objs    []*obj
	ret     *val
}

// Claims returns the claims of a stub.
func Claims(stub []byte) ([]Claim, error) {
	chunk, err := parse.ParseChunk(stub, "stub.lua", parse.Options{Dialect: parse.LuaJIT, Tokens: true})
	if err != nil {
		return nil, err
	}
	r := &reader{
		src: stub, info: doc.Parse(chunk),
		locals: map[string]*val{}, globals: map[string]*val{}, types: map[string]*obj{},
	}
	for _, s := range chunk.Stmts {
		r.stmt(s)
	}
	r.paths()
	return r.claims(), nil
}

func (r *reader) line(n ast.Element) int {
	if p, ok := n.(ast.PositionHolder); ok {
		return p.Line()
	}
	return 0
}

// tags returns the doc tags of a statement.
func (r *reader) tags(s ast.Stmt) []doc.Tag {
	var out []doc.Tag
	for _, b := range r.info.Of(s) {
		out = append(out, b.Tags...)
	}
	return out
}

func (r *reader) newObj(name string, s ast.Stmt) *obj {
	o := &obj{name: name, line: r.line(s)}
	for _, t := range r.tags(s) {
		switch t := t.(type) {
		case *doc.ClassTag:
			if t.Name != nil {
				o.typ = t.Name.Name
			}
		case *doc.FieldTag:
			if t.Key != nil {
				o.fields = append(o.fields, &fieldDoc{key: unquote(t.Key.Text), typ: doc.FormatType(t.Type), optional: t.Optional})
			}
		}
	}
	if o.typ != "" {
		r.types[o.typ] = o
	}
	r.objs = append(r.objs, o)
	return o
}

func unquote(s string) string {
	if u, err := strconv.Unquote(s); err == nil {
		return u
	}
	return s
}

// rets returns the types of the @return lines of a statement.
func (r *reader) rets(s ast.Stmt) []string {
	var out []string
	for _, t := range r.tags(s) {
		if rt, ok := t.(*doc.ReturnTag); ok {
			for _, it := range rt.Returns {
				out = append(out, doc.FormatType(it.Type))
			}
		}
	}
	return out
}

func (r *reader) setVar(name string, v *val, local bool) {
	if local {
		r.locals[name] = v
		return
	}
	if _, ok := r.locals[name]; ok {
		r.locals[name] = v
		return
	}
	if _, ok := r.globals[name]; !ok {
		r.gorder = append(r.gorder, name)
	}
	r.globals[name] = v
}

func (r *reader) lookup(name string) *val {
	if v, ok := r.locals[name]; ok {
		return v
	}
	return r.globals[name]
}

// target resolves the table and key of an assignment target a.b.c.
func (r *reader) target(e ast.Expr) (*obj, string, bool) {
	g, ok := e.(*ast.AttrGetExpr)
	if !ok {
		return nil, "", false
	}
	k, ok := g.Key.(*ast.StringExpr)
	if !ok {
		return nil, "", false
	}
	o := r.objOf(g.Object)
	if o == nil {
		return nil, "", false
	}
	return o, k.Value, true
}

func (r *reader) objOf(e ast.Expr) *obj {
	switch e := e.(type) {
	case *ast.IdentExpr:
		if v := r.lookup(e.Value); v != nil {
			return v.o
		}
	case *ast.AttrGetExpr:
		if o, k, ok := r.target(e); ok {
			if v := o.members[k]; v != nil {
				return v.o
			}
		}
	}
	return nil
}

// value is the value of a right-hand side: a table, a function, another
// table; nil for one of no claim (nil, require(...)).
func (r *reader) value(e ast.Expr, s ast.Stmt, name string) *val {
	switch e := e.(type) {
	case *ast.TableExpr:
		return &val{o: r.newObj(name, s), line: r.line(s)}
	case *ast.FunctionExpr:
		return &val{fn: e, rets: r.rets(s), line: r.line(s)}
	case *ast.IdentExpr, *ast.AttrGetExpr:
		if o := r.objOf(e); o != nil {
			return &val{o: o, line: r.line(s)}
		}
		if g, ok := e.(*ast.AttrGetExpr); ok {
			if o, k, ok := r.target(g); ok && o.members[k] != nil {
				return &val{aliasOf: o, aliasKey: k, line: r.line(s)}
			}
		}
	}
	return nil
}

func (r *reader) stmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.LocalAssignStmt:
		if s.IsFunction && len(s.Exprs) == 1 {
			if fn, ok := s.Exprs[0].(*ast.FunctionExpr); ok {
				r.setVar(s.Names[0], &val{fn: fn, rets: r.rets(s), line: r.line(s)}, true)
			}
			return
		}
		for i, name := range s.Names {
			var v *val
			if i < len(s.Exprs) {
				v = r.value(s.Exprs[i], s, name)
			}
			r.setVar(name, v, true)
		}
	case *ast.AssignStmt:
		if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
			return
		}
		switch t := s.Lhs[0].(type) {
		case *ast.IdentExpr:
			r.setVar(t.Value, r.value(s.Rhs[0], s, t.Value), false)
		case *ast.AttrGetExpr:
			if o, k, ok := r.target(t); ok {
				o.set(k, r.value(s.Rhs[0], s, k))
			}
		}
	case *ast.FuncDefStmt:
		v := &val{fn: s.Func, rets: r.rets(s), line: r.line(s)}
		if s.Name.Receiver != nil {
			o := r.objOf(s.Name.Receiver)
			if o != nil {
				v.self = true
				o.set(s.Name.Method, v)
			}
			return
		}
		switch f := s.Name.Func.(type) {
		case *ast.IdentExpr:
			r.setVar(f.Value, v, false)
		case *ast.AttrGetExpr:
			if o, k, ok := r.target(f); ok {
				v.init = k == "__init"
				o.set(k, v)
			}
		}
	case *ast.ReturnStmt:
		if len(s.Exprs) == 1 {
			if id, ok := s.Exprs[0].(*ast.IdentExpr); ok {
				r.ret = r.lookup(id.Value)
			}
		}
	}
}

// paths gives each table of the stub the path of the module's value it
// is, from the module's value and the globals through the fields: the
// members set by statements and, for a class, the fields its @class
// types with another class of the stub (__base, __parent, __class).
func (r *reader) paths() {
	type item struct {
		o   *obj
		ref Ref
	}
	var queue []item
	if r.ret != nil && r.ret.o != nil {
		queue = append(queue, item{r.ret.o, Ref{Root: "ret"}})
	}
	for _, name := range r.gorder {
		if v := r.globals[name]; v != nil && v.o != nil {
			queue = append(queue, item{v.o, Ref{Root: "G", Path: []string{name}}})
		}
	}
	for len(queue) > 0 {
		it := queue[0]
		queue = queue[1:]
		if it.o.ref != nil {
			continue
		}
		ref := it.ref
		it.o.ref = &ref
		for _, k := range it.o.keys {
			if v := it.o.members[k]; v != nil && v.o != nil {
				queue = append(queue, item{v.o, ref.field(k)})
			}
		}
		for _, f := range it.o.fields {
			if o := r.types[f.typ]; o != nil && !f.optional && f.key != "__class" {
				queue = append(queue, item{o, ref.field(f.key)})
			}
		}
	}
}

// machinery are the fields of a class's object whose claims are made
// apart.
var machinery = map[string]bool{"__name": true, "__base": true, "__parent": true, "__init": true, "__inherited": true}

func (r *reader) claims() []Claim {
	var out []Claim
	for name, v := range r.globals {
		if v != nil && v.fn != nil {
			out = append(out, funcClaim(Ref{Root: "G", Path: []string{name}}, v))
		}
	}
	if r.ret != nil && r.ret.fn != nil {
		out = append(out, funcClaim(Ref{Root: "ret"}, r.ret))
	}
	for _, o := range r.objs {
		if o.ref == nil {
			continue
		}
		out = append(out, Claim{Kind: "table", At: *o.ref, Line: o.line})
		for _, k := range o.keys {
			v := o.members[k]
			at := o.ref.field(k)
			switch {
			case v == nil:
			case v.fn != nil:
				out = append(out, funcClaim(at, v))
			case v.o != nil && v.o.ref != nil && v.o.ref.String() != at.String():
				out = append(out, Claim{Kind: "same", At: at, Other: *v.o.ref, Line: v.line})
			case v.aliasOf != nil && v.aliasOf.ref != nil:
				out = append(out, Claim{Kind: "same", At: at, Other: v.aliasOf.ref.field(v.aliasKey), Line: v.line})
			}
		}
		class := strings.HasSuffix(o.typ, ".Class") && r.types[strings.TrimSuffix(o.typ, ".Class")] != nil
		var base *obj
		if class {
			base = r.types[strings.TrimSuffix(o.typ, ".Class")]
		}
		for _, f := range o.fields {
			if f.optional {
				continue
			}
			at := o.ref.field(f.key)
			switch {
			case class && f.key == "__name":
				out = append(out, Claim{Kind: "string", At: at, Line: o.line})
			case class && machinery[f.key]:
				if t := r.types[f.typ]; t != nil && t.ref != nil && t.ref.String() != at.String() {
					out = append(out, Claim{Kind: "same", At: at, Other: *t.ref, Line: o.line})
				}
			case class:
				// a class variable
				out = append(out, Claim{Kind: "present", At: at, Line: o.line})
			case f.key == "__class":
				// the instances' base names its class object
				if t := r.types[f.typ]; t != nil && t.ref != nil {
					out = append(out, Claim{Kind: "same", At: at, Other: *t.ref, Line: o.line})
				}
			}
		}
		if class && base != nil {
			var fields []string
			for _, f := range base.fields {
				if !f.optional && f.key != "__class" {
					fields = append(fields, f.key)
				}
			}
			out = append(out, Claim{Kind: "instance", At: *o.ref, Class: strings.TrimSuffix(o.typ, ".Class"), Fields: fields, Line: o.line})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func funcClaim(at Ref, v *val) Claim {
	c := Claim{Kind: "func", At: at, Line: v.line}
	if v.self {
		c.Params = 1
	}
	c.Params += len(v.fn.ParList.Names)
	c.Vararg = v.fn.ParList.HasVargs
	if !v.init {
		c.Rets = true
		for _, t := range v.rets {
			if strings.HasSuffix(t, "...") {
				c.More = true
			} else {
				c.Fixed++
			}
		}
	}
	return c
}

func isIdent(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}
