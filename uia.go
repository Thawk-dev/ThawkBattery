//go:build windows

package main

import (
	"runtime"
	"sort"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

// Taskbar button geometry via UI Automation. On Windows 11 the taskbar's
// Start / app / widget buttons are XAML, not windows, so the only way to know
// where they are is the accessibility tree. A background goroutine (with its
// own COM apartment) refreshes the list every ~1.5 s while the strip needs it;
// the strip uses it to avoid covering any button.

var (
	ole32              = syscall.NewLazyDLL("ole32.dll")
	pCoInitializeEx    = ole32.NewProc("CoInitializeEx")
	pCoCreateInstance  = ole32.NewProc("CoCreateInstance")
	clsidCUIAutomation = GUID{0xFF48DBA4, 0x60EF, 0x4201, [8]byte{0xAA, 0x87, 0x54, 0x10, 0x3E, 0xEF, 0x59, 0x4E}}
	iidIUIAutomation   = GUID{0x30CBE57D, 0xD9D0, 0x452A, [8]byte{0xAB, 0x13, 0x7A, 0xC5, 0xAC, 0x48, 0x25, 0xEE}}

	tbBtnMu    sync.Mutex
	tbBtnRects []RECT
	tbBtnTime  time.Time
	tbBtnWant  bool // set by the strip when left/center alignment is used
)

func vcall(obj uintptr, idx int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafe.Pointer(obj))
	fn := *(*uintptr)(unsafe.Pointer(vtbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{obj}, args...)...)
	return r
}

func comRelease(obj uintptr) {
	if obj != 0 {
		vcall(obj, 2)
	}
}

// IUIAutomation / IUIAutomationElement / IUIAutomationElementArray vtable slots
const (
	uiaElementFromHandle   = 6
	uiaCreateTrueCondition = 21
	elFindAll              = 6
	elCurrentControlType   = 21
	elCurrentIsOffscreen   = 38
	elCurrentBoundingRect  = 43
	arrLength              = 3
	arrGetElement          = 4
)

func uiaButtons(uia, taskbar uintptr) ([]RECT, bool) {
	var elem, cond, arr uintptr
	if vcall(uia, uiaElementFromHandle, taskbar, uintptr(unsafe.Pointer(&elem))) != 0 || elem == 0 {
		return nil, false
	}
	defer comRelease(elem)
	if vcall(uia, uiaCreateTrueCondition, uintptr(unsafe.Pointer(&cond))) != 0 || cond == 0 {
		return nil, false
	}
	defer comRelease(cond)
	if vcall(elem, elFindAll, 4 /*TreeScope_Descendants*/, cond, uintptr(unsafe.Pointer(&arr))) != 0 || arr == 0 {
		return nil, false
	}
	defer comRelease(arr)
	var n int32
	vcall(arr, arrLength, uintptr(unsafe.Pointer(&n)))
	var out []RECT
	for i := int32(0); i < n && i < 400; i++ {
		var e uintptr
		if vcall(arr, arrGetElement, uintptr(i), uintptr(unsafe.Pointer(&e))) != 0 || e == 0 {
			continue
		}
		var ct, off int32
		var r RECT
		vcall(e, elCurrentControlType, uintptr(unsafe.Pointer(&ct)))
		vcall(e, elCurrentIsOffscreen, uintptr(unsafe.Pointer(&off)))
		vcall(e, elCurrentBoundingRect, uintptr(unsafe.Pointer(&r)))
		comRelease(e)
		// Button, SplitButton, ListItem, MenuItem
		if off == 0 && (ct == 50000 || ct == 50031 || ct == 50007 || ct == 50011) && r.Right > r.Left && r.Bottom > r.Top {
			out = append(out, r)
		}
	}
	return out, true
}

// taskbarButtonWatcher runs forever on its own OS thread.
func taskbarButtonWatcher() {
	runtime.LockOSThread()
	pCoInitializeEx.Call(0, 0) // COINIT_MULTITHREADED
	var uia uintptr
	hr, _, _ := pCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidCUIAutomation)), 0, 1, /*CLSCTX_INPROC_SERVER*/
		uintptr(unsafe.Pointer(&iidIUIAutomation)), uintptr(unsafe.Pointer(&uia)))
	if hr != 0 || uia == 0 {
		return
	}
	for {
		tbBtnMu.Lock()
		want := tbBtnWant
		tbBtnMu.Unlock()
		if want {
			if tb, _, _ := pFindWindowW.Call(u16p("Shell_TrayWnd"), 0); tb != 0 {
				if rects, ok := uiaButtons(uia, tb); ok {
					tbBtnMu.Lock()
					tbBtnRects, tbBtnTime = rects, time.Now()
					tbBtnMu.Unlock()
				}
			}
		}
		time.Sleep(1500 * time.Millisecond)
	}
}

// buttonGroups returns clusters of taskbar buttons (left to right) inside the
// taskbar rect and left of trayLeft.
func buttonGroups(tb RECT, trayLeft int32) ([][2]int32, bool) {
	tbBtnMu.Lock()
	rects := append([]RECT(nil), tbBtnRects...)
	fresh := time.Since(tbBtnTime) < 10*time.Second
	tbBtnMu.Unlock()
	if !fresh {
		return nil, false
	}
	th := tb.Bottom - tb.Top
	var spans [][2]int32
	for _, r := range rects {
		w, h := r.Right-r.Left, r.Bottom-r.Top
		if r.Top < tb.Top-4 || r.Bottom > tb.Bottom+4 || h < th/2 || w < th/3 || w > th*6 {
			continue
		}
		if r.Left < tb.Left || r.Right > trayLeft {
			continue
		}
		spans = append(spans, [2]int32{r.Left, r.Right})
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i][0] < spans[j][0] })
	var groups [][2]int32
	for _, sp := range spans {
		if n := len(groups); n > 0 && sp[0]-groups[n-1][1] <= th*6/10 {
			if sp[1] > groups[n-1][1] {
				groups[n-1][1] = sp[1]
			}
			continue
		}
		groups = append(groups, sp)
	}
	return groups, true
}
