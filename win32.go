//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	setupapi = syscall.NewLazyDLL("setupapi.dll")
	hidDLL   = syscall.NewLazyDLL("hid.dll")
	msimg32  = syscall.NewLazyDLL("msimg32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	shcore   = syscall.NewLazyDLL("shcore.dll")
	xinput   = syscall.NewLazyDLL("xinput1_4.dll")

	pRegisterClassExW       = user32.NewProc("RegisterClassExW")
	pCreateWindowExW        = user32.NewProc("CreateWindowExW")
	pDefWindowProcW         = user32.NewProc("DefWindowProcW")
	pDestroyWindow          = user32.NewProc("DestroyWindow")
	pGetMessageW            = user32.NewProc("GetMessageW")
	pTranslateMessage       = user32.NewProc("TranslateMessage")
	pDispatchMessageW       = user32.NewProc("DispatchMessageW")
	pPostQuitMessage        = user32.NewProc("PostQuitMessage")
	pPostMessageW           = user32.NewProc("PostMessageW")
	pRegisterWindowMessageW = user32.NewProc("RegisterWindowMessageW")
	pCreatePopupMenu        = user32.NewProc("CreatePopupMenu")
	pAppendMenuW            = user32.NewProc("AppendMenuW")
	pTrackPopupMenu         = user32.NewProc("TrackPopupMenu")
	pDestroyMenu            = user32.NewProc("DestroyMenu")
	pSetForegroundWindow    = user32.NewProc("SetForegroundWindow")
	pGetCursorPos           = user32.NewProc("GetCursorPos")
	pDestroyIcon            = user32.NewProc("DestroyIcon")
	pCreateIconIndirect     = user32.NewProc("CreateIconIndirect")
	pSetTimer               = user32.NewProc("SetTimer")
	pKillTimer              = user32.NewProc("KillTimer")
	pShowWindow             = user32.NewProc("ShowWindow")
	pSetWindowPos           = user32.NewProc("SetWindowPos")
	pInvalidateRect         = user32.NewProc("InvalidateRect")
	pBeginPaint             = user32.NewProc("BeginPaint")
	pEndPaint               = user32.NewProc("EndPaint")
	pGetClientRect          = user32.NewProc("GetClientRect")
	pLoadCursorW            = user32.NewProc("LoadCursorW")
	pLoadImageW             = user32.NewProc("LoadImageW")
	pGetSystemMetrics       = user32.NewProc("GetSystemMetrics")
	pMonitorFromPoint       = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW        = user32.NewProc("GetMonitorInfoW")
	pFillRect               = user32.NewProc("FillRect")
	pDrawTextW              = user32.NewProc("DrawTextW")
	pFindWindowW            = user32.NewProc("FindWindowW")
	pGetDC                  = user32.NewProc("GetDC")
	pReleaseDC              = user32.NewProc("ReleaseDC")
	pIsWindowVisible        = user32.NewProc("IsWindowVisible")
	pSetProcessDpiCtx       = user32.NewProc("SetProcessDpiAwarenessContext")
	pSetCursor              = user32.NewProc("SetCursor")
	pTrackMouseEvent        = user32.NewProc("TrackMouseEvent")

	pCreateCompatibleDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	pSelectObject       = gdi32.NewProc("SelectObject")
	pDeleteObject       = gdi32.NewProc("DeleteObject")
	pDeleteDC           = gdi32.NewProc("DeleteDC")
	pBitBlt             = gdi32.NewProc("BitBlt")
	pCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	pCreateFontW        = gdi32.NewProc("CreateFontW")
	pSetBkMode          = gdi32.NewProc("SetBkMode")
	pSetTextColor       = gdi32.NewProc("SetTextColor")
	pCreateDIBSection   = gdi32.NewProc("CreateDIBSection")
	pCreateBitmap       = gdi32.NewProc("CreateBitmap")
	pGdiFlush           = gdi32.NewProc("GdiFlush")

	pAlphaBlend            = msimg32.NewProc("AlphaBlend")
	pShellNotifyIconW      = shell32.NewProc("Shell_NotifyIconW")
	pShellExecuteW         = shell32.NewProc("ShellExecuteW")
	pDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	pGetDpiForMonitor      = shcore.NewProc("GetDpiForMonitor")

	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
	pCreateMutexW        = kernel32.NewProc("CreateMutexW")
	pCreateFileW         = kernel32.NewProc("CreateFileW")
	pWriteFile           = kernel32.NewProc("WriteFile")
	pReadFile            = kernel32.NewProc("ReadFile")
	pCreateEventW        = kernel32.NewProc("CreateEventW")
	pResetEvent          = kernel32.NewProc("ResetEvent")
	pWaitForSingleObject = kernel32.NewProc("WaitForSingleObject")
	pCancelIoEx          = kernel32.NewProc("CancelIoEx")
	pGetOverlappedResult = kernel32.NewProc("GetOverlappedResult")
	pCloseHandle         = kernel32.NewProc("CloseHandle")

	pRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	pRegSetValueExW   = advapi32.NewProc("RegSetValueExW")
	pRegDeleteValueW  = advapi32.NewProc("RegDeleteValueW")
	pRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	pRegCloseKey      = advapi32.NewProc("RegCloseKey")

	pSetupDiGetClassDevsW              = setupapi.NewProc("SetupDiGetClassDevsW")
	pSetupDiEnumDeviceInfo             = setupapi.NewProc("SetupDiEnumDeviceInfo")
	pSetupDiGetDevicePropertyW         = setupapi.NewProc("SetupDiGetDevicePropertyW")
	pSetupDiGetDeviceRegistryPropertyW = setupapi.NewProc("SetupDiGetDeviceRegistryPropertyW")
	pSetupDiDestroyDeviceInfoList      = setupapi.NewProc("SetupDiDestroyDeviceInfoList")
	pSetupDiEnumDeviceInterfaces       = setupapi.NewProc("SetupDiEnumDeviceInterfaces")
	pSetupDiGetDeviceInterfaceDetailW  = setupapi.NewProc("SetupDiGetDeviceInterfaceDetailW")

	pHidD_GetHidGuid        = hidDLL.NewProc("HidD_GetHidGuid")
	pHidD_GetAttributes     = hidDLL.NewProc("HidD_GetAttributes")
	pHidD_GetPreparsedData  = hidDLL.NewProc("HidD_GetPreparsedData")
	pHidD_FreePreparsedData = hidDLL.NewProc("HidD_FreePreparsedData")
	pHidP_GetCaps           = hidDLL.NewProc("HidP_GetCaps")
	pHidD_SetFeature        = hidDLL.NewProc("HidD_SetFeature")
	pHidD_GetFeature        = hidDLL.NewProc("HidD_GetFeature")
	pHidD_GetProductString  = hidDLL.NewProc("HidD_GetProductString")

	pXInputGetBatteryInformation = xinput.NewProc("XInputGetBatteryInformation")
)

const (
	WM_DESTROY           = 0x0002
	WM_ACTIVATE          = 0x0006
	WM_PAINT             = 0x000F
	WM_CLOSE             = 0x0010
	WM_SETTINGCHANGE     = 0x001A
	WM_SETCURSOR         = 0x0020
	WM_CONTEXTMENU       = 0x007B
	WM_NCHITTEST         = 0x0084
	WM_TIMER             = 0x0113
	WM_MOUSEMOVE         = 0x0200
	WM_LBUTTONUP         = 0x0202
	WM_MOUSELEAVE        = 0x02A3
	WM_DEVICECHANGE      = 0x0219
	WM_DPICHANGED        = 0x02E0
	WM_COMMAND           = 0x0111
	WM_NULL              = 0x0000
	WM_KEYDOWN           = 0x0100
	WM_APP               = 0x8000
	WM_ERASEBKGND        = 0x0014
	NIN_SELECT           = 0x0400
	NIN_KEYSELECT        = 0x0401
	NIN_BALLOONUSERCLICK = 0x0405

	WS_POPUP         = 0x80000000
	WS_EX_TOOLWINDOW = 0x00000080
	WS_EX_TOPMOST    = 0x00000008
	CS_DROPSHADOW    = 0x00020000

	SW_HIDE           = 0
	SW_SHOWNOACTIVATE = 4
	SW_SHOW           = 5

	SWP_NOZORDER   = 0x0004
	SWP_NOACTIVATE = 0x0010
	SWP_SHOWWINDOW = 0x0040
	HWND_TOPMOST   = ^uintptr(0) // -1

	MF_STRING      = 0x0000
	MF_GRAYED      = 0x0001
	MF_CHECKED     = 0x0008
	MF_POPUP       = 0x0010
	MF_SEPARATOR   = 0x0800
	MFT_RADIOCHECK = 0x0200

	TPM_RIGHTBUTTON = 0x0002
	TPM_RETURNCMD   = 0x0100
	TPM_BOTTOMALIGN = 0x0020
	TPM_RIGHTALIGN  = 0x0008

	NIM_ADD                 = 0
	NIM_MODIFY              = 1
	NIM_DELETE              = 2
	NIM_SETVERSION          = 4
	NIF_MESSAGE             = 0x01
	NIF_ICON                = 0x02
	NIF_TIP                 = 0x04
	NIF_INFO                = 0x10
	NIF_SHOWTIP             = 0x80
	NIIF_WARNING            = 0x02
	NIIF_RESPECT_QUIET_TIME = 0x80
	NOTIFYICON_VERSION_4    = 4

	SM_CXSMICON = 49

	DT_LEFT         = 0x0000
	DT_CENTER       = 0x0001
	DT_RIGHT        = 0x0002
	DT_VCENTER      = 0x0004
	DT_WORDBREAK    = 0x0010
	DT_SINGLELINE   = 0x0020
	DT_NOPREFIX     = 0x0800
	DT_END_ELLIPSIS = 0x8000

	HKEY_CURRENT_USER = 0x80000001
	KEY_QUERY_VALUE   = 0x0001
	KEY_SET_VALUE     = 0x0002
	REG_SZ            = 1

	INVALID_HANDLE = ^uintptr(0)
)

type POINT struct{ X, Y int32 }
type RECT struct{ Left, Top, Right, Bottom int32 }

type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
	Private uint32
}

type WNDCLASSEXW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

type GUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         GUID
	HBalloonIcon     uintptr
}

type PAINTSTRUCT struct {
	Hdc         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type BITMAPINFO struct {
	Header BITMAPINFOHEADER
	Colors [1]uint32
}

type ICONINFO struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  uintptr
	HbmColor uintptr
}

type TRACKMOUSEEVENT struct {
	CbSize      uint32
	DwFlags     uint32
	HwndTrack   uintptr
	DwHoverTime uint32
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func u16p(s string) uintptr { return uintptr(unsafe.Pointer(u16(s))) }

func copyU16(dst []uint16, s string) {
	w, _ := syscall.UTF16FromString(s)
	if len(w) > len(dst) {
		w = w[:len(dst)]
		w[len(w)-1] = 0
	}
	copy(dst, w)
}

func loword(v uintptr) uint32 { return uint32(v) & 0xFFFF }
func hiword(v uintptr) uint32 { return (uint32(v) >> 16) & 0xFFFF }
func getX(v uintptr) int32    { return int32(int16(uint16(v))) }
func getY(v uintptr) int32    { return int32(int16(uint16(v >> 16))) }

func rgb(r, g, b byte) uintptr { return uintptr(r) | uintptr(g)<<8 | uintptr(b)<<16 }
func rgbHex(v uint32) uintptr  { return rgb(byte(v>>16), byte(v>>8), byte(v)) }

// newDIB creates a 32bpp top-down DIB section and copies BGRA pixels into it.
func newDIB(w, h int, bgra []byte) uintptr {
	bi := BITMAPINFO{Header: BITMAPINFOHEADER{
		BiSize: uint32(unsafe.Sizeof(BITMAPINFOHEADER{})), BiWidth: int32(w), BiHeight: -int32(h),
		BiPlanes: 1, BiBitCount: 32,
	}}
	var bits uintptr
	hbm, _, _ := pCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm == 0 || bits == 0 {
		return 0
	}
	if bgra != nil {
		dst := unsafe.Slice((*byte)(unsafe.Pointer(bits)), w*h*4)
		copy(dst, bgra)
	}
	return hbm
}
