package db

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	ID           int64
	Username     string
	Role         string
	PasswordHash string
	CreatedAt    int64
}

func CreateUser(conn *sql.DB, username, password, role string) (User, error) {
	if role != "admin" && role != "member" {
		return User{}, fmt.Errorf("invalid role %q: must be admin or member", role)
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}
	now := time.Now().Unix()
	res, err := conn.Exec(
		`INSERT INTO users (username, password_hash, role, created_at) VALUES (?, ?, ?, ?)`,
		username, string(hash), role, now,
	)
	if err != nil {
		return User{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return User{}, err
	}
	u := User{
		ID:           id,
		Username:     username,
		Role:         role,
		PasswordHash: string(hash),
		CreatedAt:    now,
	}
	if role == "member" {
		genel, err := EnsureGenel(conn)
		if err != nil {
			return User{}, fmt.Errorf("ensure Genel: %w", err)
		}
		if err := AddRoomMember(conn, genel.ID, id); err != nil {
			return User{}, fmt.Errorf("add Genel membership: %w", err)
		}
	}
	return u, nil
}

func GetUserByUsername(conn *sql.DB, username string) (User, error) {
	var u User
	err := conn.QueryRow(
		`SELECT id, username, password_hash, role, created_at FROM users WHERE username = ?`,
		username,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if err != nil {
		return User{}, err
	}
	return u, nil
}

// UsernameExists reports whether an account uses the given name, ignoring case
// so guests cannot impersonate a member by changing capitalisation.
func UsernameExists(conn *sql.DB, username string) (bool, error) {
	var n int
	err := conn.QueryRow(
		`SELECT COUNT(*) FROM users WHERE LOWER(username) = LOWER(?)`,
		username,
	).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func GetUserByID(conn *sql.DB, id int64) (User, error) {
	var u User
	err := conn.QueryRow(
		`SELECT id, username, password_hash, role, created_at FROM users WHERE id = ?`,
		id,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt)
	if err != nil {
		return User{}, err
	}
	return u, nil
}

func ListUsers(conn *sql.DB) ([]User, error) {
	rows, err := conn.Query(
		`SELECT id, username, password_hash, role, created_at FROM users ORDER BY created_at ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &u.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func UpdateUserPassword(conn *sql.DB, id int64, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	res, err := conn.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, string(hash), id)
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
	return nil
}

func UpdateUserRole(conn *sql.DB, id int64, role string) error {
	if role != "admin" && role != "member" {
		return fmt.Errorf("invalid role %q: must be admin or member", role)
	}
	res, err := conn.Exec(`UPDATE users SET role = ? WHERE id = ?`, role, id)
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
	if role == "member" {
		genel, err := EnsureGenel(conn)
		if err != nil {
			return fmt.Errorf("ensure Genel: %w", err)
		}
		if err := AddRoomMember(conn, genel.ID, id); err != nil {
			return fmt.Errorf("add Genel membership: %w", err)
		}
	}
	return nil
}

func DeleteUser(conn *sql.DB, id int64) error {
	res, err := conn.Exec(`DELETE FROM users WHERE id = ?`, id)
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
	return nil
}

func CountUsers(conn *sql.DB) (int, error) {
	var n int
	err := conn.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func BootstrapAdmin(conn *sql.DB, bootstrap string) error {
	n, err := CountUsers(conn)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	user, pass, ok := strings.Cut(bootstrap, ":")
	if !ok || user == "" || pass == "" {
		return fmt.Errorf("invalid BOOTSTRAP_ADMIN format: expected user:pass")
	}
	_, err = CreateUser(conn, user, pass, "admin")
	return err
}

func AddRoomMember(conn *sql.DB, roomID, userID int64) error {
	_, err := conn.Exec(
		`INSERT OR IGNORE INTO room_members (room_id, user_id) VALUES (?, ?)`,
		roomID, userID,
	)
	return err
}
