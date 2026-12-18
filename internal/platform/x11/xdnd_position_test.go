//go:build linux

package x11

import (
	"io"
	"net"
	"testing"
)

// A file drag is at the same points of the window as the pointer, on a display
// of any scale.
func TestXdndPositionInPoints(t *testing.T) {
	for _, scale := range []float64{1, 1.5, 2} {
		server, client := net.Pipe()
		go func() { _, _ = io.Copy(io.Discard, server) }()
		p := &Platform{conn: &Connection{conn: client, byteOrder: LSBFirst}, xdnd: &xdndAtoms{}, scaleFactor: scale}
		w := &x11Window{xdndState: xdndState{hasURIList: true}}
		// The first position enters the window, the next one moves over it.
		for _, want := range []EventType{EventTypeDragEnter, EventTypeDragMove} {
			e := p.handleXdndPosition(w, [5]uint32{2: 300<<16 | 120})
			if e.Type != want || e.DragX != 300/scale || e.DragY != 120/scale {
				t.Errorf("scale %v: %v at %v, %v, want %v at %v, %v", scale, e.Type, e.DragX, e.DragY, want, 300/scale, 120/scale)
			}
			if w.xdndState.lastX != e.DragX || w.xdndState.lastY != e.DragY {
				t.Errorf("scale %v: the drop would be at %v, %v", scale, w.xdndState.lastX, w.xdndState.lastY)
			}
		}
		_ = client.Close()
		_ = server.Close()
	}
}
