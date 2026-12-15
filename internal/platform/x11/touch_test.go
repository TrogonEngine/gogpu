//go:build linux

package x11

import (
	"encoding/binary"
	"io"
	"testing"
	"time"

	"github.com/gogpu/gpucontext"
	"github.com/trogonengine/platform/internal/platform/eventqueue"
)

func TestHandleXITouchEventPrimaryTouchEndsPrimary(t *testing.T) {
	w := &x11Window{
		startTime:     time.Now(),
		activeTouches: make(map[uint32]bool),
		events:        eventqueue.New[PlatformEvent](eventqueue.DefaultCapacity),
	}
	w.handleXITouchEvent(&XIDeviceEvent{EventType: XITouchBegin, Detail: 7})
	w.handleXITouchEvent(&XIDeviceEvent{EventType: XITouchBegin, Detail: 8})
	w.handleXITouchEvent(&XIDeviceEvent{EventType: XITouchEnd, Detail: 7})
	w.handleXITouchEvent(&XIDeviceEvent{EventType: XITouchEnd, Detail: 8})

	want := []struct {
		typ     gpucontext.PointerEventType
		id      int
		primary bool
	}{
		{gpucontext.PointerDown, 7, true},
		{gpucontext.PointerDown, 8, false},
		{gpucontext.PointerUp, 7, true},
		{gpucontext.PointerUp, 8, false},
	}
	for i, wnt := range want {
		ev, ok := w.dequeueEvent()
		if !ok {
			t.Fatalf("event %d missing", i)
		}
		if ev.Pointer.Type != wnt.typ || ev.Pointer.PointerID != wnt.id || ev.Pointer.IsPrimary != wnt.primary {
			t.Errorf("event %d = %v id %d primary %v, want %v id %d primary %v",
				i, ev.Pointer.Type, ev.Pointer.PointerID, ev.Pointer.IsPrimary, wnt.typ, wnt.id, wnt.primary)
		}
	}
	if w.hasPrimary {
		t.Error("hasPrimary still set after every touch ended")
	}
}

func newTouchTestPlatform(scale float64) (*Platform, *x11Window) {
	w := &x11Window{
		startTime:     time.Now(),
		activeTouches: make(map[uint32]bool),
		events:        eventqueue.New[PlatformEvent](eventqueue.DefaultCapacity),
	}
	return &Platform{
		conn:        &Connection{byteOrder: LSBFirst},
		xi:          &XIExtension{MajorOpcode: 131},
		scaleFactor: scale,
		primary:     w,
	}, w
}

// Touch positions arrive in physical pixels and must be delivered in logical
// DIP, like pointer events.
func TestHandleGenericEventScalesTouchToLogical(t *testing.T) {
	p, w := newTouchTestPlatform(2)
	buf := make([]byte, xiDeviceEventFixedSize)
	buf[0] = EventGenericEvent
	buf[1] = 131
	binary.LittleEndian.PutUint16(buf[8:10], XITouchBegin)
	binary.LittleEndian.PutUint32(buf[16:20], 3)          // detail
	binary.LittleEndian.PutUint32(buf[40:44], 0x00C80000) // event_x = 200
	binary.LittleEndian.PutUint32(buf[44:48], 0x00640000) // event_y = 100

	p.handleGenericEvent(w, &GenericEvent{Extension: 131, EventType: XITouchBegin, Data: buf})

	ev, ok := w.dequeueEvent()
	if !ok {
		t.Fatal("no event queued")
	}
	if ev.Pointer.X != 100 || ev.Pointer.Y != 50 || ev.Pointer.PointerID != 3 {
		t.Fatalf("touch = (%v, %v) id %d, want (100, 50) id 3", ev.Pointer.X, ev.Pointer.Y, ev.Pointer.PointerID)
	}
}

// A programmatic close goes through the same close event as one from the
// window manager, so the application's close handler can veto it.
func TestCloseWindowQueuesCloseEvent(t *testing.T) {
	p, w := newTouchTestPlatform(1)
	p.CloseWindow()
	ev, ok := w.dequeueEvent()
	if !ok || ev.Type != EventTypeClose {
		t.Fatalf("queued event = %v (ok %v), want EventTypeClose", ev.Type, ok)
	}
	if !p.ShouldClose() {
		t.Error("ShouldClose = false after CloseWindow")
	}
}

// Losing the connection or the window yields a close that the application
// cannot veto.
func TestConnectionLossQueuesForcedClose(t *testing.T) {
	p, _ := newTouchTestPlatform(1)
	p.conn.eventQ = newEventQueue()
	p.conn.done = make(chan struct{})
	close(p.conn.done)

	ev := p.PollEvents()
	if ev.Type != EventTypeClose || !ev.Forced {
		t.Fatalf("PollEvents = %+v, want forced EventTypeClose", ev)
	}
}

func TestDestroyNotifyIsForcedClose(t *testing.T) {
	p, w := newTouchTestPlatform(1)
	w.window = 42
	ev := p.handleEvent(&DestroyNotifyEvent{Window: 42})
	if ev.Type != EventTypeClose || !ev.Forced {
		t.Fatalf("handleEvent(DestroyNotify) = %+v, want forced EventTypeClose", ev)
	}
}

func TestIsTextRune(t *testing.T) {
	for r, want := range map[rune]bool{
		'a': true, ' ': true, '~': true, 0xa0: true, 'é': true, 'ж': true, '😀': true,
		0: false, '\t': false, '\r': false, 0x1b: false, 0x7f: false, 0x85: false, 0x9f: false,
	} {
		if got := IsTextRune(r); got != want {
			t.Errorf("IsTextRune(%U) = %v, want %v", r, got, want)
		}
	}
}

// Events that arrive while a drop waits for its data still reach the
// application instead of being discarded.
func TestXdndDropWaitKeepsUnrelatedEvents(t *testing.T) {
	conn, server := newPipeConnection(t)
	go func() { _, _ = io.Copy(io.Discard, server) }()
	conn.eventQ = newEventQueue()

	p, w := newTouchTestPlatform(1)
	p.conn = conn
	p.xdnd = &xdndAtoms{Selection: 500, Position: 501, Finished: 502}
	w.window = 42
	w.xdndState.dropPending = true

	conn.eventQ.push(&DestroyNotifyEvent{Window: 42})
	conn.eventQ.push(&SelectionNotifyEvent{Requestor: 42, Selection: 500, Property: AtomNone})

	if ev := p.waitForXdndSelectionNotify(w); ev.Type != EventTypeNone {
		t.Fatalf("refused drop = %v, want EventTypeNone", ev.Type)
	}
	ev, ok := w.dequeueEvent()
	if !ok || ev.Type != EventTypeClose {
		t.Fatalf("queued event = %v (ok %v), want the close that arrived mid-drop", ev.Type, ok)
	}
}

// EWMH: a client must release its implicit pointer grab before asking the
// window manager to move or resize, or the window manager cannot grab.
func TestFramelessMoveReleasesPointerGrabFirst(t *testing.T) {
	p, rec := newRecordedPlatform()
	p.atoms = &StandardAtoms{NetWMMoveresize: 77}
	w := p.primary
	w.frameless = true
	w.hitTestCallback = func(x, y float64) gpucontext.HitTestResult { return gpucontext.HitTestCaption }

	p.handleButtonPress(w, &ButtonPressEvent{ButtonEvent{Detail: 1, Time: 1234, RootX: 10, RootY: 20}})

	var ops []byte
	for data := rec.data; len(data) >= 4; {
		n := int(binary.LittleEndian.Uint16(data[2:4])) * 4
		ops = append(ops, data[0])
		data = data[n:]
	}
	if len(ops) != 2 || ops[0] != OpcodeUngrabPointer || ops[1] != OpcodeSendEvent {
		t.Fatalf("requests = %v, want UngrabPointer then SendEvent", ops)
	}
	if ts := binary.LittleEndian.Uint32(rec.data[4:8]); ts != 1234 {
		t.Errorf("UngrabPointer time = %d, want the press time 1234", ts)
	}
	if _, ok := w.dequeueEvent(); ok {
		t.Error("a press handed to the window manager also reached the application")
	}
}
