//go:build windows

package main

import "sync"

// Many 2.4 GHz mice/headsets estimate the level from battery voltage. With the
// cable plugged in the voltage reads higher, so the reported level is inflated
// (e.g. 95 on cable -> 80 right after unplugging). We correct for it:
//
//   - charging: show reported - offset, never below the last on-battery level
//     and never going down. offset = the bigger of the jump seen when plugging
//     in and the drop learned the last times the cable was pulled out;
//   - on unplug: trust the real reading and learn the drop for next time;
//   - on battery: ignore small upward noise, only go down.

type smoothState struct {
	last     int     // last displayed level
	lastRep  int     // last reported level
	charging bool    // state of the previous reading
	chgFrom  int     // displayed level when charging started
	jump     int     // reported jump seen at plug-in
	haveBatt bool    // we've seen at least one on-battery reading
	mv       float64 // smoothed battery voltage
}

var (
	offsetMu      sync.Mutex
	chargeOffsets = map[string]int{} // learned cable offset per device (persisted)
	offsetsDirty  bool
)

func learnedOffset(key string) int {
	offsetMu.Lock()
	defer offsetMu.Unlock()
	return chargeOffsets[key]
}

func learnOffset(key string, drop int) {
	if drop < 2 || drop > 40 {
		return
	}
	offsetMu.Lock()
	defer offsetMu.Unlock()
	if old := chargeOffsets[key]; old > 0 {
		drop = (old + drop + 1) / 2
	}
	chargeOffsets[key] = drop
	offsetsDirty = true
}

// takeOffsets returns a copy if something new was learned (for saving).
func takeOffsets() (map[string]int, bool) {
	offsetMu.Lock()
	defer offsetMu.Unlock()
	if !offsetsDirty {
		return nil, false
	}
	offsetsDirty = false
	cp := map[string]int{}
	for k, v := range chargeOffsets {
		cp[k] = v
	}
	return cp, true
}

func smoothSources(src string) bool { return src == "ATK" || src == "HyperX" }

func (s *Scanner) smooth(d *Device) {
	if !smoothSources(d.Source) || d.Percent < 0 {
		return
	}
	rep := d.Percent
	st := s.smoothSt[d.Key]
	if st == nil {
		st = &smoothState{last: rep, lastRep: rep, charging: d.Charging, chgFrom: -1, haveBatt: !d.Charging}
		s.smoothSt[d.Key] = st
		if d.Charging { // started while charging: use what we learned before
			off := learnedOffset(d.Key)
			if off == 0 {
				off = 15
			}
			d.Percent = clampPct(rep - off)
			st.last = d.Percent
		}
		return
	}
	switch {
	case d.Charging && !st.charging: // just plugged in
		st.chgFrom = st.last
		st.jump = rep - st.last
		if !st.haveBatt {
			st.chgFrom = -1
		}
		fallthrough
	case d.Charging:
		off := learnedOffset(d.Key)
		if st.jump > off {
			off = st.jump
		}
		if off == 0 {
			off = 15
		}
		v := rep - off
		if d.Full {
			v = 100
		}
		if v < st.chgFrom {
			v = st.chgFrom
		}
		if v < st.last && st.charging { // never go down while charging
			v = st.last
		}
		d.Percent = clampPct(v)
	case !d.Charging && st.charging: // just unplugged: trust the real reading, learn the drop
		learnOffset(d.Key, st.lastRep-rep)
		st.haveBatt = true
		st.mv = 0
		d.Percent = s.fine(d, st, rep, false)
	default: // on battery: ignore small upward noise
		st.haveBatt = true
		d.Percent = s.fine(d, st, rep, rep == st.lastRep-5)
		if d.Percent > st.last && d.Percent-st.last < 8 {
			d.Percent = st.last
		}
	}
	st.charging = d.Charging
	st.lastRep = rep
	st.last = d.Percent
}

func clampPct(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

// ---------- finer levels from voltage ----------
// Some mice (ATK) report the level in 5 % steps but also send the battery
// voltage. We remember the voltage at which each step was entered while
// discharging (per device, persisted) and place the reading inside its step
// from the voltage - so 60 becomes 62, 61, 59 ... Until a step's edges are
// known, a generic Li-ion curve is used, always kept within +-2 of the
// device's own value.

var (
	voltMu     sync.Mutex
	voltBounds = map[string]map[int]int{} // device -> step -> mV when the step was entered
	voltDirty  bool
)

func takeVoltBounds() (map[string]map[int]int, bool) {
	voltMu.Lock()
	defer voltMu.Unlock()
	if !voltDirty {
		return nil, false
	}
	voltDirty = false
	cp := map[string]map[int]int{}
	for k, m := range voltBounds {
		cp[k] = map[int]int{}
		for s, v := range m {
			cp[k][s] = v
		}
	}
	return cp, true
}

func (s *Scanner) fine(d *Device, st *smoothState, rep int, stepDown bool) int {
	if d.MV <= 0 || rep%5 != 0 {
		return rep
	}
	if st.mv == 0 {
		st.mv = float64(d.MV)
	} else {
		st.mv = st.mv*0.7 + float64(d.MV)*0.3
	}
	mv := st.mv
	voltMu.Lock()
	b := voltBounds[d.Key]
	if b == nil {
		b = map[int]int{}
		voltBounds[d.Key] = b
	}
	if stepDown { // just entered this step: remember its top voltage
		b[rep] = int(mv)
		voltDirty = true
	}
	top, okT := b[rep]
	bot, okB := b[rep-5]
	voltMu.Unlock()

	var f float64
	if okT && okB && top > bot {
		f = float64(rep-2) + 4*(mv-float64(bot))/float64(top-bot)
	} else {
		f = float64(voltToPct(int(mv)))
	}
	lo, hi := float64(rep-2), float64(rep+2)
	if f < lo {
		f = lo
	}
	if f > hi {
		f = hi
	}
	return clampPct(int(f + 0.5))
}
