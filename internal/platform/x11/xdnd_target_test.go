//go:build linux

package x11

import (
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
	"time"
)

// fakeXdndConn stands in for the X11 connection on the XDND target side: it
// records the messages sent to the drag source and replays canned replies.
type fakeXdndConn struct {
	root       ResourceID
	translateX int16 // window-local position TranslateCoordinates reports
	translateY int16

	convertErr error
	events     []Event // returned by PollEventTimeout, then nil
	pollErr    error   // returned once events run out (nil: no event)
	propData   []byte
	propErr    error

	sent []sentClientMessage
}

type sentClientMessage struct {
	msgType Atom
	data    [5]uint32
}

func (f *fakeXdndConn) RootWindow() ResourceID { return f.root }

func (f *fakeXdndConn) TranslateCoordinates(_, _ ResourceID, _, _ int16) (ResourceID, int16, int16, error) {
	return 0, f.translateX, f.translateY, nil
}

func (f *fakeXdndConn) SendClientMessageDirect(_, _ ResourceID, msgType Atom, d0, d1, d2, d3, d4 uint32) error {
	f.sent = append(f.sent, sentClientMessage{msgType, [5]uint32{d0, d1, d2, d3, d4}})
	return nil
}

func (f *fakeXdndConn) Flush() error { return nil }

func (f *fakeXdndConn) ConvertSelection(_ ResourceID, _, _, _ Atom, _ Timestamp) error {
	return f.convertErr
}

func (f *fakeXdndConn) PollEventTimeout(time.Duration) (Event, error) {
	if len(f.events) > 0 {
		e := f.events[0]
		f.events = f.events[1:]
		return e, nil
	}
	if f.pollErr != nil {
		return nil, f.pollErr
	}
	time.Sleep(time.Millisecond)
	return nil, nil //nolint:nilnil // no event, as the real connection reports it
}

func (f *fakeXdndConn) GetProperty(ResourceID, Atom, Atom, uint32, uint32, bool) ([]byte, Atom, uint8, error) {
	return f.propData, 0, 8, f.propErr
}

// lastSent returns the last message of the given type sent to the source.
func (f *fakeXdndConn) lastSent(t *testing.T, msgType Atom) [5]uint32 {
	t.Helper()
	for i := len(f.sent) - 1; i >= 0; i-- {
		if f.sent[i].msgType == msgType {
			return f.sent[i].data
		}
	}
	t.Fatalf("no message of type %d was sent to the source", msgType)
	return [5]uint32{}
}

const (
	testXdndTarget = ResourceID(7)
	testXdndSource = ResourceID(0x500)
	testOtherMIME  = Atom(900)
)

func newXdndTestPlatform(f *fakeXdndConn) (*Platform, *x11Window) {
	w := &x11Window{window: testXdndTarget}
	p := &Platform{
		primary:      w,
		xdndTestConn: f,
		xdnd: &xdndAtoms{
			Aware: 100, Enter: 101, Leave: 102, Position: 103, Status: 104,
			Drop: 105, Finished: 106, Selection: 107, ActionCopy: 108,
			TypeList: 109, TextURIList: 110,
		},
	}
	return p, w
}

func xdndMessage(msgType Atom, data ...uint32) *ClientMessageEvent {
	e := &ClientMessageEvent{Format: 32, Window: testXdndTarget, Type: msgType}
	for i, d := range data {
		binary.LittleEndian.PutUint32(e.Data[i*4:], d)
	}
	return e
}

func (p *Platform) xdndEnter(mime Atom) PlatformEvent {
	return p.handleXdndClientMessage(p.primary, xdndMessage(p.xdnd.Enter, uint32(testXdndSource), 5<<24, uint32(mime)))
}

func (p *Platform) xdndPosition(rootX, rootY uint32) PlatformEvent {
	return p.handleXdndClientMessage(p.primary, xdndMessage(p.xdnd.Position, uint32(testXdndSource), 0, rootX<<16|rootY, 0, uint32(p.xdnd.ActionCopy)))
}

func (p *Platform) xdndDrop() PlatformEvent {
	return p.handleXdndClientMessage(p.primary, xdndMessage(p.xdnd.Drop, uint32(testXdndSource), 0, 0))
}

func (p *Platform) xdndLeave() PlatformEvent {
	return p.handleXdndClientMessage(p.primary, xdndMessage(p.xdnd.Leave, uint32(testXdndSource)))
}

// TestXdndDragWithoutURIListIsInvisible: a drag that offers no text/uri-list
// is refused to the source (XdndStatus and XdndFinished without the accept
// bit) and the App never sees it, so it is never left hanging in "entered".
func TestXdndDragWithoutURIListIsInvisible(t *testing.T) {
	f := &fakeXdndConn{translateX: 10, translateY: 20}
	p, w := newXdndTestPlatform(f)

	if got := p.xdndEnter(testOtherMIME); got.Type != EventTypeNone {
		t.Errorf("XdndEnter without text/uri-list reported %+v, want nothing", got)
	}
	if got := p.xdndPosition(110, 220); got.Type != EventTypeNone {
		t.Errorf("XdndPosition without text/uri-list reported %+v, want nothing", got)
	}
	if status := f.lastSent(t, p.xdnd.Status); status[1]&1 != 0 || status[4] != 0 {
		t.Errorf("XdndStatus %v accepts a drag without text/uri-list", status)
	}
	if got := p.xdndDrop(); got.Type != EventTypeNone {
		t.Errorf("XdndDrop without text/uri-list reported %+v, want nothing", got)
	}
	if fin := f.lastSent(t, p.xdnd.Finished); fin[1]&1 != 0 {
		t.Errorf("XdndFinished %v accepts a drag without text/uri-list", fin)
	}
	if w.xdndState != (xdndState{}) {
		t.Errorf("drag state after the refused drop = %+v, want reset", w.xdndState)
	}

	// The same drag leaving instead of dropping is just as invisible.
	p.xdndEnter(testOtherMIME)
	p.xdndPosition(110, 220)
	if got := p.xdndLeave(); got.Type != EventTypeNone {
		t.Errorf("XdndLeave of an unseen drag reported %+v, want nothing", got)
	}
}

// TestXdndDropThatDeliversNothingLeaves: every way a drop can fail to hand
// over paths ends the drag the App saw with a leave, tells the source the
// drop was refused, and resets the drag for the next one.
func TestXdndDropThatDeliversNothingLeaves(t *testing.T) {
	saved := xdndSelectionTimeout
	xdndSelectionTimeout = 20 * time.Millisecond
	t.Cleanup(func() { xdndSelectionTimeout = saved })

	notify := func(property Atom) []Event {
		return []Event{&SelectionNotifyEvent{Requestor: testXdndTarget, Selection: 107, Property: property}}
	}
	cases := []struct {
		name string
		conn fakeXdndConn
	}{
		{"ConvertSelection fails", fakeXdndConn{convertErr: errors.New("broken pipe")}},
		{"SelectionNotify never comes", fakeXdndConn{}},
		{"connection fails while waiting", fakeXdndConn{pollErr: ErrConnectionClosed}},
		{"source refuses the conversion", fakeXdndConn{events: notify(AtomNone)}},
		{"GetProperty fails", fakeXdndConn{events: notify(107), propErr: errors.New("bad reply")}},
		{"uri-list has no files", fakeXdndConn{events: notify(107), propData: []byte("http://example.com/\r\n")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := tc.conn
			p, w := newXdndTestPlatform(&f)
			p.xdndEnter(p.xdnd.TextURIList)
			p.xdndPosition(110, 220)

			if got := p.xdndDrop(); got.Type != EventTypeDragLeave {
				t.Errorf("the failed drop reported %+v, want a drag leave", got)
			}
			if fin := f.lastSent(t, p.xdnd.Finished); fin[0] != uint32(testXdndTarget) || fin[1]&1 != 0 {
				t.Errorf("XdndFinished %v, want our window and the drop refused", fin)
			}
			if w.xdndState != (xdndState{}) {
				t.Errorf("drag state after the failed drop = %+v, want reset", w.xdndState)
			}
		})
	}
}

// TestXdndDropDeliversPaths: the drop that works reports its paths and
// tells the source it was accepted.
func TestXdndDropDeliversPaths(t *testing.T) {
	f := &fakeXdndConn{
		events:   []Event{&SelectionNotifyEvent{Requestor: testXdndTarget, Selection: 107, Property: 107}},
		propData: []byte("file:///home/user/a.txt\r\nfile:///home/user/b%20c.png\r\n"),
	}
	p, w := newXdndTestPlatform(f)
	p.xdndEnter(p.xdnd.TextURIList)
	p.xdndPosition(110, 220)

	got := p.xdndDrop()
	if got.Type != EventTypeDragDrop {
		t.Fatalf("the drop reported %+v, want a drag drop", got)
	}
	if want := []string{"/home/user/a.txt", "/home/user/b c.png"}; !reflect.DeepEqual(got.DragPaths, want) {
		t.Errorf("paths = %q, want %q", got.DragPaths, want)
	}
	if fin := f.lastSent(t, p.xdnd.Finished); fin[1]&1 == 0 || fin[2] != uint32(p.xdnd.ActionCopy) {
		t.Errorf("XdndFinished %v, want the drop accepted as a copy", fin)
	}
	if w.xdndState != (xdndState{}) {
		t.Errorf("drag state after the drop = %+v, want reset", w.xdndState)
	}
}

// TestXdndEnterReportsTheFirstPosition: XdndEnter carries no position, so
// the App sees the drag enter with the first XdndPosition, at that position,
// and later positions as moves. A previous drag's position never leaks into
// the next drag's enter.
func TestXdndEnterReportsTheFirstPosition(t *testing.T) {
	f := &fakeXdndConn{}
	p, _ := newXdndTestPlatform(f)

	for drag, pos := range [][2]int16{{30, 40}, {300, 400}} {
		if got := p.xdndEnter(p.xdnd.TextURIList); got.Type != EventTypeNone {
			t.Errorf("drag %d: XdndEnter reported %+v before any position", drag, got)
		}
		f.translateX, f.translateY = pos[0], pos[1]
		want := PlatformEvent{Type: EventTypeDragEnter, DragX: float64(pos[0]), DragY: float64(pos[1])}
		if got := p.xdndPosition(1000, 1000); !reflect.DeepEqual(got, want) {
			t.Errorf("drag %d: first XdndPosition reported %+v, want %+v", drag, got, want)
		}
		f.translateX, f.translateY = pos[0]+5, pos[1]+6
		want = PlatformEvent{Type: EventTypeDragMove, DragX: float64(pos[0] + 5), DragY: float64(pos[1] + 6)}
		if got := p.xdndPosition(1005, 1006); !reflect.DeepEqual(got, want) {
			t.Errorf("drag %d: second XdndPosition reported %+v, want %+v", drag, got, want)
		}
		if got := p.xdndLeave(); got.Type != EventTypeDragLeave {
			t.Errorf("drag %d: XdndLeave reported %+v, want a drag leave", drag, got)
		}
	}

	// A drag that leaves before any position was never shown to the App.
	p.xdndEnter(p.xdnd.TextURIList)
	if got := p.xdndLeave(); got.Type != EventTypeNone {
		t.Errorf("XdndLeave before any position reported %+v, want nothing", got)
	}
}

// TestXdndPositionIsLogical: drag positions are in logical DIP, like
// pointer events, not the physical pixels X11 reports.
func TestXdndPositionIsLogical(t *testing.T) {
	f := &fakeXdndConn{
		translateX: 200, translateY: 100,
		events:   []Event{&SelectionNotifyEvent{Requestor: testXdndTarget, Selection: 107, Property: 107}},
		propData: []byte("file:///a\r\n"),
	}
	p, _ := newXdndTestPlatform(f)
	p.scaleFactor = 2

	p.xdndEnter(p.xdnd.TextURIList)
	if got := p.xdndPosition(0, 0); got.Type != EventTypeDragEnter || got.DragX != 100 || got.DragY != 50 {
		t.Errorf("enter = %+v, want a drag enter at (100, 50)", got)
	}
	f.translateX, f.translateY = 300, 150
	if got := p.xdndPosition(0, 0); got.Type != EventTypeDragMove || got.DragX != 150 || got.DragY != 75 {
		t.Errorf("move = %+v, want a drag move at (150, 75)", got)
	}
	if got := p.xdndDrop(); got.Type != EventTypeDragDrop || got.DragX != 150 || got.DragY != 75 {
		t.Errorf("drop = %+v, want a drag drop at (150, 75)", got)
	}
}
