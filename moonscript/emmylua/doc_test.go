package emmylua

import (
	"strings"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

func TestRecognize(t *testing.T) {
	for _, tc := range []struct {
		text           string
		tag, name, typ string
		optional       bool
	}{
		{"---@param x integer", "param", "x", "integer", false},
		{"--- @param name? string the name", "param", "name", "string", true},
		{"---@param ... any", "param", "...", "any", false},
		{"---@param cb fun(a: integer, b?: string): boolean, string the callback", "param", "cb", "fun(a: integer, b?: string): boolean, string", false},
		{"---@param t table<string, integer>|nil desc", "param", "t", "table<string, integer>|nil", false},
		{"---@param m \"a\" | \"b\"", "param", "m", `"a" | "b"`, false},
		{"---@param x string[]? desc", "param", "x", "string[]?", false},
		{"---@param x ffi.cdata* the pointer", "param", "x", "ffi.cdata*", false},
		{"---@param x ffi.cdata*", "param", "x", "ffi.cdata*", false},
		{"---@param x ffi.cdata*|nil", "param", "x", "ffi.cdata*|nil", false},
		{"---@param ... string...", "param", "...", "string...", false},
		{"---@param x { a: integer, b?: string } desc", "param", "x", "{ a: integer, b?: string }", false},
		{"---@field private count integer", "field", "count", "integer", false},
		{"---@field (partial) private x? number", "field", "x", "number", true},
		{`---@field ["end"] any`, "field", "end", "any", false},
		{"---@field [1] any", "field", "1", "any", false},
		{"---@field [string] integer", "field", "[string]", "integer", false},
		{"---@interface Shape", "interface", "Shape", "", false},
		{"---@enum Color", "enum", "Color", "", false},
		{"--- @param self", "param", "self", "", false},
		{"---@class (exact) a.b.Foo: Bar desc", "class", "a.b.Foo", "", false},
		{"---@alias Sep string", "alias", "Sep", "", false},
		{"---@return string? err Error message", "return", "", "string?", false},
		{"---@return integer", "return", "", "integer", false},
		{"---@type fun(x: integer): string", "type", "", "fun(x: integer): string", false},
		{"---@nodiscard", "nodiscard", "", "", false},
		{"---| \"a\" # the a", "|", "", "", false},
		{"--- A description.", "", "", "", false},
		{"---", "", "", "", false},
	} {
		lines := []docLine{{text: tc.text}}
		readLines(tc.text, lines)
		d := lines[0]
		if d.tag != tc.tag || d.name != tc.name || d.typ != tc.typ || d.optional != tc.optional || d.text != tc.text {
			t.Errorf("%q: tag %q name %q type %q optional %v, want %q %q %q %v",
				tc.text, d.tag, d.name, d.typ, d.optional, tc.tag, tc.name, tc.typ, tc.optional)
		}
	}
	for text, want := range map[string]bool{"---@x": true, "--- x": true, "---": true, "----": false, "-- x": false, "--------": false} {
		if got := isDocComment(text); got != want {
			t.Errorf("isDocComment(%q) = %v", text, got)
		}
	}
}

func TestProblems(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"none", "---@param x integer\n---@return number desc\nf = (x) -> x\n{:f}", nil},
		// emmylua's error is at the next line's "---": the tag's line ends there
		{"a tag cut short", "---@param x\n---@return number\nf = (x) -> x\n{:f}", []string{"1:12: doc-syntax-error: expect type"}},
		{"cut short last", "---@return number\n---@param x\nf = (x) -> x\n{:f}", []string{"2:12: doc-syntax-error: expect type"}},
		{"readonly without a visibility", "class A\n  ---@field readonly y number\n  new: => @y = 1\nA", []string{"2:13: doc-syntax-error: expect field name or '[', but get TkDocReadonly"}},
		{"in a function", "f = ->\n  ---@type\n  x = 1\n  x\n{:f}", []string{"2:11: doc-syntax-error: expect type"}},
		{"not an annotation", "-- @param x\n---- @param y\nf = (x) -> x\n{:f}", nil},
	} {
		f, err := parse.Parse(tc.src, parse.Options{Comments: true})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, p := range Problems(tc.src, f) {
			got = append(got, p.String())
		}
		if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// stubOf returns the stub of src, without its ---@meta line.
func stubOf(t *testing.T, src string, module string) string {
	t.Helper()
	s, err := Stub(src, Options{Module: module})
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimPrefix(s, "---@meta\n")
}

func TestStubAnnotations(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string // in order in the stub
		not       []string
	}{
		{"written param replaces the generated one", `
---Adds.
---@param a integer
add = (a, b = 1) -> a + b
{:add}`, []string{"---Adds.\n---@param a integer\n---@param b? any\n---@return any\nfunction M.add(a, b) end"}, []string{"a any"}},
		{"written returns replace all the generated ones, in order", `
---@return integer
---@return string
f = -> 1, "a", true
{:f}`, []string{"---@return integer\n---@return string\nfunction M.f() end"}, []string{"@return any"}},
		{"a default makes the parameter optional, not typed", `{f: (x = 1, y = "s", z = {}) -> x}`,
			[]string{"---@param x? any\n---@param y? any\n---@param z? any\n---@return any\nfunction M.f(x, y, z) end"}, nil},
		{"no return value", `{f: (x) -> x = 1}`, []string{"---@param x any\nfunction M.f(x) end"}, []string{"@return"}},
		{"a block ends at a blank line", `
---@param x integer

f = (x) -> x
{:f}`, []string{"---@param x any"}, []string{"x integer"}},
		{"a block is the consecutive comment lines", `
-- not an annotation
---@param x integer
-- plain
f = (x) -> x
{:f}`, []string{"---@param x integer\n---@return any"}, []string{"not an annotation", "plain"}},
		{"a trailing comment is not a block", `
f = (x) -> x ---@param x integer
{:f}`, []string{"---@param x any"}, []string{"x integer"}},
		{"class: written @class names it, @overload and class variables go to the class object", `
---Things.
---@class my.Thing
---@field n integer
---@field count integer
---@overload fun(n: integer): my.Thing
class Thing
  @count: 0
  ---@param n integer
  new: (n) => @n = n
Thing`, []string{
			"---Things.\n---@class my.Thing\n---@field n integer\n---@field __class my.Thing.Class\nlocal Thing = {}",
			"---@class my.Thing.Class\n---@field count integer\n---@overload fun(n: integer): my.Thing\n---@field __name string",
			"---@param n integer\n---@param self my.Thing\nfunction ThingClass.__init(self, n) end",
			"return ThingClass",
		}, []string{"---@field n any", "---@field count any", "fun(n: any)"}},
		{"the generated @class goes after the descriptions, before the written tags", `
---A point.
---@field x number
class P
P`, []string{"---A point.\n---@class P\n---@field x number\n---@field __class P.Class"}, nil},
		{"the module table's class too", `
---The module.
---@field version string
{version: "1"}`, []string{"---The module.\n---@class mod\n---@field version string\nlocal M = {}"}, nil},
		{"a class extending another module's class of the same name", `
Model = require("db").Model
class Model extends Model
Model`, []string{"---@class Model_2: Model", "---@class Model_2.Class: Model.Class"}, nil},
		{"type names that are not names, or emmylua's", `
class Partial
class string
{:Partial, :string}`, []string{"---@class Partial_", "---@class string_"}, nil},
		{"parameters named by emmylua's doc keywords", `
class A
  new: (as, x) =>
{:A}`, []string{"---@overload fun(_as: any, x: any): A", "---@param x any\nfunction AClass.__init(self, as, x) end"}, []string{"@param as"}},
		{"functions in fields with keys that are not names", `{a: {["b c"]: {f: -> 1}}}`,
			[]string{"M.a[\"b c\"] = {}", "M.a[\"b c\"].f = function() end"}, nil},
		{"fields named like @field's words or the machinery", `
class A
  @__name: "B"
  new: =>
    @public = 1
    @__class = 2
A`, []string{"---@field [\"public\"] any", "---@field __class A.Class", "---@field __name any"},
			[]string{"__class? any", "---@field __name string", "---@field public any"}},
		{"@type on fields and class variables", `
class A
  ---@type integer
  @count: 0
  new: =>
    ---@type string
    @name = "a"
A`, []string{"---@field name string", "---@field count integer"}, []string{"name any", "count any"}},
		{"the constructor's overload repeats new's written types", `
class A
  ---@param a string
  ---@param b? integer
  new: (a, b, c = 1) =>
A`, []string{"---@overload fun(a: string, b?: integer, c?: any): A"}, nil},
		{"methods, fat and slim; fields of new and of the methods", `
class A
  new: (@x) => @y = 1
  m: => @z = 2
  s: (v) -> v
  "a key": 1
A`, []string{
			"---@class A\n---@field x? any\n---@field y any\n---@field z? any\n---@field [\"a key\"] any\n---@field __class A.Class",
			"function A:m() end", "---@param v any\n---@return any\nfunction A.s(v) end",
		}, nil},
		{"class variables and functions of the class object", `
class A
  @v: 1
  @f: (x) => x
  @g = (y) -> y
A`, []string{"---@field v any", "function AClass:f(x) end", "function AClass.g(y) end"}, nil},
		{"inheritance in the module and from another one", `
B = require "b"
class A extends B
class C extends A
  new: (x) =>
{:A, :C}`, []string{"---@class A: B", "---@class A.Class: B.Class\n---@overload fun(...: any): A", "---@field __parent B.Class",
			"---@class C: A", "---@class C.Class: A.Class", "---@field __parent A.Class", "M.A = AClass", "M.C = CClass"}, nil},
		{"the default constructor of a subclass is the parent's", `
class A
  new: (x, y) =>
class B extends A
B`, []string{"---@class B.Class: A.Class\n---@overload fun(x: any, y: any): B", "---@field __init fun(self: B, x: any, y: any)"}, nil},
		{"anonymous class returned: named after the module", `class extends require("lapis").Application`,
			[]string{"---@class app: Application", "---@class app.Class: Application.Class"}, nil},
		{"a type definition bound to nothing the stub declares", `
---@alias Color "red"|"green"
---@class Point
---@field x number
p = {x: 1}
nil`, []string{"---@alias Color \"red\"|\"green\"\n---@class Point\n---@field x number"}, []string{"return"}},
		{"M = {} filled field by field, and the require of a module", `
M = {}
M.x = 1
M.f = (a) -> a
M.lib = require "lib"
M`, []string{"---@class mod\nlocal M = {}", "---@type any\nM.x = nil", "function M.f(a) end", "M.lib = require(\"lib\")", "return M"}, nil},
		{"import from a module", `
import a, b from require "x"
{:a}`, []string{"M.a = require(\"x\").a"}, nil},
		{"with as the last statement", `
with M = {}
  .f = (x) -> x
`, []string{"function M.f(x) end", "return M"}, nil},
		{"globals", `
export g = (x) -> x
export class E
export N
N = 1`, []string{"---@class E.Class\n---@overload fun(): E", "\nE = {}", "function g(x) end", "---@type any\nN = nil"}, []string{"local E ="}},
		{"keys that are not names", `{["end"]: (x) -> x, "a b": 1}`, nil, nil},
		{"a returned function", `(x) -> x`, []string{"local function M(x) end\n\nreturn M"}, nil},
		{"a returned call", `f!`, []string{"---@type any\nlocal M\n\nreturn M"}, nil},
		{"a fat arrow outside a class takes self", `
f = (x) => x
{:f, g: => 1}`, []string{"---@param self any\n---@param x any\n---@return any\nfunction M.f(self, x) end",
			"---@param self any\n---@return any\nfunction M.g(self) end"}, nil},
		{"a returned fat arrow takes self", `(x) => x`, []string{"---@param self any\n---@param x any\n---@return any\nlocal function M(self, x) end"}, nil},
		{"an assignment reads its values before it writes", `
a = (x) -> x
b = (x, y) -> y
a, b = b, a
{:a, :b}`, []string{"function M.a(x, y) end", "function M.b(x) end"}, []string{"M.b = M.a"}},
		{"a do block assigns the outer locals", `
f = (x) -> x
do
  f = (x, y) -> y
  g = (z) -> z
f`, []string{"local function M(x, y) end"}, []string{"M(x) end"}},
		{"a do block's local x is its own", `
f = (x) -> x
do
  local f
  f = (x, y) -> y
f`, []string{"local function M(x) end"}, nil},
		{"local * declares only the names not declared", `
f = (x) -> x
do
  local *
  f = (x, y) -> y
f`, []string{"local function M(x, y) end"}, nil},
		{"a branch or a loop may assign", `
f = (x) -> x
M = {g: (x) -> x}
if cond
  f = (x, y) -> y
  M.g = 1
for i = 1, 2
  M.h = i
M.k = 2 if cond
{:f, :M}`, []string{"---@type any\nM.f = nil", "M.M = {}", "---@type any\nM.M.g = nil", "---@type any\nM.M.h = nil", "---@type any\nM.M.k = nil"}, []string{"M.f(", "M.M.g("}},
		{"a branch may assign an exported global", `
export F = (x) -> x
F = 42 if true
{}`, []string{"---@type any\nF = nil"}, []string{"function F("}},
		{"a local x hides the outer one from where it is", `
f = (x) -> x
do
  f = (x, y) -> y
  local f
  f = -> 7
f`, []string{"local function M(x, y) end"}, nil},
		{"local ^ declares no lower-case name", `
f = (x) -> x
do
  local ^
  f = (x, y) -> y
f`, []string{"local function M(x, y) end"}, nil},
		{"a with block assigns the outer locals", `
f = (x) -> x
with {}
  f = (x, y) -> y
f`, []string{"local function M(x, y) end"}, nil},
		{"a with block's fields, in order", `
with M = {}
  g = (x) -> x
  .f = g
  .h = 1
`, []string{"function M.f(x) end", "---@type any\nM.h = nil", "return M"}, nil},
		{"a name assigned twice by one assignment is any", `
x = (a) -> a
x, x = ((a, b) -> b), ((a, b, c) -> c)
M = {}
M.f, M.f = 1, 2
{:x, :M}`, []string{"---@type any\nM.x = nil", "---@type any\nM.M.f = nil"}, []string{"M.x(", "(a, b, c)"}},
		{"a branch's own local does not change the outer one", `
f = (x) -> x
if true
  local f
  f = -> 7
for f = 1, 2
  f = 3
for k, f in pairs {}
  f = 3
f`, []string{"local function M(x) end"}, nil},
		{"an if expression may assign", `
f = (x) -> x
y = if c
  f = 1
  2
f`, []string{"---@type any\nlocal M"}, nil},
		{"an update assigns a value of no known type", `
f = (x) -> x
M = {g: (x) -> x}
f ..= "s"
M.g += 1
{:f, :M}`, []string{"---@type any\nM.f = nil", "---@type any\nM.M.g = nil"}, []string{"M.f(", "M.M.g("}},
		{"with x = v declares x in its block", `
with q = {f: -> 1}
  .ok = true
q`, []string{"---@type any\nlocal M"}, []string{"M.f", "M.ok"}},
		{"with x = v assigns a declared x", `
q = 1
with q = {f: -> 1}
  .ok = true
q`, []string{"function M.f() end", "M.ok = nil"}, nil},
		{"a with block in a branch sets the fields of its subject", `
a = {f: -> 1}
b = {f: -> 2}
with a
  if true
    with b
      .f = 42
{:a, :b}`, []string{"function M.a.f() end", "---@type any\nM.b.f = nil"}, []string{"M.b.f("}},
		{"an alias in a branch sets the fields of its table", `
m = {f: -> 1}
if true
  a = m
  a.f = 42
m`, []string{"---@type any\nM.f = nil"}, []string{"M.f("}},
		{"a destructuring assignment assigns its names", `
f = (x) -> x
M = {g: (x) -> x}
{:f, a: {M.g}} = {f: 42}
if c
  {:M} = {}
{:f, :M}`, []string{"---@type any\nM.f = nil", "---@type any\nM.M = nil"}, []string{"M.f(", "M.M.g("}},
		{"export in a branch exports what it assigns after, in it", `
if true
  export *
  Foo = -> 42
if true
  Bar = 1
{}`, []string{"---@type any\nFoo = nil"}, []string{"Bar"}},
		{"an operation of unknown operands may be nil", `
class C
  new: (v) =>
    @x = v + v
    @y = 1 + 2
    @z = v == 1
    @w = -v
    @c = "a" .. "b"
C`, []string{"---@field x? any\n---@field y any\n---@field z any\n---@field w? any\n---@field c any"}, nil},
		{"a function of new may clear a field later", `
class C
  new: =>
    @clear = -> @x = nil
    @x = 1
    @keep = -> @y = 2
    @y = 1
C`, []string{"---@field clear any\n---@field x? any\n---@field keep any\n---@field y any"}, nil},
		{"a class value that may be nil is optional", `
class C
  @count: nil
  @n: 0
  @v: f!
  @w = nil
  key: nil
  val: 1
C`, []string{"---@class C\n---@field key? any\n---@field val any", "---@field count? any\n---@field n any\n---@field v? any\n---@field w? any"}, nil},
		{"an anonymous class has no __name", `
X = class
t = {a: class}
class`, []string{"---@class X.Class\n---@overload fun(): X\n---@field __name string"}, []string{"---@class Class.Class\n---@overload fun(): Class\n---@field __name"}},
		{"what follows a return in a branch may not run", `
return unless CLIENT
export class Panel
export f = (x) -> x
{}`, []string{"---@type any\nf = nil"}, []string{"function f("}},
		{"module() makes the globals another table's", `
module "moon", package.seeall
export *
p = (x) -> x
class A
{}`, []string{"---@type any\nlocal M"}, []string{"function p(", "\nA = {}"}},
		{"@@name last is a value; a returned if returns its branches' values", `
class C
  get: => @@x
f = (t) ->
  return unless t
    nil
  else
    1, t
{:C, :f}`, []string{"---@return any\nfunction C:get() end", "---@param t any\n---@return any\n---@return any\nfunction M.f(t) end"}, nil},
		{"a class's __index is its base", `
class A
  __index: (k) => 1
  m: => 2
A`, []string{"function A:m() end"}, []string{"__index"}},
		{"a parent's __inherited may replace __init", `
class P
  __inherited: (cls) =>
    old = cls.__init
    cls.__init = (...) => old @, ...
class A extends P
  new: (@x) =>
class B extends A
  new: (@y) =>
class Q
class C extends Q
  new: (@z) =>
{:A, :B, :C}`, []string{
			"---@overload fun(x: any): A",
			"---@field __init function\n---@field __inherited? fun(self: A.Class, child: table)\nlocal AClass = {}\n",
			"---@overload fun(y: any): B",
			"---@field __init function\n---@field __inherited? fun(self: B.Class, child: table)\nlocal BClass = {}\n",
			"function CClass.__init(self, z) end",
		}, []string{"AClass.__init(", "BClass.__init("}},
		{"a with ending in a return returns what it returns", `
f = (a) ->
  with math
    return .floor a
{:f}`, []string{"---@param a any\n---@return any ...\nfunction M.f(a) end"}, []string{"---@return any\n---@return any ..."}},
		{"a file ending in an if returns any", `
if true
  {f: (x) -> x}
else
  {f: (x) -> x}`, []string{"---@type any\nlocal M\n\nreturn M"}, nil},
		{"a file ending in a do returns any", `
do
  {f: (x) -> x}`, []string{"---@type any\nlocal M\n\nreturn M"}, nil},
		{"a file that returns in a branch returns any", `
if cond
  return {a: 1}
{b: 2}`, []string{"---@type any\nlocal M\n\nreturn M"}, []string{"M.b"}},
		{"a call or ... last returns more values", `
pair = -> return 1, 2
forward = -> pair!
two = -> 1, pair!
one = -> (pair!)
va = (...) -> ...
cond = (x) -> if x then pair! else 1
{:pair, :forward, :two, :one, :va, :cond}`, []string{
			"---@return any\n---@return any\nfunction M.pair() end",
			"---@return any ...\nfunction M.forward() end",
			"---@return any\n---@return any ...\nfunction M.two() end",
			"---@return any\nfunction M.one() end",
			"---@param ... any\n---@return any ...\nfunction M.va(...) end",
			"---@param x any\n---@return any\n---@return any ...\nfunction M.cond(x) end",
		}, nil},
		{"fields by a string index", `
M = {}
---@param x string
M["f"] = (x) -> x
M["a b"] = 1
M
`, []string{"---@param x string\n---@return any\nfunction M.f(x) end", `M["a b"] = nil`}, nil},
		{"a field of an instance hides a method", `
class C
  new: => @ping = 0
  ping: => 42
  pong: => @pong = 1
C`, []string{"---@class C\n---@field ping any\n---@field pong any\n---@field __class"}, []string{"function C:ping", "function C:pong"}},
		{"fields new may not assign are optional", `
class C
  new: (ok, @a, @a2 = 1, x) =>
    @b = 1
    @c = 2 if ok
    if ok
      @d = 3
    cb = -> @e = 4
    @f = nil
    @g = 5 if ok
    @g = 6
    @i = x
    ---@type integer
    @j = x
    @k = 1
    @k = nil
    @l, @l = 1, 2
    @m, @n = 1
    @o = 1
    return if ok
    @h = 7
  clear: => @o = nil
  keep: => @b = 2
C`, []string{"---@field a? any\n---@field a2 any\n---@field b any\n---@field c? any\n---@field d? any\n" +
			"---@field f? any\n---@field g any\n---@field i? any\n---@field j integer\n---@field k? any\n---@field l? any\n" +
			"---@field m any\n---@field n? any\n---@field o? any\n---@field h? any\n---@field e? any"}, nil},
		{"a field new clears is optional", `
class C
  new: (x) =>
    @x = x
    @z = 1
    @z = nil
C`, []string{"---@field x? any\n---@field z? any"}, nil},
		{"a pointer type is copied whole", `
class C
  ---@param x ffi.cdata*
  new: (x) => nil
C`, []string{"---@overload fun(x: ffi.cdata*): C"}, []string{"ffi.cdata)", "ffi.cdata:"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			module := "mod"
			if strings.Contains(tc.name, "after the module") {
				module = "app"
			}
			got := stubOf(t, strings.TrimPrefix(tc.src, "\n"), module)
			at := 0
			for _, w := range tc.want {
				i := strings.Index(got[at:], w)
				if i < 0 {
					t.Errorf("missing (in order) %q in\n%s", w, got)
					return
				}
				at += i + len(w)
			}
			for _, n := range tc.not {
				if strings.Contains(got, n) {
					t.Errorf("unexpected %q in\n%s", n, got)
				}
			}
		})
	}
}

func TestModuleName(t *testing.T) {
	for in, want := range map[string]string{
		"a/b.lua": "a.b", "./a/b.moon": "a.b", "a/init.lua": "a", "init.lua": "init", "a.b/c.lua": "",
		"../a.lua": "", "x": "x", "a//b.lua": "a.b",
	} {
		if got := ModuleName(in); got != want {
			t.Errorf("ModuleName(%q) = %q, want %q", in, got, want)
		}
	}
}
