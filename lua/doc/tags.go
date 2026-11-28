package doc

import "github.com/tarantool-contrib/go-moonscript/lua/ast"

// A Tag is a tag of a doc comment: one of the *...Tag types below. Its
// Base holds what every tag has: the tag word, the span and the
// description.
type Tag interface {
	Span() ast.Span
	Base() *TagBase
}

// TagBase is the part common to the tags. The span of a tag is from its
// word (after the "@") to its last token, without its description, as
// emmylua's tag nodes are; a tag that has an error ends at the last token
// read before it.
type TagBase struct {
	// Tag is the tag word as written: "param", "class", "since" for an
	// unknown tag; "[" for an attribute use, "<" for a call's generics.
	Tag     string
	TagSpan ast.Span
	// Desc is the description after the tag: the rest of its line and the
	// lines of text after it, up to the next tag; nil if none.
	Desc *Description
	// Err is the error that ended the tag, nil if none (it is in the
	// block's errors too). The fields of the tag after the error are zero.
	Err  *Error
	span ast.Span
}

func (t *TagBase) Span() ast.Span { return t.span }
func (t *TagBase) Base() *TagBase { return t }

// Flags are the attributes in parentheses of @class, @enum, @alias and
// @field: "(partial, exact)".
type Flags struct {
	Span  ast.Span
	Names []*Ident
}

// Has reports whether the flags hold a name.
func (f *Flags) Has(name string) bool {
	if f == nil {
		return false
	}
	for _, n := range f.Names {
		if n.Name == name {
			return true
		}
	}
	return false
}

// ClassTag is "@class [(flags)] Name[<T, ...>] [: Super, ...]", and
// "@interface" (Interface).
type ClassTag struct {
	TagBase
	Interface bool
	Flags     *Flags
	Name      *Ident
	Generics  []*GenericParam
	Supers    []Type
}

// EnumTag is "@enum [(flags)] Name [: BaseType]", with "---|" field lines.
type EnumTag struct {
	TagBase
	Flags    *Flags
	Name     *Ident
	BaseType Type
	Fields   []*EnumField
}

// EnumField is a "---| value # detail" line of an @enum: Value is a name,
// a string literal (with its quotes) or an integer, empty if none.
type EnumField struct {
	Span   ast.Span
	Value  string
	Detail string
}

// AliasTag is "@alias [(flags)] Name[<T, ...>] Type"; the type may be a
// MultiLineUnionType on the next lines.
type AliasTag struct {
	TagBase
	Flags    *Flags
	Name     *Ident
	Generics []*GenericParam
	Type     Type
}

// FieldKeyKind is the kind of the key of a @field.
type FieldKeyKind uint8

const (
	KeyName   FieldKeyKind = iota // name
	KeyString                     // ["name"]
	KeyInt                        // [1]
	KeyType                       // [K], an index signature
)

// FieldKey is the key of a @field: a name, a string or an integer in
// brackets (Text as written, a string with its quotes), or a type in
// brackets (Type).
type FieldKey struct {
	Kind FieldKeyKind
	Span ast.Span
	Text string
	Type Type
}

// FieldTag is "@field [(flags)] [visibility] key[?] Type".
type FieldTag struct {
	TagBase
	Flags      *Flags
	Visibility *Ident // "private", "protected", "public", "package"
	Key        *FieldKey
	Optional   bool
	Type       Type
}

// TypeTag is "@type T, ...".
type TypeTag struct {
	TagBase
	Types []Type
}

// ParamTag is "@param name[?] Type" and "@param ...[?] Type" (Vararg; Name
// is "...").
type ParamTag struct {
	TagBase
	Name     *Ident
	Vararg   bool
	Optional bool
	Type     Type
}

// ReturnItem is a return of a @return: its type and, LuaLS's way, a name
// after it.
type ReturnItem struct {
	Type Type
	Name *Ident
}

// ReturnTag is "@return T [name], ...". A word after a type is its name,
// as in emmylua: in "@return string The key" the name is "The".
type ReturnTag struct {
	TagBase
	Returns []*ReturnItem
}

// ReturnOverloadTag is "@return_overload T, ...".
type ReturnOverloadTag struct {
	TagBase
	Types []Type
}

// OpType is a type of @cast and @return_cast: "T", "+T", "-T", "+?",
// "-?". Op is 0, '+' or '-'; Type is nil for "+?" and "-?".
type OpType struct {
	Span ast.Span
	Op   byte
	Type Type
}

// ReturnCastTag is "@return_cast name T [else T]".
type ReturnCastTag struct {
	TagBase
	Name *Ident
	Type *OpType
	Else *OpType
}

// GenericTag is "@generic T, U: C, ...".
type GenericTag struct {
	TagBase
	Params []*GenericParam
}

// SeeTag is "@see anything".
type SeeTag struct {
	TagBase
	Content *Ident
}

// AsTag is "@as T", and the inline "--[[@as T]]".
type AsTag struct {
	TagBase
	Type Type
}

// OverloadTag is "@overload fun(...)...".
type OverloadTag struct {
	TagBase
	Func *FuncType
}

// CastTag is "@cast name[.field...] T, +T, -T, +?, -?"; Target is nil
// without a name.
type CastTag struct {
	TagBase
	Target []*Ident
	Types  []*OpType
}

// SourceTag is "@source path" and "@source "path"" (Path as written).
type SourceTag struct {
	TagBase
	Path *Ident
}

// SchemaTag is "@schema path".
type SchemaTag struct {
	TagBase
	Path *Ident
}

// DiagnosticTag is "@diagnostic action[: code, ...]": disable,
// disable-next-line, disable-line, enable, or any other name.
type DiagnosticTag struct {
	TagBase
	Action *Ident
	Codes  []*Ident
}

// Version is a version of @version: "5.1", "JIT", "> 5.1", "Lua 5.1",
// "<= 5.3". Op is "", ">", "<" (emmylua's lexer reads ">=" and "<=" but
// its grammar takes only ">" and "<").
type Version struct {
	Span   ast.Span
	Op     string
	Frame  string
	Number string
}

// VersionTag is "@version v, ...".
type VersionTag struct {
	TagBase
	Versions []*Version
}

// OperatorTag is "@operator name[(T, ...)] [: R]".
type OperatorTag struct {
	TagBase
	Name   *Ident
	Params []Type
	Return Type
}

// NameTag is a tag with one name: @mapping, @namespace, @using,
// @language, and @meta (whose name is optional, Name nil).
type NameTag struct {
	TagBase
	Name *Ident
}

// Attribute is an attribute of "---@[attr(args), ...]": a type (usually a
// name) and literal arguments as written.
type Attribute struct {
	Span ast.Span
	Type Type
	Args []*Ident
}

// AttributeTag is "---@[attr, attr(args)]".
type AttributeTag struct {
	TagBase
	Attrs []*Attribute
}

// CallGenericTag is the explicit generics of a call, "f--[[@<T, U>]](x)".
type CallGenericTag struct {
	TagBase
	Types []Type
}

// SimpleTag is a tag whose argument is its description: @deprecated,
// @nodiscard, @async, @readonly, @private, @protected, @public, @package,
// @internal, and any tag emmylua does not know (@vararg, @since), which
// is not an error (Unknown).
type SimpleTag struct {
	TagBase
	Unknown bool
}
