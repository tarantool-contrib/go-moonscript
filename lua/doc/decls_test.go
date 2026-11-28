package doc_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
)

// decls are the declarations of doc comments that both parsers can be
// compared on, a line each:
//
//	type KIND NAME FILE:LINE          a @class, @enum or @alias
//	base NAME SUPER                   a super of a @class that is a name
//	field CLASS NAME FILE:LINE        a @field with a name in a @class's range
//	param FILE:LINE NAME DESC         a documented parameter of a function
//	return FILE:LINE I NAME           the name of the i-th @return of a function
type decls map[string]int

func (d decls) add(format string, args ...any) { d[fmt.Sprintf(format, args...)]++ }

// kind records the kind of a type: "kind NAME KIND" once, "kind NAME *"
// if it has several (emmylua merges the declarations of a name and
// keeps the kind it registers first).
func (d decls) kind(name, kind string) {
	for k := range d {
		if f := strings.Fields(k); f[0] == "kind" && f[1] == name {
			if f[2] != kind {
				delete(d, k)
				d["kind "+name+" *"] = 1
			}
			return
		}
	}
	d["kind "+name+" "+kind] = 1
}

// preprocess is emmylua's preprocess_description of the description of
// a parameter: without a "#" or "@" it starts with, one space of
// indentation less if its first line has one, trimmed.
func preprocess(s string) string {
	s = strings.TrimLeft(s, "#@")
	var sb strings.Builder
	oneSpace := 0
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSuffix(line, "\r")
		indent := len(line) - len(strings.TrimLeftFunc(line, unicode.IsSpace))
		if indent == len(line) {
			sb.WriteByte('\n')
			continue
		}
		if oneSpace == 0 {
			oneSpace = 2
			if indent == 1 {
				oneSpace = 1
			}
		}
		if oneSpace == 1 && indent > 0 {
			_, w := utf8.DecodeRuneInString(line)
			line = line[w:]
		}
		sb.WriteString(line)
		sb.WriteByte('\n')
	}
	return strings.TrimSpace(sb.String())
}

// ourDecls collects the declarations of a file.
func ourDecls(d decls, file string, chunk *ast.Chunk, info *doc.Info) {
	line := func(off int) int { return chunk.Pos(off).Line }
	for _, b := range info.Blocks {
		class := ""
		for _, t := range b.Tags {
			switch t := t.(type) {
			case *doc.ClassTag:
				class = ""
				if t.Name == nil {
					continue
				}
				class = t.Name.Name
				d.add("type %s %s:%d", class, file, line(t.TagSpan.Start))
				d.kind(class, "class")
				for _, s := range t.Supers {
					if n, ok := s.(*doc.NameType); ok {
						d.add("base %s %s", class, n.Name)
					}
				}
			case *doc.EnumTag:
				class = ""
				if t.Name != nil {
					d.add("type %s %s:%d", t.Name.Name, file, line(t.TagSpan.Start))
					d.kind(t.Name.Name, "enum")
				}
			case *doc.AliasTag:
				class = ""
				if t.Name != nil && t.Err == nil {
					d.add("type %s %s:%d", t.Name.Name, file, line(t.TagSpan.Start))
					d.kind(t.Name.Name, "alias")
				}
			case *doc.TypeTag:
				class = ""
			case *doc.FieldTag:
				if class != "" && t.Key != nil && (t.Key.Kind == doc.KeyName || t.Key.Kind == doc.KeyString) {
					d.add("field %s %s %s:%d", class, strings.Trim(t.Key.Text, `"'`), file, line(t.TagSpan.Start))
				}
			}
		}
		fn := funcOf(b.Owner)
		if fn == nil || fn.ParList == nil {
			continue
		}
		at := fmt.Sprintf("%s:%d", file, line(b.Owner.Span().Start))
		params := map[string]bool{}
		for _, n := range fn.ParList.Names {
			params[n] = true
		}
		if fn.ParList.HasVargs {
			params["..."] = true
		}
		i := 0
		for _, t := range b.Tags {
			switch t := t.(type) {
			case *doc.ParamTag:
				if t.Name != nil && params[t.Name.Name] && t.Desc != nil {
					d.add("param %s %s %q", at, t.Name.Name, preprocess(t.Desc.Text))
				}
			case *doc.ReturnTag:
				for _, r := range t.Returns {
					if r.Name != nil {
						d.add("return %s %d %s", at, i, r.Name.Name)
					}
					i++
				}
			}
		}
	}
}

// funcOf returns the function a node defines, nil if none.
func funcOf(n ast.Element) *ast.FunctionExpr {
	one := func(es []ast.Expr) *ast.FunctionExpr {
		if len(es) == 1 {
			f, _ := es[0].(*ast.FunctionExpr)
			return f
		}
		return nil
	}
	switch n := n.(type) {
	case *ast.FuncDefStmt:
		return n.Func
	case *ast.LocalAssignStmt:
		return one(n.Exprs)
	case *ast.AssignStmt:
		return one(n.Rhs)
	case *ast.Field:
		f, _ := n.Value.(*ast.FunctionExpr)
		return f
	}
	return nil
}

// theirDecls collects the declarations of emmylua_doc_cli's dump, of the
// files under /src. Fields are those on lines with a @field (fieldLines),
// functions those on the lines of a function a doc comment documents
// (fnLines). It returns the places of the functions it dumps (emmylua
// dumps the members of the types, of the modules and the globals, not
// local functions).
func theirDecls(d decls, dump *docDump, fieldLines, fnLines map[string]bool) (fns map[string]bool) {
	fns = map[string]bool{}
	seen := map[string]bool{}
	fn := func(m docMember) {
		at := fmt.Sprintf("%s:%d", strings.TrimPrefix(m.Loc.File, "/src/"), m.Loc.Line)
		if m.Type == "fn" {
			fns[at] = true
		}
		if m.Type != "fn" || !fnLines[at] || seen[at+" "+m.Name] {
			return
		}
		seen[at+" "+m.Name] = true
		for _, p := range m.Params {
			if p.Desc != nil {
				d.add("param %s %s %q", at, p.Name, preprocess(*p.Desc))
			}
		}
		for i, r := range m.Returns {
			if r.Name != nil {
				d.add("return %s %d %s", at, i, *r.Name)
			}
		}
	}
	for _, t := range dump.Types {
		for _, l := range t.Loc {
			if strings.HasPrefix(l.File, "/src/") {
				d.add("type %s %s:%d", t.Name, strings.TrimPrefix(l.File, "/src/"), l.Line)
				d.kind(t.Name, t.Type)
			}
		}
		for _, b := range t.Bases {
			d.add("base %s %s", t.Name, b)
		}
		for _, m := range t.Members {
			at := fmt.Sprintf("%s:%d", strings.TrimPrefix(m.Loc.File, "/src/"), m.Loc.Line)
			if m.Type == "field" && fieldLines[at] && !strings.HasPrefix(m.Name, "[") {
				d.add("field %s %s %s", t.Name, m.Name, at)
			}
			fn(m)
		}
	}
	for _, m := range dump.Modules {
		for _, x := range m.Members {
			fn(x)
		}
	}
	for _, g := range dump.Globals {
		fn(g)
	}
	return fns
}

func TestOracleCorpusDecls(t *testing.T) {
	image := oracleImage(t)
	root, names := corpusRoot(t)
	files := map[string][]byte{}
	ours := decls{}
	fieldLines, fnLines := map[string]bool{}, map[string]bool{}
	bases := map[string]bool{} // classes all of whose supers are names
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		chunk, info, err := parseSource(src)
		if err != nil {
			continue
		}
		files[name] = src
		ourDecls(ours, name, chunk, info)
		for _, b := range info.Blocks {
			for _, tag := range b.Tags {
				switch tag := tag.(type) {
				case *doc.FieldTag:
					fieldLines[fmt.Sprintf("%s:%d", name, chunk.Pos(tag.TagSpan.Start).Line)] = true
				case *doc.ClassTag:
					if tag.Name == nil {
						continue
					}
					simple := true
					for _, s := range tag.Supers {
						if _, ok := s.(*doc.NameType); !ok {
							simple = false
						}
					}
					if v, ok := bases[tag.Name.Name]; !ok || v {
						bases[tag.Name.Name] = simple
					}
				}
			}
			if fn := funcOf(b.Owner); fn != nil {
				fnLines[fmt.Sprintf("%s:%d", name, chunk.Pos(b.Owner.Span().Start).Line)] = true
			}
		}
	}
	dir := t.TempDir()
	writeTree(t, dir, files)
	theirs := decls{}
	fns := theirDecls(theirs, runDoc(t, image, dir), fieldLines, fnLines)
	for k := range ours {
		if f := strings.Fields(k); (f[0] == "param" || f[0] == "return") && !fns[f[1]] {
			delete(ours, k)
		}
	}
	// Compare the bases of the classes whose supers are all names here.
	for k := range theirs {
		if f := strings.Fields(k); f[0] == "base" && !bases[f[1]] {
			delete(theirs, k)
		}
	}
	for k := range ours {
		if f := strings.Fields(k); f[0] == "base" && !bases[f[1]] {
			delete(ours, k)
		}
	}
	reconcile(ours, theirs)
	compareDecls(t, ours, theirs)
}

// reconcile drops what differs by emmylua's semantics, not its syntax: a
// name declared with several kinds is merged into one type of the kind
// emmylua registers first, with no bases if that is no class, and a base
// whose name emmylua does not resolve is "any".
func reconcile(ours, theirs decls) {
	for k := range ours {
		f := strings.Fields(k)
		if f[0] != "kind" || f[2] != "*" {
			continue
		}
		delete(ours, k)
		for k2 := range theirs {
			if f2 := strings.Fields(k2); (f2[0] == "kind" || f2[0] == "base") && f2[1] == f[1] {
				delete(theirs, k2)
			}
		}
		for k2 := range ours {
			if f2 := strings.Fields(k2); f2[0] == "base" && f2[1] == f[1] {
				delete(ours, k2)
			}
		}
	}
	for k := range theirs {
		f := strings.Fields(k)
		if f[0] != "base" || f[2] != "any" {
			continue
		}
		for k2 := range ours {
			if f2 := strings.Fields(k2); f2[0] == "base" && f2[1] == f[1] && theirs[k2] == 0 {
				delete(ours, k2)
				delete(theirs, k)
				break
			}
		}
	}
}

func compareDecls(t *testing.T, ours, theirs decls) {
	t.Helper()
	kinds := map[string][3]int{}
	var only []string
	for k, n := range ours {
		kind := strings.Fields(k)[0]
		c := kinds[kind]
		c[0] += n
		if m := theirs[k]; m < n {
			only = append(only, fmt.Sprintf("only here (%d): %s", n-m, k))
		}
		kinds[kind] = c
	}
	for k, n := range theirs {
		kind := strings.Fields(k)[0]
		c := kinds[kind]
		c[1] += n
		if m := ours[k]; m < n {
			only = append(only, fmt.Sprintf("only in emmylua (%d): %s", n-m, k))
		}
		kinds[kind] = c
	}
	var names []string
	for k := range kinds {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		t.Logf("%s: %d here, %d in emmylua", k, kinds[k][0], kinds[k][1])
	}
	sort.Strings(only)
	for _, s := range only {
		t.Error(s)
	}
}
