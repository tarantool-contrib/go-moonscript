package emmylua_test

import (
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/internal/emmyoracle"
	"github.com/tarantool-contrib/go-moonscript/moonscript/compiler"
	"github.com/tarantool-contrib/go-moonscript/moonscript/emmylua"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

// The generator of small MoonScript modules for the oracle: statements
// over a few names, combining what the reviews of the stubs found
// (bindings × do, with, if, for, local × aliases, destructuring, the
// order of writes; classes × self × new, methods, closures × nil), driven
// by a stream of choices (a seed's or a fuzzer's bytes).

// choices is the stream of choices: a seed's random numbers, or bytes
// (0 once they are used up).
type choices struct {
	r    *rand.Rand
	data []byte
	i    int
}

func (c *choices) n(k int) int {
	if c.r != nil {
		return c.r.Intn(k)
	}
	if c.i >= len(c.data) {
		return 0
	}
	b := c.data[c.i]
	c.i++
	return int(b) % k
}

func (c *choices) pick(ss ...string) string { return ss[c.n(len(ss))] }

// gnode is a statement: its line and the block under it.
type gnode struct {
	line string
	kids []*gnode
}

func render(b *strings.Builder, ns []*gnode, indent string) {
	for _, n := range ns {
		b.WriteString(indent + n.line + "\n")
		render(b, n.kids, indent+"  ")
	}
}

type gen struct {
	c       *choices
	classes []genClass
}

type genClass struct {
	name   string
	params int
}

var genNames = []string{"f", "g", "a", "b"}

func (g *gen) name() string { return genNames[g.c.n(len(genNames))] }

func (g *gen) key() string { return g.c.pick("k", "m", "n") }

// fn is a function value.
func (g *gen) fn() string {
	var ps []string
	for i := range g.c.n(3) {
		p := "x" + strconv.Itoa(i)
		if g.c.n(4) == 0 {
			p += " = 1"
		}
		ps = append(ps, p)
	}
	vararg := g.c.n(4) == 0
	if vararg {
		ps = append(ps, "...")
	}
	arrow := g.c.pick("->", "=>")
	var body string
	switch g.c.n(9) {
	case 0:
		body = ""
	case 1:
		body = " 1"
	case 2:
		body = " 1, 2"
	case 3:
		body = " pair!"
	case 4:
		body = " (pair!)"
	case 5:
		body = " 1, pair!"
	case 6:
		if vararg {
			body = " ..."
		} else {
			body = " nil"
		}
	case 7:
		body = " if x then 1 else pair!"
	case 8:
		body = " return 1, 2, 3"
	}
	head := ""
	if len(ps) > 0 {
		head = "(" + strings.Join(ps, ", ") + ") "
	}
	return head + arrow + body
}

// expr is a value: a function, a table of functions, a literal, a name.
func (g *gen) expr() string {
	switch g.c.n(7) {
	case 0, 1, 2:
		return g.fn()
	case 3:
		return "{" + g.key() + ": " + g.fn() + "}"
	case 4:
		return g.c.pick("1", `"s"`, "nil", "true")
	case 5:
		return g.name()
	default:
		return "M"
	}
}

// block is 1 to max statements at depth d.
func (g *gen) block(d, max int) []*gnode {
	var out []*gnode
	for range 1 + g.c.n(max) {
		out = append(out, g.stmt(d))
	}
	return out
}

func (g *gen) stmt(d int) *gnode {
	k := g.c.n(16)
	if d >= 3 && k >= 8 {
		k = g.c.n(8)
	}
	switch k {
	case 0, 1, 2:
		return &gnode{line: g.name() + " = " + g.expr()}
	case 3:
		a, b := g.name(), g.name()
		return &gnode{line: a + ", " + b + " = " + g.expr() + ", " + g.expr()}
	case 4:
		return &gnode{line: "M." + g.key() + " = " + g.expr()}
	case 5:
		return &gnode{line: `M["` + g.key() + `"] = ` + g.expr()}
	case 6:
		return &gnode{line: "local " + g.name()}
	case 7:
		n := g.name()
		return &gnode{line: "{:" + n + "} = {" + n + ": " + g.expr() + "}"}
	case 8, 9:
		return &gnode{line: "do", kids: g.block(d+1, 3)}
	case 10:
		subject := g.c.pick("M", "M."+g.key(), g.name()+" = {}")
		var kids []*gnode
		for range 1 + g.c.n(3) {
			if g.c.n(2) == 0 {
				kids = append(kids, &gnode{line: "." + g.key() + " = " + g.expr()})
			} else {
				kids = append(kids, g.stmt(d+1))
			}
		}
		return &gnode{line: "with " + subject, kids: kids}
	case 11, 12:
		n := &gnode{line: "if " + g.c.pick("true", "false"), kids: g.block(d+1, 3)}
		if g.c.n(2) == 0 {
			return &gnode{line: "", kids: []*gnode{n, {line: "else", kids: g.block(d+1, 2)}}}
		}
		return n
	case 13:
		return &gnode{line: "for i = 1, " + g.c.pick("0", "2"), kids: g.block(d+1, 2)}
	case 14:
		return &gnode{line: g.name() + " = 1 if " + g.c.pick("true", "false")}
	default:
		return g.class()
	}
}

// class is a class C or D: new, methods, class variables.
func (g *gen) class() *gnode {
	name := g.c.pick("C", "D")
	n := &gnode{line: "class " + name}
	params := g.c.n(3)
	if g.c.n(4) != 0 {
		var ps []string
		for i := range params {
			ps = append(ps, "p"+strconv.Itoa(i))
		}
		if g.c.n(3) == 0 && params > 0 {
			ps[0] = "@p0"
		}
		head := "new: =>"
		if len(ps) > 0 {
			head = "new: (" + strings.Join(ps, ", ") + ") =>"
		}
		ctor := &gnode{line: head}
		for range 1 + g.c.n(4) {
			field := "@" + g.c.pick("x", "y", "m")
			var p string
			if params > 0 {
				p = "p" + strconv.Itoa(g.c.n(params))
			} else {
				p = "1"
			}
			switch g.c.n(7) {
			case 0:
				ctor.kids = append(ctor.kids, &gnode{line: field + " = 1"})
			case 1:
				ctor.kids = append(ctor.kids, &gnode{line: field + " = " + p})
			case 2:
				ctor.kids = append(ctor.kids, &gnode{line: field + " = nil"})
			case 3:
				ctor.kids = append(ctor.kids, &gnode{line: field + " = 1 if " + p})
			case 4:
				ctor.kids = append(ctor.kids, &gnode{line: "cb = -> " + field + " = nil"})
			case 5:
				ctor.kids = append(ctor.kids, &gnode{line: "@clear = -> " + field + " = nil"})
			default:
				ctor.kids = append(ctor.kids, &gnode{line: field + " = " + g.c.pick("1 + 2", p+" + 1", "{}", "->")})
			}
		}
		n.kids = append(n.kids, ctor)
	} else {
		params = 0
	}
	for range g.c.n(3) {
		n.kids = append(n.kids, &gnode{line: g.c.pick("m", "x", "get") + ": " + g.fn()})
	}
	if g.c.n(3) == 0 {
		n.kids = append(n.kids, &gnode{line: "@" + g.c.pick("count", "x") + ": " + g.c.pick("0", "nil", "->")})
	}
	g.classes = append(g.classes, genClass{name, params})
	return n
}

// program returns a module: pair, M, the statements, then the value it
// returns.
func (g *gen) program() []*gnode {
	out := []*gnode{{line: "pair = -> 1, 2"}, {line: "M = {}"}}
	out = append(out, g.block(0, 8)...)
	switch g.c.n(4) {
	case 0:
		out = append(out, &gnode{line: g.name()})
	case 1:
		out = append(out, &gnode{line: "M"})
	default:
		out = append(out, &gnode{line: "{:f, :g, :a, :b, :M, :C, :D, :pair}"})
	}
	return out
}

func source(ns []*gnode) string {
	var b strings.Builder
	render(&b, ns, "")
	return b.String()
}

// flatten renders the if/else pairs (nodes of no line) at their level.
func flatten(ns []*gnode) []*gnode {
	var out []*gnode
	for _, n := range ns {
		if n.line == "" {
			out = append(out, flatten(n.kids)...)
			continue
		}
		out = append(out, &gnode{line: n.line, kids: flatten(n.kids)})
	}
	return out
}

// oracleTally counts the outcomes of the claims checked, by kind.
var oracleTally = map[string]int{}

// oracleCheck compiles src as module "gen" into dir and checks its
// generated stub; it returns the failures, and whether it loaded (false
// for a source that does not compile).
func oracleCheck(t *testing.T, luajit, dir, src string, classes []genClass) (fails []string, loaded bool) {
	t.Helper()
	f, err := parse.Parse(src, parse.Options{})
	if err != nil {
		return nil, false
	}
	// the stub first: the compiler transforms the tree
	stub := emmylua.StubFile(src, &parse.File{Tree: f.Tree}, emmylua.Options{Module: "gen"})
	code, _, cerr := compiler.Tree(f.Tree, compiler.Options{})
	if cerr != nil {
		return nil, false
	}
	if err := os.WriteFile(filepath.Join(dir, "gen.lua"), []byte(code+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	claims, err := emmyoracle.Claims([]byte(stub))
	if err != nil {
		t.Fatalf("the stub of\n%s: %v\n%s", src, err, stub)
	}
	// the factories: all arguments 1, all nil
	var fb strings.Builder
	fb.WriteString("return { gen = {\n")
	for _, c := range classes {
		fmt.Fprintf(&fb, "  %s = { { %s }, { n = %d } },\n", c.name, strings.TrimSuffix(strings.Repeat("1, ", c.params), ", "), c.params)
	}
	fb.WriteString("} }\n")
	factories := filepath.Join(dir, "factories.lua")
	if err := os.WriteFile(factories, []byte(fb.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := emmyoracle.Run(dir, "gen", claims, emmyoracle.Options{LuaJIT: luajit, Factories: factories, Work: dir})
	if err != nil {
		t.Fatalf("%v\n%s", err, src)
	}
	if !rep.Loaded {
		return nil, false
	}
	for _, r := range rep.Results {
		oracleTally[r.Claim.Kind+" "+string(r.Status)]++
		if r.Status == emmyoracle.Fail {
			fails = append(fails, fmt.Sprintf("%s: %s", r.Claim, r.Detail))
		}
	}
	return fails, true
}

// minimize removes statements of a failing program while it fails; the
// last one, the module's value, stays.
func minimize(t *testing.T, luajit, dir string, prog []*gnode, classes []genClass) []*gnode {
	last := prog[len(prog)-1]
	body := append([]*gnode(nil), prog[:len(prog)-1]...)
	cur := func() []*gnode { return append(append([]*gnode(nil), body...), last) }
	fails := func() bool {
		f, _ := oracleCheck(t, luajit, dir, source(cur()), classes)
		return len(f) > 0
	}
	var try func(list *[]*gnode) bool
	try = func(list *[]*gnode) bool {
		for i := 0; i < len(*list); i++ {
			saved := *list
			*list = append(append([]*gnode(nil), saved[:i]...), saved[i+1:]...)
			if fails() {
				return true
			}
			*list = saved
			if try(&saved[i].kids) {
				return true
			}
		}
		return false
	}
	for try(&body) {
	}
	return cur()
}

// oracleProgram generates a program from c, checks it and reports a
// failure with its minimized source.
func oracleProgram(t *testing.T, luajit, dir string, c *choices, label string) (loaded bool) {
	g := &gen{c: c}
	prog := flatten(g.program())
	src := source(prog)
	fails, loaded := oracleCheck(t, luajit, dir, src, g.classes)
	if len(fails) > 0 {
		small := source(minimize(t, luajit, dir, prog, g.classes))
		smallFails, _ := oracleCheck(t, luajit, dir, small, g.classes)
		t.Errorf("%s: the stub claims what the code does not do:\n%s\nminimized:\n%s%s",
			label, strings.Join(fails, "\n"), small, strings.Join(smallFails, "\n"))
	}
	return loaded
}

// TestOracleGenerated checks the stubs of generated modules
// (ORACLE_SEEDS of them, 200 by default, from seed ORACLE_SEED, 1 by
// default) with the oracle; a failure prints the minimized module.
func TestOracleGenerated(t *testing.T) {
	luajit := findLuaJIT(t)
	n, base := 200, int64(1)
	if s := os.Getenv("ORACLE_SEEDS"); s != "" {
		n, _ = strconv.Atoi(s)
	}
	if s := os.Getenv("ORACLE_SEED"); s != "" {
		base, _ = strconv.ParseInt(s, 10, 64)
	}
	dir := t.TempDir()
	loaded := 0
	for i := range n {
		seed := base + int64(i)
		if oracleProgram(t, luajit, dir, &choices{r: rand.New(rand.NewSource(seed))}, fmt.Sprintf("seed %d", seed)) {
			loaded++
		}
	}
	t.Logf("%d of %d generated modules loaded", loaded, n)
	var kinds []string
	for k := range oracleTally {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		t.Logf("  %s: %d", k, oracleTally[k])
	}
	if loaded < n/2 {
		t.Errorf("only %d of %d generated modules loaded", loaded, n)
	}
}

// FuzzOracle checks the stubs of modules generated from the fuzzer's
// bytes.
func FuzzOracle(f *testing.F) {
	for _, s := range []string{"", "\x01\x02\x03", "\x0f\x0f\x0f\x0f", "\x08\x0a\x0b\x0c\x0d"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		luajit := findLuaJIT(t)
		oracleProgram(t, luajit, t.TempDir(), &choices{data: data}, "input")
	})
}
