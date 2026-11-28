//go:build windows

package main

import "fmt"

// Interface language: Turkish (the source strings) or English.
// "auto" follows the Windows display language.

var (
	lang                      = "tr"
	pGetUserDefaultUILanguage = kernel32.NewProc("GetUserDefaultUILanguage")
)

func setLanguage(pref string) {
	switch pref {
	case "tr", "en":
		lang = pref
		return
	}
	lang = "en"
	if id, _, _ := pGetUserDefaultUILanguage.Call(); id&0x3FF == 0x1F { // LANG_TURKISH
		lang = "tr"
	}
}

// L translates a Turkish source string.
func L(tr string) string {
	if lang == "en" {
		if e, ok := enStrings[tr]; ok {
			return e
		}
	}
	return tr
}

// Lf translates a format string, then formats.
func Lf(tr string, args ...any) string { return fmt.Sprintf(L(tr), args...) }

// pctText: "%75" in Turkish, "75%" in English.
func pctText(n int) string {
	if lang == "en" {
		return fmt.Sprintf("%d%%", n)
	}
	return fmt.Sprintf("%%%d", n)
}

var enStrings = map[string]string{
	// device kinds
	"Mouse": "Mouse", "Klavye": "Keyboard", "Kulaklık": "Headset", "Kontrolcü": "Controller", "Diğer": "Other",
	"Bluetooth cihazı":  "Bluetooth device",
	"Xbox Kontrolcü %d": "Xbox Controller %d",
	"Cihaz %04X":        "Device %04X",

	// status
	"Cihazlar aranıyor…":             "Searching for devices…",
	"Yenileniyor…":                   "Refreshing…",
	"%d cihaz  ·  Son güncelleme %s": "%d devices  ·  Updated %s",
	"Henüz bir cihaz bulunamadı":     "No devices found yet",
	" · Bağlı değil":                 " · Not connected",
	" · Dolu":                        " · Full",
	" · Şarj oluyor":                 " · Charging",
	" · Uykuda · son değer":          " · Asleep · last value",
	" · Uykuda":                      " · Asleep",
	"Mouse'u hareket ettirip yenile. Cihazın yine görünmüyorsa Ayarlar sekmesinden bir tanılama raporu oluşturabilirsin.": "Move your mouse and refresh. If your device still doesn't show up, create a diagnostics report from the Settings tab.",

	// tabs & device options
	"Cihazlar":                  "Devices",
	"Ayarlar":                   "Settings",
	"Simge":                     "Icon",
	"Bu cihazı gizle":           "Hide this device",
	"%d gizli cihaz  ·  Göster": "%d hidden  ·  Show",
	"MIT Lisansı":               "MIT License",

	// settings
	"GENEL":                     "GENERAL",
	"Dil":                       "Language",
	"Otomatik":                  "Auto",
	"Windows açılışında başlat": "Start with Windows",
	"Görev çubuğunda göster":    "Show on taskbar",
	"Konum":                     "Position",
	"Serbest":                   "Free",
	"Orta":                      "Center",
	"Sağ":                       "Right",
	"Görünüm":                   "Style",
	"Tam":                       "Full",
	"Simge %":                   "Icon %",
	"Yüzde":                     "Percent",
	"Pil":                       "Battery",
	"Şeridi kilitle":            "Lock position",
	"Tepsi ikonu":               "Tray icon",
	"DAVRANIŞ":                  "BEHAVIOR",
	"Uyku halinde soluk göster": "Dim while asleep",
	"Uyku süresi":               "Asleep after",
	"Bağlı olmayanları gizle":   "Hide disconnected",
	"Yenileme":                  "Refresh",
	"15 sn":                     "15 s",
	"30 sn":                     "30 s",
	"1 dk":                      "1 min",
	"2 dk":                      "2 min",
	"5 dk":                      "5 min",
	"BİLDİRİMLER":               "NOTIFICATIONS",
	"Düşük pil uyarısı":         "Low battery alert",
	"Uyarı eşiği":               "Alert at",
	"Tam dolunca bildir":        "Notify when full",
	"Tanılama raporu":           "Diagnostics",
	"Çıkış":                     "Quit",

	// notifications
	"Şarj tamamlandı: ":                   "Fully charged: ",
	"%100 doldu, kabloyu çıkarabilirsin.": "100% charged, you can unplug the cable.",
	"Düşük pil: ":                         "Low battery: ",
	"%s kaldı. Şarja takmayı unutma.":     "%s left. Time to charge.",
	" tanılama":                           " diagnostics",
	"Rapor kaydedildi: ":                  "Report saved: ",
	"Rapor yazılamadı: ":                  "Couldn't write the report: ",

	// diagnostics report
	"ThawkBattery tanılama raporu — %s": "ThawkBattery diagnostics report — %s",
	"== HID koleksiyonları ==":          "== HID collections ==",
	"== Tarama ==":                      "== Scan ==",
	"== Bulunan cihazlar ==":            "== Devices found ==",
	"yok":                               "none",
}
