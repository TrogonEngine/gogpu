//go:build linux

package x11

import "testing"

// At scale 2 the warp-back lands on the physical center and must be ignored;
// real motion reports its delta in logical units.
func TestLockedCursorHiDPIWarpBack(t *testing.T) {
	p, rec := newRecordedPlatform()
	p.scaleFactor = 2
	w := p.primary
	w.width, w.height = 400, 400
	p.SetCursorMode(1)
	_ = rec.take()
	_ = popPointer(w)

	p.handleMotionNotify(w, &MotionNotifyEvent{EventX: w.cursorCenterX, EventY: w.cursorCenterY})
	if evs, sent := popPointer(w), rec.take(); len(evs) != 0 || len(sent) != 0 {
		t.Fatalf("warp-back at the center produced %d events and %d request bytes", len(evs), len(sent))
	}

	p.handleMotionNotify(w, &MotionNotifyEvent{EventX: w.cursorCenterX + 20, EventY: w.cursorCenterY - 10})
	evs := popPointer(w)
	if len(evs) != 1 || evs[0].DeltaX != 10 || evs[0].DeltaY != -5 {
		t.Fatalf("motion events = %+v, want one with delta (10, -5)", evs)
	}
	if sent := rec.take(); len(sent) == 0 || sent[0] != OpcodeWarpPointer {
		t.Fatal("no warp back to the center")
	}
}

// Leaving locked mode puts the pointer back where it was, in physical pixels.
func TestUnlockRestoresPhysicalPosition(t *testing.T) {
	p, rec := newRecordedPlatform()
	p.scaleFactor = 2
	w := p.primary
	w.width, w.height = 400, 400
	w.mouseX, w.mouseY = 30, 40 // logical
	p.SetCursorMode(1)
	_ = rec.take()
	p.SetCursorMode(0)
	data := rec.take()
	for len(data) >= 4 {
		n := int(uint16(data[2])|uint16(data[3])<<8) * 4
		if data[0] == OpcodeWarpPointer {
			x := int16(uint16(data[20]) | uint16(data[21])<<8)
			y := int16(uint16(data[22]) | uint16(data[23])<<8)
			if x != 60 || y != 80 {
				t.Fatalf("restore warp to (%d, %d), want physical (60, 80)", x, y)
			}
			return
		}
		data = data[n:]
	}
	t.Fatal("no restore warp")
}
