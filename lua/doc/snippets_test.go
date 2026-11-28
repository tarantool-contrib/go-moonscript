package doc_test

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// rawStringRE matches Rust's raw strings r#"..."#.
var rawStringRE = regexp.MustCompile(`(?s)r#"(.*?)"#`)

// emmyluaSnippets returns the Lua snippets of the tests of an
// emmylua-analyzer-rust clone (LUADOC_EMMYLUA): the raw strings of its
// Rust sources that hold a comment and that the Lua parser reads.
func emmyluaSnippets(t *testing.T) map[string][]byte {
	t.Helper()
	root := os.Getenv("LUADOC_EMMYLUA")
	if root == "" {
		t.Skip("LUADOC_EMMYLUA is not set: a clone of emmylua-analyzer-rust 0.25.1")
	}
	files := map[string][]byte{}
	err := filepath.WalkDir(filepath.Join(root, "crates"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".rs") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for i, m := range rawStringRE.FindAllSubmatch(src, -1) {
			code := m[1]
			if !bytes.Contains(code, []byte("--")) {
				continue
			}
			if _, _, err := parseSource(code); err != nil {
				continue
			}
			name := fmt.Sprintf("%s/%03d.lua", strings.ReplaceAll(strings.TrimSuffix(rel, ".rs"), "/", "_"), i)
			files[name] = code
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestOracleEmmyluaSnippets(t *testing.T) {
	image := oracleImage(t)
	files := emmyluaSnippets(t)
	ours, theirs := oracleErrors(t, image, files)
	reportDiff(t, fmt.Sprintf("%d snippets of emmylua's tests", len(files)), ours, theirs)
}
