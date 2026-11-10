# Ev Chat v2 — tasarım

Tarih: 2026-11-10. Durum: kullanıcı incelemesinde.

## Amaç

Ev Chat'i bir hanenin günlük kullandığı, telefonda yerel uygulama gibi
hissettiren bir sohbet uygulamasına çevirmek: güzel ve tutarlı arayüz,
telefona kurulabilen PWA, uygulama kapalıyken bildirim ve modern sohbet
etkileşimleri.

**Kullanıcının söyledikleri:** daha iyi görünsün, iyi bir ev içi chat
uygulaması gibi olsun, PWA olsun. Kapsam: temel sohbet + Web Push + mesaj
etkileşimi. Ev araçları (paylaşılan liste) bu pakette yok. Görsel kararlar
bana bırakıldı.

**Varsayımlar:** kullanıcılar aynı evde yaşayan birkaç kişi ve ara sıra
misafir; ağırlıklı kullanım telefondan. Uygulama Pi üzerinde Docker'da,
Cloudflare arkasında HTTPS ile yayında.

**Başarı ölçütü:**
- Android ve iOS'ta "Ana ekrana ekle" ile kurulur, kendi ikonu ve tam ekranıyla açılır.
- Uygulama kapalıyken yeni mesaj telefona bildirim olarak düşer, dokununca ilgili oda açılır.
- 10 000 mesajlık odada açılış ilk 50 mesajla anında olur.
- Oda listesi hangi odada ne olduğunu (son mesaj, okunmamış sayısı) tek bakışta gösterir.
- Pi'de bellek GOMEMLIMIT=64MiB hedefinde kalır.

## Kapsam dışı

Ev araçları (liste/not), sesli mesaj, arama, uçtan uca şifreleme,
thumbnail üretimi, okundu bilgisinin diğer kişilere gösterilmesi
("görüldü"), çoklu dil.

## Ortam kısıtları (Cloudflare)

- Ücretsiz planda istek gövdesi 100 MB ile sınırlı. `MAX_FILE_SIZE` bundan
  büyükse yükleme Cloudflare'de 413 ile kesilir; istemci bu durumda
  "Dosya çok büyük (en fazla N MB)" der. `/api/config` zaten limiti veriyor.
- Cloudflare WebSocket'i ~100 sn boşta kapatır; sunucunun 30 sn ping'i yeterli.
- Statik dosyalar CDN'de önbelleğe alınabilir; tüm asset URL'leri sürüm
  damgası taşır (aşağıda "Ön yüz yapısı").
- Uygulama internete açık. Misafir erişimine açılmış oda internetten herkesçe
  görülebilir. Bu pakette kod değişikliği yok; README'ye "misafir erişimi
  açıksa Cloudflare Access önerilir" notu eklenir ve `design.md`'deki
  "public internet deployment" kapsam dışı maddesi bu gerçeğe göre güncellenir.

## Görsel yön: "buzdolabı magnetleri"

Bir evin ortak iletişim yüzeyi buzdolabı kapısıdır: renkli magnetler, altında
notlar. Tasarım bunu tek bir yerde kullanır: **her odanın kendi rengi var**.
Bu renk oda avatarında (yuvarlak "magnet"), sohbet başlığındaki ince şeritte,
o odadaki kendi mesaj balonlarında ve okunmamış rozetinde görünür. Kalan her
şey sakin ve nötr. Böylece "Mutfak" hep hardal, "Aile" hep gül olur ve
kişi hangi odada olduğunu renkten bilir.

Oda rengi, oda id'sinden sabit bir paletten seçilir (şema değişikliği yok).
Oda adı emoji ile başlıyorsa avatarda o emoji, değilse adın ilk harfi durur.

### Renk

Açık tema (porselen):

| Ad | Hex | Rol |
|---|---|---|
| porcelain | `#F2F4F1` | sayfa zemini |
| paper | `#FFFFFF` | karşı taraf balonu, paneller |
| ink | `#1E2A2C` | metin |
| slate | `#5E6B6D` | ikincil metin, zaman |
| line | `#DDE2DE` | ayraçlar, kenarlıklar |

Varsayılan tema koyu (kullanıcı kararı, 2026-11-10); açık tema hesap
başlığındaki düğmeyle seçilir ve tercih saklanır.

Koyu tema: zemin `#172022`, panel `#202B2E`, metin `#E6ECEA`, ikincil
`#93A19F`, çizgi `#2E3B3E`.

Magnet paleti (oda renkleri). Balon metni renk başına sabit; oranlar WCAG
formülüyle hesaplandı, hepsi AA (4.5:1) üstünde:

| Ad | Hex | Balon metni | Kontrast |
|---|---|---|---|
| mustard | `#D9A21B` | ink | 6.4 |
| rose | `#B23A5E` | beyaz | 5.7 |
| moss | `#4A7531` | beyaz | 5.4 |
| sky | `#256C9C` | beyaz | 5.7 |
| plum | `#8A4F8F` | beyaz | 5.8 |
| teal | `#1D7067` | beyaz | 5.9 |

### Tipografi

- Başlıklar ve oda adları: **Bricolage Grotesque** (değişken, Latin Extended
  — Türkçe karakterler dahil), kendi sunucumuzdan woff2. Google Fonts'a
  istek yok.
- Gövde ve mesaj metni: sistem fontu (`system-ui`). Mesaj metninde okunurluk
  ve hız öncelikli.
- Ölçek: 13 / 15 / 17 / 22 / 28 px. Mesaj metni 16 px (iOS'ta odaklanınca
  zoom yapmaması için giriş alanı da 16 px).

### Yerleşim

Telefon (ana hedef), iki ekran:

```
┌──────────────────────────┐   ┌──────────────────────────┐
│ Ev Chat            ⚙  👤 │   │ ‹  ● Mutfak          ⋯   │
├──────────────────────────┤   │━━━━━━━━━━━━━━━━━━━━━━━━━━│ ← oda rengi şerit
│ (🍳) Mutfak       14:02  │   │          Bugün           │
│      Ayşe: ekmek aldım ③ │   │ Ayşe                     │
│ (A)  Aile         dün    │   │ ┌──────────────┐         │
│      Sen: tamam          │   │ │ ekmek aldım  │ 14:02   │
│ (📦) Kargo        Pzt    │   │ └──────────────┘         │
│      📷 Fotoğraf         │   │            ┌───────────┐ │
│                          │   │            │ süper 👍  │ │ ← oda renginde
│                          │   │            └───────────┘ │
│                          │   │  Ayşe yazıyor…           │
│                          │   ├──────────────────────────┤
│                          │   │ ＋ │ Mesaj yaz…   │  ➤   │
└──────────────────────────┘   └──────────────────────────┘
```

Masaüstü (≥ 900 px): solda 320 px oda listesi, sağda sohbet; aynı bileşenler.

- Oda listesi satırı: magnet avatar (44 px), oda adı, son mesaj önizlemesi
  (gönderen + kısaltılmış metin ya da "📷 Fotoğraf" / "📎 dosya adı"),
  zaman, okunmamış rozeti. Okunmamışı olan oda adı kalın.
- Mesajlar: aynı kişinin 5 dakika içindeki ardışık mesajları gruplanır
  (isim yalnız ilk balonda, köşe yuvarlamaları gruba göre). Gün ayracı
  ("Bugün", "Dün", "12 Kasım Salı"). Kendi mesajın sağda, oda renginde;
  diğerleri solda, paper renginde ve gönderen adıyla.
- Yazma alanı: tek satırdan büyüyen textarea (en fazla 5 satır), solda ＋
  (dosya/fotoğraf), sağda gönder. Masaüstünde Enter gönderir, Shift+Enter
  satır atlatır; telefonda Enter satır atlatır.
- Güvenli alanlar: `env(safe-area-inset-*)` başlıkta ve yazma alanında;
  klavye açılınca yazma alanı görünür kalır (`100dvh` + `visualViewport`).
- Etkileşim: mesaja uzun basma (telefon) ya da üzerine gelip ⋯ (masaüstü)
  bir eylem menüsü açar: tepki satırı + Yanıtla / Kopyala / Düzenle / Sil.

### Hareket

Tek bilinçli an: yeni mesaj balonu 120 ms'de aşağıdan yerine oturur.
Eylem menüsü ve resim görüntüleyici açılış/kapanışta kısa geçiş kullanır.
`prefers-reduced-motion` açıksa hepsi kapanır. Başka süsleme hareketi yok.

### Metinler

Kısa ve eylem adlı: "Gönder", "Yanıtla", "Sil", "Düzenlendi", "Bu mesaj
silindi", "Önceki mesajlar", boş oda için "Henüz mesaj yok. İlk mesajı sen
yaz." Hatalar ne olduğunu ve ne yapılacağını söyler: "Mesaj gönderilemedi.
Bağlantını kontrol edip tekrar dene."

## Özellikler

### 1. Sayfalama

- `GET /api/rooms/{id}/messages?limit=50&before=<id>` ve `?after=<id>`.
  Parametresiz: son 50. `limit` en fazla 100. Sıralama `id`; yanıt artan
  sırada dizi (biçim değişmez).
- İstemci: açılışta son 50; listenin tepesine yaklaşınca (IntersectionObserver)
  `before=en küçük id` ile önceki sayfa, scroll konumu korunarak. Yeniden
  bağlanma ve `resumeIfStale` artık `after=son görülen id` ile artımlı
  çeker; dolu sayfa gelirse tekrarlar.
- `roomLoadToken`, `seenMessageIds`, `pendingMessages` korunur.

### 2. Okunmamış ve oda listesi önizlemesi

- Tablo `room_reads(user_id, room_id, last_read_message_id)`, PK
  `(user_id, room_id)`, user ve room silinince cascade.
- `/api/rooms` her oda için ek alanlar: `unread_count`, `latest_message_id`,
  `last_message` (`sender_name`, `preview`, `created_at`; boş odada `null`).
  Liste son mesaj zamanına göre yeniden eskiye sıralanır.
- Satırı olmayan kullanıcı/oda için ilk listelemede `last_read` o anki son
  id'ye ayarlanır (geçmiş "okunmamış" sayılmaz).
- `POST /api/rooms/{id}/read {"message_id": n}` yalnız ileri taşır; erişim
  `CanViewRoom` ile kontrol edilir. İstemci açık oda görünürken ve en alttayken
  bildirir (500 ms debounce).
- Canlılık: WebSocket oda başına kalır. Oda listesi uygulama odağa dönünce,
  açık oda değişince ve görünürken 20 sn'de bir yenilenir. Push bildirimi
  gelince (aşağıda) service worker açık sekmeye haber verir, liste anında
  yenilenir; pratikte gecikme yalnız push'u kapatmış kullanıcıda olur.
- Misafir: `localStorage` `chatLastRead:<roomId>`; yalnız nokta
  (`latest_message_id > lastRead`), sayı yok.
- Uygulama ikonu rozeti: destekleyen platformda `navigator.setAppBadge(toplam)`.

### 3. Resim önizleme ve görüntüleyici

- `GET /api/files/{id}?inline=1`: sunucu ilk 512 baytı `http.DetectContentType`
  ile koklar; png/jpeg/gif/webp ise `Content-Disposition: inline`,
  `X-Content-Type-Options: nosniff`, doğru `Content-Type`. Değilse eski
  `attachment` davranışı. SVG ve HEIC her zaman ek olarak iner.
- `fileResponse.is_image`: `original_name` uzantısından (png, jpg, jpeg,
  gif, webp). Yalnız arayüz için; güvenlik sunucudaki koklamada.
- Balonda `<img loading="lazy">`, en fazla 260×320 px, yuvarlatılmış.
  Yüklenince kullanıcı alttaysa yeniden alta kayar. `onerror` → `📎 ad` linki.
- Dokununca tam ekran görüntüleyici: koyu arka plan, resim ortada, kapat,
  indir ve (destekleniyorsa) paylaş düğmesi; Esc ve aşağı kaydırma kapatır.
- Yeni resim gönderirken yazma alanının üstünde yükleme ilerlemesi
  (XHR progress) görünür.

### 4. Yazıyor göstergesi

- İstemci yazarken socket'e en fazla 3 sn'de bir `{"event":"typing"}` gönderir.
- Sunucu, `readPump`'ta bu frame'i tanır ve aynı odadaki diğer istemcilere
  `{"event":"typing","name":"Ayşe"}` yayar (gönderen hariç). Uygulama
  internete açık olduğu için kısıtlar sunucuda: bağlantıda `CanWriteRoom`
  yoksa typing yok sayılır; bağlantı başına 2 sn'de en fazla bir yayın,
  frame boyutu en fazla 256 bayt (`SetReadLimit`). İsim bağlantı
  kurulurken belirlenir: giriş yapmışsa kullanıcı adı, misafirse
  `?guest_name=` ile `resolveSender` kuralı.
- Alıcı 5 sn içinde yenisi gelmezse göstergeyi kaldırır; o kişiden mesaj
  gelince hemen kaldırır. Yazamayan (salt okur) misafir typing gönderemez.

### 5. Mesaj etkileşimi

Şema (migration ile, `columnExists` kalıbı):

- `messages.sender_user_id INTEGER NULL` (giriş yapmış gönderen; misafirde NULL).
  Migration geçmişi doldurur: `sender_name` bir `username` ile birebir eşleşen
  mesajlara o kullanıcının id'si yazılır (`(misafir)` ekli adlar eşleşmez).
- `messages.reply_to_id INTEGER NULL REFERENCES messages(id) ON DELETE SET NULL`
  (`foreign_keys = ON` açık; bu olmadan, yanıtlanmış bir dosya mesajı
  süresi dolunca silinemez ve temizlik takılır).
- `messages.edited_at INTEGER NULL`, `messages.deleted_at INTEGER NULL`
- Tablo `message_reactions(message_id, reactor_key, emoji, created_at)`,
  PK `(message_id, reactor_key, emoji)`, mesaj silinince cascade.
  `reactor_key`: `u:<user_id>` ya da `g:<misafir adı>`.

Kurallar:

- **Yanıtla:** `POST .../messages` ve dosya yüklemede `reply_to_id`
  (aynı odada olmalı). Yanıtta `reply_to: {id, sender_name, preview}`;
  hedef silinmişse önizleme "Silinmiş mesaj". Balonda alıntıya dokununca
  o mesaja kayar (yüklü değilse yalnız alıntı görünür).
- **Düzenle:** `PATCH /api/messages/{id} {"content"}`; yalnız metin mesajı,
  yalnız sahibi (`sender_user_id == ac.UserID`). Balonda "düzenlendi".
- **Sil:** `DELETE /api/messages/{id}`; sahibi ya da admin. Yumuşak silme:
  `deleted_at` dolar, içerik boşalır, tepkiler silinir; dosya mesajıysa tek
  işlemde önce `messages.file_id` NULL yapılır, sonra `files` satırı silinir,
  en son dosya diskten kaldırılır (mevcut `DeleteFile` mesajı sert sildiği
  için burada kullanılmaz). Balon "Bu mesaj silindi" olur.
- Süresi dolan dosyalar (`FILE_RETENTION_DAYS`) bugünkü gibi mesajıyla
  birlikte sert silinir; ona verilmiş yanıtların `reply_to_id`'si NULL olur
  ve alıntı "Silinmiş mesaj" gösterir.
- Misafir mesajları düzenlenemez/silinemez (misafir kimliği doğrulanamaz);
  admin silebilir.
- **Tepki:** `PUT /api/messages/{id}/reactions/{emoji}` ekler,
  `DELETE` aynısı kaldırır. Sabit küme: 👍 ❤️ 😂 😮 😢 🙏. Yazma yetkisi
  (`CanWriteRoom`) gerekir. Mesaj yanıtında
  `reactions: [{emoji, count, mine}]`.

WebSocket olayları: bugün socket çıplak mesaj JSON'u yayıyor ve
`messageResponse` zaten `type` alanını (`text`/`file`) kullanıyor. Yeni
olaylar ayrı bir `event` alanıyla gelir:

- yeni mesaj: değişmez (çıplak mesaj, `event` yok) — eski istemciler bozulmaz
- `{"event":"message_updated","message":{…}}` (düzenleme, silme, tepki değişimi)
- `{"event":"typing","name":"…"}`

`mine` alıcıya göre değişir; yayında `reactions` yalnız `{emoji, count,
reactor_keys}` taşır, istemci `mine`'ı kendi anahtarından hesaplar.

### 6. PWA

- İkonlar: yeni magnet temalı ikon; `icon.svg`'den PNG 192, 512, maskable 512
  ve `apple-touch-icon` 180 (iOS SVG kabul etmez) üretilip repoya eklenir.
  Manifest'e PNG'ler, `theme_color`/`background_color` yeni palete göre,
  `shortcuts` yok (oda listesi dinamik).
- Kurulum: Android/masaüstünde `beforeinstallprompt` yakalanır, hesap
  menüsünde "Uygulamayı yükle" düğmesi. iOS Safari'de (standalone değilse)
  bir kez kapatılabilir ipucu: "Paylaş → Ana Ekrana Ekle". Push yalnız kurulu
  uygulamada çalıştığı için iOS'ta bildirim ayarı bu ipucuna bağlanır.
- Service worker: kabuk önbelleği yeni dosyaları (modüller, font, ikonlar)
  içerir; `/api/` ve `/ws/` önbelleğe alınmaz (değişmez). Çevrimdışıyken kabuk
  açılır, üstte "Bağlantı yok, yeniden deneniyor" şeridi görünür.
- Derin link: `/?room=<id>` uygulamayı o odada açar (bildirim tıklaması
  ve paylaşım için).

### 7. Web Push

- Bağımlılık: `github.com/SherClockHolmes/webpush-go` (VAPID + şifreleme).
- VAPID anahtarları ilk açılışta üretilir, `DATA_DIR/vapid.json`'a yazılır.
  `VAPID_SUBJECT` ortam değişkeni (`mailto:` ya da `https:` URL). Apple'ın push
  servisi geçersiz subject'i reddedebildiği için varsayılan değer ve
  kütüphanenin `mailto:` önekleme davranışı uygulamada iOS cihazla doğrulanır;
  tanımlı değilse açılışta uyarı loglanır.
- Yalnız giriş yapmış kullanıcılar abone olabilir (misafirin kalıcı kimliği yok).
- Tablolar: `push_subscriptions(id, user_id, endpoint UNIQUE, p256dh, auth,
  created_at)`, `room_mutes(user_id, room_id)` PK ikisi, cascade.
- Uç noktalar: `GET /api/push/key`, `POST /api/push/subscribe`,
  `DELETE /api/push/subscribe`, `PUT|DELETE /api/rooms/{id}/mute`.
  `/api/rooms` yanıtına `muted` eklenir.
- Gönderim: yeni mesaj kaydedilince arka planda, odayı görebilen ve gönderen
  olmayan, odayı sessize almamış ve o odayı şu an **görünür** bir socket ile
  izlemeyen kullanıcıların tüm aboneliklerine.
  - "Açık socket" yetmez: telefonlar arka plandaki socket'i kapatmadan
    dondurur (sunucu bunu 60 sn okuma süresi dolana kadar açık sanır) ve
    masaüstünde açık unutulmuş bir sekme o odanın tüm telefon bildirimlerini
    keserdi.
  - Bu yüzden istemci `visibilitychange`'te `{"event":"visibility","visible":bool}`
    gönderir; hub istemciyi `user_id` ve `visible` bayrağıyla tutar ve yalnız
    görünür socket bildirimi bastırır. Bayrak bağlantı açılırken `true` başlar.
  - Bastırma service worker'da yapılmaz: Safari her push için görünür bildirim
    ister (`userVisibleOnly`), göstermeyen siteden izni geri alabilir. Eşzamanlılık en fazla 4 gönderim; 404/410 dönen abonelik silinir.
  Sunucu kapanırken bekleyen gönderimler 5 sn içinde bırakılır.
- Yük: `{room_id, room_name, sender_name, preview}` (önizleme 120 karakter;
  dosyada "📷 Fotoğraf" / "📎 dosya adı").
- Service worker: `push` → bildirim (başlık oda adı, gövde "Ayşe: …",
  `tag: room-<id>` ile aynı odanın bildirimleri tek kartta birikir);
  `notificationclick` → açık pencereyi odaklayıp odaya geçirir ya da
  `/?room=<id>` açar. Açık sekmelere `postMessage` ile oda listesini
  yenilet.
- Arayüz: hesap menüsünde "Bildirimler" anahtarı (izin iste + abone ol),
  sohbet başlığındaki ⋯ menüsünde "Bu odayı sessize al".
- Mevcut sekme içi `new Notification` kaldırılır; push varken çift bildirim olmasın.
  Push'u kapatmış kullanıcıda sekme arka plandayken mevcut davranış sürer.

## Ön yüz yapısı

`app.js` 833 satır ve bu paketle ikiye katlanır. Derleme adımı eklenmeden
yerel ES modüllerine bölünür: `app.js` (giriş, durum), `api.js` (fetch
sarmalayıcıları), `socket.js`, `rooms.js`, `messages.js` (render, gruplama,
etkileşim menüsü), `viewer.js`, `push.js`, `install.js`.

Modül içi `import` URL'leri de sürüm taşımalı; `StaticHandler` bugün
`__ASSET_VERSION__` yer tutucusunu yalnız HTML'de değiştiriyor. `.js` ve
`.css` dosyalarında da değiştirecek şekilde genişletilir
(`import { … } from './api.js?v=__ASSET_VERSION__'`). `sw.js` istisna:
kayıt URL'si zaten sürümlü.

CSS: tek `style.css`, renkler `:root` token'ları, koyu tema
`prefers-color-scheme` + mevcut `data-theme` geçişi ile.

## Hata durumları

- Fetch hataları kullanıcıya kısa mesajla; gönderilemeyen mesaj metni yazma
  alanına geri konur (bugünkü davranış).
- 413 (Cloudflare ya da sunucu limiti) ayrı mesaj alır.
- Silinmiş/süresi dolmuş dosya: resim `onerror` ile linke döner; link 404 verir.
- Push gönderim hataları loglanır, mesaj kaydını etkilemez.
- Yetkisiz düzenleme/silme/tepki: 403; istemci menüde o eylemi hiç göstermez.

## Test

TDD, `go test ./...`:

- db: sayfalama sınırları (boş oda, tam sayfa, `before`/`after` uçları),
  `room_reads` yalnız ileri, unread sayımı ve ilk listelemede başlatma,
  son mesaj önizlemesi, yumuşak silme, tepki ekle/kaldır/tekrar,
  migration'ın eski şemada çalışması.
- api: parametre doğrulama, `CanViewRoom`/`CanWriteRoom` kontrolleri,
  sahiplik kuralları (sahip, admin, başkası, misafir), `inline=1` için gerçek
  resim ve uzantısı `.png` olan HTML, push abonelik CRUD, sessize alma,
  push alıcı seçimi (gönderen, sessize alan, açık socket'i olan hariç) —
  gönderici arayüzü sahte ile.
- ws: typing frame'inin gönderen hariç yayılması, yazma yetkisi olmayan
  bağlantının typing'inin yok sayılması, hız sınırı, `visibility` bayrağı ve
  hub'ın "bu kullanıcı odayı görünür izliyor mu" sorgusu.
- static: `.js` içinde sürüm yer tutucusunun değişmesi.
- Ön yüz için test altyapısı yok; telefon ve masaüstü genişliğinde elle
  (açık/koyu tema, iOS ve Android kurulum, push, uzun basma menüsü).

## Uygulama sırası

Her adım kendi commit(ler)i; her adım sonunda uygulama çalışır durumda:

1. Ön yüz modüllere bölünür + `StaticHandler` `.js` sürümleme (davranış aynı).
2. Görsel yenileme: token'lar, font, oda listesi ve sohbet yerleşimi, gruplama,
   gün ayracı, yazma alanı, güvenli alanlar.
3. Sayfalama.
4. Okunmamış + son mesaj önizlemesi + uygulama rozeti.
5. Resim önizleme + görüntüleyici + yükleme ilerlemesi.
6. Yazıyor göstergesi.
7. Mesaj etkileşimi (yanıt, düzenle, sil, tepki).
8. PWA (ikonlar, kurulum, çevrimdışı şerit, derin link).
9. Web Push.
