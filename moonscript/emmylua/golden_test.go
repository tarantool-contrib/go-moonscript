package emmylua_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	moonscript "github.com/tarantool-contrib/go-moonscript/moonscript"
	"github.com/tarantool-contrib/go-moonscript/moonscript/emmylua"
)

var update = flag.Bool("update", false, "rewrite the golden files of moonscript/testdata/emmylua")

const data = "../testdata/emmylua"

// golden compares got with the file at path (or writes it with -update).
func golden(t *testing.T, path, got string) {
	t.Helper()
	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (go test -update writes it)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs (go test -update rewrites it):\n--- got:\n%s\n--- want:\n%s", path, got, want)
	}
}

// moonFiles returns the .moon files under dir, by path relative to it.
func moonFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".moon") {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatalf("no .moon files in %s", dir)
	}
	return out
}

// TestGoldenModules: the stubs and the annotated Lua of the modules of
// testdata/emmylua/modules, whose consumers scripts/check-emmylua.sh
// checks with emmylua_check.
func TestGoldenModules(t *testing.T) {
	for rel, src := range moonFiles(t, data+"/modules") {
		lua := strings.TrimSuffix(rel, ".moon") + ".lua"
		stub, err := emmylua.Stub(src, emmylua.Options{Module: emmylua.ModuleName(rel)})
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		golden(t, data+"/stubs/"+lua, stub)
		code, _, err := moonscript.ToLua(src, moonscript.Options{EmmyLuaAnnotate: true})
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		golden(t, data+"/annotated/"+lua, code+"\n")
	}
}

// TestGoldenSpec: the stubs of the compiler's spec inputs.
func TestGoldenSpec(t *testing.T) {
	for rel, src := range moonFiles(t, "../testdata/spec/inputs") {
		stub, err := emmylua.Stub(src, emmylua.Options{Module: emmylua.ModuleName(rel)})
		if err != nil {
			t.Fatalf("%s: %v", rel, err)
		}
		golden(t, data+"/spec/"+strings.TrimSuffix(rel, ".moon")+".lua", stub)
	}
}
