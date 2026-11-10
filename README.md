# Ev Chat

Self-hosted real-time chat for your home or small team. One Docker container, no external database, works on a laptop or a small server.

**[English](#english)** · **[Türkçe](#turkce)**

---

<a id="english"></a>
## English

### Features

- Real-time messaging over WebSocket
- Multiple rooms with access control; each room gets its own color
- Unread counts and last-message preview in the room list
- Long histories load page by page as you scroll up
- Photos show inline and open full screen; other files download
- Reply to, edit, delete and react to messages (long-press or right-click a message); "is typing" indicator
- Push notifications when the app is closed (Account → Notifications, per-room mute with the bell)
- File upload and download (size and retention configurable)
- Installable PWA with share-target support on mobile
- Roles: **admin**, **member**, and **guest**
- Dark theme by default, light theme on request
- Single static binary + embedded web UI

### Quick start

```bash
cp .env.example .env
# Edit SESSION_SECRET and BOOTSTRAP_ADMIN in .env

docker compose up -d --build
```

Open **http://localhost:8080** and sign in with the bootstrap admin account.

Stop:

```bash
docker compose down
```

Chat data lives in the `chat-data` volume. To wipe everything including messages and files:

```bash
docker compose down -v
```

### Configuration

Copy `.env.example` to `.env` and adjust as needed.

| Variable | Required | Default | Description |
|---|---|---|---|
| `SESSION_SECRET` | Yes | — | Secret used to sign session cookies. Use a long random string. |
| `BOOTSTRAP_ADMIN` | No | — | Creates the first admin as `username:password` when the user table is empty. Safe to remove after first login. |
| `HOST_PORT` | No | `8080` | Port published on the host |
| `PORT` | No | `8080` | Port the app listens on inside the container |
| `DATA_DIR` | No | `/data` | Directory for the SQLite database and uploaded files |
| `MAX_FILE_SIZE_MB` | No | `300` | Maximum upload size in megabytes |
| `FILE_RETENTION_DAYS` | No | `30` | Uploaded files older than this are deleted; text messages are kept |
| `GOMEMLIMIT` | No | `64MiB` | Soft memory limit for the Go runtime |

Example `.env`:

```env
SESSION_SECRET=replace-with-a-long-random-string
BOOTSTRAP_ADMIN=admin:your-password
HOST_PORT=8080
MAX_FILE_SIZE_MB=300
FILE_RETENTION_DAYS=30
GOMEMLIMIT=64MiB
```

### Roles

| Role | Sign-in | Capabilities |
|---|---|---|
| **Admin** | Required | All rooms, create rooms, manage users, room permissions |
| **Member** | Required | Read/write rooms they are allowed into (default: Genel) |
| **Guest** | Not required | Can open rooms marked for guests; may write only if guest write is enabled |

After login, use **Account** to change your password (admins can also manage users). Open a room and use **⋯** to set member access and guest view/write. Start a room name with an emoji (for example `🍳 Kitchen`) to use it as the room icon.

### Push notifications

Push needs HTTPS. On first start the server creates a VAPID key pair in `DATA_DIR/vapid.json`; keep that file (it is in the data volume), or every phone has to subscribe again. Set `VAPID_SUBJECT` (for example `mailto:you@example.com`) so push services such as Apple's accept the server. Only signed-in users get push; on iPhone it works only for the app added to the Home Screen (iOS 16.4+). A user who has the room open in a visible page is not notified.

### Running behind Cloudflare or another proxy

The app does not terminate TLS; put it behind an HTTPS proxy so the PWA, service worker and install prompt work on phones.

- Cloudflare's free plan rejects request bodies over **100 MB**. Keep `MAX_FILE_SIZE_MB` at or below 100, or uploads fail at the proxy.
- If the app is reachable from the internet and any room is open to guests, anyone with the URL can read that room. Put Cloudflare Access (or similar) in front of it, or keep guest access off.

### Data & backup

Under `DATA_DIR` (Docker volume by default):

- `chat.db` — rooms, messages, users, permissions
- `files/` — uploaded files

Back up by copying that directory or the Docker volume.

### Development (optional)

```bash
go test ./...
mkdir -p ./data
SESSION_SECRET=dev-secret BOOTSTRAP_ADMIN=admin:admin DATA_DIR=./data go run ./cmd/server
```

---

<a id="turkce"></a>
## Türkçe

### Özellikler

- WebSocket ile anlık mesajlaşma
- Yetki kontrollü çoklu odalar; her odanın kendi rengi var
- Oda listesinde okunmamış sayısı ve son mesaj önizlemesi
- Uzun geçmiş yukarı kaydırdıkça sayfa sayfa yüklenir
- Fotoğraflar sohbette görünür, dokununca tam ekran açılır; diğer dosyalar iner
- Mesaja yanıt ver, düzenle, sil, tepki ver (mesaja uzun bas ya da sağ tıkla); "yazıyor…" göstergesi
- Uygulama kapalıyken push bildirimi (Hesap → Bildirimler, zil ile oda başına sessize alma)
- Dosya yükleme / indirme (boyut ve saklama süresi ayarlanabilir)
- Mobilde kurulabilir PWA ve paylaşım hedefi
- Roller: **admin**, **üye**, **misafir**
- Varsayılan koyu tema, istenirse açık tema
- Tek statik binary + web arayüzü

### Hızlı başlangıç

```bash
cp .env.example .env
# .env içinde SESSION_SECRET ve BOOTSTRAP_ADMIN değerlerini düzenle

docker compose up -d --build
```

**http://localhost:8080** adresini aç ve bootstrap admin hesabıyla giriş yap.

Durdurmak için:

```bash
docker compose down
```

Veriler `chat-data` volume’ünde kalır. Mesajlar ve dosyalar dahil her şeyi silmek için:

```bash
docker compose down -v
```

### Yapılandırma

`.env.example` dosyasını `.env` olarak kopyalayıp ihtiyaçlarına göre düzenle.

| Değişken | Zorunlu | Varsayılan | Açıklama |
|---|---|---|---|
| `SESSION_SECRET` | Evet | — | Oturum çerezlerini imzalamak için gizli anahtar. Uzun ve rastgele olmalı. |
| `BOOTSTRAP_ADMIN` | Hayır | — | Kullanıcı yokken ilk admin’i `kullanici:sifre` formatında oluşturur. İlk girişten sonra kaldırabilirsin. |
| `HOST_PORT` | Hayır | `8080` | Makinede açılacak port |
| `PORT` | Hayır | `8080` | Container içinde dinlenen port |
| `DATA_DIR` | Hayır | `/data` | SQLite ve yüklenen dosyaların dizini |
| `MAX_FILE_SIZE_MB` | Hayır | `300` | Maksimum dosya boyutu (MB) |
| `FILE_RETENTION_DAYS` | Hayır | `30` | Bu süreden eski dosyalar silinir; metin mesajları saklanır |
| `GOMEMLIMIT` | Hayır | `64MiB` | Go çalışma zamanı bellek limiti |

Örnek `.env`:

```env
SESSION_SECRET=buraya-uzun-rastgele-bir-deger
BOOTSTRAP_ADMIN=admin:sifren
HOST_PORT=8080
MAX_FILE_SIZE_MB=300
FILE_RETENTION_DAYS=30
GOMEMLIMIT=64MiB
```

### Roller

| Rol | Giriş | Yetkiler |
|---|---|---|
| **Admin** | Gerekli | Tüm odalar, oda oluşturma, kullanıcı yönetimi, oda yetkileri |
| **Üye** | Gerekli | İzin verilen odalara okuma/yazma (varsayılan: Genel) |
| **Misafir** | Gerekmez | Misafire açılan odaları görür; yazma ayrı açılırsa yazar |

Girişten sonra **Hesap** ile şifreni değiştirebilirsin (admin kullanıcı da ekler). Odaya girip **⋯** ile üye erişimini ve misafir görüntüleme/yazma ayarlarını yönet. Oda adını emoji ile başlatırsan (örn. `🍳 Mutfak`) o emoji oda simgesi olur.

### Push bildirimleri

Push için HTTPS gerekir. İlk açılışta sunucu `DATA_DIR/vapid.json` içinde bir VAPID anahtar çifti üretir; bu dosyayı (veri biriminde durur) koru, yoksa her telefonun yeniden abone olması gerekir. Apple gibi push servislerinin sunucuyu kabul etmesi için `VAPID_SUBJECT` değerini ayarla (örn. `mailto:sen@ornek.com`). Push yalnız giriş yapmış kullanıcılar içindir; iPhone'da yalnız ana ekrana eklenmiş uygulamada çalışır (iOS 16.4+). Odayı açık ve görünür tutan kullanıcıya bildirim gitmez.

### Cloudflare ya da başka bir proxy arkasında çalıştırma

Uygulama TLS'i kendisi yapmaz; telefonda PWA, service worker ve "Ana ekrana ekle"nin çalışması için HTTPS veren bir proxy arkasına koy.

- Cloudflare ücretsiz planı **100 MB**'tan büyük istek gövdesini reddeder. `MAX_FILE_SIZE_MB` değerini 100 ya da altında tut, yoksa yükleme proxy'de kesilir.
- Uygulama internetten erişilebiliyorsa ve bir oda misafire açıksa, adresi bilen herkes o odayı okuyabilir. Önüne Cloudflare Access (ya da benzeri) koy veya misafir erişimini kapalı tut.

### Veri ve yedekleme

`DATA_DIR` altında (Docker’da varsayılan olarak volume):

- `chat.db` — odalar, mesajlar, kullanıcılar, yetkiler
- `files/` — yüklenen dosyalar

Yedek için bu dizini veya Docker volume’ünü kopyalaman yeterli.

### Geliştirme (isteğe bağlı)

```bash
go test ./...
mkdir -p ./data
SESSION_SECRET=dev-secret BOOTSTRAP_ADMIN=admin:admin DATA_DIR=./data go run ./cmd/server
```
