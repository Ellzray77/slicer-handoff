//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// Minimal registry writer using advapi32 directly. The standard library's
// syscall package can read the registry but not write it, and this keeps the
// project free of third-party dependencies.

var (
	advapi32               = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW    = advapi32.NewProc("RegCreateKeyExW")
	procRegSetValueExW     = advapi32.NewProc("RegSetValueExW")
	procRegDeleteTreeW     = advapi32.NewProc("RegDeleteTreeW")
	procRegDeleteKeyValueW = advapi32.NewProc("RegDeleteKeyValueW")
)

const (
	regNone       = 0
	regSz         = 1
	keySetValue   = 0x0002
	keyCreateSub  = 0x0004
	errorNotFound = 2
)

// regValue is one value to write. An empty name means the key's (Default) value.
type regValue struct {
	name string
	typ  uint32
	data string
}

// setValues creates HKCU\subkey (if needed) and writes the given values.
func setValues(subkey string, values ...regValue) error {
	sk, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}
	var h syscall.Handle
	r, _, _ := procRegCreateKeyExW.Call(
		uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(sk)), 0, 0, 0,
		keySetValue|keyCreateSub, 0, uintptr(unsafe.Pointer(&h)), 0)
	if r != 0 {
		return &regError{"create " + subkey, syscall.Errno(r)}
	}
	defer syscall.RegCloseKey(h)

	for _, v := range values {
		var namePtr *uint16
		if v.name != "" {
			if namePtr, err = syscall.UTF16PtrFromString(v.name); err != nil {
				return err
			}
		}
		var dataPtr *uint16
		var size uintptr
		if v.typ == regSz {
			buf, err := syscall.UTF16FromString(v.data) // includes the terminating NUL
			if err != nil {
				return err
			}
			dataPtr, size = &buf[0], uintptr(len(buf)*2)
		}
		r, _, _ := procRegSetValueExW.Call(uintptr(h), uintptr(unsafe.Pointer(namePtr)), 0,
			uintptr(v.typ), uintptr(unsafe.Pointer(dataPtr)), size)
		if r != 0 {
			return &regError{"set " + subkey + `\` + v.name, syscall.Errno(r)}
		}
	}
	return nil
}

// deleteTree removes HKCU\subkey and everything under it. Missing keys are not an error.
func deleteTree(subkey string) error {
	sk, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}
	r, _, _ := procRegDeleteTreeW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(sk)))
	if r != 0 && r != errorNotFound {
		return &regError{"delete " + subkey, syscall.Errno(r)}
	}
	return nil
}

// deleteValue removes one value from HKCU\subkey. Missing values are not an error.
func deleteValue(subkey, name string) error {
	sk, err := syscall.UTF16PtrFromString(subkey)
	if err != nil {
		return err
	}
	n, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return err
	}
	r, _, _ := procRegDeleteKeyValueW.Call(uintptr(syscall.HKEY_CURRENT_USER), uintptr(unsafe.Pointer(sk)), uintptr(unsafe.Pointer(n)))
	if r != 0 && r != errorNotFound {
		return &regError{"delete value " + subkey + `\` + name, syscall.Errno(r)}
	}
	return nil
}

type regError struct {
	op  string
	err error
}

func (e *regError) Error() string { return "registry " + e.op + ": " + e.err.Error() }

// readString reads a string value from HKCU\subkey ("" name = the default value).
func readString(subkey, name string) (string, bool) {
	var h syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, utf16(subkey), 0, syscall.KEY_READ, &h) != nil {
		return "", false
	}
	defer syscall.RegCloseKey(h)
	var namePtr *uint16
	if name != "" {
		namePtr = utf16(name)
	}
	var typ, size uint32
	if syscall.RegQueryValueEx(h, namePtr, nil, &typ, nil, &size) != nil || typ != regSz || size == 0 {
		return "", false
	}
	buf := make([]uint16, size/2+1)
	if syscall.RegQueryValueEx(h, namePtr, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}
