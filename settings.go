//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

const appName = "ThawkBattery"

type Settings struct {
	Autostart        bool                   `json:"autostart"`
	IconStyle        string                 `json:"iconStyle"` // "glyph" | "percent"
	LowAlert         bool                   `json:"lowAlert"`
	LowThreshold     int                    `json:"lowThreshold"`
	IntervalSec      int                    `json:"intervalSec"`
	HideDisconnected bool                   `json:"hideDisconnected"`
	KindOverride     map[string]int         `json:"kindOverride"`
	Hidden           map[string]bool        `json:"hidden"`
	IconIDs          map[string]uint32      `json:"iconIds"`
	NextIconID       uint32                 `json:"nextIconId"`
	FirstRunDone     bool                   `json:"firstRunDone"`
	ShowStrip        bool                   `json:"showTaskbarStrip"`
	ATKName          string                 `json:"atkName"`
	DimSleeping      bool                   `json:"dimSleeping"`
	StripStyle       string                 `json:"taskbarStripStyle"`
	StripAlign       string                 `json:"taskbarStripAlign"` // left | center | right
	NotifyFull       bool                   `json:"notifyFull"`
	TaskbarMode      string                 `json:"taskbarMode"` // strip | buttons
	StripLocked      bool                   `json:"taskbarStripLocked"`
	SleepAfter       int                    `json:"sleepAfterSec"`
	Language         string                 `json:"language"` // auto | tr | en
	ChargeOffsets    map[string]int         `json:"chargeOffsets"`
	VoltSteps        map[string]map[int]int `json:"voltSteps"`
	StripOffset      int                    `json:"taskbarStripOffset"` // DIPs from taskbar right edge, -1 = auto
}

func settingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, appName, "settings.json")
}

func loadSettings() *Settings {
	s := &Settings{
		IconStyle: "glyph", LowAlert: true, LowThreshold: 20, IntervalSec: 60,
		HideDisconnected: true, NextIconID: 10, ShowStrip: true, StripOffset: -1, DimSleeping: true, StripAlign: "right", NotifyFull: true, TaskbarMode: "strip", SleepAfter: 15, Language: "auto",
	}
	if b, err := os.ReadFile(settingsPath()); err == nil {
		_ = json.Unmarshal(b, s)
	}
	if s.KindOverride == nil {
		s.KindOverride = map[string]int{}
	}
	if s.Hidden == nil {
		s.Hidden = map[string]bool{}
	}
	if s.IconIDs == nil {
		s.IconIDs = map[string]uint32{}
	}
	if s.NextIconID < 10 {
		s.NextIconID = 10
	}
	if s.IntervalSec < 15 {
		s.IntervalSec = 60
	}
	if s.LowThreshold <= 0 || s.LowThreshold > 60 {
		s.LowThreshold = 20
	}
	// "Sol" and the app-button mode were replaced by "Serbest" (free placement)
	if s.StripAlign == "left" || s.TaskbarMode == "buttons" {
		s.StripAlign, s.TaskbarMode, s.StripOffset = "free", "strip", -1
	}
	if s.IconStyle != "percent" {
		s.IconStyle = "glyph"
	}
	return s
}

func (s *Settings) save() {
	p := settingsPath()
	_ = os.MkdirAll(filepath.Dir(p), 0755)
	b, _ := json.MarshalIndent(s, "", "  ")
	_ = os.WriteFile(p, b, 0644)
}

// iconID returns a stable tray-icon id for a device so Windows remembers
// whether the user pinned it to the taskbar.
func (s *Settings) iconID(key string) uint32 {
	if id, ok := s.IconIDs[key]; ok {
		return id
	}
	id := s.NextIconID
	s.NextIconID++
	s.IconIDs[key] = id
	s.save()
	return id
}

// ---------- registry helpers ----------

const (
	runKey      = `Software\Microsoft\Windows\CurrentVersion\Run`
	approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`
)

func regOpen(path string, access uintptr) (uintptr, bool) {
	var hk uintptr
	r, _, _ := pRegOpenKeyExW.Call(HKEY_CURRENT_USER, u16p(path), 0, access, uintptr(unsafe.Pointer(&hk)))
	return hk, r == 0
}

func autostartCommand() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return `"` + exe + `" --autostart`
}

func setAutostart(on bool) bool {
	hk, ok := regOpen(runKey, KEY_SET_VALUE|KEY_QUERY_VALUE)
	if !ok {
		return false
	}
	defer pRegCloseKey.Call(hk)
	if on {
		w, _ := syscall.UTF16FromString(autostartCommand())
		r, _, _ := pRegSetValueExW.Call(hk, u16p(appName), 0, REG_SZ,
			uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)*2))
		// If the user had disabled it in Task Manager, clear that flag.
		if ak, ok := regOpen(approvedKey, KEY_SET_VALUE); ok {
			pRegDeleteValueW.Call(ak, u16p(appName))
			pRegCloseKey.Call(ak)
		}
		return r == 0
	}
	pRegDeleteValueW.Call(hk, u16p(appName))
	return true
}

func autostartEnabled() bool {
	hk, ok := regOpen(runKey, KEY_QUERY_VALUE)
	if !ok {
		return false
	}
	defer pRegCloseKey.Call(hk)
	r, _, _ := pRegQueryValueExW.Call(hk, u16p(appName), 0, 0, 0, 0)
	return r == 0
}

// taskbarIsLight reports whether the taskbar uses the light theme.
func taskbarIsLight() bool {
	hk, ok := regOpen(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, KEY_QUERY_VALUE)
	if !ok {
		return false
	}
	defer pRegCloseKey.Call(hk)
	var v, typ uint32
	n := uint32(4)
	r, _, _ := pRegQueryValueExW.Call(hk, u16p("SystemUsesLightTheme"), 0,
		uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&v)), uintptr(unsafe.Pointer(&n)))
	return r == 0 && v == 1
}
