//go:build linux

// XDND (X Drag-and-Drop) Protocol v5 implementation.
//
// Implements the target (drop receiver) side of XDND for file drag-and-drop.
// Reference: https://freedesktop.org/wiki/Specifications/XDND/
//
// Protocol flow (target perspective):
//  1. Source sends XdndEnter → we store source window and supported MIME types
//  2. Source sends XdndPosition → we reply with XdndStatus (accept/reject);
//     the first one queues EventTypeDragEnter, later ones EventTypeDragMove
//  3. Source sends XdndDrop → we request data via ConvertSelection
//  4. We receive SelectionNotify → parse file:// URIs → queue EventTypeDragDrop
//  5. We send XdndFinished to source
//
// Or: Source sends XdndLeave → we queue EventTypeDragLeave
package x11

import (
	"encoding/binary"
	"net/url"
	"strings"
	"time"
)

// XDND atom name constants.
const (
	AtomNameXdndAware      = "XdndAware"
	AtomNameXdndEnter      = "XdndEnter"
	AtomNameXdndLeave      = "XdndLeave"
	AtomNameXdndPosition   = "XdndPosition"
	AtomNameXdndStatus     = "XdndStatus"
	AtomNameXdndDrop       = "XdndDrop"
	AtomNameXdndFinished   = "XdndFinished"
	AtomNameXdndSelection  = "XdndSelection"
	AtomNameXdndActionCopy = "XdndActionCopy"
	AtomNameXdndTypeList   = "XdndTypeList"
	AtomNameTextURIList    = "text/uri-list"
)

// xdndAtoms holds interned XDND atoms.
type xdndAtoms struct {
	Aware       Atom
	Enter       Atom
	Leave       Atom
	Position    Atom
	Status      Atom
	Drop        Atom
	Finished    Atom
	Selection   Atom
	ActionCopy  Atom
	TypeList    Atom
	TextURIList Atom
}

// xdndConn is the part of the X11 connection the XDND target uses. It is
// *Connection in production; tests substitute a fake.
type xdndConn interface {
	RootWindow() ResourceID
	TranslateCoordinates(src, dst ResourceID, srcX, srcY int16) (ResourceID, int16, int16, error)
	SendClientMessageDirect(window, target ResourceID, msgType Atom, data0, data1, data2, data3, data4 uint32) error
	Flush() error
	ConvertSelection(requestor ResourceID, selection, target, property Atom, timestamp Timestamp) error
	PollEventTimeout(timeout time.Duration) (Event, error)
	GetProperty(window ResourceID, property, reqType Atom, longOffset, longLength uint32, deleteAfter bool) ([]byte, Atom, uint8, error)
}

// xdndIO returns the connection the XDND target talks to.
func (p *Platform) xdndIO() xdndConn {
	if p.xdndTestConn != nil {
		return p.xdndTestConn
	}
	return p.conn
}

// xdndState tracks per-window XDND drag session state.
type xdndState struct {
	sourceWindow ResourceID // source window that initiated the drag
	version      uint32     // XDND protocol version of source
	hasURIList   bool       // source supports text/uri-list
	lastX        float64    // last position (window-local, logical DIP)
	lastY        float64    // last position (window-local, logical DIP)
	dropPending  bool       // waiting for SelectionNotify after XdndDrop
	entered      bool       // the App was sent EventTypeDragEnter for this drag
}

// internXdndAtoms interns all XDND atoms.
func (p *Platform) internXdndAtoms() error {
	var err error
	a := &xdndAtoms{}

	a.Aware, err = p.conn.InternAtom(AtomNameXdndAware, false)
	if err != nil {
		return err
	}
	a.Enter, err = p.conn.InternAtom(AtomNameXdndEnter, false)
	if err != nil {
		return err
	}
	a.Leave, err = p.conn.InternAtom(AtomNameXdndLeave, false)
	if err != nil {
		return err
	}
	a.Position, err = p.conn.InternAtom(AtomNameXdndPosition, false)
	if err != nil {
		return err
	}
	a.Status, err = p.conn.InternAtom(AtomNameXdndStatus, false)
	if err != nil {
		return err
	}
	a.Drop, err = p.conn.InternAtom(AtomNameXdndDrop, false)
	if err != nil {
		return err
	}
	a.Finished, err = p.conn.InternAtom(AtomNameXdndFinished, false)
	if err != nil {
		return err
	}
	a.Selection, err = p.conn.InternAtom(AtomNameXdndSelection, false)
	if err != nil {
		return err
	}
	a.ActionCopy, err = p.conn.InternAtom(AtomNameXdndActionCopy, false)
	if err != nil {
		return err
	}
	a.TypeList, err = p.conn.InternAtom(AtomNameXdndTypeList, false)
	if err != nil {
		return err
	}
	a.TextURIList, err = p.conn.InternAtom(AtomNameTextURIList, false)
	if err != nil {
		return err
	}

	p.xdnd = a
	return nil
}

// setXdndAware sets the XdndAware property on a window to advertise XDND v5
// support. Must be called after window creation.
func (p *Platform) setXdndAware(window ResourceID) error {
	if p.xdnd == nil {
		return nil
	}
	// XdndAware property: single ATOM value with version number (5).
	version := make([]byte, 4)
	binary.LittleEndian.PutUint32(version, 5)
	return p.conn.ChangeProperty(
		window,
		p.xdnd.Aware,
		AtomAtom, // type = ATOM (version is stored as XA_ATOM format)
		32,       // format: 32-bit
		PropModeReplace,
		version,
	)
}

// handleXdndClientMessage handles XDND-related ClientMessage events.
// Returns a PlatformEvent if the message generated a user-visible event,
// or a zero-value PlatformEvent if handled internally.
func (p *Platform) handleXdndClientMessage(w *x11Window, e *ClientMessageEvent) PlatformEvent {
	if p.xdnd == nil {
		return PlatformEvent{Type: EventTypeNone}
	}

	data := e.Data32()

	switch e.Type {
	case p.xdnd.Enter:
		return p.handleXdndEnter(w, data)

	case p.xdnd.Position:
		return p.handleXdndPosition(w, data)

	case p.xdnd.Drop:
		return p.handleXdndDrop(w, data)

	case p.xdnd.Leave:
		return p.handleXdndLeave(w)
	}

	return PlatformEvent{Type: EventTypeNone}
}

// handleXdndEnter processes the XdndEnter message.
// data[0] = source window, data[1] = version (bits 24-31) | more-types flag (bit 0),
// data[2-4] = first 3 MIME type atoms (or 0 if more-types flag is set).
func (p *Platform) handleXdndEnter(w *x11Window, data [5]uint32) PlatformEvent {
	// A new drag: nothing of a previous one carries over.
	w.xdndState = xdndState{
		sourceWindow: ResourceID(data[0]),
		version:      (data[1] >> 24) & 0xFF,
	}

	moreTypes := (data[1] & 1) != 0

	if moreTypes {
		// Source supports more than 3 types — read XdndTypeList property.
		w.xdndState.hasURIList = p.checkXdndTypeList(w.xdndState.sourceWindow)
	} else {
		// Check inline type atoms (data[2], data[3], data[4]).
		for i := 2; i <= 4; i++ {
			if Atom(data[i]) == p.xdnd.TextURIList {
				w.xdndState.hasURIList = true
				break
			}
		}
	}

	// XdndEnter carries no position: the App sees the drag enter with the
	// first XdndPosition.
	return PlatformEvent{Type: EventTypeNone}
}

// handleXdndPosition processes the XdndPosition message and sends XdndStatus reply.
// data[0] = source window, data[2] = position (x<<16 | y),
// data[3] = timestamp, data[4] = action atom.
func (p *Platform) handleXdndPosition(w *x11Window, data [5]uint32) PlatformEvent {
	x, y := p.xdndWindowPosition(w, data[2])
	w.xdndState.lastX = x
	w.xdndState.lastY = y

	// Send XdndStatus: accept if we support the type, reject otherwise.
	accept := w.xdndState.hasURIList
	p.sendXdndStatus(w, accept)
	if !accept {
		// Nothing we can take: the App does not see this drag at all.
		return PlatformEvent{Type: EventTypeNone}
	}

	if !w.xdndState.entered {
		w.xdndState.entered = true
		return PlatformEvent{
			Type:  EventTypeDragEnter,
			DragX: x,
			DragY: y,
		}
	}
	return PlatformEvent{
		Type:  EventTypeDragMove,
		DragX: x,
		DragY: y,
	}
}

// xdndWindowPosition converts an XdndPosition's packed root position
// (x<<16 | y, physical pixels) to window-local logical DIP, the units of
// pointer events.
func (p *Platform) xdndWindowPosition(w *x11Window, packed uint32) (float64, float64) {
	rootX, rootY := int16(packed>>16), int16(packed&0xFFFF)
	x, y := float64(rootX), float64(rootY)

	// Convert root coordinates to window-local using TranslateCoordinates.
	// GetGeometry returns parent-relative coords which are wrong for reparented
	// windows (all WM-managed). Qt6 uses xcb_translate_coordinates (qxcbdrag.cpp:282).
	if w.window != 0 {
		_, dstX, dstY, err := p.xdndIO().TranslateCoordinates(p.xdndIO().RootWindow(), w.window, rootX, rootY)
		if err == nil {
			x = float64(dstX)
			y = float64(dstY)
		}
	}
	return p.physicalToLogical(x, y)
}

// handleXdndDrop processes the XdndDrop message.
// Requests the selection data via ConvertSelection.
// data[0] = source window, data[2] = timestamp.
func (p *Platform) handleXdndDrop(w *x11Window, data [5]uint32) PlatformEvent {
	if !w.xdndState.hasURIList {
		// The App never saw this drag, so there is nothing to end for it.
		p.sendXdndFinished(w, false)
		w.xdndState = xdndState{}
		return PlatformEvent{Type: EventTypeNone}
	}

	w.xdndState.dropPending = true

	// Request the drag data via the selection mechanism.
	timestamp := Timestamp(data[2])
	if err := p.xdndIO().ConvertSelection(
		w.window,
		p.xdnd.Selection,
		p.xdnd.TextURIList,
		p.xdnd.Selection, // use XdndSelection as property
		timestamp,
	); err != nil {
		logger().Warn("xdnd: ConvertSelection failed", "err", err)
		return p.endXdndWithoutDrop(w)
	}

	if err := p.xdndIO().Flush(); err != nil {
		logger().Warn("xdnd: flush after ConvertSelection failed", "err", err)
	}

	// The actual data arrives via SelectionNotify — we handle it there.
	// For now, pump events with a timeout to receive the SelectionNotify.
	return p.waitForXdndSelectionNotify(w)
}

// handleXdndLeave processes the XdndLeave message.
func (p *Platform) handleXdndLeave(w *x11Window) PlatformEvent {
	seen := w.xdndState.entered
	w.xdndState = xdndState{} // reset
	if !seen {
		return PlatformEvent{Type: EventTypeNone}
	}
	return PlatformEvent{Type: EventTypeDragLeave}
}

// endXdndWithoutDrop ends a drop that could not deliver any paths: it tells
// the source the drop was refused (XdndFinished, as the protocol requires),
// resets the drag, and reports a leave so the App sees the drag it entered end.
func (p *Platform) endXdndWithoutDrop(w *x11Window) PlatformEvent {
	p.sendXdndFinished(w, false)
	seen := w.xdndState.entered
	w.xdndState = xdndState{}
	if !seen {
		return PlatformEvent{Type: EventTypeNone}
	}
	return PlatformEvent{Type: EventTypeDragLeave}
}

// xdndSelectionTimeout bounds how long a drop waits for the source's data.
var xdndSelectionTimeout = 2 * time.Second

// waitForXdndSelectionNotify pumps events until SelectionNotify arrives for
// the XDND selection, or until a 2-second timeout. A timeout or a broken
// connection ends the drag with a leave. Late-arriving XdndPosition
// events are processed here — TCP batching can cause them to arrive after
// XdndDrop but before SelectionNotify, and discarding them leaves the drop
// position at 0,0 (#431, @unxed).
func (p *Platform) waitForXdndSelectionNotify(w *x11Window) PlatformEvent {
	deadline := time.Now().Add(xdndSelectionTimeout)
	for {
		if time.Now().After(deadline) {
			logger().Warn("xdnd: SelectionNotify timeout")
			return p.endXdndWithoutDrop(w)
		}

		event, err := p.xdndIO().PollEventTimeout(50 * time.Millisecond)
		if err != nil {
			// The connection is gone; PollEvents reports it next. The
			// XdndFinished below fails harmlessly, the drag still ends.
			logger().Warn("xdnd: connection error while waiting for SelectionNotify", "err", err)
			return p.endXdndWithoutDrop(w)
		}
		if event == nil {
			continue
		}

		switch e := event.(type) {
		case *SelectionNotifyEvent:
			if e.Selection == p.xdnd.Selection && e.Requestor == w.window {
				return p.processXdndSelectionNotify(w, e)
			}
			p.queueUnrelatedEvent(event)

		case *ClientMessageEvent:
			switch {
			case p.xdnd != nil && e.Type == p.xdnd.Position:
				// Update position only — do NOT send XdndStatus after drop
				// (spec does not allow target to answer positions post-drop).
				x, y := p.xdndWindowPosition(w, e.Data32()[2])
				w.xdndState.lastX = x
				w.xdndState.lastY = y
			case p.isXdndMessage(e):
				// Other XDND messages have no place mid-drop.
			default:
				p.queueUnrelatedEvent(event)
			}

		default:
			p.queueUnrelatedEvent(event)
		}
	}
}

// isXdndMessage reports whether e is one of the XDND protocol messages.
func (p *Platform) isXdndMessage(e *ClientMessageEvent) bool {
	if p.xdnd == nil {
		return false
	}
	switch e.Type {
	case p.xdnd.Enter, p.xdnd.Position, p.xdnd.Status, p.xdnd.Leave, p.xdnd.Drop, p.xdnd.Finished:
		return true
	}
	return false
}

// queueUnrelatedEvent handles an event read while waiting for a specific
// reply and queues what it produces, so keys, resizes and close requests
// that arrive meanwhile reach the application.
func (p *Platform) queueUnrelatedEvent(event Event) {
	if pe := p.handleEvent(event); pe.Type != EventTypeNone {
		p.primary.queueEvent(pe)
	}
}

// processXdndSelectionNotify reads the dropped file paths from the selection
// property, parses the text/uri-list, and returns the drop event. When there
// are no paths to deliver it ends the drag with a leave instead.
func (p *Platform) processXdndSelectionNotify(w *x11Window, notify *SelectionNotifyEvent) PlatformEvent {
	if notify.Property == AtomNone {
		return p.endXdndWithoutDrop(w)
	}

	// Read the property data (text/uri-list)
	data, _, _, err := p.xdndIO().GetProperty(
		w.window,
		notify.Property,
		Atom(0),  // any type
		0, 65536, // up to 256KB of path data
		true, // delete after read
	)
	if err != nil {
		logger().Warn("xdnd: GetProperty failed", "err", err)
		return p.endXdndWithoutDrop(w)
	}

	paths := parseURIList(string(data))
	if len(paths) == 0 {
		return p.endXdndWithoutDrop(w)
	}

	p.sendXdndFinished(w, true)
	x, y := w.xdndState.lastX, w.xdndState.lastY
	w.xdndState = xdndState{} // reset for next drag

	return PlatformEvent{
		Type:      EventTypeDragDrop,
		DragPaths: paths,
		DragX:     x,
		DragY:     y,
	}
}

// sendXdndStatus sends an XdndStatus reply to the source window.
// accept=true means we will accept the drop; accept=false rejects it.
func (p *Platform) sendXdndStatus(w *x11Window, accept bool) {
	var flags uint32
	if accept {
		flags = 1 // bit 0: accept drop
		// bit 1 (want position) = 0: no further XdndPosition for entire window
	}

	action := uint32(0)
	if accept {
		action = uint32(p.xdnd.ActionCopy)
	}

	if err := p.xdndIO().SendClientMessageDirect(
		w.xdndState.sourceWindow, // target for SendEvent
		w.xdndState.sourceWindow, // window field
		p.xdnd.Status,
		uint32(w.window), // data[0]: our window
		flags,            // data[1]: flags
		0,                // data[2]: x, y of skip rectangle (unused)
		0,                // data[3]: width, height of skip rectangle (unused)
		action,           // data[4]: accepted action
	); err != nil {
		logger().Warn("xdnd: SendClientMessage (Status) failed", "err", err)
	}
	if err := p.xdndIO().Flush(); err != nil {
		logger().Warn("xdnd: flush after Status failed", "err", err)
	}
}

// sendXdndFinished sends an XdndFinished message to the source window,
// signaling that the drop operation is complete.
func (p *Platform) sendXdndFinished(w *x11Window, accepted bool) {
	var flags uint32
	if accepted {
		flags = 1
	}
	action := uint32(0)
	if accepted {
		action = uint32(p.xdnd.ActionCopy)
	}

	if err := p.xdndIO().SendClientMessageDirect(
		w.xdndState.sourceWindow,
		w.xdndState.sourceWindow,
		p.xdnd.Finished,
		uint32(w.window), // data[0]: target window
		flags,            // data[1]: accepted flag
		action,           // data[2]: accepted action
		0, 0,
	); err != nil {
		logger().Warn("xdnd: SendClientMessage (Finished) failed", "err", err)
	}
	if err := p.xdndIO().Flush(); err != nil {
		logger().Warn("xdnd: flush after Finished failed", "err", err)
	}
}

// checkXdndTypeList reads the XdndTypeList property from the source window
// to check if text/uri-list is among the supported types.
func (p *Platform) checkXdndTypeList(source ResourceID) bool {
	data, _, _, err := p.xdndIO().GetProperty(
		source,
		p.xdnd.TypeList,
		AtomAtom, // type = ATOM
		0, 256,   // up to 256 atoms
		false, // don't delete
	)
	if err != nil || len(data) == 0 {
		return false
	}

	// data contains 32-bit atom values
	for i := 0; i+3 < len(data); i += 4 {
		atom := Atom(binary.LittleEndian.Uint32(data[i : i+4]))
		if atom == p.xdnd.TextURIList {
			return true
		}
	}
	return false
}

// getGeometry is a simple wrapper to query window geometry (position + size).
func (c *Connection) getGeometry(window ResourceID) (struct{ x, y int16 }, error) {
	e := NewEncoder(c.byteOrder)
	e.PutUint8(OpcodeGetGeometry)
	e.PutUint8(0)  // unused
	e.PutUint16(2) // length = 2 4-byte units
	e.PutUint32(uint32(window))

	reply, err := c.sendRequestWithReply(e.Bytes())
	if err != nil {
		return struct{ x, y int16 }{}, err
	}

	if len(reply) < 24 {
		return struct{ x, y int16 }{}, nil
	}

	// Reply: [1:depth][1:unused][2:seq][4:len][4:root][2:x][2:y][2:w][2:h]...
	x := int16(binary.LittleEndian.Uint16(reply[12:14]))
	y := int16(binary.LittleEndian.Uint16(reply[14:16]))
	return struct{ x, y int16 }{x, y}, nil
}

// parseURIList parses a text/uri-list string (RFC 2483) into file paths.
// Each line is a URI; lines starting with # are comments.
// Only file:// URIs are converted to local paths; others are skipped.
// Percent-encoded characters (%XX) are decoded.
func parseURIList(data string) []string {
	var paths []string
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimRight(line, "\r")
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Parse as URL to handle percent-encoding.
		u, err := url.Parse(line)
		if err != nil {
			continue
		}

		if u.Scheme != "file" {
			continue
		}

		// url.Parse handles percent-decoding in Path.
		path := u.Path
		if path == "" {
			continue
		}

		paths = append(paths, path)
	}
	return paths
}
