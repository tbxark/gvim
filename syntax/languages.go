package syntax

import (
	"slices"
	"strings"
)

// Bound names before case folding input from commands and plugins.
const maxLanguageName = 32

// Languages returns the names of the languages that have a lexer, sorted without
// regard to case. The plain-text lexers are left out: plain text is the absence of
// a language. A name from the list is accepted by Lookup.
func Languages() []string {
	var names []string
	for _, n := range registry.Names() {
		if n != "plain" {
			names = append(names, lexers[n].Name())
		}
	}
	slices.SortFunc(names, func(a, b string) int {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	})
	return names
}

// Lookup returns the name of the language that name, or one of its aliases, stands
// for, as Languages spells it. ok is false for a name no lexer answers to and for
// the plain-text names.
func Lookup(name string) (string, bool) {
	l := LexerByName(name)
	if l == nil || IsPlain(l.Name()) {
		return "", false
	}
	return l.Name(), true
}
