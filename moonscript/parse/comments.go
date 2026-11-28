package parse

// Comments of the source (Options.Comments), found without changing the
// grammar nor the parse.
//
// The grammar has no comment tokens: Space consumes a comment as white
// space wherever it runs, and pgen backtracks, so the Comment rule also
// matches inside string literals that a failed alternative read as code
// (a [[...]] string is first tried as a comprehension). What the parse
// that succeeded read as a string is known exactly from its captures: the
// materialization of the final capture log (and of the Cmt captures on
// it) builds a node for every string literal and interpolation of the
// parse, and with keepSpans it records their extents. A "--" outside the
// string literals (but inside an interpolation, which is code) and outside
// the shebang line starts a comment, as Space reads it: a "--" that is not
// a comment could only be read by a string literal, the shebang or another
// comment.

import (
	"cmp"
	"reflect"
	"slices"
	"strings"

	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
)

// Options are the options of Parse.
type Options struct {
	// Comments makes the parser keep the comments of the source in
	// File.Comments. The tree is the same either way.
	Comments bool
}

// File is a parsed source.
type File struct {
	// Tree is the statement list String returns.
	Tree *ast.Node
	// Comments are the comments of the source in source order, when
	// Options.Comments is set.
	Comments []Comment
}

// Comment is a comment of the source. MoonScript has only line comments:
// from "--" to the end of the line.
type Comment struct {
	// Pos is the 1-based byte offset of the "--", like ast.Node.Pos.
	Pos int
	// Text is the comment as written, from its "--" to the end of its
	// line, without the line break.
	Text string
}

// End returns the 1-based byte offset after the comment's last byte.
func (c Comment) End() int { return c.Pos + len(c.Text) }

// Parse parses MoonScript source like String does and, with
// Options.Comments, keeps its comments. A parse error is an *Error, the
// same as String's.
func Parse(src string, opts Options) (*File, error) {
	if !opts.Comments {
		tree, err := String(src)
		if err != nil {
			return nil, err
		}
		return &File{Tree: tree}, nil
	}
	var spans []litSpan
	tree, err := stringWith(src, func(input string) ([]any, bool, int) {
		p := newGenParser(input)
		p.keepSpans = true
		defer p.release()
		if !p.runPackrat() {
			return nil, false, p.furthest + 1
		}
		vals := slices.Clone(p.materialize())
		spans = slices.Clone(p.spans)
		return vals, true, 0
	})
	if err != nil {
		return nil, err
	}
	input := src
	if i := strings.IndexByte(input, 0); i >= 0 {
		input = input[:i]
	}
	return &File{Tree: tree, Comments: findComments(input, spans)}, nil
}

// litSpan is the extent of a string literal or, with interp, of an
// interpolation in a double-quoted one: 0-based offsets, end excluded.
type litSpan struct {
	start, end int32
	interp     bool
}

// The aux table indices of the constants that start the string and
// interpolation nodes (mark "string", mark "interpolate") and of the
// LuaString callback.
var (
	stringConstAux = constAux("string")
	interpConstAux = constAux("interpolate")
	luaStringAux   = fnAux(luaStringFn)
)

func constAux(name string) int32 {
	for i, v := range genAux {
		if s, ok := v.(string); ok && s == name {
			return int32(i)
		}
	}
	panic("parse: no constant " + name + " in the aux table")
}

func fnAux(fn FnCallback) int32 {
	want := reflect.ValueOf(fn).Pointer()
	for i, v := range genAux {
		if f, ok := v.(FnCallback); ok && reflect.ValueOf(f).Pointer() == want {
			return int32(i)
		}
	}
	panic("parse: callback missing from the aux table")
}

// recordLiteral records the extent of the table capture at i (its close
// entry at end) when it is a string literal or an interpolation.
func (p *parser) recordLiteral(i, end int) {
	if i+1 >= end {
		return
	}
	first := p.caps[i+1]
	if first.kind != capConst || first.aux != stringConstAux && first.aux != interpConstAux {
		return
	}
	p.spans = append(p.spans, litSpan{p.caps[i].start, p.caps[end].start, first.aux == interpConstAux})
}

// findComments returns the comments of input (the source up to its first
// NUL byte, what the grammar sees) given the literals of its parse.
func findComments(input string, spans []litSpan) []Comment {
	// outer spans first: a literal contains the interpolations it holds,
	// which contain literals in turn
	slices.SortFunc(spans, func(a, b litSpan) int {
		if c := cmp.Compare(a.start, b.start); c != 0 {
			return c
		}
		return cmp.Compare(b.end, a.end)
	})
	var comments []Comment
	var open []litSpan // the spans holding i, innermost last
	next := 0
	i := skipShebang(input)
	for i < len(input) {
		for len(open) > 0 && int(open[len(open)-1].end) <= i {
			open = open[:len(open)-1]
		}
		for next < len(spans) && int(spans[next].start) <= i {
			if int(spans[next].end) > i {
				open = append(open, spans[next])
			}
			next++
		}
		if len(open) > 0 && !open[len(open)-1].interp {
			// inside a literal: jump to the next span boundary
			j := int(open[len(open)-1].end)
			if next < len(spans) && int(spans[next].start) < j {
				j = int(spans[next].start)
			}
			i = max(j, i+1)
			continue
		}
		if input[i] != '-' || i+1 >= len(input) || input[i+1] != '-' {
			i++
			continue
		}
		end := i + 2
		for end < len(input) && input[end] != '\n' && input[end] != '\r' {
			end++
		}
		// Comment ends at a line break or the end of the input
		if end == len(input) || input[end] == '\n' || end+1 < len(input) && input[end+1] == '\n' {
			comments = append(comments, Comment{Pos: i + 1, Text: input[i:end]})
		}
		i = end
	}
	return comments
}

// skipShebang returns the offset after the shebang line that File reads
// after the white space at the start (Root, File, Shebang), or 0.
func skipShebang(input string) int {
	i := 0
	for i < len(input) && (input[i] == ' ' || input[i] == '\t' || input[i] == '\r' || input[i] == '\n') {
		i++
	}
	if i+1 >= len(input) || input[i] != '#' || input[i+1] != '!' {
		return 0
	}
	for i < len(input) && input[i] != '\n' && !(input[i] == '\r' && i+1 < len(input) && input[i+1] == '\n') {
		i++
	}
	return i
}
