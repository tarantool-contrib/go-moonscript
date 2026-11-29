package doc_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
	"github.com/tarantool-contrib/go-moonscript/lua/parse"
)

// raceEnabled is set by race_test.go in builds with the race detector.
var raceEnabled bool

// TestLargeInputs checks that large and deeply nested annotations take
// linear time and no unbounded recursion. The time limit holds only for
// uninstrumented builds: the race detector and coverage slow the parser
// down about a hundredfold on a CI runner, so there only the recursion
// limits are checked.
func TestLargeInputs(t *testing.T) {
	for name, src := range map[string]string{
		"nested":     "---@type " + strings.Repeat("(", 100000) + "\nlocal x",
		"nested fun": "---@type " + strings.Repeat("fun(a: ", 50000) + "\nlocal x",
		"union":      "---@type A" + strings.Repeat(" | A", 100000) + "\nlocal x",
		"objects":    "---@type " + strings.Repeat("{[ a", 50000) + "\nlocal x",
		"lines":      strings.Repeat("---@param x integer the x\n---    and more\n", 50000) + "local x",
		"long text":  "---" + strings.Repeat("text ", 200000) + "\nlocal x",
		"multi":      "---@alias A\n" + strings.Repeat("---| \"x\" # x\n", 50000) + "local x",
	} {
		start := time.Now()
		chunk, err := parse.ParseChunk([]byte(src), name, parse.Options{Tokens: true})
		if err != nil {
			t.Fatal(err)
		}
		doc.Parse(chunk)
		if raceEnabled || testing.CoverMode() != "" {
			continue
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Errorf("%s: %v", name, d)
		}
	}
}

// BenchmarkParseGolden parses the doc comments of the golden inputs.
func BenchmarkParseGolden(b *testing.B) {
	var chunks []*ast.Chunk
	for _, in := range goldenInputs(&testing.T{}) {
		src := readFile(&testing.T{}, in)
		chunk, err := parse.ParseChunk(src, in, parse.Options{Dialect: parse.LuaJIT, Tokens: true})
		if err != nil {
			b.Fatal(err)
		}
		chunks = append(chunks, chunk)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, c := range chunks {
			doc.Parse(c)
		}
	}
}
