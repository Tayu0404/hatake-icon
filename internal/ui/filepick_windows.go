package ui

import (
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"fyne.io/fyne/v2/driver"
)

var (
	comdlg32                 = syscall.NewLazyDLL("comdlg32.dll")
	procGetOpenFileName      = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileName      = comdlg32.NewProc("GetSaveFileNameW")
	procCommDlgExtendedError = comdlg32.NewProc("CommDlgExtendedError")

	ole32              = syscall.NewLazyDLL("ole32.dll")
	procCoInitializeEx = ole32.NewProc("CoInitializeEx")
	procCoUninitialize = ole32.NewProc("CoUninitialize")
)

// openFileName は Win32 の OPENFILENAMEW。
type openFileName struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved1     uintptr
	reserved2     uint32
	flagsEx       uint32
}

const (
	ofnOverwritePrompt = 0x00000002
	ofnHideReadOnly    = 0x00000004
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnExplorer        = 0x00080000

	coinitApartmentThreaded = 0x2
)

// windowsFilter は「表示名 NUL パターン NUL … NUL」形式のフィルタを作る。
func windowsFilter(kind fileKind, all bool) []uint16 {
	pats := make([]string, len(kind.exts))
	for i, e := range kind.exts {
		pats[i] = "*" + e
	}
	p := strings.Join(pats, ";")
	s := fmt.Sprintf("%s (%s)\x00%s\x00", kind.name, p, p)
	if all {
		s += "すべてのファイル (*.*)\x00*.*\x00"
	}
	return utf16.Encode([]rune(s + "\x00"))
}

func nativeFileDialog(ctx any, req fileRequest) (string, error) {
	// ダイアログと COM は同じスレッドに結び付くので固定する
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := procCoInitializeEx.Call(0, coinitApartmentThreaded); int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}
	proc := procGetOpenFileName
	flags := uint32(ofnExplorer | ofnPathMustExist | ofnHideReadOnly | ofnNoChangeDir)
	if req.save {
		proc = procGetSaveFileName
		flags |= ofnOverwritePrompt
	} else {
		flags |= ofnFileMustExist
	}
	if err := proc.Find(); err != nil {
		return "", errNoNativeDialog
	}

	title, err := syscall.UTF16PtrFromString(req.title)
	if err != nil {
		return "", err
	}
	buf := make([]uint16, 32768)
	if req.save {
		name, err := syscall.UTF16FromString(req.name)
		if err != nil {
			return "", err
		}
		copy(buf[:len(buf)-1], name)
	}
	filter := windowsFilter(req.kind, !req.save)
	ofn := openFileName{
		filter:      &filter[0],
		filterIndex: 1,
		file:        &buf[0],
		maxFile:     uint32(len(buf)),
		title:       title,
		flags:       flags,
	}
	ofn.structSize = uint32(unsafe.Sizeof(ofn))
	if c, ok := ctx.(driver.WindowsWindowContext); ok {
		ofn.owner = c.HWND
	}
	if req.save {
		// 拡張子を省いたときに付ける（上書き確認も付けた後の名前で行われる）
		if ofn.defExt, err = syscall.UTF16PtrFromString(strings.TrimPrefix(req.kind.exts[0], ".")); err != nil {
			return "", err
		}
	}
	if req.dir != "" {
		if ofn.initialDir, err = syscall.UTF16PtrFromString(req.dir); err != nil {
			return "", err
		}
	}
	if ok, _, _ := proc.Call(uintptr(unsafe.Pointer(&ofn))); ok == 0 {
		code, _, _ := procCommDlgExtendedError.Call()
		if code != 0 {
			return "", fmt.Errorf("%s: %#x", proc.Name, code)
		}
		return "", nil // キャンセル
	}
	return syscall.UTF16ToString(buf), nil
}
