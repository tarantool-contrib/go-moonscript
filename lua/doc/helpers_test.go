package doc_test

import (
	"os"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
	"github.com/tarantool-contrib/go-moonscript/lua/parse"
)

// parseSource parses a Lua source with comments and tokens, as LuaJIT,
// and its doc comments.
func parseSource(src []byte) (*ast.Chunk, *doc.Info, error) {
	chunk, err := parse.ParseChunk(src, "test", parse.Options{Dialect: parse.LuaJIT, Comments: true, Tokens: true})
	if err != nil {
		return nil, nil, err
	}
	return chunk, doc.Parse(chunk), nil
}

// parseAny parses a Lua source as parseSource does or, if the parser
// refuses it, reads its doc comments from its tokens (doc.ParseTokens):
// the chunk then has no statements, only its tokens, comments and lines.
func parseAny(src []byte) (*ast.Chunk, *doc.Info, error) {
	chunk, info, err := parseSource(src)
	if err == nil {
		return chunk, info, nil
	}
	toks, terr := parse.Tokenize(src, "test", parse.Options{Dialect: parse.LuaJIT})
	if terr != nil {
		return nil, nil, terr
	}
	chunk = &ast.Chunk{Tokens: toks, Lines: ast.NewLines(src)}
	for _, t := range toks {
		if t.Kind == ast.TokenComment {
			chunk.Comments = append(chunk.Comments, ast.Comment{Span: t.Span()})
		}
	}
	return chunk, doc.ParseTokens(src, toks), nil
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return src
}
