package moonscript

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	lua "github.com/tarantool-contrib/go-moonscript/lua"

	moonrt "github.com/tarantool-contrib/go-moonscript/moonscript/runtime"
)

// emmyLuaInputs are sources to compile with EmmyLuaAnnotate: the
// compiler's spec inputs, the error rewriting inputs and the emmylua
// package's modules.
func emmyLuaInputs(t *testing.T) map[string]string {
	t.Helper()
	inputs := map[string]string{}
	for _, dir := range []string{"testdata/spec/inputs", "testdata/spec/error_inputs", "testdata/emmylua/modules"} {
		err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".moon") {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			inputs[path] = string(b)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return inputs
}

var castRe = regexp.MustCompile(` --\[\[@as [^\]]*\]\]$`)

// TestEmmyLuaAnnotateLineMap: the code compiled with EmmyLuaAnnotate is
// the code compiled without it plus annotation lines (and blank lines
// after the ones that stand alone, and casts at the end of lines), and
// its line map is the plain one, shifted by the lines inserted before.
func TestEmmyLuaAnnotateLineMap(t *testing.T) {
	for name, src := range emmyLuaInputs(t) {
		plain, plainMap, err := ToLua(src, Options{})
		if err != nil {
			continue // the spec's inputs of compile errors
		}
		code, posmap, err := ToLua(src, Options{EmmyLuaAnnotate: true})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		plainLines := strings.Split(plain, "\n")
		for _, l := range plainLines {
			if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.TrimSpace(l), "--") {
				t.Fatalf("%s: the plain output has a line like an inserted one: %q", name, l)
			}
		}
		var kept []string
		shift := map[int]int{} // annotated line -> plain line
		for i, l := range strings.Split(code, "\n") {
			tl := strings.TrimSpace(l)
			if tl == "" || strings.HasPrefix(tl, "---") {
				if _, ok := posmap[i+1]; ok {
					t.Errorf("%s: the line map maps the inserted line %d: %q", name, i+1, l)
				}
				continue
			}
			kept = append(kept, castRe.ReplaceAllString(l, ""))
			shift[i+1] = len(kept)
		}
		if got := strings.Join(kept, "\n"); got != plain {
			t.Errorf("%s: without the annotations the code differs\n--- got:\n%s\n--- plain:\n%s", name, got, plain)
			continue
		}
		shifted := Posmap{}
		for l, p := range posmap {
			shifted[shift[l]] = p
		}
		if len(shifted) != len(plainMap) {
			t.Errorf("%s: %d line map entries, plain %d", name, len(shifted), len(plainMap))
		}
		for l, p := range plainMap {
			if shifted[l] != p {
				t.Errorf("%s: plain line %d maps to %d, annotated to %d", name, l, p, shifted[l])
			}
		}
	}
}

// annotated is a prefix of sources that gets annotations.
const annotated = `---@alias Num number
---@param x Num
f = (x) -> x
class A
  ---@param y string
  m: (y) => y
`

// TestEmmyLuaAnnotateErrorRewriting: a runtime error of the annotated code
// is rewritten to the same MoonScript line as without the annotations: the
// spec's error inputs after a prefix with annotations, and an error in an
// annotated method.
func TestEmmyLuaAnnotateErrorRewriting(t *testing.T) {
	prefix := strings.Count(annotated, "\n")
	cases := map[string]struct {
		src  string
		line int
	}{
		"method": {annotated + "---@param z table\nA.__base.n = (z) => z.a.b\nA!\\n {}\n", prefix + 2},
	}
	for name, line := range map[string]int{"first": 24, "second": 16, "third": 11} {
		src, err := os.ReadFile("testdata/spec/error_inputs/" + name + ".moon")
		if err != nil {
			t.Fatal(err)
		}
		cases[name] = struct {
			src  string
			line int
		}{annotated + string(src), prefix + line}
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			fname := filepath.Join(t.TempDir(), name+".moon")
			if err := os.WriteFile(fname, []byte(c.src), 0o644); err != nil {
				t.Fatal(err)
			}
			line, src := c.line, c.src
			code, posmap, err := ToLua(src, Options{EmmyLuaAnnotate: true})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(code, "---@") {
				t.Fatalf("no annotations in\n%s", code)
			}
			L := moonrt.NewState()
			defer L.Close()
			fn, err := L.Load(strings.NewReader(code), "@"+fname)
			if err != nil {
				t.Fatal(err)
			}
			L.Push(fn)
			perr := L.PCall(0, 0, nil)
			var ae *lua.ApiError
			if !errors.As(perr, &ae) {
				t.Fatalf("no Lua error: %v", perr)
			}
			m := regexp.MustCompile(`^.*?:(\d+):`).FindStringSubmatch(lua.LVAsString(ae.Object))
			if m == nil {
				t.Fatalf("no line in %v", ae.Object)
			}
			luaLine, _ := strconv.Atoi(m[1])
			got, ok, err := moonrt.ReverseLineNumber(L, fname, posmap, luaLine)
			if err != nil || !ok {
				t.Fatalf("reverse_line_number: %v %v", ok, err)
			}
			if got != line {
				t.Errorf("rewritten line = %d, want %d (Lua line %d)\n%s", got, line, luaLine, DebugPosmap(posmap, src, code))
			}
		})
	}
}

func TestEmmyLuaAnnotateCorrelate(t *testing.T) {
	if _, _, err := ToLua("x = 1", Options{EmmyLuaAnnotate: true, Correlate: true}); err == nil {
		t.Fatal("EmmyLuaAnnotate with Correlate: no error")
	}
}

func TestEmmyLuaStub(t *testing.T) {
	stub, err := EmmyLuaStub("---@param x integer\nf = (x) -> x\n{:f}", "m")
	if err != nil {
		t.Fatal(err)
	}
	want := "---@meta\n\n---@class m\nlocal M = {}\n\n---@param x integer\n---@return any\nfunction M.f(x) end\n\nreturn M\n"
	if stub != want {
		t.Errorf("stub:\n%s\nwant:\n%s", stub, want)
	}
	if _, err := EmmyLuaStub("x = = 1", ""); err == nil {
		t.Error("no parse error")
	}
}
