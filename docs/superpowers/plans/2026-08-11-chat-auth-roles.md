# Chat Auth, Roles & Room ACL Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add username/password login, admin/member/guest roles, and per-room ACL so guests read allowed rooms without login and members only write rooms they are granted (plus default Genel).

**Architecture:** Signed httpOnly session cookie; users/room_members/guest_can_view in SQLite; auth middleware on API/WS; sender taken from session; bootstrap admin via `BOOTSTRAP_ADMIN` env; admin UI for users and room access.

**Tech Stack:** Go 1.26, `golang.org/x/crypto/bcrypt`, `modernc.org/sqlite`, gorilla/websocket, vanilla JS frontend.

**Spec:** `docs/superpowers/specs/2026-08-11-chat-auth-roles-design.md`

## Global Constraints

- No password minimum length.
- Roles: `admin` | `member` (DB); `guest` is cookie-less context only.
- `SESSION_SECRET` required; `BOOTSTRAP_ADMIN=user:pass` only when users table empty.
- `NAMES` removed from config.
- Cookie: HttpOnly, SameSite=Lax, Secure=false (LAN HTTP), ~30 day expiry.
- Default room name exactly `Genel`.
- CGO_ENABLED=0; tests with `:memory:` SQLite where possible.

## File map

| File | Responsibility |
|------|----------------|
| `internal/config/config.go` | SESSION_SECRET, BOOTSTRAP_ADMIN; drop NAMES |
| `internal/db/schema.go` + migrate | users, room_members, guest_can_view |
| `internal/db/users.go` | user CRUD, bcrypt, bootstrap, Genel membership |
| `internal/db/rooms.go` | Room + GuestCanView; EnsureGenel; access helpers |
| `internal/db/acl.go` | CanViewRoom, CanWriteRoom, ListVisibleRooms, SetRoomAccess |
| `internal/auth/session.go` | sign/verify cookie |
| `internal/auth/context.go` | AuthContext + request helpers |
| `internal/api/auth.go` | login/logout/me |
| `internal/api/middleware.go` | attach AuthContext |
| `internal/api/users.go` | admin user CRUD |
| `internal/api/rooms.go` | ACL-filtered list/create; access endpoints |
| `internal/api/messages.go` / `files.go` / `ws.go` | enforce view/write; sender from session |
| `cmd/server/main.go` | wire auth, bootstrap, seed Genel |
| `web/*` | login/guest UI, hide write for guest, admin panel |
| `docker-compose*.yml` | SESSION_SECRET, BOOTSTRAP_ADMIN |

---

### Task 1: Config — SESSION_SECRET / BOOTSTRAP_ADMIN, drop NAMES

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`

**Interfaces:**
- Produces: `Config{Port, DataDir, MaxFileSizeBytes, RetentionDays, SessionSecret string, BootstrapAdmin string}` — no `Names`
- `Load() (Config, error)` — error if `SESSION_SECRET` empty

- [ ] **Step 1: Update tests** — remove NAMES tests; require SESSION_SECRET; optional BOOTSTRAP_ADMIN

- [ ] **Step 2: Implement config.go** — `SessionSecret` from env (required); `BootstrapAdmin` from env (optional); remove NAMES logic

- [ ] **Step 3: `go test ./internal/config/...`** — PASS

- [ ] **Step 4: Commit** `feat: replace NAMES config with session secret and bootstrap admin`

---

### Task 2: Schema migrate — users, room_members, guest_can_view

**Files:**
- Modify: `internal/db/schema.go`
- Modify: `internal/db/db.go` — run migrate after schema
- Create: `internal/db/migrate.go`
- Modify: `internal/db/db_test.go`
- Modify: `internal/db/rooms.go` — add `GuestCanView bool` to `Room`; update CreateRoom/ListRooms SQL

**Interfaces:**
- Produces: tables `users`, `room_members`; column `rooms.guest_can_view`; `Room.GuestCanView bool`
- `migrate(conn *sql.DB) error` — idempotent ALTER for guest_can_view if missing

Schema additions:
```sql
CREATE TABLE IF NOT EXISTS users (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  username TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  role TEXT NOT NULL CHECK(role IN ('admin','member')),
  created_at INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS room_members (
  room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
  user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  PRIMARY KEY (room_id, user_id)
);
```
Rooms CREATE includes `guest_can_view INTEGER NOT NULL DEFAULT 0`. Migrate existing DBs with `ALTER TABLE rooms ADD COLUMN guest_can_view INTEGER NOT NULL DEFAULT 0` when column missing (pragma table_info).

- [ ] **Step 1: Failing test** — Open memory DB, assert users/room_members exist and rooms have guest_can_view

- [ ] **Step 2: Implement schema + migrate + Room.GuestCanView**

- [ ] **Step 3: `go test ./internal/db/...`** — PASS (fix CreateRoom insert to include guest_can_view default)

- [ ] **Step 4: Commit** `feat: add users, room_members, and guest_can_view schema`

---

### Task 3: Users CRUD, bcrypt, bootstrap, Genel seed

**Files:**
- Create: `internal/db/users.go`, `internal/db/users_test.go`
- Modify: `internal/db/rooms.go` — `EnsureGenel(conn) (Room, error)`, `GetRoomByName`
- Create: helpers in users for AddRoomMember

**Interfaces:**
- `type User struct { ID int64; Username, Role string; PasswordHash string; CreatedAt int64 }`
- `CreateUser(conn, username, password, role string) (User, error)` — bcrypt cost default; if role==member, add to Genel
- `GetUserByUsername`, `GetUserByID`, `ListUsers`, `UpdateUserPassword`, `UpdateUserRole`, `DeleteUser`
- `CountUsers(conn) (int, error)`
- `BootstrapAdmin(conn, bootstrap string) error` — parse `user:pass`; no-op if CountUsers>0; CreateUser admin
- `EnsureGenel(conn) (Room, error)`
- `AddRoomMember(conn, roomID, userID int64) error`

- [ ] **Step 1: Tests** — create member → in Genel; bootstrap once; second bootstrap no-op; wrong role rejected

- [ ] **Step 2: Implement**

- [ ] **Step 3: `go test ./internal/db/...`** PASS

- [ ] **Step 4: Commit** `feat: add users CRUD, bootstrap admin, and Genel seed`

---

### Task 4: ACL helpers

**Files:**
- Create: `internal/db/acl.go`, `internal/db/acl_test.go`
- Extend Room if needed: ListVisible returns GuestCanView

**Interfaces:**
- `CanViewRoom(conn, userID int64, role string, roomID int64) (bool, error)` — admin true; guest role uses guest_can_view; member uses room_members
- `CanWriteRoom(conn, userID int64, role string, roomID int64) (bool, error)` — admin true; guest false; member room_members
- `ListVisibleRooms(conn, userID int64, role string) ([]Room, error)`
- `ListRoomMemberIDs(conn, roomID int64) ([]int64, error)`
- `SetRoomAccess(conn, roomID int64, memberIDs []int64, guestCanView bool) error` — replace members set + update guest_can_view

For guest, pass `role=="guest"` and `userID==0`.

- [ ] **Step 1: Tests** covering admin/member/guest matrix

- [ ] **Step 2: Implement**

- [ ] **Step 3: PASS + commit** `feat: add room ACL helpers`

---

### Task 5: Session cookie + AuthContext

**Files:**
- Create: `internal/auth/session.go`, `internal/auth/session_test.go`
- Create: `internal/auth/context.go`

**Interfaces:**
- Cookie name: `session`
- `IssueSession(secret string, userID int64, username, role string, ttl time.Duration) (cookieValue string, err error)` — HMAC-SHA256 over `userID|username|role|expiryUnix`, base64
- `ParseSession(secret, cookieValue string) (userID int64, username, role string, err error)` — reject expired/bad sig
- `type Context struct { UserID int64; Username, Role string }` — Role `guest` when anonymous
- `Guest() Context`
- `WithContext(ctx context.Context, a Context) context.Context` / `FromContext(ctx) Context`

- [ ] **Step 1–4: TDD + commit** `feat: add signed session cookie helpers`

---

### Task 6: Auth HTTP handlers + middleware

**Files:**
- Create: `internal/api/auth.go`, `internal/api/auth_test.go`
- Create: `internal/api/middleware.go`
- Modify: `internal/api/config.go` — return `{auth_required:true}` or remove names; keep minimal public config if needed

**Interfaces:**
- `Middleware(secret string, next http.Handler) http.Handler` — parse cookie → Context; else Guest; put on request context
- `LoginHandler(conn, secret) http.HandlerFunc` — verify bcrypt; Set-Cookie
- `LogoutHandler() http.HandlerFunc`
- `MeHandler() http.HandlerFunc`
- `RequireAdmin(next)` / use inline checks in handlers

- [ ] **Step 1–4: TDD + commit** `feat: add login, logout, me, and auth middleware`

---

### Task 7: Enforce ACL on rooms/messages/files/ws

**Files:**
- Modify: `internal/api/rooms.go`, `messages.go`, `files.go`, `ws.go` + tests
- CreateMessage/Upload: sender = `FromContext`.Username; require CanWriteRoom
- List/Download/WS: require CanViewRoom
- CreateRoom: RequireAdmin only
- DownloadFileHandler: need conn lookup file.room_id then CanView
- WSHandler: needs `conn` + `secret` or Context from middleware — pass `conn *sql.DB` and read cookie via same ParseSession if WS upgrade skips middleware; prefer wrapping so cookie available on `r`

**Handler signature changes:**
- `ListRoomsHandler(conn)` → uses FromContext + ListVisibleRooms
- `CreateRoomHandler(conn)` → admin only
- `ListMessagesHandler(conn)`, `CreateMessageHandler(conn, hub)` — ACL
- `UploadFileHandler(...)`, `DownloadFileHandler(conn)` — ACL
- `WSHandler(hub, conn, secret string)` — verify view before register

Update all tests to create users/sessions or set context via `req = req.WithContext(auth.WithContext(...))`.

- [ ] **Step 1–4: TDD + commit** `feat: enforce room ACL on API and websocket`

---

### Task 8: Admin users + room access API

**Files:**
- Create: `internal/api/users.go`, `users_test.go`
- Modify: `internal/api/rooms.go` — Get/Put access

**Interfaces:**
- `ListUsersHandler`, `CreateUserHandler`, `PatchUserHandler`, `DeleteUserHandler` — admin only
- `GetRoomAccessHandler`, `PutRoomAccessHandler` — admin only
- PUT body: `{"member_ids":[1,2],"guest_can_view":true}`

- [ ] **Step 1–4: TDD + commit** `feat: add admin user and room access APIs`

---

### Task 9: Wire main.go + docker compose

**Files:**
- Modify: `cmd/server/main.go`
- Modify: `docker-compose.yml`, `docker-compose.homelab.yml`
- On boot: EnsureGenel, BootstrapAdmin

```go
mux.Handle("GET /api/me", api.Middleware(cfg.SessionSecret, api.MeHandler()))
// or wrap entire API mux
```

Prefer one `apiMux` wrapped with Middleware for all `/api/` and `/ws/` routes; static `/` unwrapped.

- [ ] **Step 1: Wire + `go build ./...` + `go test ./...`**
- [ ] **Step 2: Commit** `feat: wire auth middleware, bootstrap, and env in server`

---

### Task 10: Frontend — login, guest, admin panel

**Files:**
- Modify: `web/index.html`, `app.js`, `style.css`, `share.js`

Behavior:
- On load `GET /api/me`; if guest show login screen with guest button; if member/admin show app
- Remove name picker / localStorage chatName for identity
- Guest: hide message form, attach, new-room form; no share
- Admin: users section + per-room access UI (member checkboxes + guest toggle)
- Messages/files: no `sender` field in body (server fills)
- share.js: require logged-in (me.role != guest) else redirect login

- [ ] **Step 1: Implement UI**
- [ ] **Step 2: Manual check locally if possible**
- [ ] **Step 3: Commit** `feat: add login, guest read-only, and admin ACL UI`

---

### Task 11: Deploy to Pi

**Files on Pi:** `~/homelab/chat/`

- Sync code; set `SESSION_SECRET` and `BOOTSTRAP_ADMIN=yunus:<pass>` in compose
- Remove `NAMES`
- `docker compose up -d --build`
- Verify login + guest + create Nur admin via UI
- Remove BOOTSTRAP_ADMIN after first boot (optional)

- [ ] **Step 1: Deploy + verify**
- [ ] **Step 2: Commit any compose template fixes** `chore: update homelab compose for auth env`

---

## Spec coverage checklist

| Spec item | Task |
|-----------|------|
| Bootstrap admin env | 1, 3, 9 |
| Session cookie | 5, 6 |
| users / room_members / guest_can_view | 2, 3, 4 |
| Genel default + member auto-join | 3 |
| Admin/member/guest matrix | 4, 7 |
| Login/logout/me | 6, 10 |
| Admin user + ACL APIs | 8 |
| Sender from session | 7, 10 |
| UI login/guest/admin | 10 |
| Docker/Pi | 9, 11 |
