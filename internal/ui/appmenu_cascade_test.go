//go:build linux

package ui

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"codeberg.org/puregotk/puregotk/v4/gdk"
	"codeberg.org/puregotk/puregotk/v4/gio"
	"codeberg.org/puregotk/puregotk/v4/glib"
	"codeberg.org/puregotk/puregotk/v4/gobject"
	"codeberg.org/puregotk/puregotk/v4/graphene"
	"codeberg.org/puregotk/puregotk/v4/gtk"
	"github.com/lyricat/inua/internal/appmenu"
	"github.com/lyricat/inua/internal/compositor"
	"github.com/lyricat/inua/internal/compositor/compositortest"
	"github.com/lyricat/inua/internal/gtkx"
	"github.com/lyricat/inua/internal/uikit"
)

func TestAppMenuCascade(t *testing.T) {
	if _, err := exec.LookPath("gtk4-broadwayd"); err != nil {
		t.Skip("gtk4-broadwayd not installed")
	}
	if os.Getenv("INUA_UI_TEST") != t.Name() {
		cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), "INUA_UI_TEST="+t.Name())
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if strings.Contains(string(out), "--- SKIP") {
			t.Skipf("%s", out)
		}
		return
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	startBroadway(t)
	app := gtk.NewApplication("io.github.lyricat.Inua.CascadeTest", gio.GApplicationNonUniqueValue)
	defer app.Unref()
	activate := func(gio.Application) {
		app.Hold()
		gtkx.Post(func() {
			defer app.Quit()
			defer app.Release()
			checkTopMenuHover(t, app)
			checkHoverActsNothing(t, app)
			checkHoverDuringRead(t, app)
		})
	}
	app.ConnectActivate(&activate)
	if code := app.Run(1, []string{"cascade-test"}); code != 0 {
		t.Fatalf("application exit %d", code)
	}
}

// The first click opens a menu; moving over its neighbour replaces it.
func checkTopMenuHover(t *testing.T, app *gtk.Application) {
	monitors := gdk.DisplayGetDefault().GetMonitors()
	if monitors.GetNItems() == 0 {
		t.Fatal("no monitor")
	}
	b := &bar{mon: gdk.MonitorNewFromInternalPtr(monitors.GetItem(0))}
	defer b.mon.Unref()
	b.appMenu = *gtk.NewBox(gtk.OrientationHorizontalValue, 0)
	output := b.connector()
	b.appMenuWindow = "0x1"
	s := &shellUI{bars: map[uintptr]*bar{1: b}, snap: compositor.Snapshot{Outputs: []compositor.Output{{Name: output, ActiveWorkspace: "1"}}, Windows: []compositor.Window{{ID: "0x1", Workspace: "1", Output: output}}, FocusedWindow: "0x1", FocusedOutput: output}}
	s.bindAppMenuHandlers()
	entry := func(label string) appmenu.Entry {
		return appmenu.Entry{Label: label, Enabled: true, Children: []appmenu.Entry{{Label: "Action", Enabled: true}}}
	}
	s.renderAppMenu(b, []appmenu.Entry{entry("File"), entry("Edit")})
	win := gtk.NewApplicationWindow(app)
	win.SetChild(&b.appMenu.Widget)
	win.Present()
	ctx := glib.MainContextDefault()
	for ctx.Iteration(false) {
	}
	first := b.appMenu.GetFirstChild()
	second := first.GetNextSibling()
	button := gtk.ButtonNewFromInternalPtr(first.GoPointer())
	s.onAppMenuClicked(*button)
	if s.appmenu.menu == nil || !s.appmenu.menu.GetVisible() {
		t.Fatal("click did not open menu")
	}
	checkSideMenu(t, app)
	motion := gtk.NewEventControllerMotion()
	second.AddController(&motion.EventController)
	s.onAppMenuHover(*motion, 1, 1)
	if s.appmenu.menu == nil || !s.appmenu.menu.GetVisible() || s.appmenu.menu.GetParent().GoPointer() != second.GoPointer() {
		t.Error("hover did not switch menu")
	}
	s.closeAppMenu()
	for range 8 {
		s.onAppMenuClicked(*button)
		if s.appmenu.menu == nil || !s.appmenu.menu.GetVisible() {
			t.Fatal("menu did not reopen after dismissal")
		}
		s.onAppMenuClicked(*button)
		if s.appmenu.menu != nil {
			t.Fatal("second click did not dismiss the menu")
		}
	}
	for ctx.Iteration(false) {
	}
	// Clicking this monitor's menu first focuses its own window.
	fake := compositortest.New()
	s.comp = fake
	s.snap.Outputs = append(s.snap.Outputs, compositor.Output{Name: "other", ActiveWorkspace: "2"})
	s.snap.Windows = append(s.snap.Windows, compositor.Window{ID: "0x2", Workspace: "2", Output: "other"})
	s.snap.FocusedWindow, s.snap.FocusedOutput = "0x2", "other"
	s.onAppMenuClicked(*button)
	deadline := time.Now().Add(time.Second)
	for len(fake.Actions()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := fake.Actions(); len(got) != 1 || got[0] != "focus-window-quietly 0x1" {
		t.Fatalf("focus requests %v", got)
	}
	s.snap.FocusedWindow, s.snap.FocusedOutput = "0x1", output
	s.openPendingAppMenu()
	if s.appmenu.menu == nil || !s.appmenu.menu.GetVisible() || s.appmenu.menu.GetParent().GoPointer() != first.GoPointer() {
		t.Error("focused monitor menu did not open")
	}
	s.closeAppMenu()
	win.Destroy()
	win.Unref()
}

func checkSideMenu(t *testing.T, app *gtk.Application) {
	win := gtk.NewApplicationWindow(app)
	anchor := gtk.NewButton()
	win.SetChild(&anchor.Widget)
	win.Present()
	pop := uikit.NewSideMenu([]uikit.Item{{Label: "Submenu", Items: []uikit.Item{{Label: "Action", Run: func() {}}}}}, uikit.Below)
	pop.SetParent(&anchor.Widget)
	pop.Popup()
	ctx := glib.MainContextDefault()
	for ctx.Iteration(false) {
	}
	box := pop.GetChild()
	row := box.GetFirstChild()
	gobject.SignalEmitByName(&gobject.Object{Ptr: row.Ptr}, "clicked")
	for ctx.Iteration(false) {
	}
	var child *gtk.Popover
	for w := row.GetFirstChild(); w != nil; w = w.GetNextSibling() {
		if w.HasCssClass("glass-menu") {
			child = gtk.PopoverNewFromInternalPtr(w.GoPointer())
			break
		}
	}
	if child == nil || !child.GetVisible() || child.GetPosition() != gtk.PosRightValue || !pop.GetVisible() {
		t.Errorf("submenu did not open beside its parent: child=%v", child != nil)
	}
	gobject.SignalEmitByName(&gobject.Object{Ptr: row.Ptr}, "clicked")
	for ctx.Iteration(false) {
	}
	if child.GetVisible() {
		t.Error("second click did not collapse submenu")
	}
	pop.Popdown()
	pop.Unparent()
	pop.Unref()
	win.Destroy()
	win.Unref()
}

// pointerAt is a compositor whose pointer is where the test puts it.
type pointerAt struct {
	*compositortest.Fake
	mu   sync.Mutex
	x, y int
}

func (p *pointerAt) CursorPos(context.Context) (int, int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.x, p.y, nil
}

func (p *pointerAt) MoveCursor(_ context.Context, x, y int) error {
	p.mu.Lock()
	p.x, p.y = x, y
	p.mu.Unlock()
	return nil
}

// menuBar is a bar of the first monitor showing entries for window 0x1 of
// process 42, in a window of its own; its output is at 0, 0.
func menuBar(t *testing.T, app *gtk.Application, s *shellUI, a11y bool, entries []appmenu.Entry) (*bar, *gtk.ApplicationWindow) {
	t.Helper()
	monitors := gdk.DisplayGetDefault().GetMonitors()
	b := &bar{mon: gdk.MonitorNewFromInternalPtr(monitors.GetItem(0))}
	b.appMenu = *gtk.NewBox(gtk.OrientationHorizontalValue, 0)
	b.appMenuWindow, b.appMenuA11y, b.appMenuPID = "0x1", a11y, 42
	output := b.connector()
	s.bars = map[uintptr]*bar{1: b}
	s.snap = compositor.Snapshot{Outputs: []compositor.Output{{Name: output, ActiveWorkspace: "1"}}, Windows: []compositor.Window{{ID: "0x1", PID: 42, Workspace: "1", Output: output}}, FocusedWindow: "0x1", FocusedOutput: output}
	s.bindAppMenuHandlers()
	s.renderAppMenu(b, entries)
	win := gtk.NewApplicationWindow(app)
	b.win = *win
	win.SetChild(&b.appMenu.Widget)
	win.Present()
	drain()
	return b, win
}

func drain() {
	ctx := glib.MainContextDefault()
	for ctx.Iteration(false) {
	}
}

// drainUntil runs the main loop until ok, for at most a second: a read
// posts its result from a goroutine.
func drainUntil(ok func() bool) bool {
	for end := time.Now().Add(time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		drain()
		if ok() {
			return true
		}
	}
	return false
}

// menuButton is the bar's button labelled label, and its middle in the
// bar's window.
func menuButton(t *testing.T, b *bar, label string) (*gtk.Button, int, int) {
	t.Helper()
	for w := b.appMenu.GetFirstChild(); w != nil; w = w.GetNextSibling() {
		btn := gtk.ButtonNewFromInternalPtr(w.GoPointer())
		if btn.GetLabel() != label {
			continue
		}
		var r graphene.Rect
		if !w.ComputeBounds(&b.win.Widget, &r) {
			t.Fatalf("%s has no bounds", label)
		}
		return btn, int(r.GetX() + r.GetWidth()/2), int(r.GetY() + r.GetHeight()/2)
	}
	t.Fatalf("no button %s", label)
	return nil, 0, 0
}

func menuOpenAt(s *shellUI, btn *gtk.Button) bool {
	_, anchor := s.openAppMenuAt()
	return s.appmenu.menu != nil && s.appmenu.menu.GetVisible() && anchor == btn.GoPointer()
}

// The pointer poll resting on an entry that acts while a menu is open
// does not act; a click acts once.
func checkHoverActsNothing(t *testing.T, app *gtk.Application) {
	comp := &pointerAt{Fake: compositortest.New(), x: -100, y: -100}
	s := &shellUI{comp: comp}
	b, win := menuBar(t, app, s, false, []appmenu.Entry{
		{Label: "File", Enabled: true, Children: []appmenu.Entry{{Label: "Action", Enabled: true}}},
		{Label: "Close", Enabled: true, Action: appmenu.Action{Kind: appmenu.ActionCloseWindow, Bus: "0x1"}},
	})
	defer b.mon.Unref()
	file, _, _ := menuButton(t, b, "File")
	closer, x, y := menuButton(t, b, "Close")
	s.onAppMenuClicked(*file)
	if !menuOpenAt(s, file) {
		t.Fatal("click did not open menu")
	}
	comp.MoveCursor(context.Background(), x, y)
	for end := time.Now().Add(500 * time.Millisecond); time.Now().Before(end); {
		drain()
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // a close would run off the main thread
	if got := comp.Actions(); len(got) != 0 {
		t.Errorf("hovering an action ran %v", got)
	}
	if !menuOpenAt(s, file) {
		t.Error("hovering an action closed or moved the menu")
	}
	s.onAppMenuClicked(*closer)
	deadline := time.Now().Add(time.Second)
	for len(comp.Actions()) == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if got := comp.Actions(); len(got) != 1 || got[0] != "close-window 0x1" {
		t.Errorf("clicking an action ran %v", got)
	}
	s.closeAppMenu()
	drain()
	win.Destroy()
	win.Unref()
}

// A menu read that takes longer than the poll's period is asked for once
// and shows; disabled entries and ones that act leave it be, and so does
// coming back to the entry being read.
func checkHoverDuringRead(t *testing.T, app *gtk.Application) {
	s := &shellUI{}
	sub := func(label string, enabled bool) appmenu.Entry {
		return appmenu.Entry{Label: label, Enabled: enabled, Children: []appmenu.Entry{{Label: label + " action", Enabled: true}}}
	}
	b, win := menuBar(t, app, s, true, []appmenu.Entry{sub("File", true), sub("Edit", true), sub("Tools", false), {Label: "Close", Enabled: true}})
	defer b.mon.Unref()
	file, _, _ := menuButton(t, b, "File")
	edit, ex, ey := menuButton(t, b, "Edit")
	_, tx, ty := menuButton(t, b, "Tools")
	_, cx, cy := menuButton(t, b, "Close")

	// No menu open: hovering opens nothing.
	request := s.appmenu.menuRequest
	s.hoverAppMenu(&edit.Widget)
	s.trackAppMenuHover(ex, ey)
	drain()
	if s.appmenu.menu != nil || s.appmenu.menuRequest != request {
		t.Fatal("hover without an open menu opened one")
	}

	s.onAppMenuClicked(*file)
	if !drainUntil(func() bool { return menuOpenAt(s, file) }) {
		t.Fatal("click did not open menu")
	}
	// Poll ticks over Edit before its read comes back (nothing drains
	// the main loop in between).
	request = s.appmenu.menuRequest
	for range 6 {
		s.trackAppMenuHover(ex, ey)
	}
	if s.appmenu.menuRequest != request+1 || s.appmenu.reading != edit.GoPointer() {
		t.Fatalf("repeated hover asked %d times", s.appmenu.menuRequest-request)
	}
	for _, at := range [][2]int{{tx, ty}, {cx, cy}, {ex, ey}} {
		s.trackAppMenuHover(at[0], at[1])
	}
	if s.appmenu.menuRequest != request+1 {
		t.Fatal("disabled or acting entries, or coming back, dropped the pending read")
	}
	if !menuOpenAt(s, file) {
		t.Fatal("menu moved before its read came back")
	}
	if !drainUntil(func() bool { return menuOpenAt(s, edit) }) || s.appmenu.reading != 0 {
		t.Fatal("slow read did not show")
	}
	s.closeAppMenu()
	drain()
	win.Destroy()
	win.Unref()
}

// Only entries that open a menu are opened by hovering; ones that act, and
// any of a menu read whole while it is read again, are not.
func TestAppMenuOpens(t *testing.T) {
	fill := appmenu.Entry{Label: "History", Action: appmenu.Action{Kind: appmenu.ActionA11y, Bus: ":1.2", Path: "/a"}}
	entries := []appmenu.Entry{
		{Label: "File", Enabled: true, Submenu: true},
		{Label: "Edit", Enabled: true, Children: []appmenu.Entry{{Label: "Copy"}}},
		{Label: "Close", Enabled: true, Action: appmenu.Action{Kind: appmenu.ActionCloseWindow}},
		fill,
	}
	reg := appmenu.Registration{Service: ":1.1"}
	for _, c := range []struct {
		name string
		b    bar
		want []bool
	}{
		{"packs", bar{}, []bool{true, true, false, false}},
		{"a11y", bar{appMenuA11y: true}, []bool{true, true, false, true}},
		{"dbusmenu", bar{appMenuReg: reg}, []bool{true, true, false, false}},
		{"system", bar{appMenuSystem: true}, []bool{true, true, true, true}},
		{"whole, reading", bar{appMenuReg: appmenu.Registration{Service: ":1.1", Whole: true}, appMenuLoading: true}, []bool{false, false, false, false}},
	} {
		c.b.appMenuEntries = entries
		for i, want := range c.want {
			if got := appMenuOpens(&c.b, i); got != want {
				t.Errorf("%s: entry %s opens %v, want %v", c.name, entries[i].Label, got, want)
			}
		}
		if appMenuOpens(&c.b, -1) || appMenuOpens(&c.b, len(entries)) {
			t.Errorf("%s: an entry out of range opens", c.name)
		}
	}
}
