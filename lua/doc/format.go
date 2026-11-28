package doc

import (
	"fmt"
	"strings"
)

// FormatType prints a type in the annotation syntax, with parentheses
// around every operand that is not a name, a literal or a bracketed type,
// so that the structure shows: "A|B?" prints as "(A | B)?", "A|B&C" as
// "A | (B & C)". Parsing the result gives the same tree.
func FormatType(t Type) string {
	var sb strings.Builder
	formatType(&sb, t)
	return sb.String()
}

// atomic tells a type printed without parentheses as an operand.
func atomic(t Type) bool {
	switch t.(type) {
	case *NameType, *VarargNameType, *LiteralType, *TemplateType, *ArrayType, *IndexType,
		*GenericType, *ObjectType, *MappedType, *TupleType:
		return true
	}
	return false
}

func formatOperand(sb *strings.Builder, t Type) {
	if t == nil || atomic(t) {
		formatType(sb, t)
		return
	}
	sb.WriteByte('(')
	formatType(sb, t)
	sb.WriteByte(')')
}

func formatType(sb *strings.Builder, t Type) {
	switch t := t.(type) {
	case nil:
		sb.WriteString("<nil>")
	case *NameType:
		sb.WriteString(t.Name)
	case *VarargNameType:
		sb.WriteString("...")
		sb.WriteString(t.Name.Name)
	case *LiteralType:
		sb.WriteString(t.Value)
	case *TemplateType:
		sb.WriteString(t.Text)
	case *NullableType:
		formatOperand(sb, t.Elem)
		sb.WriteByte('?')
	case *ArrayType:
		formatOperand(sb, t.Elem)
		sb.WriteString("[]")
	case *IndexType:
		formatOperand(sb, t.Elem)
		sb.WriteByte('[')
		formatType(sb, t.Index)
		sb.WriteByte(']')
	case *GenericType:
		formatType(sb, t.Base)
		sb.WriteByte('<')
		formatList(sb, t.Args)
		sb.WriteByte('>')
	case *BinaryType:
		formatOperand(sb, t.Left)
		fmt.Fprintf(sb, " %s ", t.Op)
		formatOperand(sb, t.Right)
	case *UnaryType:
		if t.Op == OpKeyof {
			sb.WriteString("keyof ")
		} else {
			sb.WriteByte('-')
		}
		formatOperand(sb, t.Elem)
	case *ConditionalType:
		formatType(sb, t.Cond)
		sb.WriteString(" and ")
		formatOperand(sb, t.True)
		sb.WriteString(" or ")
		formatOperand(sb, t.False)
	case *VariadicType:
		formatOperand(sb, t.Elem)
		sb.WriteString("...")
	case *InferType:
		sb.WriteString("infer ")
		sb.WriteString(t.Name.Name)
	case *FuncType:
		formatFunc(sb, t)
	case *ObjectType:
		sb.WriteByte('{')
		for i, f := range t.Fields {
			if i > 0 {
				sb.WriteString(", ")
			}
			if f.Key != nil {
				sb.WriteByte('[')
				formatType(sb, f.Key)
				sb.WriteByte(']')
			} else {
				sb.WriteString(f.Name)
			}
			if f.Optional {
				sb.WriteByte('?')
			}
			if f.Type != nil {
				sb.WriteString(": ")
				formatType(sb, f.Type)
			}
		}
		sb.WriteByte('}')
	case *MappedType:
		sb.WriteByte('{')
		if t.Readonly != "" {
			sb.WriteString(t.Readonly)
			sb.WriteByte(' ')
		}
		sb.WriteByte('[')
		sb.WriteString(t.Param.Name)
		sb.WriteString(" in ")
		formatType(sb, t.In)
		if t.As != nil {
			sb.WriteString(" as ")
			formatType(sb, t.As)
		}
		sb.WriteByte(']')
		sb.WriteString(t.Optional)
		sb.WriteString(": ")
		formatType(sb, t.Value)
		sb.WriteByte('}')
	case *TupleType:
		sb.WriteByte('[')
		formatList(sb, t.Elems)
		sb.WriteByte(']')
	case *MultiLineUnionType:
		for i, it := range t.Items {
			if i > 0 {
				sb.WriteString(" | ")
			}
			formatOperand(sb, it.Type)
		}
	default:
		fmt.Fprintf(sb, "<%T>", t)
	}
}

func formatList(sb *strings.Builder, ts []Type) {
	for i, t := range ts {
		if i > 0 {
			sb.WriteString(", ")
		}
		formatType(sb, t)
	}
}

func formatGenerics(sb *strings.Builder, gs []*GenericParam) {
	if len(gs) == 0 {
		return
	}
	sb.WriteByte('<')
	for i, g := range gs {
		if i > 0 {
			sb.WriteString(", ")
		}
		if g.Const {
			sb.WriteString("const ")
		}
		sb.WriteString(g.Name.Name)
		if g.Variadic {
			sb.WriteString("...")
		}
		if g.Constraint != nil {
			sb.WriteString(": ")
			formatType(sb, g.Constraint)
		}
		if g.Default != nil {
			sb.WriteString(" = ")
			formatType(sb, g.Default)
		}
	}
	sb.WriteByte('>')
}

func formatFunc(sb *strings.Builder, t *FuncType) {
	if t.New {
		sb.WriteString("new ")
	}
	if t.Async != "" {
		sb.WriteString(t.Async)
		sb.WriteByte(' ')
	}
	sb.WriteString("fun")
	formatGenerics(sb, t.Generics)
	sb.WriteByte('(')
	for i, p := range t.Params {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteString(p.Name)
		if p.Optional {
			sb.WriteByte('?')
		}
		if p.Type != nil {
			sb.WriteString(": ")
			formatType(sb, p.Type)
		}
	}
	sb.WriteByte(')')
	if !t.HasReturns {
		return
	}
	sb.WriteString(": ")
	if t.ParenReturns {
		sb.WriteByte('(')
	}
	for i, r := range t.Returns {
		if i > 0 {
			sb.WriteString(", ")
		}
		switch {
		case r.Vararg:
			sb.WriteString("...")
		case r.Name != "":
			sb.WriteString(r.Name)
			sb.WriteString(": ")
			formatType(sb, r.Type)
		default:
			// A function type returning a function returns it in
			// parentheses, or its returns would take the outer ones.
			if _, ok := r.Type.(*FuncType); ok && !t.ParenReturns {
				formatOperand(sb, r.Type)
			} else {
				formatType(sb, r.Type)
			}
		}
	}
	if t.ParenReturns {
		sb.WriteByte(')')
	}
}

// Dump prints a block's tags, descriptions and errors, a line each: for
// tests and debugging.
func Dump(b *Block) string {
	var sb strings.Builder
	ti, di := 0, 0
	for ti < len(b.Tags) || di < len(b.Descs) {
		if di < len(b.Descs) && (ti == len(b.Tags) || b.Descs[di].Span.Start < b.Tags[ti].Span().Start) {
			fmt.Fprintf(&sb, "desc %q\n", b.Descs[di].Text)
			di++
			continue
		}
		dumpTag(&sb, b.Tags[ti])
		ti++
	}
	for _, e := range b.Errors {
		fmt.Fprintf(&sb, "error %v %d-%d %s\n", e.Kind, e.Span.Start, e.Span.End, e.Message)
	}
	return sb.String()
}

func identName(id *Ident) string {
	if id == nil {
		return "<nil>"
	}
	return id.Name
}

func dumpTag(sb *strings.Builder, t Tag) {
	base := t.Base()
	fmt.Fprintf(sb, "@%s", base.Tag)
	if base.Err != nil {
		sb.WriteString(" (error)")
	}
	types := func(ts []Type) {
		for i, x := range ts {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteByte(' ')
			formatType(sb, x)
		}
	}
	flags := func(f *Flags) {
		if f == nil {
			return
		}
		sb.WriteString(" (")
		for i, n := range f.Names {
			if i > 0 {
				sb.WriteString(",")
			}
			sb.WriteString(n.Name)
		}
		sb.WriteString(")")
	}
	opType := func(o *OpType) {
		sb.WriteByte(' ')
		if o.Op != 0 {
			sb.WriteByte(o.Op)
		}
		if o.Type != nil {
			formatType(sb, o.Type)
		} else {
			sb.WriteByte('?')
		}
	}
	switch t := t.(type) {
	case *ClassTag:
		flags(t.Flags)
		sb.WriteString(" " + identName(t.Name))
		formatGenerics(sb, t.Generics)
		if t.Supers != nil {
			sb.WriteString(" :")
			types(t.Supers)
		}
	case *EnumTag:
		flags(t.Flags)
		sb.WriteString(" " + identName(t.Name))
		if t.BaseType != nil {
			sb.WriteString(" : ")
			formatType(sb, t.BaseType)
		}
		for _, f := range t.Fields {
			fmt.Fprintf(sb, " |%s", f.Value)
			if f.Detail != "" {
				fmt.Fprintf(sb, " %q", f.Detail)
			}
		}
	case *AliasTag:
		flags(t.Flags)
		sb.WriteString(" " + identName(t.Name))
		formatGenerics(sb, t.Generics)
		if t.Type != nil {
			sb.WriteByte(' ')
			formatType(sb, t.Type)
			if u, ok := t.Type.(*MultiLineUnionType); ok {
				for _, it := range u.Items {
					if it.Desc != nil {
						fmt.Fprintf(sb, " [%s: %q]", FormatType(it.Type), it.Desc.Text)
					}
				}
			}
		}
	case *FieldTag:
		flags(t.Flags)
		if t.Visibility != nil {
			sb.WriteString(" " + t.Visibility.Name)
		}
		if k := t.Key; k != nil {
			switch k.Kind {
			case KeyName:
				sb.WriteString(" " + k.Text)
			case KeyType:
				sb.WriteString(" [" + FormatType(k.Type) + "]")
			default:
				sb.WriteString(" [" + k.Text + "]")
			}
		}
		if t.Optional {
			sb.WriteByte('?')
		}
		if t.Type != nil {
			sb.WriteByte(' ')
			formatType(sb, t.Type)
		}
	case *TypeTag:
		types(t.Types)
	case *ParamTag:
		sb.WriteString(" " + identName(t.Name))
		if t.Optional {
			sb.WriteByte('?')
		}
		if t.Type != nil {
			sb.WriteByte(' ')
			formatType(sb, t.Type)
		}
	case *ReturnTag:
		for i, r := range t.Returns {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteByte(' ')
			formatType(sb, r.Type)
			if r.Name != nil {
				sb.WriteString(" " + r.Name.Name)
			}
		}
	case *ReturnOverloadTag:
		types(t.Types)
	case *ReturnCastTag:
		sb.WriteString(" " + identName(t.Name))
		if t.Type != nil {
			opType(t.Type)
		}
		if t.Else != nil {
			sb.WriteString(" else")
			opType(t.Else)
		}
	case *GenericTag:
		sb.WriteByte(' ')
		formatGenerics(sb, t.Params)
	case *SeeTag:
		sb.WriteString(" " + identName(t.Content))
	case *AsTag:
		types([]Type{t.Type})
	case *OverloadTag:
		if t.Func != nil {
			sb.WriteByte(' ')
			formatType(sb, t.Func)
		}
	case *CastTag:
		for i, n := range t.Target {
			if i == 0 {
				sb.WriteByte(' ')
			} else {
				sb.WriteByte('.')
			}
			sb.WriteString(n.Name)
		}
		for i, o := range t.Types {
			if i > 0 {
				sb.WriteByte(',')
			}
			opType(o)
		}
	case *SourceTag:
		sb.WriteString(" " + identName(t.Path))
	case *SchemaTag:
		sb.WriteString(" " + identName(t.Path))
	case *DiagnosticTag:
		sb.WriteString(" " + identName(t.Action))
		for i, c := range t.Codes {
			if i == 0 {
				sb.WriteString(":")
			} else {
				sb.WriteString(",")
			}
			sb.WriteString(" " + c.Name)
		}
	case *VersionTag:
		for i, v := range t.Versions {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString(" " + strings.Join(strings.Fields(v.Op+" "+v.Frame+" "+v.Number), " "))
		}
	case *OperatorTag:
		sb.WriteString(" " + identName(t.Name))
		if t.Params != nil {
			sb.WriteByte('(')
			formatList(sb, t.Params)
			sb.WriteByte(')')
		}
		if t.Return != nil {
			sb.WriteString(": ")
			formatType(sb, t.Return)
		}
	case *NameTag:
		if t.Name != nil {
			sb.WriteString(" " + t.Name.Name)
		}
	case *AttributeTag:
		for i, a := range t.Attrs {
			if i > 0 {
				sb.WriteString(", ")
			}
			formatType(sb, a.Type)
			if a.Args != nil {
				sb.WriteByte('(')
				for j, x := range a.Args {
					if j > 0 {
						sb.WriteString(", ")
					}
					sb.WriteString(x.Name)
				}
				sb.WriteByte(')')
			}
		}
		sb.WriteByte(']')
	case *CallGenericTag:
		formatList(sb, t.Types)
		sb.WriteByte('>')
	case *SimpleTag:
		if t.Unknown {
			sb.WriteString(" (unknown)")
		}
	}
	if base.Desc != nil {
		fmt.Fprintf(sb, " -- %q", base.Desc.Text)
	}
	sb.WriteByte('\n')
}
