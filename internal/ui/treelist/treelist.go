// Package treelist is a scrollable two-level list (groups with child rows)
// with collapse/expand and marking. It comes from soulterm.
//
// Rows are identified by caller-supplied stable IDs, so expansion and marks
// survive data refreshes from polling.
package treelist

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"github.com/nrcrast/idelia/internal/ui/theme"
)

// Item is a child row.
type Item struct {
	ID   string
	Data any
}

// Group is a top-level row with optional children.
type Group struct {
	ID       string
	Data     any
	Children []Item
	// Section names who the group belongs to (for example a username).
	// NextSection and PrevSection jump between runs of groups whose
	// Section differs.
	Section string
	// Heading is a line above the group that the cursor passes over.
	Heading string
}

// Row is one visible line of the list.
type Row struct {
	ID       string
	Data     any
	IsGroup  bool
	Group    int // index of the group (for children: the parent)
	Child    int // index within the group, -1 for a group row
	Expanded bool
	Marked   bool
	// Styled is set while rendering when the row is drawn in the normal
	// style (not the cursor row, not marked), so the renderer may colour
	// parts of it. Other rows must be plain text: inner colour codes would
	// cut the row's own highlight short.
	Styled bool
}

// RenderFunc returns the text for a row (without cursor or mark styling).
// width is the space available after the list's own prefix.
type RenderFunc func(r Row, width int) string

// Model is the list state.
type Model struct {
	// Stay keeps the cursor near its place when its row goes away; otherwise it
	// goes to the top.
	Stay bool

	// Airy puts an empty line above each heading but the first.
	Airy bool

	groups   []Group
	expanded map[string]bool
	marked   map[string]bool
	rows     []Row
	cursor   int
	offset   int
	height   int
	render   RenderFunc

	// KeepHiddenMarks keeps marks on rows that SetGroups removes, so they
	// come back marked if a later SetGroups shows them again (for example
	// when a filter changes). Hidden rows are never in MarkedItems.
	KeepHiddenMarks bool

	// Flat leaves out the mark and expander columns, for a plain list
	// whose rows the render function draws whole.
	Flat bool

	// IsChosen marks rows from outside, in addition to the list's own marks.
	IsChosen func(Row) bool
}

// New returns an empty list that renders rows with render.
func New(render RenderFunc) Model {
	if render == nil {
		render = func(r Row, _ int) string { return r.ID }
	}
	return Model{expanded: map[string]bool{}, marked: map[string]bool{}, render: render, height: 10}
}

// SetGroups replaces the data. Expansion state, marks and the cursor
// position (by row ID) are kept where the IDs still exist. New groups
// start collapsed.
func (m *Model) SetGroups(groups []Group) {
	var curID string
	var next []string // the rows from the cursor on
	if m.cursor < len(m.rows) {
		curID = m.rows[m.cursor].ID
		for _, r := range m.rows[m.cursor:] {
			next = append(next, r.ID)
		}
	}
	was := m.cursor
	m.groups = groups

	// Drop state for IDs that no longer exist.
	live := map[string]bool{}
	for _, g := range groups {
		live[g.ID] = true
		for _, c := range g.Children {
			live[c.ID] = true
		}
	}
	for id := range m.expanded {
		if !live[id] {
			delete(m.expanded, id)
		}
	}
	if !m.KeepHiddenMarks {
		for id := range m.marked {
			if !live[id] {
				delete(m.marked, id)
			}
		}
	}
	m.syncGroupMarks()

	m.rebuild()
	m.cursor = 0
	at := make(map[string]int, len(m.rows))
	for i, r := range m.rows {
		at[r.ID] = i
	}
	if i, ok := at[curID]; ok {
		m.cursor = i
	} else if m.Stay && curID != "" {
		m.cursor = was // the last row, if there are fewer
		for _, id := range next {
			if i, ok := at[id]; ok {
				m.cursor = i
				break
			}
		}
	}
	m.clamp()
}

func (m *Model) rebuild() {
	m.rows = m.rows[:0]
	for gi, g := range m.groups {
		exp := m.expanded[g.ID]
		m.rows = append(m.rows, Row{ID: g.ID, Data: g.Data, IsGroup: true, Group: gi, Child: -1, Expanded: exp, Marked: m.marked[g.ID]})
		if !exp {
			continue
		}
		for ci, c := range g.Children {
			m.rows = append(m.rows, Row{ID: c.ID, Data: c.Data, Group: gi, Child: ci, Marked: m.marked[c.ID]})
		}
	}
}

// SetHeight sets the number of visible rows.
func (m *Model) SetHeight(h int) {
	if h < 1 {
		h = 1
	}
	m.height = h
	m.clamp()
}

// Rows returns all visible rows (expanded children included).
func (m Model) Rows() []Row { return m.rows }

// Len returns the number of visible rows.
func (m Model) Len() int { return len(m.rows) }

// Cursor returns the cursor row index.
func (m Model) Cursor() int { return m.cursor }

// lines returns how many lines a row takes.
func (m Model) lines(i int) int {
	if r := m.rows[i]; r.IsGroup && m.groups[r.Group].Heading != "" {
		return 2 + m.gap(i)
	}
	return 1
}

// gap returns how many empty lines are above a row, unless it is the first
// shown.
func (m Model) gap(i int) int {
	if r := m.rows[i]; m.Airy && i > 0 && r.IsGroup && m.groups[r.Group].Heading != "" {
		return 1
	}
	return 0
}

// CursorLine returns the line of the view on which the cursor row is.
func (m Model) CursorLine() int {
	n := 0
	for i := m.offset; i <= m.cursor && i < len(m.rows); i++ {
		n += m.lines(i)
	}
	if n > 0 {
		n -= m.gap(m.offset)
	}
	return min(max(n-1, 0), max(m.height-1, 0))
}

// Thumb returns the part of the view's lines, from and to, that tells which
// part of the list is shown. Both are 0 if all of it is.
func (m Model) Thumb() (from, to int) {
	n, shown := len(m.rows), m.end(m.offset)-m.offset
	if n == 0 || shown >= n {
		return 0, 0
	}
	size := max(m.height*shown/n, 1)
	from = 0
	if last := m.last(); last > 0 {
		from = (m.height - size) * m.offset / last
	}
	return from, from + size
}

// end returns the index after the last row that fits if from is the first: at
// least one.
func (m Model) end(from int) int {
	i := from
	left := m.height
	if from < len(m.rows) {
		left += m.gap(from)
	}
	for ; i < len(m.rows); i++ {
		if left -= m.lines(i); left < 0 {
			break
		}
	}
	return min(max(i, from+1), len(m.rows))
}

// last returns the offset at which the last row is at the bottom.
func (m Model) last() int {
	i := len(m.rows)
	for left := m.height; i > 0; i-- {
		if left -= m.lines(i - 1); left+m.gap(i-1) < 0 {
			break
		}
	}
	return max(min(i, len(m.rows)-1), 0)
}

// Offset returns the index of the first row shown.
func (m Model) Offset() int { return m.offset }

// Current returns the row under the cursor.
func (m Model) Current() (Row, bool) {
	if m.cursor < len(m.rows) {
		return m.rows[m.cursor], true
	}
	return Row{}, false
}

// AtTop reports whether the cursor is on the first row (or the list is empty).
func (m Model) AtTop() bool { return m.cursor == 0 }

// Up moves the cursor up one row.
func (m *Model) Up() {
	if m.cursor > 0 {
		m.cursor--
	}
	m.clamp()
}

// Down moves the cursor down one row, stopping at the last row.
func (m *Model) Down() {
	if m.cursor < len(m.rows)-1 {
		m.cursor++
	}
	m.clamp()
}

func (m Model) page() int { return max(m.end(m.offset)-m.offset, 1) }

// PageDown and PageUp move the cursor by one screen.
func (m *Model) PageDown() {
	m.cursor = min(m.cursor+m.page(), max(len(m.rows)-1, 0))
	m.clamp()
}

func (m *Model) PageUp() {
	m.cursor = max(m.cursor-m.page(), 0)
	m.clamp()
}

// Top and Bottom move the cursor to the first and last row.
func (m *Model) Top() {
	m.cursor = 0
	m.clamp()
}

func (m *Model) Bottom() {
	m.cursor = max(len(m.rows)-1, 0)
	m.clamp()
}

// Toggle expands or collapses the group under the cursor. On a child row
// it collapses the parent and moves the cursor to the group row.
func (m *Model) Toggle() {
	r, ok := m.Current()
	if !ok {
		return
	}
	g := m.groups[r.Group]
	if r.IsGroup {
		m.expanded[g.ID] = !m.expanded[g.ID]
		m.rebuild()
		m.clamp()
		return
	}
	m.expanded[g.ID] = false
	m.rebuild()
	for i, row := range m.rows {
		if row.ID == g.ID {
			m.cursor = i
			break
		}
	}
	m.clamp()
}

// Select moves the cursor to the visible row with the given ID and reports
// whether it was found.
func (m *Model) Select(id string) bool {
	for i, r := range m.rows {
		if r.ID == id {
			m.cursor = i
			m.clamp()
			return true
		}
	}
	return false
}

func (m *Model) selectGroup(gi int) {
	for i, r := range m.rows {
		if r.IsGroup && r.Group == gi {
			m.cursor = i
			break
		}
	}
	m.clamp()
}

// ExpandAll expands every group that has children, keeping the cursor on
// the same row.
func (m *Model) ExpandAll() {
	r, ok := m.Current()
	for _, g := range m.groups {
		if len(g.Children) > 0 {
			m.expanded[g.ID] = true
		}
	}
	m.rebuild()
	if ok {
		m.Select(r.ID)
	}
}

// CollapseAll collapses every group and moves the cursor to the group that
// contained it.
func (m *Model) CollapseAll() {
	r, ok := m.Current()
	m.expanded = map[string]bool{}
	m.rebuild()
	if ok {
		m.selectGroup(r.Group)
	}
}

// NextSection moves the cursor to the next group whose Section differs from
// the current row's. It does nothing when there is none.
func (m *Model) NextSection() {
	r, ok := m.Current()
	if !ok {
		return
	}
	sec := m.groups[r.Group].Section
	for gi := r.Group + 1; gi < len(m.groups); gi++ {
		if m.groups[gi].Section != sec {
			m.selectGroup(gi)
			m.scrollCursorToTop()
			return
		}
	}
}

// scrollCursorToTop scrolls so the cursor row is the first one shown (as
// far as the list allows), so what follows it is in view.
func (m *Model) scrollCursorToTop() {
	m.offset = m.cursor
	m.clamp()
}

// PrevSection moves the cursor to the first group of the run of groups
// before the current row's run. It does nothing when there is none.
func (m *Model) PrevSection() {
	r, ok := m.Current()
	if !ok {
		return
	}
	start := r.Group
	sec := m.groups[start].Section
	for start > 0 && m.groups[start-1].Section == sec {
		start--
	}
	if start == 0 {
		return
	}
	j := start - 1
	prev := m.groups[j].Section
	for j > 0 && m.groups[j-1].Section == prev {
		j--
	}
	m.selectGroup(j)
	m.scrollCursorToTop()
}

// ToggleMark marks or unmarks the row under the cursor. Marking a group
// marks all its children; a group counts as marked when all its children are.
func (m *Model) ToggleMark() {
	r, ok := m.Current()
	if !ok {
		return
	}
	g := m.groups[r.Group]
	if r.IsGroup {
		v := !m.marked[g.ID]
		m.set(g.ID, v)
		for _, c := range g.Children {
			m.set(c.ID, v)
		}
	} else {
		m.set(r.ID, !m.marked[r.ID])
		all := len(g.Children) > 0
		for _, c := range g.Children {
			if !m.marked[c.ID] {
				all = false
				break
			}
		}
		m.set(g.ID, all)
	}
	m.rebuild()
}

func (m *Model) set(id string, v bool) {
	if v {
		m.marked[id] = true
	} else {
		delete(m.marked, id)
	}
}

// IsMarked reports whether the row with the given ID is marked.
func (m Model) IsMarked(id string) bool { return m.marked[id] }

// MarkedItems returns the IDs of marked leaf rows: marked children, and
// marked groups that have no children, in display order.
func (m Model) MarkedItems() []string {
	var ids []string
	for _, g := range m.groups {
		if len(g.Children) == 0 {
			if m.marked[g.ID] {
				ids = append(ids, g.ID)
			}
			continue
		}
		for _, c := range g.Children {
			if m.marked[c.ID] {
				ids = append(ids, c.ID)
			}
		}
	}
	return ids
}

// Unmark removes the marks from the given rows; a group stays marked only
// while all its children are.
func (m *Model) Unmark(ids ...string) {
	for _, id := range ids {
		delete(m.marked, id)
	}
	m.syncGroupMarks()
	m.rebuild()
}

// syncGroupMarks marks each group with children exactly when all its
// (current) children are marked.
func (m *Model) syncGroupMarks() {
	for _, g := range m.groups {
		if len(g.Children) == 0 {
			continue
		}
		all := true
		for _, c := range g.Children {
			if !m.marked[c.ID] {
				all = false
				break
			}
		}
		m.set(g.ID, all)
	}
}

// Marks returns every marked ID, groups and rows hidden by SetGroups
// included, in no particular order: what SetMarks needs to put them back.
func (m Model) Marks() []string {
	ids := make([]string, 0, len(m.marked))
	for id := range m.marked {
		ids = append(ids, id)
	}
	return ids
}

// SetMarks replaces the marks with ids (as returned by Marks).
func (m *Model) SetMarks(ids []string) {
	m.marked = make(map[string]bool, len(ids))
	for _, id := range ids {
		m.marked[id] = true
	}
	m.syncGroupMarks()
	m.rebuild()
}

// ClearMarks unmarks everything.
func (m *Model) ClearMarks() {
	m.marked = map[string]bool{}
	m.rebuild()
}

// Click handles a left click on visible line y (0 = first visible row):
// the cursor moves there, and clicking a group row also toggles it.
func (m *Model) Click(y int) {
	if y < 0 || y >= m.height {
		return
	}
	i := m.offset
	if i < len(m.rows) {
		y += m.gap(i)
	}
	for ; i < len(m.rows); i++ {
		if y -= m.lines(i); y < 0 {
			break
		}
	}
	if i >= len(m.rows) {
		return
	}
	m.cursor = i // also for the heading above it
	if m.rows[i].IsGroup {
		m.Toggle()
		return
	}
	m.clamp()
}

// Scroll moves the view by delta rows (negative = up), keeping the cursor
// inside the view.
func (m *Model) Scroll(delta int) {
	m.offset = min(max(m.offset+delta, 0), m.last())
	if m.cursor < m.offset {
		m.cursor = m.offset
	}
	if e := m.end(m.offset); m.cursor >= e {
		m.cursor = max(e-1, 0)
	}
}

// clamp keeps the cursor in range and visible.
func (m *Model) clamp() {
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	m.offset = max(m.offset, m.cursor-m.height+1, 0)
	for m.offset < m.cursor && m.cursor >= m.end(m.offset) {
		m.offset++
	}
	m.offset = min(m.offset, m.last())
}

// View renders the visible rows. focused controls cursor highlighting.
func (m Model) View(th theme.Theme, width int, focused bool) string {
	heading := lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	normal := lipgloss.NewStyle().Foreground(th.Fg)
	marked := lipgloss.NewStyle().Foreground(th.Marked)
	cursor := lipgloss.NewStyle().Foreground(th.SelectedFg).Background(th.SelectedBg)
	cursorBlur := lipgloss.NewStyle().Foreground(th.Fg).Background(th.QuietBg)
	if lipgloss.ColorProfile() == termenv.ANSI { // too few colours for a quiet one
		cursorBlur = lipgloss.NewStyle().Reverse(true)
	}

	lines := make([]string, 0, m.height)
	for i := m.offset; i < m.end(m.offset); i++ {
		r := m.rows[i]
		if i > m.offset && m.gap(i) > 0 {
			lines = append(lines, strings.Repeat(" ", width))
		}
		if m.lines(i) > 1 && len(lines)+2 <= m.height {
			text := ansi.Truncate(" "+m.groups[r.Group].Heading, width, "…")
			lines = append(lines, heading.Render(text+strings.Repeat(" ", max(width-lipgloss.Width(text), 0))))
		}
		r.Marked = r.Marked || m.IsChosen != nil && m.IsChosen(r)
		mark := " "
		if r.Marked {
			mark = "*"
		}
		var prefix string
		switch {
		case m.Flat:
		case r.IsGroup && len(m.groups[r.Group].Children) == 0:
			prefix = mark + "   "
		case r.IsGroup && r.Expanded:
			prefix = mark + " - "
		case r.IsGroup:
			prefix = mark + " + "
		default:
			prefix = mark + "     "
		}
		r.Styled = !r.Marked && i != m.cursor
		text := prefix + m.render(r, max(width-lipgloss.Width(prefix), 0))
		if m.Flat && r.Marked { // in the first free cell
			text = strings.Replace(text, " ", "*", 1)
		}
		text = lipgloss.NewStyle().MaxWidth(width).Render(text)
		pad := strings.Repeat(" ", max(width-lipgloss.Width(text), 0))

		st := normal
		if r.Marked {
			st = marked
		}
		if i == m.cursor {
			st = cursorBlur
			if focused {
				st = cursor
			}
		}
		lines = append(lines, st.Render(text+pad))
	}
	for len(lines) < m.height {
		lines = append(lines, strings.Repeat(" ", width))
	}
	return strings.Join(lines, "\n")
}
