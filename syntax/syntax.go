// Package syntax assigns a syntax highlighting language to a buffer and turns
// its lines into colored spans.
//
// limn token types are collapsed into a small Kind set, and each Kind
// maps to a key in the syntax section of a theme (see Kind.ThemeKey).
//
// Span offsets are byte offsets into the line, not display columns. Callers
// that paint by cell must convert them.
package syntax

import (
	"bytes"
	"errors"
	"math"
	"path"
	"strings"

	"ekesti.dev/limn"
)

// Limit detection to the head of the file, including on remote buffers.
const maxAnalyseBytes = 16 << 10

// Span is a half-open byte range [Start, End) within one line, with its Kind.
type Span struct {
	Start, End int
	Kind       Kind
}

// Detect returns the lexer for the filename, then tries a unified diff,
// a shebang and limn's content detector on a bounded prefix. It never returns nil.
func Detect(filename string, content []byte) *Lexer {
	if l := filenameLexer(filename); l != nil {
		return l
	}
	content = content[:min(len(content), maxAnalyseBytes)]
	if looksLikeUnifiedDiff(content) {
		return lexers["diff"]
	}
	if bytes.HasPrefix(content, []byte("#!")) && !bytes.HasPrefix(content, []byte("#![")) {
		if l := shebangLexer(content); l != nil {
			return l
		}
		return fallback
	}
	// A lone word or quoted phrase provides too little evidence for a
	// language. Guessing here would also change quote pairing in prose.
	if bytes.ContainsAny(content, "{}[]()=<>:;#@/$|&*") {
		id := limn.Detect(string(content))
		if l := lexers[id]; l != nil && id != "plain" {
			return l
		}
	}
	return fallback
}

// looksLikeUnifiedDiff reports whether content looks like a unified diff,
// before the content analyser is tried. A content analyser can mistake a diff
// whose added or removed text is Go, C, or another language for that language,
// and then loses the diff's per-line roles.
func looksLikeUnifiedDiff(content []byte) bool {
	first, rest, _ := bytes.Cut(content, []byte("\n"))
	first = bytes.TrimSuffix(first, []byte("\r"))
	if !bytes.HasPrefix(first, []byte("diff --git ")) &&
		!bytes.HasPrefix(first, []byte("--- ")) {
		return false
	}
	return bytes.Contains(rest, []byte("\n@@ ")) ||
		bytes.HasPrefix(rest, []byte("@@ "))
}

// shebangLexer returns the lexer for the interpreter on a "#!" first line, or
// nil. It handles "/usr/bin/python3", "/usr/bin/env python3", and
// "/usr/bin/env -S python3 -u". A version suffix is stripped, so "python3.11"
// becomes "python".
func shebangLexer(content []byte) *Lexer {
	line := content[2:]
	if i := bytes.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	fields := strings.Fields(string(line))
	if len(fields) == 0 {
		return nil
	}
	interp := path.Base(fields[0])
	if interp == "env" {
		interp = ""
		for _, f := range fields[1:] {
			if strings.HasPrefix(f, "-") || strings.Contains(f, "=") {
				continue
			}
			interp = path.Base(f)
			break
		}
	}
	name := strings.TrimRight(interp, "0123456789.")
	if name == "" {
		return nil
	}
	switch name {
	case "node", "nodejs", "deno", "bun":
		return lexers["js"]
	case "dash", "ksh", "ash":
		return lexers["bash"]
	}
	return LexerByName(name)
}

// Tokenize lexes text, which holds one string per line, and returns the spans
// for each line. The result has len(text) entries. Each entry covers the whole
// line in order, with KindPlain spans for text no token claimed. An empty line
// has a nil entry.
//
// Any '\r' or '\n' inside a line is replaced by a space before lexing, so the
// lexer sees the same byte layout as the input and offsets stay valid.
//
// A nil lexer produces plain spans. Inputs beyond limn's byte range return an error.
func Tokenize(lexer *Lexer, text []string) ([][]Span, error) {
	return tokenize(lexer, text, false)
}

// tokenize is Tokenize for text that may be a piece from the middle of a document, with inside
// set. A tokenizer that reads what only the start of a document can hold, such as the front
// matter of markdown, then does not look for it.
func tokenize(lexer *Lexer, text []string, inside bool) ([][]Span, error) {
	if lexer == nil || lexer.grammar == nil {
		return plainSpans(text), nil
	}
	id := lexer.grammar.Name()
	switch id {
	case "plain":
		return plainSpans(text), nil
	case "md":
		return tokenizeMarkdown(text, inside), nil
	case "diff":
		return tokenizeDiff(text, inside), nil
	}
	if uint64(size(text)) > math.MaxUint32+1 {
		return nil, errors.New("syntax: source exceeds limn byte offset range")
	}
	return scanLines(lexer, text, scanResult{}, false).spans, nil
}

// plainSpans returns one KindPlain span per non-empty line. It is the
// fallback when lexing fails.
func plainSpans(text []string) [][]Span {
	out := make([][]Span, len(text))
	for i, line := range text {
		if len(line) > 0 {
			out[i] = []Span{{Start: 0, End: len(line), Kind: KindPlain}}
		}
	}
	return out
}

// joinLines builds the source string for the lexer: lines joined by '\n', with
// '\r' and '\n' inside a line replaced by ' '.
func joinLines(text []string) string {
	n := len(text)
	for _, l := range text {
		n += len(l)
	}
	var b strings.Builder
	b.Grow(n)
	for i, l := range text {
		if i > 0 {
			b.WriteByte('\n')
		}
		if strings.ContainsAny(l, "\r\n") {
			l = lineSanitizer.Replace(l)
		}
		b.WriteString(l)
	}
	return b.String()
}

// lineSanitizer maps line-break bytes to spaces, keeping byte length.
var lineSanitizer = strings.NewReplacer("\r", " ", "\n", " ")

// appendSpan adds s to spans. It merges s into the previous span when both
// have the same Kind and touch.
func appendSpan(spans []Span, s Span) []Span {
	if n := len(spans); n > 0 && spans[n-1].Kind == s.Kind && spans[n-1].End == s.Start {
		spans[n-1].End = s.End
		return spans
	}
	return append(spans, s)
}

// fillGaps returns spans sorted and covering [0, length). Gaps become
// KindPlain spans. Spans are assumed not to overlap.
func fillGaps(spans []Span, length int) []Span {
	if length == 0 {
		return nil
	}
	if len(spans) > 0 && spans[0].Start == 0 && spans[len(spans)-1].End == length {
		ok := true
		pos := 0
		var prevKind Kind
		for i, s := range spans {
			if s.Start != pos || s.End <= s.Start || (i > 0 && s.Kind == prevKind) {
				ok = false
				break
			}
			pos = s.End
			prevKind = s.Kind
		}
		if ok && pos == length {
			return spans
		}
	}
	out := make([]Span, 0, len(spans)+1)
	pos := 0
	for _, s := range spans {
		if s.Start > pos {
			out = appendSpan(out, Span{Start: pos, End: s.Start, Kind: KindPlain})
		}
		out = appendSpan(out, s)
		pos = s.End
	}
	if pos < length {
		out = appendSpan(out, Span{Start: pos, End: length, Kind: KindPlain})
	}
	return out
}
