//go:build windows

package main

import (
	"errors"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

type hidInfo struct {
	path                   string
	vid, pid               uint16
	usagePage, usage       uint16
	inLen, outLen, featLen uint16
	product                string
}

type SP_DEVICE_INTERFACE_DATA struct {
	CbSize             uint32
	InterfaceClassGuid GUID
	Flags              uint32
	Reserved           uintptr
}

type hiddAttributes struct {
	Size          uint32
	VendorID      uint16
	ProductID     uint16
	VersionNumber uint16
}

type overlapped struct {
	Internal     uintptr
	InternalHigh uintptr
	Offset       uint32
	OffsetHigh   uint32
	HEvent       uintptr
}

const (
	GENERIC_READ         = 0x80000000
	GENERIC_WRITE        = 0x40000000
	FILE_SHARE_RW        = 0x3
	OPEN_EXISTING        = 3
	FILE_FLAG_OVERLAPPED = 0x40000000
	ERROR_IO_PENDING     = 997
	WAIT_OBJECT_0        = 0
)

func openHID(path string, access uintptr) uintptr {
	h, _, _ := pCreateFileW.Call(u16p(path), access, FILE_SHARE_RW, 0, OPEN_EXISTING, FILE_FLAG_OVERLAPPED, 0)
	if h == INVALID_HANDLE {
		return 0
	}
	return h
}

// enumHID lists every HID top-level collection with its caps.
func enumHID() []hidInfo {
	var g GUID
	pHidD_GetHidGuid.Call(uintptr(unsafe.Pointer(&g)))
	set, _, _ := pSetupDiGetClassDevsW.Call(uintptr(unsafe.Pointer(&g)), 0, 0, DIGCF_PRESENT|DIGCF_DEVICEINTERFACE)
	if set == INVALID_HANDLE || set == 0 {
		return nil
	}
	defer pSetupDiDestroyDeviceInfoList.Call(set)

	var out []hidInfo
	for i := 0; i < 1000; i++ {
		ifd := SP_DEVICE_INTERFACE_DATA{CbSize: uint32(unsafe.Sizeof(SP_DEVICE_INTERFACE_DATA{}))}
		r, _, _ := pSetupDiEnumDeviceInterfaces.Call(set, 0, uintptr(unsafe.Pointer(&g)), uintptr(i), uintptr(unsafe.Pointer(&ifd)))
		if r == 0 {
			break
		}
		var req uint32
		pSetupDiGetDeviceInterfaceDetailW.Call(set, uintptr(unsafe.Pointer(&ifd)), 0, 0, uintptr(unsafe.Pointer(&req)), 0)
		if req < 8 || req > 4096 {
			continue
		}
		buf := make([]byte, req+4)
		*(*uint32)(unsafe.Pointer(&buf[0])) = 8 // sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_W) on x64
		r, _, _ = pSetupDiGetDeviceInterfaceDetailW.Call(set, uintptr(unsafe.Pointer(&ifd)), uintptr(unsafe.Pointer(&buf[0])), uintptr(req), 0, 0)
		if r == 0 {
			continue
		}
		path := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&buf[4])), (len(buf)-4)/2))

		h := openHID(path, 0)
		if h == 0 {
			continue
		}
		info := hidInfo{path: path}
		attr := hiddAttributes{Size: uint32(unsafe.Sizeof(hiddAttributes{}))}
		if r, _, _ := pHidD_GetAttributes.Call(h, uintptr(unsafe.Pointer(&attr))); r != 0 {
			info.vid, info.pid = attr.VendorID, attr.ProductID
		}
		var pp uintptr
		if r, _, _ := pHidD_GetPreparsedData.Call(h, uintptr(unsafe.Pointer(&pp))); r != 0 {
			var caps [64]byte
			st, _, _ := pHidP_GetCaps.Call(pp, uintptr(unsafe.Pointer(&caps[0])))
			if uint32(st) == 0x00110000 {
				le := func(o int) uint16 { return uint16(caps[o]) | uint16(caps[o+1])<<8 }
				info.usage, info.usagePage = le(0), le(2)
				info.inLen, info.outLen, info.featLen = le(4), le(6), le(8)
			}
			pHidD_FreePreparsedData.Call(pp)
		}
		{
			var name [128]uint16
			if r, _, _ := pHidD_GetProductString.Call(h, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)*2)); r != 0 {
				info.product = strings.TrimSpace(syscall.UTF16ToString(name[:]))
			}
		}
		pCloseHandle.Call(h)
		out = append(out, info)
	}
	return out
}

// hidConn: overlapped read/write on one HID collection.
type hidConn struct {
	h        uintptr
	rev, wev uintptr
	rov, wov *overlapped
	rbuf     []byte
	wbuf     []byte
}

var errTimeout = errors.New("timeout")

func openConn(path string, inLen int) *hidConn {
	h := openHID(path, GENERIC_READ|GENERIC_WRITE)
	if h == 0 {
		return nil
	}
	rev, _, _ := pCreateEventW.Call(0, 1, 0, 0)
	wev, _, _ := pCreateEventW.Call(0, 1, 0, 0)
	if inLen < 64 {
		inLen = 64
	}
	return &hidConn{h: h, rev: rev, wev: wev, rov: &overlapped{}, wov: &overlapped{}, rbuf: make([]byte, inLen), wbuf: make([]byte, 512)}
}

func (c *hidConn) Close() {
	pCloseHandle.Call(c.h)
	pCloseHandle.Call(c.rev)
	pCloseHandle.Call(c.wev)
}

func (c *hidConn) write(b []byte) error {
	n := copy(c.wbuf, b)
	*c.wov = overlapped{HEvent: c.wev}
	pResetEvent.Call(c.wev)
	var done uint32
	r, _, e := pWriteFile.Call(c.h, uintptr(unsafe.Pointer(&c.wbuf[0])), uintptr(n), uintptr(unsafe.Pointer(&done)), uintptr(unsafe.Pointer(c.wov)))
	if r == 0 {
		if e != syscall.Errno(ERROR_IO_PENDING) {
			return e
		}
		w, _, _ := pWaitForSingleObject.Call(c.wev, 1000)
		if w != WAIT_OBJECT_0 {
			pCancelIoEx.Call(c.h, uintptr(unsafe.Pointer(c.wov)))
			pGetOverlappedResult.Call(c.h, uintptr(unsafe.Pointer(c.wov)), uintptr(unsafe.Pointer(&done)), 1)
			return errTimeout
		}
		r, _, e = pGetOverlappedResult.Call(c.h, uintptr(unsafe.Pointer(c.wov)), uintptr(unsafe.Pointer(&done)), 0)
		if r == 0 {
			return e
		}
	}
	return nil
}

func (c *hidConn) read(timeout time.Duration) ([]byte, error) {
	if timeout <= 0 {
		return nil, errTimeout
	}
	*c.rov = overlapped{HEvent: c.rev}
	pResetEvent.Call(c.rev)
	var n uint32
	r, _, e := pReadFile.Call(c.h, uintptr(unsafe.Pointer(&c.rbuf[0])), uintptr(len(c.rbuf)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(c.rov)))
	if r == 0 {
		if e != syscall.Errno(ERROR_IO_PENDING) {
			return nil, e
		}
		w, _, _ := pWaitForSingleObject.Call(c.rev, uintptr(timeout/time.Millisecond))
		if w != WAIT_OBJECT_0 {
			pCancelIoEx.Call(c.h, uintptr(unsafe.Pointer(c.rov)))
			pGetOverlappedResult.Call(c.h, uintptr(unsafe.Pointer(c.rov)), uintptr(unsafe.Pointer(&n)), 1)
			return nil, errTimeout
		}
		r, _, e = pGetOverlappedResult.Call(c.h, uintptr(unsafe.Pointer(c.rov)), uintptr(unsafe.Pointer(&n)), 0)
		if r == 0 {
			return nil, e
		}
	}
	out := make([]byte, n)
	copy(out, c.rbuf[:n])
	return out, nil
}
