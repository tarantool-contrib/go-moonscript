package emmylua

// Comment blocks and their binding to the tree, by EmmyLua's rule: the
// comments that fill consecutive lines on their own make a block (a blank
// line or a line of code ends it), and a block belongs to the statement,
// class member or table field that starts on the line right after it.

import (
	"sort"

	"github.com/tarantool-contrib/go-moonscript/lua/doc"
	"github.com/tarantool-contrib/go-moonscript/moonscript/ast"
	"github.com/tarantool-contrib/go-moonscript/moonscript/parse"
)

// block is a comment block with its annotation lines ("---"): the other
// comments of the block are not passed on.
type block struct {
	first, last int // lines, 1-based
	lines       []docLine
	// errs are lua/doc's errors of the lines
	errs []*doc.Error
}

// has reports whether the block has a line with the tag.
func (b *block) has(tag string) bool {
	if b == nil {
		return false
	}
	for _, l := range b.lines {
		if l.tag == tag {
			return true
		}
	}
	return false
}

// find returns the first line with the tag (and the name, unless "").
func (b *block) find(tag, name string) *docLine {
	if b == nil {
		return nil
	}
	for i := range b.lines {
		if l := &b.lines[i]; l.tag == tag && (name == "" || l.name == name) {
			return l
		}
	}
	return nil
}

// definesTypes reports whether the block declares a type (@class, @alias,
// @enum).
func (b *block) definesTypes() bool {
	return b.has("class") || b.has("alias") || b.has("enum") || b.has("interface")
}

// source is the text of a module with its line index and comments.
type source struct {
	text     string
	starts   []int // 0-based offsets of the line starts
	comments []parse.Comment
}

func newSource(text string, comments []parse.Comment) *source {
	s := &source{text: text, starts: []int{0}, comments: comments}
	for i := 0; i < len(text); i++ {
		if text[i] == '\n' {
			s.starts = append(s.starts, i+1)
		}
	}
	return s
}

// line returns the 1-based line of the 0-based offset off.
func (s *source) line(off int) int {
	return sort.Search(len(s.starts), func(i int) bool { return s.starts[i] > off })
}

// blocks returns the comment blocks of the source that have annotation
// lines.
func (s *source) blocks() []*block {
	var out []*block
	var cur *block
	for _, c := range s.comments {
		off := c.Pos - 1
		ln := s.line(off)
		own := true
		for i := s.starts[ln-1]; i < off; i++ {
			if s.text[i] != ' ' && s.text[i] != '\t' {
				own = false
				break
			}
		}
		if !own {
			cur = nil
			continue
		}
		if cur == nil || ln != cur.last+1 {
			cur = &block{first: ln}
			out = append(out, cur)
		}
		cur.last = ln
		if isDocComment(c.Text) {
			cur.lines = append(cur.lines, docLine{text: c.Text, index: len(cur.lines), pos: off})
		}
	}
	kept := out[:0]
	for _, b := range out {
		if len(b.lines) > 0 {
			b.errs = readLines(s.text, b.lines)
			kept = append(kept, b)
		}
	}
	return kept
}

// binder computes the lines the bindable nodes start on.
type binder struct {
	src    *source
	byLine map[int]any // line -> the outermost node starting there
}

// bind returns the blocks bound to nodes (by node: a statement, or a
// class member or table field tuple) and the blocks bound to none.
func bind(src *source, tree *ast.Node) (bound map[any]*block, free []*block) {
	b := &binder{src: src, byLine: map[int]any{}}
	for _, stm := range tree.Items {
		b.walk(stm)
	}
	bound = map[any]*block{}
	for _, bl := range src.blocks() {
		if n, ok := b.byLine[bl.last+1]; ok {
			bound[n] = bl
		} else {
			free = append(free, bl)
		}
	}
	return bound, free
}

func (b *binder) add(off int, n any) {
	if off < 0 {
		return
	}
	ln := b.src.line(off)
	if _, ok := b.byLine[ln]; !ok {
		b.byLine[ln] = n
	}
}

// statementKinds are the nodes with a position that start a line as a
// statement does.
var statementKinds = map[string]bool{
	"assign": true, "export": true, "class": true, "declare_with_shadows": true, "declare_glob": true,
	"return": true, "import": true, "if": true, "unless": true, "while": true, "for": true,
	"foreach": true, "switch": true, "with": true, "do": true, "chain": true, "update": true,
	"fndef": true, "ref": true, "self": true, "string": true, "table": true,
}

func (b *binder) walk(v any) {
	n, ok := v.(*ast.Node)
	if !ok || n == nil {
		return
	}
	if n.Pos > 0 && statementKinds[n.Kind()] {
		b.add(n.Pos-1, n)
	}
	switch n.Kind() {
	case "table":
		if items, ok := n.At(2).(*ast.Node); ok {
			for _, it := range items.Items {
				if t, ok := it.(*ast.Node); ok && t.Kind() == "" {
					b.add(b.tupleStart(t), t)
				}
			}
		}
	case "class":
		if body, ok := n.At(4).(*ast.Node); ok {
			for _, it := range body.Items {
				item, ok := it.(*ast.Node)
				if !ok || item.Kind() != "props" {
					continue
				}
				for _, tp := range item.Rest(2) {
					if t, ok := tp.(*ast.Node); ok {
						b.add(b.tupleStart(t), t)
					}
				}
			}
		}
	}
	for _, it := range n.Items {
		b.walk(it)
	}
}

// tupleStart returns the offset of the line a key/value tuple of a table
// or class body starts on (an offset on that line), -1 when unknown.
func (b *binder) tupleStart(t *ast.Node) int {
	if t.Len() == 1 {
		return b.valueStart(t.At(1))
	}
	key, val := t.At(1), t.At(2)
	if k, ok := key.(*ast.Node); ok && k.Kind() == "key_literal" {
		if r, ok := val.(*ast.Node); ok && r.Kind() == "ref" && r.At(2) == k.At(2) && r.Pos > 1 {
			// :name, the shorthand: the position after the name, or
			// name: name
			if c := b.colonBefore(r.Pos - 1); c >= 0 {
				return c
			}
			return r.Pos - 2
		}
	}
	start := b.valueStart(val)
	if start < 0 {
		return -1
	}
	if c := b.colonBefore(start); c >= 0 {
		return c
	}
	return start
}

// valueStart returns an offset between the ":" of a tuple and the start
// of its value, -1 when unknown.
func (b *binder) valueStart(v any) int {
	n, ok := v.(*ast.Node)
	if !ok || n == nil {
		return -1
	}
	if n.Pos > 0 {
		return n.Pos - 1
	}
	if n.Kind() == "table" {
		// a table block: its first line
		if items, ok := n.At(2).(*ast.Node); ok && items.Len() > 0 {
			if t, ok := items.At(1).(*ast.Node); ok {
				if s := b.tupleStart(t); s >= 0 {
					return b.src.starts[b.src.line(s)-1]
				}
			}
		}
		return -1
	}
	for _, it := range n.Items {
		if s := b.valueStart(it); s >= 0 {
			return s
		}
	}
	return -1
}

// colonBefore returns the offset of the ":" before off, over white space,
// line breaks and comments, or -1.
func (b *binder) colonBefore(off int) int {
	text := b.src.text
	i := off - 1
	for i >= 0 {
		switch text[i] {
		case ' ', '\t', '\r', '\n':
			i--
			continue
		case ':':
			return i
		}
		if c := b.commentAt(i); c != nil {
			i = c.Pos - 2
			continue
		}
		return -1
	}
	return -1
}

func (b *binder) commentAt(off int) *parse.Comment {
	cs := b.src.comments
	k := sort.Search(len(cs), func(i int) bool { return cs[i].End()-1 > off })
	if k < len(cs) && cs[k].Pos-1 <= off {
		return &cs[k]
	}
	return nil
}
