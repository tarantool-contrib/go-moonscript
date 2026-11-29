package compiler

import "testing"

func TestAnnotatable(t *testing.T) {
	for prefix, want := range map[string]bool{
		"local f = ":         true,
		"f = ":               true,
		"M.f = ":             true,
		"a.b.c = ":           true,
		`M["f"] = `:          true,
		`M["a b"].c = `:      true,
		`M.x["f"] = `:        true,
		`["f"] = `:           true,
		"f = function":       false,
		"M[1] = ":            false,
		"M[k] = ":            false,
		`M["a\"b"] = `:       false,
		`M["a\\b"] = `:       false,
		`M["f"]x = `:         false,
		"M. = ":              false,
		"1a = ":              false,
		"end.f = ":           false,
		"return ":            false,
		`["f"]["g"] = `:      false,
		"local a, b = ":      false,
		`M["f" .. x] = `:     false,
		`setmetatable(M) = `: false,
	} {
		if got := annotatable(prefix); got != want {
			t.Errorf("annotatable(%q) = %v", prefix, got)
		}
	}
}
