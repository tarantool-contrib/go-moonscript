package doc_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
	"github.com/tarantool-contrib/go-moonscript/lua/parse"
)

// FuzzDoc checks, for any source: no panic; the blocks in order, each
// within the source and over its comments, its tags and errors within it;
// an owner that is a node of the tree; ParseTokens and ParseBlock reading
// the blocks as Parse does; ParseType without a panic, its spans in the
// text.
func FuzzDoc(f *testing.F) {
	for _, pat := range []string{"testdata/golden/*.lua", "testdata/tarantool/*.lua"} {
		files, _ := filepath.Glob(pat)
		for _, file := range files {
			if src, err := os.ReadFile(file); err == nil {
				f.Add(string(src))
			}
		}
	}
	for _, s := range []string{"", "---@", "--[[@as T]]", "---@type fun(\n---", "x = 1 ---@type T\n", "---|", "--[==[@[a(.5"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		src := []byte(s)
		if typ, errs := doc.ParseType(s); typ != nil {
			checkTypeSpans(t, s, typ)
		} else if len(errs) == 0 {
			t.Fatalf("ParseType(%q): no type, no error", s)
		}
		toks, err := parse.Tokenize(src, "fuzz", parse.Options{Dialect: parse.LuaJIT})
		if err != nil {
			return
		}
		byTokens := doc.ParseTokens(src, toks)
		chunk, perr := parse.ParseChunk(src, "fuzz", parse.Options{Dialect: parse.LuaJIT, Tokens: true})
		var info *doc.Info
		nodes := map[ast.Element]bool{}
		if perr == nil {
			info = doc.Parse(chunk)
			ast.Inspect(chunk, func(n ast.Element) bool {
				nodes[n] = true
				return true
			})
			if len(info.Blocks) != len(byTokens.Blocks) {
				t.Fatalf("%d blocks, %d from the tokens", len(info.Blocks), len(byTokens.Blocks))
			}
		} else {
			info = byTokens
		}
		end := 0
		for i, b := range info.Blocks {
			if b.Span.Start < end || b.Span.End > len(src) || len(b.Comments) == 0 ||
				b.Span.Start != b.Comments[0].Start || b.Span.End != b.Comments[len(b.Comments)-1].End {
				t.Fatalf("block %d: span %v after %d, comments %v", i, b.Span, end, b.Comments)
			}
			end = b.Span.End
			for _, tag := range b.Tags {
				if s := tag.Span(); s.Start < b.Span.Start || s.End > b.Span.End || s.Start > s.End {
					t.Fatalf("block %v: tag %s spans %v", b.Span, tag.Base().Tag, s)
				}
			}
			for _, e := range b.Errors {
				if e.Span.Start < b.Span.Start || e.Span.End > b.Span.End || e.Span.Start > e.Span.End {
					t.Fatalf("block %v: error %v at %v", b.Span, e, e.Span)
				}
			}
			if b.Owner != nil && !nodes[b.Owner] {
				t.Fatalf("block %v: owner %T is no node of the tree", b.Span, b.Owner)
			}
			if b.AsExpr != nil && !nodes[b.AsExpr] {
				t.Fatalf("block %v: @as target %T is no node of the tree", b.Span, b.AsExpr)
			}
			if got, want := doc.Dump(doc.ParseBlock(src, b.Comments)), doc.Dump(b); got != want {
				t.Fatalf("block %v: ParseBlock gives\n%s\nParse gives\n%s", b.Span, got, want)
			}
			if perr == nil {
				if got, want := doc.Dump(byTokens.Blocks[i]), doc.Dump(b); got != want {
					t.Fatalf("block %v: ParseTokens gives\n%s\nParse gives\n%s", b.Span, got, want)
				}
			}
		}
	})
}
