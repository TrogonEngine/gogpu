package input

import (
	"sync"
	"testing"
)

// Scroll added concurrently from several threads accumulates without lost
// updates or torn reads.
func TestMouseScrollAccumulatesConcurrently(t *testing.T) {
	var m MouseState
	const writers, perWriter = 4, 2000
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				m.SetScroll(1, 2)
			}
		}()
	}
	done := make(chan struct{})
	var sumX, sumY float32
	go func() {
		defer close(done)
		for i := 0; i < 500; i++ {
			x, y := m.Scroll()
			if y != 2*x {
				sumX, sumY = x, y // torn read
				return
			}
		}
	}()
	wg.Wait()
	<-done
	if sumY != 2*sumX {
		t.Fatalf("torn scroll read (%v, %v)", sumX, sumY)
	}
	x, y := m.Scroll()
	if want := float32(writers * perWriter); x != want || y != 2*want {
		t.Fatalf("accumulated scroll = (%v, %v), want (%v, %v)", x, y, want, 2*want)
	}
	m.UpdateFrame()
	if x, y := m.Scroll(); x != 0 || y != 0 {
		t.Fatalf("scroll after UpdateFrame = (%v, %v), want (0, 0)", x, y)
	}
}

// Position is read as a whole: a reader never sees x from one SetPosition and
// y from another.
func TestMousePositionReadWhole(t *testing.T) {
	var m MouseState
	stop := make(chan struct{})
	go func() {
		for i := float32(0); ; i++ {
			select {
			case <-stop:
				return
			default:
				m.SetPosition(i, -i)
			}
		}
	}()
	for i := 0; i < 100000; i++ {
		if x, y := m.Position(); x != -y {
			close(stop)
			t.Fatalf("torn position read: (%v, %v)", x, y)
		}
	}
	close(stop)
}
