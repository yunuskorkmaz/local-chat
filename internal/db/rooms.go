package db

import (
	"database/sql"
	"time"
)

type Room struct {
	ID           int64
	Name         string
	CreatedAt    int64
	GuestCanView bool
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
	return Room{ID: id, Name: name, CreatedAt: now, GuestCanView: false}, nil
}

func ListRooms(conn *sql.DB) ([]Room, error) {
	rows, err := conn.Query("SELECT id, name, created_at, guest_can_view FROM rooms ORDER BY created_at ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rooms []Room
	for rows.Next() {
		var r Room
		var guestCanView int
		if err := rows.Scan(&r.ID, &r.Name, &r.CreatedAt, &guestCanView); err != nil {
			return nil, err
		}
		r.GuestCanView = guestCanView != 0
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}

func GetRoomByName(conn *sql.DB, name string) (Room, error) {
	var r Room
	var guestCanView int
	err := conn.QueryRow(
		`SELECT id, name, created_at, guest_can_view FROM rooms WHERE name = ?`,
		name,
	).Scan(&r.ID, &r.Name, &r.CreatedAt, &guestCanView)
	if err != nil {
		return Room{}, err
	}
	r.GuestCanView = guestCanView != 0
	return r, nil
}

func EnsureGenel(conn *sql.DB) (Room, error) {
	r, err := GetRoomByName(conn, "Genel")
	if err == nil {
		return r, nil
	}
	if err != sql.ErrNoRows {
		return Room{}, err
	}
	return CreateRoom(conn, "Genel")
}
