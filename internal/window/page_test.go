package window

import (
	"context"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/frostyard/lodge/lodge"
)

// inPage is a point of the page area, for the wheel.
var inPage = ui.Point{X: 760, Y: 400}

// part returns what the window says of the element with a role and a
// name, and fails t without one.
func part(t *testing.T, tt *ui.Tester, role ui.AccessRole, name string) ui.AccessInfo {
	t.Helper()
	a, ok := tt.AccessByRole(role, name)
	if !ok {
		t.Fatalf("the window has no %q", name)
	}
	return a
}

// whole reports whether all of an element shows.
func whole(a ui.AccessInfo) bool {
	return !a.Offscreen && !a.Bounds.Empty() && a.Bounds == a.UnclippedBounds
}

// scrollDown turns the wheel over the page until the heading of the page
// named title is out of view.
func scrollDown(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	tt.Scroll(inPage, 0, 600)
	tt.Frame()
	if a := part(t, tt, ui.RoleHeading, title); !a.Offscreen {
		t.Fatalf("the wheel did not take the heading of %s out of view: %v", title, a.Bounds)
	}
}

// atTop fails t unless the page named title shows from its top: its
// heading is where it is after the wheel was turned all the way up.
func atTop(t *testing.T, tt *ui.Tester, how, title string) {
	t.Helper()
	got := part(t, tt, ui.RoleHeading, title)
	if !whole(got) {
		t.Errorf("%s: the heading of %s does not show: %v of %v", how, title, got.Bounds, got.UnclippedBounds)
	}
	tt.Scroll(inPage, 0, -5000)
	tt.Frame()
	if top := part(t, tt, ui.RoleHeading, title); got.Bounds != top.Bounds {
		t.Errorf("%s: the heading of %s is at %v, and at %v at the top of the page", how, title, got.Bounds, top.Bounds)
	}
}

// TestAPageOpensAtItsTop scrolls a page down and opens another one, from
// the rail and with the keys: the new page shows from its top. Looking
// again leaves a page where the person scrolled it.
func TestAPageOpensAtItsTop(t *testing.T) {
	p := newPerson(t)
	if _, err := p.client(false).Setup(context.Background(), lodge.SetupOptions{Starter: true}); err != nil {
		t.Fatal(err)
	}
	p.look()
	tt := p.window()

	p.open(tt, "tools")
	atTop(t, tt, "the first time", "Tools")
	scrollDown(t, tt, "Tools")
	p.look()
	tt.Frame()
	if a := part(t, tt, ui.RoleHeading, "Tools"); !a.Offscreen {
		t.Errorf("looking again moved the page: its heading shows at %v", a.Bounds)
	}

	tt.ClickAt(part(t, tt, ui.RoleTreeItem, "Shell and Git").Bounds.Center())
	tt.Frame()
	atTop(t, tt, "after a click in the rail", "Shell and Git")

	scrollDown(t, tt, "Shell and Git")
	tt.Key(ui.Alt, ui.Key2)
	tt.Frame()
	atTop(t, tt, "after Alt+2", "Tools")

	scrollDown(t, tt, "Tools")
	tt.Key(ui.Alt, ui.Key1)
	tt.Frame()
	atTop(t, tt, "after Alt+1", "Home")
}

// TestTheReportOfAChangeShowsWhereThePersonIs flips a switch far down
// Tools: the report of the change shows whole without a turn of the wheel,
// and the switch stays where it was, when the report comes and when the
// person closes it.
func TestTheReportOfAChangeShowsWhereThePersonIs(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	scrollDown(t, tt, "Tools")

	// The first switch that shows whole, of a tool that is not in the
	// setup.
	tools, err := p.client(false).CatalogTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var tool string
	var before ui.AccessInfo
	for _, c := range tools {
		a, ok := tt.AccessByRole(ui.RoleSwitch, switchLabel(c.Name))
		if ok && whole(a) && !a.Checked && (tool == "" || a.Bounds.Y < before.Bounds.Y) {
			tool, before = c.Name, a
		}
	}
	if tool == "" {
		t.Fatal("no switch of a tool outside the setup shows whole")
	}

	tt.ClickAt(before.Bounds.Center())
	p.done(tt)
	o := p.m.outcome
	if o == nil || o.Failed {
		t.Fatalf("the outcome is %+v, want an install of %s that worked", o, tool)
	}
	report := part(t, tt, ui.RoleAlert, o.Title)
	if !whole(report) {
		t.Errorf("the report does not show whole: %v of %v", report.Bounds, report.UnclippedBounds)
	}
	if said, ok := tt.AccessNamed(o.Headline); !ok || !whole(said) {
		t.Errorf("the report's first line %q does not show whole: %+v", o.Headline, said)
	}
	after := part(t, tt, ui.RoleSwitch, switchLabel(tool))
	if !after.Checked {
		t.Errorf("the switch of %s is off after the install", tool)
	}
	if after.UnclippedBounds != before.UnclippedBounds {
		t.Errorf("the report moved the switch of %s from %v to %v", tool, before.UnclippedBounds, after.UnclippedBounds)
	}
	if !whole(after) || !report.Bounds.Intersect(after.Bounds).Empty() {
		t.Errorf("the report at %v covers the switch of %s at %v", report.Bounds, tool, after.Bounds)
	}
	if a := part(t, tt, ui.RoleHeading, "Tools"); !a.Offscreen {
		t.Errorf("the report moved the page: its heading shows at %v", a.Bounds)
	}

	click(t, tt, "Close this message")
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleAlert, o.Title); ok {
		t.Error("the report is there after its close button")
	}
	if closed := part(t, tt, ui.RoleSwitch, switchLabel(tool)); closed.UnclippedBounds != before.UnclippedBounds {
		t.Errorf("closing the report moved the switch of %s from %v to %v", tool, before.UnclippedBounds, closed.UnclippedBounds)
	}
}

// TestALongReportLeavesThePageItsRoom gives the window a report of many
// lines: its strip takes no more than outcomeMaxHeight of the window, and
// the page above it still shows from its top.
func TestALongReportLeavesThePageItsRoom(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	o := &outcome{Title: "Bring this computer in line", Headline: "Wrote 40 files."}
	for i := range 40 {
		o.Lines = append(o.Lines, "Wrote "+inHome(".config/lodge/file-"+strconv.Itoa(i)))
	}
	p.m.outcome = o
	p.m.changed()
	tt.Frame()
	report := part(t, tt, ui.RoleAlert, o.Title)
	if report.Bounds.Empty() || report.Bounds.H > outcomeMaxHeight {
		t.Errorf("the report shows %v high, want some of it and no more than %d", report.Bounds.H, outcomeMaxHeight)
	}
	if report.UnclippedBounds.H <= outcomeMaxHeight {
		t.Fatalf("the report is %v high, so this test covers no long report", report.UnclippedBounds.H)
	}
	if said, ok := tt.AccessNamed(o.Headline); !ok || !whole(said) {
		t.Errorf("the report's first line does not show whole: %v", said.Bounds)
	}
	home := part(t, tt, ui.RoleHeading, "Home")
	if !whole(home) || home.Bounds.Y+home.Bounds.H > report.Bounds.Y {
		t.Errorf("the report at %v covers the page, whose heading is at %v", report.Bounds, home.Bounds)
	}
}

// TestTheReportLeavesTheControlThatAskedInView flips the lowest switch
// that shows on Tools, where the strip of the report takes its room: the
// page scrolls as little as shows that switch whole above the report, once:
// it stays where the person scrolls it then, when the window looks again
// and when the person closes the report.
func TestTheReportLeavesTheControlThatAskedInView(t *testing.T) {
	p := newPerson(t)
	p.setup("bat")
	p.look()
	tt := p.window()
	p.open(tt, "tools")
	scrollDown(t, tt, "Tools")

	// The lowest switch that shows whole, of a tool that is not in the
	// setup.
	tools, err := p.client(false).CatalogTools(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var tool string
	var before ui.AccessInfo
	for _, c := range tools {
		a, ok := tt.AccessByRole(ui.RoleSwitch, switchLabel(c.Name))
		if ok && whole(a) && !a.Checked && (tool == "" || a.Bounds.Y > before.Bounds.Y) {
			tool, before = c.Name, a
		}
	}
	if tool == "" {
		t.Fatal("no switch of a tool outside the setup shows whole")
	}

	tt.ClickAt(before.Bounds.Center())
	p.done(tt)
	o := p.m.outcome
	if o == nil || o.Failed {
		t.Fatalf("the outcome is %+v, want an install of %s that worked", o, tool)
	}
	report := part(t, tt, ui.RoleAlert, o.Title)
	if !whole(report) {
		t.Errorf("the report does not show whole: %v of %v", report.Bounds, report.UnclippedBounds)
	}
	if report.Bounds.Y > before.Bounds.Y+before.Bounds.H {
		t.Fatalf("the report at %v is below where the switch of %s was, at %v: this test needs a switch in the strip's room", report.Bounds, tool, before.Bounds)
	}
	after := part(t, tt, ui.RoleSwitch, switchLabel(tool))
	if !after.Checked {
		t.Errorf("the switch of %s is off after the install", tool)
	}
	if !whole(after) {
		t.Fatalf("the switch of %s does not show whole under the report: %v of %v", tool, after.Bounds, after.UnclippedBounds)
	}
	if after.Bounds.Y+after.Bounds.H > report.Bounds.Y {
		t.Errorf("the report at %v covers the switch of %s at %v", report.Bounds, tool, after.Bounds)
	}
	// As little as shows it: the row of the switch ends near the strip.
	if gap := report.Bounds.Y - (after.Bounds.Y + after.Bounds.H); gap > 2*before.Bounds.H+80 {
		t.Errorf("the page scrolled further than the switch of %s needs: %v is between it and the report", tool, gap)
	}

	// The page shows the switch once. Where the person scrolls after
	// that is theirs, also when the window looks again and draws anew.
	tt.Scroll(inPage, 0, -5000)
	tt.Frame()
	away := part(t, tt, ui.RoleSwitch, switchLabel(tool))
	if away.UnclippedBounds == after.UnclippedBounds {
		t.Fatalf("the wheel did not move the page: the switch of %s stays at %v", tool, away.UnclippedBounds)
	}
	p.m.Refresh()
	p.done(tt)
	if again := part(t, tt, ui.RoleSwitch, switchLabel(tool)); again.UnclippedBounds != away.UnclippedBounds {
		t.Errorf("looking again moved the switch of %s from %v to %v", tool, away.UnclippedBounds, again.UnclippedBounds)
	}

	click(t, tt, "Close this message")
	tt.Frame()
	if closed := part(t, tt, ui.RoleSwitch, switchLabel(tool)); closed.UnclippedBounds != away.UnclippedBounds {
		t.Errorf("closing the report moved the switch of %s from %v to %v", tool, away.UnclippedBounds, closed.UnclippedBounds)
	}
}
