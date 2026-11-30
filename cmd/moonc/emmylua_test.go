package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain runs main when the test binary is started as moonc (see
// runMoonc).
func TestMain(m *testing.M) {
	if args, ok := os.LookupEnv("MOONC_TEST_ARGS"); ok {
		os.Args = append([]string{"moonc"}, strings.Split(args, "\x1f")...)
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// runMoonc runs moonc with args in dir and returns its exit status, stdout
// and stderr.
func runMoonc(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "MOONC_TEST_ARGS="+strings.Join(args, "\x1f"))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	code := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, stdout.String(), stderr.String()
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestModuleName(t *testing.T) {
	for _, c := range []struct{ path, base, want string }{
		{"src/a/b.moon", "src", "a.b"},
		{"src/a/init.moon", "src/", "a"},
		{"./a/b.moon", ".", "a.b"},
		{"x.moon", "", "x"},
		{"lib/x.moon", "", "lib.x"},
		{"/abs/x.moon", "", "x"},
	} {
		if got := moduleName(c.path, c.base); got != c.want {
			t.Errorf("moduleName(%q, %q) = %q, want %q", c.path, c.base, got, c.want)
		}
	}
}

// TestEmmyLuaStubs: --emmylua-stubs DIR writes a stub per module where -t
// DIR would write its compiled file, and the compiled files as without
// it.
func TestEmmyLuaStubs(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"src/shapes/init.moon": "class Shape\n  ---@return number\n  area: => 0\nShape\n",
		"src/util.moon":        "{f: (x) -> x}\n",
	})
	code, _, stderr := runMoonc(t, dir, "--emmylua-stubs", "stubs", "-t", "build", "src")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	stub := readFile(t, filepath.Join(dir, "stubs/src/shapes/init.lua"))
	if !strings.HasPrefix(stub, "---@meta\n") || !strings.Contains(stub, "---@return number\nfunction Shape:area() end") {
		t.Errorf("stub:\n%s", stub)
	}
	// the module table's class is named after the module, relative to the
	// directory argument
	if util := readFile(t, filepath.Join(dir, "stubs/src/util.lua")); !strings.Contains(util, "---@class util\n") {
		t.Errorf("stub:\n%s", util)
	}
	for _, f := range []string{"build/src/shapes/init.lua", "build/src/util.lua"} {
		plain, _, err := func() (string, string, error) {
			src := readFile(t, filepath.Join(dir, strings.Replace(strings.TrimPrefix(f, "build/"), ".lua", ".moon", 1)))
			code, err := compileFileText(src, compileOpts{})
			return code, "", err
		}()
		if err != nil {
			t.Fatal(err)
		}
		if got := readFile(t, filepath.Join(dir, f)); got != plain+"\n" {
			t.Errorf("%s differs from the plain compiled code:\n%s", f, got)
		}
	}
}

// TestEmmyLuaAnnotate: --emmylua-annotate writes the annotations into the
// code, and -X maps the code's lines to the source, not the annotations.
func TestEmmyLuaAnnotate(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"a.moon": "---@param x integer\nf = (x) -> x\nclass A\n  m: (y) => y\nprint f 1\n",
	})
	code, stdout, stderr := runMoonc(t, dir, "--emmylua-annotate", "-p", "a.moon")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{"---@param x integer\n---@return any\nf = function(x)", "---@class A.Class\n", "  ---@class A\n", "    ---@param self A\n    ---@param y any\n"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("missing %q in\n%s", want, stdout)
		}
	}
	code, stdout, stderr = runMoonc(t, dir, "--emmylua-annotate", "-X", "a.moon")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) < 5 || lines[0] != "Pos\tLua\t>>\tMoon" {
		t.Fatalf("-X:\n%s", stdout)
	}
	for _, l := range lines[1:] {
		if strings.Contains(l, ":[ ---") || strings.Contains(l, ":[  ]") {
			t.Errorf("-X maps an annotation line: %s", l)
		}
	}
	if !strings.Contains(stdout, ":[ f = function(x) ] >> 2:[ f = (x) -> x ]") {
		t.Errorf("-X:\n%s", stdout)
	}
}

// TestEmmyLuaWarnings: with --emmylua-stubs or --emmylua-annotate, moonc
// warns of the malformed annotations, at the line of the tag, and writes
// them as written; without, it says nothing.
func TestEmmyLuaWarnings(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"src/a.moon": "---@param x\n---@return number\nf = (x) -> x\n{:f}\n",
	})
	want := "src/a.moon:1:12: warning: doc-syntax-error: expect type\n"
	code, stdout, stderr := runMoonc(t, dir, "--emmylua-stubs", "stubs", "-t", "build", "src")
	if code != 0 || !strings.Contains(stderr, want) {
		t.Errorf("exit %d, stdout %q, stderr %q, want %q", code, stdout, stderr, want)
	}
	if stub := readFile(t, filepath.Join(dir, "stubs/src/a.lua")); !strings.Contains(stub, "---@param x\n---@return number\nfunction M.f(x) end") {
		t.Errorf("stub:\n%s", stub)
	}
	code, _, stderr = runMoonc(t, dir, "--emmylua-annotate", "-p", "src/a.moon")
	if code != 0 || stderr != want {
		t.Errorf("--emmylua-annotate: exit %d, stderr %q", code, stderr)
	}
	code, _, stderr = runMoonc(t, dir, "-p", "src/a.moon")
	if code != 0 || stderr != "" {
		t.Errorf("plain: exit %d, stderr %q", code, stderr)
	}
}

func TestEmmyLuaUsageErrors(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.moon": "x = 1\n"})
	code, _, stderr := runMoonc(t, dir, "--emmylua-annotate", "--correlate", "a.moon")
	if code != 1 || !strings.Contains(stderr, "Error: option '--emmylua-annotate' can not be used together with option '--correlate'") {
		t.Errorf("exit %d: %s", code, stderr)
	}
	code, _, stderr = runMoonc(t, dir, "--emmylua-stubs", "s", "-")
	if code != 1 || stderr != "stdin can't be used with --emmylua-stubs\n" {
		t.Errorf("exit %d: %q", code, stderr)
	}
	code, _, stderr = runMoonc(t, dir, "--emmylua-stubs")
	if code != 1 || !strings.Contains(stderr, "Error: option '--emmylua-stubs' requires an argument") {
		t.Errorf("exit %d: %s", code, stderr)
	}
}

// TestEmmyLuaStubTargets: a stub that would be written where compiled code
// goes is an error before anything is written.
func TestEmmyLuaStubTargets(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"a.moon": "x = 1\n", "src/b.moon": "y = 2\n"})
	for _, args := range [][]string{
		{"-t", "out", "--emmylua-stubs", "out", "a.moon"},
		{"-t", "out", "--emmylua-stubs", "./out/", "a.moon"},
		{"--emmylua-stubs", ".", "a.moon"},
		{"-o", "s/a.lua", "--emmylua-stubs", "s", "a.moon"},
		{"-t", "out", "--emmylua-stubs", "out", "src"},
	} {
		code, _, stderr := runMoonc(t, dir, args...)
		if code != 1 || !strings.Contains(stderr, "the EmmyLua stub of ") {
			t.Errorf("%q: exit %d: %s", args, code, stderr)
		}
		for _, p := range []string{"out", "s", "a.lua"} {
			if _, err := os.Stat(filepath.Join(dir, p)); err == nil {
				t.Errorf("%q: %s written", args, p)
			}
		}
	}
	// a directory by another name
	if err := os.Mkdir(filepath.Join(dir, "tgt"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("tgt", filepath.Join(dir, "al")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"-t", "tgt", "--emmylua-stubs", "al", "a.moon"},
		{"-t", "al/x/..", "--emmylua-stubs", "tgt", "a.moon"},
	} {
		code, _, stderr := runMoonc(t, dir, args...)
		if code != 1 || !strings.Contains(stderr, "the EmmyLua stub of ") {
			t.Errorf("%q: exit %d: %s", args, code, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "tgt", "a.lua")); err == nil {
		t.Errorf("tgt/a.lua written")
	}
	// -p writes no code
	if code, _, stderr := runMoonc(t, dir, "-p", "--emmylua-stubs", ".", "a.moon"); code != 0 {
		t.Errorf("-p: exit %d: %s", code, stderr)
	}
}
