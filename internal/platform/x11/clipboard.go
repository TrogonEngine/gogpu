//go:build linux

package x11

import (
	"encoding/binary"
	"fmt"
	"time"
)

// ClipboardWrite stores text in the system clipboard by taking ownership
// of the CLIPBOARD and PRIMARY selections via the ICCCM protocol.
// Other applications receive the text when they request the selection.
func (p *Platform) ClipboardWrite(text string) error {
	if p.conn == nil || p.primary == nil {
		return fmt.Errorf("x11: clipboard write before init")
	}

	window := p.primary.window
	// ICCCM 2.1: ownership is taken with a real timestamp, so a stale
	// SelectionClear from an earlier ownership can be told apart.
	now := Timestamp(p.lastEventTime.Load())

	p.clipboardMu.Lock()
	p.clipboardText = text
	p.ownsClipboard = true
	p.clipboardOwnTime = now
	p.clipboardMu.Unlock()

	// Take ownership of CLIPBOARD selection
	if err := p.conn.SetSelectionOwner(p.atoms.Clipboard, window, now); err != nil {
		return fmt.Errorf("x11: clipboard SetSelectionOwner: %w", err)
	}

	// Verify we got ownership
	owner, err := p.conn.GetSelectionOwner(p.atoms.Clipboard)
	if err != nil {
		return fmt.Errorf("x11: clipboard GetSelectionOwner: %w", err)
	}
	if owner != window {
		p.clipboardMu.Lock()
		p.ownsClipboard = false
		p.clipboardMu.Unlock()
		return fmt.Errorf("x11: failed to acquire CLIPBOARD ownership")
	}

	// Also take PRIMARY for middle-click paste (best effort)
	_ = p.conn.SetSelectionOwner(AtomPrimary, window, now)

	if err := p.conn.Flush(); err != nil {
		return fmt.Errorf("x11: clipboard flush: %w", err)
	}

	return nil
}

// ClipboardRead reads text from the system clipboard. If we own the clipboard,
// returns our stored text immediately. Otherwise, requests conversion from the
// current owner via the ICCCM selection protocol with a 1-second timeout.
func (p *Platform) ClipboardRead() (string, error) {
	if p.conn == nil || p.primary == nil {
		return "", fmt.Errorf("x11: clipboard read before init")
	}

	// Fast path: if we own the clipboard, return our stored text directly.
	// This avoids a round-trip and potential deadlock (requesting from ourselves).
	p.clipboardMu.Lock()
	if p.ownsClipboard {
		text := p.clipboardText
		p.clipboardMu.Unlock()
		return text, nil
	}
	p.clipboardReady = false
	p.clipboardMu.Unlock()

	window := p.primary.window

	// Request the CLIPBOARD owner to convert the selection to UTF8_STRING.
	// The owner will place the data in our GOGPU_SELECTION property and
	// send us a SelectionNotify event.
	if err := p.conn.ConvertSelection(
		window,
		p.atoms.Clipboard,
		p.atoms.UTF8String,
		p.atoms.GogpuSelection,
		Timestamp(p.lastEventTime.Load()),
	); err != nil {
		return "", fmt.Errorf("x11: clipboard ConvertSelection: %w", err)
	}

	if err := p.conn.Flush(); err != nil {
		return "", fmt.Errorf("x11: clipboard flush: %w", err)
	}

	// Pump events until we get SelectionNotify or timeout (1 second).
	// SDL3 uses the same 1-second timeout with event pumping.
	deadline := time.Now().Add(time.Second)
	for {
		p.clipboardMu.Lock()
		ready := p.clipboardReady
		p.clipboardMu.Unlock()
		if ready {
			break
		}
		if time.Now().After(deadline) {
			return "", fmt.Errorf("x11: clipboard read timeout (no SelectionNotify within 1s)")
		}

		// Poll with a short timeout to avoid busy-waiting
		event, err := p.conn.PollEventTimeout(50 * time.Millisecond)
		if err != nil {
			return "", fmt.Errorf("x11: clipboard poll error: %w", err)
		}
		if event == nil {
			continue
		}

		// Check if this is our SelectionNotify
		if notify, ok := event.(*SelectionNotifyEvent); ok {
			if notify.Selection == p.atoms.Clipboard && notify.Requestor == window {
				p.clipboardMu.Lock()
				p.clipboardReady = true
				p.clipboardMu.Unlock()

				// Property is AtomNone if conversion was refused
				if notify.Property == AtomNone {
					return "", nil
				}
				break
			}
		}

		// Process other events normally — queue them for PollEvents to deliver.
		if pe := p.handleEvent(event); pe.Type != EventTypeNone {
			p.primary.queueEvent(pe)
		}
	}

	data, err := p.readSelectionProperty(window)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// selectionChunkTimeout bounds the wait for each chunk of an INCR transfer.
var selectionChunkTimeout = time.Second

// readSelectionProperty reads and deletes the converted selection from our
// property: the whole value however long, and INCR transfers (ICCCM 2.7.2),
// which owners use for large data.
func (p *Platform) readSelectionProperty(window ResourceID) ([]byte, error) {
	data, typ, err := p.readWholeProperty(window, p.atoms.GogpuSelection)
	if err != nil {
		return nil, fmt.Errorf("x11: clipboard GetProperty: %w", err)
	}
	if typ != p.atoms.Incr || p.atoms.Incr == AtomNone {
		return data, nil
	}

	// Deleting the INCR property (done by the read) starts the transfer: the
	// owner writes each chunk to the property and waits for us to delete it,
	// and a zero-length chunk ends it.
	var out []byte
	for {
		if err := p.waitPropertyNewValue(window, p.atoms.GogpuSelection); err != nil {
			return nil, err
		}
		chunk, _, err := p.readWholeProperty(window, p.atoms.GogpuSelection)
		if err != nil {
			return nil, fmt.Errorf("x11: clipboard INCR chunk: %w", err)
		}
		if len(chunk) == 0 {
			return out, nil
		}
		out = append(out, chunk...)
	}
}

// readWholeProperty reads a property of any type in full and deletes it.
func (p *Platform) readWholeProperty(window ResourceID, property Atom) ([]byte, Atom, error) {
	const longsPerRead = 1 << 16 // 256 KiB per reply
	var out []byte
	var offset uint32
	for {
		// The server deletes the property only once nothing is left after
		// the part read, so asking for deletion on every read is safe.
		data, typ, _, after, err := p.conn.getProperty(window, property, AtomNone /* AnyPropertyType */, offset, longsPerRead, true)
		if err != nil {
			return nil, AtomNone, err
		}
		out = append(out, data...)
		if after == 0 || len(data) == 0 {
			return out, typ, nil
		}
		offset += uint32(len(data) / 4)
	}
}

// waitPropertyNewValue pumps events until property gets a new value on
// window, queueing the unrelated events it reads for PollEvents.
func (p *Platform) waitPropertyNewValue(window ResourceID, property Atom) error {
	deadline := time.Now().Add(selectionChunkTimeout)
	for time.Now().Before(deadline) {
		event, err := p.conn.PollEventTimeout(50 * time.Millisecond)
		if err != nil {
			return fmt.Errorf("x11: clipboard poll error: %w", err)
		}
		if event == nil {
			continue
		}
		if e, ok := event.(*PropertyNotifyEvent); ok && e.Window == window && e.Atom == property {
			if e.State == propertyNewValue {
				return nil
			}
			continue
		}
		p.queueUnrelatedEvent(event)
	}
	return fmt.Errorf("x11: clipboard INCR transfer timed out")
}

// handleSelectionClear is called when another application takes ownership
// of a selection we owned. Clears our ownership flag.
func (p *Platform) handleSelectionClear(e *SelectionClearEvent) {
	if e.Selection == p.atoms.Clipboard {
		p.clipboardMu.Lock()
		// A clear older than our ownership is for an earlier one.
		if e.Time == 0 || p.clipboardOwnTime == 0 || e.Time >= p.clipboardOwnTime {
			p.ownsClipboard = false
		}
		p.clipboardMu.Unlock()
	}
}

// handleSelectionRequest is called when another application requests our
// clipboard content. We respond by writing the data to the requestor's
// property and sending a SelectionNotify event.
func (p *Platform) handleSelectionRequest(e *SelectionRequestEvent) {
	// Determine the property to write to (use target as fallback if None)
	property := e.Property
	if property == AtomNone {
		property = e.Target
	}

	p.clipboardMu.Lock()
	text := p.clipboardText
	owns := p.ownsClipboard
	ownTime := p.clipboardOwnTime
	p.clipboardMu.Unlock()

	responded := false
	if owns {
		if e.Target == p.atoms.Multiple && p.atoms.Multiple != AtomNone {
			// MULTIPLE needs a property naming the target/property pairs.
			responded = e.Property != AtomNone && p.convertMultiple(e.Requestor, e.Property, text, ownTime)
		} else {
			responded = p.convertSelectionTarget(e.Requestor, e.Target, property, text, ownTime)
		}
	}

	// Send SelectionNotify to the requestor
	p.sendSelectionNotify(e, property, responded)
}

// selectionTargets lists the targets the clipboard is served as.
func (p *Platform) selectionTargets() []Atom {
	targets := []Atom{p.atoms.Targets, p.atoms.Timestamp, p.atoms.Multiple,
		p.atoms.UTF8String, p.atoms.TextPlainUTF8, p.atoms.Text, AtomString}
	out := targets[:0]
	for _, t := range targets {
		if t != AtomNone {
			out = append(out, t)
		}
	}
	return out
}

// convertSelectionTarget writes text converted to target into property on
// requestor, and reports whether target is one it serves.
func (p *Platform) convertSelectionTarget(requestor ResourceID, target, property Atom, text string, ownTime Timestamp) bool {
	var (
		typ    Atom
		format uint8 = 8
		data   []byte
	)
	switch {
	case target == AtomNone:
		return false
	case target == p.atoms.Targets:
		typ, format = AtomAtom, 32
		for _, t := range p.selectionTargets() {
			data = binary.LittleEndian.AppendUint32(data, uint32(t))
		}
	case target == p.atoms.Timestamp:
		typ, format = AtomInteger, 32
		data = binary.LittleEndian.AppendUint32(nil, uint32(ownTime))
	case target == p.atoms.UTF8String, target == p.atoms.TextPlainUTF8:
		typ, data = target, []byte(text)
	case target == p.atoms.Text:
		// TEXT lets the owner pick the encoding (ICCCM 2.7.1).
		typ, data = p.atoms.UTF8String, []byte(text)
	case target == AtomString:
		typ, data = AtomString, latin1(text)
	default:
		return false
	}
	return p.conn.ChangeProperty(requestor, property, typ, format, PropModeReplace, data) == nil
}

// convertMultiple serves a MULTIPLE request: property on requestor holds
// (target, property) atom pairs; each pair is converted, and the property
// atom of a pair that cannot be is replaced by None (ICCCM 2.6.2).
func (p *Platform) convertMultiple(requestor ResourceID, property Atom, text string, ownTime Timestamp) bool {
	pairs, _, _, err := p.conn.GetProperty(requestor, property, AtomNone, 0, 1<<16, false)
	if err != nil || len(pairs)%8 != 0 {
		return false
	}
	for i := 0; i+8 <= len(pairs); i += 8 {
		target := Atom(binary.LittleEndian.Uint32(pairs[i:]))
		prop := Atom(binary.LittleEndian.Uint32(pairs[i+4:]))
		if target == p.atoms.Multiple || !p.convertSelectionTarget(requestor, target, prop, text, ownTime) {
			binary.LittleEndian.PutUint32(pairs[i+4:], uint32(AtomNone))
		}
	}
	return p.conn.ChangeProperty(requestor, property, p.atoms.AtomPair, 32, PropModeReplace, pairs) == nil
}

// latin1 encodes text as ISO 8859-1, the encoding of the STRING type;
// characters outside it become '?'.
func latin1(text string) []byte {
	out := make([]byte, 0, len(text))
	for _, r := range text {
		if r > 0xFF {
			r = '?'
		}
		out = append(out, byte(r))
	}
	return out
}

// sendSelectionNotify sends a SelectionNotify event back to the requestor.
// If success is false, the property field is set to None (conversion refused).
func (p *Platform) sendSelectionNotify(req *SelectionRequestEvent, property Atom, success bool) {
	notifyProperty := property
	if !success {
		notifyProperty = AtomNone
	}

	// Build the 32-byte SelectionNotify event:
	// [1:type=31][1:unused][2:seq=0][4:time][4:requestor][4:selection][4:target][4:property][8:unused]
	eventData := make([]byte, 32)
	eventData[0] = EventSelectionNotify // type 31
	eventData[1] = 0                    // unused
	// seq (2 bytes) = 0
	putUint32LE(eventData[4:8], uint32(req.Time))
	putUint32LE(eventData[8:12], uint32(req.Requestor))
	putUint32LE(eventData[12:16], uint32(req.Selection))
	putUint32LE(eventData[16:20], uint32(req.Target))
	putUint32LE(eventData[20:24], uint32(notifyProperty))
	// remaining 8 bytes are zero (unused)

	// Send to the requestor (no propagation, no event mask filtering)
	_ = p.conn.SendEvent(req.Requestor, false, 0, eventData)
	_ = p.conn.Flush()
}

// putUint32LE writes a uint32 in little-endian to a byte slice.
func putUint32LE(b []byte, v uint32) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}
