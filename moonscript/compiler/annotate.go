package compiler

// EmmyLua annotations in the output (Options.Annotate, moonc
// --emmylua-annotate): comment lines the compiler writes before the Lua
// code of declarations. They are lines of their own, so the line mapping
// (posmap) counts them like the code; a cast is a comment at the end of a
// line. Without an Annotator nothing here changes the output.

import (
	"strings"

	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
)

// Annotator gives the annotations of the declarations of a source, by
// node of its parse tree (package emmylua).
type Annotator interface {
	// Header returns the lines at the top of the output: the
	// annotations that declare types apart from any code.
	Header() []string
	// Function returns the annotations of the Lua function compiled from
	// fn, a fndef.
	Function(fn *ast.Node) FunctionAnnotations
	// Class returns the annotations of the class cls, a class node.
	Class(cls *ast.Node) ClassAnnotations
}

// FunctionAnnotations are the annotations of a function. They are written
// when the line of the function declares or assigns it (local f =
// function, f = function, a.b = function, a table field), where EmmyLua
// binds them to it.
type FunctionAnnotations struct {
	// Decl goes before the local of the function when the compiler
	// declares it on a line of its own (local f, then f = function):
	// the tags EmmyLua binds to a declaration only (@type, @deprecated,
	// ...). Otherwise it goes before the function's line, with Lines.
	Decl []string
	// Lines go before the line of the function.
	Lines []string
}

// ClassAnnotations are the annotations of a class.
type ClassAnnotations struct {
	// Head goes before the class's code: they belong to the local the
	// class declares (local Name), else they stand alone.
	Head []string
	// Base goes before its base table (local _base_0 = {...}), whose
	// functions are the methods.
	Base []string
	// Object is the type of the class object: its local is declared with
	// it and the value setmetatable returns cast to it.
	Object string
}

// annotator returns the root's Annotator, nil when annotations are off.
func (b *Block) annotator() Annotator {
	if o := &b.root.options; o.Annotate != nil && !o.Correlate {
		return o.Annotate
	}
	return nil
}

// annotateHeader writes the header annotations at the top of the root.
func (b *Block) annotateHeader() {
	if a := b.annotator(); a != nil {
		for _, l := range a.Header() {
			b.Add(l)
		}
	}
}

// functionDocs returns the annotation lines before the line of the
// function fn.
func (b *Block) functionDocs(fn *ast.Node) []string {
	a := b.annotator()
	if a == nil {
		return nil
	}
	docs := a.Function(fn)
	if b.root.declDocs[fn] {
		return docs.Lines
	}
	return append(append([]string(nil), docs.Decl...), docs.Lines...)
}

// declarationDocs writes the declaration annotations of the function an
// assignment of one name declares on a line of its own (local f), before
// that line.
func (b *Block) declarationDocs(undeclared []string, names, values *ast.Node) {
	a := b.annotator()
	if a == nil || len(undeclared) != 1 || names.Len() != 1 || values.Len() != 1 {
		return
	}
	fn, ok := values.At(1).(*ast.Node)
	if !ok || ntype(fn) != "fndef" {
		return
	}
	decl := a.Function(fn).Decl
	if len(decl) == 0 {
		return
	}
	for _, l := range decl {
		b.Add(l)
	}
	if b.root.declDocs == nil {
		b.root.declDocs = map[*ast.Node]bool{}
	}
	b.root.declDocs[fn] = true
}

// headDocLines writes the annotation lines before a class: they belong to
// the local the class declares, if it declares one (local Name), else they
// stand alone, followed by a blank line.
func headDocLines(lines []string, name any) any {
	if len(lines) == 0 {
		return noop()
	}
	return NewRun(func(b *Block) {
		for _, l := range lines {
			b.Add(l)
		}
		if s, ok := name.(string); !ok || b.HasName(s, true) || b.NameExported(s) {
			b.Add("")
		}
	})
}

// docLines is a statement writing annotation lines, a noop without any.
func docLines(lines []string) any {
	if len(lines) == 0 {
		return noop()
	}
	return NewRun(func(b *Block) {
		for _, l := range lines {
			b.Add(l)
		}
	})
}

// typeDoc is the annotation of a local of type typ ("" for none).
func typeDoc(typ string) []string {
	if typ == "" {
		return nil
	}
	return []string{"---@type " + typ}
}

// castTo casts the value v to the type typ ("" for none) with an inline
// annotation after it.
func castTo(v any, typ string) any {
	if typ == "" {
		return v
	}
	return node("annotated", v, " --[[@as "+typ+"]]")
}

// compileAnnotated is the value compiler of castTo's node: the value
// followed by its inline annotation.
func compileAnnotated(b *Block, v any, _ ...any) any {
	n := v.(*ast.Node)
	return b.Line(b.Value(n.At(2)), n.At(3).(string))
}

// annotatable reports whether the annotations of a function can go
// before the line that defines it, whose text before the function is
// prefix: a declaration or an assignment of a name, a field (a.b, a["b"])
// or a table key (["b"]), where EmmyLua binds them to the function.
func annotatable(prefix string) bool {
	p, ok := strings.CutSuffix(prefix, " = ")
	if !ok {
		return false
	}
	p = strings.TrimPrefix(p, "local ")
	if rest, ok := cutStringKey(p); ok {
		return rest == ""
	}
	p, ok = cutName(p)
	if !ok {
		return false
	}
	for p != "" {
		switch {
		case strings.HasPrefix(p, "."):
			if p, ok = cutName(p[1:]); !ok {
				return false
			}
		default:
			if p, ok = cutStringKey(p); !ok {
				return false
			}
		}
	}
	return true
}

// cutName cuts the Lua name s starts with.
func cutName(s string) (rest string, ok bool) {
	i := 0
	for i < len(s) {
		c := s[i]
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			break
		}
		i++
	}
	if i == 0 || s[0] >= '0' && s[0] <= '9' || luaKeywords[s[:i]] {
		return s, false
	}
	return s[i:], true
}

// cutStringKey cuts the index by a string without escapes s starts with,
// ["key"].
func cutStringKey(s string) (rest string, ok bool) {
	if !strings.HasPrefix(s, `["`) {
		return s, false
	}
	end := strings.Index(s[2:], `"]`)
	if end < 0 || strings.ContainsAny(s[2:2+end], `\"`) {
		return s, false
	}
	return s[2+end+2:], true
}

// isAnnotation reports whether an output line is an annotation line, the
// only comments the compiler writes.
func isAnnotation(line string) bool { return strings.HasPrefix(line, "--") }
