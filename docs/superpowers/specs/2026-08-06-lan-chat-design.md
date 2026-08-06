# Ev İçi LAN Chat Uygulaması — Tasarım

Tarih: 2026-08-06

## Amaç

Raspberry Pi üzerinde Docker container olarak çalışan, az kaynak tüketen, ev ağı (LAN) içinden erişilebilir bir chat uygulaması. Login yok, hızlı giriş-çıkış, birden fazla oda, kalıcı mesaj geçmişi, dosya transferi, anlık mesaj gösterimi, PC ve telefon tarayıcısından responsive erişim.

## Kapsam dışı

- İnternet üzerinden dış erişim / kimlik doğrulama / şifreleme (yalnızca güvenilir ev ağı varsayılıyor)
- Çoklu kullanıcı hesabı / rol yönetimi
- Mesaj düzenleme/silme (ilk sürümde yok)
- Grup/DM ayrımı (herkes aynı odalara girebilir)

## Mimari

Tek Go binary'si hem backend hem statik frontend sunucusu:

- **HTTP sunucu:** statik dosyalar (HTML/CSS/JS/manifest), dosya upload/download endpoint'leri, REST endpoint'ler (oda oluşturma/listeleme)
- **WebSocket:** oda bazlı gerçek zamanlı mesaj/dosya bildirimi — biri mesaj/dosya gönderince aynı odadaki tüm bağlı client'lara anında push edilir
- **SQLite:** `modernc.org/sqlite` (pure Go, cgo gerektirmez → `scratch` Docker imajında çalışır) ile mesaj/oda/dosya metadata kalıcılığı
- **Dosya depolama:** yüklenen dosyalar diskte `/data/files/<uuid>` altında, DB'de sadece metadata

Tüm kalıcı veri (`sqlite.db` + `files/`) tek bir Docker volume'ünde (`/data`) tutulur; container yeniden oluşturulsa/güncellense bile veri kaybolmaz.

## Veri modeli (SQLite)

```
rooms(id, name, created_at)
messages(id, room_id, sender_name, type[text|file], content, file_id NULL, created_at)
files(id, room_id, original_name, stored_path, size_bytes, uploaded_at)
```

## Kullanıcı / İsim

- Sabit isim listesi ortam değişkeniyle verilir: `NAMES=Yunus,Eş`
- İlk açılışta bir isim seçim ekranı gösterilir, seçim `localStorage`'a yazılır (cihaz başına hatırlanır, bir daha sorulmaz)
- Login/şifre yok — hesap yönetimi de yok

## Odalar

- Kullanıcı istediği kadar oda oluşturabilir (isim girip "oluştur")
- Oda listesi sol panelde (mobilde ayrı tam-ekran görünüm), WS ile herkese anlık güncellenir

## Mesajlaşma

- WebSocket üzerinden anlık push; sekme arka plandaysa `Notification API` ile tarayıcı bildirimi + kısa bip sesi
- Mesaj metnindeki URL'ler otomatik algılanır ve tıklanabilir link haline getirilir (yeni sekmede açılır)
- Metin mesajları **süresiz** saklanır (SQLite'ta yer kaplaması ihmal edilebilir düzeyde)

## Dosya transferi

- HTTP multipart upload, dosya `/data/files/<uuid>` olarak diske yazılır, mesaj olarak odaya düşer (indirme linkiyle)
- Dosya başına boyut limiti konfigüre edilebilir (varsayılan örn. 300MB)
- Arka planda periyodik (saatlik) temizlik goroutine'i: **30 günden eski dosyalar** hem diskten hem DB'den silinir
- Uygulama içindeki dosya/link mesajlarında "Paylaş" butonu — mobilde **Web Share API** (`navigator.share`) ile native paylaşım menüsü açılır

## PWA / Paylaşım entegrasyonu

- `manifest.json` + minimal service worker ile uygulama ana ekrana eklenebilir (PWA)
- **Web Share Target API**: telefonun galeri/dosyalar uygulamasından "Paylaş" menüsünde bu uygulama seçenek olarak çıkar, seçilen dosya/link doğrudan seçili odaya (veya son kullanılan odaya) mesaj olarak düşer

## Tema

- Varsayılan: sistem temasına göre otomatik (`prefers-color-scheme`)
- Sağ üstte manuel açık/koyu geçiş butonu, tercih `localStorage`'da saklanır ve sistem tercihini geçersiz kılar

## Görsel tasarım

- Sade, modern arayüz; bubble-style mesaj balonları (gönderen bazlı renk/hizalama)
- Masaüstü: sol sidebar (oda listesi) + sağ ana panel (mesajlar)
- Mobil: tek panelli tam ekran, oda listesi ayrı görünüm, geri butonuyla geçiş
- Responsive, framework'süz vanilla HTML/CSS/JS

## Docker / Dağıtım

- Multi-stage `Dockerfile`: builder stage'de Go derlemesi (`CGO_ENABLED=0`), final stage `scratch` — statik binary, imaj boyutu tahmini ~10-15MB
- `docker-compose.yml`: port mapping, `/data` volume, `NAMES` ve dosya limiti gibi ayarlar env var ile
- Bellek ayak izini sınırlamak için `GOGC`/`GOMEMLIMIT` env var'ları desteklenir

## Güvenlik

- Kimlik doğrulama yok; erişim tamamen ev ağı güvenine dayanır
- Uygulama sadece LAN IP'sinde dinler (dışa açık port yönlendirmesi kullanıcı sorumluluğunda, varsayılan olarak önerilmez)

## Test yaklaşımı

- Go tarafında: oda/mesaj/dosya CRUD ve temizlik job'ı için unit testler (SQLite in-memory ile)
- WebSocket broadcast mantığı için entegrasyon testi (birden fazla mock client bağlanıp mesaj alışverişi doğrulanır)
- Frontend için manuel/tarayıcı testi (framework'süz, otomatik test kapsamı düşük öncelik)
