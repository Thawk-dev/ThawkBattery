//go:build windows

package main

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"thawkbattery/gfx"
)

// More wireless mice brands. Every request below is a read-only status query
// documented by open-source projects; nothing is written to the devices.
//
//   ASUS ROG / TUF       out 65: 00 12 07 ..          -> 12 07 .. level@+5 charging@+10
//   LAMZU / WLmouse /    feature: 00 00 02 02 00 83   -> a1 .. 02 02 00 83 CHG LVL
//   G-Wolves             (older G-Wolves: 00 02 8f 01 -> a1 02 8f .. CHG LVL)
//   SteelSeries Rival 3W out: 00 aa 01               -> aa LVL .. CHG
//   SteelSeries Aerox W  out: 00 d2                  -> d2 V (bit7 = charging, 1..21 = 5 % steps)
//   MCHOSE G7            out 65: 00 55 30 a5 0b 2e 01 01 01 -> aa 30 .. LVL@+8 CHG@+9
//   Keychron M5 / 8K     feature b3 06               -> input b4 06 .. LVL@20

func findSeq(r []byte, seq []byte, maxStart int) int {
	for i := 0; i <= maxStart && i+len(seq) <= len(r); i++ {
		ok := true
		for j, b := range seq {
			if r[i+j] != b {
				ok = false
				break
			}
		}
		if ok {
			return i
		}
	}
	return -1
}

// xferOut writes an output report (padded to the collection's length) and
// returns the first reply accepted by match.
func xferOut(c *hidConn, info hidInfo, req []byte, match func([]byte) bool) []byte {
	n := int(info.outLen)
	if n < len(req) {
		n = len(req)
	}
	pkt := make([]byte, n)
	copy(pkt, req)
	for try := 0; try < 2; try++ {
		if err := c.write(pkt); err != nil {
			dlog("  write failed: %v", err)
			return nil
		}
		deadline := time.Now().Add(600 * time.Millisecond)
		for {
			r, err := c.read(time.Until(deadline))
			if err != nil {
				break
			}
			dlog("  rx % X", head(r, 24))
			if match(r) {
				return r
			}
		}
	}
	return nil
}

// featureQuery sends a feature report and reads one back (same report id).
func featureQuery(h uintptr, info hidInfo, req []byte, match func([]byte) bool) []byte {
	n := int(info.featLen)
	if n < len(req) {
		return nil
	}
	pkt := make([]byte, n)
	copy(pkt, req)
	if r, _, _ := pHidD_SetFeature.Call(h, uintptr(unsafe.Pointer(&pkt[0])), uintptr(n)); r == 0 {
		dlog("  set feature failed")
		return nil
	}
	for try := 0; try < 4; try++ {
		time.Sleep(time.Duration(30+try*60) * time.Millisecond)
		resp := make([]byte, n)
		resp[0] = req[0]
		if r, _, _ := pHidD_GetFeature.Call(h, uintptr(unsafe.Pointer(&resp[0])), uintptr(n)); r == 0 {
			continue
		}
		dlog("  feature rx % X", head(resp, 24))
		if match(resp) {
			return resp
		}
	}
	return nil
}

func productName(info hidInfo, brand string, fallback gfx.Kind) (string, gfx.Kind) {
	p := strings.TrimSpace(info.product)
	lp := strings.ToLower(p)
	generic := p == "" || strings.Contains(lp, "receiver") || strings.Contains(lp, "dongle") ||
		strings.HasPrefix(lp, "usb") || strings.HasPrefix(lp, "wireless") || strings.HasPrefix(lp, "2.4g")
	kind, ok := guessKind(p)
	if !ok {
		kind = fallback
	}
	if generic {
		if brand != "" {
			return brand + " " + kindName(kind), kind
		}
		return kindName(kind), kind
	}
	if brand != "" && !strings.HasPrefix(lp, strings.ToLower(brand)) {
		p = brand + " " + p
	}
	return p, kind
}

func vendorCollection(info hidInfo) bool { return info.usagePage >= 0xFF00 }

var steelAerox = map[uint16]bool{0x1838: true, 0x1878: true, 0x1852: true, 0x185C: true, 0x1860: true, 0x1858: true, 0x1874: true}
var steelRival3 = map[uint16]bool{0x1830: true, 0x1872: true}

func scanVendors(hids []hidInfo) []Device {
	var out []Device
	done := map[string]bool{}
	// Only talk to devices that really are mice/keyboards: the same VID:PID must
	// also expose a standard mouse or keyboard collection. (An ASUS AIO cooler or
	// LED controller shares the vendor ID but has no mouse collection.)
	isInput, isMouse := map[uint32]bool{}, map[uint32]bool{}
	for _, h := range hids {
		id := uint32(h.vid)<<16 | uint32(h.pid)
		if h.usagePage == 1 && (h.usage == 2 || h.usage == 6) {
			isInput[id] = true
		}
		if h.usagePage == 1 && h.usage == 2 {
			isMouse[id] = true
		}
	}
	for _, info := range hids {
		key := fmt.Sprintf("v:%04X:%04X", info.vid, info.pid)
		if done[key] || !vendorCollection(info) || !isInput[uint32(info.vid)<<16|uint32(info.pid)] {
			continue
		}
		var pct = -1
		var charging bool
		brand := ""
		kind := gfx.KindMouse

		switch {
		case info.vid == 0x0B05 && info.outLen >= 64 && isMouse[uint32(info.vid)<<16|uint32(info.pid)]: // ASUS ROG / TUF mice
			brand = "ASUS"
			dlog("ASUS collection %04X up=%04X out=%d %q", info.pid, info.usagePage, info.outLen, info.product)
			c := openConn(info.path, int(info.inLen))
			if c == nil {
				continue
			}
			r := xferOut(c, info, []byte{0x00, 0x12, 0x07}, func(r []byte) bool { return findSeq(r, []byte{0x12, 0x07}, 1) >= 0 })
			c.Close()
			if r != nil {
				i := findSeq(r, []byte{0x12, 0x07}, 1)
				if i+10 < len(r) && r[i+5] <= 100 && !(r[i+5] == 0 && r[i+10] == 0) {
					pct, charging = int(r[i+5]), r[i+10] != 0
				}
			}

		case (info.vid == 0x373E || info.vid == 0x36A7 || info.vid == 0x33E4) && info.featLen >= 8: // LAMZU / WLmouse / G-Wolves
			brand = map[uint16]string{0x373E: "LAMZU", 0x36A7: "WLmouse", 0x33E4: "G-Wolves"}[info.vid]
			dlog("%s collection %04X up=%04X feat=%d %q", brand, info.pid, info.usagePage, info.featLen, info.product)
			h := openHID(info.path, 0)
			if h == 0 {
				continue
			}
			seq := []byte{0x02, 0x02, 0x00, 0x83}
			r := featureQuery(h, info, []byte{0x00, 0x00, 0x02, 0x02, 0x00, 0x83}, func(r []byte) bool { return findSeq(r, seq, 4) > 0 })
			if r != nil {
				i := findSeq(r, seq, 4)
				if i+5 < len(r) && r[i+5] <= 100 && r[i+5] > 0 {
					pct, charging = int(r[i+5]), r[i+4] != 0
				}
			} else if info.vid == 0x33E4 { // older G-Wolves
				seq2 := []byte{0xA1, 0x02, 0x8F}
				if r := featureQuery(h, info, []byte{0x00, 0x02, 0x8F, 0x01}, func(r []byte) bool { return findSeq(r, seq2, 2) >= 0 }); r != nil {
					i := findSeq(r, seq2, 2)
					if i+5 < len(r) && r[i+5] <= 100 && r[i+5] > 0 {
						pct, charging = int(r[i+5]), r[i+4] != 0
					}
				}
			}
			pCloseHandle.Call(h)

		case info.vid == 0x1038 && info.usagePage == 0xFFC0 && (steelAerox[info.pid] || steelRival3[info.pid]): // SteelSeries
			brand = "SteelSeries"
			dlog("SteelSeries collection %04X out=%d %q", info.pid, info.outLen, info.product)
			c := openConn(info.path, int(info.inLen))
			if c == nil {
				continue
			}
			if steelAerox[info.pid] {
				r := xferOut(c, info, []byte{0x00, 0xD2}, func(r []byte) bool { return findSeq(r, []byte{0xD2}, 1) >= 0 })
				if r != nil {
					i := findSeq(r, []byte{0xD2}, 1)
					if i+1 < len(r) {
						v := r[i+1]
						lvl := int(v & 0x7F)
						if lvl > 0 {
							if lvl <= 21 {
								lvl = (lvl - 1) * 5
							}
							if lvl <= 100 {
								pct, charging = lvl, v&0x80 != 0
							}
						}
					}
				}
			} else {
				r := xferOut(c, info, []byte{0x00, 0xAA, 0x01}, func(r []byte) bool { return len(r) >= 4 })
				if r != nil {
					if i := findSeq(r, []byte{0xAA}, 1); i >= 0 && i+3 < len(r) {
						if r[i+1] <= 100 {
							pct, charging = int(r[i+1]), r[i+3] == 1
						}
					} else if r[1] <= 100 && r[3] <= 1 {
						pct, charging = int(r[1]), r[3] == 1
					}
				}
			}
			c.Close()

		case info.vid == 0xA8A5 && info.pid == 0x2255 && info.usagePage == 0xFF01: // MCHOSE G7
			brand = "MCHOSE"
			c := openConn(info.path, int(info.inLen))
			if c == nil {
				continue
			}
			r := xferOut(c, info, []byte{0x00, 0x55, 0x30, 0xA5, 0x0B, 0x2E, 0x01, 0x01, 0x01},
				func(r []byte) bool { return findSeq(r, []byte{0xAA, 0x30}, 1) >= 0 })
			c.Close()
			if r != nil {
				i := findSeq(r, []byte{0xAA, 0x30}, 1)
				if i+9 < len(r) && r[i+8] <= 100 {
					pct, charging = int(r[i+8]), r[i+9] == 1
				}
			}

		case info.vid == 0x3434 && (info.pid == 0xD048 || info.pid == 0xD028) && info.featLen >= 2: // Keychron
			brand = "Keychron"
			c := openConn(info.path, int(info.inLen))
			if c == nil {
				continue
			}
			for try := 0; try < 3 && pct < 0; try++ {
				f := make([]byte, info.featLen)
				f[0], f[1] = 0xB3, 0x06
				if r, _, _ := pHidD_SetFeature.Call(c.h, uintptr(unsafe.Pointer(&f[0])), uintptr(len(f))); r == 0 {
					break
				}
				deadline := time.Now().Add(500 * time.Millisecond)
				for {
					r, err := c.read(time.Until(deadline))
					if err != nil {
						break
					}
					if len(r) > 20 && r[0] == 0xB4 && r[1] == 0x06 && r[20] <= 100 {
						pct = int(r[20])
						break
					}
				}
			}
			c.Close()

		default:
			continue
		}

		if pct < 0 {
			continue
		}
		done[key] = true
		name, k := productName(info, brand, kind)
		out = append(out, Device{
			Key: key, Name: name, Kind: k, Percent: pct, Charging: charging,
			Connected: true, Source: brand,
		})
	}
	return out
}
