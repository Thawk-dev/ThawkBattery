<div align="center">

<img src="docs/icon.png" width="96" alt="ThawkBattery">

# ThawkBattery

**Kablosuz mouse, klavye, kulaklık ve kontrolcülerinin şarjını görev çubuğunda gösteren hafif bir Windows uygulaması.**

Tek bir `.exe` · Kurulum yok · Sürücü veya üretici yazılımı gerektirmez

[İndir](../../releases/latest) · [VirusTotal](https://www.virustotal.com/gui/file/de780ca2eebea2fe0c62259a8694a633bccbc5923df6223c9f324b1adf4c572f) · [Özellikler](#özellikler) · [Desteklenen cihazlar](#desteklenen-cihazlar) · [English](#english)

</div>

---

## Özellikler

- **Görev çubuğu şeridi:** Her cihaz simgesi ve yüzdesiyle saatin yanında görünür. Dört görünüm vardır: *Tam*, *Simge %*, *Yüzde* ve *Pil*.
- **Konum:** *Sağ*, *Orta* ya da *Serbest* seçilebilir. *Serbest* modda şerit istediğin yere sürüklenir ve kilitlenebilir. Uygulama, görev çubuğundaki simgelerin konumunu okuyup üstlerine binmez.
- **Tepsi ikonları:** Her cihaz için ayrı bir ikon gösterilir. İkon ya cihaz simgesi ile pil çubuğundan ya da yüzde sayısından oluşur.
- **Modern panel:** *Cihazlar* ve *Ayarlar* sekmeleri vardır, bütün ayarlar anahtar ve seçim düğmeleriyle yapılır.
- **Akıllı pil göstergesi:**
  - Şarj kablosu takılınca voltaj yükselir ve yüzde şişer. Uygulama bu sapmayı her cihaz için öğrenip düzeltir.
  - 5'er 5'er ilerleyen yüzdeler, cihaz voltaj bildiriyorsa voltajdan hesaplanarak 1'er 1'er gösterilir.
  - Şarj kablosu takılınca ya da çıkarılınca ikon 2-3 saniye içinde güncellenir.
- **Uyku algılama:** Mouse uyuyunca ikon soluklaşır, hareket ettirince hemen eski haline döner. Ne kadar hareketsizlikten sonra uyku sayılacağı ayarlanabilir.
- **Bildirimler:** Düşük pil uyarısı (eşik %10–30 arası seçilebilir) ve tam dolunca bildirim.
- **Türkçe ve İngilizce arayüz:** Dil, Windows'un diline göre otomatik seçilir. Ayarlar'dan değiştirilebilir.
- **Windows ile başlat,** açık ve koyu tema desteği, yüksek DPI desteği.
- **Tam ekranda gizlenir:** Oyun ya da video tam ekrandayken şerit görünmez.
- **Tanılama raporu:** Tanınmayan bir cihaz için tek tıkla rapor oluşturulur.

> Uygulama cihazlara **sadece okuma** sorguları gönderir. DPI, ışık ya da uyku süresi gibi hiçbir ayarı değiştirmez.

## Desteklenen cihazlar

| Marka / yöntem | Nasıl okunur | Durum |
|---|---|---|
| **ATK / VXE / VGN** (A9 serisi, R1 serisi…) | Alıcının kendi protokolü (COMPX ve BITMOUSE) | ✅ Test edildi (ATK A9 Air) |
| **HyperX Cloud III Wireless** | Dongle protokolü | ✅ Test edildi |
| **Logitech** (Lightspeed, Bolt, Unifying, G / MX serisi) | HID++ 2.0 | ⚠️ Test edilmedi |
| **Razer** kablosuz mouse ve klavyeler | Razer feature report | ⚠️ Test edilmedi |
| **ASUS ROG / TUF** kablosuz mouse'lar | Dongle protokolü | ⚠️ Test edilmedi |
| **SteelSeries** Aerox 3/5/9 Wireless, Rival 3 Wireless | Dongle protokolü | ⚠️ Test edilmedi |
| **LAMZU, WLmouse, G-Wolves, MCHOSE G7, Keychron M5, Pulsar, Hitscan** | Dongle protokolleri | ⚠️ Test edilmedi |
| **Bluetooth** mouse, klavye ve kulaklıklar | Windows'un pil bilgisi | ⚠️ Test edilmedi |
| **Xbox** kontrolcüleri | XInput | ⚠️ Test edilmedi |
| **Diğer tüm cihazlar** | Standart HID "Battery Strength" | ⚠️ Cihaz destekliyorsa |

Modeli tanınmayan ama standart HID pil bilgisi gönderen cihazlar **"Mouse %62"** gibi görünür. Pil bilgisi hiç göndermeyen ucuz 2.4 GHz alıcılar okunamaz.

Cihazın görünmüyorsa: **Ayarlar → Tanılama raporu** ile oluşturulan `ThawkBattery-rapor.txt` dosyasını bir [issue](../../issues) açarak paylaş.

## Kurulum

1. [Releases](../../releases/latest) sayfasından `ThawkBattery.exe`'yi indir.
2. İstediğin bir klasöre koyup çalıştır. İlk açılışta Windows ile başlatma otomatik olarak açılır.
3. Windows 11 yeni tepsi ikonlarını gizli alana (**^**) koyar. Görev çubuğundaki şerit yine de hemen görünür.

> Exe dijital olarak imzalı olmadığı için Windows SmartScreen *"Bilgisayarınız korundu"* uyarısı gösterebilir. **Ek bilgi → Yine de çalıştır** ile açabilirsin.

### Güvenlik

- **VirusTotal taraması:** [ThawkBattery.exe raporu](https://www.virustotal.com/gui/file/de780ca2eebea2fe0c62259a8694a633bccbc5923df6223c9f324b1adf4c572f)
- **SHA256:** `de780ca2eebea2fe0c62259a8694a633bccbc5923df6223c9f324b1adf4c572f`

Taramada 68 antivirüsten 67'si temiz çıktı. Microsoft Defender, Kaspersky, ESET, Bitdefender, Avast, Malwarebytes ve Symantec bunlara dahil. Tek uyarı **Bkav Pro**'nun genel sezgisel tespiti (`W32.Malware.C117EADE`). Bu tür uyarılar imzasız, yeni yayınlanmış programlarda sık görülen yanlış alarmlardır.

İndirdiğin dosyanın değiştirilmediğini PowerShell'de `Get-FileHash .\ThawkBattery.exe` ile kontrol edebilirsin; çıkan değer yukarıdakiyle aynı olmalı. Kaynak kodun tamamı bu depoda, istersen exe'yi kendin de derleyebilirsin.

Ayarlar `%APPDATA%\ThawkBattery\settings.json` dosyasında saklanır. Başlangıç kaydı `HKCU\Software\Microsoft\Windows\CurrentVersion\Run` altındadır. Kaldırmak için Ayarlar'dan *Windows açılışında başlat* seçeneğini kapatıp exe'yi silmen yeterli.

## Kaynaktan derleme

Gereken tek şey [Go 1.24+](https://go.dev/dl/). Başka bağımlılık yoktur, proje sadece Go standart kütüphanesini ve Win32 API'yi kullanır.

```bat
git clone https://github.com/Thawk-dev/ThawkBattery.git
cd ThawkBattery
build.bat
```

Çıktı `dist\ThawkBattery.exe` olarak oluşur. İkon, manifest ve sürüm bilgisi `rsrc_windows_amd64.syso` içinde hazır gelir. Bunları değiştirmek istersen Linux veya WSL'de `build.sh` dosyasını kullan (`llvm-rc` ve `llvm-cvtres` gerekir).

### Proje yapısı

| Dosya | Görev |
|---|---|
| `main.go`, `settings.go`, `lang.go` | Uygulama döngüsü, ayarlar, Windows ile başlatma, dil desteği |
| `popup.go`, `strip.go`, `tray.go`, `fonts.go` | Panel, görev çubuğu şeridi, tepsi ikonları, yazı tipi |
| `gfx/` | Kenar yumuşatmalı vektör çizim (ikonlar ve grafikler) |
| `devices.go`, `smooth.go`, `fast.go`, `activity.go` | Tarama, şarj düzeltmesi, hızlı şarj algılama, uyku algılama |
| `atk.go`, `hyperx.go`, `logitech.go`, `razer.go`, `vendors.go` | Marka protokolleri |
| `bluetooth.go`, `xinput.go`, `hidbattery.go` | Bluetooth, Xbox ve standart HID pil okuma |
| `uia.go` | Görev çubuğu düğmelerinin konumunu okuma (UI Automation) |
| `diag.go` | Tanılama raporu |

## Teşekkürler

Cihaz protokolleri şu açık kaynak projelerin belgelerinden öğrenildi. Kod kopyalanmadı, protokoller sıfırdan yazıldı:

- [HaloBattery](https://github.com/HeyOkay/HaloBattery): çok sayıda markanın protokol notları
- [HyperXWM](https://github.com/Medprj/HyperXWM): HyperX Cloud III Wireless
- [OpenATK](https://github.com/SunnybeeXD/OpenATK), [atkctl](https://github.com/xiehuc/atkctl), [atk-mouse-battery](https://github.com/wow-233/atk-mouse-battery): ATK protokolleri
- [Solaar](https://github.com/pwr-Solaar/Solaar): Logitech HID++
- [OpenRazer](https://github.com/openrazer/openrazer): Razer protokolü

## Yasal not

ThawkBattery bağımsız bir projedir. ATK, VXE, HyperX, HP, Logitech, Razer, ASUS, SteelSeries, Microsoft ya da adı geçen diğer markalarla bir bağlantısı yoktur. Marka adları sahiplerine aittir.

## Lisans

[MIT](LICENSE) · Geliştirici: [Thawk](https://github.com/Thawk-dev)

---

## English

**ThawkBattery** is a lightweight Windows app that shows the battery level of your wireless mice, keyboards, headsets and controllers right on the taskbar.

- Single `.exe`, no installer, no vendor software or drivers needed. It only sends **read-only** status queries to devices and never changes any device setting.
- Taskbar strip with four styles (*Right / Center / Free* placement; never covers taskbar buttons), per-device tray icons, and a modern dark panel where every setting lives.
- Smart levels: it corrects the inflated reading while charging and turns 5 %-step readings into 1 % steps using the battery voltage. Charging state updates within 2–3 s.
- English and Turkish interface (follows your Windows language, switchable in Settings).
- Sleep detection, low-battery and fully-charged notifications, start with Windows, light/dark taskbar, high DPI, and it hides during fullscreen games.
- Supported: ATK/VXE/VGN and HyperX Cloud III Wireless (tested), plus Logitech HID++, Razer, ASUS ROG, SteelSeries, LAMZU, WLmouse, G-Wolves, MCHOSE, Keychron, Pulsar, Hitscan, Bluetooth, Xbox and any device that exposes the standard HID *Battery Strength* usage (untested).
- **Build:** install Go 1.24+ and run `build.bat`. No third-party dependencies.
- **Security:** 67/68 clean, the only hit is a generic heuristic from Bkav Pro. [VirusTotal report](https://www.virustotal.com/gui/file/de780ca2eebea2fe0c62259a8694a633bccbc5923df6223c9f324b1adf4c572f) · SHA256 `de780ca2eebea2fe0c62259a8694a633bccbc5923df6223c9f324b1adf4c572f`

Device not detected? Open **Settings → Diagnostics** and attach the generated `ThawkBattery-rapor.txt` to an issue.

License: MIT · Made by [Thawk](https://github.com/Thawk-dev)
