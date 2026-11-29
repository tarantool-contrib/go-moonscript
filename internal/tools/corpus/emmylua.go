package main

// EmmyLua mode (-emmylua): moonc's EmmyLua output over the corpus.
//
//	$C -emmylua [-emmylua-out DIR] [-j N]
//
// For each distinct file of the moonscript segment (-segment, -filter as
// for -lint) that parses: the stub is made, the code is compiled with the
// annotations, and that code must be the plain compiled code plus
// annotation lines (blank lines after the ones that stand alone, casts at
// the end of lines) with the plain line map, shifted (the check of
// TestEmmyLuaAnnotateLineMap); a source the plain compiler rejects must
// be rejected the same way. Nothing may panic.
//
// With -emmylua-out the stubs go to DIR/stubs/OWNER__NAME/<path>.lua, the
// stubs made without the written annotations to DIR/generated/..., the
// annotated code to DIR/annotated/... (without the written annotations to
// DIR/annotated-generated/...), the plain compiled code to DIR/code/...,
// one tree per repository, for -emmylua-oracle (emmyoracle.go), which
// checks them with emmylua_check, and -emmylua-runtime (emmyruntime.go),
// which checks the generated stubs against the code running.
// The report is reports/emmylua-report.txt.

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	moonscript "github.com/tarantool-contrib/go-moonscript/moonscript"
	"github.com/tarantool-contrib/go-moonscript/moonscript/compiler"
	"github.com/tarantool-contrib/go-moonscript/moonscript/emmylua"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

var (
	flagEmmyLua    = flag.Bool("emmylua", false, "emmylua mode: check the EmmyLua stubs and annotations (see emmylua.go)")
	flagEmmyLuaOut = flag.String("emmylua-out", "", "emmylua: write the stubs and the annotated code under this directory")
)

// EmmyLua outcomes.
const (
	EOK          = "ok"
	EParseError  = "parse-error"       // the file does not parse: no stub
	ECompileErr  = "compile-error"     // stub made, plain and annotated compile fail alike
	EMismatch    = "annotate-mismatch" // the annotated code is not the plain one plus annotations
	EErrMismatch = "error-mismatch"    // the plain and annotated compiles fail differently
	EPanic       = "panic"
)

type emmyResult struct {
	ID, Outcome, Detail string
	Classes, Lines      int
}

var castRe = regexp.MustCompile(` --\[\[@as [^\]]*\]\]$`)

func checkEmmyLua(f *Occurrence, src, out string) (r emmyResult) {
	r.ID = f.ID
	defer func() {
		if p := recover(); p != nil {
			r.Outcome, r.Detail = EPanic, fmt.Sprint(p)
		}
	}()
	file, err := parse.Parse(src, parse.Options{Comments: true})
	if err != nil {
		r.Outcome = EParseError
		return r
	}
	rel := strings.TrimSuffix(f.Path, ".moon")
	repo := strings.ReplaceAll(f.Repo, "/", "__")
	stub := emmylua.StubFile(src, file, emmylua.Options{Module: emmylua.ModuleName(f.Path)})
	r.Classes = strings.Count(stub, "\n---@class ")
	r.Lines = strings.Count(stub, "\n")

	plain, plainMap, perr := moonscript.ToLua(src, moonscript.Options{})
	code, posmap, aerr := moonscript.ToLua(src, moonscript.Options{EmmyLuaAnnotate: true})
	write := func(kind, text string) {
		if out == "" {
			return
		}
		path := filepath.Join(out, kind, repo, rel+".lua")
		err := os.MkdirAll(filepath.Dir(path), 0o755)
		if err == nil {
			err = os.WriteFile(path, []byte(text), 0o644)
		}
		if err != nil {
			panic(err)
		}
	}
	write("stubs", stub)
	// the stub without the written annotations: what is generated only
	write("generated", emmylua.StubFile(src, &parse.File{Tree: file.Tree}, emmylua.Options{Module: emmylua.ModuleName(f.Path)}))
	switch {
	case perr != nil || aerr != nil:
		// (an internal error's message goes on with a stack trace)
		if perr == nil || aerr == nil || firstLine(perr.Error()) != firstLine(aerr.Error()) {
			r.Outcome, r.Detail = EErrMismatch, fmt.Sprintf("plain: %v; annotated: %v", perr, aerr)
			return r
		}
		r.Outcome = ECompileErr
		return r
	}
	write("annotated", code+"\n")
	// the plain compiled code, for -emmylua-runtime
	write("code", plain+"\n")
	if out != "" {
		// the annotations without the written ones
		tree, err := parse.String(src)
		if err == nil {
			gen, _, cerr := compiler.Tree(tree, compiler.Options{
				Annotate: emmylua.Annotations(src, &parse.File{Tree: tree}, emmylua.Options{}),
			})
			if cerr == nil {
				write("annotated-generated", gen+"\n")
			}
		}
	}
	if d := annotatedDiff(plain, plainMap, code, posmap); d != "" {
		r.Outcome, r.Detail = EMismatch, d
		return r
	}
	r.Outcome = EOK
	return r
}

// annotatedDiff returns how the annotated code differs from the plain
// code plus annotations, "" when it does not.
func annotatedDiff(plain string, plainMap map[int]int, code string, posmap map[int]int) string {
	shift := map[int]int{}
	var kept []string
	n := 0
	pl := strings.Split(plain, "\n")
	for i, l := range strings.Split(code, "\n") {
		tl := strings.TrimSpace(l)
		if tl == "" || strings.HasPrefix(tl, "---") {
			// an inserted line, unless the plain code has it too (a
			// multi-line string)
			if n < len(pl) && pl[n] == l {
				kept = append(kept, l)
				n++
				shift[i+1] = n
				continue
			}
			if _, ok := posmap[i+1]; ok {
				return fmt.Sprintf("the line map maps the inserted line %d", i+1)
			}
			continue
		}
		kept = append(kept, castRe.ReplaceAllString(l, ""))
		n++
		shift[i+1] = n
	}
	if got := strings.Join(kept, "\n"); got != plain {
		g, p := strings.Split(got, "\n"), strings.Split(plain, "\n")
		for i := range max(len(g), len(p)) {
			var a, b string
			if i < len(g) {
				a = g[i]
			}
			if i < len(p) {
				b = p[i]
			}
			if a != b {
				return fmt.Sprintf("line %d: annotated %q plain %q", i+1, truncate(a, 120), truncate(b, 120))
			}
		}
	}
	shifted := map[int]int{}
	for l, p := range posmap {
		shifted[shift[l]] = p
	}
	if len(shifted) != len(plainMap) {
		return fmt.Sprintf("%d line map entries, plain %d", len(shifted), len(plainMap))
	}
	for l, p := range plainMap {
		if shifted[l] != p {
			return fmt.Sprintf("plain line %d maps to %d, annotated to %d", l, p, shifted[l])
		}
	}
	return ""
}

func runEmmyLua(dir string) error {
	files, err := lintFiles(dir)
	if err != nil {
		return err
	}
	out := *flagEmmyLuaOut
	if out != "" {
		for _, kind := range []string{"stubs", "generated", "annotated", "annotated-generated"} {
			if err := os.RemoveAll(filepath.Join(out, kind)); err != nil {
				return err
			}
		}
	}
	start := time.Now()
	jobs := make(chan *Occurrence)
	results := make(chan emmyResult)
	var wg sync.WaitGroup
	for range max(*flagJobs, 1) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for f := range jobs {
				src, err := os.ReadFile(filepath.Join(dir, "files", f.ID+".moon"))
				if err != nil {
					results <- emmyResult{ID: f.ID, Outcome: EPanic, Detail: err.Error()}
					continue
				}
				results <- checkEmmyLua(f, string(src), out)
			}
		}()
	}
	go func() {
		for _, f := range files {
			jobs <- f
		}
		close(jobs)
		wg.Wait()
		close(results)
	}()
	byID := map[string]*Occurrence{}
	for _, f := range files {
		byID[f.ID] = f
	}
	var res []emmyResult
	for r := range results {
		res = append(res, r)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].ID < res[j].ID })

	counts := map[string]int{}
	classes, lines, stubs := 0, 0, 0
	for _, r := range res {
		counts[r.Outcome]++
		if r.Outcome != EParseError && r.Outcome != EPanic {
			stubs++
			classes += r.Classes
			lines += r.Lines
		}
	}
	var sum strings.Builder
	fmt.Fprintf(&sum, "emmylua: %d files in %s: %d stubs (%d lines, %d classes)\n", len(res),
		time.Since(start).Round(time.Millisecond), stubs, lines, classes)
	for _, k := range []string{EOK, ECompileErr, EParseError, EMismatch, EErrMismatch, EPanic} {
		fmt.Fprintf(&sum, "  %-18s %d\n", k, counts[k])
	}
	fmt.Print(sum.String())

	var rep strings.Builder
	fmt.Fprintf(&rep, "corpus emmylua report %s (corpus %s, filter %q)\n\n%s\n", time.Now().Format(time.RFC3339), dir,
		*flagFilter, sum.String())
	bad := 0
	for _, r := range res {
		switch r.Outcome {
		case EMismatch, EErrMismatch, EPanic:
			bad++
			fmt.Fprintf(&rep, "%s %s %s\n    %s\n", r.Outcome, r.ID, byID[r.ID].Name(), r.Detail)
		}
	}
	reports := filepath.Join(dir, "reports")
	if err := os.MkdirAll(reports, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(reports, "emmylua-report.txt"), []byte(rep.String()), 0o644); err != nil {
		return err
	}
	if bad > 0 {
		return errors.New(fmt.Sprint(bad, " files fail, see reports/emmylua-report.txt"))
	}
	if out != "" && *flagEmmyOracle != "" {
		return runEmmyOracle(out, *flagEmmyOracle)
	}
	return nil
}
