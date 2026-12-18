//go:build linux

package x11

import (
	"encoding/binary"
	"fmt"
	"math"
	"testing"
)

// lockServer plays the X server for a locked pointer: it carries out the
// WarpPointer requests of the platform and answers them, and device motion,
// with MotionNotify events. Like XWayland it keeps a fractional position and
// reports whole pixels. Coordinates are relative to the window.
type lockServer struct {
	t    *testing.T
	p    *Platform
	rec  *wireRecorder
	seq  uint16 // last request carried out
	x, y float64
	// The window's place on the root window, which is rootW x rootH.
	originX, originY, rootW, rootH int
	queue                          []*MotionNotifyEvent
	warps                          int
}

func newLockServer(t *testing.T, scale float64, width, height int) *lockServer {
	p, rec := newRecordedPlatform()
	p.scaleFactor = scale
	p.primary.width, p.primary.height = width, height
	s := &lockServer{t: t, p: p, rec: rec, x: 10, y: 20, rootW: 8192, rootH: 8192}
	screen := &p.conn.setup.Screens[0]
	screen.WidthInPixels, screen.HeightInPixels = uint16(s.rootW), uint16(s.rootH)
	s.seq = uint16(p.conn.nextSeq.Load())
	return s
}

// place moves the pointer as far as the window and the screen let it, and
// reports where it is.
func (s *lockServer) place(x, y float64) {
	clamp := func(v float64, origin, size, root int) float64 {
		low, high := max(0, -origin), min(size, root-origin)-1
		return min(max(v, float64(low)), float64(high))
	}
	s.x = clamp(x, s.originX, s.p.primary.width, s.rootW)
	s.y = clamp(y, s.originY, s.p.primary.height, s.rootH)
	ex, ey := int16(math.Floor(s.x)), int16(math.Floor(s.y))
	s.queue = append(s.queue, &MotionNotifyEvent{
		Sequence: s.seq,
		EventX:   ex, EventY: ey,
		RootX: ex + int16(s.originX), RootY: ey + int16(s.originY),
	})
}

// move is motion of the device, in physical pixels.
func (s *lockServer) move(dx, dy float64) { s.place(s.x+dx, s.y+dy) }

// serve carries out the requests sent since the last call.
func (s *lockServer) serve() {
	data := s.rec.take()
	for len(data) >= 4 {
		n := int(binary.LittleEndian.Uint16(data[2:4])) * 4
		s.seq++
		if data[0] == OpcodeWarpPointer {
			s.warps++
			s.place(float64(int16(binary.LittleEndian.Uint16(data[20:]))), float64(int16(binary.LittleEndian.Uint16(data[22:]))))
		}
		data = data[n:]
	}
}

// settle runs client and server until neither has anything left to do, and
// answers the motion the platform reported, in logical units.
func (s *lockServer) settle() (dx, dy float64, events int) {
	s.t.Helper()
	for round := 0; ; round++ {
		if round > 50 {
			s.t.Fatalf("the pointer never rests: motion (%v, %v) after %d rounds", dx, dy, round)
		}
		s.serve()
		if len(s.queue) == 0 {
			return dx, dy, events
		}
		queue := s.queue
		s.queue = nil
		for _, e := range queue {
			s.p.handleEvent(e)
		}
		for _, ev := range popPointer(s.p.primary) {
			dx, dy, events = dx+ev.DeltaX, dy+ev.DeltaY, events+1
		}
	}
}

// lock locks the pointer and checks that this alone moves nothing.
func (s *lockServer) lock() {
	s.t.Helper()
	s.p.SetCursorMode(1)
	if dx, dy, n := s.settle(); n != 0 {
		s.t.Fatalf("locking reported %d events, motion (%v, %v)", n, dx, dy)
	}
}

// wantMotion fails unless (dx, dy) is the physical motion (px, py) within
// slack physical pixels.
func (s *lockServer) wantMotion(what string, dx, dy, px, py, slack float64) {
	s.t.Helper()
	scale := s.p.ScaleFactor()
	if math.Abs(dx*scale-px) > slack+1e-6 || math.Abs(dy*scale-py) > slack+1e-6 {
		s.t.Errorf("%s: reported (%v, %v) physical pixels, want (%v, %v) within %v", what, dx*scale, dy*scale, px, py, slack)
	}
}

func forEachLock(t *testing.T, test func(t *testing.T, s *lockServer)) {
	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2} {
		for _, size := range [][2]int{{1200, 900}, {1201, 901}, {1202, 905}, {333, 251}} {
			t.Run(fmt.Sprintf("%v/%dx%d", scale, size[0], size[1]), func(t *testing.T) {
				test(t, newLockServer(t, scale, size[0], size[1]))
			})
		}
	}
}

// An untouched mouse is no motion, however the window size and the scale
// round.
func TestLockedPointerAtRest(t *testing.T) {
	forEachLock(t, func(t *testing.T, s *lockServer) {
		s.lock()
		for range 3 { // locking again over the same spot is no motion either
			s.p.handleFocusOut(s.p.primary)
			s.p.handleFocusIn(s.p.primary)
			if dx, dy, n := s.settle(); n != 0 {
				t.Fatalf("%d events, motion (%v, %v)", n, dx, dy)
			}
		}
	})
}

// Every pixel of motion is reported once, also when many events are under
// way before the server carries out a warp.
func TestLockedMotionCountsOnce(t *testing.T) {
	forEachLock(t, func(t *testing.T, s *lockServer) {
		s.lock()
		for _, batch := range []int{1, 2, 7, 20} {
			var dx, dy float64
			moved := 0
			for range 30 {
				for range batch {
					s.move(-5, 3)
					moved++
				}
				x, y, _ := s.settle()
				dx, dy = dx+x, dy+y
			}
			s.wantMotion(fmt.Sprintf("batches of %d", batch), dx, dy, float64(-5*moved), float64(3*moved), 0)
		}
		if s.warps < 5 {
			t.Errorf("%d warps, the pointer would have left the window", s.warps)
		}
	})
}

// Motion of fractions of a pixel adds up, and a trembling hand does not turn
// the view: the fraction the server keeps is not thrown away by a warp for
// every event.
func TestLockedMotionKeepsFractions(t *testing.T) {
	forEachLock(t, func(t *testing.T, s *lockServer) {
		s.lock()
		step := 1 / s.p.ScaleFactor() * 0.5
		var dx, dy float64
		add := func(x, y float64) {
			s.move(x, y)
			mx, my, _ := s.settle()
			dx, dy = dx+mx, dy+my
		}
		for range 200 {
			add(step, -step)
		}
		s.wantMotion("slow motion", dx, dy, 200*step, -200*step, float64(s.warps))

		s.lockAgain()
		dx, dy = 0, 0
		for range 200 {
			add(1.5, 1.5)
			add(-1.5, -1.5)
		}
		s.wantMotion("trembling", dx, dy, 0, 0, 0)
	})
}

func (s *lockServer) lockAgain() {
	s.t.Helper()
	s.p.SetCursorMode(0)
	s.settle()
	s.lock()
}

// A window that shrinks under the locked pointer takes the center with it;
// the old center may be out of reach.
func TestLockedPointerSurvivesResize(t *testing.T) {
	forEachLock(t, func(t *testing.T, s *lockServer) {
		s.lock()
		w := s.p.primary
		for _, div := range []int{3, 1} {
			width, height := w.width/div, w.height/div
			if div == 1 {
				width, height = w.width*3, w.height*3
			}
			// The server confines the pointer to the new size by itself.
			s.p.handleEvent(&ConfigureNotifyEvent{Window: w.window, Width: uint16(width), Height: uint16(height)})
			s.move(0, 0)
			if dx, dy, n := s.settle(); n != 0 {
				t.Fatalf("resize to %dx%d reported %d events, motion (%v, %v)", width, height, n, dx, dy)
			}
			if x, y := int(s.x), int(s.y); x != width/2 || y != height/2 {
				t.Errorf("pointer at (%d, %d) of a %dx%d window", x, y, width, height)
			}
			s.move(-4, 2)
			dx, dy, _ := s.settle()
			s.wantMotion("after the resize", dx, dy, -4, 2, 0)
		}
	})
}

// A window that moves under the locked pointer is no motion of the mouse.
func TestLockedPointerSurvivesMove(t *testing.T) {
	s := newLockServer(t, 1.5, 1202, 905)
	s.lock()
	w := s.p.primary
	s.p.handleEvent(&ConfigureNotifyEvent{Window: w.window, X: -900, Width: uint16(w.width), Height: uint16(w.height)})
	s.originX = -900
	s.move(0, 0) // the server brings the pointer back on the screen
	if dx, dy, n := s.settle(); n != 0 {
		t.Fatalf("the move reported %d events, motion (%v, %v)", n, dx, dy)
	}
	s.move(6, 3)
	dx, dy, _ := s.settle()
	s.wantMotion("after the move", dx, dy, 6, 3, 0)
}

// Without the focus the grab is gone, and the pointer is the user's: it moves
// over the window, or the window under it, without a warp.
func TestUnfocusedLockLeavesPointerAlone(t *testing.T) {
	s := newLockServer(t, 1.5, 1202, 905)
	s.lock()
	w := s.p.primary
	s.p.handleFocusOut(w)
	warps := s.warps
	s.move(300, 200)
	s.p.handleEvent(&ConfigureNotifyEvent{Window: w.window, Width: 900, Height: 700})
	s.move(-100, 0)
	if dx, dy, _ := s.settle(); dx != 0 || dy != 0 || s.warps != warps {
		t.Errorf("unfocused: motion (%v, %v) and %d warps", dx, dy, s.warps-warps)
	}
	s.p.handleFocusIn(w)
	if dx, dy, n := s.settle(); n != 0 {
		t.Errorf("focus reported %d events, motion (%v, %v)", n, dx, dy)
	}
	s.move(6, -3)
	dx, dy, _ := s.settle()
	s.wantMotion("focused again", dx, dy, 6, -3, 0)
}

// With the center of the window beyond the edge of the screen, the pointer
// is held in the middle of the part that shows.
func TestLockedPointerPartlyOffScreen(t *testing.T) {
	forEachLock(t, func(t *testing.T, s *lockServer) {
		w := s.p.primary
		s.originX = -w.width * 3 / 4
		s.originY = s.rootH - w.height/4
		s.lock()
		var dx, dy float64
		for i := range 400 {
			step := 3.0
			if i%100 >= 50 {
				step = -2
			}
			s.move(step, step)
			x, y, _ := s.settle()
			dx, dy = dx+x, dy+y
		}
		// Only the first moves, at the edge the first warp reached, may be cut.
		s.wantMotion("motion", dx, dy, 200, 200, 12)
	})
}

// A server that ignores the warp leaves the motion what it is.
func TestLockedMotionWithoutWarps(t *testing.T) {
	s := newLockServer(t, 1.5, 1202, 905)
	s.p.SetCursorMode(1)
	s.seq = uint16(s.p.conn.nextSeq.Load())
	_ = s.rec.take()
	s.place(100, 100) // where the pointer was
	var dx, dy float64
	for range 100 {
		s.move(3, 2)
	}
	for _, e := range s.queue {
		e.Sequence = uint16(s.p.conn.nextSeq.Load())
		s.p.handleEvent(e)
	}
	for _, ev := range popPointer(s.p.primary) {
		dx, dy = dx+ev.DeltaX, dy+ev.DeltaY
	}
	s.wantMotion("motion", dx, dy, 300, 200, 0)
}

// Sequence numbers wrap: an event is after a warp also when its number is
// the smaller one.
func TestLockedMotionSequenceWrap(t *testing.T) {
	s := newLockServer(t, 1, 1200, 900)
	s.p.conn.nextSeq.Store(math.MaxUint16 - 4)
	s.seq = uint16(s.p.conn.nextSeq.Load())
	s.lock()
	var dx, dy float64
	for range 100 {
		for range 5 {
			s.move(7, -7)
		}
		x, y, _ := s.settle()
		dx, dy = dx+x, dy+y
	}
	s.wantMotion("motion", dx, dy, 3500, -3500, 0)
}

// Unlocking puts the pointer back on the very pixel it left.
func TestUnlockRestoresPixel(t *testing.T) {
	for _, scale := range []float64{1, 1.25, 1.5, 1.75, 2} {
		s := newLockServer(t, scale, 1201, 901)
		for x := 1; x < 1200; x += 7 {
			y := x * 3 / 4
			s.place(float64(x), float64(y))
			s.settle()
			s.lock()
			s.p.SetCursorMode(0)
			s.settle()
			if int(s.x) != x || int(s.y) != y {
				t.Fatalf("scale %v: pointer back at (%v, %v), was at (%d, %d)", scale, s.x, s.y, x, y)
			}
		}
	}
}
