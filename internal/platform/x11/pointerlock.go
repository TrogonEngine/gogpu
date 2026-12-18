//go:build linux

package x11

// pointerLock turns the positions of a locked pointer into motion.
//
// The pointer is held near a target, normally the center of the window, by
// warping it back when it has strayed. Motion is the difference between two
// successive positions and never the distance from the target: events that
// were under way before a warp would count that distance again and again, and
// a warp that cannot reach its target would feed itself. All coordinates are
// whole physical pixels of the window, as the server reports them.
//
// The zero value is a pointer resting on its target. Guarded by
// x11Window.eventMu.
type pointerLock struct {
	// x, y is the last position, relative to the target (cursorCenterX and
	// cursorCenterY of the window).
	x, y int

	// fresh is true until the first position after the lock began, or after
	// the window changed. That position is where motion starts.
	fresh bool

	// warping is true from the warp request numbered warpSeq until the
	// pointer is seen at the target.
	warping bool
	warpSeq uint16
}

// strayDivisor sets how far the pointer may stray before it is warped back:
// the visible window's smaller side divided by this. A warp for every motion
// would cost motion, as it discards the fraction of a pixel the server keeps
// (XWayland scales motion by the fractional output scale).
const strayDivisor = 20

// started notes the warp request seq to the target, which starts the lock
// over: motion begins where the pointer lands.
func (l *pointerLock) started(seq uint16) {
	*l = pointerLock{fresh: true, warping: true, warpSeq: seq}
}

// move takes the position of a MotionNotify, relative to the target, and
// answers the motion since the last one. seq is the event's sequence number:
// the last request the server had carried out.
func (l *pointerLock) move(x, y int, seq uint16) (dx, dy int) {
	// Sequence numbers wrap at 16 bits.
	warped := l.warping && int16(seq-l.warpSeq) >= 0
	landed := warped && x*x+y*y <= sq(x-l.x)+sq(y-l.y)

	switch {
	case l.fresh:
		if x == 0 && y == 0 {
			landed = true // it was there already
		} else if !warped {
			return 0, 0 // from before the lock
		}
		l.fresh = false
	case landed:
		dx, dy = x, y
	default:
		dx, dy = x-l.x, y-l.y
	}
	if landed {
		l.warping = false
	}
	l.x, l.y = x, y
	return dx, dy
}

// strayed reports whether the pointer is radius or more away from the target
// on either axis and no warp is on its way to bring it back. seq is as in
// move.
func (l *pointerLock) strayed(radius int, seq uint16) bool {
	if l.fresh || l.warping && int16(seq-l.warpSeq) < 0 {
		return false
	}
	return max(l.x, -l.x, l.y, -l.y) >= radius
}

func sq(v int) int { return v * v }

// visibleSpan answers the middle and the length of the part of a window that
// is on the root window, along one axis and in window coordinates. Without a
// visible part, or an unknown root size, it is all of the window.
func visibleSpan(origin, size, root int) (middle, length int) {
	low, high := max(0, -origin), min(size, root-origin)
	if root <= 0 || low >= high {
		low, high = 0, size
	}
	return (low + high) / 2, high - low
}

// lockedMotion processes a MotionNotify of the locked pointer and answers its
// motion in physical pixels. It warps the pointer back when it has strayed.
func (p *Platform) lockedMotion(w *x11Window, e *MotionNotifyEvent) (dx, dy int) {
	w.eventMu.Lock()
	defer w.eventMu.Unlock()

	centerX, centerY := int(w.cursorCenterX), int(w.cursorCenterY)
	dx, dy = w.lock.move(int(e.EventX)-centerX, int(e.EventY)-centerY, e.Sequence)
	if dx == 0 && dy == 0 {
		return 0, 0
	}

	// The server keeps the pointer on the screen, so a target beyond its
	// edge is out of reach.
	var rootW, rootH int
	if screen := p.conn.DefaultScreen(); screen != nil {
		rootW, rootH = int(screen.WidthInPixels), int(screen.HeightInPixels)
	}
	x, width := visibleSpan(int(e.RootX)-int(e.EventX), w.width, rootW)
	y, height := visibleSpan(int(e.RootY)-int(e.EventY), w.height, rootH)
	if !w.lock.strayed(max(1, min(width, height)/strayDivisor), e.Sequence) {
		return dx, dy
	}
	w.lock.x += centerX - x
	w.lock.y += centerY - y
	w.cursorCenterX, w.cursorCenterY = int16(x), int16(y)
	if seq, err := p.conn.warpPointer(0, w.window, 0, 0, 0, 0, int16(x), int16(y)); err == nil {
		w.lock.warping, w.lock.warpSeq = true, seq
	}
	return dx, dy
}

// centerLockedPointer warps the locked pointer to the center of w and starts
// the lock over, so the jump is not reported as motion.
func (p *Platform) centerLockedPointer(w *x11Window) {
	w.eventMu.Lock()
	defer w.eventMu.Unlock()
	w.cursorCenterX, w.cursorCenterY = int16(w.width/2), int16(w.height/2)
	if seq, err := p.conn.warpPointer(0, w.window, 0, 0, 0, 0, w.cursorCenterX, w.cursorCenterY); err == nil {
		w.lock.started(seq)
	}
}
