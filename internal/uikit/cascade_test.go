//go:build linux

package uikit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"codeberg.org/puregotk/puregotk/v4/gio"
	"codeberg.org/puregotk/puregotk/v4/glib"
	"codeberg.org/puregotk/puregotk/v4/gtk"
	"github.com/lyricat/inua/internal/sockdir"
)

// TestCascadeLifecycle runs in a process of its own, on a Broadway display.
func TestCascadeLifecycle(t *testing.T) {
	broadway, err := exec.LookPath("gtk4-broadwayd")
	if err != nil {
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
	dir := sockdir.New(t)
	for key, value := range map[string]string{
		"HOME": dir, "XDG_RUNTIME_DIR": dir,
		"XDG_CONFIG_HOME": filepath.Join(dir, "config"),
		"XDG_DATA_HOME":   filepath.Join(dir, "data"),
		"XDG_CACHE_HOME":  filepath.Join(dir, "cache"),
		"XDG_STATE_HOME":  filepath.Join(dir, "state"),
		"GDK_BACKEND":     "broadway", "BROADWAY_DISPLAY": ":0",
		"GTK_A11Y": "none", "GTK_THEME": "", "LANGUAGE": "en",
		"DBUS_SESSION_BUS_ADDRESS": "unix:path=" + filepath.Join(dir, "no-session-bus"),
		"DBUS_SYSTEM_BUS_ADDRESS":  "unix:path=" + filepath.Join(dir, "no-system-bus"),
	} {
		t.Setenv(key, value)
	}
	cmd := exec.Command(broadway, "--unixsocket="+filepath.Join(dir, "http.sock"), ":0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "broadway1.socket")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("Broadway display did not start")
		}
	}
	app := gtk.NewApplication("io.github.lyricat.Inua.CascadeLifecycleTest", gio.GApplicationNonUniqueValue)
	defer app.Unref()
	activate := func(gio.Application) {
		app.Hold()
		defer app.Release()
		checkCascadeLifecycle(t, app)
	}
	app.ConnectActivate(&activate)
	if code := app.Run(1, []string{"cascade-test"}); code != 0 {
		t.Fatalf("application exit %d", code)
	}
}

func drainCascade() {
	ctx := glib.MainContextDefault()
	for ctx.Iteration(false) {
	}
}

func cascadeRows() int {
	cascades.Lock()
	defer cascades.Unlock()
	return len(cascades.items)
}

func cascadeChild(pop *gtk.Popover) *gtk.Popover {
	cascades.Lock()
	defer cascades.Unlock()
	return cascades.children[pop.GoPointer()]
}

func cascadeRow(t *testing.T, pop *gtk.Popover, label string) *gtk.Button {
	t.Helper()
	cascades.Lock()
	defer cascades.Unlock()
	for _, info := range cascades.items {
		if info.pop.GoPointer() == pop.GoPointer() && info.item.Label == label {
			return info.btn
		}
	}
	t.Fatalf("no row %s", label)
	return nil
}

func enterCascadeRow(row *gtk.Button) {
	motion := gtk.NewEventControllerMotion()
	row.AddController(&motion.EventController)
	onCascadeEnter(*motion, 1, 1)
}

// A submenu that leaves, however it leaves, frees its rows and leaves its
// parent's row inactive; moving onto a row without one closes it.
func checkCascadeLifecycle(t *testing.T, app *gtk.Application) {
	win := gtk.NewApplicationWindow(app)
	anchor := gtk.NewButton()
	win.SetChild(&anchor.Widget)
	win.Present()
	ran := 0
	sub := func(label string) Item {
		return Item{Label: label, Items: []Item{{Label: label + " action", Run: func() {}}}}
	}
	root := NewSideMenu([]Item{sub("A"), sub("B"), {Label: "Leaf", Run: func() { ran++ }}}, Below)
	root.SetParent(&anchor.Widget)
	root.Unref()
	root.Popup()
	drainCascade()
	rows := cascadeRows()
	a, b, leaf := cascadeRow(t, root, "A"), cascadeRow(t, root, "B"), cascadeRow(t, root, "Leaf")

	// Moving onto rows opens nothing until a submenu is open.
	enterCascadeRow(b)
	if cascadeChild(root) != nil {
		t.Fatal("hover opened a submenu with none open")
	}
	onCascadeClick(*a)
	if cascadeChild(root) == nil || !a.HasCssClass("active") || cascadeRows() != rows+1 {
		t.Fatal("click did not open the submenu")
	}
	enterCascadeRow(b)
	if cascadeOpenFrom(root.GoPointer()) != b.GoPointer() || a.HasCssClass("active") || !b.HasCssClass("active") {
		t.Fatal("hover did not move the submenu")
	}
	enterCascadeRow(leaf)
	drainCascade()
	if cascadeChild(root) != nil || b.HasCssClass("active") {
		t.Error("hovering a row without a submenu left one open")
	}
	if cascadeRows() != rows {
		t.Errorf("closed submenus kept %d rows", cascadeRows()-rows)
	}

	// Escape or a click outside closes a submenu by itself.
	onCascadeClick(*a)
	cascadeChild(root).Popdown()
	drainCascade()
	if cascadeChild(root) != nil || a.HasCssClass("active") {
		t.Error("a submenu that closed itself is still its parent's")
	}
	if cascadeRows() != rows {
		t.Errorf("a submenu that closed itself kept %d rows", cascadeRows()-rows)
	}
	if !root.GetVisible() {
		t.Error("closing the submenu closed its parent")
	}

	onCascadeClick(*a)
	onCascadeClick(*leaf)
	drainCascade()
	if ran != 1 || root.GetVisible() || cascadeChild(root) != nil {
		t.Errorf("leaf click: ran %d, menu shown %v", ran, root.GetVisible())
	}
	if cascadeRows() != rows {
		t.Errorf("closing the menu kept %d submenu rows", cascadeRows()-rows)
	}
	root.Unparent()
	drainCascade()
	win.Destroy()
	win.Unref()
}
