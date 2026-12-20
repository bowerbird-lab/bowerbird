//go:build windows

// The declarations below mirror the COM contracts (vtable order and struct
// layout) exactly; keep them in sync with the Win32 headers rather than
// rearranging fields.
package drag

import (
	"syscall"
	"unsafe"
)

type ComProc uintptr

func NewComProc(fn interface{}) ComProc {
	return ComProc(syscall.NewCallback(fn))
}

//go:uintptrescapes
func (p ComProc) Call(a ...uintptr) (r1, r2 uintptr, lastErr error) {
	return syscall.SyscallN(uintptr(p), a...)
}

type IUnknownVtbl struct {
	QueryInterface ComProc
	AddRef         ComProc
	Release        ComProc
}

func (i *IUnknownVtbl) CallRelease(this unsafe.Pointer) error {
	_, _, err := i.Release.Call(uintptr(this))
	if err != syscall.Errno(0) {
		return err
	}
	return nil
}

type IDataObjectVtbl struct {
	IUnknownVtbl
	GetData               ComProc
	GetDataHere           ComProc
	QueryGetData          ComProc
	GetCanonicalFormatEtc ComProc
	SetData               ComProc
	EnumFormatEtc         ComProc
	DAdvise               ComProc
}

type IDataObject struct {
	Vtbl *IDataObjectVtbl
}

type Tymed uint32

const TYMED_HGLOBAL Tymed = 1

const (
	CF_HDROP = 15
)

type DVTargetDevice struct {
	TdSize             uint32
	TdDriverNameOffset uint16
	TdDeviceNameOffset uint16
	TdPortNameOffset   uint16
	TdExtDevmodeOffset uint16
	TdData             [1]byte
}

type FORMATETC struct {
	CfFormat uint16
	Ptd      *DVTargetDevice
	DwAspect uint32
	Lindex   int32
	Tymed    Tymed
}

type STGMEDIUM struct {
	Tymed          Tymed
	Union          uintptr
	PUnkForRelease uintptr
}

type HGLOBAL uintptr

type HDROP uintptr

var (
	modkernel32 = syscall.NewLazyDLL("kernel32.dll")
	modshell32  = syscall.NewLazyDLL("shell32.dll")

	procGlobalFree    = modkernel32.NewProc("GlobalFree")
	procDragQueryFile = modshell32.NewProc("DragQueryFileW")
)

func GlobalFree(hMem HGLOBAL) {
	ret, _, _ := procGlobalFree.Call(uintptr(hMem))
	if ret != 0 {
		panic("GlobalFree failed")
	}
}

func DragQueryFile(hDrop HDROP, iFile uint) (fileName string, fileCount uint) {
	ret, _, _ := procDragQueryFile.Call(
		uintptr(hDrop),
		uintptr(iFile),
		0,
		0)

	fileCount = uint(ret)

	if iFile != 0xFFFFFFFF {
		buf := make([]uint16, fileCount+1)

		ret, _, _ := procDragQueryFile.Call(
			uintptr(hDrop),
			uintptr(iFile),
			uintptr(unsafe.Pointer(&buf[0])),
			uintptr(fileCount+1))

		if ret == 0 {
			panic("Invoke DragQueryFile error.")
		}

		fileName = syscall.UTF16ToString(buf)
	}

	return
}
