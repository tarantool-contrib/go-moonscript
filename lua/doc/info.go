package doc

import (
	"sort"
	"sync"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
)

// ErrorKind tells the two kinds of errors of emmylua's doc parser, which
// its checker reports under two codes.
type ErrorKind uint8

const (
	// SyntaxError is a token the grammar expected and did not find
	// ("expected TkRightParen, but get TkColon"), and a bad escape in a
	// string literal type: emmylua's code "syntax-error".
	SyntaxError ErrorKind = iota
	// DocSyntaxError is an error of the doc grammar ("expect type",
	// "binary operator not followed by type"): emmylua's code
	// "doc-syntax-error".
	DocSyntaxError
)

func (k ErrorKind) String() string {
	if k == DocSyntaxError {
		return "doc-syntax-error"
	}
	return "syntax-error"
}

// Error is an error in a doc comment. Message is emmylua's (its token
// names included); Span is where emmylua reports it, empty at the end of a
// comment.
type Error struct {
	Span    ast.Span
	Message string
	Kind    ErrorKind
}

func (e *Error) Error() string { return e.Kind.String() + ": " + e.Message }

// Block is a doc comment: a group of comments (see the package
// documentation) and what they hold.
type Block struct {
	// Span is from the start of the first comment to the end of the last.
	Span ast.Span
	// Comments are the spans of the comments, in order.
	Comments []ast.Span
	// Tags are the tags, in order; Descs the descriptions outside tags
	// (lines of text, long comments), in order.
	Tags  []Tag
	Descs []*Description
	// Errors are the errors of the tags, in the order emmylua finds them.
	Errors []*Error
	// Owner is the node the block documents, nil if none; Inline tells it
	// was found by the inline rule (the block is after it on its line, or
	// after a token of it), not the attached one (the block is right
	// above it).
	Owner  ast.Element
	Inline bool
	// AsExpr is, for a block with an @as tag, the expression the cast
	// applies to: the innermost expression of the token before the block.
	AsExpr ast.Expr

	desc *Description
}

// Description returns the description of the block as emmylua takes it
// (LuaComment.get_description): its first description, if no tag other
// than @private, @protected, @public, @package, @internal, @version and
// @nodiscard comes before it; such a tag's own description counts.
func (b *Block) Description() *Description { return b.desc }

func (b *Block) setDescription() {
	ti, di := 0, 0
	for ti < len(b.Tags) || di < len(b.Descs) {
		if di < len(b.Descs) && (ti == len(b.Tags) || b.Descs[di].Span.Start < b.Tags[ti].Span().Start) {
			b.desc = b.Descs[di]
			return
		}
		t := b.Tags[ti]
		ti++
		switch t.Base().Tag {
		case "private", "protected", "public", "package", "internal", "version", "nodiscard":
			if t.Base().Desc != nil {
				b.desc = t.Base().Desc
				return
			}
			continue
		}
		return
	}
}

// Info is what Parse finds in a chunk.
type Info struct {
	// Blocks are the doc comments of the chunk in source order: every
	// group of comments, also those that hold only text.
	Blocks []*Block
	// Errors are the errors of all blocks, in order.
	Errors []*Error

	once   sync.Once
	byNode map[ast.Element][]*Block
}

// Of returns the blocks that document a node, in source order: the one
// above it and the one after it on its line (emmylua's get_comments
// finds those two).
func (i *Info) Of(n ast.Element) []*Block {
	i.once.Do(func() {
		i.byNode = map[ast.Element][]*Block{}
		for _, b := range i.Blocks {
			if b.Owner != nil {
				i.byNode[b.Owner] = append(i.byNode[b.Owner], b)
			}
		}
	})
	return i.byNode[n]
}

// At returns the block whose span holds the offset, nil if none.
func (i *Info) At(offset int) *Block {
	k := sort.Search(len(i.Blocks), func(k int) bool { return i.Blocks[k].Span.End > offset })
	if k < len(i.Blocks) && i.Blocks[k].Span.Start <= offset {
		return i.Blocks[k]
	}
	return nil
}

// Parse reads the doc comments of a chunk: it groups its comments into
// blocks, parses each and binds it to the node it documents. The chunk
// needs its tokens (parse.Options.Tokens); a chunk without them has no
// blocks. The chunk is not modified.
func Parse(chunk *ast.Chunk) *Info {
	info := &Info{}
	if chunk == nil || chunk.Lines == nil || len(chunk.Tokens) == 0 {
		return info
	}
	return parseInfo(chunk, chunk.Lines.Source(), chunk.Tokens)
}

// ParseTokens reads the doc comments of a source from its tokens, as
// parse.Tokenize returns them, for a source the parser refuses (an
// editor's buffer, a test fixture of incomplete code): Parse without a
// tree, whose blocks have no Owner and no AsExpr.
func ParseTokens(src []byte, tokens ast.Tokens) *Info {
	return parseInfo(nil, src, tokens)
}

func parseInfo(chunk *ast.Chunk, src []byte, toks ast.Tokens) *Info {
	info := &Info{}
	var tree *cnode
	for _, g := range groupComments(toks) {
		if toks[g[1]-1].Span().End > len(src) {
			break
		}
		b := parseGroup(src, toks[g[0]:g[1]])
		if chunk != nil {
			if tree == nil {
				tree = buildTree(chunk, src, toks)
			}
			bind(b, tree, toks, g[0], g[1]-1, src)
		}
		info.Blocks = append(info.Blocks, b)
		info.Errors = append(info.Errors, b.Errors...)
	}
	return info
}

// ParseBlock parses one doc comment made of comments of src, given by
// their spans, in order, from their "--": what is between two of them
// must be white space and line breaks. It is how a front end other than
// the Lua parser's (MoonScript's) reads its comments; the block has no
// Owner.
func ParseBlock(src []byte, comments []ast.Span) *Block {
	var toks []otok
	for i, c := range comments {
		if c.Start < 0 || c.End > len(src) || c.Start >= c.End {
			continue
		}
		if i > 0 {
			toks = appendGap(toks, src, comments[i-1].End, c.Start)
		}
		toks = append(toks, otok{commentKind(src, c), c.Start, c.End})
	}
	return parseTokens(src, toks)
}

// appendGap appends the tokens of the white space between two comments.
func appendGap(toks []otok, src []byte, from, to int) []otok {
	for i := from; i < to; {
		switch src[i] {
		case '\n', '\r':
			n := 1
			if i+1 < to && (src[i+1] == '\n' || src[i+1] == '\r') && src[i+1] != src[i] {
				n = 2
			}
			toks = append(toks, otok{tkEndOfLine, i, i + n})
			i += n
		default:
			j := i
			for j < to && src[j] != '\n' && src[j] != '\r' {
				j++
			}
			toks = append(toks, otok{tkWhitespace, i, j})
			i = j
		}
	}
	return toks
}

// ParseType parses a type expression, as a @type tag reads it. The spans
// are offsets in s. Text after the type is an error.
func ParseType(s string) (Type, []*Error) {
	src := []byte(s)
	p := &parser{src: src}
	if len(src) > 0 {
		p.toks = []otok{{tkShortComment, 0, len(src)}}
	}
	p.lx.state = stNormal
	p.bump()
	t, err := p.parseType()
	if err != nil {
		p.errs = append(p.errs, err)
	} else if p.cur != tkEOF {
		p.errs = append(p.errs, &Error{Span: p.curSpan(), Message: "unexpected " + p.cur.String() + " after the type", Kind: DocSyntaxError})
	}
	p.checkTokens()
	return t, p.errs
}

func commentKind(src []byte, c ast.Span) tk {
	if c.End-c.Start >= 4 && ast.LongBracketLevel(src[c.Start+2:c.End]) >= 0 {
		return tkLongComment
	}
	return tkShortComment
}

// groupComments groups the comments of the tokens as emmylua's parser
// does (parse_trivia_tokens): the comments of a run of trivia that are
// on consecutive lines, a blank line ending a group, and a comment after
// code on its line a group of its own. It returns the [start, end)
// indices of each group's tokens, without the white space and the line
// breaks after its last comment.
func groupComments(toks ast.Tokens) [][2]int {
	var groups [][2]int
	start, n := -1, 0 // the group's first token, its token count
	flush := func(end int) {
		for end > start && toks[end-1].Kind != ast.TokenComment {
			end--
		}
		groups = append(groups, [2]int{start, end})
		start, n = -1, 0
	}
	lines := 0
	for i, t := range toks {
		switch t.Kind {
		case ast.TokenComment:
			lines = 0
			if start < 0 {
				start = i
			}
			n++
		case ast.TokenNewline:
			lines++
			if start >= 0 {
				n++
			}
			if lines > 1 && start >= 0 {
				flush(i + 1)
			} else if n == 2 && i >= 2 && inlineComment(toks, i-2) {
				flush(i + 1)
			}
		case ast.TokenWhitespace, ast.TokenHeader:
			if start >= 0 {
				n++
			}
		default:
			if start >= 0 {
				flush(i)
			}
			lines = 0
		}
	}
	if start >= 0 {
		flush(len(toks))
	}
	return groups
}

// inlineComment reports whether code comes before the token after j on
// its line.
func inlineComment(toks ast.Tokens, j int) bool {
	for ; j >= 0; j-- {
		switch toks[j].Kind {
		case ast.TokenNewline:
			return false
		case ast.TokenWhitespace:
			continue
		}
		return true
	}
	return false
}

func parseGroup(src []byte, group ast.Tokens) *Block {
	toks := make([]otok, len(group))
	for i, t := range group {
		s := t.Span()
		switch t.Kind {
		case ast.TokenComment:
			toks[i] = otok{commentKind(src, s), s.Start, s.End}
		case ast.TokenNewline:
			toks[i] = otok{tkEndOfLine, s.Start, s.End}
		case ast.TokenHeader:
			toks[i] = otok{tkShebang, s.Start, s.End}
		default:
			toks[i] = otok{tkWhitespace, s.Start, s.End}
		}
	}
	return parseTokens(src, toks)
}

func parseTokens(src []byte, toks []otok) *Block {
	b := &Block{}
	for _, t := range toks {
		if t.kind == tkShortComment || t.kind == tkLongComment {
			b.Comments = append(b.Comments, ast.Span{Start: t.start, End: t.end})
		}
	}
	if len(b.Comments) > 0 {
		b.Span = ast.Span{Start: b.Comments[0].Start, End: b.Comments[len(b.Comments)-1].End}
	}
	p := newParser(src, toks)
	p.parseComment(b)
	p.checkTokens()
	b.Errors = p.errs
	b.setDescription()
	return b
}
