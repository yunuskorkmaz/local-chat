package db

import (
	"database/sql"
	"time"
)

type Room struct {
	ID            int64
	Name          string
	CreatedAt     int64
	GuestCanView  bool
	GuestCanWrite bool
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

func scanRoom(scanner interface{ Scan(dest ...any) error }) (Room, error) {
	var r Room
	var guestCanView, guestCanWrite int
	err := scanner.Scan(&r.ID, &r.Name, &r.CreatedAt, &guestCanView, &guestCanWrite)
	if err != nil {
		return Room{}, err
	}
	r.GuestCanView = guestCanView != 0
	r.GuestCanWrite = guestCanWrite != 0
	return r, nil
}

const roomSelectCols = `id, name, created_at, guest_can_view, guest_can_write`

func ListRooms(conn *sql.DB) ([]Room, error) {
	rows, err := conn.Query(`SELECT ` + roomSelectCols + ` FROM rooms ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rooms []Room
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		rooms = append(rooms, r)
	}
	return rooms, rows.Err()
}

func GetRoomByName(conn *sql.DB, name string) (Room, error) {
	return scanRoom(conn.QueryRow(`SELECT `+roomSelectCols+` FROM rooms WHERE name = ?`, name))
}

func GetRoomByID(conn *sql.DB, id int64) (Room, error) {
	return scanRoom(conn.QueryRow(`SELECT `+roomSelectCols+` FROM rooms WHERE id = ?`, id))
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
