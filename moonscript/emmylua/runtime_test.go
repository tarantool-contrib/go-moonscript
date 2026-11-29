package emmylua

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	lua "github.com/tarantool-contrib/go-moonscript/lua"
	"github.com/tarantool-contrib/go-moonscript/moonscript/compiler"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

// TestRuntimeClaims checks what the stubs of the modules of
// testdata/emmylua/modules claim about their classes against the compiled
// Lua running: each member the stub declares for the instances or for the
// class object is there, and the members it declares for one of them only
// are not on the other. It runs on the fork's VM, and on lua5.1 and
// luajit when they are on PATH (LUATEST_INTERPRETERS=lua5.1,luajit makes
// them mandatory).
func TestRuntimeClaims(t *testing.T) {
	dir := t.TempDir()
	var script strings.Builder
	script.WriteString(claimsPrelude)
	modules := map[string]string{}
	err := filepath.WalkDir("../testdata/emmylua/modules", func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".moon") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel("../testdata/emmylua/modules", path)
		modules[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for rel := range modules {
		names = append(names, rel)
	}
	sort.Strings(names)
	type loaded struct {
		name string
		m    *module
	}
	var all []loaded
	for _, rel := range names {
		src := modules[rel]
		f, err := parse.Parse(src, parse.Options{Comments: true})
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		m := newModule(newSource(src, f.Comments), f.Tree, ModuleName(rel))
		// the stub names the class objects
		m.stub(Options{})
		tree, err := parse.String(src)
		if err != nil {
			t.Fatal(err)
		}
		code, _, cerr := compiler.Tree(tree, compiler.Options{})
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
		all = append(all, loaded{ModuleName(rel), m})
	}
	// the classes of all the modules, reached from their modules, and the
	// classes of other modules their parents are
	paths := map[*class]string{}
	byType := map[string]*class{}
	for _, l := range all {
		for c, p := range classPaths(l.m, fmt.Sprintf("require(%q)", l.name)) {
			paths[c] = p
		}
		for _, c := range l.m.classes {
			byType[c.typ] = c
		}
	}
	parent := func(c *class) *class {
		if c.parent != nil {
			return c.parent
		}
		return byType[c.extern]
	}
	for _, l := range all {
		writeClaims(&script, l.m, paths, parent)
	}
	script.WriteString(claimsEpilogue)
	path := filepath.Join(dir, "claims.lua")
	if err := os.WriteFile(path, []byte(script.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("vm", func(t *testing.T) {
		L := lua.NewState()
		defer L.Close()
		if err := L.DoString(fmt.Sprintf("package.path = %q .. package.path", dir+"/?.lua;")); err != nil {
			t.Fatal(err)
		}
		if err := L.DoFile(path); err != nil {
			t.Fatal(err)
		}
	})
	required := map[string]bool{}
	if v := os.Getenv("LUATEST_INTERPRETERS"); v != "" {
		for _, n := range strings.Split(v, ",") {
			required[strings.TrimSpace(n)] = true
		}
	}
	for _, interp := range []string{"lua5.1", "luajit"} {
		t.Run(interp, func(t *testing.T) {
			bin, err := exec.LookPath(interp)
			if err != nil {
				if required[interp] {
					t.Fatalf("%s is not on PATH (LUATEST_INTERPRETERS)", interp)
				}
				t.Skipf("%s is not on PATH", interp)
			}
			cmd := exec.Command(bin, "-e", fmt.Sprintf("package.path = %q .. package.path", dir+"/?.lua;"), path)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			t.Logf("%s", out)
		})
	}
}

const claimsPrelude = `local function global(_, name) return _G[name] end
local failures, checked = {}, 0
local function claim(what, ok)
  checked = checked + 1
  if not ok then failures[#failures + 1] = what end
end
`

const claimsEpilogue = `if #failures > 0 then
  error(#failures .. " of " .. checked .. " claims do not hold:\n" .. table.concat(failures, "\n"), 0)
end
print("claims: " .. checked .. " hold")
`

// luaIndex is prefix[key] in Lua.
func luaIndex(prefix, key string) string {
	return prefix + "[" + strconv.Quote(key) + "]"
}

// classPaths returns the Lua expressions reaching the class objects of a
// module from its value mod and the globals: the exported ones, then
// their parents.
func classPaths(m *module, mod string) map[*class]string {
	paths := map[*class]string{}
	var walk func(v *item, path string, depth int)
	walk = func(v *item, path string, depth int) {
		switch {
		case v == nil || depth > 4:
		case v.kind == itemClass:
			if _, ok := paths[v.cls]; !ok {
				paths[v.cls] = path
			}
		case v.kind == itemTable:
			for _, f := range v.fields {
				walk(f.item, luaIndex(path, f.key), depth+1)
			}
		}
	}
	walk(m.ret, mod, 0)
	for _, name := range m.globals {
		walk(m.gvals[name].val, fmt.Sprintf("global(%s, %q)", mod, name), 0)
	}
	for changed := true; changed; {
		changed = false
		for c, p := range paths {
			if c.parent != nil {
				if _, ok := paths[c.parent]; !ok {
					paths[c.parent] = p + ".__parent"
					changed = true
				}
			}
		}
	}
	return paths
}

// writeClaims writes the checks of the claims of the classes of a module.
func writeClaims(b *strings.Builder, m *module, paths map[*class]string, parent func(*class) *class) {
	for _, c := range m.classes {
		p, ok := paths[c]
		if !ok {
			continue
		}
		args := []string{}
		for k := c; k != nil; k = parent(k) {
			if k.ctor != nil {
				for range params(k.ctor.fn) {
					args = append(args, "1")
				}
				break
			}
		}
		fmt.Fprintf(b, "do\n  local C = %s\n  local inst = C(%s)\n", p, strings.Join(args, ", "))
		what := func(s string) string { return strconv.Quote(c.typ + s) }
		instance := map[string]bool{}
		object := map[string]bool{"__name": true, "__base": true, "__init": true}
		// the instance fields of the type and its parents, which hide the
		// methods of their names
		fields := map[string]bool{}
		for k := c; k != nil; k = parent(k) {
			for _, f := range k.fields {
				fields[f.key] = true
			}
		}
		// the instance type and its parents
		for k := c; k != nil; k = parent(k) {
			for _, mm := range k.methods {
				instance[mm.key] = true
				fmt.Fprintf(b, "    claim(%s, inst[%q] ~= nil)\n", what(" instance: "+mm.key), mm.key)
				if mm.fn != nil && !mm.shadowed && !fields[mm.key] {
					fmt.Fprintf(b, "    claim(%s, type(inst[%q]) == \"function\")\n", what(" instance: method "+mm.key), mm.key)
				}
			}
			for _, f := range k.fields {
				instance[f.key] = true
				if !f.optional {
					fmt.Fprintf(b, "    claim(%s, inst[%q] ~= nil)\n", what(" instance: field "+f.key), f.key)
				}
			}
			for _, s := range k.statics {
				object[s.key] = true
				fmt.Fprintf(b, "    claim(%s, C[%q] ~= nil)\n", what(".Class: "+s.key), s.key)
			}
		}
		fmt.Fprintf(b, "    claim(%s, inst.__class == C)\n", what(" instance: __class"))
		fmt.Fprintf(b, "    claim(%s, C.__name == %q)\n", what(".Class: __name"), c.name)
		fmt.Fprintf(b, "    claim(%s, getmetatable(inst) == C.__base)\n", what(".Class: __base"))
		fmt.Fprintf(b, "    claim(%s, type(C.__init) == \"function\")\n", what(".Class: __init"))
		if pc := parent(c); pc != nil {
			fmt.Fprintf(b, "    claim(%s, C.__parent == %s)\n", what(".Class: __parent"), paths[pc])
		}
		// what one of them has only
		for key := range object {
			if !instance[key] {
				fmt.Fprintf(b, "    claim(%s, inst[%q] == nil)\n", what(" instance: not "+key), key)
			}
		}
		fmt.Fprintf(b, "    claim(%s, inst.__parent == nil)\n", what(" instance: not __parent"))
		for key := range instance {
			if !object[key] {
				if isMethod(c, key, parent) {
					// reached on the class object too, through its
					// __index, but not declared there
					fmt.Fprintf(b, "    claim(%s, C[%q] ~= nil)\n", what(".Class: also reaches method "+key), key)
				} else {
					fmt.Fprintf(b, "    claim(%s, C[%q] == nil)\n", what(".Class: not "+key), key)
				}
			}
		}
		b.WriteString("end\n")
	}
}

func isMethod(c *class, key string, parent func(*class) *class) bool {
	for k := c; k != nil; k = parent(k) {
		for _, mm := range k.methods {
			if mm.key == key {
				return true
			}
		}
	}
	return false
}
