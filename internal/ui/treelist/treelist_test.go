package treelist

import (
	"fmt"
	"github.com/charmbracelet/colorprofile"
	"reflect"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/nrcrast/idelia/internal/ui/theme"
)

// groups returns n groups "g0".."gN", each with k children "gI/cJ".
func groups(n, k int) []Group {
	var gs []Group
	for i := 0; i < n; i++ {
		g := Group{ID: fmt.Sprintf("g%d", i)}
		for j := 0; j < k; j++ {
			g.Children = append(g.Children, Item{ID: fmt.Sprintf("g%d/c%d", i, j)})
		}
		gs = append(gs, g)
	}
	return gs
}

func ids(m Model) []string {
	var out []string
	for _, r := range m.Rows() {
		out = append(out, r.ID)
	}
	return out
}

func TestStartsCollapsed(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(3, 2))
	if got := ids(m); !reflect.DeepEqual(got, []string{"g0", "g1", "g2"}) {
		t.Fatalf("rows = %v", got)
	}
}

func TestExpandGroup(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(2, 2))
	m.Toggle()
	if got := ids(m); !reflect.DeepEqual(got, []string{"g0", "g0/c0", "g0/c1", "g1"}) {
		t.Fatalf("rows = %v", got)
	}
	m.Toggle()
	if m.Len() != 2 {
		t.Fatalf("collapse: rows = %v", ids(m))
	}
}

func TestCollapseFromChild(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(2, 3))
	m.Down()
	m.Toggle() // expand g1
	m.Down()
	m.Down() // on g1/c1
	if r, _ := m.Current(); r.ID != "g1/c1" {
		t.Fatalf("cursor on %s", r.ID)
	}
	m.Toggle()
	if r, _ := m.Current(); r.ID != "g1" || m.Len() != 2 {
		t.Fatalf("cursor on %s, rows %v", r.ID, ids(m))
	}
}

func TestCursorBoundsAndAtTop(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(3, 0))
	if !m.AtTop() {
		t.Fatal("should start at top")
	}
	m.Up()
	if m.Cursor() != 0 {
		t.Fatal("up at top moved")
	}
	for i := 0; i < 10; i++ {
		m.Down()
	}
	if m.Cursor() != 2 {
		t.Fatalf("down past end: cursor = %d", m.Cursor())
	}
}

func TestScrollKeepsCursorVisible(t *testing.T) {
	m := New(nil)
	m.SetHeight(3)
	m.SetGroups(groups(10, 0))
	for i := 0; i < 5; i++ {
		m.Down()
	}
	if m.Cursor() != 5 || m.Offset() != 3 {
		t.Fatalf("cursor %d offset %d", m.Cursor(), m.Offset())
	}
	for i := 0; i < 5; i++ {
		m.Up()
	}
	if m.Offset() != 0 {
		t.Fatalf("offset %d", m.Offset())
	}
	m.Scroll(4)
	if m.Offset() != 4 || m.Cursor() != 4 {
		t.Fatalf("wheel: cursor %d offset %d", m.Cursor(), m.Offset())
	}
	m.Scroll(100)
	if m.Offset() != 7 || m.Cursor() < 7 {
		t.Fatalf("wheel past end: cursor %d offset %d", m.Cursor(), m.Offset())
	}
	m.Scroll(-100)
	if m.Offset() != 0 || m.Cursor() > 2 {
		t.Fatalf("wheel to top: cursor %d offset %d", m.Cursor(), m.Offset())
	}
	m.PageDown() // cursor 2 + one page of 3
	if m.Cursor() != 5 {
		t.Fatalf("pagedown: cursor %d", m.Cursor())
	}
}

func TestMarkGroupMarksChildren(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(2, 3))
	m.ToggleMark()
	if got := m.MarkedItems(); !reflect.DeepEqual(got, []string{"g0/c0", "g0/c1", "g0/c2"}) {
		t.Fatalf("marked = %v", got)
	}
	m.Toggle()
	for _, r := range m.Rows()[:4] {
		if !r.Marked {
			t.Errorf("%s not shown as marked", r.ID)
		}
	}
	m.ToggleMark() // unmark group
	if len(m.MarkedItems()) != 0 {
		t.Fatalf("unmark group left %v", m.MarkedItems())
	}
}

func TestMarkChildAndUnmark(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(1, 2))
	m.Toggle()
	m.Down()
	m.ToggleMark()
	if !m.IsMarked("g0/c0") || m.IsMarked("g0") {
		t.Fatal("child mark wrong")
	}
	m.Down()
	m.ToggleMark()
	if !m.IsMarked("g0") {
		t.Fatal("group should be marked when all children are")
	}
	m.ToggleMark()
	if m.IsMarked("g0/c1") || m.IsMarked("g0") {
		t.Fatal("unmark failed")
	}
}

func TestChildlessGroupMark(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(2, 0))
	m.Down()
	m.ToggleMark()
	if got := m.MarkedItems(); !reflect.DeepEqual(got, []string{"g1"}) {
		t.Fatalf("marked = %v", got)
	}
	m.ClearMarks()
	if len(m.MarkedItems()) != 0 {
		t.Fatal("ClearMarks failed")
	}
}

func TestStateSurvivesRefresh(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(3, 2))
	m.Down()
	m.Toggle() // expand g1
	m.Down()
	m.ToggleMark() // mark g1/c0
	// Refresh: new group inserted at the front, g2 removed.
	gs := groups(2, 2)
	gs = append([]Group{{ID: "new"}}, gs...)
	m.SetGroups(gs)
	if r, _ := m.Current(); r.ID != "g1/c0" {
		t.Fatalf("cursor moved to %s", r.ID)
	}
	if !m.IsMarked("g1/c0") {
		t.Fatal("mark lost")
	}
	if got := ids(m); !reflect.DeepEqual(got, []string{"new", "g0", "g1", "g1/c0", "g1/c1"}) {
		t.Fatalf("rows = %v", got)
	}
	m.SetGroups(nil)
	if m.Len() != 0 || len(m.MarkedItems()) != 0 {
		t.Fatal("empty refresh kept rows/marks")
	}
	m.Down()
	m.Toggle()
	m.ToggleMark() // must not panic on empty
}

func TestClick(t *testing.T) {
	m := New(nil)
	m.SetHeight(3)
	m.SetGroups(groups(5, 1))
	m.Scroll(2)
	m.Click(1) // visible line 1 = row 3 = g3: cursor + toggle
	if r, _ := m.Current(); r.ID != "g3" || !r.Expanded {
		t.Fatalf("click: %+v", r)
	}
	m.Click(50) // outside: ignored
	if r, _ := m.Current(); r.ID != "g3" {
		t.Fatal("out-of-range click moved cursor")
	}
}

func TestViewShowsMarkersAndHeight(t *testing.T) {
	th, _ := theme.Get("default", theme.Terminal{Dark: true})
	m := New(func(r Row, w int) string { return "row " + r.ID })
	m.SetHeight(5)
	m.SetGroups(groups(2, 1))
	m.ToggleMark()
	m.Toggle()
	out := m.View(th, 30, true)
	lines := strings.Split(out, "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d lines, want 5", len(lines))
	}
	if !strings.Contains(lines[0], "* - row g0") || !strings.Contains(lines[1], "*     row g0/c0") || !strings.Contains(lines[2], "  + row g1") {
		t.Fatalf("unexpected view:\n%s", out)
	}
}

func TestUnmark(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(2, 2))
	m.ToggleMark() // g0 + children
	m.Down()
	m.ToggleMark() // g1 + children
	m.Unmark("g0/c1", "g1/c0", "g1/c1")
	if got := m.MarkedItems(); !reflect.DeepEqual(got, []string{"g0/c0"}) {
		t.Fatalf("marked = %v", got)
	}
	if m.IsMarked("g0") || m.IsMarked("g1") {
		t.Fatal("groups should no longer be fully marked")
	}
}

func cur(m Model) string {
	r, _ := m.Current()
	return r.ID
}

func TestExpandCollapseAll(t *testing.T) {
	m := New(nil)
	m.SetHeight(100)
	m.SetGroups(groups(38, 2))
	m.ExpandAll()
	if m.Len() != 38*3 {
		t.Fatalf("expand all: %d rows", m.Len())
	}
	if cur(m) != "g0" {
		t.Fatalf("cursor moved on expand: %s", cur(m))
	}
	m.Select("g2/c1") // a file in the third group
	m.CollapseAll()
	if m.Len() != 38 || cur(m) != "g2" {
		t.Fatalf("collapse all: %d rows, cursor %s", m.Len(), cur(m))
	}
	// empty list is safe
	e := New(nil)
	e.ExpandAll()
	e.CollapseAll()
	e.NextSection()
	e.PrevSection()
}

func sectioned() Model {
	gs := groups(6, 2)
	for i, s := range []string{"alice", "alice", "alice", "bob", "bob", "bar99"} {
		gs[i].Section = s
	}
	m := New(nil)
	m.SetHeight(4)
	m.SetGroups(gs)
	m.ExpandAll()
	return m
}

func TestNextSection(t *testing.T) {
	m := sectioned()
	m.Select("g0/c0") // a file in alice's first folder
	m.NextSection()
	if cur(m) != "g3" {
		t.Fatalf("] from alice -> %s, want g3 (bob)", cur(m))
	}
	if m.Offset() > m.Cursor() || m.Cursor() >= m.Offset()+4 {
		t.Fatal("cursor not scrolled into view")
	}
	m.NextSection()
	if cur(m) != "g5" {
		t.Fatalf("] from bob -> %s", cur(m))
	}
	m.NextSection()
	if cur(m) != "g5" {
		t.Fatalf("] on last user moved to %s", cur(m))
	}
	// works collapsed too
	m.CollapseAll()
	m.Select("g1")
	m.NextSection()
	if cur(m) != "g3" {
		t.Fatalf("collapsed ] -> %s", cur(m))
	}
}

func TestPrevSection(t *testing.T) {
	m := sectioned()
	m.Select("g4") // bob's second group
	m.PrevSection()
	if cur(m) != "g0" {
		t.Fatalf("[ from bob -> %s, want g0 (alice's first)", cur(m))
	}
	m.PrevSection()
	if cur(m) != "g0" {
		t.Fatalf("[ on first user moved to %s", cur(m))
	}
	m.Select("g5/c1")
	m.PrevSection()
	if cur(m) != "g3" {
		t.Fatalf("[ from bar99 file -> %s", cur(m))
	}
}

func TestKeepHiddenMarks(t *testing.T) {
	m := New(nil)
	m.KeepHiddenMarks = true
	all := groups(2, 2)
	m.SetGroups(all)
	m.ToggleMark() // g0 and its children
	m.SetGroups(all[1:])
	if len(m.MarkedItems()) != 0 {
		t.Fatalf("hidden rows counted: %v", m.MarkedItems())
	}
	m.SetGroups(all)
	if got := m.MarkedItems(); !reflect.DeepEqual(got, []string{"g0/c0", "g0/c1"}) || !m.IsMarked("g0") {
		t.Fatalf("marks not restored: %v", got)
	}
	// a group showing only some of its (marked) children is still fully marked
	partial := []Group{{ID: "g0", Children: all[0].Children[:1]}}
	m.SetGroups(partial)
	if !m.IsMarked("g0") {
		t.Fatal("group with all visible children marked should be marked")
	}
	// without the option, hidden marks are dropped (Downloads behaviour)
	d := New(nil)
	d.SetGroups(all)
	d.ToggleMark()
	d.SetGroups(all[1:])
	d.SetGroups(all)
	if len(d.MarkedItems()) != 0 {
		t.Fatal("marks should be dropped by default")
	}
}

func TestFlatHasNoPrefix(t *testing.T) {
	th, _ := theme.Get("default", theme.Terminal{Dark: true})
	m := New(func(r Row, w int) string { return r.ID })
	m.Flat = true
	m.SetGroups([]Group{{ID: "one"}, {ID: "two"}})
	m.SetHeight(2)
	lines := strings.Split(ansi.Strip(m.View(th, 10, false)), "\n")
	if !strings.HasPrefix(lines[0], "one") || !strings.HasPrefix(lines[1], "two") {
		t.Fatalf("flat rows: %q", lines)
	}
}

func TestTopBottom(t *testing.T) {
	m := New(nil)
	m.SetGroups(groups(30, 0))
	m.SetHeight(5)
	m.Bottom()
	if m.Cursor() != 29 || m.Offset() != 25 {
		t.Fatalf("bottom: cursor %d offset %d", m.Cursor(), m.Offset())
	}
	m.Top()
	if m.Cursor() != 0 || m.Offset() != 0 {
		t.Fatalf("top: cursor %d offset %d", m.Cursor(), m.Offset())
	}
	empty := New(nil)
	empty.Bottom()
	empty.Top()
	if empty.Cursor() != 0 {
		t.Fatal("empty list")
	}
}

func TestSectionJumpScrollsGroupToTop(t *testing.T) {
	gs := groups(4, 10)
	for i, sec := range []string{"a", "b", "c", "d"} {
		gs[i].Section = sec
	}
	m := New(nil)
	m.SetHeight(5)
	m.SetGroups(gs)
	m.ExpandAll() // 44 rows: each group then its 10 files
	m.NextSection()
	if cur(m) != "g1" || m.Offset() != m.Cursor() {
		t.Fatalf("] -> %s at offset %d, cursor %d; want the group as the top row", cur(m), m.Offset(), m.Cursor())
	}
	m.NextSection()
	m.PrevSection()
	if cur(m) != "g1" || m.Offset() != m.Cursor() {
		t.Fatalf("[ -> %s at offset %d, cursor %d", cur(m), m.Offset(), m.Cursor())
	}
	m.Bottom()
	m.PrevSection() // from d's last file, [ goes to c
	if cur(m) != "g2" || m.Offset() != m.Cursor() {
		t.Fatalf("[ from the end -> %s at offset %d", cur(m), m.Offset())
	}
	m.NextSection()
	if cur(m) != "g3" || m.Offset() != m.Cursor() {
		t.Fatalf("last group: offset %d, cursor %d", m.Offset(), m.Cursor())
	}
	// collapsed, the last groups can't scroll to the top: they go as high as they can
	m.CollapseAll() // 4 rows, height 5
	m.Top()
	m.NextSection()
	if cur(m) != "g1" || m.Offset() != 0 {
		t.Fatalf("short list scrolled: offset %d", m.Offset())
	}
}

func TestMarksRoundTripIncludingHidden(t *testing.T) {
	m := New(nil)
	m.KeepHiddenMarks = true
	m.SetGroups(groups(2, 2))
	m.ToggleMark()                // g0 and its children
	m.SetGroups(groups(1, 2)[:0]) // everything hidden
	saved := m.Marks()
	m.ClearMarks()
	m.SetGroups(groups(2, 2))
	if len(m.MarkedItems()) != 0 {
		t.Fatal("marks not cleared")
	}
	m.SetMarks(saved)
	if got := m.MarkedItems(); !reflect.DeepEqual(got, []string{"g0/c0", "g0/c1"}) {
		t.Fatalf("restored %v", got)
	}
	if !m.IsMarked("g0") || m.IsMarked("g1") {
		t.Fatal("group marks not restored")
	}
}

func TestStay(t *testing.T) {
	gs := func(ids string) (out []Group) {
		for _, c := range ids {
			out = append(out, Group{ID: string(c)})
		}
		return out
	}
	for _, c := range []struct {
		stay     bool
		to, want string
	}{{true, "abde", "d"}, {true, "abe", "e"}, {true, "ab", "b"}, {true, "xcy", "c"}, {false, "abde", "a"}} {
		m := New(func(Row, int) string { return "" })
		m.Stay = c.stay
		m.SetGroups(gs("abcde"))
		m.Select("c")
		m.SetGroups(gs(c.to))
		if r, _ := m.Current(); r.ID != c.want {
			t.Errorf("%+v: at %s", c, r.ID)
		}
	}
}

// Every row can be reached, seen and clicked, whatever the height.
func TestHeadings(t *testing.T) {
	gs := groups(9, 0)
	gs[0].Heading, gs[4].Heading, gs[5].Heading = "Disc 1", "Disc 2", "Disc 3"
	for h := 1; h <= 14; h++ {
		m := New(nil)
		m.SetGroups(gs)
		m.SetHeight(h)
		check := func(what string) {
			t.Helper()
			lines := strings.Split(ansi.Strip(m.View(theme.Theme{}, 20, true)), "\n")
			r, _ := m.Current()
			if len(lines) != h {
				t.Fatalf("height %d, %s: %d lines", h, what, len(lines))
			}
			at := -1
			for y, l := range lines {
				if strings.Contains(l, r.ID) {
					at = y
				}
			}
			if at < 0 {
				t.Fatalf("height %d, %s: %s isn't in\n%s", h, what, r.ID, strings.Join(lines, "\n"))
			}
			c := m
			c.Click(at)
			if got, _ := c.Current(); got.ID != r.ID && h > 1 {
				t.Errorf("height %d, %s: a click on %s gives %s", h, what, r.ID, got.ID)
			}
			if h > 1 && gs[r.Group].Heading != "" && !strings.Contains(lines[at-1], gs[r.Group].Heading) {
				t.Errorf("height %d, %s: %s has no heading", h, what, r.ID)
			}
		}
		for i := range gs {
			check(fmt.Sprint("down ", i))
			m.Down()
		}
		if h < 12 && !strings.Contains(ansi.Strip(m.View(theme.Theme{}, 20, true)), "g8") {
			t.Errorf("height %d: the end isn't shown", h)
		}
		for i := range gs {
			check(fmt.Sprint("up ", i))
			m.Up()
		}
		for i := range 6 {
			m.Scroll(2)
			check(fmt.Sprint("scroll ", i))
		}
		m.Top()
		for i := 0; m.Cursor() < 8; i++ {
			if m.PageDown(); i > 9 {
				t.Fatalf("height %d: pages don't end", h)
			}
			check("page")
		}
	}
}

func TestAiryHeadings(t *testing.T) {
	m := New(func(r Row, _ int) string { return r.ID })
	m.Flat, m.Airy = true, true
	m.SetGroups([]Group{{ID: "a", Heading: "One"}, {ID: "b"}, {ID: "c", Heading: "Two"}, {ID: "d"}, {ID: "e", Heading: "Three"}, {ID: "f"}})
	th, _ := theme.Get("", theme.Terminal{Dark: true})
	view := func() string {
		ls := strings.Split(ansi.Strip(m.View(th, 8, true)), "\n")
		for i := range ls {
			ls[i] = strings.TrimSpace(ls[i])
		}
		return strings.Join(ls, "|")
	}
	m.SetHeight(20)
	if got := view(); !strings.HasPrefix(got, "One|a|b||Two|c|d||Three|e|f||") {
		t.Error(got)
	}
	for h := 1; h < 12; h++ {
		m.SetHeight(h)
		for _, move := range []func(){m.Top, m.Down, m.Down, m.Down, m.Down, m.Down, m.Up, m.Up, m.Up, m.Up, m.Up, m.Bottom, m.PageUp, m.PageDown} {
			move()
			r, _ := m.Current()
			ls := strings.Split(view(), "|")
			if len(ls) != h {
				t.Fatalf("height %d: %q", h, ls)
			}
			if ls[m.CursorLine()] != r.ID {
				t.Errorf("height %d: %s isn't on line %d of %q", h, r.ID, m.CursorLine(), ls)
			}
			// A click there stays on the row.
			m.Click(m.CursorLine())
			if x, _ := m.Current(); x.ID != r.ID {
				t.Errorf("height %d: clicked %s, got %s", h, r.ID, x.ID)
			}
			from, to := m.Thumb()
			if from < 0 || to > h || (from == to) != (m.end(m.offset)-m.offset == len(m.rows)) {
				t.Errorf("height %d: thumb %d to %d", h, from, to)
			}
		}
	}
	m.SetHeight(4)
	if m.Bottom(); !strings.HasSuffix(strings.TrimRight(view(), "|"), "Three|e|f") {
		t.Error(view())
	}
}

// With 16 colours the quiet cursor row is reversed, as no colour is between.
func TestQuietCursorWithFewColours(t *testing.T) {
	for _, few := range []bool{false, true} {
		on := theme.Terminal{Dark: true, Colours: colorprofile.TrueColor}
		if few {
			on.Colours = colorprofile.ANSI
		}
		th, _ := theme.Get("default", on)
		m := New(func(r Row, w int) string { return "row" })
		m.SetHeight(2)
		m.SetGroups(groups(2, 0))
		if got := strings.Contains(m.View(th, 20, false), "\x1b[7m"); got != few {
			t.Errorf("few colours %v: reversed %v", few, got)
		}
	}
}
