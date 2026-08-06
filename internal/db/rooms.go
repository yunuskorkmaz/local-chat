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
