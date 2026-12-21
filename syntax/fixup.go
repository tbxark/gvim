package syntax

import (
	"regexp"
	"strings"

	"ekesti.dev/limn"
)

// Classify maps limn's token categories to the theme's syntax roles.
func Classify(t limn.TokenKind) Kind {
	switch t {
	case limn.Keyword, limn.Section:
		return KindKeyword
	case limn.Type:
		return KindType
	case limn.Constant:
		return KindConstant
	case limn.Number:
		return KindNumber
	case limn.String, limn.Escape:
		return KindString
	case limn.Comment:
		return KindComment
	case limn.Func:
		return KindFunction
	case limn.Property, limn.Variable:
		return KindVariable
	case limn.Operator:
		return KindOperator
	case limn.Inserted:
		return KindDiffAdd
	case limn.Deleted:
		return KindDiffRemove
	default:
		return KindPlain
	}
}

var decorator = regexp.MustCompile(`^@[\pL\pN_$]+(\.[\pL\pN_$]+)*`)

type tokenStyler struct {
	id string
	// Only punctuation can open or close a Rust attribute. Brackets in
	// string literals and comments do not affect its nesting.
	attributeDepth int
}

// addToken applies editor-specific roles while streaming the line. A role can
// extend across several tokens (a decorator or regex), so skip bytes already
// painted and keep any trailing part of the next token.
func (s *tokenStyler) addToken(spans []Span, line string, start, end int, t limn.TokenKind) []Span {
	id := s.id
	n := len(spans)
	if n > 0 {
		start = max(start, spans[n-1].End)
		if start >= end {
			return spans
		}
	}
	word := line[start:end]
	kind := Classify(t)
	switch id {
	case "go":
		if t == limn.Variable {
			kind = KindPlain
		}
	case "json", "yaml":
		if t == limn.Property {
			kind = KindKeyword
		}
	case "html", "xml":
		if t == limn.Escape && word[0] == '&' {
			kind = KindConstant
		}
	case "css", "scss", "sass":
		if t == limn.Property {
			kind = KindKeyword
		}
		if t == limn.Keyword && word[0] == ':' {
			split := end - len(strings.TrimLeft(word, ":"))
			spans = appendSpan(spans, Span{start, split, KindPlain})
			if split == end {
				return spans
			}
			start, kind = split, KindFunction
		}
	case "c", "cpp":
		if t == limn.Variable && n >= 2 && spans[n-1].Kind == KindPlain && spans[n-2].Kind == KindKeyword {
			directive := spans[n-2]
			switch line[directive.Start:directive.End] {
			case "#define", "#ifdef", "#ifndef", "#elifdef", "#elifndef", "#undef":
				kind = KindConstant
			}
		}
	case "toml":
		if t == limn.Number && (len(word) >= 10 && word[4] == '-' && word[7] == '-' || len(word) >= 8 && word[2] == ':' && word[5] == ':') {
			kind = KindString
		}
	case "rs":
		if t == limn.Keyword && word[0] == '\'' {
			kind = KindType
		}
		if s.attributeDepth > 0 || t == limn.Punctuation && (strings.HasPrefix(word, "#[") || strings.HasPrefix(word, "#![")) {
			if t == limn.Punctuation {
				for i, ch := range word {
					switch ch {
					case '[':
						s.attributeDepth++
					case ']':
						s.attributeDepth--
						if s.attributeDepth == 0 {
							spans = appendSpan(spans, Span{start, start + i + 1, KindAttribute})
							if start+i+1 == end {
								return spans
							}
							return appendSpan(spans, Span{start + i + 1, end, KindPlain})
						}
					}
				}
			}
			return appendSpan(spans, Span{start, end, KindAttribute})
		}
		if t == limn.Number && end < len(line) && line[end] == '.' && (end+1 == len(line) || strings.ContainsRune(" \t,;)]}", rune(line[end+1]))) {
			end++
		}
	case "py", "java", "kt", "ts", "tsx", "js", "jsx":
		if word[0] == '@' && (t == limn.Variable || t == limn.Func) {
			if m := decorator.FindString(line[start:]); len(m) >= len(word) {
				kind, end = KindAttribute, start+len(m)
			}
		}
		if id == "py" && t == limn.Variable && (word == "self" || word == "cls") {
			kind = KindBuiltin
		}
		if id == "ts" || id == "tsx" {
			if t == limn.Variable && kind != KindAttribute {
				kind = KindPlain
			}
			if t == limn.Punctuation && word == ":" {
				kind = KindOperator
			}
			if kind == KindType && n >= 2 && spans[n-2].Kind == KindType && spans[n-1].Start == start-1 && line[start-1] == '.' {
				spans = spans[:n-1]
				start--
			}
		}
		// limn emits division as an operator and regex delimiters as punctuation.
		if (id == "js" || id == "ts" || id == "jsx" || id == "tsx") && t == limn.Punctuation && strings.HasSuffix(word, "/") && !strings.HasSuffix(word, "</") {
			// Delimiters may share a punctuation token with an opening parenthesis.
			slash := end - 1
			if stop := regexEnd(line, slash); stop > slash {
				if start < slash {
					spans = appendSpan(spans, Span{start, slash, KindPlain})
				}
				start, end, kind = slash, stop, KindString
			}
		}
	}
	return appendSpan(spans, Span{start, end, kind})
}

// regexEnd includes flags and ignores escaped slashes and character classes.
func regexEnd(line string, start int) int {
	inClass := false
	for i := start + 1; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '[':
			inClass = true
		case ']':
			inClass = false
		case '/':
			if !inClass {
				i++
				for i < len(line) && strings.ContainsRune("dgimsuvy", rune(line[i])) {
					i++
				}
				return i
			}
		}
	}
	return start
}
