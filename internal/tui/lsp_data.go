package tui

import (
	"errors"
	"time"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/tbxark/gvim/fold"
	"github.com/tbxark/gvim/internal/tui/editorpane"
	"github.com/tbxark/gvim/internal/tui/grid"
	"github.com/tbxark/gvim/syntax"
)

// The LSP data refreshes are debounced: an edit, an open and a viewport move arm a
// timer, and only the newest timer asks the servers. The values are variables so
// tests can shorten them.
var (
	lspHintDebounce  = 150 * time.Millisecond
	lspTokenDebounce = 100 * time.Millisecond
)

// ErrLSPUnsupported is wrapped by the error of a data request (InlayHints,
// SemanticTokens, FoldingRanges) when no server of the document serves the
// feature. The root then stops asking for it in that language until the servers
// restart; any other error (a timeout, a cancelled request) is asked again at the
// next refresh.
var ErrLSPUnsupported = errors.New("lsp: unsupported")

// forgetDataErrors forgets which languages' servers do not serve inlay hints,
// semantic tokens or folding ranges, so the next refresh asks again: a restarted or
// changed server may serve them.
func (s *lspState) forgetDataErrors() {
	s.hintErr, s.tokenErr, s.foldErr = nil, nil, nil
}

// lspDataMsg arms one LSP data refresh of the active document. seq orders the
// timers of a kind: an older timer that fires late does nothing.
type lspDataMsg struct {
	kind lspDataKind
	seq  int
}

// lspDataKind is the data a refresh asks for.
type lspDataKind int

const (
	lspDataHints lspDataKind = iota
	lspDataTokens
	lspDataFolds
)

// lspHintsDoneMsg is the inlay hints of the document at path.
type lspHintsDoneMsg struct {
	path  string
	hints []InlayHint
	err   error
}

// lspTokensDoneMsg is the semantic tokens of the document at path.
type lspTokensDoneMsg struct {
	path   string
	tokens []SemanticToken
	err    error
}

// lspFoldsDoneMsg is the folding ranges of the document at path.
type lspFoldsDoneMsg struct {
	path   string
	ranges []FoldRange
	err    error
}

// lspDataArm starts the debounce timer of one LSP data refresh. A newer timer wins;
// the sequence numbers are kept apart from the text debounce's so the two cannot
// consume each other's ticks.
func (m *Model) lspDataArm(kind lspDataKind) tea.Cmd {
	s := &m.lsp
	if s.port == nil {
		return nil
	}
	doc := m.ed.Active()
	if doc == nil || docPath(doc) == "" || isLargeDoc(doc) {
		return nil
	}
	tr := s.tracks[docPath(doc)]
	if tr == nil || tr.state != lspOpen {
		return nil
	}
	if kind == lspDataHints {
		if !s.inlay || s.hintErr[m.lspLanguage(doc)] != "" {
			return nil
		}
		s.hintSeq++
		seq := s.hintSeq
		return tea.Tick(lspHintDebounce, func(time.Time) tea.Msg { return lspDataMsg{kind: lspDataHints, seq: seq} })
	}
	if kind == lspDataFolds {
		if s.foldErr[m.lspLanguage(doc)] != "" {
			return nil
		}
		s.foldSeq++
		seq := s.foldSeq
		return tea.Tick(lspHintDebounce, func(time.Time) tea.Msg { return lspDataMsg{kind: lspDataFolds, seq: seq} })
	}
	if s.tokenErr[m.lspLanguage(doc)] != "" {
		return nil
	}
	s.tokenSeq++
	seq := s.tokenSeq
	return tea.Tick(lspTokenDebounce, func(time.Time) tea.Msg { return lspDataMsg{kind: lspDataTokens, seq: seq} })
}

// lspDataRequest asks the port for the data the armed timer wanted. It runs in a
// command, because the port may wait on a server.
func (m *Model) lspDataRequest(kind lspDataKind) tea.Cmd {
	doc := m.ed.Active()
	if doc == nil {
		return nil
	}
	path := docPath(doc)
	if !m.lspIsOpen(path) {
		return nil
	}
	port := m.lsp.port
	switch kind {
	case lspDataHints:
		return func() tea.Msg {
			hints, err := port.InlayHints(path)
			return lspHintsDoneMsg{path: path, hints: hints, err: err}
		}
	case lspDataTokens:
		// Ask for the visible lines with a little padding, so a small scroll does
		// not need another round trip.
		top := doc.Top()
		first := max(top-lspTokenPadding, 0)
		last := top + m.focusedBodyRows() + lspTokenPadding
		return func() tea.Msg {
			tokens, err := port.SemanticTokens(path, first, last)
			return lspTokensDoneMsg{path: path, tokens: tokens, err: err}
		}
	case lspDataFolds:
		return func() tea.Msg {
			ranges, err := port.FoldingRanges(path)
			return lspFoldsDoneMsg{path: path, ranges: ranges, err: err}
		}
	}
	return nil
}

// lspTokenPadding is the number of lines a semantic-token request asks for above
// and below the viewport.
const lspTokenPadding = 20

// lspHints stores the hints of the document they were asked for. A server that does
// not serve inlay hints stops the refreshes for its language, and the toggle says
// why once; any other error is asked again at the next refresh. The reply of a
// document that is no longer open on its server is dropped.
func (m *Model) lspHints(msg lspHintsDoneMsg) {
	s := &m.lsp
	if msg.err != nil {
		if !errors.Is(msg.err, ErrLSPUnsupported) {
			return
		}
		doc, ok := m.lspDocFor(msg.path)
		if !ok {
			return
		}
		lang := m.lspLanguage(doc)
		if s.hintErr == nil {
			s.hintErr = make(map[string]string)
		}
		if s.hintErr[lang] == "" {
			s.hintErr[lang] = msg.err.Error()
			m.notice = "Inlay hints: " + msg.err.Error()
		}
		return
	}
	if !s.inlay || !m.lspIsOpen(msg.path) {
		return
	}
	if s.hints == nil {
		s.hints = make(map[string][]InlayHint)
	}
	if len(msg.hints) == 0 {
		delete(s.hints, msg.path)
		delete(s.renderCache, msg.path)
		return
	}
	s.hints[msg.path] = msg.hints
	delete(s.renderCache, msg.path)
}

// lspTokens stores the tokens of the document they were asked for. A server that
// does not serve them stops the refreshes for its language; any other error is asked
// again at the next refresh. The reply of a document that is no longer open on its
// server is dropped.
func (m *Model) lspTokens(msg lspTokensDoneMsg) {
	s := &m.lsp
	if msg.err != nil {
		if !errors.Is(msg.err, ErrLSPUnsupported) {
			return
		}
		doc, ok := m.lspDocFor(msg.path)
		if !ok {
			return
		}
		lang := m.lspLanguage(doc)
		if s.tokenErr == nil {
			s.tokenErr = make(map[string]string)
		}
		s.tokenErr[lang] = msg.err.Error()
		return
	}
	if !m.lspIsOpen(msg.path) {
		return
	}
	if s.tokens == nil {
		s.tokens = make(map[string][]SemanticToken)
	}
	if len(msg.tokens) == 0 {
		delete(s.tokens, msg.path)
		delete(s.renderCache, msg.path)
		return
	}
	s.tokens[msg.path] = msg.tokens
	delete(s.renderCache, msg.path)
}

// lspIsOpen reports whether the document at path is open on its server.
func (m *Model) lspIsOpen(path string) bool {
	tr := m.lsp.tracks[path]
	return tr != nil && tr.state == lspOpen
}

// lspDocFor returns the document of the open tab of the editor at path.
func (m *Model) lspDocFor(path string) (Document, bool) {
	tabs, ok := m.ed.(tabDocs)
	if !ok {
		return nil, false
	}
	for i := range len(m.ed.Tabs()) {
		doc := tabs.DocAt(i)
		if doc != nil && docPath(doc) == path {
			return doc, true
		}
	}
	return nil, false
}

// lspDataRefresh is the armed refresh timer firing: the newest timer of its kind
// starts the request, an older one does nothing.
func (m *Model) lspDataRefresh(msg lspDataMsg) tea.Cmd {
	switch msg.kind {
	case lspDataHints:
		if !m.lsp.inlay || msg.seq != m.lsp.hintSeq {
			return nil
		}
	case lspDataTokens:
		if msg.seq != m.lsp.tokenSeq {
			return nil
		}
	case lspDataFolds:
		if msg.seq != m.lsp.foldSeq {
			return nil
		}
	}
	return m.lspDataRequest(msg.kind)
}

// lspInlayHintCells renders one hint's cells with Fresh's spacing: a hint inside a
// line is inserted before a character and followed by a space, a hint at the line's end
// is wrapped in spaces, and the protocol's padding flags add one more space on the side
// they name.
func lspInlayHintCells(h InlayHint, lineLen int) string {
	text := h.Text
	if h.PaddingLeft {
		text = " " + text
	}
	if h.PaddingRight {
		text += " "
	}
	if h.Col >= lineLen {
		return " " + text + " "
	}
	return text + " "
}

// lspData wraps the pane's overlay hooks with the LSP data of doc: inlay
// hints as end-of-line virtual text and semantic tokens as styled spans. The hooks
// of the pane are composed, never replaced, so a plugin's decorations keep
// painting. The spans have priority -1: they paint below the plugin decorations
// (priority 0 and up) and above the syntax colors.
func sameSlice[T any](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	return len(a) == 0 || &a[0] == &b[0]
}

func (m *Model) lspDocCacheFor(path string, hints []InlayHint, tokens []SemanticToken) *lspDocRenderCache {
	if m.lsp.renderCache == nil {
		m.lsp.renderCache = make(map[string]*lspDocRenderCache)
	}
	rc := m.lsp.renderCache[path]
	if rc == nil || !sameSlice(rc.tokens, tokens) {
		var rawTokens map[int][]SemanticToken
		if len(tokens) > 0 {
			rawTokens = make(map[int][]SemanticToken, len(tokens))
			for _, tok := range tokens {
				rawTokens[tok.Line] = append(rawTokens[tok.Line], tok)
			}
		}
		var rawHints map[int][]InlayHint
		if rc != nil && sameSlice(rc.hints, hints) {
			rawHints = rc.rawHintsLn
		}
		rc = &lspDocRenderCache{
			tokens:      tokens,
			hints:       hints,
			rawTokensLn: rawTokens,
			rawHintsLn:  rawHints,
		}
		m.lsp.renderCache[path] = rc
	}
	if (rc.rawHintsLn == nil && len(hints) > 0) || !sameSlice(rc.hints, hints) {
		if len(hints) == 0 {
			rc.rawHintsLn = nil
		} else {
			rawHints := make(map[int][]InlayHint, len(hints))
			for _, h := range hints {
				if h.Line >= 0 {
					rawHints[h.Line] = append(rawHints[h.Line], h)
				}
			}
			rc.rawHintsLn = rawHints
		}
		rc.hints = hints
	}
	return rc
}

func (m *Model) lspData(pane editorpane.Pane, doc Document) editorpane.Pane {
	path := docPath(doc)
	hints := m.lsp.hints[path]
	tokens := m.lsp.tokens[path]
	if len(hints) == 0 && len(tokens) == 0 {
		return pane
	}
	rc := m.lspDocCacheFor(path, hints, tokens)
	if len(hints) > 0 {
		// Tier 2: build InlineHint cells lazily per visible line so off-screen lines
		// never allocate doc.Line strings on every paint.
		hintStyle := m.panes.Text
		hintStyle.Faint = true
		rawHintsLn := rc.rawHintsLn
		inner := pane.InlineHints
		pane.InlineHints = func(line int) []editorpane.InlineHint {
			raw := rawHintsLn[line]
			if len(raw) == 0 {
				if inner == nil {
					return nil
				}
				return inner(line)
			}
			if line < 0 || line >= doc.LineCount() {
				if inner == nil {
					return nil
				}
				return inner(line)
			}
			var lineLen int
			if ll, ok := doc.(interface{ LineLen(int) int }); ok {
				lineLen = ll.LineLen(line)
			} else {
				lineLen = utf8.RuneCountInString(doc.Line(line))
			}
			built := make([]editorpane.InlineHint, 0, len(raw))
			for _, h := range raw {
				built = append(built, editorpane.InlineHint{
					Col:   min(max(h.Col, 0), lineLen),
					Text:  lspInlayHintCells(h, lineLen),
					Style: hintStyle,
				})
			}
			if inner == nil {
				return built
			}
			return append(inner(line), built...)
		}
	}
	if len(tokens) > 0 {
		rawTokensLn := rc.rawTokensLn
		inner := pane.Overlays
		pane.Overlays = func(line int) []editorpane.StyledSpan {
			var out []editorpane.StyledSpan
			if inner != nil {
				out = append(out, inner(line)...)
			}
			for _, tok := range rawTokensLn[line] {
				out = append(out, editorpane.StyledSpan{
					Start: tok.Start, End: tok.End, Style: m.semanticTokenStyle(tok), Priority: -1,
				})
			}
			return out
		}
	}
	return pane
}

// semanticTokenStyle maps a semantic token to the cell style, using the theme's
// syntax colors (the pane's syntax styles) as Fresh does: the token type picks the
// color, and the modifiers adjust the face. A deprecated token takes the warning
// color, a declaration is bold, a readonly one is underlined and an async one is
// italic. These are the same theme keys the syntax highlighter uses, so a theme
// needs nothing new.
func (m *Model) semanticTokenStyle(tok SemanticToken) grid.Style {
	kind := syntax.KindVariable
	switch tok.Type {
	case "keyword", "modifier":
		kind = syntax.KindKeyword
	case "function", "method", "macro", "decorator":
		kind = syntax.KindFunction
	case "parameter", "variable", "property", "enumMember", "event", "label":
		kind = syntax.KindVariable
	case "type", "class", "interface", "struct", "typeParameter", "namespace", "enum":
		kind = syntax.KindType
	case "number":
		kind = syntax.KindConstant
	case "string", "regexp":
		kind = syntax.KindString
	case "operator":
		kind = syntax.KindOperator
	case "comment":
		kind = syntax.KindComment
	}
	st := m.panes.Syntax[kind]
	for _, mod := range tok.Modifiers {
		switch mod {
		case "deprecated":
			if m.panes.DiagWarning.FG != nil {
				st.FG, st.FGKey = m.panes.DiagWarning.FG, m.panes.DiagWarning.FGKey
			}
		case "declaration":
			st.Bold = true
		case "readonly":
			st.Underline = true
		case "async":
			st.Italic = true
		}
	}
	return st
}

// lspFolds stores the server's folding ranges and pushes them into the editor,
// which merges them with its indentation folds. A language whose server does not
// serve folding ranges stops the refreshes for that language; any other error is
// asked again at the next refresh. The reply of a document that is no longer open on
// its server is dropped.
func (m *Model) lspFolds(msg lspFoldsDoneMsg) {
	s := &m.lsp
	if msg.err != nil {
		if !errors.Is(msg.err, ErrLSPUnsupported) {
			return
		}
		doc, ok := m.lspDocFor(msg.path)
		if !ok {
			return
		}
		lang := m.lspLanguage(doc)
		if s.foldErr == nil {
			s.foldErr = make(map[string]string)
		}
		if s.foldErr[lang] == "" {
			s.foldErr[lang] = msg.err.Error()
		}
		return
	}
	setter, ok := m.ed.(externalFoldSetter)
	if !ok || !m.lspIsOpen(msg.path) {
		return
	}
	ranges := make([]fold.Range, 0, len(msg.ranges))
	for _, r := range msg.ranges {
		ranges = append(ranges, fold.Range{Start: r.StartLine, End: r.EndLine})
	}
	setter.SetExternalFolds(msg.path, ranges)
}

// externalFoldSetter is the optional editor part that takes a language server's
// folding ranges. The app adapter implements it; the editor merges them with its
// indentation folds, so the gutter and the fold actions see one set.
type externalFoldSetter interface {
	SetExternalFolds(path string, ranges []fold.Range)
}

// lspDropData forgets the LSP paint data of a document that closed: its inlay
// hints, semantic tokens and external folding ranges. A later open asks for them
// again.
func (m *Model) lspDropData(path string) {
	delete(m.lsp.hints, path)
	delete(m.lsp.tokens, path)
	delete(m.lsp.tokenTop, path)
	delete(m.lsp.renderCache, path)
	if setter, ok := m.ed.(externalFoldSetter); ok {
		setter.SetExternalFolds(path, nil)
	}
}
