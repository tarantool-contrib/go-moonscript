package main

// -emmylua-runtime DIR: the generated stubs of the corpus (DIR/generated,
// written by -emmylua -emmylua-out DIR) checked against the plain compiled
// code (DIR/code) running on LuaJIT, with internal/emmyoracle. A search
// for counterexamples, not a check that blocks: a failure is a candidate
// to minimize into a regression test.
//
// It runs the corpus's code: run it only where that is harmless, in the
// container of scripts/check-emmylua-runtime.sh (no network, a read-only
// file system, limits).
//
// A module is checked when it is self-contained: each require of a
// literal name in the code it reaches resolves to a module of its
// repository (or of LuaJIT: bit, jit, string, ...); the others are "not
// checked" with their reason, as are the ones that do not load. Each runs
// in a LuaJIT process of its own, from its file, with the roots of the
// modules it requires on package.path. The report counts the modules by
// why they are or are not checked, the claims by kind and outcome (a skip
// by its reason), and lists the failures.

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

	"github.com/tarantool-contrib/go-moonscript/internal/emmyoracle"
)

var (
	flagEmmyRuntime       = flag.String("emmylua-runtime", "", "check the generated stubs under this -emmylua-out directory against its code running on LuaJIT (see emmyruntime.go); run it in scripts/check-emmylua-runtime.sh's container")
	flagEmmyRuntimeReport = flag.String("emmylua-runtime-report", "", "emmylua-runtime: the report file (default DIR/runtime-report.txt)")
	flagLuaJIT            = flag.String("luajit", "luajit", "emmylua-runtime: the LuaJIT command")
)

// luajitModules are the modules LuaJIT provides without a file.
var luajitModules = map[string]bool{
	"bit": true, "jit": true, "jit.util": true, "string": true, "table": true, "math": true,
	"coroutine": true, "package": true, "_G": true,
}

var requireRe = regexp.MustCompile(`\brequire\s*\(?\s*["']([^"'\\]+)["']`)

type rtModule struct {
	repo, rel string // rel: the path of the module in its repository, without .lua
	code      string // the file of its code
	stub      string // the file of its generated stub
	requires  []string
}

type rtOutcome struct {
	m       *rtModule
	status  string // checked, external, load-fail, no-claims, error
	detail  string
	results []emmyoracle.Result
}

func runEmmyRuntime(dir string) error {
	start := time.Now()
	repos := map[string]map[string]*rtModule{} // repo -> rel -> module
	var all []*rtModule
	genRoot := filepath.Join(dir, "generated")
	err := filepath.WalkDir(genRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".lua") {
			return err
		}
		rel, _ := filepath.Rel(genRoot, path)
		repo, file, ok := strings.Cut(filepath.ToSlash(rel), "/")
		if !ok {
			return nil
		}
		code := filepath.Join(dir, "code", repo, filepath.FromSlash(file))
		b, err := os.ReadFile(code)
		if err != nil {
			// it does not compile
			return nil
		}
		m := &rtModule{repo: repo, rel: strings.TrimSuffix(file, ".lua"), code: code, stub: path}
		for _, sm := range requireRe.FindAllStringSubmatch(string(b), -1) {
			m.requires = append(m.requires, sm[1])
		}
		if repos[repo] == nil {
			repos[repo] = map[string]*rtModule{}
		}
		repos[repo][m.rel] = m
		all = append(all, m)
		return nil
	})
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return fmt.Errorf("no generated stub with its code under %s", dir)
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].repo != all[j].repo {
			return all[i].repo < all[j].repo
		}
		return all[i].rel < all[j].rel
	})

	outcomes := make([]rtOutcome, len(all))
	jobs := make(chan int)
	var wg sync.WaitGroup
	work, err := os.MkdirTemp("", "emmyruntime")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(work) }()
	for range *flagJobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				outcomes[i] = checkRuntime(all[i], repos[all[i].repo], dir, work)
			}
		}()
	}
	for i := range all {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	report := runtimeReport(outcomes, len(repos), time.Since(start))
	out := *flagEmmyRuntimeReport
	if out == "" {
		out = filepath.Join(dir, "runtime-report.txt")
	}
	if err := os.WriteFile(out, []byte(report), 0o644); err != nil {
		return err
	}
	head, _, _ := strings.Cut(report, "\n== ")
	fmt.Print(head)
	fmt.Println("report:", out)
	return nil
}

// resolve finds the module of a required name in a repository: the
// module whose path ends with the name's (a/b: a/b or a/b/init), and the
// root of package.path it is under.
func resolve(name string, mods map[string]*rtModule) (*rtModule, string, bool) {
	p := strings.ReplaceAll(name, ".", "/")
	var best *rtModule
	root := ""
	for rel, m := range mods {
		for _, cand := range []string{p, p + "/init"} {
			if rel == cand || strings.HasSuffix(rel, "/"+cand) {
				r := strings.TrimSuffix(strings.TrimSuffix(rel, cand), "/")
				// the shortest root, then the first by name
				if best == nil || len(r) < len(root) || len(r) == len(root) && rel < best.rel {
					best, root = m, r
				}
			}
		}
	}
	return best, root, best != nil
}

// closure returns the roots of package.path a module needs, or the name
// of a module it requires that is not of its repository.
func closure(m *rtModule, mods map[string]*rtModule) (roots []string, missing string) {
	seen := map[*rtModule]bool{m: true}
	rootSet := map[string]bool{}
	queue := []*rtModule{m}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, name := range cur.requires {
			if luajitModules[name] {
				continue
			}
			dep, root, ok := resolve(name, mods)
			if !ok {
				return nil, name
			}
			rootSet[root] = true
			if !seen[dep] {
				seen[dep] = true
				queue = append(queue, dep)
			}
		}
	}
	for r := range rootSet {
		roots = append(roots, r)
	}
	sort.Strings(roots)
	return roots, ""
}

func checkRuntime(m *rtModule, mods map[string]*rtModule, dir, work string) (o rtOutcome) {
	o.m = m
	roots, missing := closure(m, mods)
	if missing != "" {
		o.status, o.detail = "external", missing
		return o
	}
	stub, err := os.ReadFile(m.stub)
	if err != nil {
		o.status, o.detail = "error", err.Error()
		return o
	}
	claims, err := emmyoracle.Claims(stub)
	if err != nil {
		o.status, o.detail = "error", "the stub: "+err.Error()
		return o
	}
	if len(claims) == 0 {
		o.status = "no-claims"
		return o
	}
	base := filepath.Join(dir, "code", m.repo)
	paths := []string{base}
	for _, r := range roots {
		if r != "" {
			paths = append(paths, filepath.Join(base, filepath.FromSlash(r)))
		}
	}
	rep, err := emmyoracle.Run(base, m.rel, claims, emmyoracle.Options{
		LuaJIT: *flagLuaJIT, Work: work, File: m.code, Paths: paths, Timeout: *flagTimeout,
	})
	switch {
	case errors.Is(err, emmyoracle.ErrCalibration):
		o.status, o.detail = "error", err.Error()
	case err != nil:
		o.status, o.detail = "error", err.Error()
	case !rep.Loaded:
		o.status, o.detail = "load-fail", rep.LoadError
	default:
		o.status, o.results = "checked", rep.Results
	}
	return o
}

// loadCategory is the kind of a load error, for the report's counts.
var loadCategoryRe = []struct {
	re   *regexp.Regexp
	name string
}{
	{regexp.MustCompile(`instruction limit`), "instruction limit"},
	{regexp.MustCompile(`attempt to (call|index) global '([^']+)'`), "a global of the environment: $2"},
	{regexp.MustCompile(`attempt to (call|index|perform arithmetic on|concatenate) (field|upvalue|local) '([^']+)'`), "$1 a $2 that is nil"},
	{regexp.MustCompile(`module '([^']+)' not found`), "a module not found"},
	{regexp.MustCompile(`ffi is not available`), "ffi"},
}

func loadCategory(e string) string {
	for _, c := range loadCategoryRe {
		if m := c.re.FindStringSubmatchIndex(e); m != nil {
			return string(c.re.ExpandString(nil, c.name, e, m))
		}
	}
	return "other"
}

func runtimeReport(outcomes []rtOutcome, repos int, took time.Duration) string {
	var b strings.Builder
	status := map[string]int{}
	external := map[string]int{}
	loads := map[string]int{}
	tally := map[string]int{}
	var fails, errs []string
	for _, o := range outcomes {
		status[o.status]++
		switch o.status {
		case "external":
			external[strings.SplitN(o.detail, ".", 2)[0]]++
		case "load-fail":
			loads[loadCategory(o.detail)]++
		case "error":
			errs = append(errs, fmt.Sprintf("%s/%s: %s", o.m.repo, o.m.rel, o.detail))
		}
		for _, r := range o.results {
			key := r.Claim.Kind + " " + string(r.Status)
			if r.Status == emmyoracle.Skip {
				key += " (" + r.Detail + ")"
			}
			tally[key]++
			if r.Status == emmyoracle.Fail {
				fails = append(fails, fmt.Sprintf("%s/%s.lua: %s: %s (stub line %d)", o.m.repo, o.m.rel, r.Claim, r.Detail, r.Claim.Line))
			}
		}
	}
	fmt.Fprintf(&b, "emmylua-runtime: %d modules of %d repositories in %s\n", len(outcomes), repos, took.Round(time.Second))
	for _, s := range []string{"checked", "external", "load-fail", "no-claims", "error"} {
		fmt.Fprintf(&b, "  %-10s %d\n", s, status[s])
	}
	fmt.Fprintf(&b, "claims of the modules checked:\n")
	for _, k := range sortedKeys(tally) {
		fmt.Fprintf(&b, "  %-60s %d\n", k, tally[k])
	}
	fmt.Fprintf(&b, "failures: %d\n", len(fails))
	section := func(title string, m map[string]int, top int) {
		fmt.Fprintf(&b, "\n== %s\n", title)
		keys := sortedKeys(m)
		sort.SliceStable(keys, func(i, j int) bool { return m[keys[i]] > m[keys[j]] })
		for i, k := range keys {
			if i == top {
				fmt.Fprintf(&b, "  ... %d more\n", len(keys)-top)
				break
			}
			fmt.Fprintf(&b, "  %6d  %s\n", m[k], k)
		}
	}
	fmt.Fprintf(&b, "\n== failures\n")
	for _, f := range fails {
		b.WriteString(f + "\n")
	}
	section("not loaded, by error", loads, 30)
	section("external modules required, by first part", external, 30)
	fmt.Fprintf(&b, "\n== errors\n")
	for _, e := range errs {
		b.WriteString(e + "\n")
	}
	return b.String()
}
