package studio

import (
	"syscall"
	"unsafe"
)

func openRuntime(file string) (uintptr, func(), error) {
	path, e := syscall.UTF16PtrFromString(file)
	if e != nil {
		return 0, nil, e
	}
	// 仅从系统目录解析依赖库。
	load := syscall.NewLazyDLL("kernel32.dll").NewProc("LoadLibraryExW")
	handle, _, e := load.Call(uintptr(unsafe.Pointer(path)), 0, 0x800)
	if handle == 0 {
		return 0, nil, e
	}
	closeLib := func() { _ = syscall.FreeLibrary(syscall.Handle(handle)) }
	addr, e := syscall.GetProcAddress(syscall.Handle(handle), "OrtGetApiBase")
	if e != nil {
		closeLib()
		return 0, nil, e
	}
	return addr, closeLib, nil
}
