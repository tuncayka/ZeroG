# ZeroG — Tailscale Remote Mobile for Antigravity

**ZeroG**, evdeki Mac'inde kurulu **Google Antigravity** ortamına iPhone ve mobil cihazlardan **Tailscale** özel ağı üzerinden güvenli, hızlı ve akıcı şekilde erişmeni sağlayan **sıfır dış bağımlılıklı Go + Mobil PWA** uygulamasıdır.

---

## Ne İşe Yarar?

* Evdeki Mac'inin başında değilken telefonundan mevcut projelerine, sohbet geçmişine, kod dosyalarına, üretilen video/görsellere ve terminaline erişmeni sağlar.
* Modemden port açmadan, ngrok veya genel internete açık tünel kullanmadan yalnızca kendi **Tailscale (Tailnet)** cihazların arasında uçtan uca şifreli HTTPS bağlantı kurar.
* Hiçbir 3. parti Node/npm paketi veya harici Go modülü içermez; saf Go standart kütüphanesiyle tek bir native binary (`./antigravity-mobile`) olarak ~15–20 MB RAM ile çalışır.

---

## Özellikler

### Sol Menü & Proje Yönetimi
* **Proje Bazlı Sol Menü:** Yalnızca `~/projects/apps/` altındaki gerçek projelerini ve onlara ait mevcut Antigravity sohbetlerini açılır-kapanır başlıklar altında listeler; en son aktif sohbet her zaman en üstte görünür ve test/gölge/Görev-Hedef kayıtları otomatik filtrelenir.
* **+ Yeni Proje & Başlık Düzenleme:** Doğrudan telefondan `~/projects/apps/<proje_adi>` klasörü oluşturup yeni sohbet başlatabilir, sohbet başlıklarını mobilden yeniden adlandırabilirsin.
* **Hızlı Geçmiş & Arama:** Binlerce mesajlı büyük sohbetleri son 80 mesajla anında açar; üstteki **"↑ Daha eski mesajları yükle"** butonuyla geçmişi adım adım yükler.

### Akıcı Mobil Sohbet & Arka Plan Yürütme
* **Doğrudan Antigravity Masaüstü Senkronu (ACP):** Resmi `agy acp --app-data-dir antigravity` (Agent Client Protocol) üzerinden konuşarak mobilde yazdığın mesajları doğrudan orijinal Antigravity Masaüstü oturumlarıyla senkronize eder.
* **Etkileşimli Mobil İzin Onayları:** Ajan onay gerektiren bir işlem istediğinde mobilde anlık **İzin Ver / Reddet** kartı ve Push bildirimi çıkar.
* **Kesintisiz Arka Plan İşleri (`ChatJob`):** Mesaj gönderdiğinde ajan arka planda bağımsız olarak çalışır. iPhone ekranını kilitleyip başka uygulamaya geçsen bile işlem kesilmez; geri döndüğünde canlı akışa otomatik bağlanır.
* **Mesaj Alt Çubuğu & Hata Kurtarma:** Her kullanıcı ve model mesajının altında **tarih/saat**, tek dokunuşla **Kopyala** (ve kullanıcı mesajlarında **Kutuya Al**), başarısız olan mesajlarda ise **↻ Tekrar Dene** butonu bulunur.
* **Mesaj Kuyruğu & Masaüstü Devir:** Ajan çalışırken yeni mesaj sıraya alınabilir (**Şimdi Gönder** seçeneğiyle) ve sohbet bağlamı masaüstüne devredilebilir.
* **Aktif Model, Effort ve Mod Kontrolü:** Yazma kutusunun üzerinde gerçek seçili **Model** (tek dokunuşla model seçici), senkron **Effort** (`Low` / `Med` / `High` / `XHigh`), **Mod** (`Auto` / `Plan` / `Accept Edits`) ve hızlı **`/` komut menüsü** (`/plan`, `/swarm`, `/grill-me`, `/compact`, `/goal`, `/boost`, `/learn`) bulunur.
* **Akıllı Fotoğraf / Dosya Yükleme & Medya Bütçesi Koruması:** Ataş butonu veya yapıştır (Paste) ile 25 MB'a kadar görsel/dosya yükleyebilirsin. Büyük ekran görüntüleri tarayıcıda (ve iPhone `.heic`/`.heif` fotoğrafları macOS'ta yerleşik `sips` ile sunucuda) otomatik kompakt JPEG'e küçültülür; videolar ve >2 MB dosyalar için 24 MB inline medya limitini koruyan akıllı `read_file` uyarısı devreye girer.
* **Uygulama İçi Medya & Belge Görüntüleyici:** Sohbetteki yerel resim, video ve kod/markdown bağlantıları sayfadan kopmadan ZeroG'nin kendi lightbox, video oynatıcı veya belge modalında açılır (iOS PWA içi doğrudan indirme/kaydetme destekli).
* **Canlı Takip (Live Tail):** Masaüstü sohbetlerinde yeni adımlar oluştukça üst barda yeşil **Canlı** göstergesiyle otomatik yenilenir.

### Agent Manager 4 Sekmeli Sağ Panel
Üst bardaki **Proje Paneli** butonuyla (veya sağ kenardan kaydırarak) açılır; panel başlığında doğrudan **📁 Proje Seçici** açılır menüsü bulunur (açılışta en son aktif proje otomatik seçilir):
1. **📁 Dosyalar:** Aktif projenin (`~/projects/apps/<proje>`) klasör ağacında gezme, kod/markdown okuma ve görsel/video açma.
2. **🎬 Medya:** Hem sohbet çıktıları hem de proje klasöründe üretilen `.mp4` / `.mov` / `.webm` videoları (iPhone Safari HTTP `Range` akış destekli) ve görseller.
3. **🔀 Git:** Aktif dal, değişen dosyalar listesi ve yeşil/kırmızı renkli unified diff görünümü.
4. **💻 İnteraktif PTY Terminal:** Saf Go stdlib macOS PTY (diğer Unix sistemlerde pipe fallback) ile etkileşimli komut desteği (`gh auth login`, `read`, `y/n`, `Ctrl+C`, `Ctrl+D`, ok tuşları). Başka uygulamaya geçip kod/token kopyalasan bile süreç arka planda canlı kalır ve geri döndüğünde SSE akışına kaldığı yerden otomatik bağlanır.

### Bildirimler & Kullanım İstatistikleri
* **🔔 iPhone PWA Push Bildirimleri:** Saf Go stdlib ile VAPID + RFC 8291 şifreli Web Push desteği. Görev bitince iPhone'a bildirim gönderir ve bildirime dokunulduğunda **doğrudan ilgili sohbete (deep-link)** açılır.
* **📊 Kullanım (Usage) Ekranı:** Yerel Antigravity transkriptlerinden **Son 5 Saat**, **Son 24 Saat**, **Son 7 Gün**, **Aktif Sohbet**, **Toplam** (input/output/cache oranı) ve **Proje Bazlı** token kullanımı + yakalanan `429` limit uyarıları.

---

## Nasıl Kullanılır?

### 1. Gereksinimler

* **Go 1.22+** (harici Go modülü gerekmez)
* **`sqlite3` CLI** (macOS'ta yerleşiktir; Linux'ta `sudo apt install sqlite3` vb.)
* **Antigravity (`agy` CLI)** (sunucu makinesinde kurulu ve oturum açılmış)
* **Tailscale** (sunucu makinesi ve mobil cihazda aynı Tailnet hesabı)

### 2. Kurulum ve Hızlı Başlangıç

```bash
git clone https://github.com/tuncayka/ZeroG.git
cd ZeroG

# İsteğe bağlı: özel klasör, port veya Tailscale URL için .env oluştur
cp .env.example .env

./start_zerog.sh start     # Derler ve arka planda başlatır (127.0.0.1:3847)
./start_zerog.sh status    # Çalışma durumunu ve adresleri gösterir
./start_zerog.sh logs      # Canlı logları izler
./start_zerog.sh restart   # Yeniden başlatır
./start_zerog.sh rebuild   # Go binary'yi yeniden derler ve başlatır
./start_zerog.sh stop      # Sunucuyu durdurur
```

Alternatif olarak ön planda (tek terminal oturumunda) çalıştırmak için:
```bash
./start.sh
```

### 3. Tailscale Serve Ayarı (Tek Seferlik)
Mac ve iPhone'da aynı hesapla **Tailscale** açıkken, yerel portu yalnızca kendi Tailnet ağına HTTPS olarak yayınlamak için:

```bash
/Applications/Tailscale.app/Contents/MacOS/Tailscale serve --bg 3847
```

* Durumu görmek için: `/Applications/Tailscale.app/Contents/MacOS/Tailscale serve status`
* Yayını kapatmak için: `/Applications/Tailscale.app/Contents/MacOS/Tailscale serve --https=443 off`

> **Güvenlik Notu:** Tailscale ayarlarında **HTTPS certificates** açık, **Tailscale Funnel** mutlaka **KAPALI** olmalıdır. Böylece ZeroG genel internete asla açılmaz.

### 4. iPhone'a Kurulum (PWA) ve Push Bildirimleri
1. iPhone'da **Tailscale** uygulamasının aktif olduğundan emin ol.
2. **Safari**'de Tailscale Serve adresini aç (ör. `https://<cihaz-adin>.<tailnet-adin>.ts.net/`).
3. Alt menüden **Paylaş (↑) → Ana Ekrana Ekle**'ye dokun; **ZeroG** ana ekranına ikon olarak eklenir.
4. Push bildirimleri için ZeroG'yi **Ana Ekrandaki ikonundan** aç → sağ üst **Ayarlar (⚙)** → **Bildirimler (Push)**'ı aç ve **Test Bildirimi** ile doğrula.

### 5. Mac'te Erişim
Aynı ZeroG arayüzüne Mac tarayıcısından doğrudan `http://127.0.0.1:3847` adresinden de erişebilirsin.

### 6. İsteğe Bağlı: macOS Arka Plan Servisi (`launchd`)
Terminal veya Antigravity kapansa bile ZeroG'nin sürekli ayakta kalmasını istersen `~/Library/LaunchAgents/com.zerog.mobile.plist` dosyasını aşağıdaki şablonla oluşturup `/path/to/ZeroG` yolunu kendi klon dizininle değiştirebilirsin:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>com.zerog.mobile</string>
  <key>ProgramArguments</key>
  <array>
    <string>/path/to/ZeroG/start.sh</string>
  </array>
  <key>WorkingDirectory</key>
  <string>/path/to/ZeroG</string>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>3</integer>
  <key>StandardOutPath</key>
  <string>/tmp/zerog.log</string>
  <key>StandardErrorPath</key>
  <string>/tmp/zerog.log</string>
</dict>
</plist>
```

```bash
# Servisi yükle ve başlat:
launchctl bootstrap "gui/$(id -u)" ~/Library/LaunchAgents/com.zerog.mobile.plist

# Yeni derleme sonrası veya gerektiğinde yeniden başlat:
launchctl kickstart -k "gui/$(id -u)/com.zerog.mobile"

# Servisi durdur:
launchctl bootout "gui/$(id -u)" ~/Library/LaunchAgents/com.zerog.mobile.plist

# Canlı logları izle:
tail -f /tmp/zerog.log
```

---

## Güvenlik Mimarisi

* **Localhost Binding:** Sunucu yalnızca `127.0.0.1:3847` üzerinde dinler (`0.0.0.0` kullanılmaz).
* **Host / Origin / CSRF Koruması:** İzin verilmeyen `Host` başlıkları (DNS rebinding) ve siteler arası (`Origin` / `Sec-Fetch-Site`) değiştirici istekler reddedilir.
* **Özel WireGuard Ağı:** Dış erişim yalnızca Tailscale Serve (Funnel kapalı) üzerinden kimliği doğrulanmış cihazlarla sınırlıdır.
* **Klasör Sınırları (Path Containment):**
  * `/api/files`, `/api/file`, `/api/project-media`, `/api/git/*` ve `/api/terminal/*` uçları yalnızca yapılandırılan proje klasörüne (`ZEROG_PROJECTS_DIR`, varsayılan `~/projects/apps/`) izin verir; dışarı taşma denemelerine `403` döner.
  * `/api/media` yalnızca `~/.gemini/antigravity`, `~/.gemini/antigravity-cli` ve `~/projects` altındaki geçerli dosyaları sunar.
* **İzin Güvenliği:** `agy` çalıştırılırken `--dangerously-skip-permissions` bayrağı kullanılmaz.

Güvenlik açıklarını bildirmek ve ayrıntılı tehdit modeli için [`SECURITY.md`](./SECURITY.md) dosyasına bakın.

---

## Proje Yapısı

```text
ZeroG/
├── main.go            # HTTP sunucu, güvenlik middleware'i, yönlendirme ve statik dosya servisi
├── config.go          # Port, .env yükleme ve dinamik dizin yapılandırması
├── .env.example       # İsteğe bağlı ortam değişkenleri şablonu
├── LICENSE            # PolyForm Noncommercial License 1.0.0
├── SECURITY.md        # Güvenlik politikası, bildirim süreci ve tehdit modeli
├── CODE_OF_CONDUCT.md # Contributor Covenant v2.1
├── CONTRIBUTING.md    # Katkı ve geliştirme rehberi
├── security_test.go   # Host/Origin/CSRF, XSS, SSRF ve dizin izolasyonu güvenlik testleri
├── db.go              # conversation_summaries.db salt-okunur sorguları ve ~/projects/apps yönetimi
├── transcript.go      # transcript.jsonl ayrıştırma, sayfalama ve artifact toplama
├── agy.go             # Arka plan ChatJob yürütücüsü, medya bütçesi koruması ve sohbet eşleştirme
├── acp.go             # agy acp (Agent Client Protocol) JSON-RPC 2.0 masaüstü senkron istemcisi
├── acp_test.go        # ACP akışı, izin onayları ve ayrıştırma birim testleri
├── db_test.go         # Sol menü sohbet filtreleme ve özel başlık testleri
├── media.go           # Range destekli medya/video akışı ve path doğrulama
├── upload.go          # Fotoğraf/dosya yükleme (maks. 25 MB) ve macOS HEIC→JPEG dönüştürme
├── upload_test.go     # Medya bütçesi koruması birim testleri
├── git.go             # Git status ve unified diff uçları
├── files.go           # Proje klasör tarayıcı, dosya okuyucu ve proje medya tarayıcı
├── terminal.go        # Arka planda yaşayan, yeniden bağlanabilir interaktif SSE terminal
├── terminal_test.go   # İnteraktif PTY ve kopma-sonrası devam birim testleri
├── pty_darwin.go      # Saf Go stdlib macOS PTY tahsisi
├── pty_other.go       # macOS dışı platformlar için pipe fallback
├── watch.go           # Masaüstü sohbetleri için SSE canlı takip (Live Tail)
├── push.go            # Saf Go stdlib VAPID + RFC 8291 Web Push
├── usage.go           # Token kullanım istatistikleri ve limit takibi
├── start_zerog.sh     # Arka plan servis yönetim betiği (start/stop/restart/rebuild/status/logs)
├── start.sh           # Ön plan başlatma betiği
└── public/
    ├── index.html     # ZeroG mobil PWA iskeleti
    ├── styles.css     # Koyu tema, iPhone safe-area ve klavye düzeni
    ├── app.js         # İstemci mantığı, Markdown, iş polling, sağ panel ve modallar
    ├── sw.js          # PWA Service Worker (Web Push)
    ├── manifest.webmanifest
    └── icon.svg
```

---

## Platform Desteği

* **macOS:** Tam destek (saf stdlib PTY terminal, yerleşik `sips` ile HEIC→JPEG dönüştürme, `launchd` servisi, Tailscale Serve).
* **Linux:** Uyumlu (kabuk otomatik seçimi `$SHELL`/`bash`/`sh`, pipe tabanlı interaktif terminal; `launchd` yerine `systemd` veya `./start_zerog.sh` ile çalıştırılabilir).
* **Windows:** Doğrudan desteklenmez (Unix süreç grubu syscalls kullanır); yalnızca **WSL2** ortamında Linux gibi çalıştırılabilir.

---

## Bilinen Notlar

* **Mac Uyku Modu:** Evden çıktığında Mac uykuya geçerse erişim kesilir; güç adaptöründeyken otomatik uykuyu kapatman (veya `caffeinate -s` kullanman) önerilir.
* **Video Formatı:** iPhone Safari `.mp4` (H.264/HEVC) ve `.mov` videoları yerel olarak en sorunsuz oynatır.
* **Masaüstü Senkronu:** ZeroG, `agy acp --app-data-dir antigravity` protokolünü kullanarak mobil mesajları doğrudan Antigravity Masaüstü oturumlarına yazar; eski `antigravity-cli` bağlantılı sohbetler de zaman damgasına göre kronolojik olarak birleştirilir. Antigravity Masaüstü penceresi açık olan sohbeti RAM'de önbelleklediği için ZeroG'den yazılan yeni mesajları masaüstü penceresinde görmek için başka bir sohbete tıklayıp geri dönmen (veya pencereyi yenilemen) yeterlidir.
* **Sıfır Boşta Limit Tüketimi:** ZeroG arka planda boşta çalışırken hiçbir AI modeline istek atmaz; yalnızca sen yeni bir mesaj gönderdiğinde kota kullanılır.

---

## Destek Ol (Sponsor)

ZeroG işine yarıyorsa ve geliştirmeyi desteklemek istersen:

[![Sponsor](https://img.shields.io/badge/Sponsor-%E2%9D%A4-ea4aaa?style=for-the-badge&logo=github-sponsors)](https://github.com/sponsors/tuncayka)

---

## Lisans

Bu proje **PolyForm Noncommercial License 1.0.0** ile lisanslanmıştır. Kişisel ve ticari olmayan kullanımlar serbesttir; ticari kullanım veya ücretli ürün/hizmete dönüştürme izne tabidir. Ayrıntılar için [`LICENSE`](./LICENSE) dosyasına bakın.
