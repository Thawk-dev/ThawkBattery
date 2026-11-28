//go:build windows

package main

import (
	"sync/atomic"
	"time"
)

// Fast charge watcher: every 2 s ask only the vendor devices (HyperX / ATK)
// whether they are charging - a read-only query. When the answer differs from
// the last full scan, trigger a full rescan right away, so the charging icon
// appears within a couple of seconds of plugging the cable in.

type fastTarget struct {
	proto    string // "hyperx" | "compx" | "bitmouse"
	info     hidInfo
	target   byte
	charging bool // state seen by the last full scan
}

// fastTargets is rebuilt by every full scan (scanner lock held).
var fastTargets = map[string]fastTarget{}

func registerFast(key string, t fastTarget) { fastTargets[key] = t }

func queryCharging(t fastTarget) (charging, ok bool) {
	c := openConn(t.info.path, int(t.info.inLen))
	if c == nil {
		return false, false
	}
	defer c.Close()
	switch t.proto {
	case "hyperx":
		if !hyperxSend(c, t.info, 0x8A) {
			return false, false
		}
		r := hyperxWait(c, func(r []byte) bool { return r[2] <= 2 }, 0x8A, 0x0C)
		if r == nil {
			return false, false
		}
		return r[2] == 1, true
	case "compx":
		r := compxXfer(c, compxFrame(int(t.info.outLen), 0x04, 0, 0, nil), false)
		if r == nil || (r[8] == 0 && r[9] == 0) {
			return false, false
		}
		return r[7] != 0, true
	case "bitmouse":
		r := bmXfer(c, bmFrame(int(t.info.outLen), t.target, 0x0F, 2, 1, nil))
		if r == nil {
			return false, false
		}
		return r[7] == 1 || r[7] == 2, true
	}
	return false, false
}

// watchCharging runs forever; onChange is called (from this goroutine) when
// some device's charging state changed since the last full scan.
func (s *Scanner) watchCharging(busy *atomic.Bool, onChange func()) {
	for {
		time.Sleep(2 * time.Second)
		if busy.Load() || !s.mu.TryLock() {
			continue
		}
		changed := false
		for _, t := range fastTargets {
			if ch, ok := queryCharging(t); ok && ch != t.charging {
				changed = true
				break
			}
		}
		s.mu.Unlock()
		if changed {
			onChange()
		}
	}
}
