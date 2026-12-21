package editorpane

// LineLayouts holds immutable geometry for ordinary lines on the UI goroutine.
// A line's location is immaterial, so inserting lines or undoing an edit can
// reuse geometry without shifting indexes or retaining buffer references.
type LineLayouts struct {
	entries map[geometryKey]*line
	order   []geometryKey
	next    int
}

const maxLayouts = 512

type geometryKey struct {
	text       string
	wrapW, tab int
	wrap, hang bool
}

func (f frame) lineLayouts() *LineLayouts {
	// Composed pages depend on surrounding lines and caret reveal state.
	// Disk-backed documents and long segments have their own bounded windows.
	if f.pageOn && f.pageMarkdown || isLarge(f.doc) {
		return nil
	}
	if d, ok := f.doc.(interface{ LineLayouts() *LineLayouts }); ok {
		return d.LineLayouts()
	}
	return nil
}

// Look up before computing. A compute callback here would capture the entire
// frame and move it to the heap even for a cache hit.
func (f frame) cachedLayout(c *LineLayouts, i int, styled bool) line {
	text := f.doc.Line(i)
	key := geometryKey{text: text, wrapW: f.wrapW, tab: f.tab, wrap: f.wrap, hang: f.fx.hang}
	ln := c.entries[key]
	if ln == nil {
		base := f.layoutText(i, text, 0, false, nil, false)
		// Avoid retaining unusually wide expansions, for example lines of tabs.
		if len(base.geom) <= LongLineRunes {
			c.put(key, &base)
		}
		ln = &base
	}
	if styled {
		return f.styleLine(i, text, *ln)
	}
	return *ln
}

func (c *LineLayouts) put(key geometryKey, ln *line) {
	if c.entries == nil {
		c.entries = make(map[geometryKey]*line)
	}
	if len(c.order) < maxLayouts {
		c.order = append(c.order, key)
	} else {
		delete(c.entries, c.order[c.next])
		c.order[c.next] = key
		c.next = (c.next + 1) % maxLayouts
	}
	c.entries[key] = ln
}
