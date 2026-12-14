//go:build linux

package wayland

import (
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// readPipeWithTimeout owns the fd: it is closed on return, so callers must
// not close it again.
func TestReadPipeWithTimeoutReadsAndCloses(t *testing.T) {
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	syscall.Write(p[1], []byte("hello"))
	syscall.Close(p[1])

	data, err := readPipeWithTimeout(p[0], time.Second)
	if err != nil || string(data) != "hello" {
		t.Fatalf("read = %q, %v", data, err)
	}
	if _, err := unix.FcntlInt(uintptr(p[0]), unix.F_GETFD, 0); err == nil {
		t.Error("read fd still open after readPipeWithTimeout")
	}
}

func TestReadPipeWithTimeoutTimesOut(t *testing.T) {
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_CLOEXEC); err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(p[1])

	start := time.Now()
	if _, err := readPipeWithTimeout(p[0], 50*time.Millisecond); err == nil {
		t.Fatal("no error for a writer that never finishes")
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("timeout took %v", d)
	}
}
