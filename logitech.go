//go:build windows

package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"thawkbattery/gfx"
)

// Logitech HID++ 2.0 (Lightspeed / Unifying / Bolt receivers and direct devices).

const hidppSW = 0x0A

var errHidpp = errors.New("hid++ error")

type hidpp struct {
	c *hidConn
}

func (p *hidpp) request(idx, feat, fn byte, params ...byte) ([]byte, error) {
	msg := make([]byte, 20)
	msg[0], msg[1], msg[2], msg[3] = 0x11, idx, feat, fn<<4|hidppSW
	copy(msg[4:], params)
	if err := p.c.write(msg); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(300 * time.Millisecond)
	for {
		r, err := p.c.read(time.Until(deadline))
		if err != nil {
			return nil, err
		}
		if len(r) < 7 || r[1] != idx || (r[0] != 0x11 && r[0] != 0x10) {
			continue
		}
		if (r[2] == 0xFF || r[2] == 0x8F) && r[3] == feat && r[4] == msg[3] {
			return nil, errHidpp
		}
		if r[2] == feat && r[3] == msg[3] {
			return r[4:], nil
		}
	}
}

func (p *hidpp) feature(idx byte, id uint16) byte {
	r, err := p.request(idx, 0x00, 0, byte(id>>8), byte(id))
	if err != nil || len(r) < 1 {
		return 0
	}
	return r[0]
}

// Approximate Li-ion voltage curve (mV -> %).
var voltCurve = [][2]int{{4186, 100}, {4067, 90}, {3989, 80}, {3922, 70}, {3859, 60}, {3811, 50},
	{3778, 40}, {3751, 30}, {3717, 20}, {3671, 10}, {3646, 5}, {3579, 2}, {3500, 0}}

func voltToPct(mv int) int {
	if mv >= voltCurve[0][0] {
		return 100
	}
	for i := 1; i < len(voltCurve); i++ {
		hi, lo := voltCurve[i-1], voltCurve[i]
		if mv >= lo[0] {
			return lo[1] + (mv-lo[0])*(hi[1]-lo[1])/(hi[0]-lo[0])
		}
	}
	return 0
}

func logiKind(t byte) gfx.Kind {
	switch t {
	case 0, 2:
		return gfx.KindKeyboard
	case 3, 4, 5:
		return gfx.KindMouse
	case 8, 15:
		return gfx.KindHeadset
	case 10, 11, 12, 17:
		return gfx.KindGamepad
	}
	return gfx.KindOther
}

func (p *hidpp) probe(idx byte) (Device, bool) {
	// ping: protocol version (HID++ 2.0+ only)
	r, err := p.request(idx, 0x00, 1, 0, 0, 0xAA)
	if err != nil || len(r) < 1 || r[0] < 2 {
		return Device{}, false
	}
	d := Device{Percent: -1, Connected: true, Source: "Logitech", Kind: gfx.KindOther}

	if fi := p.feature(idx, 0x1004); fi != 0 { // UNIFIED_BATTERY
		if r, err := p.request(idx, fi, 1); err == nil && len(r) >= 3 {
			d.Percent = int(r[0])
			if d.Percent == 0 && r[1] != 0 {
				d.Approx = true
				switch {
				case r[1]&8 != 0:
					d.Percent = 100
				case r[1]&4 != 0:
					d.Percent = 60
				case r[1]&2 != 0:
					d.Percent = 20
				default:
					d.Percent = 5
				}
			}
			d.Charging = r[2] == 1 || r[2] == 2
			d.Full = r[2] == 3
		}
	}
	if d.Percent < 0 {
		if fi := p.feature(idx, 0x1000); fi != 0 { // BATTERY_STATUS
			if r, err := p.request(idx, fi, 0); err == nil && len(r) >= 3 {
				d.Percent = int(r[0])
				d.Charging = r[2] == 1 || r[2] == 2 || r[2] == 4
				d.Full = r[2] == 3
			}
		}
	}
	if d.Percent < 0 {
		if fi := p.feature(idx, 0x1001); fi != 0 { // BATTERY_VOLTAGE
			if r, err := p.request(idx, fi, 0); err == nil && len(r) >= 3 {
				d.Percent = voltToPct(int(r[0])<<8 | int(r[1]))
				d.Charging = r[2]&0x80 != 0
				d.Approx = true
			}
		}
	}
	if d.Percent < 0 {
		return Device{}, false
	}
	if d.Percent > 100 {
		d.Percent = 100
	}
	if d.Full {
		d.Percent = 100
	}

	if fi := p.feature(idx, 0x0005); fi != 0 { // DEVICE_NAME_TYPE
		if r, err := p.request(idx, fi, 0); err == nil && len(r) >= 1 {
			n := int(r[0])
			var sb strings.Builder
			for sb.Len() < n && sb.Len() < 64 {
				r, err := p.request(idx, fi, 1, byte(sb.Len()))
				if err != nil || len(r) == 0 {
					break
				}
				take := n - sb.Len()
				if take > len(r) {
					take = len(r)
				}
				chunk := strings.TrimRight(string(r[:take]), "\x00")
				if chunk == "" {
					break
				}
				sb.WriteString(chunk)
			}
			d.Name = strings.TrimSpace(sb.String())
		}
		if r, err := p.request(idx, fi, 2); err == nil && len(r) >= 1 {
			d.Kind = logiKind(r[0])
		}
	}
	return d, true
}

func scanLogitech(hids []hidInfo) []Device {
	var out []Device
	for _, h := range hids {
		if h.vid != 0x046D || h.inLen != 20 {
			continue
		}
		if !((h.usagePage == 0xFF00 && h.usage == 0x0002) || h.usagePage == 0xFF43) {
			continue
		}
		c := openConn(h.path, int(h.inLen))
		if c == nil {
			continue
		}
		p := &hidpp{c: c}
		if d, ok := p.probe(0xFF); ok { // directly connected device (cable / BT)
			finishLogi(&d, h, 0xFF)
			out = append(out, d)
		} else {
			for idx := byte(1); idx <= 6; idx++ { // receiver slots
				if d, ok := p.probe(idx); ok {
					finishLogi(&d, h, idx)
					out = append(out, d)
				}
			}
		}
		c.Close()
	}
	return out
}

func finishLogi(d *Device, h hidInfo, idx byte) {
	if d.Name == "" {
		d.Name = h.product
		if d.Name == "" {
			d.Name = fmt.Sprintf("Logitech cihaz %04X", h.pid)
		}
	}
	if !strings.HasPrefix(strings.ToLower(d.Name), "logitech") && !strings.HasPrefix(strings.ToUpper(d.Name), "G") &&
		!strings.HasPrefix(strings.ToUpper(d.Name), "PRO") && !strings.HasPrefix(strings.ToUpper(d.Name), "MX") {
		d.Name = "Logitech " + d.Name
	}
	if d.Kind == gfx.KindOther {
		if k, ok := guessKind(d.Name); ok {
			d.Kind = k
		}
	}
	d.Key = fmt.Sprintf("lg:%04X:%02X:%s", h.pid, idx, normName(d.Name))
}
