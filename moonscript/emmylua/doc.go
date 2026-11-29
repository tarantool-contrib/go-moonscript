package emmylua

// The recognizer of annotation lines: it knows a line's tag and, for the
// tags whose generated counterpart a written line replaces, its name (and,
// for @param, whether it is optional and its type, which the constructor's
// overload repeats). Everything else of a line is passed through as
// written. lua/doc will parse the annotations instead and report the
// malformed ones.

import "strings"

// docLine is a recognized annotation line.
type docLine struct {
	// text is the line as written, from its "---"
	text string
	// tag is the tag without "@" ("param", "return", ...), "|" for a
	// "---|" continuation line, "" for a description line
	tag string
	// name: @param, @field, @class, @alias, @enum: the name
	name string
	// optional: @param, @field: a "?" after the name
	optional bool
	// typ: @param, @field, @type, @return: the type expression (best
	// effort)
	typ string
	// index is the line's index in its block
	index int
}

// isDocComment reports whether a comment (from its "--") is an annotation
// line: "---" but not "----" (emmylua's trivia, a ruler).
func isDocComment(text string) bool {
	return strings.HasPrefix(text, "---") && !strings.HasPrefix(text, "----")
}

func recognize(text string) docLine {
	d := docLine{text: text}
	s := strings.TrimPrefix(text, "---")
	if strings.HasPrefix(s, "|") {
		d.tag = "|"
		return d
	}
	s = strings.TrimLeft(s, " \t")
	if !strings.HasPrefix(s, "@") {
		return d
	}
	s = s[1:]
	n := 0
	for n < len(s) && (isNameByte(s[n]) || s[n] == '_') {
		n++
	}
	d.tag, s = s[:n], s[n:]
	switch d.tag {
	case "param":
		s = strings.TrimLeft(s, " \t")
		if strings.HasPrefix(s, "...") {
			d.name, s = "...", s[3:]
		} else {
			d.name, s = cutName(s, false)
		}
		if strings.HasPrefix(s, "?") {
			d.optional, s = true, s[1:]
		}
		d.typ = typeExtent(s)
	case "field":
		s = skipFlags(s)
		for {
			w, rest := cutName(strings.TrimLeft(s, " \t"), false)
			if w != "private" && w != "protected" && w != "public" && w != "package" && w != "readonly" {
				break
			}
			s = rest
		}
		s = strings.TrimLeft(s, " \t")
		if strings.HasPrefix(s, "[") {
			end := balanced(s, 0)
			d.name, s = s[:end], s[end:]
		} else {
			d.name, s = cutName(s, false)
		}
		if strings.HasPrefix(s, "?") {
			d.optional, s = true, s[1:]
		}
		d.typ = typeExtent(s)
	case "class", "alias", "enum", "interface":
		d.name, _ = cutName(strings.TrimLeft(skipFlags(s), " \t"), true)
	case "type", "return":
		d.typ = typeExtent(s)
	}
	return d
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
}

// cutName splits a name off s: an identifier and, for a doc name (dots),
// the dotted parts of emmylua's read_doc_name.
func cutName(s string, dots bool) (name, rest string) {
	n := 0
	for n < len(s) && (isNameByte(s[n]) || dots && (s[n] == '.' || s[n] == '-') && n+1 < len(s) && isNameByte(s[n+1])) {
		n++
	}
	return s[:n], s[n:]
}

// skipFlags skips the "(flags)" a tag may start with.
func skipFlags(s string) string {
	t := strings.TrimLeft(s, " \t")
	if strings.HasPrefix(t, "(") {
		return t[balanced(t, 0):]
	}
	return s
}

// balanced returns the offset after the bracketed group that starts at i
// (or the end of s when it is not closed).
func balanced(s string, i int) int {
	depth := 0
	for ; i < len(s); i++ {
		switch s[i] {
		case '(', '[', '{', '<':
			depth++
		case ')', ']', '}', '>':
			depth--
			if depth == 0 {
				return i + 1
			}
		case '"', '\'':
			q := s[i]
			for i++; i < len(s) && s[i] != q; i++ {
			}
		}
	}
	return len(s)
}

// typeExtent returns the type expression that starts s (after white
// space), up to the description: names, literals, function types,
// bracketed parts, unions and suffixes.
func typeExtent(s string) string {
	s = strings.TrimLeft(s, " \t")
	i := scanType(s, 0)
	return strings.TrimRight(s[:i], " \t")
}

func scanType(s string, i int) int {
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		start := i
		switch {
		case i >= len(s):
			return i
		case strings.HasPrefix(s[i:], "fun(") || strings.HasPrefix(s[i:], "fun<"):
			i += 3
			if s[i] == '<' {
				i = balanced(s, i)
			}
			if i < len(s) && s[i] == '(' {
				i = balanced(s, i)
			}
			if j := skipBlank(s, i); j < len(s) && s[j] == ':' {
				i = scanReturns(s, j+1)
			}
		case s[i] == '(' || s[i] == '[' || s[i] == '{':
			i = balanced(s, i)
		case s[i] == '"' || s[i] == '\'' || s[i] == '`':
			q := s[i]
			for i++; i < len(s) && s[i] != q; i++ {
			}
			i = min(i+1, len(s))
		case strings.HasPrefix(s[i:], "..."):
			i += 3
			for i < len(s) && isNameByte(s[i]) {
				i++
			}
		case isNameByte(s[i]) || s[i] == '-':
			// emmylua's names: ".", "-" and "*" each followed by none of
			// the three (ffi.cdata*, but T...)
			for i < len(s) && (isNameByte(s[i]) || nameMark(s[i]) && (i+1 == len(s) || !nameMark(s[i+1]))) {
				i++
			}
			if i == start {
				i++
			}
		default:
			return start
		}
		// suffixes: T[], T<...>, T?, T...
		for i < len(s) {
			switch {
			case strings.HasPrefix(s[i:], "[]"):
				i += 2
			case s[i] == '<':
				i = balanced(s, i)
			case s[i] == '?':
				i++
			case strings.HasPrefix(s[i:], "..."):
				i += 3
			default:
				goto ops
			}
		}
	ops:
		j := skipBlank(s, i)
		if j < len(s) && (s[j] == '|' || s[j] == '&') {
			i = j + 1
			continue
		}
		return i
	}
}

// scanReturns scans the return list of a function type after its ":".
func scanReturns(s string, i int) int {
	i = skipBlank(s, i)
	if i < len(s) && s[i] == '(' {
		return balanced(s, i)
	}
	for {
		// a named return: name: type
		if n, rest := cutName(s[i:], false); n != "" && strings.HasPrefix(strings.TrimLeft(rest, " \t"), ":") {
			i = skipBlank(s, len(s)-len(strings.TrimLeft(rest, " \t"))+1)
		}
		i = scanType(s, i)
		j := skipBlank(s, i)
		if j < len(s) && s[j] == ',' {
			i = j + 1
			continue
		}
		return i
	}
}

func nameMark(c byte) bool { return c == '.' || c == '-' || c == '*' }

func skipBlank(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	return i
}
