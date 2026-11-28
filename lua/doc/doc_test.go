package doc_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
	"github.com/tarantool-contrib/go-moonscript/lua/parse"
)

func TestParseType(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"string", "string"},
		{"box.space", "box.space"},
		{"ffi.cdata*", "ffi.cdata*"},
		{"a-b", "a-b"},
		{"a--b", "a"}, // "--" ends the name: an error after it
		{"string?", "string?"},
		{"string[]?", "string[]?"},
		{"A|B?", "(A | B)?"},
		{"A|B[]", "A | B[]"},
		{"A & B | C", "(A & B) | C"},
		{"A | B & C", "A | (B & C)"},
		{"A | B | C", "(A | B) | C"},
		{"A | ?", "A | ?"},
		{"-1", "-1"},
		{"'s' | \"t\" | 1 | true", `(('s' | "t") | 1) | true`},
		{"table<string, integer[]>", "table<string, integer[]>"},
		{"T[K]", "T[K]"},
		{"T[1][]", "T[1][]"},
		{"(A)<T>", "A<T>"}, // the parentheses are no node: A is a name
		{"fun(a: integer, b?: string, ...: any): boolean", "fun(a: integer, b?: string, ...: any): boolean"},
		{"fun(): A, B", "fun(): A, B"},
		{"fun(): (A, B)", "fun(): (A, B)"},
		{"fun(): ok: boolean, err?: string", "fun(): ok: boolean, err?"},
		{"fun(f: fun(): A, B)", "fun(f: fun(): A, B)"},
		{"fun(): fun(): A", "fun(): (fun(): A)"},
		{"async fun<T>(x: T): T", "async fun<T>(x: T): T"},
		{"{a: integer, [string]: boolean, b?: fun()}", "{a: integer, [string]: boolean, b?: fun()}"},
		{"[A, B]", "[A, B]"},
		{"`T`", "`T`"},
		{"T...", "T..."},
		{"...T", "...T"},
		{"keyof T", "keyof T"},
		{"T extends U and A or B", "T extends U and A or B"},
		{"T extends fun(): infer R and R or nil", "T extends (fun(): infer R) and R or nil"},
		{"{ [K in keyof T]?: T[K] }", "{[K in keyof T]?: T[K]}"},
		{"A |\n--- B", "A | B"}, // a type goes on over "---" lines
	} {
		typ, errs := doc.ParseType(c.in)
		got := doc.FormatType(typ)
		if c.in == "a--b" || c.in == "fun(): ok: boolean, err?: string" {
			if len(errs) == 0 {
				t.Errorf("ParseType(%q): no error", c.in)
			}
		} else if len(errs) > 0 {
			t.Errorf("ParseType(%q): %v", c.in, errs)
		}
		if got != c.want {
			t.Errorf("ParseType(%q) = %s, want %s", c.in, got, c.want)
		}
		if len(errs) > 0 {
			continue
		}
		// The printed type reads as the same tree.
		again, errs := doc.ParseType(got)
		if len(errs) > 0 || doc.FormatType(again) != got {
			t.Errorf("ParseType(FormatType(%q)) = %s, %v", c.in, doc.FormatType(again), errs)
		}
		checkTypeSpans(t, c.in, typ)
	}
}

// checkTypeSpans checks that the spans of a type and of its parts are in
// the source, a part's in its parent's.
func checkTypeSpans(t *testing.T, src string, typ doc.Type) {
	t.Helper()
	var check func(doc.Type, ast.Span)
	check = func(x doc.Type, outer ast.Span) {
		if x == nil || reflect.ValueOf(x).IsNil() {
			return
		}
		s := x.Span()
		if s.Start < 0 || s.End > len(src) || s.Start > s.End || s.Start < outer.Start || s.End > outer.End {
			t.Errorf("%q: %T has span %v outside %v", src, x, s, outer)
			return
		}
		for _, k := range typeKids(x) {
			check(k, s)
		}
	}
	check(typ, ast.Span{Start: 0, End: len(src)})
}

func typeKids(x doc.Type) []doc.Type {
	switch x := x.(type) {
	case *doc.NullableType:
		return []doc.Type{x.Elem}
	case *doc.ArrayType:
		return []doc.Type{x.Elem}
	case *doc.IndexType:
		return []doc.Type{x.Elem, x.Index}
	case *doc.GenericType:
		return append([]doc.Type{x.Base}, x.Args...)
	case *doc.BinaryType:
		return []doc.Type{x.Left, x.Right}
	case *doc.UnaryType:
		return []doc.Type{x.Elem}
	case *doc.ConditionalType:
		return []doc.Type{x.Cond, x.True, x.False}
	case *doc.VariadicType:
		return []doc.Type{x.Elem}
	case *doc.FuncType:
		var ks []doc.Type
		for _, p := range x.Params {
			ks = append(ks, p.Type)
		}
		for _, r := range x.Returns {
			ks = append(ks, r.Type)
		}
		return ks
	case *doc.ObjectType:
		var ks []doc.Type
		for _, f := range x.Fields {
			ks = append(ks, f.Key, f.Type)
		}
		return ks
	case *doc.TupleType:
		return x.Elems
	case *doc.MappedType:
		return []doc.Type{x.In, x.As, x.Value}
	}
	return nil
}

func TestParseTypeErrors(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", "doc-syntax-error: expect type"},
		{"A |", "doc-syntax-error: binary operator not followed by type"},
		{"fun(a", "syntax-error: expected TkRightParen, but get TkEof"},
		{"{a: integer", "syntax-error: expected TkRightBrace, but get TkEof"},
		{"A B", "doc-syntax-error: unexpected TkName after the type"},
		{"new fun()", "doc-syntax-error: unexpected TkName after the type"}, // "new" is a keyword after "extends" only
		{"?string", "doc-syntax-error: expect type"},
		{`"\x4"`, `syntax-error: Invalid hex escape sequence '\x4"'`},
	} {
		_, errs := doc.ParseType(c.in)
		if len(errs) == 0 || errs[0].Error() != c.want {
			t.Errorf("ParseType(%q): errors %v, want %s first", c.in, errs, c.want)
		}
	}
}

func mustParse(t *testing.T, src string) (*ast.Chunk, *doc.Info) {
	t.Helper()
	chunk, info, err := parseSource([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return chunk, info
}

func TestBlocksAndLookups(t *testing.T) {
	src := `---@class A
---@field x integer
local A = {}

local y = 1 ---@type integer

-- text only
function A.f() end
`
	chunk, info := mustParse(t, src)
	if len(info.Blocks) != 3 {
		t.Fatalf("%d blocks, want 3", len(info.Blocks))
	}
	local := chunk.Stmts[0]
	if bs := info.Of(local); len(bs) != 1 || bs[0] != info.Blocks[0] || bs[0].Inline {
		t.Errorf("Of(local A) = %v", bs)
	}
	if bs := info.Of(chunk.Stmts[1]); len(bs) != 1 || !bs[0].Inline {
		t.Errorf("Of(local y) = %v", bs)
	}
	if bs := info.Of(chunk.Stmts[2]); len(bs) != 1 || bs[0].Description().Text != "text only" {
		t.Errorf("Of(function A.f) = %v", bs)
	}
	if b := info.At(strings.Index(src, "@field")); b != info.Blocks[0] {
		t.Errorf("At(@field) = %v", b)
	}
	if b := info.At(strings.Index(src, "local A")); b != nil {
		t.Errorf("At(local A) = %v", b)
	}
	class := info.Blocks[0].Tags[0].(*doc.ClassTag)
	if class.Name.Name != "A" || src[class.Name.Span.Start:class.Name.Span.End] != "A" || src[class.TagSpan.Start:class.TagSpan.End] != "class" {
		t.Errorf("class tag %+v", class)
	}
	field := info.Blocks[0].Tags[1].(*doc.FieldTag)
	if s := field.Span(); src[s.Start:s.End] != "field x integer" {
		t.Errorf("field span %q", src[s.Start:s.End])
	}
}

func TestNoTokens(t *testing.T) {
	chunk, err := parse.ParseChunk([]byte("---@type x\nlocal a"), "x", parse.Options{Comments: true})
	if err != nil {
		t.Fatal(err)
	}
	if info := doc.Parse(chunk); len(info.Blocks) != 0 {
		t.Errorf("%d blocks without tokens", len(info.Blocks))
	}
	if info := doc.Parse(nil); len(info.Blocks) != 0 || info.Of(chunk) != nil || info.At(0) != nil {
		t.Error("blocks of nil")
	}
}

func TestDescription(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"---Adds.\n---@param a integer\nlocal x", "Adds."},
		{"--- Adds.\n--- More.\nlocal x", " Adds.\n More."},
		{"---@nodiscard\n---Adds.\nlocal x", "Adds."},
		{"---@nodiscard the result\nlocal x", "the result"},
		{"---@param a integer\n---Adds.\nlocal x", ""},
		{"--[[ long ]]\nlocal x", " long "},
	} {
		_, info := mustParse(t, c.src)
		got := ""
		if d := info.Blocks[0].Description(); d != nil {
			got = d.Text
		}
		if got != c.want {
			t.Errorf("%q: description %q, want %q", c.src, got, c.want)
		}
	}
}

func TestTagDescription(t *testing.T) {
	_, info := mustParse(t, "---@param a integer the a\n---  and more\n---@param b integer\n---  not b's\nlocal x")
	b := info.Blocks[0]
	if d := b.Tags[0].Base().Desc; d == nil || d.Text != "the a\n  and more" {
		t.Errorf("a: %+v", d)
	}
	if d := b.Tags[1].Base().Desc; d != nil {
		t.Errorf("b: %+v", d)
	}
	if len(b.Descs) != 1 || b.Descs[0].Text != "not b's" {
		t.Errorf("block descriptions %q", dumpDescs(b.Descs))
	}
}

// TestParseBlock reads comments the way a front end other than the Lua
// parser would hand them: MoonScript's "--" comments.
func TestParseBlock(t *testing.T) {
	src := []byte("x = 1\n-- Adds.\n---@param a integer\n  ---@return integer\nadd = (a) -> a\n")
	var spans []ast.Span
	for i, line := range strings.SplitAfter(string(src), "\n") {
		if j := strings.Index(line, "--"); j >= 0 {
			start := len(strings.Join(strings.SplitAfter(string(src), "\n")[:i], ""))
			spans = append(spans, ast.Span{Start: start + j, End: start + len(strings.TrimRight(line, "\n"))})
		}
	}
	b := doc.ParseBlock(src, spans)
	if got := doc.Dump(b); got != "desc \"Adds.\"\n@param a integer\n@return integer\n" {
		t.Errorf("ParseBlock:\n%s", got)
	}
	if b.Owner != nil || b.Span.Start != spans[0].Start || b.Span.End != spans[2].End {
		t.Errorf("block %+v", b)
	}
}

func TestErrorKinds(t *testing.T) {
	_, info := mustParse(t, "---@param x fun(a: integer: string\n---@type ?string\nlocal x")
	var got []string
	for _, e := range info.Errors {
		got = append(got, e.Error())
	}
	want := []string{"syntax-error: expected TkRightParen, but get TkColon", "doc-syntax-error: expect type"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("errors %q, want %q", got, want)
	}
	if tag := info.Blocks[0].Tags[0].Base(); tag.Err != info.Errors[0] {
		t.Errorf("the tag's error %v", tag.Err)
	}
}

// TestParseBlockAgrees checks that ParseBlock reads the comments of the
// blocks Parse finds as Parse does.
func TestParseBlockAgrees(t *testing.T) {
	for _, in := range goldenInputs(t) {
		src := readFile(t, in)
		_, info, err := parseSource(src)
		if err != nil {
			t.Fatal(err)
		}
		checkParseBlock(t, in, src, info)
	}
}

func checkParseBlock(t *testing.T, name string, src []byte, info *doc.Info) {
	t.Helper()
	for _, b := range info.Blocks {
		if got, want := doc.Dump(doc.ParseBlock(src, b.Comments)), doc.Dump(b); got != want {
			t.Errorf("%s: block at %d: ParseBlock gives\n%s\nParse gives\n%s", name, b.Span.Start, got, want)
		}
	}
}

func Example() {
	src := []byte(`---@class Point
---@field x number
---@field y number
local Point = {}

---Moves a point.
---@param dx number
---@return Point
function Point:move(dx) return self end
`)
	chunk, err := parse.ParseChunk(src, "point.lua", parse.Options{Dialect: parse.LuaJIT, Tokens: true})
	if err != nil {
		panic(err)
	}
	info := doc.Parse(chunk)
	for _, stmt := range chunk.Stmts {
		for _, b := range info.Of(stmt) {
			for _, tag := range b.Tags {
				switch tag := tag.(type) {
				case *doc.ClassTag:
					fmt.Println("class", tag.Name.Name)
				case *doc.FieldTag:
					fmt.Println("field", tag.Key.Text, doc.FormatType(tag.Type))
				case *doc.ParamTag:
					fmt.Println("param", tag.Name.Name, doc.FormatType(tag.Type))
				case *doc.ReturnTag:
					fmt.Println("return", doc.FormatType(tag.Returns[0].Type))
				}
			}
			if d := b.Description(); d != nil {
				fmt.Printf("description %q\n", d.Text)
			}
		}
	}
	// Output:
	// class Point
	// field x number
	// field y number
	// param dx number
	// return Point
	// description "Moves a point."
}

func dumpDescs(ds []*doc.Description) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Text)
	}
	return out
}
