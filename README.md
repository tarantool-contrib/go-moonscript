[![Status: maintained](https://img.shields.io/badge/status-maintained-brightgreen)](https://github.com/tarantool-contrib/rfcs/blob/master/text/0002-governance.md#module-status)
[![CI](https://github.com/tarantool-contrib/go-moonscript/actions/workflows/ci.yml/badge.svg?branch=master)](https://github.com/tarantool-contrib/go-moonscript/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/tarantool-contrib/go-moonscript.svg)](https://pkg.go.dev/github.com/tarantool-contrib/go-moonscript)

# go-moonscript

The monorepo of the Go Lua tooling of tarantool-contrib (the repository is
to be renamed): one Go module, `github.com/tarantool-contrib/go-moonscript`, whose trees
share one Lua front end and VM, the gopher-lua fork.

| Tree | What |
| --- | --- |
| [`lua/`](lua) | the gopher-lua fork: a Lua 5.1 and LuaJIT 2.1 VM in Go (package `lua`), its parser (`lua/parse`, `lua/ast`), name resolution (`lua/scope`), printing and formatting (`lua/format`), control and data flow (`lua/flow`), sandboxes (`lua/sandbox`); its changes to gopher-lua v1.1.2 are listed in [`lua/CHANGES.md`](lua/CHANGES.md) |
| [`moonscript/`](moonscript), [`cmd/moonc`](cmd/moonc), [`cmd/moon`](cmd/moon) | the MoonScript port, the subject of the rest of this file |
| [`luascope/`](luascope) | static analysis of Lua code: globals, required modules, allowlists ([README](luascope/README.md)); was [bigbes/go-luascope](https://github.com/bigbes/go-luascope) |
| [`luamerge/`](luamerge) | bundles a multi-file Lua project into one self-contained file: a library and the `luamerge` CLI ([README](luamerge/README.md)); was [tarantool/go-luamerge](https://github.com/tarantool/go-luamerge) |
| [`internal/`](internal) | the Lua test suites run on the VM, the code generators and tools |

luascope and luamerge came with their history (`git log --follow` reaches
into it) and keep their own README, CHANGELOG, CONTRIBUTING and LICENSE.

A native Go port of [MoonScript](https://moonscript.org) v0.8.0, the
language that compiles to Lua. It needs no Lua, LuaRocks or C toolchain:

- **compiler** — MoonScript to Lua, with output byte-identical to upstream
  `moonc` 0.8.0: the same Lua code, the same line tables, the same parse and
  compile error messages;
- **`moonc`** — the command-line compiler, with the upstream flags (`-p`,
  `-o`, `-t`, `-T`, `-X`, `-b`, `--correlate`, stdin) and the linter
  (`moonc -l`);
- **`moon`** — runs MoonScript scripts on [gopher-lua](https://github.com/yuin/gopher-lua)
  (a Lua 5.1 VM in Go), with upstream's error rewriting (tracebacks point at
  `.moon` lines), the `.moon` module loader and `moon -c` coverage;
- **packages** for Go programs: the compiler (`moonscript`), the parser
  (`moonscript/parse`), the linter (`moonscript/lint`) and the Lua runtime
  (`moonscript/runtime`).

It is for Go programs and tools that need to compile or run MoonScript:
build pipelines, editors and language tooling, applications embedding Lua.
It does not depend on Tarantool.

## Installation

### The commands

```sh
go install github.com/tarantool-contrib/go-moonscript/cmd/moonc@latest
go install github.com/tarantool-contrib/go-moonscript/cmd/moon@latest
```

`go install` puts `moonc` and `moon` into `$(go env GOPATH)/bin` (or
`$GOBIN`); add that directory to `PATH`. Use a release tag instead of
`@latest` to pin a version, e.g. `@v0.1.0`. There are no prebuilt binaries
of them yet (luamerge's are released, see its README).

From a checkout:

```sh
git clone git@github.com:tarantool-contrib/go-moonscript.git
cd go-moonscript
go build ./cmd/moonc ./cmd/moon     # ./moonc and ./moon
```

### The library

```sh
go get github.com/tarantool-contrib/go-moonscript@latest
```

The MoonScript packages and the fork import nothing outside the Go standard
library; the module's requirements (go-config, pflag, testify) are
luamerge's.

Supported Go versions: **1.26 (1.26.5 or later) and 1.27** (the two latest
releases; CI tests both).

## Quick start

```sh
$ cat hello.moon
greet = (name) -> print "hello #{name}"
greet "world"
$ moonc -p hello.moon
local greet
greet = function(name)
  return print("hello " .. tostring(name))
end
return greet("world")
$ moon hello.moon
hello world
$ moonc hello.moon      # writes hello.lua
$ echo 'x = 1' > bad.moon
$ moonc -l bad.moon     # lint
bad.moon

line 1: assigned but unused `x`
===============================
> x = 1

```

## Usage

### moonc

`moonc` behaves like upstream `moonc` 0.8.0:

```sh
moonc hello.moon              # compile to hello.lua, next to the source
moonc src/                    # every .moon file under src/, recursively
moonc -t build/ src/          # write the .lua files under build/ (build/src/...)
moonc -o out.lua hello.moon   # to a given file
moonc -p hello.moon           # print the Lua code
echo 'print ...' | moonc -    # compile standard input, print the Lua code
moonc --correlate -p f.moon   # Lua lines at the same line numbers as the source
moonc -T hello.moon           # print the parse tree
moonc -X hello.moon           # print the Lua line -> source position map
moonc -l src/                 # lint instead of compiling
moonc -h                      # all options
moonc --emmylua-stubs stubs/ src/   # also write an EmmyLua stub per module
moonc --emmylua-annotate -p f.moon  # EmmyLua annotations in the Lua code
```

A file that fails to compile is reported on standard error, as
`hello.moon	failed to parse at line 1, column 5: ...`, and `moonc` exits
with status 1.

The linter reports global accesses, unused variables, assignments to
constants and imports that overwrite a name; `--lint-stage` and
`--exclude-lint-stage` select the checks, `--lint-format compact` prints
one `file:line:col: message` line per report. Extra allowed globals per file come
from a `lint_config.lua` module found on `package.path` (`./lint_config.lua`
first), as upstream does:

```lua
return {
  whitelist_globals = {
    ["spec/"] = { "describe", "it", "assert" }, -- Lua pattern -> globals
  },
}
```

### EmmyLua stubs and annotations

`moonc --emmylua-stubs DIR` also writes, for each module it compiles, an
[EmmyLua](https://github.com/EmmyLuaLs/emmylua-analyzer-rust) `---@meta`
stub: the declarations of what the module provides, for the Lua code that
uses it, in emmylua, LuaLS and other tools that read EmmyLua annotations.
The stub of `src/a/b.moon` goes where `-t DIR` would put its compiled
file, `DIR/src/a/b.lua`. The stub directory is a definitions root for the
tools, not for the runtime: make the directory of the stubs that matches a
root of `package.path` a library of the tool (here `DIR/src`, as in
`"workspace": {"library": ["DIR/src"]}` of `.emmyrc.json`), and keep it out
of `package.path`.

From the code's structure, a stub declares:

```moonscript
class Foo extends Bar
  @count: 0
  new: (name) => @name = name
  greet: (whom = "you") => "hi " .. whom

Foo
```

```lua
---@meta

---@class Foo: Bar
---@field name? any
---@field __class Foo.Class
local Foo = {}

---@param whom? any
---@return any
function Foo:greet(whom) end

---@class Foo.Class: Bar.Class
---@overload fun(name: any): Foo
---@field count any
---@field __name string
---@field __base Foo
---@field __parent Bar.Class
---@field __inherited? fun(self: Foo.Class, child: table)
local FooClass = {}

---@param self Foo
---@param name any
function FooClass.__init(self, name) end

return FooClass
```

- a class is two types: its instances (`Foo`: the fields assigned to
  `@name` in `new`, optional (`name?`) unless every path of `new` assigns
  them a value that is not nil (a literal, a function, an arithmetic
  operation; any value typed by a written `---@type`) and nothing clears
  them after; as optional ones in the other methods; the methods, a method
  that a field of the same name may hide declared a field of any type; the
  values of the class body; `__class`) and its class object
  (`Foo.Class`: the constructor as an `---@overload`, the class variables
  and functions, `__name`, `__base`, `__parent`, `__init`). Neither claims
  the other's members (a class object also reaches the methods, through its
  `__index`, but does not declare them). A class of the module that is
  the parent is named as it is; another module's, by the name of the
  parent expression (`extends Bar`, `extends lapis.Application`), whose
  stub declares it;
- a function: its parameters (a default value makes one optional, `x?`,
  but does not type it; a fat arrow outside a class takes `self` first)
  and as many `any` results as it returns, `any ...` for the values of a
  call or of `...` it ends with;
- the globals of `export` (and of `export *`, `export ^`);
- the value the file returns, what `require` gives: a class (its class
  object), a function, a table (its fields, `M = {}` filled by `M.name =
  ...` and `M["name"] = ...` too, a class `---@class` named after the
  module), another module.

Anything else is `any`: a local, a global or a field an `if`, a `switch`
or a loop may assign (not a local of its own block), a variable assigned
twice by one assignment (`a, a = x, y`) or by destructuring, the value of
a file that returns in a branch or a block or ends with one.

The stub follows the statements of the module as they run when it loads.
It does not see what code it calls does: a function that sets a field of
a table passed to it, a function of the module run later that assigns a
variable of the module, a parent class's `__inherited` that changes its
children, a metatable, `rawset` or `debug` change values without the stub
knowing. (Of a class whose parent, or an ancestor, is a class of the
module with an `__inherited`, the stub declares `__init` a `function`:
the hook may replace it; the constructor keeps `new`'s parameters.) A file that calls `module` or `setfenv` assigns the globals of
another table: the stub declares none, and its value is `any`. The
stub's `---@meta` names no module, the tool
names it after the stub's path: emmylua 0.25.1 resolves a `require` to the
first file it registered for the module, and it registers a meta file that
names its module after the module's other files, so the module's compiled
Lua, when the tool sees it under the same module name, would win.

Annotations written in the MoonScript comments are passed through as
written:

```moonscript
---Formats a value.
---@param value any
---@param width? integer the width, 8 by default
---@return string
format = (value, width = 8) -> ...
```

- the annotation lines are the comments that start with `---` (not
  `----`): any `---@` tag, `---|` lines and `---` descriptions;
- they bind as EmmyLua binds them in Lua: the comments that fill
  consecutive lines on their own make a block (a blank line or a line of
  code ends it), and the block belongs to the statement, class member or
  table field on the line right after it. A comment after code on its line
  belongs to nothing;
- a written `---@param name` replaces the generated one of the same name,
  a written `---@class Name` names the class (and `Name.Class` its class
  object), the written `---@return` lines replace all the generated ones,
  in their order; a written `---@overload` in a class's block, and a
  written `---@field` of a class variable, go to the class object;
  `---@type T` on a field, a class variable or a value types it; the
  constructor's `---@overload` repeats the types of `new`'s written
  `---@param` lines;
- the blocks that declare types (`---@class`, `---@alias`, `---@enum`)
  bound to nothing the stub declares are written apart.

The annotation lines are read as emmylua 0.25.1 reads them where the stub
puts them (by `lua/doc`): a tag, a name, a type mean what they mean to
emmylua. A malformed one still goes into the stub as it is, and moonc
warns of it, with `--emmylua-stubs` or `--emmylua-annotate`, at its line
of the `.moon` source (`a.moon:1:12: warning: doc-syntax-error: expect
type`; the exit status does not change); the Go API is
`emmylua.Problems`. Nothing else is checked: a type name is not resolved.

`moonc --emmylua-annotate` writes the same annotations (written and
generated) into the compiled Lua, before the declarations they describe,
so that tools see the types in the compiled code too: a function's before
the line that assigns it (and the `@type`, `@deprecated`, ... of a local
function before its `local f` line), a class's object type before its
code, its instance type before its base table, the class object's local
and value cast to its type (`--[[@as Foo.Class]]`). The code is the same
as without the option, plus these comment lines (and blank lines after
the blocks that stand alone, and the casts at the ends of lines); the line
map (`-X`, the rewriting of errors) counts them, so it stays exact. It
cannot be used with `--correlate`. Use one source for a module in a
tool's workspace: its stub (the compiled Lua of a library is not a root
of the tool), or its annotated compiled Lua.

From Go: `moonscript.EmmyLuaStub(src, module)` (or `emmylua.Stub` with
`emmylua.Options`) returns a stub, `moonscript.Options{EmmyLuaAnnotate:
true}` annotates the code `ToLua` returns, and `parse.Parse(src,
parse.Options{Comments: true})` returns the tree with the comments.

### moon

```sh
moon script.moon arg1 arg2    # run a script; arg and ... hold the arguments
moon -e 'print "sum", 1 + 2'  # run a string
moon -c script.moon           # run, then print a line coverage report
moon -d script.moon           # don't rewrite error tracebacks to .moon lines
MOON_LUA=luajit moon x.moon   # run in the LuaJIT 2.1 dialect, as luajit would
```

`require "name"` finds MoonScript modules along `package.moonpath`, which
is derived from `package.path` (`./?.lua` gives `./?.moon`), and Lua
modules along `package.path`. Errors point at the `.moon` source:

```
$ cat script.moon
f = ->
  -- comment
  error "boom"
f!
$ moon script.moon
moon: script.moon:3: (3) boom
stack traceback:
	[C]: in function 'error'
	script.moon:3: (3) in function 'f'
	script.moon:4: (5) in main chunk
```

(`(3)` is the line of the compiled Lua.) Only pure Lua modules can be
loaded: there are no C modules (and no `lpeg`).

### Compiling from Go

```go
import moonscript "github.com/tarantool-contrib/go-moonscript/moonscript"

code, posmap, err := moonscript.ToLua(`greet = (name) -> print "hello #{name}"`, moonscript.Options{})
if err != nil {
	// err.Error() is moonc's message:
	// failed to parse at line 1, column 5:
	//   x = = 1
	//       ^
	return err
}
// code is the Lua source; posmap maps its line numbers to byte offsets in
// the MoonScript source
```

`moonscript.Options` has upstream's compile options: `Correlate` (with
`Source`) for `--correlate`, and `NoImplicitReturnRoot`. A parse error is a
`*parse.Error`, a compile error a `*moonscript.Error` with the position.

Linting from Go:

```go
import "github.com/tarantool-contrib/go-moonscript/moonscript/lint"

report, found, err := lint.Code(src, "input.moon", nil, lint.Options{})
// found: there is something to report; report is moonc -l's text
```

### Running MoonScript from Go

The `runtime` package runs MoonScript on the gopher-lua in this module:

```go
import (
	lua "github.com/tarantool-contrib/go-moonscript/lua"
	"github.com/tarantool-contrib/go-moonscript/moonscript/runtime"
)

L := runtime.NewState() // standard libraries, and the moonscript and moon modules
defer L.Close()

// a Go function, callable from MoonScript
L.SetGlobal("greet", L.NewFunction(func(L *lua.LState) int {
	L.Push(lua.LString("hello, " + L.CheckString(1)))
	return 1
}))

// the .moon loader, for require (moon and require "moonscript" install it too)
if _, err := runtime.InsertLoader(L); err != nil {
	return err
}

fn, err := runtime.LoadString(L, `print greet "moon"`, "=example", runtime.Options{})
if err != nil {
	return err // a compile error
}
L.Push(fn)
if err := L.PCall(0, 0, nil); err != nil {
	return err // a runtime error
}
```

`runtime.LoadFile` and `runtime.DoFile` load `.moon` files (chunk name
`@path`, so errors name the file); `runtime.RewriteTraceback` and
`ReverseLineNumber` map Lua lines back to MoonScript lines, as `moon` does.
In Lua, `require "moonscript"` gives upstream's `moonscript.base` API
(`to_lua`, `loadstring`, `loadfile`, `dofile`, ...). See the
[package documentation](https://pkg.go.dev/github.com/tarantool-contrib/go-moonscript/moonscript/runtime)
and the [examples](moonscript/example_test.go).

The VM implements one of two Lua dialects, chosen when the state is
created:

```go
L := runtime.NewState()                                    // PUC Lua 5.1.5 (the default)
L := runtime.NewState(runtime.StateOptions(lua.DialectLuaJIT)) // LuaJIT 2.1
```

`DialectLua51` behaves as PUC Lua 5.1.5: its syntax, libraries, error
messages, `math.random` sequence (glibc's `rand`, as PUC on Linux) and
`#`/`next` on tables. `DialectLuaJIT` adds what LuaJIT 2.1 adds without its
5.2 compatibility mode: `goto` and labels, `\x`/`\z`/`\u{}` escapes, hex
floats, the `bit` library, a `jit` module (interpreter only),
`table.new`/`table.clear`, `load` with strings and modes, `xpcall` with
arguments and so on, with LuaJIT's number formatting and `math.random`,
and its number scanning (`lj_strscan`) for numerals and `tonumber`:
binary `0b101`, `tonumber("0b101")` is 5, `tonumber("nan(1)")` is nil.
There is no FFI. Its numerals `1LL`, `1ULL` and `12.5i` parse, as with
`luajit`, so that such sources load, but evaluating one raises "64-bit
integer literal '1LL' needs the FFI, which is not supported" (or "complex
number literal ..."). `moon` runs in the Lua 5.1 dialect, as the reference does;
with the environment variable `MOON_LUA=luajit` it runs in the LuaJIT
dialect and behaves like upstream `moon` run by `luajit` (`MOON_LUA=lua51`
or unset is the default, any other value is an error). The VM still keeps
some Lua 5.1 behaviour there: tail calls keep their frame (error positions
and tracebacks of `return error ...`), debug hooks are per coroutine and
fire on Lua 5.1's lines (`moon -c`), and `t[k]` errors say `field '?'`; see
the [`moon` documentation](cmd/moon/main.go).

Programs that build or transform Lua code can hand the VM the syntax tree
instead of printing Lua source and loading it again: `parse.ParseBytes`
(package `lua/parse`) gives the tree of a chunk,
`L.LoadAST(chunk, chunkname)` loads a tree as `L.LoadChunk` loads source
(the tree of a parsed chunk gives the same function), and
`lua.CompileAST(chunk, chunkname, dialect)` compiles one into a prototype.
A tree built or changed by hand is checked first, so that a broken one is a
compile error at its line rather than a crash; nodes without lines take the
line of the code before them. See `lua/compileast.go` and
its [examples](lua/compileast_example_test.go).

**Use this module's gopher-lua, not `github.com/yuin/gopher-lua`.** The Lua
types of the API (`*lua.LState`, `lua.LValue`, ...) belong to the patched
copy in `lua/`. They are not interchangeable with the
upstream package's types, so a program using both cannot pass states or
values between them.

## Compatibility

The port is checked against the reference implementation — upstream
MoonScript v0.8.0 on PUC Lua 5.1, built by [`scripts/moonref`](scripts/moonref):

- upstream's own specs: the compiler spec inputs and outputs, the parser and
  error specs, and the behavioural specs (run on gopher-lua);
- every code example of the MoonScript documentation;
- parse trees and error messages of about 500 hand-written edge cases, and
  differential fuzzing of the parser;
- a corpus of 19,712 real-world MoonScript files from 2,324 GitHub
  repositories (2.6 million lines) plus 55,595 mutated copies of them as
  parse and compile error cases: the parse trees, the Lua output, the error
  messages and the lint reports all match, checked in CI on every change.

Known differences:

- **`moon`** runs on gopher-lua, not PUC Lua: tracebacks are cut to fewer
  frames and there are no C modules (no `lpeg`). The VM's runtime error
  messages, `math.random` sequence and `pairs` order are Lua 5.1's, and
  the file and line in a rewritten error are the same.
- **`moon -c`** prints a coverage report; upstream 0.8.0 prints an empty
  one on Lua 5.1 (its line hook is a tail call). This is fixed on purpose.
- **`moonc --watch` and `--transform`** are accepted but not supported.
- **`moonc --emmylua-stubs` and `--emmylua-annotate`** are additions (and
  in the usage text); without them the output is upstream's.

gopher-lua is forked in [`lua/`](lua)
and patched towards PUC Lua 5.1's behaviour: a fix for upvalues closed by
errors caught with `pcall`, `debug.sethook`/`debug.gethook`, luac's line
numbers, Lua 5.1's table layout (`#`, `next`, sparse keys) and pattern
matcher, coroutine and compiler fixes, Lua 5.1's runtime error messages,
`string.format`, number formatting,
and fixes collected from other gopher-lua forks and pull requests. Every
change, with its source, is in
[`lua/CHANGES.md`](lua/CHANGES.md); the official
Lua 5.1 and LuaJIT test suites run against it in
[`internal/luasuites`](internal/luasuites). On LuaJIT's benchmark suite it
is about 2.6 times slower than PUC Lua 5.1 (geometric mean; MoonScript
workloads about 2.2 times).

## Development

See [CONTRIBUTING.md](CONTRIBUTING.md): running the checks, regenerating the
generated code and the reference outputs, and the corpus tools.

## License

BSD-2-Clause, see [LICENSE](LICENSE). The port is derived from MoonScript
and includes a modified gopher-lua, both under the MIT license; see
[NOTICE](NOTICE). luascope and luamerge are under the BSD-2-Clause licenses
of their projects, in [luascope/LICENSE](luascope/LICENSE) and
[luamerge/LICENSE](luamerge/LICENSE).
