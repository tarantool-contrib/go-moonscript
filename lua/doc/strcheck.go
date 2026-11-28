package doc

import (
	"strings"
	"unicode"

	"github.com/tarantool-contrib/go-moonscript/lua/ast"
)

// checkTokens checks the string and integer tokens the parser consumed,
// wherever they are, as emmylua's syntax checker checks every such token
// of the tree after the parse errors.
func (p *parser) checkTokens() {
	for _, t := range p.log {
		var msg string
		switch t.kind {
		case tkString:
			msg = stringLiteralError(string(p.src[t.start:t.end]))
		case tkInt:
			// lex_number reads "0x" without digits as an integer
			if text := string(p.src[t.start:t.end]); text == "0x" || text == "0X" {
				msg = "Failed to parse integer literal " + text + ": cannot parse integer from empty string"
			}
		}
		if msg != "" {
			p.errs = append(p.errs, &Error{Span: ast.Span{Start: t.start, End: t.end}, Message: msg, Kind: SyntaxError})
		}
	}
}

// stringLiteralError checks the escapes of a string literal type as
// emmylua's syntax checker checks every string token
// (check_normal_string_error in diagnostic/checker/syntax_error.rs): a bad
// "\x" or "\u{...}" escape is a syntax error. It reads the characters as
// the Rust iterator does.
func stringLiteralError(text string) string {
	if len(text) < 2 {
		return ""
	}
	r := []rune(text)
	i := 1
	next := func() (rune, bool) {
		if i >= len(r) {
			return 0, false
		}
		i++
		return r[i-1], true
	}
	peek := func() (rune, bool) {
		if i >= len(r) {
			return 0, false
		}
		return r[i], true
	}
	for {
		c, ok := next()
		if !ok {
			return ""
		}
		if c != '\\' {
			if c == r[0] {
				return ""
			}
			continue
		}
		e, ok := next()
		if !ok {
			continue
		}
		switch e {
		case 'x':
			var hex []rune
			for j := 0; j < 2; j++ {
				if h, ok := next(); ok {
					hex = append(hex, h)
				}
			}
			if len(string(hex)) != 2 || !isHexDigit(hex[0]) || !isHexDigit(hex[1]) {
				return "Invalid hex escape sequence '\\x" + string(hex) + "'"
			}
		case 'u':
			if b, ok := next(); ok && b == '{' {
				var hex []rune
				for {
					h, ok := next()
					if !ok || h == '}' {
						break
					}
					hex = append(hex, h)
				}
				if v, ok := parseHex32(string(hex)); ok && (v > unicode.MaxRune || 0xD800 <= v && v <= 0xDFFF) {
					return "Invalid unicode escape sequence '\\u{{" + string(hex) + "}}'"
				}
			}
		case 'z':
			for {
				if h, ok := peek(); !ok || !unicode.IsSpace(h) {
					break
				}
				i++
			}
		case '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			for j := 0; j < 2; j++ {
				if h, ok := peek(); ok && isASCIIDigit(h) {
					i++
				}
			}
		}
	}
}

// parseHex32 is Rust's u32::from_str_radix(s, 16): an optional "+", hex
// digits, no overflow.
func parseHex32(s string) (uint32, bool) {
	s = strings.TrimPrefix(s, "+")
	if s == "" {
		return 0, false
	}
	var v uint64
	for _, c := range s {
		var d rune
		switch {
		case '0' <= c && c <= '9':
			d = c - '0'
		case 'a' <= c && c <= 'f':
			d = c - 'a' + 10
		case 'A' <= c && c <= 'F':
			d = c - 'A' + 10
		default:
			return 0, false
		}
		v = v*16 + uint64(d)
		if v > 0xFFFFFFFF {
			return 0, false
		}
	}
	return uint32(v), true
}
