package doc

import "github.com/tarantool-contrib/go-moonscript/lua/ast"

// A Type is a type expression: one of the *...Type nodes below. Its span
// is that of its first token to its last one, as emmylua's nodes are:
// the parentheses around a type are no node (as in emmylua), and are not
// in the span of the type they enclose nor of a type built on it ("(A|B)[]"
// is an ArrayType spanning "A|B)[]").
type Type interface {
	Span() ast.Span
	typeNode()
}

type typeBase struct{ span ast.Span }

// Span returns the span of the type in the source.
func (t *typeBase) Span() ast.Span { return t.span }
func (t *typeBase) typeNode()      {}

// NameType is a type name: "string", "box.space", "ffi.cdata*",
// "need-check-nil" (a name may hold ".", "-" and "*", as emmylua's lexer
// reads them).
type NameType struct {
	typeBase
	Name string
}

// VarargNameType is "...T", LuaLS's spelling of a variadic name.
type VarargNameType struct {
	typeBase
	Name *NameType
}

// LiteralKind is the kind of a literal type.
type LiteralKind uint8

const (
	LitString LiteralKind = iota // "x" or 'x', Value with its quotes
	LitInt                       // 42 (decimal digits only)
	LitTrue                      // true
	LitFalse                     // false
	LitNil                       // the "?" of "A | ?", which emmylua reads as nil
)

// LiteralType is a literal type: a string, an integer, true or false.
// Value is its text as written; a string's has its quotes (an unclosed
// string runs to the end of the line, as emmylua reads it).
type LiteralType struct {
	typeBase
	Kind  LiteralKind
	Value string
}

// TemplateType is a string template type: "`T`", "prefix.`T`".
type TemplateType struct {
	typeBase
	Text string
}

// NullableType is "T?".
type NullableType struct {
	typeBase
	Elem Type
}

// ArrayType is "T[]".
type ArrayType struct {
	typeBase
	Elem Type
}

// IndexType is "T[K]": K a string or an integer literal, a name, or a
// type starting with one ("T[K|L]").
type IndexType struct {
	typeBase
	Elem  Type
	Index Type
}

// GenericType is "Name<A, B>", "table<K, V>" among them; Base is a
// *NameType (or a *VarargNameType).
type GenericType struct {
	typeBase
	Base Type
	Args []Type
}

// BinaryOp is the operator of a BinaryType.
type BinaryOp uint8

const (
	OpUnion        BinaryOp = iota + 1 // A | B
	OpIntersection                     // A & B
	OpIn                               // A in B
	OpExtends                          // A extends B (of a ConditionalType)
	OpAdd                              // A + B
	OpSub                              // A - B
)

var binaryOpText = [...]string{OpUnion: "|", OpIntersection: "&", OpIn: "in", OpExtends: "extends", OpAdd: "+", OpSub: "-"}

func (op BinaryOp) String() string {
	if int(op) < len(binaryOpText) {
		return binaryOpText[op]
	}
	return "?"
}

// BinaryType is "A | B", "A & B", "A in B", "A + B", "A - B", and the
// condition "A extends B" of a ConditionalType. The operators bind as in
// emmylua: "-" and "+" tighter than "in", "in" than "&", "&" than "|";
// all left-associative.
type BinaryType struct {
	typeBase
	Op          BinaryOp
	Left, Right Type
}

// UnaryOp is the operator of a UnaryType.
type UnaryOp uint8

const (
	OpKeyof UnaryOp = iota + 1 // keyof T
	OpNeg                      // -T (a negative integer literal type)
)

// UnaryType is "keyof T" or "-T".
type UnaryType struct {
	typeBase
	Op   UnaryOp
	Elem Type
}

// ConditionalType is "C extends T and A or B" (TypeScript's
// "C extends T ? A : B"); Cond is the BinaryType with OpExtends.
type ConditionalType struct {
	typeBase
	Cond        *BinaryType
	True, False Type
}

// VariadicType is "T...".
type VariadicType struct {
	typeBase
	Elem Type
}

// InferType is "infer T", in the condition of a ConditionalType.
type InferType struct {
	typeBase
	Name *Ident
}

// FuncType is "fun(a: T, b?: U, ...: V): R", "async fun", "fun<T>(x: T): T",
// and "new fun(...)" (New). HasReturns tells a ":" with its returns, which
// may be in parentheses ("fun(): (A, B)", ParenReturns).
type FuncType struct {
	typeBase
	Async        string // "async", "sync" or ""
	New          bool   // "new fun(...)", a constructor
	Generics     []*GenericParam
	Params       []*FuncParam
	HasReturns   bool
	ParenReturns bool
	Returns      []*FuncReturn
}

// FuncParam is a parameter of a FuncType: "a: T", "a?: T", "...: T", or a
// name without a type ("self", "a"), Type nil.
type FuncParam struct {
	Span     ast.Span
	Name     string // "..." for the vararg
	Vararg   bool
	Optional bool
	Type     Type
}

// FuncReturn is a return of a FuncType: "T", "name: T" (Name set) or
// "..." (Vararg, Type nil).
type FuncReturn struct {
	Span   ast.Span
	Name   string
	Vararg bool
	Type   Type
}

// ObjectType is a table literal type, "{a: T, b?: U, [K]: V, [1]: W}".
type ObjectType struct {
	typeBase
	Fields []*ObjectField
}

// ObjectField is a field of an ObjectType: a name (Name), or a key in
// brackets (Key: a literal type for "[1]" and `["k"]`, or any type).
// Type is nil for a field without ": T".
type ObjectField struct {
	Span     ast.Span
	Name     string
	Key      Type
	Optional bool
	Type     Type
}

// MappedType is "{ [P in K]: V }" with its modifiers: "readonly",
// "+readonly", "-readonly" before the key, "?", "+?", "-?" after it, and
// "as N" in it.
type MappedType struct {
	typeBase
	Readonly string // "", "readonly", "+readonly", "-readonly"
	Param    *Ident
	In       Type
	As       Type
	Optional string // "", "?", "+?", "-?"
	Value    Type
}

// TupleType is "[A, B]".
type TupleType struct {
	typeBase
	Elems []Type
}

// MultiLineUnionType is a union written as "---|" lines:
//
//	---@alias Mode
//	---| "r" # read
//	---| "w" # write
type MultiLineUnionType struct {
	typeBase
	Items []*UnionItem
}

// UnionItem is a "---|" line of a MultiLineUnionType: its type and its
// description ("# read").
type UnionItem struct {
	Span ast.Span
	Type Type
	Desc *Description
}

// GenericParam is a generic parameter: "T", "T: C", "T extends C",
// "T = D", "const T", "T...".
type GenericParam struct {
	Span       ast.Span
	Const      bool
	Name       *Ident
	Variadic   bool
	Constraint Type
	Default    Type
}

// Ident is a name in a tag (a class name, a parameter name, a diagnostic
// code) with its span.
type Ident struct {
	Span ast.Span
	Name string
}

// Description is the text of a description: the free text of a comment
// block, the text after a tag on its line and the lines after it, the "#"
// description of a "---|" line. Text is emmylua's description text: the
// text of each line, a line break between lines, and the spaces after a
// line's "---" (a tab as 4).
type Description struct {
	Span ast.Span
	Text string
}
