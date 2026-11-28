package main

// -emmylua -emmylua-out DIR -emmylua-oracle IMAGE: emmylua_check (the
// image of scripts/emmylua/Dockerfile) over the trees -emmylua writes, one
// workspace per repository and tree; the stubs are read as code (without
// their ---@meta line: emmylua checks nothing in a meta file).
//
// Only the diagnostics about the annotations count (docCodes). One on a
// line the generator wrote (the line is in the tree made without the
// written annotations, generated/ or annotated-generated/) is a failure,
// except:
//
//   - type-not-found for the parent of a class: a class of another
//     module, which a workspace of one repository may not have;
//   - duplicate-type for a class name declared by another file of the
//     repository too, and duplicate-doc-field and duplicate-set-field for
//     a member of such a class: modules with classes of the same name.
//
// One on a written line is the source's annotation, reported apart. In the
// annotated code only the annotation lines count, and none in a file whose
// code itself has a syntax error (the plain compiled code has it: what
// emmylua's parser reads after it is not what the annotations are about).

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var flagEmmyOracle = flag.String("emmylua-oracle", "", "emmylua, with -emmylua-out: check the trees with emmylua_check in this Docker image (e.g. emmylua-oracle:0.25.1)")

var docCodes = map[string]bool{
	"syntax-error": true, "doc-syntax-error": true, "type-not-found": true, "annotation-usage-error": true,
	"undefined-doc-param": true, "duplicate-type": true, "duplicate-doc-field": true, "duplicate-set-field": true,
	"circle-doc-class": true, "missing-type-argument": true,
}

var oracleTrees = []string{"generated", "stubs", "annotated-generated", "annotated"}

// oracleJob checks one tree of one repository (arguments: tree, repo).
const oracleJob = `set -u
tree=$1 repo=$2
d=/tmp/w/$tree/$repo
mkdir -p "$d" "/e/oracle/$tree"
cp -r "/e/$tree/$repo/." "$d/"
case $tree in
stubs | generated) find "$d" -type f -name '*.lua' -exec sed -i '/^---@meta/d' {} + ;;
esac
echo '{"runtime":{"version":"LuaJIT"}}' >"$d/.emmyrc.json"
timeout 300 emmylua_check -f json --output "/e/oracle/$tree/$repo.json" "$d" >/dev/null 2>&1
rm -rf "$d"
`

type lspDiag struct {
	Range struct {
		Start struct {
			Line int `json:"line"`
		} `json:"start"`
	} `json:"range"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type fileDiags struct {
	File        string    `json:"file"`
	Diagnostics []lspDiag `json:"diagnostics"`
}

var (
	reTypeNotFound = regexp.MustCompile(`^Type '([^']*)' not found`)
	reDuplicate    = regexp.MustCompile("[`'\"]([A-Za-z_][A-Za-z0-9_.]*)[`'\"]")
	reClassLine    = regexp.MustCompile(`^\s*---@class (?:\([^)]*\) )?([^ :<]+)(?:\s*:\s*(.+))?$`)
)

func runEmmyOracle(out, image string) error {
	if err := os.RemoveAll(filepath.Join(out, "oracle")); err != nil {
		return err
	}
	var jobs strings.Builder
	for _, tree := range oracleTrees {
		repos, err := os.ReadDir(filepath.Join(out, tree))
		if err != nil {
			return err
		}
		for _, r := range repos {
			fmt.Fprintf(&jobs, "%s %s\n", tree, r.Name())
		}
	}
	if err := os.WriteFile(filepath.Join(out, "oracle-jobs.txt"), []byte(jobs.String()), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "oracle-job.sh"), []byte(oracleJob), 0o644); err != nil {
		return err
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Hour)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", "run", "--rm", "--network", "none",
		"--user", fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		"-v", out+":/e", image, "sh", "-c",
		fmt.Sprintf("xargs -P %d -n 2 sh /e/oracle-job.sh </e/oracle-jobs.txt", max(*flagJobs, 1)))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("emmylua_check: %w", err)
	}

	type finding struct{ tree, repo, file, code, msg, text string }
	var ours, written, external, dupNames, broken []finding
	runs, total := 0, 0
	for _, tree := range oracleTrees {
		results, _ := filepath.Glob(filepath.Join(out, "oracle", tree, "*.json"))
		for _, res := range results {
			runs++
			repo := strings.TrimSuffix(filepath.Base(res), ".json")
			b, err := os.ReadFile(res)
			if err != nil {
				return err
			}
			var fds []fileDiags
			if err := json.Unmarshal(b, &fds); err != nil {
				return fmt.Errorf("%s: %w", res, err)
			}
			classes := repoClasses(filepath.Join(out, tree, repo))
			for _, fd := range fds {
				rel := strings.TrimPrefix(fd.File, "/tmp/w/"+tree+"/"+repo+"/")
				lines := fileLines(filepath.Join(out, tree, repo, rel))
				genTree := tree
				switch tree {
				case "stubs":
					genTree = "generated"
				case "annotated":
					genTree = "annotated-generated"
				}
				generated := lineSet(fileLines(filepath.Join(out, genTree, repo, rel)))
				annotated := strings.HasPrefix(tree, "annotated")
				line := func(d lspDiag) (int, string) {
					// the stubs lost their first line, ---@meta
					ln := d.Range.Start.Line
					if !annotated {
						ln++
					}
					if ln < len(lines) {
						return ln, lines[ln]
					}
					return ln, ""
				}
				isAnnotation := func(text string) bool {
					t := strings.TrimSpace(text)
					return strings.HasPrefix(t, "---") || strings.Contains(t, "--[[@as ")
				}
				codeBroken := false
				for _, d := range fd.Diagnostics {
					if _, text := line(d); annotated && d.Code == "syntax-error" && !isAnnotation(text) {
						codeBroken = true
					}
				}
				for _, d := range fd.Diagnostics {
					total++
					ln, text := line(d)
					if !docCodes[d.Code] || annotated && !isAnnotation(text) {
						continue
					}
					f := finding{tree, repo, rel, d.Code, d.Message, strings.TrimSpace(text)}
					switch {
					case codeBroken:
						broken = append(broken, f)
					case !generated[text]:
						written = append(written, f)
					case d.Code == "type-not-found" && isParent(lines, reTypeNotFound.FindStringSubmatch(d.Message)):
						external = append(external, f)
					case d.Code == "duplicate-type" && duplicatedAcross(classes, rel, d.Message):
						dupNames = append(dupNames, f)
					case (d.Code == "duplicate-doc-field" || d.Code == "duplicate-set-field") &&
						declaredElsewhere(classes, rel, classAt(lines, ln)):
						dupNames = append(dupNames, f)
					default:
						ours = append(ours, f)
					}
				}
			}
		}
	}
	var sum strings.Builder
	fmt.Fprintf(&sum, "emmylua_check: %d workspaces in %s, %d diagnostics\n", runs, time.Since(start).Round(time.Second), total)
	fmt.Fprintf(&sum, "  about the annotations, on generated lines:           %d\n", len(ours))
	fmt.Fprintf(&sum, "  type-not-found, the parent class of another module:  %d\n", len(external))
	fmt.Fprintf(&sum, "  duplicate-*, a class name of several modules:        %d\n", len(dupNames))
	fmt.Fprintf(&sum, "  in compiled code with a syntax error of its own:     %d\n", len(broken))
	fmt.Fprintf(&sum, "  about the annotations, on written lines:             %d\n", len(written))
	fmt.Print(sum.String())
	var rep strings.Builder
	rep.WriteString(sum.String())
	for _, group := range []struct {
		name string
		fs   []finding
	}{{"generated", ours}, {"written", written}, {"external parents", external},
		{"class names of several modules", dupNames}, {"compiled code with syntax errors", broken}} {
		fmt.Fprintf(&rep, "\n== %s\n", group.name)
		sort.Slice(group.fs, func(i, j int) bool {
			a, b := group.fs[i], group.fs[j]
			return a.tree+a.repo+a.file < b.tree+b.repo+b.file
		})
		for _, f := range group.fs {
			fmt.Fprintf(&rep, "%s/%s/%s: %s: %s\n    %s\n", f.tree, f.repo, f.file, f.code, f.msg, f.text)
		}
	}
	if err := os.WriteFile(filepath.Join(out, "oracle-report.txt"), []byte(rep.String()), 0o644); err != nil {
		return err
	}
	if len(ours) > 0 {
		return fmt.Errorf("%d diagnostics on generated lines, see %s", len(ours), filepath.Join(out, "oracle-report.txt"))
	}
	return nil
}

func fileLines(path string) []string {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	var out []string
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	for sc.Scan() {
		out = append(out, sc.Text())
	}
	return out
}

func lineSet(lines []string) map[string]bool {
	m := map[string]bool{}
	for _, l := range lines {
		m[l] = true
	}
	return m
}

// isParent reports whether the type of a type-not-found message (m, its
// submatches) is the parent of a class of the file.
func isParent(lines []string, m []string) bool {
	if m == nil {
		return false
	}
	name := strings.TrimSuffix(m[1], ".Class")
	for _, l := range lines {
		if c := reClassLine.FindStringSubmatch(l); c != nil && strings.TrimSpace(c[2]) == name || c != nil && strings.TrimSpace(c[2]) == name+".Class" {
			return true
		}
	}
	return false
}

// repoClasses returns the files of a tree of a repository by class name
// they declare.
func repoClasses(dir string) map[string]map[string]bool {
	classes := map[string]map[string]bool{}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".lua") {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		for _, l := range fileLines(path) {
			if c := reClassLine.FindStringSubmatch(l); c != nil {
				if classes[c[1]] == nil {
					classes[c[1]] = map[string]bool{}
				}
				classes[c[1]][rel] = true
			}
		}
		return nil
	})
	return classes
}

// classAt returns the class of the @field at line ln: the last @class
// before it.
func classAt(lines []string, ln int) string {
	for i := min(ln, len(lines)-1); i >= 0; i-- {
		if c := reClassLine.FindStringSubmatch(lines[i]); c != nil {
			return c[1]
		}
	}
	return ""
}

// declaredElsewhere reports whether another file than rel declares the
// class name.
func declaredElsewhere(classes map[string]map[string]bool, rel, name string) bool {
	for other := range classes[name] {
		if other != rel {
			return true
		}
	}
	return false
}

// duplicatedAcross reports whether a duplicate-type message names a class
// that another file of the repository declares too.
func duplicatedAcross(classes map[string]map[string]bool, rel, msg string) bool {
	for _, m := range reDuplicate.FindAllStringSubmatch(msg, -1) {
		for other := range classes[m[1]] {
			if other != rel {
				return true
			}
		}
	}
	return false
}
