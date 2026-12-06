//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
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
	return readStringIn(syscall.HKEY_CURRENT_USER, subkey, name)
}

// readStringIn reads a string value from root\subkey. Expandable strings
// (REG_EXPAND_SZ) are returned with environment variables expanded.
func readStringIn(root syscall.Handle, subkey, name string) (string, bool) {
	var h syscall.Handle
	const keyWow64_64 = 0x0100
	if syscall.RegOpenKeyEx(root, wstr(subkey), 0, syscall.KEY_READ|keyWow64_64, &h) != nil {
		return "", false
	}
	defer syscall.RegCloseKey(h)
	var namePtr *uint16
	if name != "" {
		namePtr = wstr(name)
	}
	var typ, size uint32
	const regExpandSz = 2
	if syscall.RegQueryValueEx(h, namePtr, nil, &typ, nil, &size) != nil || (typ != regSz && typ != regExpandSz) || size == 0 {
		return "", false
	}
	buf := make([]uint16, size/2+1)
	if syscall.RegQueryValueEx(h, namePtr, nil, &typ, (*byte)(unsafe.Pointer(&buf[0])), &size) != nil {
		return "", false
	}
	v := syscall.UTF16ToString(buf)
	if typ == regExpandSz {
		v = expandWindowsEnv(v)
	}
	return v, true
}

// Where Windows lists installed apps: per-machine (64- and 32-bit) and per-user.
var uninstallKeys = []struct {
	root syscall.Handle
	path string
}{
	{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	{syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Uninstall`},
}

// findInstalled finds a slicer that isn't in a default folder: first as a
// Microsoft Store app (through its app execution alias), then in Windows'
// list of installed apps.
func findInstalled(k knownSlicer) string {
	if p := findAlias(k, filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps")); p != "" && os.Getenv("LOCALAPPDATA") != "" {
		return p
	}
	return installedAppPath(k)
}

// installedAppPath finds k in Windows' list of installed apps and returns
// its program file, or "" if it isn't listed or the program can't be found.
func installedAppPath(k knownSlicer) string {
	for _, u := range uninstallKeys {
		for _, sub := range subkeys(u.root, u.path) {
			key := u.path + `\` + sub
			name, _ := readStringIn(u.root, key, "DisplayName")
			if !hasAnyPrefix(name, k.Uninstall) {
				continue
			}
			// DisplayIcon usually points at the main program: "C:\...\app.exe",0
			if icon, ok := readStringIn(u.root, key, "DisplayIcon"); ok {
				exe := strings.Trim(strings.TrimSpace(strings.Split(icon, ",")[0]), `"`)
				if matchesExe(exe, k) && isFile(exe) {
					return exe
				}
			}
			if dir, ok := readStringIn(u.root, key, "InstallLocation"); ok {
				dir = strings.Trim(strings.TrimSpace(dir), `"`)
				for _, e := range k.Exes {
					if p := filepath.Join(dir, e); isFile(p) {
						return p
					}
				}
			}
		}
	}
	return ""
}

func matchesExe(path string, k knownSlicer) bool {
	for _, e := range k.Exes {
		if strings.EqualFold(filepath.Base(path), e) {
			return true
		}
	}
	return false
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if p != "" && len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
			return true
		}
	}
	return false
}

// subkeys lists the names of the subkeys of root\path.
func subkeys(root syscall.Handle, path string) []string {
	var h syscall.Handle
	const keyWow64_64 = 0x0100 // read the 64-bit view even if this were a 32-bit build
	if syscall.RegOpenKeyEx(root, wstr(path), 0, syscall.KEY_READ|keyWow64_64, &h) != nil {
		return nil
	}
	defer syscall.RegCloseKey(h)
	var names []string
	buf := make([]uint16, 256)
	for i := uint32(0); ; i++ {
		n := uint32(len(buf))
		if syscall.RegEnumKeyEx(h, i, &buf[0], &n, nil, nil, nil, nil) != nil {
			return names
		}
		names = append(names, syscall.UTF16ToString(buf[:n]))
	}
}

// expandWindowsEnv replaces %NAME% with the environment variable's value,
// leaving unknown names as they are.
func expandWindowsEnv(s string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			break
		}
		name := s[i+1 : i+1+j]
		b.WriteString(s[:i])
		if v, ok := os.LookupEnv(name); ok && name != "" {
			b.WriteString(v)
		} else {
			b.WriteString(s[i : i+j+2])
		}
		s = s[i+j+2:]
	}
	b.WriteString(s)
	return b.String()
}

// useDarkTitleBar gives the window a dark title bar when Windows apps are set
// to dark mode, so it blends with the header band. Older Windows ignores it.
func useDarkTitleBar(hwnd uintptr) {
	var h syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wstr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`),
		0, syscall.KEY_READ, &h) != nil {
		return
	}
	defer syscall.RegCloseKey(h)
	var light, typ uint32
	size := uint32(4)
	if syscall.RegQueryValueEx(h, wstr("AppsUseLightTheme"), nil, &typ, (*byte)(unsafe.Pointer(&light)), &size) != nil ||
		typ != syscall.REG_DWORD || light != 0 {
		return
	}
	if procDwmSetWindowAttrib.Find() != nil {
		return
	}
	dark := int32(1)
	const dwmwaUseImmersiveDarkMode = 20
	procDwmSetWindowAttrib.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), 4)
}
