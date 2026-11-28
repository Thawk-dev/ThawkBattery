//go:build windows

package main

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"thawkbattery/gfx"
)

// Razer wireless mice/keyboards: 90-byte feature report protocol
// (command class 0x07: 0x80 = battery level, 0x84 = charging status).

func razerQuery(h uintptr, tid, class, cmd byte) ([]byte, bool) {
	var req [91]byte // [0] = report id
	req[2] = tid
	req[6] = 0x02 // data size
	req[7] = class
	req[8] = cmd
	var crc byte
	for i := 3; i < 89; i++ {
		crc ^= req[i]
	}
	req[89] = crc
	if r, _, _ := pHidD_SetFeature.Call(h, uintptr(unsafe.Pointer(&req[0])), 91); r == 0 {
		return nil, false
	}
	for try := 0; try < 4; try++ {
		time.Sleep(time.Duration(40+try*60) * time.Millisecond)
		var resp [91]byte
		if r, _, _ := pHidD_GetFeature.Call(h, uintptr(unsafe.Pointer(&resp[0])), 91); r == 0 {
			return nil, false
		}
		switch resp[1] {
		case 0x01: // busy
			continue
		case 0x02: // ok
			if resp[7] == class && resp[8] == cmd {
				return resp[9:89], true
			}
			return nil, false
		default:
			return nil, false
		}
	}
	return nil, false
}

func scanRazer(hids []hidInfo) []Device {
	var out []Device
	done := map[uint16]bool{}
	for _, info := range hids {
		if info.vid != 0x1532 || info.featLen != 91 || done[info.pid] {
			continue
		}
		h := openHID(info.path, 0) // feature reports work with a zero-access handle
		if h == 0 {
			h = openHID(info.path, GENERIC_READ|GENERIC_WRITE)
		}
		if h == 0 {
			continue
		}
		var args []byte
		var tid byte
		for _, t := range []byte{0x1F, 0x3F, 0x9F, 0xFF} {
			if a, ok := razerQuery(h, t, 0x07, 0x80); ok {
				args, tid = a, t
				break
			}
		}
		if args == nil {
			pCloseHandle.Call(h)
			continue
		}
		done[info.pid] = true
		pct := int(args[1]) * 100 / 255
		charging := false
		if a, ok := razerQuery(h, tid, 0x07, 0x84); ok {
			charging = a[1] == 1
		}
		pCloseHandle.Call(h)
		if pct == 0 && !charging { // mouse off / asleep
			continue
		}
		name := info.product
		for _, s := range []string{" Dongle", " (Wireless)", " (Wired)", " Receiver"} {
			name = strings.TrimSuffix(name, s)
		}
		if name == "" {
			name = fmt.Sprintf("Razer cihaz %04X", info.pid)
		}
		if !strings.HasPrefix(strings.ToLower(name), "razer") {
			name = "Razer " + name
		}
		kind, ok := guessKind(name)
		if !ok {
			switch {
			case info.usagePage == 1 && info.usage == 2:
				kind = gfx.KindMouse
			case info.usagePage == 1 && info.usage == 6:
				kind = gfx.KindKeyboard
			}
		}
		out = append(out, Device{
			Key: fmt.Sprintf("rz:%04X", info.pid), Name: name, Kind: kind,
			Percent: pct, Charging: charging, Connected: true, Source: "Razer",
		})
	}
	return out
}
