//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// Typography: Windows 11's "Segoe UI Variable" (Text for small sizes,
// Display for big ones) when installed, "Segoe UI" otherwise.

var (
	pGetTextFaceW          = gdi32.NewProc("GetTextFaceW")
	pSetTextCharacterExtra = gdi32.NewProc("SetTextCharacterExtra")
	fontChecked            bool
	hasVariable            bool
)

func fontAvailable(face string) bool {
	hdc, _, _ := pCreateCompatibleDC.Call(0)
	defer pDeleteDC.Call(hdc)
	f, _, _ := pCreateFontW.Call(^uintptr(13), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, u16p(face))
	defer pDeleteObject.Call(f)
	of, _, _ := pSelectObject.Call(hdc, f)
	defer pSelectObject.Call(hdc, of)
	var buf [64]uint16
	pGetTextFaceW.Call(hdc, 64, uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf[:]) == face
}

// fontFace picks the family for a final (on-screen) pixel size.
func fontFace(px int) string {
	if !fontChecked {
		fontChecked = true
		hasVariable = fontAvailable("Segoe UI Variable Text") && fontAvailable("Segoe UI Variable Display")
	}
	if !hasVariable {
		return "Segoe UI"
	}
	if px >= 20 {
		return "Segoe UI Variable Display"
	}
	return "Segoe UI Variable Text"
}

// textWidth measures text with the given font on a DC.
func textWidth(dc, font uintptr, s string) int32 {
	of, _, _ := pSelectObject.Call(dc, font)
	defer pSelectObject.Call(dc, of)
	w, _ := syscall.UTF16FromString(s)
	var sz [2]int32
	pGetTextExtentPoint32W.Call(dc, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)-1), uintptr(unsafe.Pointer(&sz[0])))
	return sz[0]
}
