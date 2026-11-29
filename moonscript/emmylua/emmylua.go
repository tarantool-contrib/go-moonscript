// Package emmylua writes EmmyLua annotations for MoonScript modules: the
// ---@meta stub of a module (Stub), for the Lua code that uses it, and the
// annotations of the compiled Lua (Annotations).
//
// A stub declares what the module's structure shows: its classes (the
// instance type, with the fields assigned in new, optional unless every
// path of new assigns them a value that is not nil, and the methods, and the class object's type,
// with the constructor, the class variables and MoonScript's __name,
// __base, __parent and __init), its functions with their parameters (a
// default value makes one optional, a fat arrow takes self) and results,
// the globals it exports and the value the file returns. What it cannot
// know is any: what a branch or a loop may assign, the values of a call a
// function returns.
//
// The annotations written in the module's comments ("---@param x integer",
// any "---@" line, "---|" lines and "---" descriptions) are bound to the
// statement, class member or table field on the line after their block of
// comment lines, as EmmyLua binds them in Lua, and passed through as
// written: a written @param replaces the generated one of the same name, a
// written @class names the class, written @return lines replace all the
// generated ones.
package emmylua

import (
	"strings"

	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

// Options are the options of Stub and Annotations.
type Options struct {
	// Module is the module's name, the one require takes ("" when
	// unknown): the class of the table the module returns and an
	// anonymous class it returns are named after it. The stub's
	// ---@meta does not name the module (tools name it after the stub's
	// path): emmylua 0.25.1 registers a file that names its module after
	// the module's other files, so the compiled Lua of the module would
	// win over the stub.
	Module string
}

// Stub returns the stub of the module whose source is src. A parse error
// is the parser's.
func Stub(src string, opts Options) (string, error) {
	f, err := parse.Parse(src, parse.Options{Comments: true})
	if err != nil {
		return "", err
	}
	return StubFile(src, f, opts), nil
}

// StubFile returns the stub of a module parsed with its comments
// (parse.Options.Comments).
func StubFile(src string, f *parse.File, opts Options) string {
	return newModule(newSource(src, f.Comments), treeOf(f), opts.Module).stub(opts)
}

// ModuleName returns the name require takes for the module at path, a
// slash-separated path relative to a directory of package.path (or of a
// stub directory), with or without its ".moon" or ".lua": the parts with
// dots, "init" naming its directory. It returns "" when path is not a
// module name (".." or a part with a dot or white space).
func ModuleName(path string) string {
	path = strings.TrimSuffix(strings.TrimSuffix(path, ".lua"), ".moon")
	var parts []string
	for _, p := range strings.Split(path, "/") {
		switch p {
		case "", ".":
			continue
		case "..":
			return ""
		}
		if strings.ContainsAny(p, ". \t\r\n") {
			return ""
		}
		parts = append(parts, p)
	}
	if len(parts) > 1 && parts[len(parts)-1] == "init" {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, ".")
}

func treeOf(f *parse.File) *ast.Node {
	if f.Tree == nil {
		return ast.New()
	}
	return f.Tree
}
