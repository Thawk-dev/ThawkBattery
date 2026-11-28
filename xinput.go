//go:build windows

package main

import (
	"fmt"
	"unsafe"

	"thawkbattery/gfx"
)

// Xbox controllers via XInput (battery is reported as 4 levels).
func scanXInput() []Device {
	if pXInputGetBatteryInformation.Find() != nil {
		return nil
	}
	levels := []int{5, 30, 65, 100}
	var out []Device
	for i := 0; i < 4; i++ {
		var bi [2]byte // BatteryType, BatteryLevel
		r, _, _ := pXInputGetBatteryInformation.Call(uintptr(i), 0, uintptr(unsafe.Pointer(&bi[0])))
		if r != 0 {
			continue
		}
		typ, lvl := bi[0], bi[1]
		if typ == 0 || typ == 1 || lvl > 3 { // disconnected / wired
			continue
		}
		out = append(out, Device{
			Key: fmt.Sprintf("xi:%d", i), Name: Lf("Xbox Kontrolcü %d", i+1), Kind: gfx.KindGamepad,
			Percent: levels[lvl], Approx: true, Connected: true, Source: "Xbox",
		})
	}
	return out
}
