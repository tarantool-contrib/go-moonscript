package doc_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// gen writes random doc comments: tags of every kind with types of the
// whole grammar, written over several lines at random, with errors at
// random (a token left out, one too many), followed by Lua code.
type gen struct {
	rng *rand.Rand
	err float64 // the chance of an error at a token
}

var genNames = []string{"string", "integer", "number", "boolean", "nil", "any", "table", "self", "A", "B",
	"T", "box.space", "box.tuple", "ffi.cdata*", "need-check-nil", "a_b", "x.y.z", "fun", "async", "new",
	"in", "as", "and", "or", "else", "readonly", "private", "infer", "const", "keyof", "extends", "true"}

var genPunct = []string{"(", ")", "[", "]", "{", "}", "<", ">", "|", "&", "?", ",", ":", ".", "...", "-",
	"+", "=", ";", "#", "@", "`", "'", "\"", "---", "]]", "\\x"}

func (g *gen) pick(xs []string) string { return xs[g.rng.Intn(len(xs))] }

func (g *gen) chance(p float64) bool { return g.rng.Float64() < p }

// tok appends a token, or at random none, or another one before it.
func (g *gen) tok(out *[]string, t string) {
	if g.chance(g.err) {
		switch g.rng.Intn(3) {
		case 0:
			return
		case 1:
			*out = append(*out, g.pick(genPunct))
		case 2:
			*out = append(*out, g.pick(genNames))
		}
	}
	*out = append(*out, t)
}

func (g *gen) typ(out *[]string, depth int) {
	if depth > 3 {
		g.tok(out, g.pick(genNames[:14]))
		return
	}
	switch g.rng.Intn(24) {
	case 0, 1, 2:
		g.tok(out, g.pick(genNames))
	case 3:
		g.tok(out, g.pick([]string{`"str"`, `'s'`, "42", "true", "false", `"a\x4"`, `"\u{110000}"`, `"unclosed`}))
	case 4:
		g.typ(out, depth+1)
		g.tok(out, "?")
	case 5:
		g.typ(out, depth+1)
		g.tok(out, "[")
		g.tok(out, "]")
	case 6:
		g.typ(out, depth+1)
		g.tok(out, "[")
		g.tok(out, g.pick([]string{`"k"`, "1", "K", "integer"}))
		g.tok(out, "]")
	case 7:
		g.tok(out, g.pick([]string{"table", "A", "box.space", "Map"}))
		g.tok(out, "<")
		g.list(out, depth, 1+g.rng.Intn(3))
		g.tok(out, ">")
	case 8, 9:
		g.typ(out, depth+1)
		g.tok(out, g.pick([]string{"|", "|", "&", "+", "-", "in"}))
		g.typ(out, depth+1)
	case 10:
		g.tok(out, g.pick([]string{"keyof", "-"}))
		g.typ(out, depth+1)
	case 11, 12:
		g.fun(out, depth)
	case 13:
		g.tok(out, "{")
		for i, n := 0, g.rng.Intn(4); i < n; i++ {
			if i > 0 {
				g.tok(out, ",")
			}
			switch g.rng.Intn(3) {
			case 0:
				g.tok(out, g.pick([]string{"a", "b", "self", "c"}))
			case 1:
				g.tok(out, "[")
				g.typ(out, depth+1)
				g.tok(out, "]")
			case 2:
				g.tok(out, g.pick([]string{"x", "y"}))
				g.tok(out, "?")
			}
			if g.chance(0.8) {
				g.tok(out, ":")
				g.typ(out, depth+1)
			}
		}
		if g.chance(0.2) {
			g.tok(out, ",")
		}
		g.tok(out, "}")
	case 14:
		g.tok(out, "[")
		g.list(out, depth, g.rng.Intn(3))
		g.tok(out, "]")
	case 15:
		g.tok(out, g.pick([]string{"`T`", "prefix.`T`", "`T`.suffix"}))
	case 16:
		g.typ(out, depth+1)
		g.tok(out, "...")
	case 17:
		g.tok(out, "...")
		g.tok(out, g.pick(genNames))
	case 18:
		g.typ(out, depth+1)
		g.tok(out, "extends")
		if g.chance(0.4) {
			g.tok(out, "infer")
			g.tok(out, "U")
		} else {
			g.typ(out, depth+1)
		}
		g.tok(out, "and")
		g.typ(out, depth+1)
		g.tok(out, "or")
		g.typ(out, depth+1)
	case 19:
		g.tok(out, "(")
		g.typ(out, depth+1)
		g.tok(out, ")")
	case 20:
		g.tok(out, "{")
		g.tok(out, g.pick([]string{"", "readonly", "+readonly", "-readonly", "+", "-"}))
		g.tok(out, "[")
		g.tok(out, "K")
		g.tok(out, "in")
		g.typ(out, depth+1)
		if g.chance(0.3) {
			g.tok(out, "as")
			g.typ(out, depth+1)
		}
		g.tok(out, "]")
		g.tok(out, g.pick([]string{"", "?", "+?", "-?"}))
		g.tok(out, ":")
		g.typ(out, depth+1)
		g.tok(out, g.pick([]string{"", ";"}))
		g.tok(out, "}")
	case 21:
		g.typ(out, depth+1)
		g.tok(out, "|")
		g.tok(out, "?")
	default:
		g.tok(out, g.pick(genNames[:14]))
	}
}

func (g *gen) list(out *[]string, depth, n int) {
	for i := 0; i < n; i++ {
		if i > 0 {
			g.tok(out, ",")
		}
		g.typ(out, depth+1)
	}
}

func (g *gen) generics(out *[]string, depth int, angles bool) {
	if angles {
		g.tok(out, "<")
	}
	for i, n := 0, 1+g.rng.Intn(2); i < n; i++ {
		if i > 0 {
			g.tok(out, ",")
		}
		if g.chance(0.2) {
			g.tok(out, "const")
		}
		g.tok(out, g.pick([]string{"T", "U", "K"}))
		if g.chance(0.2) {
			g.tok(out, "...")
		}
		if g.chance(0.3) {
			g.tok(out, g.pick([]string{":", "extends"}))
			g.typ(out, depth+1)
		}
		if g.chance(0.2) {
			g.tok(out, "=")
			g.typ(out, depth+1)
		}
	}
	if angles {
		g.tok(out, ">")
	}
}

func (g *gen) fun(out *[]string, depth int) {
	if g.chance(0.15) {
		g.tok(out, g.pick([]string{"async", "sync", "new"}))
	}
	g.tok(out, "fun")
	if g.chance(0.15) {
		g.generics(out, depth, true)
	}
	g.tok(out, "(")
	for i, n := 0, g.rng.Intn(4); i < n; i++ {
		if i > 0 {
			g.tok(out, ",")
		}
		g.tok(out, g.pick([]string{"a", "b", "self", "...", "opts"}))
		if g.chance(0.3) {
			g.tok(out, "?")
		}
		if g.chance(0.8) {
			g.tok(out, ":")
			g.typ(out, depth+1)
		}
	}
	g.tok(out, ")")
	if g.chance(0.6) {
		g.tok(out, ":")
		paren := g.chance(0.3)
		if paren {
			g.tok(out, "(")
		}
		for i, n := 0, 1+g.rng.Intn(3); i < n; i++ {
			if i > 0 {
				g.tok(out, ",")
			}
			switch g.rng.Intn(4) {
			case 0:
				g.tok(out, "...")
			case 1:
				g.tok(out, g.pick([]string{"ok", "err", "value"}))
				g.tok(out, ":")
				g.typ(out, depth+1)
			default:
				g.typ(out, depth+1)
			}
		}
		if paren {
			g.tok(out, ")")
		}
	}
}

// join writes the tokens of a tag: spaces between them, at random none,
// and at random a line break onto a new "---" line.
func (g *gen) join(sb *strings.Builder, toks []string, indent string) {
	for i, t := range toks {
		if i > 0 {
			switch {
			case g.chance(0.05):
				sb.WriteString("\n" + indent + g.pick([]string{"---", "--- ", "---   ", "---|", "--- |", "---&", "--", "---@"}))
			case g.chance(0.4):
			default:
				sb.WriteString(g.pick([]string{" ", " ", "  ", "\t"}))
			}
		}
		sb.WriteString(t)
	}
}

func (g *gen) desc() string {
	words := []string{"the", "value", "# a comment", "@see x", "| table |", "`code`", "- item", "(default)",
		"string", "fun(x)", "---", "--", "--[[", "]]", "?", "1.5"}
	var parts []string
	for i, n := 0, g.rng.Intn(4); i < n; i++ {
		parts = append(parts, g.pick(words))
	}
	return strings.Join(parts, " ")
}

func (g *gen) tag(sb *strings.Builder, indent string) {
	var toks []string
	t := func(s string) { g.tok(&toks, s) }
	name := func() { t(g.pick([]string{"x", "self", "opts", "box.cfg", "...", "a-b"})) }
	prefix := g.pick([]string{"---@", "---@", "---@", "--- @", "---  @", "---@ "})
	tag := g.pick([]string{"class", "interface", "enum", "alias", "field", "type", "param", "return",
		"return_overload", "return_cast", "generic", "overload", "cast", "as", "see", "source", "schema",
		"diagnostic", "version", "operator", "meta", "module", "mapping", "namespace", "using", "language",
		"deprecated", "nodiscard", "async", "private", "protected", "public", "package", "internal",
		"readonly", "vararg", "since", "[", "<", "param", "field", "type", "return", "alias"})
	switch tag {
	case "class", "interface", "enum", "alias":
		if g.chance(0.3) {
			t("(")
			t(g.pick([]string{"partial", "exact", "key", "constructor", "private"}))
			if g.chance(0.3) {
				t(",")
				t("partial")
			}
			t(")")
		}
		t(g.pick([]string{"A", "box.space", "Mode", "M"}))
		if tag != "enum" && g.chance(0.2) {
			g.generics(&toks, 0, true)
		}
		switch tag {
		case "alias":
			if !g.chance(0.3) {
				g.typ(&toks, 0)
			}
		default:
			if g.chance(0.4) {
				t(":")
				g.list(&toks, 0, 1+g.rng.Intn(2))
			}
		}
	case "field":
		if g.chance(0.1) {
			t("(partial)")
		}
		if g.chance(0.2) {
			t(g.pick([]string{"private", "public", "protected", "package", "readonly"}))
		}
		switch g.rng.Intn(4) {
		case 0:
			t("[")
			t(g.pick([]string{"1", `"k"`, "string", "integer|string"}))
			t("]")
		default:
			t(g.pick([]string{"x", "y", "box.cfg.x", "on_push"}))
		}
		if g.chance(0.3) {
			t("?")
		}
		g.typ(&toks, 0)
	case "type", "return_overload":
		g.list(&toks, 0, 1+g.rng.Intn(2))
	case "param":
		name()
		if g.chance(0.3) {
			t("?")
		}
		g.typ(&toks, 0)
	case "return":
		for i, n := 0, 1+g.rng.Intn(2); i < n; i++ {
			if i > 0 {
				t(",")
			}
			g.typ(&toks, 0)
			if g.chance(0.4) {
				t(g.pick([]string{"ok", "err", "The"}))
			}
		}
	case "return_cast":
		name()
		t(g.pick([]string{"", "+", "-"}))
		g.typ(&toks, 0)
		if g.chance(0.3) {
			t("else")
			g.typ(&toks, 0)
		}
	case "generic":
		g.generics(&toks, 0, false)
	case "overload":
		g.fun(&toks, 0)
	case "cast":
		if g.chance(0.8) {
			t(g.pick([]string{"x", "self.x", "a.b.c"}))
		}
		for i, n := 0, 1+g.rng.Intn(2); i < n; i++ {
			if i > 0 {
				t(",")
			}
			switch g.rng.Intn(3) {
			case 0:
				t(g.pick([]string{"+?", "-?"}))
			case 1:
				t(g.pick([]string{"+", "-"}))
				g.typ(&toks, 0)
			default:
				g.typ(&toks, 0)
			}
		}
	case "as":
		g.typ(&toks, 0)
	case "see", "source", "schema", "mapping", "namespace", "using", "language", "meta":
		t(g.pick([]string{"x", "a.b", `"a/b.lua"`, "a/b c#d", ""}))
	case "module":
		t(g.pick([]string{`"a.b"`, "a.b", `'x'`}))
	case "diagnostic":
		t(g.pick([]string{"disable", "disable-next-line", "disable-line", "enable", "x"}))
		if g.chance(0.7) {
			t(":")
			t(g.pick([]string{"undefined-global", "need-check-nil", "unused"}))
			if g.chance(0.3) {
				t(",")
				t("unused")
			}
		}
	case "version":
		for i, n := 0, 1+g.rng.Intn(2); i < n; i++ {
			if i > 0 {
				t(",")
			}
			t(g.pick([]string{"", ">", "<", ">=", "<="}))
			t(g.pick([]string{"", "Lua"}))
			t(g.pick([]string{"5.1", "JIT", "5.4.6", "x"}))
		}
	case "operator":
		t(g.pick([]string{"add", "call", "unm", "concat"}))
		if g.chance(0.6) {
			t("(")
			g.list(&toks, 0, 1)
			t(")")
		}
		if g.chance(0.7) {
			t(":")
			g.typ(&toks, 0)
		}
	case "[":
		toks = append(toks[:0], "")
		prefix = "---@["
		t(g.pick([]string{"deprecated", "lsp_optimization", "x.y"}))
		if g.chance(0.6) {
			t("(")
			t(g.pick([]string{`"skip"`, "1", "0x10", "1.5e3", "true", "nil", "...", "x"}))
			t(")")
		}
		if g.chance(0.3) {
			t(",")
			t("index_alias")
		}
		t("]")
	case "<":
		toks = append(toks[:0], "")
		prefix = "---@<"
		g.list(&toks, 0, 1+g.rng.Intn(2))
		t(">")
	}
	sb.WriteString(indent + prefix)
	if tag != "[" && tag != "<" {
		sb.WriteString(tag + " ")
	}
	g.join(sb, toks, indent)
	if g.chance(0.4) {
		sb.WriteString(" " + g.desc())
	}
	sb.WriteString("\n")
	if (tag == "alias" || tag == "param" || tag == "enum" || tag == "field") && g.chance(0.4) {
		for i, n := 0, 1+g.rng.Intn(3); i < n; i++ {
			var item []string
			if tag == "enum" {
				g.tok(&item, g.pick([]string{"A", `"s"`, "1"}))
			} else {
				g.typ(&item, 1)
			}
			sb.WriteString(indent + g.pick([]string{"---|", "---| ", "--- | ", "---|+ ", "---|> "}))
			g.join(sb, item, indent)
			if g.chance(0.5) {
				sb.WriteString(" # " + g.desc())
			}
			sb.WriteString("\n")
		}
	}
}

func (g *gen) block(sb *strings.Builder, indent string) {
	for i, n := 0, 1+g.rng.Intn(5); i < n; i++ {
		switch g.rng.Intn(8) {
		case 0:
			sb.WriteString(indent + g.pick([]string{"---", "--", "----", "--- ", "---   "}) + g.desc() + "\n")
		case 1:
			sb.WriteString(indent + "--[[ " + g.desc() + " ]]\n")
		default:
			g.tag(sb, indent)
		}
	}
}

func (g *gen) file() []byte {
	var sb strings.Builder
	for i, n := 0, 3+g.rng.Intn(8); i < n; i++ {
		g.block(&sb, "")
		if g.chance(0.2) {
			sb.WriteString("\n")
		}
		switch g.rng.Intn(6) {
		case 0:
			fmt.Fprintf(&sb, "local v%d = 1", i)
		case 1:
			fmt.Fprintf(&sb, "function f%d(a, b, ...)\n", i)
			g.block(&sb, "    ")
			sb.WriteString("    local x = a\n    return x\nend")
		case 2:
			fmt.Fprintf(&sb, "local t%d = {\n", i)
			g.block(&sb, "    ")
			sb.WriteString("    a = 1, ")
			if g.chance(0.5) {
				var t strings.Builder
				g.tag(&t, "")
				sb.WriteString(strings.TrimRight(t.String(), "\n"))
			}
			sb.WriteString("\n    b = 2,\n}")
		case 3:
			var toks []string
			g.typ(&toks, 1)
			fmt.Fprintf(&sb, "local c%d = f(x) --[[@as %s]]", i, strings.Join(toks, " "))
		default:
			fmt.Fprintf(&sb, "M.x%d = nil", i)
		}
		if g.chance(0.3) {
			sb.WriteString(" ")
			var t strings.Builder
			g.tag(&t, "")
			sb.WriteString(strings.TrimRight(t.String(), "\n"))
		}
		sb.WriteString("\n")
	}
	return []byte(sb.String())
}

func TestOracleGeneratedErrors(t *testing.T) {
	image := oracleImage(t)
	n := 300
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
	for _, rate := range []float64{0, 0.02, 0.1} {
		g := &gen{rng: rand.New(rand.NewSource(seed)), err: rate}
		files := map[string][]byte{}
		for i := 0; i < n; i++ {
			files[fmt.Sprintf("g%04d.lua", i)] = g.file()
		}
		ours, theirs := oracleErrors(t, image, files)
		reportDiff(t, fmt.Sprintf("generated, seed %d, error rate %v", seed, rate), ours, theirs)
		if t.Failed() {
			if dir := os.Getenv("LUADOC_KEEP"); dir != "" {
				for name, src := range files {
					_ = os.MkdirAll(dir, 0o755)
					_ = os.WriteFile(filepath.Join(dir, name), src, 0o644)
				}
			}
			return
		}
	}
}
