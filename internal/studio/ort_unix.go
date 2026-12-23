//go:build darwin || linux

package studio

import "github.com/ebitengine/purego"

func openRuntime(file string) (uintptr, func(), error) {
	handle, e := purego.Dlopen(file, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if e != nil {
		return 0, nil, e
	}
	closeLib := func() { _ = purego.Dlclose(handle) }
	addr, e := purego.Dlsym(handle, "OrtGetApiBase")
	if e != nil {
		closeLib()
		return 0, nil, e
	}
	return addr, closeLib, nil
}
