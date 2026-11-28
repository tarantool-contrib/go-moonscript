// Package moonscript is a Go port of the MoonScript v0.8.0 compiler.
package moonscript

import (
	"errors"

	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
	"github.com/tarantool-contrib/go-moonscript/moonscript/compiler"
	"github.com/tarantool-contrib/go-moonscript/moonscript/emmylua"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

// Options are compile options (see moonscript.base to_lua).
// EmmyLuaAnnotate writes EmmyLua annotations into the code (package
// emmylua); it cannot be used with Correlate.
type Options = compiler.Options

// Posmap maps Lua output line numbers to 1-based source byte offsets.
type Posmap = map[int]int

// ToLua compiles MoonScript source to Lua, mirroring moonscript.base.to_lua:
// errors carry the reference's message format.
func ToLua(src string, opts Options) (string, Posmap, error) {
	var tree *ast.Node
	if opts.EmmyLuaAnnotate {
		if opts.Correlate {
			return "", nil, errors.New("moonscript: EmmyLuaAnnotate and Correlate cannot be used together")
		}
		f, err := parse.Parse(src, parse.Options{Comments: true})
		if err != nil {
			return "", nil, err
		}
		tree = f.Tree
		opts.Annotate = emmylua.Annotations(src, f, emmylua.Options{})
	} else {
		var err error
		if tree, err = parse.String(src); err != nil {
			return "", nil, err
		}
	}
	if opts.Correlate && opts.Source == "" {
		opts.Source = src
	}
	code, posmap, cerr := compiler.Tree(tree, opts)
	if cerr != nil {
		return "", nil, &Error{Msg: compiler.FormatError(cerr.Msg, cerr.Pos, src), Pos: cerr.Pos}
	}
	return code, posmap, nil
}

// EmmyLuaStub returns the EmmyLua ---@meta stub of the module whose source
// is src, declared as module (the name require takes; "" for none): see
// package emmylua. Errors are parse errors.
func EmmyLuaStub(src, module string) (string, error) {
	return emmylua.Stub(src, emmylua.Options{Module: module})
}

// Error is a compile error.
type Error struct {
	Msg string
	Pos int
}

func (e *Error) Error() string { return e.Msg }
