//go:build linux

package x11

import (
	"encoding/binary"
	"io"
	"testing"
)

// Detectable auto-repeat is a per-client XKB flag, so it is requested on the
// connection that receives key events, with XkbPerClientFlags.
func TestXkbSetDetectableAutoRepeatRequest(t *testing.T) {
	c, server := newPipeConnection(t)
	got := make(chan []byte, 1)
	go func() {
		req := make([]byte, 28)
		if _, err := io.ReadFull(server, req); err != nil {
			return
		}
		got <- req
		reply := make([]byte, 32)
		reply[0] = 1
		binary.LittleEndian.PutUint32(reply[8:], xkbPCFDetectableAutoRepeat)  // supported
		binary.LittleEndian.PutUint32(reply[12:], xkbPCFDetectableAutoRepeat) // value
		c.dispatchReply(uint16(c.nextSeq.Load()), reply)
	}()

	ok, err := c.xkbSetDetectableAutoRepeat(135)
	if err != nil || !ok {
		t.Fatalf("xkbSetDetectableAutoRepeat = %v, %v", ok, err)
	}
	req := <-got
	if req[0] != 135 || req[1] != XkbMinorOpcodePerClientFlags || binary.LittleEndian.Uint16(req[2:]) != 7 {
		t.Fatalf("request header = % x", req[:4])
	}
	change := binary.LittleEndian.Uint32(req[8:])
	value := binary.LittleEndian.Uint32(req[12:])
	if change != xkbPCFDetectableAutoRepeat || value != xkbPCFDetectableAutoRepeat {
		t.Fatalf("change/value = %#x/%#x", change, value)
	}
}
