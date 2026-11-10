package db

const schema = `
CREATE TABLE IF NOT EXISTS rooms (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	created_at INTEGER NOT NULL,
	guest_can_view INTEGER NOT NULL DEFAULT 0,
	guest_can_write INTEGER NOT NULL DEFAULT 0
);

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

CREATE TABLE IF NOT EXISTS room_reads (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
	last_read_message_id INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, room_id)
);

CREATE TABLE IF NOT EXISTS message_reactions (
	message_id INTEGER NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
	reactor_key TEXT NOT NULL,
	emoji TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (message_id, reactor_key, emoji)
);

CREATE TABLE IF NOT EXISTS push_subscriptions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	endpoint TEXT NOT NULL UNIQUE,
	p256dh TEXT NOT NULL,
	auth TEXT NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS room_mutes (
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	room_id INTEGER NOT NULL REFERENCES rooms(id) ON DELETE CASCADE,
	PRIMARY KEY (user_id, room_id)
);

CREATE INDEX IF NOT EXISTS idx_messages_room_id ON messages(room_id, id);
CREATE INDEX IF NOT EXISTS idx_messages_room_created ON messages(room_id, created_at);
CREATE INDEX IF NOT EXISTS idx_files_uploaded_at ON files(uploaded_at);
`
