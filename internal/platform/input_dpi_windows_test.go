//go:build windows

package platform

import (
	"testing"
	"time"
	"unsafe"

	"github.com/gogpu/gpucontext"
)

// --- Keyboard menu (SC_KEYMENU) ---

func TestKeyMenuAllowed(t *testing.T) {
	tests := []struct {
		name    string
		hasMenu bool
		lParam  uintptr
		want    bool
	}{
		{"Alt or F10 with a menu bar", true, 0, true},
		{"Alt+mnemonic with a menu bar", true, 'f', true},
		{"Alt+Space with a menu bar", true, ' ', true},
		{"Alt or F10 without a menu bar", false, 0, false},
		{"Alt+letter without a menu bar", false, 'f', false},
		{"Alt+Space without a menu bar", false, ' ', true},
	}
	for _, tt := range tests {
		if got := keyMenuAllowed(tt.hasMenu, tt.lParam); got != tt.want {
			t.Errorf("%s: keyMenuAllowed(%t, %#x) = %t, want %t", tt.name, tt.hasMenu, tt.lParam, got, tt.want)
		}
	}
}

// Without a menu bar, the SC_KEYMENU of Alt or F10 alone is swallowed, so
// the window does not enter the system menu loop.
func TestSysCommandKeyMenuBlockedWithoutMenuBar(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Key menu test", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	if ret := wndProc(w.hwnd, wmSysCommand, scKeyMenu, 0); ret != 0 {
		t.Errorf("WM_SYSCOMMAND SC_KEYMENU returned %d, want 0", ret)
	}
}

// WM_SYSKEYDOWN still reports the key.
func TestSysKeyDownStillDispatchesKey(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Sys key test", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	for p.events.Len() > 0 {
		p.dequeueEvent()
	}
	wndProc(w.hwnd, wmSysKeydown, 'X', keyMessageLParam(0x2D)|1<<29)
	wndProc(w.hwnd, wmSysKeyup, 'X', keyMessageLParam(0x2D)|1<<29|3<<30)
	var got []EventType
	for p.events.Len() > 0 {
		if ev := p.dequeueEvent(); ev.Type == EventKeyDown || ev.Type == EventKeyUp {
			if ev.Key != gpucontext.KeyX {
				t.Errorf("key = %v, want KeyX", ev.Key)
			}
			got = append(got, ev.Type)
		}
	}
	if len(got) != 2 || got[0] != EventKeyDown || got[1] != EventKeyUp {
		t.Errorf("key events = %v, want down then up", got)
	}
}

// --- Both Shift keys ---

func TestStrandedShift(t *testing.T) {
	tests := []struct {
		name                string
		released            gpucontext.Key
		leftDown, rightDown bool
		leftHeld, rightHeld bool
		want                gpucontext.Key
		wantOK              bool
	}{
		{"only left was down", gpucontext.KeyLeftShift, true, false, false, false, gpucontext.KeyUnknown, false},
		{"right dropped its key-up", gpucontext.KeyLeftShift, true, true, false, false, gpucontext.KeyRightShift, true},
		{"right still held", gpucontext.KeyLeftShift, true, true, false, true, gpucontext.KeyUnknown, false},
		{"left dropped its key-up", gpucontext.KeyRightShift, true, true, false, false, gpucontext.KeyLeftShift, true},
		{"left still held", gpucontext.KeyRightShift, true, true, true, false, gpucontext.KeyUnknown, false},
		{"not a Shift key", gpucontext.KeyA, true, true, false, false, gpucontext.KeyUnknown, false},
	}
	for _, tt := range tests {
		left, right := tt.leftDown, tt.rightDown
		got, ok := strandedShift(tt.released, &left, &right, tt.leftHeld, tt.rightHeld)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("%s: strandedShift = %v, %t, want %v, %t", tt.name, got, ok, tt.want, tt.wantOK)
		}
		if tt.released == gpucontext.KeyLeftShift && left {
			t.Errorf("%s: left Shift still recorded down", tt.name)
		}
		if tt.released == gpucontext.KeyRightShift && right {
			t.Errorf("%s: right Shift still recorded down", tt.name)
		}
		if ok && (left || right) {
			t.Errorf("%s: a released Shift is still recorded down (left %t, right %t)", tt.name, left, right)
		}
	}
}

// --- Mouse modifiers ---

func TestMouseModifiers(t *testing.T) {
	keyMods := gpucontext.ModAlt | gpucontext.ModSuper | gpucontext.ModShift | gpucontext.ModCapsLock
	got := mouseModifiers(mkControl, keyMods)
	want := gpucontext.ModAlt | gpucontext.ModSuper | gpucontext.ModControl | gpucontext.ModCapsLock
	if got != want {
		t.Errorf("mouseModifiers(MK_CONTROL, %v) = %v, want %v", keyMods, got, want)
	}
	if got := mouseModifiers(mkShift, 0); got != gpucontext.ModShift {
		t.Errorf("mouseModifiers(MK_SHIFT, 0) = %v, want ModShift", got)
	}
}

// --- Touch and pen buttons ---

func TestButtonFromEventType(t *testing.T) {
	tests := []struct {
		name       string
		eventType  gpucontext.PointerEventType
		flags      uint32
		changeType int32
		want       gpucontext.Button
	}{
		{"touch down", gpucontext.PointerDown, pointerFlagFirstButton, 1, gpucontext.ButtonLeft},
		{"touch up: flag already clear", gpucontext.PointerUp, 0, 2, gpucontext.ButtonLeft},
		{"pen barrel button up", gpucontext.PointerUp, 0, 4, gpucontext.ButtonRight},
		{"third button down", gpucontext.PointerDown, pointerFlagThirdButton, 5, gpucontext.ButtonMiddle},
		{"fourth button up", gpucontext.PointerUp, 0, 8, gpucontext.ButtonX1},
		{"fifth button down", gpucontext.PointerDown, 0, 9, gpucontext.ButtonX2},
		{"down without change type", gpucontext.PointerDown, pointerFlagSecondButton, 0, gpucontext.ButtonRight},
		{"up without change type", gpucontext.PointerUp, 0, 0, gpucontext.ButtonNone},
		{"move", gpucontext.PointerMove, pointerFlagFirstButton, 0, gpucontext.ButtonNone},
	}
	for _, tt := range tests {
		if got := buttonFromEventType(tt.eventType, tt.flags, tt.changeType); got != tt.want {
			t.Errorf("%s: button = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestPointerInfoButtonChangeTypeOffset(t *testing.T) {
	// POINTER_INFO is 96 bytes on 64-bit Windows, ButtonChangeType at 88.
	if unsafe.Sizeof(uintptr(0)) != 8 {
		t.Skip("layout checked on 64-bit only")
	}
	var info pointerInfo
	if off := unsafe.Offsetof(info.buttonChangeType); off != 88 {
		t.Errorf("buttonChangeType offset = %d, want 88", off)
	}
	if size := unsafe.Sizeof(info); size != 96 {
		t.Errorf("pointerInfo size = %d, want 96", size)
	}
}

func TestPenValuesFollowPenMask(t *testing.T) {
	info := pointerPenInfo{pressure: 512, tiltX: 30, tiltY: -20}
	if p, x, y := penValues(info, 0.5); p != 0.5 || x != 0 || y != 0 {
		t.Errorf("no mask: penValues = %v, %v, %v, want 0.5, 0, 0", p, x, y)
	}
	info.penMask = penMaskPressure | penMaskTiltX | penMaskTiltY
	if p, x, y := penValues(info, 0.5); p != 0.5 || x != 30 || y != -20 {
		t.Errorf("full mask: penValues = %v, %v, %v, want 0.5, 30, -20", p, x, y)
	}
	info.pressure = 1024
	info.penMask = penMaskPressure
	if p, x, y := penValues(info, 0.5); p != 1 || x != 0 || y != 0 {
		t.Errorf("pressure mask: penValues = %v, %v, %v, want 1, 0, 0", p, x, y)
	}
}

// --- Capture loss ---

func TestHeldButtonList(t *testing.T) {
	got := heldButtonList(gpucontext.ButtonsLeft | gpucontext.ButtonsMiddle | gpucontext.ButtonsX2)
	want := []gpucontext.Button{gpucontext.ButtonLeft, gpucontext.ButtonMiddle, gpucontext.ButtonX2}
	if len(got) != len(want) {
		t.Fatalf("heldButtonList = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].button != want[i] {
			t.Errorf("heldButtonList[%d] = %v, want %v", i, got[i].button, want[i])
		}
	}
	if got := heldButtonList(gpucontext.ButtonsNone); len(got) != 0 {
		t.Errorf("heldButtonList(none) = %v, want empty", got)
	}
}

// Losing capture to another window mid-drag releases the held button.
func TestCaptureLossReleasesHeldButtons(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Capture test", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	w.mouseMu.Lock()
	w.buttons = gpucontext.ButtonsLeft
	w.mouseMu.Unlock()
	for p.events.Len() > 0 {
		p.dequeueEvent()
	}

	wndProc(w.hwnd, wmCaptureChanged, 0, 0x1234)

	ev := p.dequeueEvent()
	if ev.Type != EventPointerUp || ev.Pointer.Button != gpucontext.ButtonLeft || ev.Pointer.Buttons != gpucontext.ButtonsNone {
		t.Errorf("capture loss queued %+v, want a left PointerUp", ev)
	}
	w.mouseMu.RLock()
	buttons := w.buttons
	w.mouseMu.RUnlock()
	if buttons != gpucontext.ButtonsNone {
		t.Errorf("buttons after capture loss = %v, want none", buttons)
	}
	wndProc(w.hwnd, wmCaptureChanged, 0, 0x1234)
	if p.events.Len() != 0 {
		t.Errorf("a second capture loss queued %d events, want none", p.events.Len())
	}
}

// --- Frame metrics ---

func TestOuterSizeFromAdjusted(t *testing.T) {
	// A 800x600 client grown by an 8px frame, a 31px caption.
	r := rect{left: -8, top: -39, right: 808, bottom: 608}
	if w, h := outerSizeFromAdjusted(r, false); w != 816 || h != 647 {
		t.Errorf("framed outer size = %dx%d, want 816x647", w, h)
	}
	// Frameless: WM_NCCALCSIZE folds the top 39px into the client area.
	if w, h := outerSizeFromAdjusted(r, true); w != 816 || h != 608 {
		t.Errorf("frameless outer size = %dx%d, want 816x608", w, h)
	}
}

func TestScaleClientSize(t *testing.T) {
	tests := []struct {
		w, h         int
		from, to     uint32
		wantW, wantH int32
	}{
		{800, 600, 96, 144, 1200, 900},
		{1200, 900, 144, 96, 800, 600},
		{1001, 751, 144, 96, 667, 501},
		{667, 501, 96, 144, 1001, 752},
		{800, 600, 0, 96, 800, 600},
	}
	for _, tt := range tests {
		if w, h := scaleClientSize(tt.w, tt.h, tt.from, tt.to); w != tt.wantW || h != tt.wantH {
			t.Errorf("scaleClientSize(%d, %d, %d, %d) = %dx%d, want %dx%d",
				tt.w, tt.h, tt.from, tt.to, w, h, tt.wantW, tt.wantH)
		}
	}
}

// A frameless window gets the client size it asked for, not one grown by the
// title bar WM_NCCALCSIZE folds into it.
func TestFramelessWindowGetsRequestedClientSize(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Frameless size test", Width: 320, Height: 240, Frameless: true})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	wantW, wantH := logicalToPhysical(320, 240, dpiForWindow(uintptr(w.hwnd)))
	if width, height := w.PhysicalSize(); int32(width) != wantW || int32(height) != wantH {
		t.Errorf("frameless client = %dx%d, want %dx%d", width, height, wantW, wantH)
	}
}

// WM_GETDPISCALEDSIZE at the current DPI answers the current outer size, so
// moving between monitors does not grow the window.
func TestGetDpiScaledSizeKeepsTheOuterSizeAtTheSameDpi(t *testing.T) {
	for _, frameless := range []bool{false, true} {
		t.Run(map[bool]string{false: "framed", true: "frameless"}[frameless], func(t *testing.T) {
			p := newLimitsTestPlatform(t)
			created, err := p.CreateWindow(Config{Title: "DPI size test", Width: 320, Height: 240, Frameless: frameless})
			if err != nil {
				t.Fatal(err)
			}
			w := created.(*win32Window)
			var bounds rect
			user32.NewProc("GetWindowRect").Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&bounds)))
			size := outsideGoHeap[win32Size](t)
			wndProc(w.hwnd, wmGetDpiScaledSize, uintptr(dpiForWindow(uintptr(w.hwnd))), uintptr(unsafe.Pointer(size)))
			if size.cx != bounds.right-bounds.left || size.cy != bounds.bottom-bounds.top {
				t.Errorf("WM_GETDPISCALEDSIZE = %dx%d, want the current %dx%d",
					size.cx, size.cy, bounds.right-bounds.left, bounds.bottom-bounds.top)
			}
		})
	}
}

// Adding a menu bar keeps the client size the window was created with.
func TestMenuBarKeepsClientSize(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Menu size test", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	var before rect
	procGetClientRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&before)))

	p.SetApplicationMenu([]MenuItem{{Title: "File", Submenu: []MenuItem{{Title: "Quit"}}}})
	p.applyMenu()
	t.Cleanup(func() { clearMenuState(t) })

	if !hasMenuBar(uintptr(w.hwnd)) {
		t.Fatal("window has no menu bar")
	}
	var after rect
	procGetClientRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&after)))
	if after != before {
		t.Errorf("client rect with a menu bar = %+v, want %+v", after, before)
	}
	// RequestSize accounts for the menu bar too.
	w.RequestSize(400, 300)
	wantW, wantH := logicalToPhysical(400, 300, dpiForWindow(uintptr(w.hwnd)))
	procGetClientRect.Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&after)))
	if after.right != wantW || after.bottom != wantH {
		t.Errorf("client after RequestSize = %dx%d, want %dx%d", after.right, after.bottom, wantW, wantH)
	}
}

// --- DPI change ordering ---

// WM_DPICHANGED queues the scale change before the one resize it causes.
func TestDpiChangedQueuesScaleBeforeResize(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "DPI order test", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	for p.events.Len() > 0 {
		p.dequeueEvent()
	}
	var bounds rect
	user32.NewProc("GetWindowRect").Call(uintptr(w.hwnd), uintptr(unsafe.Pointer(&bounds)))
	suggested := outsideGoHeap[rect](t)
	*suggested = rect{left: bounds.left, top: bounds.top, right: bounds.right + 40, bottom: bounds.bottom + 30}
	dpi := uintptr(dpiForWindow(uintptr(w.hwnd)))
	wndProc(w.hwnd, wmDpiChanged, dpi|dpi<<16, uintptr(unsafe.Pointer(suggested)))

	var types []EventType
	for p.events.Len() > 0 {
		if ev := p.dequeueEvent(); ev.Type == EventScaleChanged || ev.Type == EventResize {
			types = append(types, ev.Type)
		}
	}
	if len(types) != 2 || types[0] != EventScaleChanged || types[1] != EventResize {
		t.Errorf("events = %v, want ScaleChanged then one Resize", types)
	}
}

// --- Cursor ---

func TestCursorIDToIDC(t *testing.T) {
	tests := []struct {
		id       int
		wantIDC  uintptr
		wantHide bool
	}{
		{0, idcArrow, false},
		{1, idcHand, false},
		{2, idcIBeam, false},
		{10, idcWait, false},
		{11, 0, true},
		{99, idcArrow, false},
	}
	for _, tt := range tests {
		if idc, hide := cursorIDToIDC(tt.id); idc != tt.wantIDC || hide != tt.wantHide {
			t.Errorf("cursorIDToIDC(%d) = %d, %t, want %d, %t", tt.id, idc, hide, tt.wantIDC, tt.wantHide)
		}
	}
}

// Each window keeps its own cursor.
func TestCursorIsPerWindow(t *testing.T) {
	p := newLimitsTestPlatform(t)
	first, err := p.CreateWindow(Config{Title: "Cursor A", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.CreateWindow(Config{Title: "Cursor B", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	a, b := first.(*win32Window), second.(*win32Window)
	before := b.cursor.Load()
	a.SetCursor(2) // Text
	if a.cursor.Load() == before {
		t.Error("SetCursor did not change the window's cursor")
	}
	if b.cursor.Load() != before {
		t.Error("SetCursor on one window changed another window's cursor")
	}
	a.SetCursor(11)
	if a.cursor.Load() != 0 {
		t.Error("hidden cursor is not 0")
	}
}

// --- Clipboard ---

func TestRetryAttempts(t *testing.T) {
	var sleeps []time.Duration
	sleep := func(d time.Duration) { sleeps = append(sleeps, d) }

	tries := 0
	ok := retryAttempts(10, 5*time.Millisecond, sleep, func() bool {
		tries++
		return tries == 3
	})
	if !ok || tries != 3 || len(sleeps) != 2 {
		t.Errorf("success on try 3: ok=%t tries=%d sleeps=%d, want true 3 2", ok, tries, len(sleeps))
	}

	sleeps, tries = nil, 0
	ok = retryAttempts(10, 5*time.Millisecond, sleep, func() bool {
		tries++
		return false
	})
	if ok || tries != 10 || len(sleeps) != 9 {
		t.Errorf("never succeeds: ok=%t tries=%d sleeps=%d, want false 10 9", ok, tries, len(sleeps))
	}
}

// --- Fullscreen ---

// Fullscreen is not topmost and does not keep a maximized state.
func TestFullscreenIsNotTopmostOrMaximized(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Fullscreen z-order test", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	w.Show()
	procShowWindow.Call(uintptr(w.hwnd), swMaximize)
	w.SetFullscreen(true)

	const gwlExStyle = ^uintptr(19) // GWL_EXSTYLE = -20
	const wsExTopmost = 0x00000008
	exStyle, _, _ := procGetWindowLongPtrW.Call(uintptr(w.hwnd), gwlExStyle)
	if exStyle&wsExTopmost != 0 {
		t.Error("fullscreen window is topmost")
	}
	if w.IsMaximized() {
		t.Error("fullscreen window is still maximized")
	}
	assertFullscreenBounds(t, w)

	w.SetFullscreen(false)
	if !w.IsMaximized() {
		t.Error("leaving fullscreen did not maximize the window again")
	}
	w.Hide()
}
