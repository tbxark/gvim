package searchpanel

import (
	"fmt"
	"path"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// globMatcher is the panel's parsed file-glob filter. Patterns are comma or space
// separated; a pattern without a slash matches the file's basename at any depth, and a
// pattern with a slash matches the whole root-relative slash path. The patterns are
// doublestar globs: "*" and "?" do not cross a slash, a "**" path segment does, "{a,b}"
// is either branch and a backslash escapes the next character, so "*.go",
// "src/**/test_*.go" and "*.{go,md}" all work. The empty glob matches every file.
type globMatcher struct {
	patterns []globPattern
}

// globPattern is one validated pattern.
type globPattern struct {
	glob string
	// path is true when the pattern names a path (it has a slash), so it is matched
	// against the whole relative path; a basename pattern is matched against the last
	// segment only.
	path bool
}

// globPatterns splits a glob value into its comma or space separated patterns. A
// separator inside braces or after a backslash belongs to the pattern, so "*.{go,md}" is
// one pattern. An empty value gives no patterns.
func globPatterns(glob string) []string {
	var out []string
	depth, start := 0, -1
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; {
		case c == '\\' && i+1 < len(glob):
			if start < 0 {
				start = i
			}
			i++
			continue
		case c == '{':
			depth++
		case c == '}' && depth > 0:
			depth--
		case depth == 0 && (c == ',' || c == ' ' || c == '\t'):
			if start >= 0 {
				out = append(out, glob[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, glob[start:])
	}
	return out
}

// gitPathspecs returns the patterns of a glob value as git pathspecs. Git does not read
// braces, so each "{a,b}" group is expanded into one pathspec per branch: "*.{go,md}"
// gives "*.go" and "*.md".
func gitPathspecs(glob string) []string {
	var out []string
	for _, p := range globPatterns(glob) {
		out = append(out, expandBraces(p)...)
	}
	return out
}

// expandBraces returns the patterns the first top-level "{a,b}" group of pattern stands
// for, each expanded in turn, so nested and repeated groups expand too. A pattern without
// a complete group is returned as it is; an escaped brace is not a group.
func expandBraces(pattern string) []string {
	open, depth := -1, 0
	for i := 0; i < len(pattern); i++ {
		switch pattern[i] {
		case '\\':
			i++
		case '{':
			if depth == 0 {
				open = i
			}
			depth++
		case '}':
			if depth == 0 {
				continue
			}
			if depth--; depth > 0 {
				continue
			}
			var out []string
			for _, alt := range splitBranches(pattern[open+1 : i]) {
				out = append(out, expandBraces(pattern[:open]+alt+pattern[i+1:])...)
			}
			return out
		}
	}
	return []string{pattern}
}

// splitBranches splits the inside of a brace group at its top-level commas.
func splitBranches(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	return append(out, s[start:])
}

// parseGlob compiles a glob filter. It returns a nil matcher for an empty glob, which
// matches every file.
func parseGlob(glob string) (*globMatcher, error) {
	fields := globPatterns(glob)
	if len(fields) == 0 {
		return nil, nil
	}
	m := &globMatcher{patterns: make([]globPattern, 0, len(fields))}
	for _, field := range fields {
		if !doublestar.ValidatePattern(field) {
			return nil, fmt.Errorf("%q: %w", field, doublestar.ErrBadPattern)
		}
		m.patterns = append(m.patterns, globPattern{glob: field, path: strings.Contains(field, "/")})
	}
	return m, nil
}

// match reports whether the root-relative slash path rel matches the filter. It is
// called on a nil matcher too: no filter keeps every file.
func (m *globMatcher) match(rel string) bool {
	if m == nil {
		return true
	}
	rel = strings.TrimPrefix(rel, "./")
	base := path.Base(rel)
	for _, p := range m.patterns {
		target := rel
		if !p.path {
			target = base
		}
		if doublestar.MatchUnvalidated(p.glob, target) {
			return true
		}
	}
	return false
}

// filter returns the files of rels that the matcher keeps. A nil matcher keeps every
// file.
func (m *globMatcher) filter(rels []string) []string {
	if m == nil {
		return rels
	}
	out := make([]string, 0, len(rels))
	for _, rel := range rels {
		if m.match(rel) {
			out = append(out, rel)
		}
	}
	return out
}

// CompileFileGlob compiles a panel glob value (the same comma/space separated patterns
// the file filter field accepts) into a root-relative path predicate. An empty value
// keeps every path. The command that runs a search compiles it once, so the remote
// adapter can apply the glob even when the quick-open index has no usable snapshot.
func CompileFileGlob(glob string) (func(rel string) bool, error) {
	m, err := parseGlob(glob)
	if err != nil {
		return nil, err
	}
	return m.match, nil
}
