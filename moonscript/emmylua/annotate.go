package emmylua

// The annotations of the compiled Lua: the compiler writes them before the
// Lua code of the declarations (compiler.Options.Annotate).

import (
	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
	"github.com/tarantool-contrib/go-moonscript/moonscript/compiler"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

// declTags are the tags EmmyLua binds to a declaration only (a local, a
// field), not to a function assigned to a local declared before.
var declTags = map[string]bool{
	"type": true, "deprecated": true, "private": true, "protected": true, "public": true,
	"package": true, "readonly": true, "version": true, "see": true, "source": true, "module": true,
}

// Annotations returns the annotations of the compiled Lua of a module
// parsed with its comments (parse.Options.Comments), for
// compiler.Options.Annotate; compile the same tree. They are the stub's:
// each function gets the annotations written for it and the generated
// ones (in a class, a method's self is an instance, a fat arrow class
// function's the class object), a class the annotations of its class
// object before its code and those of its instances before its base
// table, whose functions are its methods; the annotations that declare
// types apart from any code go first. opts.Module names the module as for
// Stub.
func Annotations(src string, f *parse.File, opts Options) compiler.Annotator {
	m := newModule(newSource(src, f.Comments), treeOf(f), opts.Module)
	w := &writer{m: m, locals: map[string]bool{}, annotate: true}
	a := &annotator{
		fns:     map[*ast.Node]compiler.FunctionAnnotations{},
		classes: map[*ast.Node]compiler.ClassAnnotations{},
	}

	// the written annotations of every function declared by a statement,
	// a class member or a table field
	written := map[*ast.Node]*block{}
	for n, b := range m.docs {
		for _, fn := range declaredFunctions(n) {
			written[fn] = b
		}
	}
	self := map[*ast.Node]docLine{}
	ctors := map[*ast.Node]bool{}
	for _, c := range m.classes {
		instance, object := w.classDocs(c, true)
		a.classes[c.node] = compiler.ClassAnnotations{Head: object, Base: instance, Object: c.classType()}
		for _, mm := range c.methods {
			if mm.fn != nil && mm.fn.At(4) == "fat" {
				self[mm.fn] = selfParam(c.typ)
			}
		}
		for _, s := range c.statics {
			if s.fn != nil && s.fn.At(4) == "fat" {
				self[s.fn] = selfParam(c.classType())
			}
		}
		if c.ctor != nil {
			self[c.ctor.fn] = selfParam(c.typ)
			ctors[c.ctor.fn] = true
		}
	}
	var walk func(v any)
	walk = func(v any) {
		n, ok := v.(*ast.Node)
		if !ok || n == nil {
			return
		}
		if n.Kind() == "fndef" {
			pre := valueSelf(n)
			if l, ok := self[n]; ok {
				pre = []docLine{l}
			}
			doc := written[n]
			lines := w.capture(func() {
				w.written(doc, func(l *docLine) bool { return declTags[unitTag(doc, l)] })
				w.generated(doc, n, pre, !ctors[n])
			})
			decl := w.capture(func() {
				w.written(doc, func(l *docLine) bool { return !declTags[unitTag(doc, l)] })
			})
			a.fns[n] = compiler.FunctionAnnotations{Decl: decl, Lines: lines}
		}
		for _, it := range n.Items {
			walk(it)
		}
	}
	walk(treeOf(f))

	// the type declarations bound to no function nor class
	blocks := append(append([]*block(nil), m.free...), m.sortedDocs()...)
	sortBlocks(blocks)
	for _, b := range blocks {
		if !m.used[b] && b.definesTypes() {
			a.header = append(a.header, w.capture(func() { w.written(b, nil) })...)
			a.header = append(a.header, "")
		}
	}
	return a
}

// unitTag is the tag of the unit of l in b: its own, or for a "---|" or
// description line after a tag, that tag's.
func unitTag(b *block, l *docLine) string {
	tag := ""
	for i := range b.lines {
		x := &b.lines[i]
		if x.tag != "|" && x.tag != "" || x.tag == "" && tag == "" {
			tag = x.tag
		}
		if x == l {
			return tag
		}
	}
	return l.tag
}

// declaredFunctions returns the functions a bound node declares: the
// function values of an assignment or an export, of a key/value tuple.
func declaredFunctions(n any) []*ast.Node {
	node, ok := n.(*ast.Node)
	if !ok {
		return nil
	}
	var values *ast.Node
	switch node.Kind() {
	case "assign":
		values = asNode(node.At(3))
	case "export":
		values = asNode(node.At(3))
	case "":
		if node.Len() == 2 {
			values = ast.New(node.At(2))
		}
	}
	var out []*ast.Node
	if values != nil {
		for _, v := range values.Items {
			if fn := asNode(v); fn != nil && fn.Kind() == "fndef" {
				out = append(out, fn)
			}
		}
	}
	return out
}

type annotator struct {
	header  []string
	fns     map[*ast.Node]compiler.FunctionAnnotations
	classes map[*ast.Node]compiler.ClassAnnotations
}

func (a *annotator) Header() []string { return a.header }

func (a *annotator) Function(fn *ast.Node) compiler.FunctionAnnotations { return a.fns[fn] }

func (a *annotator) Class(cls *ast.Node) compiler.ClassAnnotations { return a.classes[cls] }
