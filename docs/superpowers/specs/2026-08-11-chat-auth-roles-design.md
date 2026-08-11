# Chat Auth, Roller ve Oda ACL — Tasarım

Tarih: 2026-08-11  
Durum: Onaylandı (brainstorming)  
İlgili: `2026-08-06-lan-chat-design.md` (login’siz isim seçimi / herkese açık odalar bu spec ile değiştirilir)

## Amaç

Ev içi LAN chat’e basit kullanıcı adı/şifre girişi, üç roller (admin / üye / misafir) ve oda bazlı yazma/görüntüleme yetkisi eklemek. Misafir giriş yapmadan yalnızca izin verilen odaları salt okunur görür.

## Kapsam dışı

- SSO / Authelia entegrasyonu, 2FA, e-posta ile şifre sıfırlama
- Şifre karmaşıklık / minimum uzunluk kuralları
- Mesaj düzenleme/silme
- Misafirin yazması veya dosya yüklemesi
- HTTPS zorunluluğu (`Secure` cookie LAN HTTP’de kapalı kalır)

## Roller

| Rol | Kimlik | Erişim |
|---|---|---|
| **admin** | Giriş zorunlu | Tüm odaları görür/yazar; oda oluşturur; oda ACL yönetir; kullanıcı CRUD |
| **member** (üye) | Giriş zorunlu | **Genel** + ACL’de olduğu odaları görür/yazar; oda oluşturamaz; kullanıcı yönetemez |
| **guest** (misafir) | Giriş yok | Sadece `guest_can_view=1` odaları listeler ve okur (HTTP + WS); yazamaz / upload yok |

- Görünen gönderen adı = oturumdaki `username` (eski `NAMES` + isim seçici kalkar).
- Misafir DB’de kullanıcı kaydı değildir.
- İlk hedef kullanıcılar: Yunus ve Nur admin; diğerleri üye olarak admin UI’dan eklenir.

## Bootstrap ve env

- `BOOTSTRAP_ADMIN=username:password` — veritabanında hiç kullanıcı yoksa bir `admin` oluşturur; kullanıcı varsa yok sayılır. Compose’dan sonra kaldırılabilir.
- `SESSION_SECRET` — cookie imzası için zorunlu (yeterince uzun rastgele string).
- `NAMES` kaldırılır / kullanılmaz.
- Mevcut env’ler (`PORT`, `DATA_DIR`, `MAX_FILE_SIZE_MB`, `FILE_RETENTION_DAYS`, `GOMEMLIMIT`) aynı kalır.

## Oturum

- Yaklaşım: imzalı **httpOnly** cookie (ayrı `sessions` tablosu yok — YAGNI).
- Cookie: `HttpOnly`, `SameSite=Lax`; LAN HTTP için `Secure` kapalı.
- Expiry: uzun ömürlü (ör. 30 gün); logout cookie’yi siler.
- Şifreler bcrypt ile hash’lenir; uzunluk minimumu yok.

## Veri modeli (SQLite)

```
users(
  id INTEGER PRIMARY KEY,
  username TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL CHECK(role IN ('admin','member')),
  created_at INTEGER NOT NULL
)

rooms(
  id, name, created_at,           -- mevcut
  guest_can_view INTEGER NOT NULL DEFAULT 0
)

room_members(
  room_id INTEGER NOT NULL REFERENCES rooms(id),
  user_id INTEGER NOT NULL REFERENCES users(id),
  PRIMARY KEY (room_id, user_id)
)

messages(...), files(...)         -- mevcut; değişmez
```

### Seed ve varsayılanlar

- Açılışta adı **Genel** olan oda yoksa oluşturulur.
- Yeni **üye** oluşturulunca (veya rol `member`’a çekilince) otomatik `room_members` ile **Genel**’e eklenir (yetki verilmedikçe yalnızca buraya yazar).
- Admin tüm odalara `room_members` kaydı olmadan erişir.
- Yeni oda: sadece admin görür/yazar; üyeler ACL’e eklenene kadar görmez; misafir `guest_can_view=0` iken görmez.
- Kullanıcı silinince `room_members` satırları da silinir.
- Mevcut DB’ye geçiş: `rooms` için `guest_can_view` kolonu `ALTER TABLE` / idempotent migrate; `users` ve `room_members` `CREATE TABLE IF NOT EXISTS`.

### Yetki matrisi

| Aksiyon | Admin | Üye | Misafir |
|---|---|---|---|
| Oda listesi | Hepsi | Genel + ACL | `guest_can_view=1` |
| Okuma / WS / dosya indirme | Hepsi | Listedekiler | Listedekiler |
| Yazma / dosya upload | Hepsi | Listedekiler | Hayır (403) |
| Oda oluştur / ACL | Evet | Hayır | Hayır |
| Kullanıcı yönetimi | Evet | Hayır | Hayır |

## API

### Auth

- `POST /api/login` `{username, password}` → 200 + Set-Cookie; hatalı → 401
- `POST /api/logout` → cookie clear
- `GET /api/me` → girişliyse `{username, role}`; değilse `{role:"guest"}`

### Mevcut uçlar (davranış değişir)

- Tüm room / message / file / WS istekleri auth bağlamından geçer.
- Liste ve okuma: role + ACL filtreli.
- Yazma / upload: admin veya ilgili `room_members`; misafir → 403.
- Oda oluşturma: sadece admin.

### Admin

- `GET /api/users`, `POST /api/users` `{username, password, role}`
- `PATCH /api/users/{id}` (şifre ve/veya rol), `DELETE /api/users/{id}`
- `GET /api/rooms/{id}/access`, `PUT /api/rooms/{id}/access` `{member_ids:[], guest_can_view:bool}`

Sender alanı client’tan güvenilmez: sunucu mesaj/dosyada `sender`’ı oturumdaki username ile yazar (misafir zaten yazamaz).

## UI

- **Login ekranı:** kullanıcı + şifre; “Misafir olarak devam”.
- **Üye/admin:** mevcut chat akışı; isim seçici yok.
- **Misafir:** oda listesi + mesaj geçmişi; input, attach, share gizli.
- **Admin paneli (basit):** kullanıcı listesi/ekleme; seçili odada üye checklist + “Misafire açık” toggle.
- PWA share target: yalnız giriş yapmış kullanıcı; misafir paylaşamaz.

## Mimari notları

- Middleware: cookie doğrula → `AuthContext{UserID, Username, Role}` (`guest` için UserID=0).
- Yardımcılar: `CanViewRoom(ctx, roomID)`, `CanWriteRoom(ctx, roomID)`, `ListVisibleRooms(ctx)`.
- WS: bağlanırken cookie kontrolü; oda görünür değilse upgrade reddedilir veya hemen kapatılır.
- Docker: `SESSION_SECRET` + isteğe bağlı `BOOTSTRAP_ADMIN`; Pi’deki `~/homelab/chat` compose güncellenir.

## Test yaklaşımı

- Unit: bcrypt login, bootstrap (boş / dolu DB), ACL (admin/üye/misafir view+write), Genel seed, yeni üyenin Genel üyeliği.
- Handler: 401/403/200 matrisi login’siz ve rollerle; mesaj `sender`’ın cookie’den geldiği.
- Manuel: login, misafir salt okuma, admin ACL toggle, üyenin yeni odayı görmemesi.

## Migration notu

- Mevcut Pi deployment’ta login yoktu; deploy sonrası herkes login veya misafir kullanır.
- Eski mesajlardaki `sender_name` metin olarak kalır; yeni mesajlar username ile yazılır.
- `BOOTSTRAP_ADMIN` ile Yunus (ve UI’dan Nur) admin olarak kurulur.
