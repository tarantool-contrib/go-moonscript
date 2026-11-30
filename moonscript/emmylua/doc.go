package emmylua

// The annotation lines of a comment block, read by lua/doc as emmylua
// 0.25.1 reads them: a line's tag and, for the tags whose generated
// counterpart a written line replaces, its name (and, for @param and
// @field, whether it is optional and its type, which the constructor's
// overload repeats). The line itself is passed through as written; what
// lua/doc finds malformed is reported (Problems).

import (
	"strings"

	luaast "github.com/tarantool-contrib/go-moonscript/lua/ast"
	"github.com/tarantool-contrib/go-moonscript/lua/doc"
)

// docLine is an annotation line.
type docLine struct {
	// text is the line as written, from its "---"
	text string
	// tag is the tag without "@" ("param", "return", ...), "|" for a
	// "---|" continuation line, "" for a description line
	tag string
	// name: @param, @field, @class, @interface, @alias, @enum: the name
	name string
	// optional: @param, @field: a "?" after the name
	optional bool
	// typ: @param, @field, @type, @return: the (first) type expression as
	// written
	typ string
	// index is the line's index in its block
	index int
	// pos is the 0-based offset of the line's "---" in the source
	pos int
}

// isDocComment reports whether a comment (from its "--") is an annotation
// line: "---" but not "----" (emmylua's trivia, a ruler).
func isDocComment(text string) bool {
	return strings.HasPrefix(text, "---") && !strings.HasPrefix(text, "----")
}

// readLines parses the annotation lines of a block, whose "---" are at
// the offsets of lines[i].pos of src, with lua/doc, as emmylua reads
// them in the compiled Lua: those lines alone, one after the other. It
// fills each line's tag, name, optional and type and returns the errors.
func readLines(src string, lines []docLine) []*doc.Error {
	spans := make([]luaast.Span, len(lines))
	for i, l := range lines {
		spans[i] = luaast.Span{Start: l.pos, End: l.pos + len(l.text)}
	}
	b := doc.ParseBlock([]byte(src), spans)
	text := func(t doc.Type) string {
		if t == nil {
			return ""
		}
		s := t.Span()
		if s.Start < 0 || s.End > len(src) || s.Start > s.End {
			return ""
		}
		return src[s.Start:s.End]
	}
	at := func(off int) *docLine {
		for i := len(lines) - 1; i >= 0; i-- {
			if lines[i].pos <= off {
				return &lines[i]
			}
		}
		return nil
	}
	for i := range lines {
		if strings.HasPrefix(lines[i].text, "---|") {
			lines[i].tag = "|"
		}
	}
	for _, t := range b.Tags {
		base := t.Base()
		l := at(base.TagSpan.Start)
		if l == nil || l.tag == "|" {
			continue
		}
		l.tag = base.Tag
		switch t := t.(type) {
		case *doc.ParamTag:
			switch {
			case t.Vararg:
				l.name = "..."
			case t.Name != nil:
				l.name = t.Name.Name
			}
			l.optional, l.typ = t.Optional, text(t.Type)
		case *doc.FieldTag:
			// the key a member has: name, ["name"] and [1] by their
			// value, [K] by its type
			if k := t.Key; k != nil {
				switch k.Kind {
				case doc.KeyString:
					if len(k.Text) >= 2 {
						l.name = k.Text[1 : len(k.Text)-1]
					}
				case doc.KeyType:
					l.name = "[" + text(k.Type) + "]"
				default:
					l.name = k.Text
				}
			}
			l.optional, l.typ = t.Optional, text(t.Type)
		case *doc.ClassTag:
			if t.Name != nil {
				l.name = t.Name.Name
			}
		case *doc.AliasTag:
			if t.Name != nil {
				l.name = t.Name.Name
			}
		case *doc.EnumTag:
			if t.Name != nil {
				l.name = t.Name.Name
			}
		case *doc.TypeTag:
			if len(t.Types) > 0 {
				l.typ = text(t.Types[0])
			}
		case *doc.ReturnTag:
			if len(t.Returns) > 0 {
				l.typ = text(t.Returns[0].Type)
			}
		}
	}
	return b.Errors
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}
