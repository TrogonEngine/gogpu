//go:build windows

package platform

import (
	"runtime"
	"testing"
	"unsafe"
)

// The drag COM objects must survive garbage collection while only OLE holds
// them, and free themselves with their last reference.
func TestDragDataObjectReferenceCounting(t *testing.T) {
	hGlobal, err := buildDropFilesHGlobal([]string{`C:\a.txt`})
	if err != nil {
		t.Fatal(err)
	}
	obj := newSimpleDataObject(hGlobal)
	if obj == nil {
		t.Fatal("newSimpleDataObject returned nil")
	}
	this := obj.comPtr()
	runtime.GC()
	runtime.GC()

	out := outsideGoHeap[uintptr](t)
	enum := outsideGoHeap[uintptr](t)
	fetched := outsideGoHeap[uint32](t)
	fe := outsideGoHeap[formatETC](t)

	if hr := dataObjQueryInterface(this, uintptr(unsafe.Pointer(&iidIDataObject)), uintptr(unsafe.Pointer(out))); hr != 0 || *out != this {
		t.Fatalf("QueryInterface(IDataObject) = %#x, %#x", hr, *out)
	}
	if n := dataObjRelease(this); n != 1 {
		t.Fatalf("Release after QueryInterface = %d, want 1", n)
	}

	if hr := dataObjEnumFormatEtc(this, 1, uintptr(unsafe.Pointer(enum))); hr != 0 || *enum == 0 {
		t.Fatalf("EnumFormatEtc = %#x, %#x", hr, *enum)
	}
	runtime.GC()
	if hr := enumFmtNext(*enum, 1, uintptr(unsafe.Pointer(fe)), uintptr(unsafe.Pointer(fetched))); hr != 0 || *fetched != 1 || fe.cfFormat != cfHDROP {
		t.Fatalf("Next = %#x, fetched %d, format %d", hr, *fetched, fe.cfFormat)
	}
	if n := enumFmtRelease(*enum); n != 0 {
		t.Fatalf("enumerator Release = %d, want 0", n)
	}

	if n := dataObjRelease(this); n != 0 {
		t.Fatalf("final Release = %d, want 0", n)
	}
}

func TestDragDropSourceReferenceCounting(t *testing.T) {
	src := newSimpleDropSource()
	if src == nil {
		t.Fatal("newSimpleDropSource returned nil")
	}
	this := src.comPtr()
	if n := dropSrcAddRef(this); n != 2 {
		t.Fatalf("AddRef = %d, want 2", n)
	}
	if n := dropSrcRelease(this); n != 1 {
		t.Fatalf("Release = %d, want 1", n)
	}
	if n := dropSrcRelease(this); n != 0 {
		t.Fatalf("final Release = %d, want 0", n)
	}
}
