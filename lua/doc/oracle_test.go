package doc_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The differential tests against emmylua-analyzer-rust 0.25.1 (Tarantool
// pins it): its emmylua_check and emmylua_doc_cli in the docker image
// emmylua-oracle:0.25.1, run when LUADOC_ORACLE is set. They need TMPDIR
// on a disk docker can mount.

// unmeta turns the @meta tags of a source into an unknown tag of the
// same length, and the action disable of @diagnostic into another name:
// emmylua reports nothing in a meta file, nor where a diagnostic is
// disabled, and the changed tags have the same errors as before.
func unmeta(src []byte) []byte {
	src = metaRE.ReplaceAll(src, []byte("${1}@mota"))
	return disableRE.ReplaceAll(src, []byte("${1}dizable"))
}

var disableRE = regexp.MustCompile(`(@diagnostic[ \t]+)disable`)

var metaRE = regexp.MustCompile(`(---[ \t\r\n]*|--\[=*\[)@meta\b`)

// oracleErrors compares the doc errors of the files (name to source)
// with emmylua's syntax-error and doc-syntax-error diagnostics in their
// comments. Files the Lua parser refuses are left out; @meta is renamed
// (unmeta) in both.
func oracleErrors(t *testing.T, image string, files map[string][]byte) (ours, theirs []diag) {
	t.Helper()
	parsed := map[string]bool{}
	commentAt := map[string]func(int, int) bool{}
	for name, src := range files {
		src = unmeta(src)
		files[name] = src
		chunk, info, err := parseAny(src)
		if err != nil {
			continue
		}
		parsed[name] = true
		at := func(line, col int) bool {
			if line > chunk.Lines.Count() {
				return false
			}
			off := chunk.Lines.Start(line)
			for i := 1; i < col && off < len(src); i++ { // columns count characters
				_, w := decodeRune(src[off:])
				off += w
			}
			return inComment(chunk, src, off)
		}
		commentAt[name] = at
		// An error at the end of a long comment followed by code is not
		// told from the code's errors: left out on both sides.
		for _, d := range docDiags(name, chunk, src, info) {
			if at(d.Line, d.Col) {
				ours = append(ours, d)
			}
		}
	}
	keep := map[string][]byte{}
	for name := range parsed {
		keep[name] = files[name]
	}
	diags, failed := checkFiles(t, image, keep)
	if len(failed) > 0 {
		drop := map[string]bool{}
		for _, name := range failed {
			drop[name] = true
		}
		kept := ours[:0]
		for _, d := range ours {
			if !drop[d.File] {
				kept = append(kept, d)
			}
		}
		ours = kept
	}
	for _, d := range diags {
		if d.Code != "syntax-error" && d.Code != "doc-syntax-error" {
			continue
		}
		if at := commentAt[d.File]; at != nil && at(d.Line, d.Col) && isDocMessage(d.Message) {
			theirs = append(theirs, d)
		}
	}
	sortDiags(ours)
	sortDiags(theirs)
	return ours, theirs
}

// isDocMessage tells the messages of emmylua's doc parser from those of
// its Lua parser, which it may report at the end of a comment.
func isDocMessage(msg string) bool {
	for _, p := range []string{"expected Tk", "expected TK", "expected \"", "expect ", "binary operator not followed by type",
		"unary operator not followed by type", "Identifier expected", "new keyword", "Expected attribute",
		"Invalid hex", "Invalid unicode", "Failed to parse integer"} {
		if strings.HasPrefix(msg, p) {
			return true
		}
	}
	return false
}

func reportDiff(t *testing.T, what string, ours, theirs []diag) {
	t.Helper()
	onlyOurs, onlyTheirs := diffDiags(ours, theirs)
	t.Logf("%s: %d errors here, %d in emmylua; %d only here, %d only in emmylua",
		what, len(ours), len(theirs), len(onlyOurs), len(onlyTheirs))
	for _, d := range onlyOurs {
		t.Errorf("only here: %v", d)
	}
	for _, d := range onlyTheirs {
		t.Errorf("only in emmylua: %v", d)
	}
}

func TestOracleCorpusErrors(t *testing.T) {
	image := oracleImage(t)
	root, names := corpusRoot(t)
	files := map[string][]byte{}
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = src
	}
	ours, theirs := oracleErrors(t, image, files)
	reportDiff(t, "corpus", ours, theirs)
	for _, d := range ours {
		t.Logf("%v", d)
	}
}

// TestOracleTestdata compares the errors of the golden inputs with
// emmylua's.
func TestOracleTestdata(t *testing.T) {
	image := oracleImage(t)
	files := map[string][]byte{}
	for _, in := range goldenInputs(t) {
		src, err := os.ReadFile(in)
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.ToSlash(in)] = src
	}
	ours, theirs := oracleErrors(t, image, files)
	reportDiff(t, "testdata", ours, theirs)
}
