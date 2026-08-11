# Ev Chat (local-chat)

LAN / homelab için hafif, Docker’da çalışan chat uygulaması.

- Çoklu oda, gerçek zamanlı mesaj (WebSocket)
- Dosya paylaşımı + PWA share target
- Admin / üye / misafir rolleri ve oda bazlı yetkiler
- SQLite kalıcılık (`/data` volume)

Tek binary: Go sunucu + `web/` statik frontend.

## Hızlı başlangıç (Docker)

```bash
cp .env.example .env
# .env içindeki SESSION_SECRET ve BOOTSTRAP_ADMIN değerlerini düzenle

docker compose up -d --build
```

Tarayıcı: http://localhost:8080

İlk açılışta `BOOTSTRAP_ADMIN` ile tanımlanan admin hesabıyla giriş yap. Kullanıcı oluştuktan sonra `BOOTSTRAP_ADMIN` satırını `.env`’den silebilirsin (yeniden çalıştırınca yok sayılır).

Durdurma:

```bash
docker compose down
```

Veri volume’de kalır (`chat-data`). Volume’ü de silmek için: `docker compose down -v`.

## Ortam değişkenleri

| Değişken | Zorunlu | Varsayılan | Açıklama |
|---|---|---|---|
| `SESSION_SECRET` | Evet | — | Cookie imzası. Uzun, rastgele bir string kullan. |
| `BOOTSTRAP_ADMIN` | Hayır | — | İlk admin: `kullanici:sifre`. DB’de kullanıcı yoksa bir kez oluşturulur. |
| `PORT` | Hayır | `8080` | Container içi dinleme portu |
| `HOST_PORT` | Hayır | `8080` | Host’ta açılacak port (`docker-compose.yml`) |
| `DATA_DIR` | Hayır | `/data` | SQLite + yüklenen dosyalar |
| `MAX_FILE_SIZE_MB` | Hayır | `300` | Upload üst limiti (MB) |
| `FILE_RETENTION_DAYS` | Hayır | `30` | Bu süreden eski dosyalar silinir; metin mesajları kalır |
| `GOMEMLIMIT` | Hayır | `64MiB` | Go bellek tavanı (homelab için önerilir) |

Örnek `.env`:

```env
SESSION_SECRET=buraya-uzun-rastgele-bir-deger
BOOTSTRAP_ADMIN=admin:ilk-sifre
HOST_PORT=8080
MAX_FILE_SIZE_MB=300
FILE_RETENTION_DAYS=30
GOMEMLIMIT=64MiB
```

## Roller (kısa)

| Rol | Giriş | Ne yapar |
|---|---|---|
| **admin** | Evet | Tüm odalar, oda oluşturma, kullanıcı yönetimi, oda ACL |
| **üye** | Evet | Yetkili olduğu odalara yazar (varsayılan: Genel) |
| **misafir** | Hayır | Oda ayarlarında açılan odaları görür; yazma ayrı açılırsa yazar |

Admin: **Hesap** → kullanıcılar / şifre. Odaya girince **⚙** → misafir görüntüleme/yazma + üye checklist.

## Docker dosyaları

- `Dockerfile` — multi-stage, `CGO_ENABLED=0`, alpine final (~küçük imaj)
- `docker-compose.yml` — her ortam için genel kurulum (`.env` okur)
- `docker-compose.homelab.yml` — harici `homelab-net` ağı için örnek (isteğe bağlı)

Homelab örneği:

```bash
cp .env.example .env
# düzenle
docker compose -f docker-compose.homelab.yml up -d --build
```

`homelab-net` önceden var olmalı:

```bash
docker network create homelab-net
```

## Yerel geliştirme (Go)

```bash
go test ./...
mkdir -p ./data
SESSION_SECRET=dev-secret BOOTSTRAP_ADMIN=admin:admin DATA_DIR=./data go run ./cmd/server
```

## Veri

Volume / `DATA_DIR` altında:

- `chat.db` — odalar, mesajlar, kullanıcılar, ACL
- `files/` — yüklenen dosyalar

Yedeklemek için bu dizini (veya Docker volume’ü) kopyalaman yeterli.

## Sağlık kontrolü

Compose healthcheck: `GET /api/me` (misafir için de 200 döner).
