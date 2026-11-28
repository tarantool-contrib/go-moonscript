package doc_test

import (
	"testing"

	"github.com/tarantool-contrib/go-moonscript/lua/doc"
)

// TestContinuation: the next lines a type goes on to.
func TestContinuation(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{"---@type A\n---   & B\nlocal x", "@type A & B\n"},
		{"---@type A &\n---   B\nlocal x", "@type A & B\n"},
		{"---@type A\n---   | B\nlocal x", "@type A\n"},
		{"---@type A |\n---   B\nlocal x", "@type A | B\n"},
		{"---@type A\n---   B\nlocal x", "@type A\ndesc \"B\"\n"},
		{"---@type fun(\n---   a: B\n---): C\nlocal x", "@type fun(a: B): C\n"},
		{"---@type A\n---[] the brackets go on\nlocal x", "@type A[] -- \"the brackets go on\"\n"},
	} {
		_, info := mustParse(t, c.src)
		if got := doc.Dump(info.Blocks[0]); got != c.want {
			t.Errorf("%q:\n%s want\n%s", c.src, got, c.want)
		}
	}
}
