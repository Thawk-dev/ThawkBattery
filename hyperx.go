//go:build windows

package main

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"thawkbattery/gfx"
)

// HyperX Cloud III Wireless (HP VID 03F0, dongle PID 05B7 / 0C9D).
// Vendor collection on usage page 0xFF13, report id 0x66:
//   66 89 00..  -> 66 89|0D s1 s2 LEVEL ..   (level valid only if s1|s2 != 0)
//   66 8A 00..  -> 66 8A|0C STATE ..         (0 = not charging, 1 = charging, 2 = full)

var hyperxPIDs = map[uint16]string{
	0x05B7: "HyperX Cloud III Wireless",
	0x0C9D: "HyperX Cloud III Wireless",
}

func hyperxSend(c *hidConn, info hidInfo, cmd byte) bool {
	n := int(info.outLen)
	if n == 0 {
		n = 62
	}
	pkt := make([]byte, n)
	pkt[0], pkt[1] = 0x66, cmd
	if err := c.write(pkt); err == nil {
		dlog("  hyperx write %02X ok (%d bytes)", cmd, n)
		return true
	} else {
		dlog("  hyperx write %02X failed: %v -> trying feature report", cmd, err)
	}
	fn := int(info.featLen)
	if fn == 0 {
		fn = 62
	}
	f := make([]byte, fn)
	f[0], f[1] = 0x66, cmd
	r, _, e := pHidD_SetFeature.Call(c.h, uintptr(unsafe.Pointer(&f[0])), uintptr(fn))
	dlog("  hyperx feature %02X -> %v %v", cmd, r != 0, e)
	return r != 0
}

func hyperxWait(c *hidConn, valid func([]byte) bool, want ...byte) []byte {
	deadline := time.Now().Add(1200 * time.Millisecond)
	for {
		r, err := c.read(time.Until(deadline))
		if err != nil {
			dlog("  hyperx read: %v", err)
			return nil
		}
		dlog("  hyperx rx % X", head(r, 12))
		if len(r) < 5 || r[0] != 0x66 {
			continue
		}
		for _, w := range want {
			if r[1] == w && valid(r) {
				return r
			}
		}
	}
}

func scanHyperX(hids []hidInfo) []Device {
	var out []Device
	done := map[uint16]bool{}
	for _, info := range hids {
		name, ok := hyperxPIDs[info.pid]
		if info.vid != 0x03F0 || !ok || info.usagePage != 0xFF13 || done[info.pid] {
			continue
		}
		dlog("HyperX collection %04X:%04X up=%04X u=%04X in=%d out=%d feat=%d", info.vid, info.pid, info.usagePage, info.usage, info.inLen, info.outLen, info.featLen)
		c := openConn(info.path, int(info.inLen))
		if c == nil {
			dlog("  open failed")
			continue
		}
		pct := -1
		if hyperxSend(c, info, 0x89) {
			// an all-zero state means "no reading yet": keep listening until a real one arrives
			ok := func(r []byte) bool { return (r[2] != 0 || r[3] != 0) && r[4] <= 100 }
			if r := hyperxWait(c, ok, 0x89, 0x0D); r != nil {
				pct = int(r[4])
			}
		}
		charging, full := false, false
		if pct >= 0 && hyperxSend(c, info, 0x8A) {
			ok := func(r []byte) bool { return r[2] <= 2 }
			if r := hyperxWait(c, ok, 0x8A, 0x0C); r != nil {
				charging = r[2] == 1
				full = r[2] == 2
			}
		}
		c.Close()
		if pct < 0 {
			continue // headset off / not paired
		}
		done[info.pid] = true
		if p := strings.TrimSpace(info.product); p != "" && strings.Contains(strings.ToLower(p), "cloud") {
			name = p
		}
		if full {
			pct = 100
		}
		registerFast(fmt.Sprintf("hx:%04X", info.pid), fastTarget{proto: "hyperx", info: info, charging: charging})
		out = append(out, Device{
			Key: fmt.Sprintf("hx:%04X", info.pid), Name: name, Kind: gfx.KindHeadset,
			Percent: pct, Charging: charging, Full: full, Connected: true, Source: "HyperX",
		})
	}
	return out
}

func head(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}
