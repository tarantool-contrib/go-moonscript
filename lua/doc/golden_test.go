package doc_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
)

var update = flag.Bool("update", false, "rewrite the golden files of testdata")

// goldenInputs are the inputs of the golden tests: testdata/golden/*.lua
// and testdata/tarantool/*.lua.
func goldenInputs(t *testing.T) []string {
	t.Helper()
	var files []string
	for _, pat := range []string{"testdata/golden/*.lua", "testdata/tarantool/*.lua"} {
		m, err := filepath.Glob(pat)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, m...)
	}
	if len(files) == 0 {
		t.Fatal("no golden inputs")
	}
	return files
}

// describe prints what Parse finds in a source: each block with its
// position, its owner and its dump.
func describe(chunk *ast.Chunk, info *doc.Info, src []byte) string {
	var sb strings.Builder
	excerpt := func(s ast.Span) string {
		text := string(src[s.Start:s.End])
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			text = text[:i] + "..."
		}
		if len(text) > 40 {
			text = text[:40] + "..."
		}
		return fmt.Sprintf("%q", text)
	}
	for _, b := range info.Blocks {
		if len(b.Tags) == 0 && len(b.Errors) == 0 && b.Owner == nil {
			continue // a comment of text that documents nothing
		}
		start := chunk.Pos(b.Span.Start)
		fmt.Fprintf(&sb, "== %d:%d", start.Line, start.Column)
		if b.Owner != nil {
			how := "attached"
			if b.Inline {
				how = "inline"
			}
			fmt.Fprintf(&sb, " %s %s %s", how, strings.TrimPrefix(fmt.Sprintf("%T", b.Owner), "*ast."), excerpt(b.Owner.Span()))
		}
		if b.AsExpr != nil {
			fmt.Fprintf(&sb, " as %s %s", strings.TrimPrefix(fmt.Sprintf("%T", b.AsExpr), "*ast."), excerpt(b.AsExpr.Span()))
		}
		sb.WriteByte('\n')
		if d := b.Description(); d != nil {
			fmt.Fprintf(&sb, "description %q\n", d.Text)
		}
		dump := doc.Dump(b)
		for _, e := range b.Errors {
			p := chunk.Pos(e.Span.Start)
			old := fmt.Sprintf("error %v %d-%d", e.Kind, e.Span.Start, e.Span.End)
			dump = strings.Replace(dump, old, fmt.Sprintf("error %v %d:%d", e.Kind, p.Line, p.Column), 1)
		}
		sb.WriteString(dump)
	}
	return sb.String()
}

func TestGolden(t *testing.T) {
	for _, in := range goldenInputs(t) {
		t.Run(filepath.Base(in), func(t *testing.T) {
			src, err := os.ReadFile(in)
			if err != nil {
				t.Fatal(err)
			}
			chunk, info, err := parseSource(src)
			if err != nil {
				t.Fatal(err)
			}
			got := describe(chunk, info, src)
			golden := strings.TrimSuffix(in, ".lua") + ".golden"
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("%s differs from %s (go test -run TestGolden -update rewrites it):\n%s", in, golden, lineDiff(string(want), got))
			}
		})
	}
}

// lineDiff prints the first lines where two texts differ.
func lineDiff(want, got string) string {
	w, g := strings.Split(want, "\n"), strings.Split(got, "\n")
	var sb strings.Builder
	n := 0
	for i := 0; i < len(w) || i < len(g); i++ {
		var a, b string
		if i < len(w) {
			a = w[i]
		}
		if i < len(g) {
			b = g[i]
		}
		if a != b {
			fmt.Fprintf(&sb, "line %d:\n- %s\n+ %s\n", i+1, a, b)
			if n++; n == 10 {
				break
			}
		}
	}
	return sb.String()
}
