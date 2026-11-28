package doc_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
)

// bindGen writes a module whose members are table fields and assignments
// with "---@type Tn" comments around them, at random places: above (after
// a blank line or not), after them on their line, after their ",", after
// their "=", in their value. Each comment names a class of its own, so
// the types emmylua gives the members tell which node each comment
// documents.
type bindGen struct {
	rng *rand.Rand
	n   int // the classes used
	sb  strings.Builder
}

func (g *bindGen) chance(p float64) bool { return g.rng.Float64() < p }

func (g *bindGen) comment(indent string) string {
	g.n++
	switch g.rng.Intn(6) {
	case 0:
		return fmt.Sprintf("--[[@type T%d]]", g.n)
	case 1:
		return fmt.Sprintf("--- @type T%d", g.n)
	default:
		return fmt.Sprintf("---@type T%d", g.n)
	}
}

// maybe returns a comment, at random, to write in a line: a short
// comment ends the line.
func (g *bindGen) maybe(p float64, indent string) string {
	if g.chance(p) {
		c := g.comment(indent)
		if !strings.HasPrefix(c, "--[[") {
			c += "\n" + indent + "   "
		}
		return " " + c
	}
	return ""
}

func (g *bindGen) above(indent string) {
	if !g.chance(0.4) {
		return
	}
	g.sb.WriteString(indent + g.comment(indent) + "\n")
	if g.chance(0.2) {
		g.sb.WriteString("\n")
	}
	if g.chance(0.1) {
		g.sb.WriteString(indent + "-- text\n")
	}
}

func (g *bindGen) value(indent string, depth int) string {
	switch g.rng.Intn(7) {
	case 0:
		return "1"
	case 1:
		return `"s"`
	case 2:
		return "f(" + g.maybe(0.2, indent) + "1)"
	case 3:
		if depth > 1 {
			return "{}"
		}
		var sb strings.Builder
		sb.WriteString("{" + g.maybe(0.3, indent) + "\n")
		for i, n := 0, g.rng.Intn(3); i < n; i++ {
			fmt.Fprintf(&sb, "%s    i%d = %s,%s\n", indent, i, g.value(indent+"    ", depth+1), g.maybe(0.2, indent))
		}
		sb.WriteString(indent + "}")
		return sb.String()
	case 4:
		return "function(a)" + g.maybe(0.2, indent) + " return a end"
	case 5:
		return "nil"
	}
	return "true"
}

func (g *bindGen) file(members int) []byte {
	g.sb.Reset()
	g.n = 0
	g.sb.WriteString("local function f(x) return x end\n\nlocal M = {\n")
	for i := 0; i < members/2; i++ {
		g.above("    ")
		eq := " =" + g.maybe(0.1, "    ")
		sep := []string{",", ";", ","}[g.rng.Intn(3)]
		fmt.Fprintf(&g.sb, "    k%d%s %s%s%s%s\n", i, eq, g.value("    ", 0), g.maybe(0.15, "    "), sep, g.maybe(0.3, "    "))
	}
	g.sb.WriteString("}\n\n")
	for i := members / 2; i < members; i++ {
		g.above("")
		fmt.Fprintf(&g.sb, "M.k%d = %s%s\n", i, g.value("", 0), g.maybe(0.3, ""))
		if g.chance(0.3) {
			g.sb.WriteString("\n")
		}
	}
	g.sb.WriteString("\nreturn M\n\n")
	for i := 1; i <= g.n; i++ {
		fmt.Fprintf(&g.sb, "---@class T%d\n", i)
	}
	return []byte(g.sb.String())
}

// boundTypes returns, for each member k<i> of the module, the class of
// the @type comment bound to the node that defines it ("" if none, "?" if
// several).
func boundTypes(chunk *ast.Chunk, info *doc.Info, src []byte) map[string]string {
	out := map[string]string{}
	set := func(name string, n ast.Element) {
		var types []string
		for _, b := range info.Of(n) {
			for _, t := range b.Tags {
				if tt, ok := t.(*doc.TypeTag); ok && len(tt.Types) == 1 {
					types = append(types, doc.FormatType(tt.Types[0]))
				}
			}
		}
		switch len(types) {
		case 0:
			out[name] = ""
		case 1:
			out[name] = types[0]
		default:
			out[name] = "?"
		}
	}
	for _, s := range chunk.Stmts {
		switch s := s.(type) {
		case *ast.LocalAssignStmt:
			if len(s.Names) == 1 && s.Names[0] == "M" && len(s.Exprs) == 1 {
				if tbl, ok := s.Exprs[0].(*ast.TableExpr); ok {
					for _, f := range tbl.Fields {
						if k, ok := f.Key.(*ast.StringExpr); ok {
							set(k.Value, f)
						}
					}
				}
			}
		case *ast.AssignStmt:
			if a, ok := s.Lhs[0].(*ast.AttrGetExpr); ok {
				if k, ok := a.Key.(*ast.StringExpr); ok {
					set(k.Value, s)
				}
			}
		}
	}
	return out
}

func TestOracleBinding(t *testing.T) {
	image := oracleImage(t)
	n := 200
	if s := os.Getenv("LUADOC_GEN_FILES"); s != "" {
		var err error
		if n, err = strconv.Atoi(s); err != nil {
			t.Fatal(err)
		}
	}
	seed := int64(1)
	if s := os.Getenv("LUADOC_GEN_SEED"); s != "" {
		var err error
		if seed, err = strconv.ParseInt(s, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	g := &bindGen{rng: rand.New(rand.NewSource(seed))}
	files := map[string][]byte{}
	want := map[string]map[string]string{}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("m%04d", i)
		src := g.file(4 + g.rng.Intn(12))
		chunk, info, err := parseSource(src)
		if err != nil {
			t.Fatalf("%s: %v\n%s", name, err, src)
		}
		files[name+".lua"] = src
		want[name] = boundTypes(chunk, info, src)
	}
	dir := t.TempDir()
	writeTree(t, dir, files)
	dump := runDoc(t, image, dir)
	checked, bound := 0, 0
	for _, m := range dump.Modules {
		w := want[m.Name]
		if w == nil {
			continue
		}
		for _, x := range m.Members {
			ours, ok := w[x.Name]
			if !ok || ours == "?" {
				continue
			}
			checked++
			theirs := ""
			if strings.HasPrefix(x.Typ, "T") {
				theirs = x.Typ
			}
			if ours != "" {
				bound++
			}
			if ours != theirs {
				t.Errorf("%s.lua: %s: bound here to %q, typed %q by emmylua", m.Name, x.Name, ours, x.Typ)
			}
		}
	}
	t.Logf("%d members checked, %d of them with a bound @type", checked, bound)
	if checked == 0 {
		t.Fatal("no members")
	}
	if t.Failed() {
		if dir := os.Getenv("LUADOC_KEEP"); dir != "" {
			for name, src := range files {
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, name), src, 0o644)
			}
		}
	}
}
