//go:build windows

package main

import (
	"fmt"
	"strings"
	"unsafe"

	"thawkbattery/gfx"
)

// Generic fallback: many wireless mice/keyboards describe their battery with
// the standard HID usage "Battery Strength" (Generic Device Controls 0x06,
// usage 0x20). It is read with GetFeature / GetInputReport - read-only, works
// for any brand. If the product name is unknown the device shows as e.g.
// "Mouse %62".

var (
	pHidP_GetValueCaps    = hidDLL.NewProc("HidP_GetValueCaps")
	pHidP_GetUsageValue   = hidDLL.NewProc("HidP_GetUsageValue")
	pHidD_GetInputReport  = hidDLL.NewProc("HidD_GetInputReport")
	pHidD_GetSerialNumber = hidDLL.NewProc("HidD_GetSerialNumberString")
)

const (
	hidpInput   = 0
	hidpFeature = 2
)

type valueCap struct {
	reportID   byte
	linkColl   uint16
	usagePage  uint16
	usage      uint16
	logMin     int32
	logMax     int32
	reportType int
}

// batteryCaps returns the Battery Strength value caps of a collection.
func batteryCaps(pp uintptr) []valueCap {
	var out []valueCap
	for _, rt := range []int{hidpFeature, hidpInput} {
		buf := make([]byte, 72*64)
		n := uint16(64)
		st, _, _ := pHidP_GetValueCaps.Call(uintptr(rt), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)), pp)
		if uint32(st) != 0x00110000 {
			continue
		}
		for i := 0; i < int(n); i++ {
			c := buf[i*72 : (i+1)*72]
			le16 := func(o int) uint16 { return uint16(c[o]) | uint16(c[o+1])<<8 }
			le32 := func(o int) int32 {
				return int32(uint32(c[o]) | uint32(c[o+1])<<8 | uint32(c[o+2])<<16 | uint32(c[o+3])<<24)
			}
			up := le16(0)
			isRange := c[12] != 0
			umin, umax := le16(56), le16(58)
			if !isRange {
				umax = umin
			}
			if up != 0x06 || 0x20 < umin || 0x20 > umax {
				continue
			}
			out = append(out, valueCap{reportID: c[2], linkColl: le16(6), usagePage: up, usage: 0x20,
				logMin: le32(40), logMax: le32(44), reportType: rt})
		}
	}
	return out
}

func readBatteryCap(h, pp uintptr, info hidInfo, vc valueCap) (int, bool) {
	n := int(info.featLen)
	get := pHidD_GetFeature
	if vc.reportType == hidpInput {
		n, get = int(info.inLen), pHidD_GetInputReport
	}
	if n <= 0 {
		return 0, false
	}
	buf := make([]byte, n)
	buf[0] = vc.reportID
	if r, _, _ := get.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(n)); r == 0 {
		return 0, false
	}
	var v uint32
	st, _, _ := pHidP_GetUsageValue.Call(uintptr(vc.reportType), uintptr(vc.usagePage), uintptr(vc.linkColl), uintptr(vc.usage),
		uintptr(unsafe.Pointer(&v)), pp, uintptr(unsafe.Pointer(&buf[0])), uintptr(n))
	if uint32(st) != 0x00110000 {
		return 0, false
	}
	val := int32(v)
	lo, hi := vc.logMin, vc.logMax
	if hi <= lo {
		lo, hi = 0, 100
	}
	if val < lo || val > hi {
		return 0, false
	}
	pct := int((val - lo) * 100 / (hi - lo))
	return pct, true
}

// vendors that have their own protocol above
var handledVIDs = map[uint16]bool{0x046D: true, 0x1532: true, 0x03F0: true, 0x373B: true, 0x3554: true, 0x3770: true}

func scanHIDBattery(hids []hidInfo) []Device {
	var out []Device
	done := map[string]bool{}
	for _, info := range hids {
		key := fmt.Sprintf("hid:%04X:%04X", info.vid, info.pid)
		if done[key] || info.vid == 0 || handledVIDs[info.vid] {
			continue
		}
		h := openHID(info.path, 0)
		if h == 0 {
			continue
		}
		var pp uintptr
		if r, _, _ := pHidD_GetPreparsedData.Call(h, uintptr(unsafe.Pointer(&pp))); r == 0 {
			pCloseHandle.Call(h)
			continue
		}
		caps := batteryCaps(pp)
		pct, ok := 0, false
		if len(caps) > 0 {
			dlog("HID battery caps on %04X:%04X up=%04X u=%04X: %d", info.vid, info.pid, info.usagePage, info.usage, len(caps))
			for _, vc := range caps {
				if pct, ok = readBatteryCap(h, pp, info, vc); ok {
					break
				}
				// input reports may need read access
				if vc.reportType == hidpInput {
					if h2 := openHID(info.path, GENERIC_READ); h2 != 0 {
						pct, ok = readBatteryCap(h2, pp, info, vc)
						pCloseHandle.Call(h2)
						if ok {
							break
						}
					}
				}
			}
		}
		pHidD_FreePreparsedData.Call(pp)
		pCloseHandle.Call(h)
		if !ok || pct <= 0 {
			continue
		}
		done[key] = true
		fallback := gfx.KindOther
		switch {
		case info.usagePage == 1 && info.usage == 2:
			fallback = gfx.KindMouse
		case info.usagePage == 1 && info.usage == 6:
			fallback = gfx.KindKeyboard
		case info.usagePage == 1 && (info.usage == 4 || info.usage == 5):
			fallback = gfx.KindGamepad
		case info.usagePage == 0x0B || info.usagePage == 0x0C:
			fallback = gfx.KindHeadset
		}
		name, kind := productName(info, "", fallback)
		if kind == gfx.KindOther && fallback == gfx.KindOther && !strings.Contains(strings.ToLower(name), " ") {
			name = Lf("Cihaz %04X", info.pid)
		}
		out = append(out, Device{
			Key: key, Name: name, Kind: kind, Percent: pct, Connected: true, Source: "HID",
		})
	}
	return out
}
