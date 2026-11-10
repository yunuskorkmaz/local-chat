# Ev Chat — Design

Self-hosted real-time chat for a home network or small team. One Docker container, SQLite persistence, no external services.

## Goals

- Low resource usage
- Real-time messaging and file sharing
- Multiple rooms with access control
- Simple username/password auth, plus optional guest access
- Works in a browser on desktop and mobile (PWA)

## Non-goals

- Built-in TLS, SSO or 2FA (HTTPS comes from a reverse proxy such as Cloudflare; see the v2 design for what internet exposure implies)
- Password complexity rules or email reset flows
- Message edit/delete
- Direct messages as a separate product surface

## Architecture

A single Go binary serves the HTTP API, WebSocket hub, and static web UI.

| Piece | Role |
|---|---|
| HTTP API | Auth, rooms, messages, files, admin endpoints |
| WebSocket | Per-room realtime fan-out for new messages/files |
| SQLite (`modernc.org/sqlite`) | Rooms, users, ACL, message/file metadata |
| Disk (`DATA_DIR/files`) | Uploaded file blobs |
| Vanilla HTML/CSS/JS | No frontend framework or build step |

Persistent state lives under `DATA_DIR` (Docker volume `/data` by default): `chat.db` + `files/`.

## Roles

| Role | Sign-in | Capabilities |
|---|---|---|
| **admin** | Required | All rooms; create rooms; manage users; set room ACL |
| **member** | Required | Read/write rooms they belong to (default: **Genel**) |
| **guest** | Not required | Rooms with guest view (and write if enabled) |

Guests are not stored as users. Message sender for guests is shown as `Misafir`. Logged-in senders use their username (taken from the session, never trusted from the client).

## Authentication

- Signed httpOnly session cookie (`SESSION_SECRET`)
- `SameSite=Lax`; `Secure` off for plain HTTP LAN use
- ~30 day expiry; logout clears the cookie
- Passwords hashed with bcrypt (no minimum length)
- `BOOTSTRAP_ADMIN=username:password` creates the first admin when the user table is empty, then is ignored

## Data model

```
users(id, username UNIQUE, password_hash, role[admin|member], created_at)

rooms(id, name UNIQUE, created_at, guest_can_view, guest_can_write)

room_members(room_id, user_id)  -- membership = write (and view) for members

files(id, room_id, original_name, stored_path, size_bytes, uploaded_at)

messages(id, room_id, sender_name, type[text|file], content, file_id, created_at)
```

### Defaults

- Seed room **Genel** on startup if missing
- New members are added to **Genel**
- Admins bypass `room_members`
- New rooms are admin-only until members/guests are granted access
- `guest_can_write` implies view

### Permission matrix

| Action | Admin | Member | Guest |
|---|---|---|---|
| List rooms | All | Genel + membership | `guest_can_view` or `guest_can_write` |
| Read / WS / download | All | Visible rooms | Visible rooms |
| Write / upload | All | Membership | Only if `guest_can_write` |
| Create room / ACL | Yes | No | No |
| Manage users | Yes | No | No |

## Messaging & files

- Text messages are stored indefinitely
- Files are stored on disk; metadata in SQLite
- Configurable max upload size (`MAX_FILE_SIZE_MB`, default 300)
- Hourly cleanup removes files older than `FILE_RETENTION_DAYS` (default 30)
- URLs in text are linkified; browser notifications when the tab is hidden

## PWA

- Web app manifest + service worker
- Share target for mobile “Share to Ev Chat” (signed-in users)

## UI

- Login screen with guest continue
- Desktop: room sidebar + chat panel
- Mobile: full-screen room list / chat with back navigation
- Account modal: password change; admins also manage users
- Room settings (⚙, admin): member checklist, guest view, guest write
- System theme by default; manual light/dark toggle

## Configuration

See [README](../../README.md) for the full environment variable list. Required in production: `SESSION_SECRET`. Optional first-boot: `BOOTSTRAP_ADMIN`.

## Testing

- Go unit/integration tests for config, DB, ACL, auth, and HTTP handlers (in-memory SQLite)
- WebSocket broadcast covered by API tests
- Frontend verified manually in the browser
