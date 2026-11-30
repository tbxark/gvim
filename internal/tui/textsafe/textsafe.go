// Package textsafe turns untrusted text into paintable text for the TUI's preview
// surfaces. A remote file or an open buffer can contain terminal escapes, C1 controls,
// bidi overrides, zero-width format characters and invalid UTF-8: painted as-is they
// can spoof the surrounding chrome. Clean removes those bytes while keeping readable
// text, tabs and newlines; CleanWithMap also returns the raw-rune to clean-rune map so a
// caller can move match spans/highlights onto the cleaned text.
package textsafe

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Clean makes an untrusted line paintable: invalid UTF-8 bytes and the Cc (control) and
// Cf (format) categories are removed; a tab and a newline keep their normal semantics;
// every other readable rune is unchanged. Text with nothing to remove is returned as it is,
// without an allocation.
func Clean(s string) string {
	i := firstRemoved(s)
	if i < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:i])
	for rest := s[i:]; len(rest) > 0; {
		r, size := utf8.DecodeRuneInString(rest)
		if keep(r, size) {
			b.WriteString(rest[:size])
		}
		rest = rest[size:]
	}
	return b.String()
}

// firstRemoved returns the byte offset of the first rune Clean removes, or -1 when there
// is none.
func firstRemoved(s string) int {
	for i := 0; i < len(s); {
		if c := s[i]; (c >= 0x20 && c < 0x7f) || c == '\t' || c == '\n' {
			i++ // the common case: printable ASCII
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if !keep(r, size) {
			return i
		}
		i += size
	}
	return -1
}

// keep reports whether Clean keeps the rune r that was decoded from size bytes.
func keep(r rune, size int) bool {
	if r == utf8.RuneError && size == 1 {
		return false // an invalid byte
	}
	return r == '\t' || r == '\n' || (!unicode.Is(unicode.Cc, r) && !unicode.Is(unicode.Cf, r))
}

// CleanWithMap is Clean plus mapping: for every raw rune position (and one past the
// end) it returns the position in the clean text. Invalid UTF-8 bytes are separate raw
// positions with the same clean position as the next rune.
func CleanWithMap(s string) (string, []int) {
	mapping := make([]int, 0, utf8.RuneCountInString(s)+1)
	clean := 0
	for rest := s; len(rest) > 0; {
		mapping = append(mapping, clean)
		r, size := utf8.DecodeRuneInString(rest)
		rest = rest[size:]
		if keep(r, size) {
			clean++
		}
	}
	mapping = append(mapping, clean)
	return Clean(s), mapping
}

// MapIndex maps a raw rune position through a CleanWithMap mapping. It clamps out-of-range
// positions so a caller can use it without panicking on a malformed match.
func MapIndex(mapping []int, i int) int {
	if len(mapping) == 0 {
		return 0
	}
	if i < 0 {
		return 0
	}
	if i >= len(mapping) {
		return mapping[len(mapping)-1]
	}
	return mapping[i]
}
