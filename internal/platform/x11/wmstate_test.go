//go:build linux

package x11

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func atomList(atoms ...Atom) []byte {
	var b []byte
	for _, a := range atoms {
		b = binary.LittleEndian.AppendUint32(b, uint32(a))
	}
	return b
}

func newWMStatePlatform() (*Platform, *wireRecorder) {
	p, rec := newRecordedPlatform()
	p.atoms = &StandardAtoms{NetWMState: 50, NetWMStateFullscreen: 51,
		NetWMStateMaximizedVert: 52, NetWMStateMaximizedHorz: 53, NetWMStateHidden: 54}
	return p, rec
}

// Fullscreen and maximized follow _NET_WM_STATE, so window-manager
// shortcuts and buttons are seen too.
func TestNetWMStateTracksFullscreenAndMaximized(t *testing.T) {
	p, _ := newWMStatePlatform()
	w := p.primary
	a := p.atoms

	p.noteNetWMState(w, atomList(a.NetWMStateMaximizedVert, a.NetWMStateMaximizedHorz))
	if !p.IsMaximized() || p.IsFullscreen() {
		t.Fatalf("max+horz: maximized=%v fullscreen=%v", p.IsMaximized(), p.IsFullscreen())
	}
	p.noteNetWMState(w, atomList(a.NetWMStateMaximizedVert))
	if p.IsMaximized() {
		t.Fatal("vertical maximize alone reported as maximized")
	}
	p.noteNetWMState(w, atomList(a.NetWMStateFullscreen))
	if !p.IsFullscreen() {
		t.Fatal("fullscreen not tracked")
	}
	p.noteNetWMState(w, nil) // property deleted
	if p.IsFullscreen() || p.IsMaximized() {
		t.Fatal("deleted _NET_WM_STATE kept a state")
	}
}

// clientMessages returns the data words of the _NET_WM_STATE client
// messages sent in data.
func clientMessages(data []byte) [][5]uint32 {
	var out [][5]uint32
	for len(data) >= 4 {
		n := int(binary.LittleEndian.Uint16(data[2:4])) * 4
		if data[0] == OpcodeSendEvent && n == 44 {
			ev := data[12:44]
			var words [5]uint32
			for i := range words {
				words[i] = binary.LittleEndian.Uint32(ev[12+4*i:])
			}
			out = append(out, words)
		}
		data = data[n:]
	}
	return out
}

func TestMaximizeTogglesThroughNetWMState(t *testing.T) {
	p, rec := newWMStatePlatform()
	a := p.atoms

	p.Maximize()
	msgs := clientMessages(rec.take())
	if len(msgs) != 1 || msgs[0][0] != 1 || Atom(msgs[0][1]) != a.NetWMStateMaximizedVert || Atom(msgs[0][2]) != a.NetWMStateMaximizedHorz {
		t.Fatalf("Maximize sent %v, want one _NET_WM_STATE_ADD of both maximized atoms", msgs)
	}

	p.noteNetWMState(p.primary, atomList(a.NetWMStateMaximizedVert, a.NetWMStateMaximizedHorz))
	p.Maximize()
	msgs = clientMessages(rec.take())
	if len(msgs) != 1 || msgs[0][0] != 0 {
		t.Fatalf("Maximize on a maximized window sent %v, want one _NET_WM_STATE_REMOVE", msgs)
	}
}

// sizeHints returns the min and max sizes of the last WM_NORMAL_HINTS write.
func sizeHints(t *testing.T, data []byte) (minW, minH, maxW, maxH uint32) {
	t.Helper()
	var last []byte
	for _, cp := range changeProperties(data) {
		if cp.property == AtomWMNormalHints {
			last = cp.value
		}
	}
	if last == nil {
		t.Fatal("no WM_NORMAL_HINTS written")
	}
	u := func(i int) uint32 { return binary.LittleEndian.Uint32(last[4*i:]) }
	return u(5), u(6), u(7), u(8)
}

// Setting the max size keeps the min size, and both are in physical pixels.
func TestSizeLimitsKeepEachOtherAndScale(t *testing.T) {
	p, rec := newRecordedPlatform()
	p.scaleFactor = 2

	p.SetMinSize(100, 50)
	p.SetMaxSize(400, 300)
	minW, minH, maxW, maxH := sizeHints(t, rec.take())
	if minW != 200 || minH != 100 || maxW != 800 || maxH != 600 {
		t.Fatalf("hints min %dx%d max %dx%d, want min 200x100 max 800x600", minW, minH, maxW, maxH)
	}
}

// A window created fullscreen asks for it with the _NET_WM_STATE property,
// which is how an unmapped window does (EWMH).
func TestStartupFullscreenSetsNetWMStateProperty(t *testing.T) {
	p, rec := newWMStatePlatform()
	if err := p.applyWindowProperties(p.conn, p.primary.window, p.atoms, Config{Fullscreen: true}); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, cp := range changeProperties(rec.take()) {
		if cp.property == p.atoms.NetWMState {
			found = cp.typ == AtomAtom && bytes.Equal(cp.value, atomList(p.atoms.NetWMStateFullscreen))
		}
	}
	if !found {
		t.Fatal("_NET_WM_STATE = [_NET_WM_STATE_FULLSCREEN] not written")
	}
}

func TestFocusWhileGrabbedIsAFocusChange(t *testing.T) {
	p, _ := newRecordedPlatform()
	for _, tc := range []struct {
		mode uint8
		want bool
	}{{0, true}, {1, false}, {2, false}, {3, true}} {
		got := p.handleEvent(&FocusInEvent{FocusEvent{Detail: 3, Event: p.primary.window, Mode: tc.mode}})
		if (got.Type == EventTypeFocus) != tc.want {
			t.Errorf("FocusIn mode %d: event %+v, want focus event %v", tc.mode, got, tc.want)
		}
		got = p.handleEvent(&FocusOutEvent{FocusEvent{Detail: 3, Event: p.primary.window, Mode: tc.mode}})
		if (got.Type == EventTypeFocus) != tc.want {
			t.Errorf("FocusOut mode %d: event %+v, want focus event %v", tc.mode, got, tc.want)
		}
	}
}

// CursorNone sets a blank cursor whose pixmap is cleared first.
func TestCursorNoneSetsClearedBlankCursor(t *testing.T) {
	p, rec := newRecordedPlatform()
	p.SetCursor(11)
	data := rec.take()
	var ops []uint8
	var windowCursor uint32
	for len(data) >= 4 {
		n := int(binary.LittleEndian.Uint16(data[2:4])) * 4
		ops = append(ops, data[0])
		if data[0] == OpcodeChangeWindowAttrs {
			windowCursor = binary.LittleEndian.Uint32(data[12:16])
		}
		data = data[n:]
	}
	putAt, cursorAt := -1, -1
	for i, op := range ops {
		switch op {
		case OpcodePutImage:
			putAt = i
		case OpcodeCreateCursor:
			cursorAt = i
		}
	}
	if putAt < 0 || cursorAt < 0 || putAt > cursorAt {
		t.Fatalf("requests %v: want the pixmap cleared (PutImage) before CreateCursor", ops)
	}
	if p.blankCursorID == 0 || windowCursor != uint32(p.blankCursorID) {
		t.Fatalf("window cursor = %#x, want the blank cursor %#x", windowCursor, p.blankCursorID)
	}
}
