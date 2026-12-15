//go:build windows

package platform

import (
	"runtime"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func newLimitsTestPlatform(t *testing.T) *windowsPlatform {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	p := newPlatformManager().(*windowsPlatform)
	if err := p.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		p.Destroy()
		windows.NewLazySystemDLL("ole32.dll").NewProc("OleUninitialize").Call()
	})
	return p
}

// MINMAXINFO takes physical outer sizes: the logical client limits are
// scaled by the DPI and grown by the window frame.
func TestGetMinMaxInfoConvertsLogicalClientLimits(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Limits test", Width: 640, Height: 480, MinWidth: 400, MinHeight: 300, MaxWidth: 1000, MaxHeight: 800})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)

	mmi := outsideGoHeap[minMaxInfo](t)
	wndProc(w.hwnd, wmGetMinMaxInfo, 0, uintptr(unsafe.Pointer(mmi)))

	minW, minH := w.outerSizeForClient(400, 300)
	maxW, maxH := w.outerSizeForClient(1000, 800)
	if mmi.ptMinTrackSize.x != minW || mmi.ptMinTrackSize.y != minH {
		t.Errorf("min track size = %dx%d, want %dx%d", mmi.ptMinTrackSize.x, mmi.ptMinTrackSize.y, minW, minH)
	}
	if mmi.ptMaxTrackSize.x != maxW || mmi.ptMaxTrackSize.y != maxH {
		t.Errorf("max track size = %dx%d, want %dx%d", mmi.ptMaxTrackSize.x, mmi.ptMaxTrackSize.y, maxW, maxH)
	}
	physW, _ := logicalToPhysical(400, 300, dpiForWindow(uintptr(w.hwnd)))
	if minW <= physW {
		t.Errorf("outer min width %d does not include the frame around client width %d", minW, physW)
	}
}

func TestLogicalToPhysicalScalesByDpi(t *testing.T) {
	if w, h := logicalToPhysical(800, 600, 144); w != 1200 || h != 900 {
		t.Errorf("logicalToPhysical(800, 600, 144) = %dx%d, want 1200x900", w, h)
	}
}

// A frameless window delivers WM_SIZE while it is being created; the resize
// must carry the new window's id, not zero.
func TestFramelessWindowCreationStampsResizeWithWindowID(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Frameless test", Width: 320, Height: 240, Frameless: true})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	if w.id == 0 {
		t.Fatal("window id is zero")
	}
	for p.events.Len() > 0 {
		ev := p.dequeueEvent()
		if ev.Type == EventResize && ev.WindowID != w.id {
			t.Errorf("resize during creation has WindowID %d, want %d", ev.WindowID, w.id)
		}
	}
}

// Alt+letter arrives as WM_SYSCHAR and is a shortcut, not text.
func TestSysCharIsNotText(t *testing.T) {
	p := newLimitsTestPlatform(t)
	created, err := p.CreateWindow(Config{Title: "Char test", Width: 320, Height: 240})
	if err != nil {
		t.Fatal(err)
	}
	w := created.(*win32Window)
	for p.events.Len() > 0 {
		p.dequeueEvent()
	}
	wndProc(w.hwnd, wmSysChar, 'f', 0)
	wndProc(w.hwnd, wmChar, 'g', 0)
	var chars []rune
	for p.events.Len() > 0 {
		if ev := p.dequeueEvent(); ev.Type == EventChar {
			chars = append(chars, ev.Char)
		}
	}
	if len(chars) != 1 || chars[0] != 'g' {
		t.Errorf("char events = %q, want only 'g'", string(chars))
	}
}
