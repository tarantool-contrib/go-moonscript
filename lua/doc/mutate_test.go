package doc_test

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"unicode/utf8"
)

// mutate returns src with the doc comment lines changed at random: a
// character deleted, inserted or replaced, a line cut, a line broken onto
// a new "---" line, the "---@" spelled otherwise. Only the text after a
// line's "---" changes, so the Lua code is the same.
func mutate(src []byte, rng *rand.Rand, rate float64) []byte {
	lines := bytes.SplitAfter(src, []byte("\n"))
	const alphabet = "()[]{}<>|&?,:.-+\"'`#@ =;*!1aZ_\t"
	words := []string{"fun", "fun(", "nil", "true", "keyof", "extends", "and", "or", "in", "as", "new", "infer",
		"async", "const", "readonly", "private", "...", "---", "--", "]]", "[[", "|", "@", "@type", "#", "`T`"}
	var out bytes.Buffer
	for _, line := range lines {
		i := bytes.Index(line, []byte("---"))
		if i < 0 || len(bytes.TrimSpace(line[:i])) > 0 || rng.Float64() >= rate {
			out.Write(line)
			continue
		}
		head, body := line[:i+3], bytes.TrimRight(line[i+3:], "\r\n")
		tail := line[i+3+len(body):]
		pos := 0
		if len(body) > 0 {
			pos = rng.Intn(len(body) + 1)
		}
		var nb []byte
		switch rng.Intn(9) {
		case 0: // delete a character
			if pos < len(body) {
				nb = append(append(nb, body[:pos]...), body[pos+1:]...)
			} else {
				nb = body
			}
		case 1, 2: // insert a character
			c := alphabet[rng.Intn(len(alphabet))]
			nb = append(append(append(nb, body[:pos]...), c), body[pos:]...)
		case 3: // replace a character
			nb = append(nb, body...)
			if pos < len(nb) {
				nb[pos] = alphabet[rng.Intn(len(alphabet))]
			}
		case 4: // cut the line
			nb = body[:pos]
		case 5: // break the line
			indent := []string{"", " ", "   ", "@", "|", " |", "-"}[rng.Intn(7)]
			nb = append(append(append(nb, body[:pos]...), "\n"+string(line[:i])+"---"+indent...), body[pos:]...)
		case 6: // insert a word
			w := words[rng.Intn(len(words))]
			nb = append(append(append(nb, body[:pos]...), " "+w+" "...), body[pos:]...)
		case 7: // the prefix
			head = []byte(string(line[:i]) + []string{"--- ", "----", "--", "---  "}[rng.Intn(4)])
			nb = body
		case 8: // duplicate a part
			end := pos + rng.Intn(8)
			end = min(end, len(body))
			nb = append(append(append(nb, body[:end]...), body[pos:end]...), body[end:]...)
		}
		if !utf8.Valid(nb) { // emmylua does not read a file that is not UTF-8
			out.Write(line)
			continue
		}
		out.Write(head)
		out.Write(nb)
		out.Write(tail)
	}
	return out.Bytes()
}

func TestOracleMutatedErrors(t *testing.T) {
	image := oracleImage(t)
	root, names := corpusRoot(t)
	rounds := 1
	if s := os.Getenv("LUADOC_MUTATE_ROUNDS"); s != "" {
		var err error
		if rounds, err = strconv.Atoi(s); err != nil {
			t.Fatal(err)
		}
	}
	seed := int64(1)
	if s := os.Getenv("LUADOC_MUTATE_SEED"); s != "" {
		var err error
		if seed, err = strconv.ParseInt(s, 10, 64); err != nil {
			t.Fatal(err)
		}
	}
	for r := 0; r < rounds; r++ {
		rng := rand.New(rand.NewSource(seed + int64(r)))
		files := map[string][]byte{}
		for _, name := range names {
			src, err := os.ReadFile(filepath.Join(root, name))
			if err != nil {
				t.Fatal(err)
			}
			files[name] = mutate(src, rng, 0.3)
		}
		ours, theirs := oracleErrors(t, image, files)
		reportDiff(t, fmt.Sprintf("mutated corpus, seed %d", seed+int64(r)), ours, theirs)
		if t.Failed() {
			if dir := os.Getenv("LUADOC_KEEP"); dir != "" {
				for name, src := range files {
					p := filepath.Join(dir, name)
					_ = os.MkdirAll(filepath.Dir(p), 0o755)
					_ = os.WriteFile(p, src, 0o644)
				}
			}
			return
		}
	}
}
