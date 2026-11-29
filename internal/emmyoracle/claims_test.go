package emmyoracle

import (
	"strings"
	"testing"
)

func TestClaims(t *testing.T) {
	stub := `---@meta

---@class Foo
---@field name? any
---@field n any
---@field __class Foo.Class
local Foo = {}

---@param x any
---@return any
---@return any ...
function Foo:m(x) end

---@class Foo.Class
---@overload fun(): Foo
---@field count any
---@field __name string
---@field __base Foo
---@field __inherited? fun(self: Foo.Class, child: table)
local FooClass = {}

---@param self Foo
function FooClass.__init(self) end

---@class mod
local M = {}

---@param ... any
---@return any ...
function M.f(...) end

M.g = M.f

---@type any
M.v = nil

M["a b"] = {}

M.Foo = FooClass

---@param self any
function g(self) end

return M
`
	claims, err := Claims([]byte(stub))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range claims {
		got = append(got, c.String())
	}
	want := []string{
		"func G.g (1) -> (0)",
		"func ret.Foo.__base.m (2) -> (1, ...)",
		"func ret.Foo.__init (1)",
		"func ret.f (0, ...) -> (0, ...)",
		"instance ret.Foo Foo {n}",
		"present ret.Foo.count",
		"same ret.Foo.__base.__class ret.Foo",
		"same ret.g ret.f",
		"string ret.Foo.__name",
		"table ret",
		"table ret.Foo",
		"table ret.Foo.__base",
		`table ret["a b"]`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("claims:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
