package emmylua_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/internal/emmyoracle"
	"github.com/tarantool-contrib/go-moonscript/moonscript/compiler"
	"github.com/tarantool-contrib/go-moonscript/moonscript/emmylua"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

// oracleModule is a module of testdata/emmylua/modules: its stub made
// without the written annotations (what the generator claims) and its
// compiled Lua under dir.
type oracleModule struct {
	name, stub string
}

// oracleSetup compiles the modules of testdata/emmylua/modules into a
// directory and makes their generated stubs; it skips without luajit
// (unless LUATEST_INTERPRETERS names it).
func oracleSetup(t *testing.T) (luajit, dir string, mods []oracleModule) {
	t.Helper()
	luajit = findLuaJIT(t)
	dir = t.TempDir()
	sources := moonFiles(t, data+"/modules")
	var rels []string
	for rel := range sources {
		rels = append(rels, rel)
	}
	sort.Strings(rels)
	for _, rel := range rels {
		src := sources[rel]
		f, err := parse.Parse(src, parse.Options{})
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		name := emmylua.ModuleName(rel)
		stub := emmylua.StubFile(src, &parse.File{Tree: f.Tree}, emmylua.Options{Module: name})
		code, _, cerr := compiler.Tree(f.Tree, compiler.Options{})
		if cerr != nil {
			t.Fatalf("%s: %v", rel, cerr)
		}
		out := filepath.Join(dir, strings.TrimSuffix(rel, ".moon")+".lua")
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(out, []byte(code+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		mods = append(mods, oracleModule{name, stub})
	}
	return luajit, dir, mods
}

// findLuaJIT returns luajit's path; it skips without it (unless
// LUATEST_INTERPRETERS names it).
func findLuaJIT(t *testing.T) string {
	t.Helper()
	luajit, err := exec.LookPath("luajit")
	if err != nil {
		if strings.Contains(os.Getenv("LUATEST_INTERPRETERS"), "luajit") {
			t.Fatal("luajit is not on PATH (LUATEST_INTERPRETERS)")
		}
		t.Skip("luajit is not on PATH")
	}
	return luajit
}

// oracleRun checks the claims of a stub of module m and returns the
// lines of its report.
func oracleRun(t *testing.T, luajit, dir, module, stub string) (lines []string, fails []string) {
	t.Helper()
	claims, err := emmyoracle.Claims([]byte(stub))
	if err != nil {
		t.Fatalf("%s: the stub: %v", module, err)
	}
	rep, err := emmyoracle.Run(dir, module, claims, emmyoracle.Options{
		LuaJIT: luajit, Factories: data + "/oracle/factories.lua", Work: t.TempDir(),
	})
	if errors.Is(err, emmyoracle.ErrCalibration) && !strings.Contains(os.Getenv("LUATEST_INTERPRETERS"), "luajit") {
		t.Skipf("%v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Loaded {
		t.Fatalf("%s does not load: %s", module, rep.LoadError)
	}
	for _, r := range rep.Results {
		line := fmt.Sprintf("%s: %s %s", module, r.Claim, r.Status)
		if r.Status == emmyoracle.Skip {
			line += " (" + r.Detail + ")"
		}
		lines = append(lines, line)
		if r.Status == emmyoracle.Fail {
			fails = append(fails, fmt.Sprintf("%s: %s: %s (stub line %d)", module, r.Claim, r.Detail, r.Claim.Line))
		}
	}
	return lines, fails
}

// TestOracle checks what the generated stubs of testdata/emmylua/modules
// claim against their compiled Lua running on LuaJIT
// (internal/emmyoracle): no claim fails, and the claims checked are those
// of testdata/emmylua/oracle/claims.txt, so that a stub that claims less
// (a function become any, a field gone) differs too.
func TestOracle(t *testing.T) {
	luajit, dir, mods := oracleSetup(t)
	var all []string
	for _, m := range mods {
		lines, fails := oracleRun(t, luajit, dir, m.name, m.stub)
		for _, f := range fails {
			t.Errorf("%s", f)
		}
		all = append(all, lines...)
	}
	golden(t, data+"/oracle/claims.txt", strings.Join(all, "\n")+"\n")
}

// TestOracleCatches: the oracle fails the stubs of the generator's known
// mistakes, made by hand from the generated ones.
func TestOracleCatches(t *testing.T) {
	luajit, dir, mods := oracleSetup(t)
	stubs := map[string]string{}
	for _, m := range mods {
		stubs[m.name] = m.stub
	}
	for _, tc := range []struct {
		name, module, old, new, fail string
	}{
		{"a fat arrow without self", "edges", "function M.method(self, x) end", "function M.method(x) end", "func ret.method"},
		{"the field of the outer with", "edges", "---@type any\nM.wb.f = nil", "---@return any\nfunction M.wb.f() end", "func ret.wb.f"},
		{"an optional field required", "edges", "---@field limit? any", "---@field limit any", "instance ret.Counter"},
		{"no variadic tail", "edges", "---@return any ...\nfunction M.forward()", "function M.forward()", "func ret.forward"},
		{"one fixed value more", "edges", "---@return any\n---@return any ...\nfunction M.two()", "---@return any\n---@return any\n---@return any ...\nfunction M.two()", "func ret.two"},
		{"a parameter less", "util", "function M.join(sep, ...) end", "function M.join(...) end", "func ret.join"},
		{"__init as new, though __inherited replaces it", "edges", "---@field __init function\n---@field __inherited? fun(self: Child.Class, child: table)\nlocal ChildClass = {}\n", "---@field __inherited? fun(self: Child.Class, child: table)\nlocal ChildClass = {}\n\n---@param self Child\n---@param name any\nfunction ChildClass.__init(self, name) end\n", "func ret.Child.__init"},
		{"another class's base", "edges", "M.Counter = CounterClass", "M.Counter = M.wa", "same ret.Counter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := stubs[tc.module]
			if !strings.Contains(stub, tc.old) {
				t.Fatalf("no %q in the stub of %s:\n%s", tc.old, tc.module, stub)
			}
			_, fails := oracleRun(t, luajit, dir, tc.module, strings.Replace(stub, tc.old, tc.new, 1))
			for _, f := range fails {
				if strings.Contains(f, ": "+tc.fail) {
					return
				}
			}
			t.Errorf("no failure of %q: %q", tc.fail, fails)
		})
	}
	// an empty stub claims nothing: the claims checked differ
	t.Run("an empty stub", func(t *testing.T) {
		lines, _ := oracleRun(t, luajit, dir, "edges", "---@meta\n")
		if len(lines) != 0 {
			t.Errorf("claims of an empty stub: %q", lines)
		}
		want, err := os.ReadFile(data + "/oracle/claims.txt")
		if err != nil {
			t.Skip(err)
		}
		if !strings.Contains(string(want), "edges: ") {
			t.Error("claims.txt has no claim of edges")
		}
	})
}
