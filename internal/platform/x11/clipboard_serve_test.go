//go:build linux

package x11

import (
	"encoding/binary"
	"testing"
)

// changeProperties returns the ChangeProperty requests in data as
// (property, type, format, value).
type changedProperty struct {
	property, typ Atom
	format        uint8
	value         []byte
}

func changeProperties(data []byte) []changedProperty {
	var out []changedProperty
	for len(data) >= 4 {
		n := int(binary.LittleEndian.Uint16(data[2:4])) * 4
		if data[0] == OpcodeChangeProperty {
			req := data[:n]
			format := req[16]
			count := binary.LittleEndian.Uint32(req[20:24])
			size := int(count) * int(format) / 8
			out = append(out, changedProperty{
				property: Atom(binary.LittleEndian.Uint32(req[8:12])),
				typ:      Atom(binary.LittleEndian.Uint32(req[12:16])),
				format:   format,
				value:    req[24 : 24+size],
			})
		}
		data = data[n:]
	}
	return out
}

func newClipboardPlatform() (*Platform, *wireRecorder) {
	p, rec := newRecordedPlatform()
	p.atoms = &StandardAtoms{
		Clipboard: 300, Targets: 301, UTF8String: 302, Timestamp: 303, Multiple: 304,
		Text: 305, Incr: 306, AtomPair: 307, TextPlainUTF8: 308, GogpuSelection: 309,
	}
	p.clipboardText = "héllo €"
	p.ownsClipboard = true
	p.clipboardOwnTime = 4242
	return p, rec
}

func TestSelectionServesICCCMTargets(t *testing.T) {
	p, rec := newClipboardPlatform()
	for _, tc := range []struct {
		target, wantType Atom
		format           uint8
		want             string
	}{
		{p.atoms.UTF8String, p.atoms.UTF8String, 8, "héllo €"},
		{p.atoms.TextPlainUTF8, p.atoms.TextPlainUTF8, 8, "héllo €"},
		{p.atoms.Text, p.atoms.UTF8String, 8, "héllo €"},
		{AtomString, AtomString, 8, "h\xe9llo ?"},
		{p.atoms.Timestamp, AtomInteger, 32, "\x92\x10\x00\x00"},
	} {
		_ = rec.take()
		if !p.convertSelectionTarget(0x500, tc.target, 900, p.clipboardText, p.clipboardOwnTime) {
			t.Fatalf("target %d refused", tc.target)
		}
		props := changeProperties(rec.take())
		if len(props) != 1 || props[0].typ != tc.wantType || props[0].format != tc.format || string(props[0].value) != tc.want {
			t.Errorf("target %d: wrote %+v, want type %d %q", tc.target, props, tc.wantType, tc.want)
		}
	}

	_ = rec.take()
	p.convertSelectionTarget(0x500, p.atoms.Targets, 900, "", 0)
	props := changeProperties(rec.take())
	var got []Atom
	for i := 0; i+4 <= len(props[0].value); i += 4 {
		got = append(got, Atom(binary.LittleEndian.Uint32(props[0].value[i:])))
	}
	want := map[Atom]bool{p.atoms.Targets: true, p.atoms.Timestamp: true, p.atoms.Multiple: true,
		p.atoms.UTF8String: true, p.atoms.TextPlainUTF8: true, p.atoms.Text: true, AtomString: true}
	if len(got) != len(want) {
		t.Fatalf("TARGETS = %v", got)
	}
	for _, a := range got {
		if !want[a] {
			t.Errorf("unexpected target %d", a)
		}
	}

	if p.convertSelectionTarget(0x500, 999, 900, "x", 0) {
		t.Error("an unknown target was accepted")
	}
}

// A SelectionClear older than our ownership is for an earlier one.
func TestStaleSelectionClearKeepsOwnership(t *testing.T) {
	p, _ := newClipboardPlatform()
	p.handleSelectionClear(&SelectionClearEvent{Selection: p.atoms.Clipboard, Time: 4000})
	if !p.ownsClipboard {
		t.Fatal("stale SelectionClear dropped ownership")
	}
	p.handleSelectionClear(&SelectionClearEvent{Selection: p.atoms.Clipboard, Time: 5000})
	if p.ownsClipboard {
		t.Fatal("SelectionClear after our ownership kept it")
	}
}

func TestNoteEventTimeTracksInput(t *testing.T) {
	p, _ := newClipboardPlatform()
	p.noteEventTime(&KeyPressEvent{KeyEvent{Time: 777}})
	p.noteEventTime(&ConfigureNotifyEvent{})
	if got := p.lastEventTime.Load(); got != 777 {
		t.Fatalf("lastEventTime = %d, want 777", got)
	}
}
