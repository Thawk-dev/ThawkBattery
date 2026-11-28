//go:build windows

package main

import (
	"fmt"
	"strings"
	"time"

	"thawkbattery/gfx"
)

// ATK / VXE / VGN mice (ATK A9 series etc.). Two receiver families:
//
// Compx receivers: vendor collection usage page 0xFF02/0xFF04, usage 0x0002,
// 17-byte report id 0x08: [08 04 00*14 CHK], CHK = 0x55 - sum(bytes 0..15).
// Reply 08 04 .. : level in byte 6, charging/cable flag in byte 7, mV (BE) in bytes 8-9.
//
// Nordic receivers (e.g. 373B:1216): usage page 0xFF05, 64-byte reports,
// request 08 7D 72 02 00 01 07 01 00.., reply valid if r[1]==0x72 && r[5]==0x07, level = r[7].

var atkVIDs = map[uint16]bool{0x373B: true, 0x3554: true, 0x3770: true} // ATK/VXE/VGN/Pulsar, Hitscan

// atkKnownName: the model name reported over the cable (persisted in settings).
// Only touched while the scanner lock is held, or before the first scan.
var atkKnownName string

func atkName(product string) string {
	p := strings.TrimSpace(product)
	lp := strings.ToLower(p)
	if p == "" || strings.Contains(lp, "dongle") || strings.Contains(lp, "receiver") ||
		strings.Contains(lp, "nano") || strings.HasPrefix(lp, "wireless") || strings.HasPrefix(lp, "2.4g") ||
		strings.Contains(lp, "usb") || strings.Contains(lp, "8k") || strings.Contains(lp, "gem") {
		return "ATK Mouse"
	}
	if !strings.HasPrefix(lp, "atk") && !strings.HasPrefix(lp, "vxe") && !strings.HasPrefix(lp, "vgn") {
		p = "ATK " + p
	}
	return p
}

// ---------- COMPX (16-byte EEPROM frames, usage page 0xFF02/0xFF04) ----------

// compxFrame builds [08 cmd 00 addrHi addrLo len payload(10) chk] padded to outLen.
// chk = 0x55 - (0x08 + sum(bytes 1..15)), i.e. the report id is part of the sum.
func compxFrame(outLen int, cmd byte, addr uint16, n byte, payload []byte) []byte {
	if outLen < 17 {
		outLen = 17
	}
	f := make([]byte, outLen)
	f[0], f[1], f[3], f[4], f[5] = 0x08, cmd, byte(addr>>8), byte(addr), n
	copy(f[6:16], payload)
	sum := 0
	for _, b := range f[:16] {
		sum += int(b)
	}
	f[16] = byte(0x55 - sum)
	return f
}

// compxXfer sends a frame and waits for the reply echoing cmd (and addr if addrCheck).
func compxXfer(c *hidConn, f []byte, addrCheck bool) []byte {
	for try := 0; try < 2; try++ {
		if err := c.write(f); err != nil {
			dlog("  atk/compx write failed: %v", err)
			return nil
		}
		deadline := time.Now().Add(700 * time.Millisecond)
		for {
			r, err := c.read(time.Until(deadline))
			if err != nil {
				dlog("  atk/compx read: %v", err)
				break
			}
			dlog("  atk/compx rx % X", head(r, 17))
			if len(r) < 17 || r[0] != 0x08 || r[1] != f[1] {
				continue
			}
			if addrCheck && (r[3] != f[3] || r[4] != f[4]) {
				continue
			}
			return r
		}
	}
	return nil
}

func atkCompx(c *hidConn, info hidInfo) (pct int, charging bool, mv int, ok bool) {
	r := compxXfer(c, compxFrame(int(info.outLen), 0x04, 0, 0, nil), false)
	if r == nil {
		return 0, false, 0, false
	}
	mv = int(r[8])<<8 | int(r[9])
	if mv == 0 || r[6] > 100 { // mouse asleep / off
		return 0, false, 0, false
	}
	return int(r[6]), r[7] != 0, mv, true
}

// ---------- BITMOUSE (63-byte frames, usage page 0xFF05) ----------
// out: [08][chk][72][paramLen][sn=0][target][cmd][cmdLen][payload..], chk = sum(bytes 2..63)
// in:  [08][72][paramLen][sn][target][cmd][cmdLen][payload..]  (no checksum byte)
// target: 1 = mouse behind the receiver, 0 = device itself (cable).

func bmFrame(outLen int, target, cmd, paramLen, cmdLen byte, payload []byte) []byte {
	if outLen < 64 {
		outLen = 64
	}
	f := make([]byte, outLen)
	f[0], f[2], f[3], f[5], f[6], f[7] = 0x08, 0x72, paramLen, target, cmd, cmdLen
	copy(f[8:], payload)
	sum := 0
	for _, b := range f[2:64] {
		sum += int(b)
	}
	f[1] = byte(sum)
	return f
}

func bmXfer(c *hidConn, f []byte) []byte {
	for try := 0; try < 2; try++ {
		if err := c.write(f); err != nil {
			dlog("  atk/bitmouse write failed: %v", err)
			return nil
		}
		deadline := time.Now().Add(700 * time.Millisecond)
		for {
			r, err := c.read(time.Until(deadline))
			if err != nil {
				dlog("  atk/bitmouse read: %v", err)
				break
			}
			dlog("  atk/bitmouse rx % X", head(r, 20))
			if len(r) < 8 || r[0] != 0x08 || (r[1] != 0x72 && r[1] != 0x73) || r[5] != f[6] {
				continue
			}
			if r[2] == 0xFF { // error reply
				return nil
			}
			return r
		}
	}
	return nil
}

// atkNordic reads the battery over the BITMOUSE protocol; returns the target that answered.
func atkNordic(c *hidConn, info hidInfo) (pct int, charging bool, target byte, ok bool) {
	for _, t := range []byte{1, 0} {
		r := bmXfer(c, bmFrame(int(info.outLen), t, 0x07, 2, 1, nil))
		if r == nil || r[7] > 100 {
			continue
		}
		pct, target = int(r[7]), t
		if cr := bmXfer(c, bmFrame(int(info.outLen), t, 0x0F, 2, 1, nil)); cr != nil {
			charging = cr[7] == 1 || cr[7] == 2
		}
		return pct, charging, target, true
	}
	return 0, false, 0, false
}

// ---------- scan & settings ----------

func scanATK(hids []hidInfo) []Device {
	var out []Device
	done := map[string]bool{}
	for _, info := range hids {
		if !atkVIDs[info.vid] {
			continue
		}
		key := fmt.Sprintf("atk:%04X:%04X", info.vid, info.pid)
		if done[key] {
			continue
		}
		compx := (info.usagePage == 0xFF02 || info.usagePage == 0xFF04) && info.usage == 0x0002 && info.outLen >= 17 && info.outLen <= 33
		nordic := info.usagePage == 0xFF05 && info.outLen >= 8
		if !compx && !nordic {
			continue
		}
		dlog("ATK collection %04X:%04X up=%04X u=%04X in=%d out=%d feat=%d %q", info.vid, info.pid, info.usagePage, info.usage, info.inLen, info.outLen, info.featLen, info.product)
		c := openConn(info.path, int(info.inLen))
		if c == nil {
			dlog("  open failed")
			continue
		}
		var pct int
		var charging, ok bool
		var target byte
		mv := 0
		proto := "compx"
		if compx {
			pct, charging, mv, ok = atkCompx(c, info)
		} else {
			proto = "bitmouse"
			pct, charging, target, ok = atkNordic(c, info)
		}
		c.Close()
		if !ok {
			continue
		}
		if proto == "bitmouse" {
			dlog("  -> %s battery=%d charging=%v target=%d", proto, pct, charging, target)
		} else {
			dlog("  -> %s battery=%d charging=%v voltage=%dmV", proto, pct, charging, mv)
		}
		done[key] = true
		name := atkName(info.product)
		if info.vid == 0x3770 {
			name, _ = productName(info, "Hitscan", gfx.KindMouse)
		} else if name == "ATK Mouse" && atkKnownName != "" {
			name = atkKnownName // dongle has a generic name; use the model seen over cable
		} else if name != "ATK Mouse" {
			atkKnownName = name
		}
		kind, known := guessKind(name)
		if !known {
			kind = gfx.KindMouse
		}
		// one stable key per device type: the same mouse shows up as a different
		// USB device on the cable and on the dongle
		registerFast(key, fastTarget{proto: proto, info: info, target: target, charging: charging})
		out = append(out, Device{
			Key: "atk:" + kindID[kind], Name: name, Kind: kind, Percent: pct, Charging: charging,
			Connected: true, Source: "ATK", MV: mv,
		})
	}
	return out
}
