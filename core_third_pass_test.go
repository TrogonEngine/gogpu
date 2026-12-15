package gogpu

import (
	"context"
	"errors"
	"testing"

	"github.com/gogpu/gpucontext"
	"github.com/trogonengine/platform/input"
	"github.com/trogonengine/platform/internal/platform"
)

// App.OnFocus and EventSource().OnFocus are separate registrations.
func TestAppOnFocusAndEventSourceOnFocusBothFire(t *testing.T) {
	app := newTestApp()
	var appGot, esGot []bool
	app.OnFocus(func(f bool) { appGot = append(appGot, f) })
	app.EventSource().OnFocus(func(f bool) { esGot = append(esGot, f) })

	app.handleFocusEvent(&platform.Event{Type: platform.EventFocus, Focused: true})
	app.handleFocusEvent(&platform.Event{Type: platform.EventFocus, Focused: false})

	want := []bool{true, false}
	if !equalBools(appGot, want) || !equalBools(esGot, want) {
		t.Fatalf("App.OnFocus got %v, EventSource OnFocus got %v; want %v for both", appGot, esGot, want)
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// PrintOptions.Parent is a gogpu WindowID; the backend gets the native one.
func TestPrintTranslatesParentWindowID(t *testing.T) {
	mgr := &printTestManager{}
	app := newTestApp()
	app.manager = mgr
	app.platWindow = &mockWindow{windowID: 7}
	w := &Window{id: app.windowManager.allocate(), platformID: 42}
	app.windowManager.add(w)
	doc := NewPDFDocument("x.pdf", []byte("pdf"))

	if _, err := app.Print(context.Background(), doc, PrintOptions{Parent: w.id}); err != nil {
		t.Fatal(err)
	}
	if got := mgr.request.Options.Parent; got != 42 {
		t.Fatalf("native Parent = %d, want 42", got)
	}
	if _, err := app.Print(context.Background(), doc, PrintOptions{Parent: w.id + 10}); !errors.Is(err, ErrInvalidPrintOptions) {
		t.Fatalf("unknown Parent error = %v, want ErrInvalidPrintOptions", err)
	}
}

// The IME follows the focused window, and leaves a window that closes.
func TestIMEFollowsFocusedWindow(t *testing.T) {
	app := newTestApp()
	app.renderLoop = &mockRenderLoop{}
	primary := &imeMockWindow{mockWindow: mockWindow{windowID: 1}}
	second := &imeMockWindow{mockWindow: mockWindow{windowID: 2}}
	pw := &Window{id: app.windowManager.allocate(), platformID: 1, platWindow: primary}
	sw := &Window{id: app.windowManager.allocate(), platformID: 2, platWindow: second}
	app.windowManager.add(pw)
	app.windowManager.add(sw)
	app.attachIMEWindow(primary)
	app.SetIMEEnabled(true)

	app.handleFocusEvent(&platform.Event{Type: platform.EventFocus, WindowID: 2, Focused: true})
	if app.imeTarget != second {
		t.Fatal("IME target did not move to the focused window")
	}
	if !second.enabled {
		t.Fatal("IME configuration was not replayed onto the focused window")
	}

	app.handleFocusEvent(&platform.Event{Type: platform.EventFocus, WindowID: 1, Focused: true})
	app.handleFocusEvent(&platform.Event{Type: platform.EventFocus, WindowID: 2, Focused: true})
	app.closeSecondaryWindow(sw.id)
	if app.imeTarget != primary {
		t.Fatalf("IME target after closing the focused window = %v, want the primary", app.imeTarget)
	}
}

type imeMockWindow struct {
	mockWindow
	enabled bool
}

func (w *imeMockWindow) SetIMEEnabled(enabled bool)                                          { w.enabled = enabled }
func (w *imeMockWindow) SetIMECursorArea(gpucontext.IMECursorArea)                           {}
func (w *imeMockWindow) SetIMEContentType(gpucontext.ContentPurpose, gpucontext.ContentHint) {}
func (w *imeMockWindow) SetIMESurroundingText(gpucontext.IMESurroundingText)                 {}
func (w *imeMockWindow) CancelIME()                                                          {}
func (w *imeMockWindow) IMECapabilities() gpucontext.IMECapabilities                         { return 0 }

func TestGpucontextKeyToInputKeyPrintScreen(t *testing.T) {
	if got := gpucontextKeyToInputKey(gpucontext.KeyPrintScreen); got != input.KeyPrintScreen {
		t.Fatalf("KeyPrintScreen maps to %v, want input.KeyPrintScreen", got)
	}
}

// System menu items keep their submenus, both added directly and replayed
// from before Run.
func TestSystemMenuItemsKeepSubmenu(t *testing.T) {
	item := MenuItem{Title: "Tools", Submenu: &Menu{Items: []MenuItem{{Title: "Sub"}}}}
	check := func(name string, items []platform.MenuItem) {
		t.Helper()
		if len(items) != 1 || len(items[0].Submenu) != 1 || items[0].Submenu[0].Title != "Sub" {
			t.Fatalf("%s: system menu items = %+v, want the submenu", name, items)
		}
	}

	mgr := &mockMenuManager{}
	(&SystemMenuHandle{manager: mgr, menu: platform.SystemMenuApplication}).AddItem(item)
	check("AddItem", mgr.addToSystemMenuItems)

	mgr = &mockMenuManager{}
	app := &App{
		manager:                mgr,
		pendingSystemMenuItems: map[SystemMenu][]MenuItem{SystemMenuApplication: {item}},
	}
	app.applyPendingMenus()
	check("applyPendingMenus", mgr.addToSystemMenuItems)
}
