package parse

import (
	"fmt"
	"strings"
	"testing"

	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
)

func TestComments(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want []string // pos:text
	}{
		{"x = 1 -- one\n-- two\ny = 2", []string{"7:-- one", "14:-- two"}},
		{"--only", []string{"1:--only"}},
		{"a = \"-- not\" -- yes\r\n", []string{"14:-- yes"}},
		{"a = '--' .. [[--]] .. [==[\n-- no\n]==] -- c", []string{"39:-- c"}},
		// a long string first tried as a comprehension
		{"x = [[ -- no\n]]\n-- yes", []string{"17:-- yes"}},
		{"x = [[x for x in *y] for y in z] -- yes", []string{"34:-- yes"}},
		// code inside an interpolation
		{"x = \"#{ {\n  a: 1 -- yes\n} }\"\n", []string{"18:-- yes"}},
		{"x = \"a#{\"-- no\"}b\"", nil},
		{"#!/usr/bin/env moon -- no\nx = 1 -- yes", []string{"33:-- yes"}},
		{"\n\n#!moon -- no\n-- yes", []string{"16:-- yes"}},
		{"class A\n  -- in a class\n  x: 1 ---@type integer\n", []string{"11:-- in a class", "32:---@type integer"}},
		{"x = 1\x00-- after a NUL", nil},
	} {
		f, err := Parse(tc.src, Options{Comments: true})
		if err != nil {
			t.Errorf("%q: %v", tc.src, err)
			continue
		}
		var got []string
		for _, c := range f.Comments {
			got = append(got, fmt.Sprintf("%d:%s", c.Pos, c.Text))
		}
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("%q: comments %q, want %q", tc.src, got, tc.want)
		}
		checkComments(t, tc.src)
	}
}

func TestCommentsOff(t *testing.T) {
	f, err := Parse("x = 1 -- c", Options{})
	if err != nil || f.Comments != nil || f.Tree == nil {
		t.Fatalf("Parse without Comments: %v, %v", f, err)
	}
	if _, err := Parse("x = = 1", Options{Comments: true}); err == nil || err.Error() != (&Error{Msg: FormatError("x = = 1", 5, "failed to parse")}).Error() {
		t.Fatalf("parse error with Comments: %v", err)
	}
}

// TestCommentsGolden checks the comments of the golden inputs (and of
// $MOON_DIFF_CORPUS).
func TestCommentsGolden(t *testing.T) {
	inputs := diffInputs(t)
	for name, src := range inputs {
		t.Run(name, func(t *testing.T) { checkComments(t, src) })
	}
}

// checkComments checks Parse with Comments on src against String:
//   - the same tree or error;
//   - each comment runs from a "--" to the end of its line, in order;
//   - sound: blanking the comments out leaves the tree as it is (white
//     space instead of a comment parses the same, a changed string
//     literal would not);
//   - complete: blanking any other "--" to the end of its line changes
//     the tree or breaks the parse (it was in a string literal), the
//     shebang line aside.
func checkComments(t *testing.T, src string) {
	t.Helper()
	want := outcome(String, src)
	var f *File
	got := outcome(func(s string) (*ast.Node, error) {
		var err error
		f, err = Parse(s, Options{Comments: true})
		if err != nil {
			return nil, err
		}
		return f.Tree, nil
	}, src)
	if got != want {
		t.Fatalf("Parse with comments differs from String\n--- Parse:\n%s\n--- String:\n%s", clip(got), clip(want))
	}
	if f == nil {
		return
	}
	input := src
	if i := strings.IndexByte(input, 0); i >= 0 {
		input = input[:i]
	}
	blank := []byte(src)
	inComment := make([]bool, len(input))
	last := 0
	for _, c := range f.Comments {
		start := c.Pos - 1
		if start < last || !strings.HasPrefix(c.Text, "--") || strings.ContainsAny(c.Text, "\r\n") ||
			c.End()-1 > len(input) || input[start:c.End()-1] != c.Text {
			t.Fatalf("bad comment %d:%q", c.Pos, c.Text)
		}
		if rest := input[c.End()-1:]; rest != "" && !strings.HasPrefix(rest, "\n") && !strings.HasPrefix(rest, "\r\n") {
			t.Fatalf("comment %d:%q does not end its line", c.Pos, c.Text)
		}
		for i := start; i < c.End()-1; i++ {
			blank[i] = ' '
			inComment[i] = true
		}
		last = c.End() - 1
	}
	if b := outcome(String, string(blank)); b != want {
		t.Fatalf("blanking the comments changes the tree\n--- blanked:\n%s\n--- original:\n%s", clip(b), clip(want))
	}
	shebang := skipShebang(input)
	checked := 0
	for i := strings.Index(input, "--"); i >= 0 && checked < 50; {
		if i >= shebang && !inComment[i] {
			checked++
			other := []byte(src)
			for j := i; j < len(input) && input[j] != '\n' && input[j] != '\r'; j++ {
				other[j] = ' '
			}
			if outcome(String, string(other)) == want {
				t.Fatalf("missed the comment at offset %d: %q", i, lineAt(input, i))
			}
		}
		next := strings.Index(input[i+1:], "--")
		if next < 0 {
			break
		}
		i += 1 + next
	}
}

func lineAt(s string, i int) string {
	end := strings.IndexAny(s[i:], "\r\n")
	if end < 0 {
		return s[i:]
	}
	return s[i : i+end]
}

// FuzzComments checks the comments Parse finds (see checkComments) on
// arbitrary inputs:
//
//	go test ./moonscript/parse -run XXX -fuzz FuzzComments
func FuzzComments(f *testing.F) {
	for _, src := range diffInputs(f) {
		f.Add(src)
	}
	f.Add("x = [[ -- a\n]] -- b\ny = \"#{ {\n  a: 1 -- c\n} }\" -- d")
	f.Fuzz(func(t *testing.T, src string) {
		checkComments(t, src)
	})
}
