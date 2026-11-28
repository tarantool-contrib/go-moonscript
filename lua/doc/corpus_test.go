package doc_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestCorpus parses every annotation of the Tarantool annotation corpus
// (LUADOC_CORPUS, the files of testdata/corpus.txt): the errors must be
// those of testdata/corpus-errors.txt, the malformed annotations of the
// legacy packs that emmylua refuses too (TestOracleCorpusErrors checks
// the list against emmylua; -update rewrites it).
func TestCorpus(t *testing.T) {
	root, names := corpusRoot(t)
	var got []diag
	files, blocks, tags := 0, 0, 0
	for _, name := range names {
		src, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		chunk, info, err := parseAny(src)
		if err != nil {
			t.Logf("%s: not read: %v", name, err)
			continue
		}
		files++
		blocks += len(info.Blocks)
		for _, b := range info.Blocks {
			tags += len(b.Tags)
		}
		got = append(got, docDiags(name, chunk, src, info)...)
		checkParseBlock(t, name, src, info)
	}
	sortDiags(got)
	var sb strings.Builder
	sb.WriteString("# The doc errors of the Tarantool annotation corpus: see corpus_test.go.\n")
	for _, d := range got {
		sb.WriteString(d.String() + "\n")
	}
	const golden = "testdata/corpus-errors.txt"
	if *update {
		if err := os.WriteFile(golden, []byte(sb.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if sb.String() != string(want) {
		t.Errorf("the errors differ from %s:\n%s", golden, lineDiff(string(want), sb.String()))
	}
	t.Logf("%d files, %d blocks, %d tags, %d errors", files, blocks, tags, len(got))
}
