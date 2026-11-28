package emmylua

import (
	"strings"
	"testing"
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
		{"---@param x { a: integer, b?: string } desc", "param", "x", "{ a: integer, b?: string }", false},
		{"---@field private count integer", "field", "count", "integer", false},
		{"---@field (partial) readonly x? number", "field", "x", "number", true},
		{`---@field ["end"] any`, "field", `["end"]`, "any", false},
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
		d := recognize(tc.text)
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
			"---@class A\n---@field x any\n---@field y any\n---@field z? any\n---@field [\"a key\"] any\n---@field __class A.Class",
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
