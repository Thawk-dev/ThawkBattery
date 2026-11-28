//go:build windows

package main

import (
	"sort"
	"strings"
	"sync"
	"time"

	"thawkbattery/gfx"
)

type Device struct {
	Key       string
	Name      string
	Kind      gfx.Kind
	Percent   int // 0..100, -1 unknown
	Charging  bool
	Full      bool
	Connected bool
	Approx    bool   // level-based estimate
	Stale     bool   // last known value (device asleep)
	Source    string // Bluetooth, Logitech, Razer, Xbox
	Seen      time.Time
	MV        int // battery voltage in mV when the device reports it (0 = unknown)
}

var kindNamesTR = map[gfx.Kind]string{
	gfx.KindMouse: "Mouse", gfx.KindKeyboard: "Klavye", gfx.KindHeadset: "Kulaklık",
	gfx.KindGamepad: "Kontrolcü", gfx.KindOther: "Diğer",
}

// guessKind classifies a device by its name.
// kindName: localized device kind name.
func kindName(k gfx.Kind) string { return L(kindNamesTR[k]) }

// kindID: stable (language independent) id used in device keys.
var kindID = map[gfx.Kind]string{gfx.KindMouse: "mouse", gfx.KindKeyboard: "keyboard", gfx.KindHeadset: "headset", gfx.KindGamepad: "gamepad", gfx.KindOther: "other"}

func guessKind(name string) (gfx.Kind, bool) {
	n := strings.ToLower(name)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(n, w) {
				return true
			}
		}
		return false
	}
	switch {
	case has("headset", "headphone", "kulaklık", "earbud", "buds", "airpods", "wh-", "wf-", "arctis",
		"kraken", "barracuda", "blackshark", "nari", "cloud", "g733", "g935", "g933", "g535", "pro x 2",
		"virtuoso", "hs80", "hs70", "jbl", "bose", "beats", "soundcore", "freebuds", "galaxy buds"):
		return gfx.KindHeadset, true
	case has("keyboard", "klavye", "keys", "mx keys", "k380", "k780", "k850", "g915", "g913", "g715", "g815",
		"blackwidow", "huntsman", "deathstalker", "pro type", "apex", "k70", "k100", "k65", "craft"):
		return gfx.KindKeyboard, true
	case has("mouse", "fare", "mx master", "mx anywhere", "superlight", "g pro", "g502", "g903", "g703", "g305",
		"g304", "viper", "deathadder", "basilisk", "naga", "cobra", "orochi", "pro click", "mamba", "lancehead",
		"atheris", "aerox", "rival", "prime", "pulsefire", "dark core", "harpoon", "ironclaw", "m650", "m720", "lift", "trackball"):
		return gfx.KindMouse, true
	case has("controller", "gamepad", "kontrolcü", "dualsense", "dualshock", "xbox", "joy-con", "8bitdo"):
		return gfx.KindGamepad, true
	}
	return gfx.KindOther, false
}

func normName(s string) string {
	s = strings.ToLower(s)
	for _, r := range []string{"logitech", "razer", " ", "-", "_"} {
		s = strings.ReplaceAll(s, r, "")
	}
	return s
}

// ---------- scanner ----------

type Scanner struct {
	mu       sync.Mutex
	cache    map[string]Device // HID++/Razer devices go to sleep; keep last value a while
	smoothSt map[string]*smoothState
}

const staleKeep = 15 * time.Minute

func newScanner() *Scanner {
	return &Scanner{cache: map[string]Device{}, smoothSt: map[string]*smoothState{}}
}

func (s *Scanner) Scan() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()

	var found []Device
	safe := func(f func() []Device) {
		defer func() { recover() }()
		found = append(found, f()...)
	}
	fastTargets = map[string]fastTarget{}
	hids := enumHID()
	safe(func() []Device { return scanLogitech(hids) })
	safe(func() []Device { return scanRazer(hids) })
	safe(func() []Device { return scanHyperX(hids) })
	safe(func() []Device { return scanATK(hids) })
	safe(func() []Device { return scanVendors(hids) })
	safe(scanBluetooth)
	safe(scanXInput)
	safe(func() []Device { return scanHIDBattery(hids) }) // generic fallback, last

	now := time.Now()
	// de-duplicate by name (a Logitech mouse may show up via BT and HID++);
	// prefer the vendor protocol because it knows about charging.
	// merge entries that share a key (e.g. mouse on cable + its dongle):
	// prefer the one that is charging / has a real name
	byKey := map[string]int{}
	var merged []Device
	for _, d := range found {
		if i, ok := byKey[d.Key]; ok {
			m := &merged[i]
			if d.Charging && !m.Charging {
				name := m.Name
				*m = d
				if d.Name == "ATK Mouse" {
					m.Name = name
				}
			} else if m.Name == "ATK Mouse" && d.Name != "ATK Mouse" {
				m.Name = d.Name
			}
			continue
		}
		byKey[d.Key] = len(merged)
		merged = append(merged, d)
	}
	found = merged
	for i := range found {
		s.smooth(&found[i])
	}

	byName := map[string]int{}
	var out []Device
	for _, d := range found {
		d.Seen = now
		n := normName(d.Name)
		if i, ok := byName[n]; ok && n != "" {
			if out[i].Source == "Bluetooth" && d.Source != "Bluetooth" {
				out[i] = d
			}
			continue
		}
		byName[n] = len(out)
		out = append(out, d)
	}
	present := map[string]bool{}
	for _, d := range out {
		present[d.Key] = true
		if d.Source != "Bluetooth" && d.Source != "Xbox" {
			s.cache[d.Key] = d
		}
	}
	for k, d := range s.cache {
		if present[k] {
			continue
		}
		if now.Sub(d.Seen) > staleKeep {
			delete(s.cache, k)
			continue
		}
		if _, dup := byName[normName(d.Name)]; dup {
			continue
		}
		d.Stale = true
		out = append(out, d)
	}
	sort.SliceStable(out, func(i, j int) bool {
		ri, rj := kindRank(out[i].Kind), kindRank(out[j].Kind)
		if ri != rj {
			return ri < rj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func kindRank(k gfx.Kind) int {
	if k == gfx.KindOther {
		return 99
	}
	return int(k)
}
