package db

import (
	"database/sql"
	"fmt"
)

func CanViewRoom(conn *sql.DB, userID int64, role string, roomID int64) (bool, error) {
	switch role {
	case "admin":
		var id int64
		err := conn.QueryRow(`SELECT id FROM rooms WHERE id = ?`, roomID).Scan(&id)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, nil
	case "guest":
		var guestCanView, guestCanWrite int
		err := conn.QueryRow(
			`SELECT guest_can_view, guest_can_write FROM rooms WHERE id = ?`, roomID,
		).Scan(&guestCanView, &guestCanWrite)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return guestCanView == 1 || guestCanWrite == 1, nil
	case "member":
		return isRoomMember(conn, userID, roomID)
	default:
		return false, fmt.Errorf("unknown role %q", role)
	}
}

func CanWriteRoom(conn *sql.DB, userID int64, role string, roomID int64) (bool, error) {
	switch role {
	case "admin":
		var id int64
		err := conn.QueryRow(`SELECT id FROM rooms WHERE id = ?`, roomID).Scan(&id)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return true, nil
	case "guest":
		var guestCanWrite int
		err := conn.QueryRow(`SELECT guest_can_write FROM rooms WHERE id = ?`, roomID).Scan(&guestCanWrite)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		return guestCanWrite == 1, nil
	case "member":
		return isRoomMember(conn, userID, roomID)
	default:
		return false, fmt.Errorf("unknown role %q", role)
	}
}

func isRoomMember(conn *sql.DB, userID, roomID int64) (bool, error) {
	var n int
	err := conn.QueryRow(
		`SELECT COUNT(*) FROM room_members WHERE room_id = ? AND user_id = ?`,
		roomID, userID,
	).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func ListVisibleRooms(conn *sql.DB, userID int64, role string) ([]Room, error) {
	var (
		rows *sql.Rows
		err  error
	)
	switch role {
	case "admin":
		rows, err = conn.Query(`SELECT ` + roomSelectCols + ` FROM rooms ORDER BY created_at ASC`)
	case "guest":
		rows, err = conn.Query(
			`SELECT ` + roomSelectCols + ` FROM rooms
			 WHERE guest_can_view = 1 OR guest_can_write = 1
			 ORDER BY created_at ASC`,
		)
	case "member":
		rows, err = conn.Query(
			`SELECT r.id, r.name, r.created_at, r.guest_can_view, r.guest_can_write
			 FROM rooms r
			 INNER JOIN room_members m ON m.room_id = r.id
			 WHERE m.user_id = ?
			 ORDER BY r.created_at ASC`,
			userID,
		)
	default:
		return nil, fmt.Errorf("unknown role %q", role)
	}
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

func ListRoomMemberIDs(conn *sql.DB, roomID int64) ([]int64, error) {
	rows, err := conn.Query(
		`SELECT user_id FROM room_members WHERE room_id = ? ORDER BY user_id ASC`,
		roomID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func SetRoomAccess(conn *sql.DB, roomID int64, memberIDs []int64, guestCanView, guestCanWrite bool) error {
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM room_members WHERE room_id = ?`, roomID); err != nil {
		return err
	}
	for _, uid := range memberIDs {
		if _, err := tx.Exec(
			`INSERT INTO room_members (room_id, user_id) VALUES (?, ?)`,
			roomID, uid,
		); err != nil {
			return err
		}
	}
	// Write implies view.
	if guestCanWrite {
		guestCanView = true
	}
	gcv, gcw := 0, 0
	if guestCanView {
		gcv = 1
	}
	if guestCanWrite {
		gcw = 1
	}
	res, err := tx.Exec(
		`UPDATE rooms SET guest_can_view = ?, guest_can_write = ? WHERE id = ?`,
		gcv, gcw, roomID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return tx.Commit()
}
