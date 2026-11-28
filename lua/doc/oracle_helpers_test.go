package doc_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
)

// A diag is a diagnostic as emmylua reports it: 1-based line and column,
// the column counting characters.
type diag struct {
	File      string
	Line, Col int
	Code      string
	Message   string
}

func (d diag) key() string {
	return fmt.Sprintf("%s:%d:%d %s %s", d.File, d.Line, d.Col, d.Code, d.Message)
}

func (d diag) String() string { return d.key() }

// position returns emmylua's line and column of an offset.
func position(chunk *ast.Chunk, src []byte, off int) (int, int) {
	p := chunk.Pos(off)
	start := chunk.Lines.Start(p.Line)
	return p.Line, utf8.RuneCount(src[start:off]) + 1
}

// docDiags returns the errors of the doc comments of a file as
// diagnostics.
func docDiags(file string, chunk *ast.Chunk, src []byte, info *doc.Info) []diag {
	var out []diag
	for _, e := range info.Errors {
		l, c := position(chunk, src, e.Span.Start)
		out = append(out, diag{file, l, c, e.Kind.String(), e.Message})
	}
	return out
}

// inComment reports whether an offset is in a comment of the chunk, or
// at its end before a line break or the end of the source.
func inComment(chunk *ast.Chunk, src []byte, off int) bool {
	for _, c := range chunk.Comments {
		if c.Span.Start <= off && off < c.Span.End {
			return true
		}
		if off == c.Span.End && (off == len(src) || src[off] == '\n' || src[off] == '\r') {
			return true
		}
	}
	return false
}

// corpusRoot returns the root of the Tarantool annotation corpus
// (LUADOC_CORPUS) and the files of testdata/corpus.txt, or skips.
func corpusRoot(t *testing.T) (string, []string) {
	t.Helper()
	root := os.Getenv("LUADOC_CORPUS")
	if root == "" {
		t.Skip("LUADOC_CORPUS is not set: the root of the Tarantool annotation corpus")
	}
	var files []string
	for _, l := range strings.Split(string(readFile(t, "testdata/corpus.txt")), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			files = append(files, l)
		}
	}
	return root, files
}

// oracleImage returns the image of the emmylua oracle (LUADOC_ORACLE set),
// or skips.
func oracleImage(t *testing.T) string {
	t.Helper()
	if os.Getenv("LUADOC_ORACLE") == "" {
		t.Skip("LUADOC_ORACLE is not set: run the emmylua oracle (docker image emmylua-oracle:0.25.1)")
	}
	if img := os.Getenv("LUADOC_ORACLE_IMAGE"); img != "" {
		return img
	}
	return "emmylua-oracle:0.25.1"
}

// writeTree writes files (relative path to content) under dir, with an
// .emmyrc.json for LuaJIT.
func writeTree(t *testing.T, dir string, files map[string][]byte) {
	t.Helper()
	for name, src := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := `{"runtime": {"version": "LuaJIT"}}`
	if err := os.WriteFile(filepath.Join(dir, ".emmyrc.json"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
}

func docker(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := tryDocker(args...)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// tryDocker runs docker; an exit status of 1 (emmylua_check's when it
// reports errors) is no error.
func tryDocker(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) || ee.ExitCode() != 1 {
			return nil, fmt.Errorf("docker %v: %w\n%.2000s", args, err, stderr.String())
		}
	}
	return out, nil
}

func dockerRun(image, dir string, mounts ...string) []string {
	args := []string{"run", "--rm", "--network", "none", "--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"-v", dir + ":/src:ro"}
	for _, m := range mounts {
		args = append(args, "-v", m)
	}
	return append(args, image)
}

// runCheck runs emmylua_check on dir and returns its diagnostics.
func runCheck(t *testing.T, image, dir string) ([]diag, error) {
	t.Helper()
	out := t.TempDir()
	if _, err := tryDocker(append(dockerRun(image, dir, out+":/out"),
		"emmylua_check", "/src", "-f", "json", "--output", "/out/result.json")...); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(out, "result.json"))
	if err != nil {
		t.Fatal(err)
	}
	var res []struct {
		File        string
		Diagnostics []struct {
			Range struct {
				Start struct{ Line, Character int }
			}
			Code    string
			Message string
		}
	}
	if err := json.Unmarshal(data, &res); err != nil {
		t.Fatal(err)
	}
	var diags []diag
	for _, f := range res {
		name := strings.TrimPrefix(f.File, "/src/")
		for _, d := range f.Diagnostics {
			diags = append(diags, diag{name, d.Range.Start.Line + 1, d.Range.Start.Character + 1, d.Code, d.Message})
		}
	}
	return diags, nil
}

// checkFiles runs emmylua_check on the files (name to source). When it
// fails (it overflows its stack on some inputs), it runs on halves of the
// files, down to one, and leaves out those it fails on: it returns their
// names.
func checkFiles(t *testing.T, image string, files map[string][]byte) (diags []diag, failed []string) {
	t.Helper()
	dir := t.TempDir()
	writeTree(t, dir, files)
	d, err := runCheck(t, image, dir)
	if err == nil {
		return d, nil
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 1 {
		t.Logf("emmylua fails on %s: %.300v", names[0], err)
		return nil, names
	}
	for _, half := range [][]string{names[:len(names)/2], names[len(names)/2:]} {
		part := map[string][]byte{}
		for _, name := range half {
			part[name] = files[name]
		}
		d, f := checkFiles(t, image, part)
		diags = append(diags, d...)
		failed = append(failed, f...)
	}
	return diags, failed
}

// docDump is the part of emmylua_doc_cli's JSON output the tests read.
type docDump struct {
	Types []struct {
		Type    string
		Name    string
		Loc     []docLoc
		Bases   []string
		Members []docMember
	}
	Modules []struct {
		Name    string
		File    string
		Members []docMember
	}
	Globals []docMember
}

type docLoc struct {
	File string
	Line int
}

type docMember struct {
	Type        string
	Name        string
	Description *string
	Typ         string
	Loc         docLoc
	Params      []struct {
		Name string
		Typ  string
		Desc *string
	}
	Returns []struct {
		Name *string
		Typ  string
		Desc *string
	}
}

// runDoc runs emmylua_doc_cli on dir.
func runDoc(t *testing.T, image, dir string) *docDump {
	t.Helper()
	out := docker(t, append(dockerRun(image, dir), "emmylua_doc_cli", "-f", "json", "-o", "stdout", "/src")...)
	var d docDump
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatalf("doc dump: %v\n%.500s", err, out)
	}
	return &d
}

// diffDiags compares two lists of diagnostics by key and returns what
// only one of them has.
func diffDiags(ours, theirs []diag) (onlyOurs, onlyTheirs []diag) {
	count := map[string]int{}
	for _, d := range theirs {
		count[d.key()]++
	}
	for _, d := range ours {
		if count[d.key()] > 0 {
			count[d.key()]--
		} else {
			onlyOurs = append(onlyOurs, d)
		}
	}
	count = map[string]int{}
	for _, d := range ours {
		count[d.key()]++
	}
	for _, d := range theirs {
		if count[d.key()] > 0 {
			count[d.key()]--
		} else {
			onlyTheirs = append(onlyTheirs, d)
		}
	}
	return onlyOurs, onlyTheirs
}

func sortDiags(ds []diag) {
	sort.Slice(ds, func(i, j int) bool {
		a, b := ds[i], ds[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Col != b.Col {
			return a.Col < b.Col
		}
		return a.Code < b.Code
	})
}

func decodeRune(b []byte) (rune, int) { return utf8.DecodeRune(b) }
