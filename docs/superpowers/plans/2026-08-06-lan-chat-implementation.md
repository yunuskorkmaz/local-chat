# Ev İçi LAN Chat Uygulaması Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Raspberry Pi'de Docker container olarak çalışan, düşük kaynak tüketimli, LAN üzerinden erişilebilir, login'siz, çoklu odalı, dosya paylaşımlı, PWA destekli chat uygulaması.

**Architecture:** Tek Go binary'si hem HTTP API + statik dosya sunucusu hem WebSocket sunucusu. SQLite (pure-Go, cgo yok) kalıcılık için. Vanilla HTML/CSS/JS frontend, framework yok. Tüm kalıcı veri `/data` Docker volume'ünde.

**Tech Stack:** Go 1.22+, `modernc.org/sqlite`, `github.com/gorilla/websocket`, net/http (pattern-based ServeMux), vanilla JS/CSS, Docker (multi-stage, alpine final).

## Global Constraints

- Go 1.22 veya üzeri (net/http'nin `{param}` path pattern desteği için gerekli).
- `CGO_ENABLED=0` — sadece pure-Go bağımlılıklar (`modernc.org/sqlite`, `github.com/gorilla/websocket`).
- Frontend'te framework/build adımı yok — düz HTML/CSS/JS, doğrudan sunulur.
- Go modül adı: `local-chat`.
- Env var'lar: `NAMES` (zorunlu, virgülle ayrılmış), `PORT` (varsayılan `8080`), `DATA_DIR` (varsayılan `/data`), `MAX_FILE_SIZE_MB` (varsayılan `300`), `FILE_RETENTION_DAYS` (varsayılan `30`).
- SQLite dosyası: `${DATA_DIR}/chat.db`. Yüklenen dosyalar: `${DATA_DIR}/files/<random>`.
- Metin mesajları süresiz saklanır; sadece dosyalar `FILE_RETENTION_DAYS` sonunda temizlenir.
- Kimlik doğrulama yok.

---

### Task 1: Proje iskeleti ve config paketi

**Files:**
- Create: `go.mod`
- Create: `internal/config/config.go`
- Test: `internal/config/config_test.go`

**Interfaces:**
- Produces: `config.Config{Port, DataDir, Names []string, MaxFileSizeBytes int64, RetentionDays int}`, `config.Load() (Config, error)`

- [ ] **Step 1: Modülü başlat**

Run: `go mod init local-chat` (proje kök dizininde, `D:/Code/local-chat`)

- [ ] **Step 2: Config testini yaz**

`internal/config/config_test.go`:
```go
package config

import (
	"os"
	"testing"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"PORT", "DATA_DIR", "NAMES", "MAX_FILE_SIZE_MB", "FILE_RETENTION_DAYS"} {
		os.Unsetenv(k)
	}
}

func TestLoad_MissingNames(t *testing.T) {
	clearEnv(t)
	if _, err := Load(); err == nil {
		t.Fatal("expected error when NAMES is not set")
	}
}

func TestLoad_Defaults(t *testing.T) {
	clearEnv(t)
	os.Setenv("NAMES", "Yunus, Es")
	defer clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "8080" {
		t.Errorf("expected default port 8080, got %s", cfg.Port)
	}
	if cfg.DataDir != "/data" {
		t.Errorf("expected default data dir /data, got %s", cfg.DataDir)
	}
	if len(cfg.Names) != 2 || cfg.Names[0] != "Yunus" || cfg.Names[1] != "Es" {
		t.Errorf("unexpected names: %v", cfg.Names)
	}
	if cfg.MaxFileSizeBytes != 300*1024*1024 {
		t.Errorf("unexpected default max file size: %d", cfg.MaxFileSizeBytes)
	}
	if cfg.RetentionDays != 30 {
		t.Errorf("unexpected default retention days: %d", cfg.RetentionDays)
	}
}

func TestLoad_CustomValues(t *testing.T) {
	clearEnv(t)
	os.Setenv("NAMES", "A,B,C")
	os.Setenv("PORT", "9090")
	os.Setenv("DATA_DIR", "/tmp/data")
	os.Setenv("MAX_FILE_SIZE_MB", "100")
	os.Setenv("FILE_RETENTION_DAYS", "7")
	defer clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Port != "9090" || cfg.DataDir != "/tmp/data" {
		t.Errorf("unexpected overrides: %+v", cfg)
	}
	if cfg.MaxFileSizeBytes != 100*1024*1024 {
		t.Errorf("unexpected max file size: %d", cfg.MaxFileSizeBytes)
	}
	if cfg.RetentionDays != 7 {
		t.Errorf("unexpected retention days: %d", cfg.RetentionDays)
	}
	if len(cfg.Names) != 3 {
		t.Errorf("unexpected names: %v", cfg.Names)
	}
}
```

- [ ] **Step 3: Testi çalıştır, derleme hatasıyla başarısız olduğunu doğrula**

Run: `go test ./internal/config/...`
Expected: FAIL (`Load` tanımlı değil)

- [ ] **Step 4: config.go'yu yaz**

`internal/config/config.go`:
```go
package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port             string
	DataDir          string
	Names            []string
	MaxFileSizeBytes int64
	RetentionDays    int
}

func Load() (Config, error) {
	cfg := Config{
		Port:             getEnv("PORT", "8080"),
		DataDir:          getEnv("DATA_DIR", "/data"),
		MaxFileSizeBytes: 300 * 1024 * 1024,
		RetentionDays:    30,
	}

	namesRaw := os.Getenv("NAMES")
	if strings.TrimSpace(namesRaw) == "" {
		return Config{}, errors.New("NAMES environment variable must be set (comma-separated list)")
	}
	for _, n := range strings.Split(namesRaw, ",") {
		n = strings.TrimSpace(n)
		if n != "" {
			cfg.Names = append(cfg.Names, n)
		}
	}
	if len(cfg.Names) == 0 {
		return Config{}, errors.New("NAMES environment variable must contain at least one name")
	}

	if v := os.Getenv("MAX_FILE_SIZE_MB"); v != "" {
		mb, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return Config{}, errors.New("MAX_FILE_SIZE_MB must be an integer")
		}
		cfg.MaxFileSizeBytes = mb * 1024 * 1024
	}

	if v := os.Getenv("FILE_RETENTION_DAYS"); v != "" {
		days, err := strconv.Atoi(v)
		if err != nil {
			return Config{}, errors.New("FILE_RETENTION_DAYS must be an integer")
		}
		cfg.RetentionDays = days
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
```

- [ ] **Step 5: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/config/...`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod internal/config
git commit -m "feat: add config package for env-driven settings"
```

---

### Task 2: SQLite bağlantı katmanı ve şema

**Files:**
- Create: `internal/db/schema.go`
- Create: `internal/db/db.go`
- Test: `internal/db/db_test.go`

**Interfaces:**
- Produces: `db.Open(dsn string) (*sql.DB, error)` — `":memory:"` verilirse in-memory DB açar, dosya yolu verilirse şemayı otomatik uygular.

- [ ] **Step 1: Bağımlılıkları ekle**

Run: `go get modernc.org/sqlite`

- [ ] **Step 2: Testi yaz**

`internal/db/db_test.go`:
```go
package db

import "testing"

func TestOpen_CreatesSchema(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	defer conn.Close()

	for _, table := range []string{"rooms", "messages", "files"} {
		var name string
		err := conn.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name)
		if err != nil {
			t.Errorf("expected table %s to exist: %v", table, err)
		}
	}
}
```

- [ ] **Step 3: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/db/...`
Expected: FAIL (`Open` tanımlı değil)

- [ ] **Step 4: schema.go ve db.go'yu yaz**

`internal/db/schema.go`:
```go
package db

const schema = `
CREATE TABLE IF NOT EXISTS rooms (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS files (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	room_id INTEGER NOT NULL REFERENCES rooms(id),
	original_name TEXT NOT NULL,
	stored_path TEXT NOT NULL,
	size_bytes INTEGER NOT NULL,
	uploaded_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS messages (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	room_id INTEGER NOT NULL REFERENCES rooms(id),
	sender_name TEXT NOT NULL,
	type TEXT NOT NULL CHECK(type IN ('text','file')),
	content TEXT NOT NULL DEFAULT '',
	file_id INTEGER REFERENCES files(id),
	created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_messages_room_created ON messages(room_id, created_at);
CREATE INDEX IF NOT EXISTS idx_files_uploaded_at ON files(uploaded_at);
`
```

`internal/db/db.go`:
```go
package db

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

func Open(dsn string) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	conn.SetMaxOpenConns(1) // avoid "database is locked" under concurrent writes

	if _, err := conn.Exec(schema); err != nil {
		conn.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	return conn, nil
}
```

- [ ] **Step 5: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/db/...`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/db
git commit -m "feat: add sqlite connection layer with schema"
```

---

### Task 3: Odalar (rooms) CRUD

**Files:**
- Create: `internal/db/rooms.go`
- Test: `internal/db/rooms_test.go`

**Interfaces:**
- Consumes: `db.Open(dsn string) (*sql.DB, error)` (Task 2)
- Produces: `db.Room{ID int64, Name string, CreatedAt int64}`, `db.CreateRoom(conn *sql.DB, name string) (Room, error)`, `db.ListRooms(conn *sql.DB) ([]Room, error)`

- [ ] **Step 1: Testi yaz**

`internal/db/rooms_test.go`:
```go
package db

import "testing"

func TestCreateAndListRooms(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if _, err := CreateRoom(conn, "Genel"); err != nil {
		t.Fatalf("create room: %v", err)
	}
	if _, err := CreateRoom(conn, "Dosyalar"); err != nil {
		t.Fatalf("create room: %v", err)
	}

	rooms, err := ListRooms(conn)
	if err != nil {
		t.Fatalf("list rooms: %v", err)
	}
	if len(rooms) != 2 {
		t.Fatalf("expected 2 rooms, got %d", len(rooms))
	}
	if rooms[0].Name != "Genel" || rooms[1].Name != "Dosyalar" {
		t.Errorf("unexpected room order/names: %+v", rooms)
	}
}

func TestCreateRoom_DuplicateName(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	if _, err := CreateRoom(conn, "Genel"); err != nil {
		t.Fatalf("create room: %v", err)
	}
	if _, err := CreateRoom(conn, "Genel"); err == nil {
		t.Fatal("expected error creating duplicate room name")
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/db/... -run TestCreateAndListRooms`
Expected: FAIL (`CreateRoom`/`ListRooms` tanımlı değil)

- [ ] **Step 3: rooms.go'yu yaz**

`internal/db/rooms.go`:
```go
package db

import (
	"database/sql"
	"time"
)

type Room struct {
	ID        int64
	Name      string
	CreatedAt int64
}

func CreateRoom(conn *sql.DB, name string) (Room, error) {
	now := time.Now().Unix()
	res, err := conn.Exec("INSERT INTO rooms (name, created_at) VALUES (?, ?)", name, now)
	if err != nil {
		return Room{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Room{}, err
	}
	return Room{ID: id, Name: name, CreatedAt: now}, nil
}

func ListRooms(conn *sql.DB) ([]Room, error) {
	rows, err := conn.Query("SELECT id, name, created_at FROM rooms ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rooms []Room
	for rows.Next() {
		var r Room
		if err := rows.Scan(&r.ID, &r.Name, &r.CreatedAt); err != nil {
			return nil, err
		}
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/db/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/db/rooms.go internal/db/rooms_test.go
git commit -m "feat: add rooms CRUD"
```

---

### Task 4: Dosyalar (files) CRUD

**Files:**
- Create: `internal/db/files.go`
- Test: `internal/db/files_test.go`

**Interfaces:**
- Consumes: `db.Open`, `db.CreateRoom` (Task 2, 3)
- Produces: `db.FileRecord{ID, RoomID int64, OriginalName, StoredPath string, SizeBytes, UploadedAt int64}`, `db.InsertFile(conn *sql.DB, roomID int64, originalName, storedPath string, sizeBytes int64) (FileRecord, error)`, `db.GetFile(conn *sql.DB, id int64) (FileRecord, error)`, `db.ListFilesOlderThan(conn *sql.DB, cutoffUnix int64) ([]FileRecord, error)`, `db.DeleteFile(conn *sql.DB, id int64) error`

- [ ] **Step 1: Testi yaz**

`internal/db/files_test.go`:
```go
package db

import "testing"

func TestInsertAndGetFile(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	f, err := InsertFile(conn, room.ID, "photo.jpg", "/data/files/abc.jpg", 12345)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}

	got, err := GetFile(conn, f.ID)
	if err != nil {
		t.Fatalf("get file: %v", err)
	}
	if got.OriginalName != "photo.jpg" || got.SizeBytes != 12345 {
		t.Errorf("unexpected file record: %+v", got)
	}
}

func TestListFilesOlderThan(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	old, err := InsertFile(conn, room.ID, "old.txt", "/data/files/old.txt", 10)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}
	if _, err := conn.Exec("UPDATE files SET uploaded_at = 100 WHERE id = ?", old.ID); err != nil {
		t.Fatalf("backdate file: %v", err)
	}

	if _, err := InsertFile(conn, room.ID, "new.txt", "/data/files/new.txt", 10); err != nil {
		t.Fatalf("insert file: %v", err)
	}

	results, err := ListFilesOlderThan(conn, 1000)
	if err != nil {
		t.Fatalf("list old files: %v", err)
	}
	if len(results) != 1 || results[0].ID != old.ID {
		t.Errorf("expected only the backdated file, got %+v", results)
	}
}

func TestDeleteFile(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	f, err := InsertFile(conn, room.ID, "a.txt", "/data/files/a.txt", 1)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}

	if err := DeleteFile(conn, f.ID); err != nil {
		t.Fatalf("delete file: %v", err)
	}

	if _, err := GetFile(conn, f.ID); err == nil {
		t.Fatal("expected error getting deleted file")
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/db/... -run TestInsertAndGetFile`
Expected: FAIL

- [ ] **Step 3: files.go'yu yaz**

`internal/db/files.go`:
```go
package db

import (
	"database/sql"
	"time"
)

type FileRecord struct {
	ID           int64
	RoomID       int64
	OriginalName string
	StoredPath   string
	SizeBytes    int64
	UploadedAt   int64
}

func InsertFile(conn *sql.DB, roomID int64, originalName, storedPath string, sizeBytes int64) (FileRecord, error) {
	now := time.Now().Unix()
	res, err := conn.Exec(
		"INSERT INTO files (room_id, original_name, stored_path, size_bytes, uploaded_at) VALUES (?, ?, ?, ?, ?)",
		roomID, originalName, storedPath, sizeBytes, now,
	)
	if err != nil {
		return FileRecord{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return FileRecord{}, err
	}
	return FileRecord{ID: id, RoomID: roomID, OriginalName: originalName, StoredPath: storedPath, SizeBytes: sizeBytes, UploadedAt: now}, nil
}

func GetFile(conn *sql.DB, id int64) (FileRecord, error) {
	var f FileRecord
	err := conn.QueryRow(
		"SELECT id, room_id, original_name, stored_path, size_bytes, uploaded_at FROM files WHERE id = ?", id,
	).Scan(&f.ID, &f.RoomID, &f.OriginalName, &f.StoredPath, &f.SizeBytes, &f.UploadedAt)
	return f, err
}

func ListFilesOlderThan(conn *sql.DB, cutoffUnix int64) ([]FileRecord, error) {
	rows, err := conn.Query(
		"SELECT id, room_id, original_name, stored_path, size_bytes, uploaded_at FROM files WHERE uploaded_at < ?", cutoffUnix,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var files []FileRecord
	for rows.Next() {
		var f FileRecord
		if err := rows.Scan(&f.ID, &f.RoomID, &f.OriginalName, &f.StoredPath, &f.SizeBytes, &f.UploadedAt); err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	return files, rows.Err()
}

func DeleteFile(conn *sql.DB, id int64) error {
	if _, err := conn.Exec("DELETE FROM messages WHERE file_id = ?", id); err != nil {
		return err
	}
	_, err := conn.Exec("DELETE FROM files WHERE id = ?", id)
	return err
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/db/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/db/files.go internal/db/files_test.go
git commit -m "feat: add files CRUD"
```

---

### Task 5: Mesajlar (messages) CRUD

**Files:**
- Create: `internal/db/messages.go`
- Test: `internal/db/messages_test.go`

**Interfaces:**
- Consumes: `db.Open`, `db.CreateRoom`, `db.InsertFile`, `db.GetFile`, `db.FileRecord` (Task 2-4)
- Produces: `db.MessageView{ID, RoomID int64, SenderName, Type, Content string, CreatedAt int64, File *FileRecord}`, `db.InsertTextMessage(conn *sql.DB, roomID int64, sender, content string) (MessageView, error)`, `db.InsertFileMessage(conn *sql.DB, roomID int64, sender string, fileID int64) (MessageView, error)`, `db.ListMessages(conn *sql.DB, roomID int64) ([]MessageView, error)`

- [ ] **Step 1: Testi yaz**

`internal/db/messages_test.go`:
```go
package db

import "testing"

func TestInsertTextMessageAndList(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	if _, err := InsertTextMessage(conn, room.ID, "Yunus", "merhaba"); err != nil {
		t.Fatalf("insert text message: %v", err)
	}

	messages, err := ListMessages(conn, room.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}
	if messages[0].Type != "text" || messages[0].Content != "merhaba" || messages[0].File != nil {
		t.Errorf("unexpected message: %+v", messages[0])
	}
}

func TestInsertFileMessageAndList(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	file, err := InsertFile(conn, room.ID, "photo.jpg", "/data/files/a.jpg", 100)
	if err != nil {
		t.Fatalf("insert file: %v", err)
	}

	if _, err := InsertFileMessage(conn, room.ID, "Es", file.ID); err != nil {
		t.Fatalf("insert file message: %v", err)
	}

	messages, err := ListMessages(conn, room.ID)
	if err != nil {
		t.Fatalf("list messages: %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("expected 1 message, got %d", len(messages))
	}
	if messages[0].Type != "file" || messages[0].File == nil || messages[0].File.OriginalName != "photo.jpg" {
		t.Errorf("unexpected message: %+v", messages[0])
	}
}

func TestListMessages_OrderedByCreatedAt(t *testing.T) {
	conn, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()

	room, err := CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	if _, err := InsertTextMessage(conn, room.ID, "A", "first"); err != nil {
		t.Fatalf("insert: %v", err)
	}
	if _, err := InsertTextMessage(conn, room.ID, "B", "second"); err != nil {
		t.Fatalf("insert: %v", err)
	}

	messages, err := ListMessages(conn, room.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(messages) != 2 || messages[0].Content != "first" || messages[1].Content != "second" {
		t.Errorf("unexpected order: %+v", messages)
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/db/... -run TestInsertTextMessageAndList`
Expected: FAIL

- [ ] **Step 3: messages.go'yu yaz**

`internal/db/messages.go`:
```go
package db

import (
	"database/sql"
	"time"
)

type MessageView struct {
	ID         int64
	RoomID     int64
	SenderName string
	Type       string
	Content    string
	CreatedAt  int64
	File       *FileRecord
}

func InsertTextMessage(conn *sql.DB, roomID int64, sender, content string) (MessageView, error) {
	now := time.Now().Unix()
	res, err := conn.Exec(
		"INSERT INTO messages (room_id, sender_name, type, content, created_at) VALUES (?, ?, 'text', ?, ?)",
		roomID, sender, content, now,
	)
	if err != nil {
		return MessageView{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MessageView{}, err
	}
	return MessageView{ID: id, RoomID: roomID, SenderName: sender, Type: "text", Content: content, CreatedAt: now}, nil
}

func InsertFileMessage(conn *sql.DB, roomID int64, sender string, fileID int64) (MessageView, error) {
	now := time.Now().Unix()
	res, err := conn.Exec(
		"INSERT INTO messages (room_id, sender_name, type, file_id, created_at) VALUES (?, ?, 'file', ?, ?)",
		roomID, sender, fileID, now,
	)
	if err != nil {
		return MessageView{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return MessageView{}, err
	}
	file, err := GetFile(conn, fileID)
	if err != nil {
		return MessageView{}, err
	}
	return MessageView{ID: id, RoomID: roomID, SenderName: sender, Type: "file", CreatedAt: now, File: &file}, nil
}

func ListMessages(conn *sql.DB, roomID int64) ([]MessageView, error) {
	rows, err := conn.Query(
		`SELECT m.id, m.room_id, m.sender_name, m.type, m.content, m.created_at,
		        f.id, f.original_name, f.stored_path, f.size_bytes, f.uploaded_at
		 FROM messages m
		 LEFT JOIN files f ON f.id = m.file_id
		 WHERE m.room_id = ?
		 ORDER BY m.created_at ASC`,
		roomID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var messages []MessageView
	for rows.Next() {
		var m MessageView
		var fileID sql.NullInt64
		var fileName, filePath sql.NullString
		var fileSize, fileUploaded sql.NullInt64

		if err := rows.Scan(&m.ID, &m.RoomID, &m.SenderName, &m.Type, &m.Content, &m.CreatedAt,
			&fileID, &fileName, &filePath, &fileSize, &fileUploaded); err != nil {
			return nil, err
		}
		if fileID.Valid {
			m.File = &FileRecord{
				ID:           fileID.Int64,
				RoomID:       m.RoomID,
				OriginalName: fileName.String,
				StoredPath:   filePath.String,
				SizeBytes:    fileSize.Int64,
				UploadedAt:   fileUploaded.Int64,
			}
		}
		messages = append(messages, m)
	}
	return messages, rows.Err()
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/db/...`
Expected: PASS (tüm db paketi testleri)

- [ ] **Step 5: Commit**

```bash
git add internal/db/messages.go internal/db/messages_test.go
git commit -m "feat: add messages CRUD"
```

---

### Task 6: WebSocket hub

**Files:**
- Create: `internal/ws/hub.go`
- Test: `internal/ws/hub_test.go`

**Interfaces:**
- Produces: `ws.Client{Send chan []byte}`, `ws.Hub`, `ws.NewHub() *Hub`, `(h *Hub) Register(roomID int64, c *Client)`, `(h *Hub) Unregister(roomID int64, c *Client)`, `(h *Hub) Broadcast(roomID int64, msg []byte)`

- [ ] **Step 1: Testi yaz**

`internal/ws/hub_test.go`:
```go
package ws

import (
	"testing"
	"time"
)

func TestHub_BroadcastToRegisteredClients(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte, 1)}
	c2 := &Client{Send: make(chan []byte, 1)}
	hub.Register(1, c1)
	hub.Register(1, c2)

	hub.Broadcast(1, []byte("hello"))

	for _, c := range []*Client{c1, c2} {
		select {
		case msg := <-c.Send:
			if string(msg) != "hello" {
				t.Errorf("unexpected message: %s", msg)
			}
		default:
			t.Error("expected client to receive broadcast message")
		}
	}
}

func TestHub_BroadcastDoesNotCrossRooms(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte, 1)}
	hub.Register(1, c1)

	hub.Broadcast(2, []byte("other room"))

	select {
	case <-c1.Send:
		t.Error("client should not receive message from a different room")
	default:
	}
}

func TestHub_Unregister(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte, 1)}
	hub.Register(1, c1)
	hub.Unregister(1, c1)

	hub.Broadcast(1, []byte("hello"))

	select {
	case <-c1.Send:
		t.Error("unregistered client should not receive broadcast")
	default:
	}
}

func TestHub_SlowClientDoesNotBlock(t *testing.T) {
	hub := NewHub()
	c1 := &Client{Send: make(chan []byte)} // unbuffered, nobody reads it
	hub.Register(1, c1)

	done := make(chan struct{})
	go func() {
		hub.Broadcast(1, []byte("hello"))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("broadcast blocked on slow client")
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/ws/...`
Expected: FAIL (`Hub`/`Client`/`NewHub` tanımlı değil)

- [ ] **Step 3: hub.go'yu yaz**

`internal/ws/hub.go`:
```go
package ws

import "sync"

type Client struct {
	Send chan []byte
}

type Hub struct {
	mu    sync.Mutex
	rooms map[int64]map[*Client]bool
}

func NewHub() *Hub {
	return &Hub{rooms: make(map[int64]map[*Client]bool)}
}

func (h *Hub) Register(roomID int64, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.rooms[roomID] == nil {
		h.rooms[roomID] = make(map[*Client]bool)
	}
	h.rooms[roomID][c] = true
}

func (h *Hub) Unregister(roomID int64, c *Client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if clients, ok := h.rooms[roomID]; ok {
		delete(clients, c)
		if len(clients) == 0 {
			delete(h.rooms, roomID)
		}
	}
}

func (h *Hub) Broadcast(roomID int64, msg []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.rooms[roomID] {
		select {
		case c.Send <- msg:
		default:
			// slow client, drop message rather than block the broadcaster
		}
	}
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/ws/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/ws
git commit -m "feat: add websocket hub"
```

---

### Task 7: HTTP API — config ve odalar

**Files:**
- Create: `internal/api/config.go`
- Create: `internal/api/rooms.go`
- Test: `internal/api/config_test.go`
- Test: `internal/api/rooms_test.go`

**Interfaces:**
- Consumes: `db.ListRooms`, `db.CreateRoom`, `db.Open` (Task 2-3)
- Produces: `api.writeJSON(w http.ResponseWriter, status int, v interface{})` (paket içi yardımcı, sonraki API taskları kullanır), `api.ConfigHandler(names []string) http.HandlerFunc`, `api.ListRoomsHandler(conn *sql.DB) http.HandlerFunc`, `api.CreateRoomHandler(conn *sql.DB) http.HandlerFunc`, `api.roomResponse{ID int64, Name string, CreatedAt int64}`

- [ ] **Step 1: Bağımlılığı ekle**

Run: `go get github.com/gorilla/websocket` (bir sonraki task'ta kullanılacak, burada hazırlanıyor)

- [ ] **Step 2: Testleri yaz**

`internal/api/config_test.go`:
```go
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConfigHandler_ReturnsNames(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/config", nil)
	rec := httptest.NewRecorder()
	ConfigHandler([]string{"Yunus", "Es"})(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}

	var body struct {
		Names []string `json:"names"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(body.Names) != 2 || body.Names[0] != "Yunus" {
		t.Errorf("unexpected names: %v", body.Names)
	}
}
```

`internal/api/rooms_test.go`:
```go
package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"local-chat/internal/db"
)

func TestCreateAndListRoomsHandlers(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	createReq := httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(`{"name":"Genel"}`))
	createRec := httptest.NewRecorder()
	CreateRoomHandler(conn)(createRec, createReq)

	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/rooms", nil)
	listRec := httptest.NewRecorder()
	ListRoomsHandler(conn)(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", listRec.Code)
	}

	var rooms []roomResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &rooms); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(rooms) != 1 || rooms[0].Name != "Genel" {
		t.Errorf("unexpected rooms: %+v", rooms)
	}
}

func TestCreateRoomHandler_EmptyName(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/rooms", bytes.NewBufferString(`{"name":"  "}`))
	rec := httptest.NewRecorder()
	CreateRoomHandler(conn)(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}
```

- [ ] **Step 3: Testleri çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/api/...`
Expected: FAIL (paket/handler'lar tanımlı değil)

- [ ] **Step 4: config.go ve rooms.go'yu yaz**

`internal/api/config.go`:
```go
package api

import "net/http"

func ConfigHandler(names []string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"names": names})
	}
}
```

`internal/api/rooms.go`:
```go
package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"local-chat/internal/db"
)

type roomResponse struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt int64  `json:"created_at"`
}

func ListRoomsHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rooms, err := db.ListRooms(conn)
		if err != nil {
			http.Error(w, "failed to list rooms", http.StatusInternalServerError)
			return
		}

		resp := make([]roomResponse, 0, len(rooms))
		for _, room := range rooms {
			resp = append(resp, roomResponse{ID: room.ID, Name: room.Name, CreatedAt: room.CreatedAt})
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type createRoomRequest struct {
	Name string `json:"name"`
}

func CreateRoomHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req createRoomRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			http.Error(w, "room name is required", http.StatusBadRequest)
			return
		}

		room, err := db.CreateRoom(conn, req.Name)
		if err != nil {
			http.Error(w, "room name already exists or could not be created", http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusCreated, roomResponse{ID: room.ID, Name: room.Name, CreatedAt: room.CreatedAt})
	}
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
```

- [ ] **Step 5: Testleri çalıştır, geçtiğini doğrula**

Run: `go test ./internal/api/...`
Expected: PASS

- [ ] **Step 6: Commit**

```bash
git add go.mod go.sum internal/api/config.go internal/api/config_test.go internal/api/rooms.go internal/api/rooms_test.go
git commit -m "feat: add config and rooms HTTP handlers"
```

---

### Task 8: WebSocket HTTP handler

**Files:**
- Create: `internal/api/ws.go`
- Test: `internal/api/ws_test.go`

**Interfaces:**
- Consumes: `ws.Hub`, `ws.NewHub`, `ws.Client` (Task 6)
- Produces: `api.WSHandler(hub *ws.Hub) http.HandlerFunc` — path pattern `GET /ws/rooms/{roomID}`

- [ ] **Step 1: Testi yaz**

`internal/api/ws_test.go`:
```go
package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gorilla "github.com/gorilla/websocket"

	"local-chat/internal/ws"
)

func TestWSHandler_ReceivesBroadcast(t *testing.T) {
	hub := ws.NewHub()
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ws/rooms/{roomID}", WSHandler(hub))
	server := httptest.NewServer(mux)
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/ws/rooms/1"
	conn, _, err := gorilla.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	time.Sleep(50 * time.Millisecond) // let the server finish registering the client
	hub.Broadcast(1, []byte(`{"type":"text","content":"hello"}`))

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read message: %v", err)
	}
	if string(msg) != `{"type":"text","content":"hello"}` {
		t.Errorf("unexpected message: %s", msg)
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/api/... -run TestWSHandler`
Expected: FAIL (`WSHandler` tanımlı değil)

- [ ] **Step 3: ws.go'yu yaz**

`internal/api/ws.go`:
```go
package api

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"local-chat/internal/ws"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

func WSHandler(hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("ws upgrade failed: %v", err)
			return
		}
		defer conn.Close()

		client := &ws.Client{Send: make(chan []byte, 16)}
		hub.Register(roomID, client)
		defer hub.Unregister(roomID, client)

		done := make(chan struct{})
		go func() {
			readPump(conn)
			close(done)
		}()

		writePump(conn, client, done)
	}
}

// readPump discards any client-sent frames; it exists only to detect
// disconnects and keep the connection's read deadline serviced.
func readPump(conn *websocket.Conn) {
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			return
		}
	}
}

func writePump(conn *websocket.Conn, client *ws.Client, done <-chan struct{}) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			return
		case msg, ok := <-client.Send:
			if !ok {
				return
			}
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/api/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/ws.go internal/api/ws_test.go
git commit -m "feat: add websocket HTTP handler"
```

---

### Task 9: HTTP API — mesajlar

**Files:**
- Create: `internal/api/messages.go`
- Test: `internal/api/messages_test.go`

**Interfaces:**
- Consumes: `db.MessageView`, `db.InsertTextMessage`, `db.ListMessages` (Task 5), `ws.Hub`, `ws.Client` (Task 6), `writeJSON` (Task 7)
- Produces: `api.messageResponse{ID, RoomID int64, SenderName, Type, Content string, CreatedAt int64, File *fileResponse}`, `api.fileResponse{ID int64, OriginalName string, SizeBytes int64}`, `api.toMessageResponse(m db.MessageView) messageResponse` (paket içi, Task 10'da kullanılır), `api.ListMessagesHandler(conn *sql.DB) http.HandlerFunc`, `api.CreateMessageHandler(conn *sql.DB, hub *ws.Hub) http.HandlerFunc`

- [ ] **Step 1: Testi yaz**

`internal/api/messages_test.go`:
```go
package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func TestCreateAndListMessagesHandlers(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()
	client := &ws.Client{Send: make(chan []byte, 1)}
	hub.Register(room.ID, client)

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, hub))
	mux.HandleFunc("GET /api/rooms/{roomID}/messages", ListMessagesHandler(conn))

	roomPath := "/api/rooms/" + strconv.FormatInt(room.ID, 10) + "/messages"

	createReq := httptest.NewRequest(http.MethodPost, roomPath, bytes.NewBufferString(`{"sender":"Yunus","content":"selam"}`))
	createRec := httptest.NewRecorder()
	mux.ServeHTTP(createRec, createReq)

	if createRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}

	select {
	case msg := <-client.Send:
		var resp messageResponse
		if err := json.Unmarshal(msg, &resp); err != nil {
			t.Fatalf("unmarshal broadcast: %v", err)
		}
		if resp.Content != "selam" {
			t.Errorf("unexpected broadcast content: %s", resp.Content)
		}
	default:
		t.Error("expected message to be broadcast to registered client")
	}

	listReq := httptest.NewRequest(http.MethodGet, roomPath, nil)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)

	var messages []messageResponse
	if err := json.Unmarshal(listRec.Body.Bytes(), &messages); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(messages) != 1 || messages[0].SenderName != "Yunus" {
		t.Errorf("unexpected messages: %+v", messages)
	}
}

func TestCreateMessageHandler_MissingFields(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", CreateMessageHandler(conn, hub))

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/messages", bytes.NewBufferString(`{"sender":"","content":""}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/api/... -run TestCreateAndListMessagesHandlers`
Expected: FAIL

- [ ] **Step 3: messages.go'yu yaz**

`internal/api/messages.go`:
```go
package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

type fileResponse struct {
	ID           int64  `json:"id"`
	OriginalName string `json:"original_name"`
	SizeBytes    int64  `json:"size_bytes"`
}

type messageResponse struct {
	ID         int64         `json:"id"`
	RoomID     int64         `json:"room_id"`
	SenderName string        `json:"sender_name"`
	Type       string        `json:"type"`
	Content    string        `json:"content,omitempty"`
	CreatedAt  int64         `json:"created_at"`
	File       *fileResponse `json:"file,omitempty"`
}

func toMessageResponse(m db.MessageView) messageResponse {
	resp := messageResponse{
		ID: m.ID, RoomID: m.RoomID, SenderName: m.SenderName,
		Type: m.Type, Content: m.Content, CreatedAt: m.CreatedAt,
	}
	if m.File != nil {
		resp.File = &fileResponse{ID: m.File.ID, OriginalName: m.File.OriginalName, SizeBytes: m.File.SizeBytes}
	}
	return resp
}

func ListMessagesHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		messages, err := db.ListMessages(conn, roomID)
		if err != nil {
			http.Error(w, "failed to list messages", http.StatusInternalServerError)
			return
		}

		resp := make([]messageResponse, 0, len(messages))
		for _, m := range messages {
			resp = append(resp, toMessageResponse(m))
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

type createMessageRequest struct {
	Sender  string `json:"sender"`
	Content string `json:"content"`
}

func CreateMessageHandler(conn *sql.DB, hub *ws.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		var req createMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid request body", http.StatusBadRequest)
			return
		}
		req.Sender = strings.TrimSpace(req.Sender)
		req.Content = strings.TrimSpace(req.Content)
		if req.Sender == "" || req.Content == "" {
			http.Error(w, "sender and content are required", http.StatusBadRequest)
			return
		}

		msg, err := db.InsertTextMessage(conn, roomID, req.Sender, req.Content)
		if err != nil {
			http.Error(w, "failed to save message", http.StatusInternalServerError)
			return
		}

		resp := toMessageResponse(msg)
		if payload, err := json.Marshal(resp); err == nil {
			hub.Broadcast(roomID, payload)
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/api/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/messages.go internal/api/messages_test.go
git commit -m "feat: add messages HTTP handlers"
```

---

### Task 10: HTTP API — dosya yükleme/indirme

**Files:**
- Create: `internal/api/files.go`
- Test: `internal/api/files_test.go`

**Interfaces:**
- Consumes: `db.InsertFile`, `db.InsertFileMessage`, `db.GetFile` (Task 4-5), `toMessageResponse` (Task 9), `ws.Hub` (Task 6)
- Produces: `api.UploadFileHandler(conn *sql.DB, hub *ws.Hub, dataDir string, maxFileSizeBytes int64) http.HandlerFunc`, `api.DownloadFileHandler(conn *sql.DB) http.HandlerFunc`

- [ ] **Step 1: Testi yaz**

`internal/api/files_test.go`:
```go
package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"testing"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func TestUploadAndDownloadFileHandlers(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()
	dataDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/files", UploadFileHandler(conn, hub, dataDir, 10<<20))
	mux.HandleFunc("GET /api/files/{fileID}", DownloadFileHandler(conn))

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("sender", "Yunus")
	part, err := writer.CreateFormFile("file", "test.txt")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	part.Write([]byte("merhaba dunya"))
	writer.Close()

	uploadReq := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/files", body)
	uploadReq.Header.Set("Content-Type", writer.FormDataContentType())
	uploadRec := httptest.NewRecorder()
	mux.ServeHTTP(uploadRec, uploadReq)

	if uploadRec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", uploadRec.Code, uploadRec.Body.String())
	}

	var msg messageResponse
	if err := json.Unmarshal(uploadRec.Body.Bytes(), &msg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if msg.File == nil || msg.File.OriginalName != "test.txt" {
		t.Fatalf("unexpected message: %+v", msg)
	}

	downloadReq := httptest.NewRequest(http.MethodGet, "/api/files/"+strconv.FormatInt(msg.File.ID, 10), nil)
	downloadRec := httptest.NewRecorder()
	mux.ServeHTTP(downloadRec, downloadReq)

	if downloadRec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", downloadRec.Code)
	}
	if downloadRec.Body.String() != "merhaba dunya" {
		t.Errorf("unexpected file contents: %s", downloadRec.Body.String())
	}

	entries, err := os.ReadDir(dataDir + "/files")
	if err != nil {
		t.Fatalf("read stored files dir: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("expected 1 stored file, got %d", len(entries))
	}
}

func TestUploadFileHandler_TooLarge(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}
	hub := ws.NewHub()
	dataDir := t.TempDir()

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/rooms/{roomID}/files", UploadFileHandler(conn, hub, dataDir, 5)) // 5 byte limit

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writer.WriteField("sender", "Yunus")
	part, _ := writer.CreateFormFile("file", "test.txt")
	part.Write([]byte("this is definitely more than five bytes"))
	writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/rooms/"+strconv.FormatInt(room.ID, 10)+"/files", body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", rec.Code, rec.Body.String())
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/api/... -run TestUploadAndDownloadFileHandlers`
Expected: FAIL

- [ ] **Step 3: files.go'yu yaz**

`internal/api/files.go`:
```go
package api

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func UploadFileHandler(conn *sql.DB, hub *ws.Hub, dataDir string, maxFileSizeBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		roomID, err := strconv.ParseInt(r.PathValue("roomID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid room id", http.StatusBadRequest)
			return
		}

		r.Body = http.MaxBytesReader(w, r.Body, maxFileSizeBytes+1<<20) // headroom for multipart overhead
		if err := r.ParseMultipartForm(32 << 20); err != nil {
			http.Error(w, "file too large or invalid form", http.StatusRequestEntityTooLarge)
			return
		}

		sender := strings.TrimSpace(r.FormValue("sender"))
		if sender == "" {
			http.Error(w, "sender is required", http.StatusBadRequest)
			return
		}

		file, header, err := r.FormFile("file")
		if err != nil {
			http.Error(w, "file is required", http.StatusBadRequest)
			return
		}
		defer file.Close()

		if header.Size > maxFileSizeBytes {
			http.Error(w, "file exceeds size limit", http.StatusRequestEntityTooLarge)
			return
		}

		filesDir := filepath.Join(dataDir, "files")
		if err := os.MkdirAll(filesDir, 0o755); err != nil {
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}

		storedName, err := randomFileName(header.Filename)
		if err != nil {
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}
		storedPath := filepath.Join(filesDir, storedName)

		dst, err := os.Create(storedPath)
		if err != nil {
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}
		written, err := io.Copy(dst, file)
		dst.Close()
		if err != nil {
			os.Remove(storedPath)
			http.Error(w, "failed to store file", http.StatusInternalServerError)
			return
		}

		fileRecord, err := db.InsertFile(conn, roomID, header.Filename, storedPath, written)
		if err != nil {
			os.Remove(storedPath)
			http.Error(w, "failed to save file metadata", http.StatusInternalServerError)
			return
		}

		msg, err := db.InsertFileMessage(conn, roomID, sender, fileRecord.ID)
		if err != nil {
			http.Error(w, "failed to save message", http.StatusInternalServerError)
			return
		}

		resp := toMessageResponse(msg)
		if payload, err := json.Marshal(resp); err == nil {
			hub.Broadcast(roomID, payload)
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

func DownloadFileHandler(conn *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		fileID, err := strconv.ParseInt(r.PathValue("fileID"), 10, 64)
		if err != nil {
			http.Error(w, "invalid file id", http.StatusBadRequest)
			return
		}

		file, err := db.GetFile(conn, fileID)
		if err != nil {
			http.Error(w, "file not found", http.StatusNotFound)
			return
		}

		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", file.OriginalName))
		http.ServeFile(w, r, file.StoredPath)
	}
}

func randomFileName(originalName string) (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	ext := filepath.Ext(originalName)
	return hex.EncodeToString(buf) + ext, nil
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/api/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/api/files.go internal/api/files_test.go
git commit -m "feat: add file upload/download HTTP handlers"
```

---

### Task 11: Dosya temizlik job'ı

**Files:**
- Create: `internal/cleanup/cleanup.go`
- Test: `internal/cleanup/cleanup_test.go`

**Interfaces:**
- Consumes: `db.ListFilesOlderThan`, `db.DeleteFile`, `db.InsertFile`, `db.CreateRoom`, `db.Open` (Task 2-4)
- Produces: `cleanup.Once(conn *sql.DB, retentionDays int) (int, error)`, `cleanup.Run(conn *sql.DB, retentionDays int, interval time.Duration, stop <-chan struct{})`

- [ ] **Step 1: Testi yaz**

`internal/cleanup/cleanup_test.go`:
```go
package cleanup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"local-chat/internal/db"
)

func TestOnce_RemovesExpiredFiles(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	room, err := db.CreateRoom(conn, "Genel")
	if err != nil {
		t.Fatalf("create room: %v", err)
	}

	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.txt")
	newPath := filepath.Join(dir, "new.txt")
	os.WriteFile(oldPath, []byte("old"), 0o644)
	os.WriteFile(newPath, []byte("new"), 0o644)

	oldFile, err := db.InsertFile(conn, room.ID, "old.txt", oldPath, 3)
	if err != nil {
		t.Fatalf("insert old file: %v", err)
	}
	if _, err := conn.Exec("UPDATE files SET uploaded_at = ? WHERE id = ?", time.Now().AddDate(0, 0, -40).Unix(), oldFile.ID); err != nil {
		t.Fatalf("backdate: %v", err)
	}

	if _, err := db.InsertFile(conn, room.ID, "new.txt", newPath, 3); err != nil {
		t.Fatalf("insert new file: %v", err)
	}

	deleted, err := Once(conn, 30)
	if err != nil {
		t.Fatalf("cleanup once: %v", err)
	}
	if deleted != 1 {
		t.Fatalf("expected 1 deleted file, got %d", deleted)
	}

	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Error("expected old file to be removed from disk")
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Error("expected new file to remain on disk")
	}

	remaining, err := db.ListFilesOlderThan(conn, time.Now().Unix())
	if err != nil {
		t.Fatalf("list remaining: %v", err)
	}
	if len(remaining) != 1 || remaining[0].OriginalName != "new.txt" {
		t.Errorf("unexpected remaining files: %+v", remaining)
	}
}

func TestRun_StopsOnSignal(t *testing.T) {
	conn, err := db.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer conn.Close()

	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		Run(conn, 30, time.Hour, stop)
		close(done)
	}()

	close(stop)

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after signal")
	}
}
```

- [ ] **Step 2: Testi çalıştır, başarısız olduğunu doğrula**

Run: `go test ./internal/cleanup/...`
Expected: FAIL (`Once`/`Run` tanımlı değil)

- [ ] **Step 3: cleanup.go'yu yaz**

`internal/cleanup/cleanup.go`:
```go
package cleanup

import (
	"database/sql"
	"log"
	"os"
	"time"

	"local-chat/internal/db"
)

func Run(conn *sql.DB, retentionDays int, interval time.Duration, stop <-chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			deleted, err := Once(conn, retentionDays)
			if err != nil {
				log.Printf("cleanup: error: %v", err)
				continue
			}
			if deleted > 0 {
				log.Printf("cleanup: removed %d expired file(s)", deleted)
			}
		}
	}
}

func Once(conn *sql.DB, retentionDays int) (int, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays).Unix()

	files, err := db.ListFilesOlderThan(conn, cutoff)
	if err != nil {
		return 0, err
	}

	deleted := 0
	for _, f := range files {
		if err := os.Remove(f.StoredPath); err != nil && !os.IsNotExist(err) {
			log.Printf("cleanup: failed to remove %s: %v", f.StoredPath, err)
			continue
		}
		if err := db.DeleteFile(conn, f.ID); err != nil {
			log.Printf("cleanup: failed to delete file record %d: %v", f.ID, err)
			continue
		}
		deleted++
	}
	return deleted, nil
}
```

- [ ] **Step 4: Testi çalıştır, geçtiğini doğrula**

Run: `go test ./internal/cleanup/...`
Expected: PASS

- [ ] **Step 5: Commit**

```bash
git add internal/cleanup
git commit -m "feat: add periodic file cleanup job"
```

---

### Task 12: main.go — sunucuyu bağlama

**Files:**
- Create: `cmd/server/main.go`

**Interfaces:**
- Consumes: `config.Load`, `db.Open`, `ws.NewHub`, `cleanup.Run`, tüm `api.*Handler` fonksiyonları (Task 1-11)

- [ ] **Step 1: main.go'yu yaz**

`cmd/server/main.go`:
```go
package main

import (
	"log"
	"net/http"
	"path/filepath"
	"time"

	"local-chat/internal/api"
	"local-chat/internal/cleanup"
	"local-chat/internal/config"
	"local-chat/internal/db"
	"local-chat/internal/ws"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	conn, err := db.Open(filepath.Join(cfg.DataDir, "chat.db"))
	if err != nil {
		log.Fatalf("db error: %v", err)
	}
	defer conn.Close()

	hub := ws.NewHub()

	stop := make(chan struct{})
	defer close(stop)
	go cleanup.Run(conn, cfg.RetentionDays, time.Hour, stop)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/config", api.ConfigHandler(cfg.Names))
	mux.HandleFunc("GET /api/rooms", api.ListRoomsHandler(conn))
	mux.HandleFunc("POST /api/rooms", api.CreateRoomHandler(conn))
	mux.HandleFunc("GET /api/rooms/{roomID}/messages", api.ListMessagesHandler(conn))
	mux.HandleFunc("POST /api/rooms/{roomID}/messages", api.CreateMessageHandler(conn, hub))
	mux.HandleFunc("POST /api/rooms/{roomID}/files", api.UploadFileHandler(conn, hub, cfg.DataDir, cfg.MaxFileSizeBytes))
	mux.HandleFunc("GET /api/files/{fileID}", api.DownloadFileHandler(conn))
	mux.HandleFunc("GET /ws/rooms/{roomID}", api.WSHandler(hub))
	mux.Handle("/", http.FileServer(http.Dir("web")))

	addr := ":" + cfg.Port
	log.Printf("listening on %s", addr)
	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}
```

- [ ] **Step 2: Derlemeyi doğrula**

Run: `go build ./...`
Expected: hatasız derlenir

- [ ] **Step 3: Yerel çalıştırma ile manuel doğrulama**

Run (proje kökünde, ayrı terminalde):
```bash
mkdir -p /tmp/local-chat-data web
NAMES="Yunus,Es" DATA_DIR=/tmp/local-chat-data PORT=8080 go run ./cmd/server
```
Ardından: `curl -X POST localhost:8080/api/rooms -d '{"name":"Genel"}'` ve `curl localhost:8080/api/rooms` ile oda oluşturma/listeleme uçtan uca çalıştığını doğrula. `web/` klasörü Task 13'te doldurulacağı için `/` isteği şimdilik 404 dönebilir — bu adımda önemli olan API uçları.

- [ ] **Step 4: Commit**

```bash
git add cmd/server
git commit -m "feat: wire HTTP server, websocket, and cleanup job in main"
```

---

### Task 13: Frontend — isim seçimi, odalar, mesajlaşma, tema

**Files:**
- Create: `web/index.html`
- Create: `web/style.css`
- Create: `web/app.js`

**Interfaces:**
- Consumes: `GET /api/config`, `GET /api/rooms`, `POST /api/rooms`, `GET /api/rooms/{id}/messages`, `POST /api/rooms/{id}/messages`, `POST /api/rooms/{id}/files`, `GET /api/files/{id}`, `WS /ws/rooms/{id}` (Task 7-9)

- [ ] **Step 1: index.html'i yaz**

`web/index.html`:
```html
<!DOCTYPE html>
<html lang="tr">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Ev Chat</title>
<link rel="manifest" href="/manifest.json">
<link rel="stylesheet" href="/style.css">
</head>
<body>
  <div id="name-screen" class="screen">
    <div class="name-card">
      <h1>Kimsin?</h1>
      <div id="name-list" class="name-list"></div>
    </div>
  </div>

  <div id="app" class="app hidden">
    <aside id="room-panel" class="room-panel">
      <div class="room-panel-header">
        <span>Odalar</span>
        <button id="theme-toggle" title="Tema değiştir">🌓</button>
      </div>
      <div id="room-list" class="room-list"></div>
      <form id="new-room-form" class="new-room-form">
        <input id="new-room-name" type="text" placeholder="Yeni oda adı" required>
        <button type="submit">+</button>
      </form>
    </aside>

    <main id="chat-panel" class="chat-panel hidden">
      <div class="chat-header">
        <button id="back-to-rooms" class="back-btn">←</button>
        <span id="current-room-name"></span>
      </div>
      <div id="message-list" class="message-list"></div>
      <form id="message-form" class="message-form">
        <button id="attach-btn" type="button" title="Dosya ekle">📎</button>
        <input id="file-input" type="file" hidden>
        <input id="message-input" type="text" placeholder="Mesaj yaz..." autocomplete="off">
        <button type="submit">Gönder</button>
      </form>
    </main>
  </div>

  <script src="/app.js"></script>
</body>
</html>
```

- [ ] **Step 2: style.css'i yaz**

`web/style.css`:
```css
:root {
  --bg: #ffffff;
  --bg-secondary: #f2f3f5;
  --text: #1a1a1a;
  --text-secondary: #6b7280;
  --border: #e5e7eb;
  --bubble-self: #2563eb;
  --bubble-self-text: #ffffff;
  --bubble-other: #f2f3f5;
  --bubble-other-text: #1a1a1a;
  --accent: #2563eb;
}

@media (prefers-color-scheme: dark) {
  :root {
    --bg: #16181c;
    --bg-secondary: #1f2229;
    --text: #e5e7eb;
    --text-secondary: #9ca3af;
    --border: #2a2e37;
    --bubble-other: #262a33;
    --bubble-other-text: #e5e7eb;
    --accent: #3b82f6;
  }
}

:root[data-theme="light"] {
  --bg: #ffffff; --bg-secondary: #f2f3f5; --text: #1a1a1a; --text-secondary: #6b7280;
  --border: #e5e7eb; --bubble-other: #f2f3f5; --bubble-other-text: #1a1a1a; --accent: #2563eb;
}
:root[data-theme="dark"] {
  --bg: #16181c; --bg-secondary: #1f2229; --text: #e5e7eb; --text-secondary: #9ca3af;
  --border: #2a2e37; --bubble-other: #262a33; --bubble-other-text: #e5e7eb; --accent: #3b82f6;
}

* { box-sizing: border-box; }
body { margin: 0; font-family: system-ui, -apple-system, "Segoe UI", sans-serif; background: var(--bg); color: var(--text); }
.hidden { display: none !important; }

.screen { display: flex; align-items: center; justify-content: center; height: 100vh; }
.name-card { background: var(--bg-secondary); padding: 2rem; border-radius: 12px; text-align: center; }
.name-list { display: flex; gap: 0.75rem; margin-top: 1rem; flex-wrap: wrap; justify-content: center; }
.name-list button { padding: 0.75rem 1.5rem; border-radius: 8px; border: 1px solid var(--border); background: var(--bg); color: var(--text); cursor: pointer; font-size: 1rem; }
.name-list button:hover { background: var(--accent); color: #fff; }

.app { display: flex; height: 100vh; }
.room-panel { width: 280px; border-right: 1px solid var(--border); display: flex; flex-direction: column; background: var(--bg-secondary); }
.room-panel-header { display: flex; justify-content: space-between; align-items: center; padding: 1rem; font-weight: 600; }
.room-panel-header button { background: none; border: none; font-size: 1.2rem; cursor: pointer; }
.room-list { flex: 1; overflow-y: auto; }
.room-item { padding: 0.75rem 1rem; cursor: pointer; border-bottom: 1px solid var(--border); }
.room-item:hover, .room-item.active { background: var(--accent); color: #fff; }
.new-room-form { display: flex; padding: 0.75rem; gap: 0.5rem; }
.new-room-form input { flex: 1; padding: 0.5rem; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); }
.new-room-form button { border: none; border-radius: 6px; background: var(--accent); color: #fff; padding: 0 0.75rem; cursor: pointer; }

.chat-panel { flex: 1; display: flex; flex-direction: column; }
.chat-header { display: flex; align-items: center; gap: 0.75rem; padding: 1rem; border-bottom: 1px solid var(--border); font-weight: 600; }
.back-btn { display: none; background: none; border: none; font-size: 1.2rem; cursor: pointer; color: var(--text); }
.message-list { flex: 1; overflow-y: auto; padding: 1rem; display: flex; flex-direction: column; gap: 0.5rem; }

.bubble { max-width: 70%; padding: 0.6rem 0.9rem; border-radius: 14px; line-height: 1.4; word-wrap: break-word; }
.bubble .meta { font-size: 0.75rem; opacity: 0.7; margin-bottom: 0.2rem; }
.bubble a { color: inherit; text-decoration: underline; }
.bubble.self { align-self: flex-end; background: var(--bubble-self); color: var(--bubble-self-text); }
.bubble.other { align-self: flex-start; background: var(--bubble-other); color: var(--bubble-other-text); }
.bubble .file-link { display: flex; align-items: center; gap: 0.5rem; }
.bubble .share-btn { background: none; border: none; cursor: pointer; font-size: 1rem; color: inherit; }

.message-form { display: flex; gap: 0.5rem; padding: 0.75rem; border-top: 1px solid var(--border); }
.message-form input[type="text"] { flex: 1; padding: 0.6rem; border-radius: 8px; border: 1px solid var(--border); background: var(--bg); color: var(--text); }
.message-form button { border: none; border-radius: 8px; background: var(--accent); color: #fff; padding: 0 1rem; cursor: pointer; }
#attach-btn { background: none; color: var(--text); font-size: 1.2rem; }

@media (max-width: 768px) {
  .room-panel { width: 100%; }
  .app.show-chat .room-panel { display: none; }
  .app:not(.show-chat) .chat-panel { display: none; }
  .back-btn { display: inline-block; }
}
```

- [ ] **Step 3: app.js'i yaz**

`web/app.js`:
```js
const state = {
  name: localStorage.getItem('chatName') || null,
  theme: localStorage.getItem('chatTheme') || null,
  rooms: [],
  currentRoomId: null,
  socket: null,
};

const nameScreen = document.getElementById('name-screen');
const nameList = document.getElementById('name-list');
const app = document.getElementById('app');
const roomList = document.getElementById('room-list');
const newRoomForm = document.getElementById('new-room-form');
const newRoomInput = document.getElementById('new-room-name');
const chatPanel = document.getElementById('chat-panel');
const messageList = document.getElementById('message-list');
const messageForm = document.getElementById('message-form');
const messageInput = document.getElementById('message-input');
const currentRoomName = document.getElementById('current-room-name');
const backToRooms = document.getElementById('back-to-rooms');
const themeToggle = document.getElementById('theme-toggle');
const attachBtn = document.getElementById('attach-btn');
const fileInput = document.getElementById('file-input');

applyTheme();

function applyTheme() {
  if (state.theme) {
    document.documentElement.setAttribute('data-theme', state.theme);
  }
}

themeToggle.addEventListener('click', () => {
  const current = document.documentElement.getAttribute('data-theme') ||
    (window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light');
  const next = current === 'dark' ? 'light' : 'dark';
  document.documentElement.setAttribute('data-theme', next);
  state.theme = next;
  localStorage.setItem('chatTheme', next);
});

async function init() {
  if (!state.name) {
    const res = await fetch('/api/config');
    const cfg = await res.json();
    renderNamePicker(cfg.names);
    return;
  }
  showApp();
}

function renderNamePicker(names) {
  nameList.innerHTML = '';
  names.forEach((n) => {
    const btn = document.createElement('button');
    btn.textContent = n;
    btn.addEventListener('click', () => {
      state.name = n;
      localStorage.setItem('chatName', n);
      showApp();
    });
    nameList.appendChild(btn);
  });
}

async function showApp() {
  nameScreen.classList.add('hidden');
  app.classList.remove('hidden');
  await loadRooms();
}

async function loadRooms() {
  const res = await fetch('/api/rooms');
  state.rooms = await res.json();
  renderRoomList();
}

function renderRoomList() {
  roomList.innerHTML = '';
  state.rooms.forEach((room) => {
    const item = document.createElement('div');
    item.className = 'room-item' + (room.id === state.currentRoomId ? ' active' : '');
    item.textContent = room.name;
    item.addEventListener('click', () => openRoom(room));
    roomList.appendChild(item);
  });
}

newRoomForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  const name = newRoomInput.value.trim();
  if (!name) return;
  const res = await fetch('/api/rooms', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name }),
  });
  if (res.ok) {
    newRoomInput.value = '';
    await loadRooms();
  }
});

async function openRoom(room) {
  state.currentRoomId = room.id;
  currentRoomName.textContent = room.name;
  chatPanel.classList.remove('hidden');
  app.classList.add('show-chat');
  renderRoomList();

  const res = await fetch(`/api/rooms/${room.id}/messages`);
  const messages = await res.json();
  messageList.innerHTML = '';
  messages.forEach(renderMessage);
  scrollToBottom();

  connectSocket(room.id);
}

backToRooms.addEventListener('click', () => {
  app.classList.remove('show-chat');
});

function connectSocket(roomId) {
  if (state.socket) {
    state.socket.close();
  }
  const protocol = location.protocol === 'https:' ? 'wss' : 'ws';
  state.socket = new WebSocket(`${protocol}://${location.host}/ws/rooms/${roomId}`);
  state.socket.addEventListener('message', (event) => {
    const msg = JSON.parse(event.data);
    renderMessage(msg);
    scrollToBottom();
    notify(msg);
  });
}

messageForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  const content = messageInput.value.trim();
  if (!content || !state.currentRoomId) return;
  messageInput.value = '';
  await fetch(`/api/rooms/${state.currentRoomId}/messages`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ sender: state.name, content }),
  });
});

attachBtn.addEventListener('click', () => fileInput.click());

fileInput.addEventListener('change', async () => {
  const file = fileInput.files[0];
  if (!file || !state.currentRoomId) return;
  const form = new FormData();
  form.append('sender', state.name);
  form.append('file', file);
  await fetch(`/api/rooms/${state.currentRoomId}/files`, { method: 'POST', body: form });
  fileInput.value = '';
});

function renderMessage(msg) {
  const bubble = document.createElement('div');
  bubble.className = 'bubble ' + (msg.sender_name === state.name ? 'self' : 'other');

  const meta = document.createElement('div');
  meta.className = 'meta';
  meta.textContent = msg.sender_name + ' · ' + formatTime(msg.created_at);
  bubble.appendChild(meta);

  if (msg.type === 'file' && msg.file) {
    const wrap = document.createElement('div');
    wrap.className = 'file-link';
    const link = document.createElement('a');
    link.href = `/api/files/${msg.file.id}`;
    link.textContent = '📎 ' + msg.file.original_name;
    link.target = '_blank';
    wrap.appendChild(link);

    if (navigator.share) {
      const shareBtn = document.createElement('button');
      shareBtn.className = 'share-btn';
      shareBtn.textContent = '↗';
      shareBtn.title = 'Paylaş';
      shareBtn.addEventListener('click', () => {
        navigator.share({
          title: msg.file.original_name,
          url: `${location.origin}/api/files/${msg.file.id}`,
        }).catch(() => {});
      });
      wrap.appendChild(shareBtn);
    }
    bubble.appendChild(wrap);
  } else {
    const text = document.createElement('div');
    text.innerHTML = linkify(msg.content);
    bubble.appendChild(text);
  }

  messageList.appendChild(bubble);
}

function linkify(text) {
  const escaped = text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  return escaped.replace(/(https?:\/\/[^\s]+)/g, '<a href="$1" target="_blank" rel="noopener">$1</a>');
}

function formatTime(unixSeconds) {
  return new Date(unixSeconds * 1000).toLocaleTimeString('tr-TR', { hour: '2-digit', minute: '2-digit' });
}

function scrollToBottom() {
  messageList.scrollTop = messageList.scrollHeight;
}

function notify(msg) {
  if (document.visibilityState === 'visible') return;
  if (msg.sender_name === state.name) return;
  if (!('Notification' in window)) return;
  if (Notification.permission === 'granted') {
    new Notification(msg.sender_name, { body: msg.type === 'file' ? '📎 dosya gönderdi' : msg.content });
  }
}

if ('Notification' in window && Notification.permission === 'default') {
  document.addEventListener('click', () => Notification.requestPermission(), { once: true });
}

if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register('/sw.js').catch(() => {});
}

init();
```

- [ ] **Step 4: Sunucuyu çalıştırıp tarayıcıda manuel doğrula**

Run:
```bash
NAMES="Yunus,Es" DATA_DIR=/tmp/local-chat-data PORT=8080 go run ./cmd/server
```
Tarayıcıda `http://localhost:8080` aç: isim seç → oda oluştur → mesaj gönder → başka bir sekmede aynı odayı aç, mesajın anlık göründüğünü doğrula. Sistem temasını değiştirip/tema butonuna basıp görünümün değiştiğini doğrula. Not: service worker kaydı `/sw.js` bulunamadığı için konsolda hata verebilir — Task 14'te çözülecek, engelleyici değil.

- [ ] **Step 5: Commit**

```bash
git add web/index.html web/style.css web/app.js
git commit -m "feat: add frontend - name picker, rooms, chat, theme"
```

---

### Task 14: PWA — manifest, service worker, paylaşım hedefi

**Files:**
- Create: `web/manifest.json`
- Create: `web/sw.js`
- Create: `web/icon.svg`
- Create: `web/share.html`
- Create: `web/share.js`

**Interfaces:**
- Consumes: `POST /api/rooms/{id}/messages`, `POST /api/rooms/{id}/files`, `GET /api/rooms` (Task 7, 9, 10)

- [ ] **Step 1: manifest.json'ı yaz**

`web/manifest.json`:
```json
{
  "name": "Ev Chat",
  "short_name": "Chat",
  "start_url": "/",
  "display": "standalone",
  "background_color": "#16181c",
  "theme_color": "#2563eb",
  "icons": [
    { "src": "/icon.svg", "sizes": "any", "type": "image/svg+xml" }
  ],
  "share_target": {
    "action": "/share-target",
    "method": "POST",
    "enctype": "multipart/form-data",
    "params": {
      "title": "title",
      "text": "text",
      "url": "url",
      "files": [
        { "name": "file", "accept": ["*/*"] }
      ]
    }
  }
}
```

- [ ] **Step 2: icon.svg'yi yaz**

`web/icon.svg`:
```svg
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 128 128"><rect width="128" height="128" rx="24" fill="#2563eb"/><text x="64" y="82" font-size="64" text-anchor="middle" fill="#fff" font-family="system-ui, sans-serif">💬</text></svg>
```

- [ ] **Step 3: sw.js'i yaz**

`web/sw.js`:
```js
const SHARE_CACHE = 'share-target-cache';

self.addEventListener('install', () => self.skipWaiting());
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()));

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (event.request.method === 'POST' && url.pathname === '/share-target') {
    event.respondWith(handleShare(event.request));
  }
});

async function handleShare(request) {
  const formData = await request.formData();
  const file = formData.get('file');
  const text = formData.get('text') || formData.get('url') || '';

  const cache = await caches.open(SHARE_CACHE);
  if (file && file.size > 0) {
    await cache.put('/shared-file', new Response(file, { headers: { 'X-File-Name': file.name } }));
  }
  if (text) {
    await cache.put('/shared-text', new Response(text));
  }

  return Response.redirect('/share.html', 303);
}
```

- [ ] **Step 4: share.html ve share.js'i yaz**

`web/share.html`:
```html
<!DOCTYPE html>
<html lang="tr">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>Paylaş</title>
<link rel="stylesheet" href="/style.css">
</head>
<body>
  <div class="screen">
    <div class="name-card">
      <h1>Nereye gönderilsin?</h1>
      <div id="share-room-list" class="name-list"></div>
      <p id="share-status"></p>
    </div>
  </div>
  <script src="/share.js"></script>
</body>
</html>
```

`web/share.js`:
```js
const roomList = document.getElementById('share-room-list');
const status = document.getElementById('share-status');
const name = localStorage.getItem('chatName');

async function init() {
  if (!name) {
    status.textContent = 'Önce ana sayfada bir isim seç.';
    return;
  }

  const res = await fetch('/api/rooms');
  const rooms = await res.json();
  if (rooms.length === 0) {
    status.textContent = 'Önce bir oda oluştur.';
    return;
  }

  rooms.forEach((room) => {
    const btn = document.createElement('button');
    btn.textContent = room.name;
    btn.addEventListener('click', () => sendTo(room.id));
    roomList.appendChild(btn);
  });
}

async function sendTo(roomId) {
  status.textContent = 'Gönderiliyor...';
  const cache = await caches.open('share-target-cache');

  const fileResponse = await cache.match('/shared-file');
  const textResponse = await cache.match('/shared-text');

  if (fileResponse) {
    const blob = await fileResponse.blob();
    const fileName = fileResponse.headers.get('X-File-Name') || 'paylasilan-dosya';
    const form = new FormData();
    form.append('sender', name);
    form.append('file', blob, fileName);
    await fetch(`/api/rooms/${roomId}/files`, { method: 'POST', body: form });
    await cache.delete('/shared-file');
  } else if (textResponse) {
    const text = await textResponse.text();
    await fetch(`/api/rooms/${roomId}/messages`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ sender: name, content: text }),
    });
    await cache.delete('/shared-text');
  }

  status.textContent = 'Gönderildi!';
  setTimeout(() => { location.href = '/'; }, 800);
}

init();
```

- [ ] **Step 5: Manuel doğrulama**

Run: `NAMES="Yunus,Es" DATA_DIR=/tmp/local-chat-data PORT=8080 go run ./cmd/server`

Telefonda aynı ağdaki `http://<pi-ip>:8080` adresini Chrome'da aç, "Ana ekrana ekle" ile PWA olarak kur. Galeri uygulamasından bir fotoğrafı paylaş menüsünden "Ev Chat"e paylaş, oda seçip gönderildiğini doğrula. (Bu adım gerçek bir mobil cihaz/HTTPS ya da `localhost` gerektirir — Web Share Target API sadece kurulu PWA'larda çalışır; masaüstünde test edilemez.)

- [ ] **Step 6: Commit**

```bash
git add web/manifest.json web/sw.js web/icon.svg web/share.html web/share.js
git commit -m "feat: add PWA manifest, service worker, and share target"
```

---

### Task 15: Docker paketleme

**Files:**
- Create: `Dockerfile`
- Create: `docker-compose.yml`
- Create: `.dockerignore`

**Interfaces:**
- Consumes: `cmd/server` binary, `web/` statik dosyaları, tüm env var'lar (Global Constraints)

- [ ] **Step 1: .dockerignore'u yaz**

`.dockerignore`:
```
.git
docs
*.md
```

- [ ] **Step 2: Dockerfile'ı yaz**

`Dockerfile`:
```dockerfile
FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/server ./cmd/server

FROM alpine:3.20
COPY --from=builder /out/server /server
COPY web /web
WORKDIR /
ENV DATA_DIR=/data
EXPOSE 8080
ENTRYPOINT ["/server"]
```

Not: Final stage `scratch` yerine `alpine` kullanılıyor çünkü çok büyük dosya yüklemelerinde Go'nun `multipart.Form` işleyicisi geçici dosyaları `/tmp` altına yazar — `scratch` imajda `/tmp` yoktur. Alpine hâlâ ~10-15MB civarında kalır ve `/tmp` içerir.

- [ ] **Step 3: docker-compose.yml'i yaz**

`docker-compose.yml`:
```yaml
services:
  chat:
    build: .
    container_name: local-chat
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      NAMES: "Yunus,Es"
      PORT: "8080"
      DATA_DIR: "/data"
      MAX_FILE_SIZE_MB: "300"
      FILE_RETENTION_DAYS: "30"
      GOMEMLIMIT: "64MiB"
    volumes:
      - chat-data:/data

volumes:
  chat-data:
```

- [ ] **Step 4: İmajı derle ve çalıştır**

Run:
```bash
docker compose build
docker compose up -d
```
Ardından `curl localhost:8080/api/rooms` ile 200/`[]` yanıtı geldiğini, `docker stats local-chat` ile bellek kullanımının düşük (birkaç MB - birkaç on MB) olduğunu doğrula. `docker compose down && docker compose up -d` sonrası oda/mesajların volume sayesinde kalıcı olduğunu doğrula.

- [ ] **Step 5: Commit**

```bash
git add Dockerfile docker-compose.yml .dockerignore
git commit -m "feat: add Docker packaging"
```

---

## Uygulama sonrası doğrulama

Tüm task'lar tamamlandıktan sonra:
1. `go test ./...` — tüm paketler PASS.
2. `docker compose up -d` — container ayakta, `docker stats` ile bellek makul seviyede.
3. İki farklı tarayıcı sekmesi/cihazdan aynı odaya girip mesajın anlık iki tarafta da göründüğünü doğrula.
4. Dosya yükleyip indir, mobilde paylaş butonunu dene.
5. Tema butonuna bas, açık/koyu geçişin ve `localStorage` kalıcılığının çalıştığını doğrula.
