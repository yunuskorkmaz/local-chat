# Ev Chat v2 — Faz 1 Uygulama Planı

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Ev Chat'e yeni görsel kimlik (koyu tema varsayılan), mesaj sayfalama, okunmamış sayacı + son mesaj önizlemesi ve satır içi resim önizleme + görüntüleyici eklemek.

**Architecture:** Go sunucusunda `db` katmanına sayfalı mesaj sorgusu, `room_reads` tablosu ve oda özetleri; `api` katmanında yeni sorgu parametreleri, `/read` uç noktası ve `?inline=1`. Ön yüz derleme adımı olmadan yerel ES modüllerine bölünür; `StaticHandler` sürüm yer tutucusunu `.js`/`.css` içinde de değiştirir.

**Tech Stack:** Go 1.26 `net/http`, `modernc.org/sqlite`, gorilla/websocket, vanilla JS (ES modules), tek `style.css`.

**Spec:** `docs/superpowers/specs/2026-11-10-home-chat-v2-design.md` (Faz 1 = spec "Uygulama sırası" adım 1–5).

## Global Constraints

- Kod tanımlayıcıları İngilizce; kod yorumları, arayüz metni, commit mesajları Türkçe.
- Yeni Go bağımlılığı yok (Faz 1'de).
- `/api/` ve `/ws/` service worker'da önbelleğe alınmaz (değişmez).
- Asset URL'leri `?v=__ASSET_VERSION__` taşır; modül `import`'ları dahil.
- Varsayılan tema koyu: kayıtlı tercih yoksa `data-theme="dark"`. Kullanıcı açığa geçebilir; tercih `localStorage.chatTheme`.
- Açık tema: porcelain `#F2F4F1`, paper `#FFFFFF`, ink `#1E2A2C`, slate `#5E6B6D`, line `#DDE2DE`.
- Koyu tema: zemin `#172022`, panel `#202B2E`, metin `#E6ECEA`, ikincil `#93A19F`, çizgi `#2E3B3E`.
- Magnet paleti (sıra sabit, indeks = `roomId % 6`): mustard `#D9A21B`/ink metin, rose `#B23A5E`/beyaz, moss `#4A7531`/beyaz, sky `#256C9C`/beyaz, plum `#8A4F8F`/beyaz, teal `#1D7067`/beyaz.
- Font: Bricolage Grotesque (değişken, latin + latin-ext woff2) `web/fonts/` altından; gövde `system-ui`. Ölçek 13/15/17/22/28 px; mesaj ve giriş alanı 16 px.
- Sayfa: varsayılan `limit` 50, en fazla 100.
- Okundu bildirimi debounce 500 ms; oda listesi yenileme 20 sn (sayfa görünürken).
- Resim uzantıları: png, jpg, jpeg, gif, webp. Koklanan izinli MIME: `image/png`, `image/jpeg`, `image/gif`, `image/webp`.
- Balondaki resim en fazla 260×320 px.
- Mesaj gruplama penceresi: aynı gönderen, 5 dakika (300 sn).
- Hareket yalnız: yeni balon 120 ms giriş; menü/görüntüleyici geçişi; `prefers-reduced-motion` hepsini kapatır.
- Pi bellek hedefi GOMEMLIMIT=64MiB: sunucuda resim işleme yok.

## Review Focus

1. Tam 50 mesajlı oda: "önceki sayfa" boş döner ve gözlemci bir daha istek atmaz (sonsuz döngü yok) — Task 4.
2. Önceki sayfa yüklenirken socket'ten yeni mesaj gelir: yeni mesaj altta, eski sayfa üstte, tekrar yok, scroll konumu kaymaz — Task 4.
3. Uzun süre çevrimdışı kalıp >100 yeni mesajla dönen istemci hepsini `after` döngüsüyle alır — Task 4.
4. Kullanıcının kendi gönderdiği mesajlar kendisine okunmamış sayılmaz — Task 5.
5. Uzantısı `.png` olan HTML dosyası `?inline=1` ile istense bile `attachment` iner — Task 7.

---

## Dosya yapısı

| Dosya | Sorumluluk |
|---|---|
| `internal/api/static.go` | sürüm damgası HTML + `.js` + `.css` |
| `internal/db/messages.go` | `ListMessagesPage` (eski `ListMessages` kaldırılır) |
| `internal/db/reads.go` (yeni) | `MarkRoomRead`, `ListRoomSummaries`, önizleme metni |
| `internal/db/files.go` | `IsImageName` |
| `internal/db/schema.go`, `migrate.go` | `room_reads` tablosu |
| `internal/api/messages.go` | sayfa parametreleri, `fileResponse.is_image` |
| `internal/api/rooms.go` | oda özet alanları, `MarkReadHandler` |
| `internal/api/files.go` | `?inline=1` koklama |
| `cmd/server/main.go` | `POST /api/rooms/{roomID}/read` rotası |
| `web/app.js` | giriş noktası: init, oturum, modal bağlama |
| `web/state.js` | paylaşılan `state` nesnesi, rol yardımcıları |
| `web/api.js` | fetch sarmalayıcıları |
| `web/socket.js` | bağlanma, yeniden bağlanma, nesil sayacı |
| `web/rooms.js` | oda listesi render, magnet renk/avatar, okunmamış, yenileme |
| `web/messages.js` | mesaj render, gruplama, gün ayracı, sayfalama, okundu bildirimi |
| `web/viewer.js` | tam ekran resim görüntüleyici |
| `web/composer.js` | yazma alanı, dosya yükleme + ilerleme |
| `web/admin.js` | kullanıcı yönetimi ve oda erişimi modalları (mevcut kod taşınır) |
| `web/style.css` | yeni token'lar ve bileşen stilleri |
| `web/fonts/` | Bricolage Grotesque woff2 + `OFL.txt` |
| `web/index.html`, `web/sw.js` | modül script'i, font preload, kabuk listesi |

---

### Task 1: Statik sürümleme ve ES modüllerine bölme

**Files:**
- Modify: `internal/api/static.go`, `internal/api/static_test.go`
- Create: `web/state.js`, `web/api.js`, `web/socket.js`, `web/rooms.js`, `web/messages.js`, `web/composer.js`, `web/admin.js`
- Modify: `web/app.js`, `web/index.html`, `web/sw.js`

**Interfaces:**
- Produces: `state` (export, `web/state.js`) — mevcut alanlarla aynı; `isGuest()`, `isAdmin()`, `isLoggedIn()`, `guestName()`, `myName()`, `isMine(msg)` (export, `state.js`).
- Produces: `renderMessage(msg) -> boolean`, `loadMessages(roomId, {replace}) -> Promise<void>` (export, `messages.js`); `connectSocket(roomId)`, `disconnectSocket()`, `socketIsOpen()` (export, `socket.js`); `loadRooms() -> Promise<void>`, `renderRoomList()` (export, `rooms.js`).
- Bu task davranış değiştirmez; yalnız taşıma.

- [ ] **Step 1: Failing test** — `internal/api/static_test.go`:

```go
func TestStaticHandler_StampsAssetVersionIntoJSAndCSS(t *testing.T) {
	dir := writeWebDir(t)
	os.WriteFile(filepath.Join(dir, "mod.js"), []byte(`import './api.js?v=__ASSET_VERSION__';`), 0o644)
	os.WriteFile(filepath.Join(dir, "style.css"), []byte(`@font-face{src:url(/fonts/a.woff2?v=__ASSET_VERSION__)}`), 0o644)
	handler := StaticHandler(dir)
	for _, p := range []string{"/mod.js", "/style.css"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, p, nil))
		// 200, gövdede placeholder yok, "?v=" var
		// Content-Type: .js -> "text/javascript; charset=utf-8", .css -> "text/css; charset=utf-8"
	}
}
```

`TestStaticHandler_ServesPlainAssets` aynı kalır (yer tutucusuz `.js` birebir döner).

- [ ] **Step 2:** `go test ./internal/api -run StaticHandler` → yeni test FAIL (placeholder değişmedi).
- [ ] **Step 3:** `serveVersionedHTML`'i `serveVersioned(w, r, dir, name, version, contentType string) bool` yap; `.html`, `.js`, `.css` uzantıları için çağır, Content-Type'ı uzantıdan ver. `sw.js` hariç tutulmaz (yer tutucu içermiyor, birebir döner).
- [ ] **Step 4:** `go test ./internal/api` → PASS.
- [ ] **Step 5:** `app.js`'i tabloya göre modüllere taşı. Her modül diğerini `import { … } from './x.js?v=__ASSET_VERSION__'` ile alır. `index.html`: `<script type="module" src="/app.js?v=__ASSET_VERSION__">`. `sw.js` `SHELL_ASSETS`'e yeni dosyaları ekle, `SHELL_CACHE`'i `app-shell-v2` yap. Döngüsel import gerekiyorsa çağrıyı `state.js`'e kaydedilen geri çağırma ile kır (ör. `state.onRoomsChanged`).
- [ ] **Step 6: Elle doğrulama** — `go run ./cmd/server` (gerekli env için `.env.example`), tarayıcıda: giriş, oda açma, mesaj gönderme, dosya yükleme, sekme arka plana alıp dönünce mesajların gelmesi, misafir modu. Konsolda hata yok.
- [ ] **Step 7: Commit** — `refactor: ön yüzü ES modüllerine böl, js/css sürüm damgası`

### Task 2: Görsel yenileme

**Files:**
- Modify: `web/style.css` (yeniden yazılır), `web/index.html`, `web/rooms.js`, `web/messages.js`, `web/composer.js`, `web/state.js`, `web/manifest.json` (`theme_color`, `background_color` = `#172022`), `web/index.html` `<meta name="theme-color">` = `#172022`
- Create: `web/fonts/bricolage-grotesque-latin-wght-normal.woff2`, `web/fonts/bricolage-grotesque-latin-ext-wght-normal.woff2`, `web/fonts/OFL.txt`

**Interfaces:**
- Produces: `roomColor(roomId) -> {bg: string, fg: string}` ve `roomAvatar(name) -> {emoji: string|null, letter: string}` (export, `rooms.js`). `roomAvatar`: ad `\p{Extended_Pictographic}` ile başlıyorsa ilk grafem emoji, değilse adın ilk harfi `toLocaleUpperCase('tr-TR')`.
- Produces: `groupPosition(prev, msg) -> {startsGroup: boolean, newDay: boolean}` (export, `messages.js`) — `startsGroup` gönderen farklıysa ya da `msg.created_at - prev.created_at > 300`; `newDay` yerel takvim günü değiştiyse; `prev` yoksa ikisi de `true`.
- Produces: `dayLabel(unixSeconds, now = Date.now()) -> string` — "Bugün", "Dün", aksi halde `toLocaleDateString('tr-TR', {day:'numeric', month:'long', weekday:'long'})`.
- Açık sohbetin rengi `#chat-panel` üzerinde `--room` ve `--room-text` CSS değişkenleriyle verilir.

- [ ] **Step 1:** Fontları indir: `https://cdn.jsdelivr.net/npm/@fontsource-variable/bricolage-grotesque@5/files/bricolage-grotesque-latin-wght-normal.woff2` ve `…-latin-ext-wght-normal.woff2`; lisansı paketteki `LICENSE`'tan `OFL.txt` olarak kaydet. `ğ ş ı İ ç ö ü` glifleri latin-ext'te; `@font-face` `unicode-range` ile ikiye ayrılır.
- [ ] **Step 2:** `style.css`: Global Constraints'teki token'lar `:root` (koyu varsayılan) ve `:root[data-theme="light"]`; `prefers-color-scheme` bloğu kaldırılır (varsayılan koyu, tercih açıkça seçilir). `state.js` `applyTheme`: tercih yoksa `dark`.
- [ ] **Step 3:** Yerleşim spec'teki tel çerçeveye göre: oda satırı (44 px magnet avatar, ad, önizleme satırı, zaman, rozet yeri), sohbet başlığı (geri, 34 px avatar, ad, alt kenarda 3 px `--room` şerit), balonlar (kendi: `--room` zemin, `--room-text` metin, sağda; diğer: panel + çizgi, solda, grup başında gönderen adı), gün ayracı, ≥900 px'te 320 px sol panel. Güvenli alan: başlık ve yazma alanında `env(safe-area-inset-*)`; uygulama kabı `height: 100dvh`.
- [ ] **Step 4:** Yazma alanı `<textarea id="message-input" rows="1">`: içerikle 5 satıra kadar büyür. `(pointer: fine)` ise Enter gönderir, Shift+Enter satır; aksi halde Enter satır atlatır. Boş odada liste içinde "Henüz mesaj yok. İlk mesajı sen yaz." gösterilir.
- [ ] **Step 5:** `renderMessage` gruplama ve gün ayracını `groupPosition` ile uygular; son render edilen mesajı `state.lastRendered`'da tutar (Task 4 eski sayfa eklerken bunu ayrıca ele alır). Yeni balon 120 ms `translateY(6px)→0` + opaklık; `@media (prefers-reduced-motion: reduce)` kapatır.
- [ ] **Step 6: Elle doğrulama** — 390 px ve 1280 px genişlik, koyu ve açık tema, iOS Safari'de giriş alanına odaklanınca zoom yok, klavye açıkken yazma alanı görünür. Odak halkası klavye ile görünür.
- [ ] **Step 7: Commit** — `feat: yeni görsel tasarım ve koyu varsayılan tema`

### Task 3: Sayfalı mesaj sorgusu ve API

**Files:**
- Modify: `internal/db/messages.go`, `internal/db/messages_test.go`, `internal/api/messages.go`, `internal/api/messages_test.go`

**Interfaces:**
- Produces: `type MessagePage struct { Before, After int64; Limit int }` ve `ListMessagesPage(conn *sql.DB, roomID int64, p MessagePage) ([]MessageView, error)` — sonuç her zaman `id` artan. `Before > 0`: `id < Before` olanların en yeni `Limit` tanesi. `After > 0`: `id > After` olanların en eski `Limit` tanesi. İkisi de 0: en yeni `Limit`. `ListMessages` kaldırılır; mevcut testler `ListMessagesPage(conn, id, MessagePage{Limit: 100})` kullanır.
- Produces: `GET /api/rooms/{roomID}/messages?limit&before&after` — `limit` yoksa 50, `1..100` dışı → 400 `invalid limit`; `before`/`after` negatif ya da sayı değil → 400; ikisi birden → 400 `before and after are exclusive`.

- [ ] **Step 1: Failing tests** (`internal/db/messages_test.go`), 120 mesajlı odada:
  - `TestListMessagesPage_LatestByDefault`: `{Limit:50}` → 50 kayıt, ilk id = 71. kaydın id'si, son = 120.
  - `TestListMessagesPage_Before`: `{Before: id71, Limit:50}` → 21..70; `{Before: id1, Limit:50}` → boş.
  - `TestListMessagesPage_After`: `{After: id100, Limit:50}` → 101..120 (20 kayıt, artan); `{After: id120}` → boş.
  - `TestListMessagesPage_OtherRoomExcluded`: başka odanın mesajı hiçbir sorguda gelmez.
- [ ] **Step 2:** `go test ./internal/db -run ListMessagesPage` → FAIL (tanımsız).
- [ ] **Step 3:** Uygula. `Before`/varsayılan durumda `ORDER BY m.id DESC LIMIT ?` sonra Go'da ters çevir.
- [ ] **Step 4: Failing tests** (`internal/api/messages_test.go`): `TestListMessagesHandler_Pagination` (60 mesaj: parametresiz 50; `?before=` ilk id ile kalan 10; `?after=` son id ile `[]` — JSON `[]`, `null` değil) ve `TestListMessagesHandler_InvalidParams` tablo testi: `limit=0`, `limit=101`, `limit=x`, `before=-1`, `before=1&after=1` → 400.
- [ ] **Step 5:** Handler'ı uygula; `go test ./...` → PASS.
- [ ] **Step 6: Commit** — `feat: mesajları sayfalı listele`

### Task 4: İstemci sayfalama ve artımlı yenileme

**Files:**
- Modify: `web/messages.js`, `web/socket.js`, `web/app.js` (`resumeIfStale`)

**Interfaces:**
- Consumes: Task 3 uç noktası.
- Produces: `loadOlder(roomId) -> Promise<void>`, `loadNewer(roomId) -> Promise<void>` (export, `messages.js`). `loadMessages(roomId, {replace:true})` ilk sayfayı çeker; `{replace:false}` çağrıları `loadNewer`'a yönlenir.
- `state` ek alanları: `oldestId: number|null`, `newestId: number|null`, `hasOlder: boolean`, `olderLoading: boolean`.

- [ ] **Step 1:** İlk yükleme: `?limit=50`; dönen sayı 50'den azsa `hasOlder=false`. `oldestId`/`newestId` render edilenlerden güncellenir (socket'ten ve POST yanıtından gelen mesajlar `newestId`'yi de ilerletir).
- [ ] **Step 2:** `loadOlder`: listenin başında görünmez bir sentinel; `IntersectionObserver` (rootMargin `200px`) tetikler. `hasOlder` false ya da `olderLoading` true ise çıkar. `?before=oldestId&limit=50`; yanıt boşsa `hasOlder=false`. Mesajlar sentinel'in hemen altına, sıralı eklenir; ekleme öncesi `scrollHeight` farkı kadar `scrollTop` artırılır. Eklenen ilk mesaj ile mevcut ilk mesaj arasındaki gruplama/gün ayracı yeniden hesaplanır. `roomLoadToken` kontrolü burada da uygulanır (oda değiştiyse sonucu at). Yükleme sırasında liste tepesinde "Önceki mesajlar yükleniyor…" satırı.
- [ ] **Step 3:** `loadNewer`: `?after=newestId&limit=100`; 100 geldiyse tekrar (en fazla 10 tur, sonra `replace:true` ile yeniden yükle). Socket `open` (düşmüş bağlantı) ve `resumeIfStale` bunu çağırır. `newestId` null ise `replace:true`.
- [ ] **Step 4: Elle doğrulama (Review Focus 1–3)** — Bir odaya tam 50 mesaj ekleyen geçici bir script (`scratchpad`, repoya girmez) ile: tepeye kaydırınca bir istek, boş yanıt, sonra istek yok (Network sekmesi). 230 mesajlı odada tepeye kaydırırken başka sekmeden mesaj gönder: yeni mesaj altta, tekrar yok, konum kaymıyor. Sunucuyu durdur, 150 mesaj ekle, başlat: istemci yeniden bağlanınca hepsi geliyor.
- [ ] **Step 5: Commit** — `feat: önceki mesajları kaydırınca yükle, yeniden bağlanınca artımlı çek`

### Task 5: Okundu durumu ve oda özetleri (db)

**Files:**
- Modify: `internal/db/schema.go`, `internal/db/files.go`
- Create: `internal/db/reads.go`, `internal/db/reads_test.go`
- Test: `internal/db/files_test.go`, `internal/db/db_test.go`

**Interfaces:**
- Produces: `IsImageName(name string) bool` (`files.go`) — uzantı küçük harfe çevrilip png/jpg/jpeg/gif/webp.
- Produces: `MarkRoomRead(conn *sql.DB, userID, roomID, messageID int64) error` — upsert, değer yalnız artar (`MAX`).
- Produces:

```go
type LastMessage struct {
	SenderName string
	Preview    string
	CreatedAt  int64
}
type RoomSummary struct {
	Room
	UnreadCount     int
	LatestMessageID int64        // boş odada 0
	LastMessage     *LastMessage // boş odada nil
}
func ListRoomSummaries(conn *sql.DB, userID int64, username, role string) ([]RoomSummary, error)
```

  `ListVisibleRooms` ile aynı görünürlük. Sıralama: son mesaj zamanı azalan; mesajı olmayan odalar sonda, `created_at` artan. `role == "admin"|"member"` iken satırı olmayan her görünür oda için önce `INSERT OR IGNORE INTO room_reads … SELECT … COALESCE(MAX(id),0)` (ilk listelemede geçmiş okunmuş sayılır). `UnreadCount`: `id > last_read_message_id AND sender_name != username`. Misafirde (`role == "guest"`) `UnreadCount` 0, tabloya yazılmaz.
- Preview: metin mesajında satır sonları boşluğa çevrilmiş içerik, 80 rune'dan uzunsa 79 rune + "…"; dosya mesajında `IsImageName` ise "📷 Fotoğraf", değilse "📎 " + `original_name`.
- Şema: `CREATE TABLE IF NOT EXISTS room_reads (user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE, room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE, last_read_message_id INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (user_id, room_id));` — `CREATE TABLE IF NOT EXISTS` eski veritabanında da çalışır, migration gerekmez.

- [ ] **Step 1: Failing tests** (`reads_test.go`):
  - `TestListRoomSummaries_FirstListingMarksHistoryRead`: 3 mesajlı oda, üye ilk listede `UnreadCount == 0`; sonra başkası 2 mesaj atar → 2.
  - `TestListRoomSummaries_OwnMessagesNotUnread` (Review Focus 4): üye "Ayşe" kendi adıyla 2 mesaj atar → 0.
  - `TestMarkRoomRead_NeverMovesBackwards`: 5'e işaretle, sonra 3'e → okunan hâlâ 5 (sonraki 4 ve 5 numaralı mesaj sayılmaz).
  - `TestListRoomSummaries_LastMessageAndOrder`: A odası eski, B odası yeni mesajlı, C boş → sıra B, A, C; B'nin `LastMessage.Preview`'u ve `LatestMessageID`'si doğru; C'de `LastMessage == nil`.
  - `TestListRoomSummaries_PreviewForFiles`: `foto.JPG` → "📷 Fotoğraf"; `rapor.pdf` → "📎 rapor.pdf"; 100 rune metin → 80 rune, "…" ile biter.
  - `TestListRoomSummaries_GuestWritesNothing`: misafir listeler; `SELECT COUNT(*) FROM room_reads` = 0.
  - `TestRoomReads_CascadeOnUserDelete`.
  - `files_test.go`: `TestIsImageName` tablo (`a.PNG` true, `a.webp` true, `a.svg` false, `a.heic` false, `png` false).
- [ ] **Step 2:** `go test ./internal/db` → FAIL.
- [ ] **Step 3:** Uygula. Özet sorgusu oda başına alt sorgularla tek SQL; `idx_messages_room_created` yeterli değilse `CREATE INDEX IF NOT EXISTS idx_messages_room_id ON messages(room_id, id)` ekle.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5: Commit** — `feat: oda başına okundu durumu ve son mesaj özeti`

### Task 6: Oda özetleri ve okundu API'si + istemci

**Files:**
- Modify: `internal/api/rooms.go`, `internal/api/rooms_test.go`, `cmd/server/main.go`, `web/rooms.js`, `web/messages.js`, `web/app.js`

**Interfaces:**
- Consumes: Task 5.
- Produces: `roomResponse` ek alanları `unread_count int`, `latest_message_id int64`, `last_message *{sender_name, preview, created_at}` (boşta `null`). `ListRoomsHandler` `ListRoomSummaries` kullanır; `CreateRoomHandler` yanıtında bu alanlar sıfır/null.
- Produces: `MarkReadHandler(conn *sql.DB) http.HandlerFunc` → `POST /api/rooms/{roomID}/read` gövde `{"message_id": n}`; misafir → 204 (hiçbir şey yazmaz); `CanViewRoom` false → 403; `message_id <= 0` → 400; başarı → 204.
- Produces (istemci): `markRead(roomId, messageId)` (500 ms debounce), `startRoomRefresh()` (20 sn, yalnız `visibilityState === 'visible'`), `updateAppBadge()`.

- [ ] **Step 1: Failing tests** (`rooms_test.go`): `TestListRoomsHandler_IncludesSummary` (alanlar ve `null` last_message), `TestMarkReadHandler` tablo: üye kendi odası 204 ve sonraki listede sayı düşer; erişimi olmayan oda 403; `{"message_id":0}` 400; misafir 204 ve `room_reads` boş.
- [ ] **Step 2:** `go test ./internal/api -run 'ListRooms|MarkRead'` → FAIL.
- [ ] **Step 3:** Uygula, rotayı `main.go`'ya ekle. `go test ./...` → PASS.
- [ ] **Step 4:** İstemci:
  - Oda satırı `last_message` önizlemesini (`gönderen: önizleme`; gönderen kendisiyse "Sen") ve zamanı (bugünse `HH:MM`, dünse "dün", 7 gün içindeyse kısa gün adı, aksi halde `d MMM`) gösterir; `unread_count > 0` ise oda renginde rozet (99 üstü "99+") ve kalın ad.
  - Misafir: `localStorage['chatLastRead:'+id]` < `latest_message_id` ise rozet yerine 8 px nokta; oda açılıp en alta gelince değer güncellenir. Tüm `localStorage` erişimleri try/catch.
  - Açık oda görünürken ve `isScrolledToBottom()` iken `newestId` ile `markRead`; socket'ten gelen mesajda da aynı koşulla. Açık odanın rozeti yerelde hemen 0'lanır.
  - `loadRooms` yeni özetleri alır, sıra sunucudan gelir; yenileme: 20 sn aralık, `visibilitychange` görünür, `focus`, oda açma/kapama.
  - `updateAppBadge`: `navigator.setAppBadge` varsa toplam okunmamışla, 0 ise `clearAppBadge`.
- [ ] **Step 5: Elle doğrulama** — iki tarayıcı (üye + admin): diğer odaya mesaj → ≤20 sn içinde rozet; odayı açıp alta inince rozet sıfır ve yenilemede geri gelmiyor; kendi mesajın rozet üretmiyor; misafirde nokta.
- [ ] **Step 6: Commit** — `feat: oda listesinde okunmamış sayısı ve son mesaj`

### Task 7: Satır içi resim servisi

**Files:**
- Modify: `internal/api/files.go`, `internal/api/files_test.go`, `internal/api/messages.go`, `internal/api/config.go`, `internal/api/config_test.go`, `cmd/server/main.go`

**Interfaces:**
- Consumes: `db.IsImageName` (Task 5).
- Produces: `fileResponse.IsImage bool` json `is_image`.
- Produces: `ConfigHandler(maxFileSizeBytes int64)` — yanıta `max_file_size_bytes` eklenir (bugün yalnız `guest_login` dönüyor); `main.go` `cfg.MaxFileSizeBytes` geçer. Test: `config_test.go`'da alanın değeri.
- Produces: `GET /api/files/{fileID}?inline=1` — dosyanın ilk 512 baytı `http.DetectContentType`; sonuç izinli MIME'lardan biriyse `Content-Type` o değer, `Content-Disposition: inline; filename=%q`, `X-Content-Type-Options: nosniff`; değilse bugünkü `attachment`. `inline` yoksa davranış değişmez ama `X-Content-Type-Options: nosniff` her yanıta eklenir. Disk dosyası yoksa 404.

- [ ] **Step 1: Failing tests** (`files_test.go`):
  - `TestDownloadFile_InlineImage`: geçerli 1×1 PNG baytlarıyla `a.png` → `?inline=1` ile `Content-Type: image/png`, disposition `inline`, `nosniff` var.
  - `TestDownloadFile_InlineRejectsDisguisedHTML` (Review Focus 5): içeriği `<html><script>alert(1)</script>` olan `a.png` → `?inline=1` ile disposition `attachment`, `Content-Type` `image/*` değil.
  - `TestDownloadFile_SVGNeverInline`: SVG içerik → `attachment`.
  - `TestDownloadFile_DefaultStillAttachment`: PNG, parametresiz → `attachment`.
  - `TestDownloadFile_MissingOnDisk`: kayıt var, dosya silinmiş → 404.
  - `messages_test.go`: dosya mesajı yanıtında `is_image` `foto.jpg` için true, `a.pdf` için false.
- [ ] **Step 2:** `go test ./internal/api -run DownloadFile` → FAIL.
- [ ] **Step 3:** Uygula: dosyayı `os.Open` ile aç, 512 bayt oku, `Seek(0)`, `http.ServeContent` ile servis et (`ServeFile` yerine, `Content-Type`'ı kendimiz koyduğumuz için).
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5: Commit** — `feat: resimleri güvenli biçimde satır içi servis et`

### Task 8: Resim önizleme, görüntüleyici, yükleme ilerlemesi

**Files:**
- Create: `web/viewer.js`
- Modify: `web/messages.js`, `web/composer.js`, `web/index.html`, `web/style.css`, `web/sw.js` (`SHELL_ASSETS` + `viewer.js`)

**Interfaces:**
- Consumes: `is_image`, `?inline=1`, `/api/config` `max_file_size_bytes` (Task 7).
- Produces: `openViewer({src, name, downloadUrl})`, `closeViewer()` (export, `viewer.js`).

- [ ] **Step 1:** `renderMessage`: `msg.file.is_image` ise `<button class="image-bubble"><img loading="lazy" decoding="async" src="/api/files/ID?inline=1" alt="ad"></button>`; CSS `max-width: min(260px, 70vw)`, `max-height: 320px`, `object-fit: cover`, yuvarlatılmış. Render öncesi `isScrolledToBottom()` sonucu yakalanır; `img.load`'da o zaman alttaysa `scrollToBottom()`. `img.error` → buton, bugünkü `📎 ad` linkiyle değiştirilir.
- [ ] **Step 2:** `viewer.js`: `index.html`'de `<div id="image-viewer" role="dialog" aria-modal="true" hidden>`; koyu arka plan, ortada resim (`max-width:100%`, `max-height:100%` `object-fit: contain`), sağ üstte "Kapat", altta "İndir" (`/api/files/ID`, `download`) ve `navigator.share` varsa "Paylaş". Esc, arka plana dokunma ve 80 px'ten uzun aşağı kaydırma kapatır; açılınca odak "Kapat"a, kapanınca resim düğmesine döner. Açılış/kapanış 150 ms opaklık; reduced-motion'da yok.
- [ ] **Step 3:** `composer.js` yükleme `XMLHttpRequest` ile: `upload.onprogress` → yazma alanı üstünde ince ilerleme çubuğu + "Gönderiliyor %N". Seçilen dosya `/api/config` limitinden büyükse istek atılmadan "Dosya çok büyük (en fazla N MB)". Yanıt 413 ise aynı mesaj; diğer hatalar "Dosya gönderilemedi. Bağlantını kontrol edip tekrar dene."
- [ ] **Step 4: Elle doğrulama** — telefonda fotoğraf gönder: ilerleme görünür, balonda resim, alttaysan aşağı kayıyor; dokununca görüntüleyici, Esc/kaydırma kapatıyor; sunucuda dosyayı diskten sil ve sayfayı yenile → link görünür, kırık resim yok; `.pdf` eskisi gibi link.
- [ ] **Step 5: Commit** — `feat: sohbet içinde resim önizleme ve tam ekran görüntüleyici`

### Task 9: Doküman ve dal sonu

**Files:**
- Modify: `README.md`, `docs/superpowers/specs/design.md`, `docs/superpowers/specs/2026-11-10-home-chat-v2-design.md`

- [ ] **Step 1:** README (iki dil bölümü de): yeni özellikler kısaca; "Misafir erişimi açıksa ve uygulama internete açıksa (ör. Cloudflare) önüne Cloudflare Access koyun"; Cloudflare 100 MB yükleme sınırı ve `MAX_FILE_SIZE` ilişkisi.
- [ ] **Step 2:** `design.md:15` kapsam dışı maddesini "HTTPS reverse proxy / Cloudflare arkasında yayın destekleniyor; uygulama kendi TLS'ini yapmaz" olarak güncelle.
- [ ] **Step 3:** v2 spec'te "Varsayılan tema koyu" kararını Renk bölümüne ekle.
- [ ] **Step 4:** `go test ./...` ve `go vet ./...` → temiz.
- [ ] **Step 5: Commit** — `docs: v2 faz 1 özellikleri ve Cloudflare notları`
