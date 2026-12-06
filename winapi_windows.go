//go:build windows

package main

// Thin wrappers around the Win32 functions the app uses. Calling the DLLs
// directly keeps the project free of third-party dependencies.

import (
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

	procMessageBoxW          = user32.NewProc("MessageBoxW")
	procRegisterClassExW     = user32.NewProc("RegisterClassExW")
	procCreateWindowExW      = user32.NewProc("CreateWindowExW")
	procDefWindowProcW       = user32.NewProc("DefWindowProcW")
	procDestroyWindow        = user32.NewProc("DestroyWindow")
	procShowWindow           = user32.NewProc("ShowWindow")
	procGetMessageW          = user32.NewProc("GetMessageW")
	procIsDialogMessageW     = user32.NewProc("IsDialogMessageW")
	procTranslateMessage     = user32.NewProc("TranslateMessage")
	procDispatchMessageW     = user32.NewProc("DispatchMessageW")
	procPostQuitMessage      = user32.NewProc("PostQuitMessage")
	procSendMessageW         = user32.NewProc("SendMessageW")
	procSetWindowTextW       = user32.NewProc("SetWindowTextW")
	procGetWindowTextW       = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW = user32.NewProc("GetWindowTextLengthW")
	procEnableWindow         = user32.NewProc("EnableWindow")
	procAdjustWindowRectEx   = user32.NewProc("AdjustWindowRectEx")
	procLoadIconW            = user32.NewProc("LoadIconW")
	procLoadCursorW          = user32.NewProc("LoadCursorW")
	procGetDpiForSystem      = user32.NewProc("GetDpiForSystem")
	procSetFocus             = user32.NewProc("SetFocus")
	procCreateFontW          = gdi32.NewProc("CreateFontW")
	procGetModuleHandleW     = kernel32.NewProc("GetModuleHandleW")
	procSHChangeNotify       = shell32.NewProc("SHChangeNotify")
	procInitCommonControlsEx = comctl32.NewProc("InitCommonControlsEx")
	procGetOpenFileNameW     = comdlg32.NewProc("GetOpenFileNameW")
	procTaskDialog           = comctl32.NewProc("TaskDialog") // needs Common Controls 6 (from the manifest)
	procBeginPaint           = user32.NewProc("BeginPaint")
	procEndPaint             = user32.NewProc("EndPaint")
	procFillRect             = user32.NewProc("FillRect")
	procGetClientRect        = user32.NewProc("GetClientRect")
	procInvalidateRect       = user32.NewProc("InvalidateRect")
	procDrawIconEx           = user32.NewProc("DrawIconEx")
	procLoadImageW           = user32.NewProc("LoadImageW")
	procGetSysColor          = user32.NewProc("GetSysColor")
	procGetSysColorBrush     = user32.NewProc("GetSysColorBrush")
	procTextOutW             = gdi32.NewProc("TextOutW")
	procCreateSolidBrush     = gdi32.NewProc("CreateSolidBrush")
	procSelectObject         = gdi32.NewProc("SelectObject")
	procSetTextColor         = gdi32.NewProc("SetTextColor")
	procSetBkColor           = gdi32.NewProc("SetBkColor")
	procSetBkMode            = gdi32.NewProc("SetBkMode")
	procDwmSetWindowAttrib   = dwmapi.NewProc("DwmSetWindowAttribute")
)

// Window messages, styles and notification codes.
const (
	wmDestroy        = 0x0002
	wmPaint          = 0x000F
	wmCtlColorStatic = 0x0138
	wmClose          = 0x0010
	wmSetFont        = 0x0030
	wmNotify         = 0x004E
	wmCommand        = 0x0111
	bnClicked        = 0
	cbnSelChg        = 1
	swShow           = 5
	cwUseDflt        = 0x80000000
	colorBtnFc       = 15

	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsTabStop     = 0x00010000
	wsGroup       = 0x00020000
	wsBorder      = 0x00800000
	wsVScroll     = 0x00200000
	wsExClientEdg = 0x00000200

	esAutoHScroll  = 0x0080
	esReadOnly     = 0x0800
	bsPushButton   = 0x0000
	bsDefPushBtn   = 0x0001
	bsGroupBox     = 0x0007
	cbsDropDownLst = 0x0003
	ssLeft         = 0x0000
	ssEndEllipsis  = 0x4000

	cbAddString    = 0x0143
	cbGetCurSel    = 0x0147
	cbResetContent = 0x014B
	cbSetCurSel    = 0x014E

	lvsReport          = 0x0001
	lvsSingleSel       = 0x0004
	lvsShowSelAlways   = 0x0008
	lvsNoSortHeader    = 0x8000
	lvsExFullRowSelect = 0x0020
	lvsExGridLines     = 0x0001
	lvmDeleteAllItems  = 0x1009
	lvmGetNextItem     = 0x100C
	lvmEnsureVisible   = 0x1013
	lvmSetItemState    = 0x102B
	lvmSetExtStyle     = 0x1036
	lvmInsertItemW     = 0x104D
	lvmSetItemTextW    = 0x1074
	lvmInsertColumnW   = 0x1061
	lvniSelected       = 0x0002
	lvisSelected       = 0x0002
	lvisFocused        = 0x0001
	lvifText           = 0x0001
	lvifState          = 0x0008
	lvcfText           = 0x0004
	lvcfWidth          = 0x0002
	lvnItemChanged     = 0xFFFFFF9B // LVN_ITEMCHANGED (-101)

	mbOK        = 0x00
	mbYesNo     = 0x04
	mbYesNoCanc = 0x03
	mbIconError = 0x10
	mbIconQues  = 0x20
	mbIconWarn  = 0x30
	mbIconInfo  = 0x40
	idYes       = 6
	idNo        = 7
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	private uint32
}

type rect struct{ Left, Top, Right, Bottom int32 }

type nmhdr struct {
	HwndFrom uintptr
	IDFrom   uintptr
	Code     uint32
}

type lvColumn struct {
	Mask      uint32
	Fmt       int32
	Cx        int32
	Text      *uint16
	TextMax   int32
	SubItem   int32
	Image     int32
	Order     int32
	CxMin     int32
	CxDefault int32
	CxIdeal   int32
}

type lvItem struct {
	Mask      uint32
	Item      int32
	SubItem   int32
	State     uint32
	StateMask uint32
	Text      *uint16
	TextMax   int32
	Image     int32
	LParam    uintptr
	Indent    int32
	GroupID   int32
	Columns   uint32
	PuColumns uintptr
	PiColFmt  uintptr
	Group     int32
}

type openFileName struct {
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	FnHook        uintptr
	TemplateName  *uint16
	Reserved      uintptr
	Reserved2     uint32
	FlagsEx       uint32
}

func wstr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func send(hwnd uintptr, m uint32, w, l uintptr) uintptr {
	r, _, _ := procSendMessageW.Call(hwnd, uintptr(m), w, l)
	return r
}

func getText(hwnd uintptr) string {
	n, _, _ := procGetWindowTextLengthW.Call(hwnd)
	buf := make([]uint16, n+1)
	procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func setText(hwnd uintptr, s string) {
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(wstr(s))))
}

func enable(hwnd uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	procEnableWindow.Call(hwnd, v)
}

// messageBox shows a popup and returns the button pressed (idYes, idNo, ...).
// It uses a Windows task dialog, which shows the app's icon with the first
// paragraph of text as a bold headline. Without Common Controls 6 (for
// example a build without the manifest) it falls back to a plain message box.
func messageBox(owner uintptr, flags uintptr, text string) int {
	if procTaskDialog.Find() == nil {
		headline, body, _ := strings.Cut(text, "\n\n")
		var buttons uintptr = 0x1 // OK
		switch flags & 0xF {
		case mbYesNo:
			buttons = 0x2 | 0x4 // Yes, No
		case mbYesNoCanc:
			buttons = 0x2 | 0x4 | 0x8 // Yes, No, Cancel
		}
		inst, icon := uintptr(0), uintptr(0)
		switch flags & 0xF0 {
		case mbIconError:
			icon = 0xFFFE // TD_ERROR_ICON
		case mbIconWarn:
			icon = 0xFFFF // TD_WARNING_ICON
		default: // information and questions show the app's own icon
			inst, _, _ = procGetModuleHandleW.Call(0)
			icon = 1
		}
		var pressed int32
		hr, _, _ := procTaskDialog.Call(owner, inst, uintptr(unsafe.Pointer(wstr(appTitle))),
			uintptr(unsafe.Pointer(wstr(headline))), uintptr(unsafe.Pointer(wstr(body))),
			buttons, icon, uintptr(unsafe.Pointer(&pressed)))
		if hr == 0 {
			return int(pressed)
		}
	}
	r, _, _ := procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(wstr(text))),
		uintptr(unsafe.Pointer(wstr(appTitle))), flags)
	return int(r)
}

// rgb makes a Windows COLORREF.
func rgb(r, g, b byte) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }

type paintStruct struct {
	Hdc       uintptr
	Erase     int32
	Paint     rect
	Restore   int32
	IncUpdate int32
	Reserved  [32]byte
}

// pickFile shows the standard Open dialog and returns the chosen path ("" if cancelled).
// filter uses the Windows format: "Label\x00*.ext\x00".
func pickFile(owner uintptr, title, filter, initialDir string) string {
	buf := make([]uint16, 1024)
	// The filter is a list of NUL-separated strings ending in a double NUL, so it
	// can't go through syscall.UTF16FromString (which rejects embedded NULs).
	f := utf16.Encode([]rune(filter + "\x00"))
	ofn := openFileName{
		Owner:   owner,
		Filter:  &f[0],
		File:    &buf[0],
		MaxFile: uint32(len(buf)),
		Title:   wstr(title),
		Flags:   0x00001000 | 0x00000800 | 0x00000008 | 0x00080000, // FILEMUSTEXIST|PATHMUSTEXIST|NOCHANGEDIR|EXPLORER
	}
	if initialDir != "" {
		ofn.InitialDir = wstr(initialDir)
	}
	ofn.StructSize = uint32(unsafe.Sizeof(ofn))
	if r, _, _ := procGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func notifyAssocChanged() {
	const shcneAssocChanged = 0x08000000
	procSHChangeNotify.Call(shcneAssocChanged, 0, 0, 0)
}

func loWord(v uintptr) uint16 { return uint16(v & 0xFFFF) }
func hiWord(v uintptr) uint16 { return uint16((v >> 16) & 0xFFFF) }
