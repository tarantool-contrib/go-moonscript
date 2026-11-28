package doc

import (
	"sort"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
)

// Binding a block to a node follows emmylua's LuaComment.get_owner
// (crates/emmylua_parser/src/syntax/node/doc/mod.rs) on emmylua's tree,
// where a comment group is a child of the innermost node with a token
// before it and one after it, or of the block it is in (a block takes the
// trivia after its opening token and before its closing one). The tree
// here is a cnode per element of the syntax tree and per block, with the
// extent the corresponding emmylua node would have.

type cnode struct {
	elem       ast.Element // nil for a block
	start, end int         // the extent: a block's is between the tokens around it
	kids       []*cnode    // in source order, disjoint
}

func (n *cnode) isBlock() bool { return n.elem == nil }

type treeBuilder struct {
	src  []byte
	toks ast.Tokens
}

func buildTree(chunk *ast.Chunk, src []byte, toks ast.Tokens) *cnode {
	b := &treeBuilder{src: src, toks: toks}
	root := &cnode{start: 0, end: len(src)}
	root.kids = b.stmts(chunk.Stmts)
	return root
}

// region returns the block of the statements with the span: from the end
// of the token before it to the start of the token after it.
func (b *treeBuilder) region(s ast.Span, stmts []ast.Stmt) *cnode {
	first, _ := b.toks.Range(ast.Span{Start: s.Start, End: s.Start})
	start := 0
	for j := first - 1; j >= 0; j-- {
		if !b.toks[j].Kind.IsTrivia() {
			start = b.toks[j].Span().End
			break
		}
	}
	end := len(b.src)
	k, _ := b.toks.Range(ast.Span{Start: s.End, End: s.End})
	for ; k < len(b.toks); k++ {
		if !b.toks[k].Kind.IsTrivia() {
			end = b.toks[k].Span().Start
			break
		}
	}
	if end < start {
		end = start
	}
	return &cnode{start: start, end: end, kids: b.stmts(stmts)}
}

func (b *treeBuilder) stmts(stmts []ast.Stmt) []*cnode {
	var kids []*cnode
	for _, s := range stmts {
		if s != nil {
			kids = append(kids, b.node(s))
		}
	}
	return kids
}

func (b *treeBuilder) node(e ast.Element) *cnode {
	s := e.Span()
	if x, ok := e.(interface{ OuterSpan() ast.Span }); ok {
		s = x.OuterSpan()
	}
	n := &cnode{elem: e, start: s.Start, end: s.End}
	add := func(e ast.Element) {
		if e != nil && !isNilElement(e) {
			n.kids = append(n.kids, b.node(e))
		}
	}
	exprs := func(es []ast.Expr) {
		for _, x := range es {
			add(x)
		}
	}
	switch e := e.(type) {
	case *ast.AssignStmt:
		exprs(e.Lhs)
		exprs(e.Rhs)
	case *ast.LocalAssignStmt:
		exprs(e.Exprs)
	case *ast.FuncCallStmt:
		add(e.Expr)
	case *ast.DoBlockStmt:
		n.kids = append(n.kids, b.region(e.StmtsSpan, e.Stmts))
	case *ast.WhileStmt:
		add(e.Condition)
		n.kids = append(n.kids, b.region(e.StmtsSpan, e.Stmts))
	case *ast.RepeatStmt:
		n.kids = append(n.kids, b.region(e.StmtsSpan, e.Stmts))
		add(e.Condition)
	case *ast.IfStmt:
		add(e.Condition)
		n.kids = append(n.kids, b.region(e.ThenSpan, e.Then))
		if len(e.Else) == 1 && e.ElseSpan == e.Else[0].Span() {
			if _, ok := e.Else[0].(*ast.IfStmt); ok { // elseif
				add(e.Else[0])
				break
			}
		}
		if e.ElseSpan != (ast.Span{}) || len(e.Else) > 0 {
			n.kids = append(n.kids, b.region(e.ElseSpan, e.Else))
		}
	case *ast.NumberForStmt:
		add(e.Init)
		add(e.Limit)
		add(e.Step)
		n.kids = append(n.kids, b.region(e.StmtsSpan, e.Stmts))
	case *ast.GenericForStmt:
		exprs(e.Exprs)
		n.kids = append(n.kids, b.region(e.StmtsSpan, e.Stmts))
	case *ast.FuncDefStmt:
		if e.Name != nil {
			add(e.Name)
		}
		if e.Func != nil {
			add(e.Func)
		}
	case *ast.ReturnStmt:
		exprs(e.Exprs)
	case *ast.AttrGetExpr:
		add(e.Object)
		add(e.Key)
	case *ast.TableExpr:
		for _, f := range e.Fields {
			if f != nil {
				add(f)
			}
		}
	case *ast.Field:
		add(e.Key)
		add(e.Value)
	case *ast.FuncCallExpr:
		add(e.Func)
		add(e.Receiver)
		exprs(e.Args)
	case *ast.LogicalOpExpr:
		add(e.Lhs)
		add(e.Rhs)
	case *ast.RelationalOpExpr:
		add(e.Lhs)
		add(e.Rhs)
	case *ast.StringConcatOpExpr:
		add(e.Lhs)
		add(e.Rhs)
	case *ast.ArithmeticOpExpr:
		add(e.Lhs)
		add(e.Rhs)
	case *ast.UnaryMinusOpExpr:
		add(e.Expr)
	case *ast.UnaryNotOpExpr:
		add(e.Expr)
	case *ast.UnaryLenOpExpr:
		add(e.Expr)
	case *ast.FunctionExpr:
		if e.ParList != nil {
			add(e.ParList)
		}
		n.kids = append(n.kids, b.region(e.StmtsSpan, e.Stmts))
	case *ast.FuncName:
		add(e.Func)
		add(e.Receiver)
	}
	sort.SliceStable(n.kids, func(i, j int) bool { return n.kids[i].start < n.kids[j].start })
	for _, k := range n.kids {
		n.start = min(n.start, k.start)
		n.end = max(n.end, k.end)
	}
	return n
}

// isNilElement tells an interface holding a nil pointer.
func isNilElement(e ast.Element) bool {
	switch e := e.(type) {
	case *ast.FuncName:
		return e == nil
	case *ast.ParList:
		return e == nil
	case *ast.FunctionExpr:
		return e == nil
	case *ast.Field:
		return e == nil
	}
	return false
}

// container returns the innermost node holding [start, end), and the path
// to it from the root.
func (n *cnode) container(start, end int, path []*cnode) []*cnode {
	path = append(path, n)
	for {
		k := sort.Search(len(n.kids), func(i int) bool { return n.kids[i].start > start }) - 1
		if k < 0 || end > n.kids[k].end {
			return path
		}
		n = n.kids[k]
		path = append(path, n)
	}
}

// kidEndingAt returns the kid of n that ends at the offset, nil if none.
func (n *cnode) kidEndingAt(off int) *cnode {
	k := sort.Search(len(n.kids), func(i int) bool { return n.kids[i].end >= off })
	if k < len(n.kids) && n.kids[k].end == off {
		return n.kids[k]
	}
	return nil
}

// kidStartingAt returns the kid of n that starts at the offset, nil if
// none.
func (n *cnode) kidStartingAt(off int) *cnode {
	k := sort.Search(len(n.kids), func(i int) bool { return n.kids[i].start >= off })
	if k < len(n.kids) && n.kids[k].start == off {
		return n.kids[k]
	}
	return nil
}

// bind finds the owner of a block whose comments are toks[first..last],
// and the target of its @as tag.
func bind(blk *Block, root *cnode, toks ast.Tokens, first, last int, src []byte) {
	path := root.container(blk.Span.Start, blk.Span.End, nil)
	c := path[len(path)-1]
	if o := inlineOwner(c, toks, first); o != nil {
		blk.Owner, blk.Inline = o, true
	} else {
		blk.Owner = attachedOwner(c, toks, last)
	}
	for _, t := range blk.Tags {
		if _, ok := t.(*AsTag); ok {
			blk.AsExpr = asTarget(root, toks, first, src)
			break
		}
	}
}

// inlineOwner is find_inline_node: the node before the block on its line,
// over white space, "," and ";"; the container itself if a token of its
// own comes first.
func inlineOwner(c *cnode, toks ast.Tokens, first int) ast.Element {
	for j := first - 1; j >= 0; j-- {
		t := toks[j]
		switch t.Kind {
		case ast.TokenWhitespace, ast.TokenComma, ast.TokenSemicolon:
			if c.isBlock() && t.Span().End <= c.start {
				return nil
			}
			continue
		case ast.TokenNewline, ast.TokenComment, ast.TokenHeader:
			return nil
		}
		if c.isBlock() && t.Span().End <= c.start {
			return nil
		}
		if k := c.kidEndingAt(t.Span().End); k != nil {
			return k.elem
		}
		return c.elem
	}
	return nil
}

// attachedOwner is find_attached_node: the node after the block, with at
// most one line break between them.
func attachedOwner(c *cnode, toks ast.Tokens, last int) ast.Element {
	newline := false
	for j := last + 1; j < len(toks); j++ {
		t := toks[j]
		switch t.Kind {
		case ast.TokenWhitespace:
			continue
		case ast.TokenNewline:
			if newline {
				return nil
			}
			newline = true
			continue
		case ast.TokenComment, ast.TokenEOF, ast.TokenHeader:
			return nil
		}
		if c.isBlock() && t.Span().Start >= c.end {
			return nil
		}
		if k := c.kidStartingAt(t.Span().Start); k != nil {
			return k.elem
		}
		return c.elem
	}
	return nil
}

// asTarget is analyze_as: the innermost expression holding the token
// before the block (over one white space token), none if a block comes
// first. A name used as a string (the "b" of "a.b", of "{b = 1}") is no
// expression of its own there.
func asTarget(root *cnode, toks ast.Tokens, first int, src []byte) ast.Expr {
	j := first - 1
	if j >= 0 && toks[j].Kind == ast.TokenWhitespace {
		j--
	}
	if j < 0 {
		return nil
	}
	s := toks[j].Span()
	path := root.container(s.Start, s.End, nil)
	for i := len(path) - 1; i >= 0; i-- {
		n := path[i]
		if n.isBlock() {
			return nil
		}
		x, ok := n.elem.(ast.Expr)
		if !ok {
			continue
		}
		if str, ok := x.(*ast.StringExpr); ok && isNameKey(str, src) {
			continue
		}
		return x
	}
	return nil
}

// isNameKey tells a StringExpr that is a name, not a string literal.
func isNameKey(s *ast.StringExpr, src []byte) bool {
	sp := s.Span()
	if sp.Start >= sp.End || sp.End > len(src) {
		return false
	}
	switch src[sp.Start] {
	case '"', '\'', '[':
		return false
	}
	return true
}
