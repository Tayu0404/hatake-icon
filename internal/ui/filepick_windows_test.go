package ui

import (
	"syscall"
	"testing"
	"unsafe"
)

func TestWindowsFilter(t *testing.T) {
	f := windowsFilter(pngKind, false)
	if got := syscall.UTF16ToString(f); got != "PNG 画像 (*.png)" {
		t.Errorf("%q", got)
	}
	if n := len(f); f[n-1] != 0 || f[n-2] != 0 {
		t.Error("終端がありません")
	}
}

func TestOpenFileNameSize(t *testing.T) {
	if unsafe.Sizeof(uintptr(0)) == 8 && unsafe.Sizeof(openFileName{}) != 152 {
		t.Errorf("OPENFILENAMEW = %d バイト", unsafe.Sizeof(openFileName{}))
	}
}
