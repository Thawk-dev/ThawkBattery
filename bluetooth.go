//go:build windows

package main

import (
	"fmt"
	"strings"
	"syscall"
	"unsafe"

	"thawkbattery/gfx"
)

type DEVPROPKEY struct {
	Fmtid GUID
	Pid   uint32
}

type SP_DEVINFO_DATA struct {
	CbSize    uint32
	ClassGuid GUID
	DevInst   uint32
	Reserved  uintptr
}

var (
	// Battery level Windows shows in Settings > Bluetooth & devices.
	devpkeyBTBattery = DEVPROPKEY{GUID{0x104EA319, 0x6EE2, 0x4701, [8]byte{0xBD, 0x47, 0x8D, 0xDB, 0xF4, 0x25, 0xBB, 0xE5}}, 2}
	devpkeyContainer = DEVPROPKEY{GUID{0x8C7ED206, 0x3F8A, 0x4827, [8]byte{0xB3, 0xAB, 0xAE, 0x9E, 0x1F, 0xAE, 0xFC, 0x6C}}, 2}
	devpkeyFriendly  = DEVPROPKEY{GUID{0xA45C254E, 0xDF1C, 0x4EFD, [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}}, 14}
	devpkeyDesc      = DEVPROPKEY{GUID{0xA45C254E, 0xDF1C, 0x4EFD, [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}}, 2}
	devpkeyClass     = DEVPROPKEY{GUID{0xA45C254E, 0xDF1C, 0x4EFD, [8]byte{0x80, 0x20, 0x67, 0xD1, 0x46, 0xA8, 0x50, 0xE0}}, 9}
	devpkeyBTCoD     = DEVPROPKEY{GUID{0x2BD67D8B, 0x8BEB, 0x48D5, [8]byte{0x87, 0xE0, 0x6C, 0xDA, 0x34, 0x28, 0x04, 0x0A}}, 10}
	// Bluetooth "connected" flag (boolean) on Bluetooth-class nodes.
	devpkeyBTConnected = DEVPROPKEY{GUID{0x83DA6326, 0x97A6, 0x4088, [8]byte{0x94, 0x53, 0xA1, 0x92, 0x3F, 0x57, 0x3B, 0x29}}, 15}

	nullContainer = GUID{0, 0, 0, [8]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}}
)

const (
	DIGCF_PRESENT         = 0x2
	DIGCF_ALLCLASSES      = 0x4
	DIGCF_DEVICEINTERFACE = 0x10
)

func devProp(set uintptr, di *SP_DEVINFO_DATA, key *DEVPROPKEY) (uint32, []byte, bool) {
	buf := make([]byte, 512)
	var typ, req uint32
	r, _, _ := pSetupDiGetDevicePropertyW.Call(set, uintptr(unsafe.Pointer(di)), uintptr(unsafe.Pointer(key)),
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&req)), 0)
	if r == 0 {
		return 0, nil, false
	}
	if int(req) < len(buf) {
		buf = buf[:req]
	}
	return typ, buf, true
}

func devPropString(set uintptr, di *SP_DEVINFO_DATA, key *DEVPROPKEY) string {
	typ, b, ok := devProp(set, di, key)
	if !ok || typ != 0x12 || len(b) < 2 { // DEVPROP_TYPE_STRING
		return ""
	}
	w := unsafe.Slice((*uint16)(unsafe.Pointer(&b[0])), len(b)/2)
	return strings.TrimSpace(syscall.UTF16ToString(w))
}

type btContainer struct {
	battery   int
	names     []string
	btName    string
	classes   map[string]bool
	cod       uint32
	hasCod    bool
	connected int // -1 unknown, 0 no, 1 yes
}

func scanBluetooth() []Device {
	set, _, _ := pSetupDiGetClassDevsW.Call(0, 0, 0, DIGCF_ALLCLASSES|DIGCF_PRESENT)
	if set == INVALID_HANDLE || set == 0 {
		return nil
	}
	defer pSetupDiDestroyDeviceInfoList.Call(set)

	conts := map[GUID]*btContainer{}
	for i := 0; i < 5000; i++ {
		di := SP_DEVINFO_DATA{CbSize: uint32(unsafe.Sizeof(SP_DEVINFO_DATA{}))}
		r, _, _ := pSetupDiEnumDeviceInfo.Call(set, uintptr(i), uintptr(unsafe.Pointer(&di)))
		if r == 0 {
			break
		}
		typ, b, ok := devProp(set, &di, &devpkeyContainer)
		if !ok || typ != 0x0D || len(b) < 16 { // DEVPROP_TYPE_GUID
			continue
		}
		cid := *(*GUID)(unsafe.Pointer(&b[0]))
		if cid == nullContainer {
			continue
		}
		c := conts[cid]
		if c == nil {
			c = &btContainer{battery: -1, classes: map[string]bool{}, connected: -1}
			conts[cid] = c
		}
		class := devPropString(set, &di, &devpkeyClass)
		c.classes[strings.ToLower(class)] = true
		name := devPropString(set, &di, &devpkeyFriendly)
		if name == "" {
			name = devPropString(set, &di, &devpkeyDesc)
		}
		if strings.EqualFold(class, "Bluetooth") && name != "" && (c.btName == "" || len(name) < len(c.btName)) {
			c.btName = name
		}
		if t, b, ok := devProp(set, &di, &devpkeyBTBattery); ok && t == 0x03 && len(b) >= 1 { // BYTE
			if int(b[0]) > c.battery {
				c.battery = int(b[0])
			}
			if name != "" {
				c.names = append(c.names, name)
			}
		}
		if t, b, ok := devProp(set, &di, &devpkeyBTCoD); ok && t == 0x07 && len(b) >= 4 { // UINT32
			c.cod = *(*uint32)(unsafe.Pointer(&b[0]))
			c.hasCod = true
		}
		if t, b, ok := devProp(set, &di, &devpkeyBTConnected); ok && t == 0x11 && len(b) >= 1 { // BOOLEAN
			if b[0] != 0 {
				c.connected = 1
			} else if c.connected != 1 {
				c.connected = 0
			}
		}
	}

	var out []Device
	for cid, c := range conts {
		if c.battery < 0 || c.battery > 100 {
			continue
		}
		name := c.btName
		if name == "" {
			for _, n := range c.names {
				if name == "" || len(n) < len(name) {
					name = n
				}
			}
		}
		name = cleanBTName(name)
		if name == "" {
			name = L("Bluetooth cihazı")
		}
		out = append(out, Device{
			Key:       fmt.Sprintf("bt:%08X-%04X", cid.Data1, cid.Data2),
			Name:      name,
			Kind:      btKind(c, name),
			Percent:   c.battery,
			Connected: c.connected != 0,
			Source:    "Bluetooth",
		})
	}
	return out
}

func cleanBTName(n string) string {
	for _, suf := range []string{" Hands-Free AG Audio", " Hands-Free AG", " Hands-Free", " Stereo", " Avrcp Transport", " (Bluetooth)"} {
		n = strings.TrimSuffix(n, suf)
	}
	return strings.TrimSpace(n)
}

func btKind(c *btContainer, name string) gfx.Kind {
	if c.hasCod {
		major := (c.cod >> 8) & 0x1F
		minor := (c.cod >> 2) & 0x3F
		switch major {
		case 0x04:
			return gfx.KindHeadset
		case 0x05:
			switch minor >> 4 {
			case 1:
				return gfx.KindKeyboard
			case 2:
				return gfx.KindMouse
			}
			if minor&0x0F == 1 || minor&0x0F == 2 {
				return gfx.KindGamepad
			}
		}
	}
	if k, ok := guessKind(name); ok {
		return k
	}
	switch {
	case c.classes["audioendpoint"] || c.classes["media"]:
		return gfx.KindHeadset
	case c.classes["mouse"] && !c.classes["keyboard"]:
		return gfx.KindMouse
	case c.classes["keyboard"] && !c.classes["mouse"]:
		return gfx.KindKeyboard
	case c.classes["xnacomposite"] || c.classes["xboxcomposite"]:
		return gfx.KindGamepad
	case c.classes["mouse"]:
		return gfx.KindMouse
	}
	return gfx.KindOther
}
