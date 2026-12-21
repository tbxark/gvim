package syntax

import (
	"slices"

	"ekesti.dev/limn"
)

// Checkpoint storage is proportional to line count. Bound it independently
// of MaxHighlightBytes for inputs made almost entirely of newlines.
const maxCheckpointLines = 8192

type scanResult struct {
	spans  [][]Span
	text   []string
	points []lineState
}

// A zero limn checkpoint is a valid restart in the initial mode. A missing
// checkpoint, for example inside a multiline token, is not a safe restart.
type lineState struct {
	cp             limn.Checkpoint
	attributeDepth int
	valid          bool
}

func (h *Highlighter) update(text []string, inside bool, prev scanResult) scanResult {
	h.skipped = size(text) > MaxHighlightBytes
	if !h.skipped {
		if h.lexer != nil && h.lexer.grammar != nil && len(text) > 1 && len(text) <= maxCheckpointLines {
			switch h.lexer.grammar.Name() {
			case "md", "diff", "plain": // Dedicated tokenizers have no limn checkpoints.
			default:
				return scanLines(h.lexer, text, prev, true)
			}
		}
		if spans, err := tokenize(h.lexer, text, inside); err == nil {
			return scanResult{spans: spans}
		}
	}
	return scanResult{spans: plainSpans(text)}
}

// changedRange returns a safe restart and the first row of the unchanged
// suffix in the new text. Comparing the actual lines also covers multiple
// edits, undo, and windows where no precise edit range is available.
func (prev scanResult) changedRange(text []string) (start, suffix int) {
	old := prev.text
	// Leave the last common line for the scanner if its newline was added
	// or removed. An insertion at EOF can continue the last token.
	for start < min(len(old), len(text))-1 && old[start] == text[start] {
		start++
	}
	suffix = len(text)
	for j := len(old); suffix > start && j > start && old[j-1] == text[suffix-1]; j-- {
		suffix--
	}
	for start > 0 && !prev.points[start].valid {
		start--
	}
	return start, suffix
}

// scanLines projects limn's contiguous byte ranges directly into line-relative
// spans. Published rows are immutable. Only the changed rows get new spans.
func scanLines(lexer *Lexer, text []string, prev scanResult, keep bool) scanResult {
	start, suffix := prev.changedRange(text)
	out := scanResult{spans: make([][]Span, len(text))}
	styler := tokenStyler{id: lexer.grammar.Name()}
	var cp limn.Checkpoint
	// Only spans escape the highlighter. For an edit without a line count
	// change we can replace the private snapshot and checkpoints in place.
	if keep {
		if len(prev.text) == len(text) {
			out.points, out.text = prev.points, prev.text
			copy(out.text, text)
		} else {
			out.points = make([]lineState, len(text))
			out.text = slices.Clone(text)
		}
	}
	if start > 0 {
		copy(out.spans, prev.spans[:start])
		copy(out.points, prev.points[:start+1])
		cp = prev.points[start].cp
		styler.attributeDepth = prev.points[start].attributeDepth
	}
	src := joinLines(text[start:])
	offset := size(text[:start])
	row, base := start, offset
	// Share small blocks among adjacent rows. Clip each published slice
	// so appending to it cannot overwrite the next row.
	var pending []Span
	emit := func(tok limn.Token) {
		from, end := tok.Span()
		for from < end {
			limit := base + len(text[row])
			if from < limit {
				line := src[base-offset : limit-offset]
				if len(pending) == 0 && cap(pending) < 8 && len(text) > 1 {
					pending = make([]Span, 0, 8*min(16, max(1, suffix-row)))
				}
				pending = styler.addToken(pending, line, from-base, min(end, limit)-base, tok.Kind)
				if end >= limit {
					out.spans[row] = slices.Clip(pending)
					if cap(pending) > 128 {
						pending = nil
					} else {
						pending = pending[len(pending):]
					}
				}
			}
			if end <= limit {
				break
			}
			row++
			base = limit + 1
			from = base
		}
	}
	if !keep {
		limn.EachToken(src, lexer.grammar, registry, emit)
		return out
	}
	// ScanFrom flushes all previous tokens before each safe line start.
	// Text equality alone is insufficient: an earlier edit may have opened
	// a comment or an attribute which spans the unchanged lines.
	// Clear stale checkpoints skipped inside newly opened multiline tokens.
	next := start + 1
	checkpoint := func(pos int, state limn.Checkpoint) bool {
		if pos != base || row >= len(text) {
			return true
		}
		point := lineState{cp: state, attributeDepth: styler.attributeDepth, valid: true}
		if row > next {
			clear(out.points[next:row])
		}
		next = row + 1
		if row >= suffix {
			oldRow := row + len(prev.text) - len(text)
			if point == prev.points[oldRow] {
				copy(out.spans[row:], prev.spans[oldRow:])
				copy(out.points[row:], prev.points[oldRow:])
				next = len(text)
				return false
			}
		}
		out.points[row] = point
		return true
	}
	limn.ScanFrom(src, offset, cp, lexer.grammar, registry, emit, checkpoint)
	clear(out.points[next:])
	return out
}
