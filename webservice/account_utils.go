package webservice

import (
	"database/sql"
	"encoding/json"
	"scrmux/consts"

	"github.com/go-webauthn/webauthn/webauthn"
)

func loadUserCredentials(u *accountUser, rpID string) error {
	query := "SELECT credential FROM passkeys WHERE user_id = ?"
	args := []any{u.id}
	if rpID != "" {
		query += " AND rp_id = ?"
		args = append(args, rpID)
	}
	rows, err := consts.DB.Query(query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var data []byte
		var credential webauthn.Credential
		if err := rows.Scan(&data); err != nil {
			return err
		}
		if err := json.Unmarshal(data, &credential); err != nil {
			return err
		}
		u.credentials = append(u.credentials, credential)
	}
	return rows.Err()
}

func adminUserID() (int, error) {
	var id int
	err := consts.DB.QueryRow("SELECT id FROM users WHERE role = 'admin' ORDER BY id LIMIT 1").Scan(&id)
	return id, err
}

func accountUserByName(name string) (*accountUser, error) {
	u := &accountUser{}
	query := `SELECT u.id, u.username, s.user_handle FROM users u
		JOIN user_security s ON s.user_id = u.id WHERE u.role = 'admin'`
	args := []any{}
	if name != "" {
		query += " AND u.username = ?"
		args = append(args, name)
	}
	if err := consts.DB.QueryRow(query+" ORDER BY u.id LIMIT 1", args...).Scan(&u.id, &u.name, &u.handle); err != nil {
		return nil, err
	}
	if err := loadUserCredentials(u, ""); err != nil {
		return nil, err
	}
	return u, nil
}

func accountUserByHandle(rawID, userHandle []byte, rpID string) (*accountUser, error) {
	if len(rawID) == 0 || len(userHandle) == 0 {
		return nil, sql.ErrNoRows
	}
	u := &accountUser{}
	err := consts.DB.QueryRow(`SELECT u.id, u.username, s.user_handle
		FROM passkeys p
		JOIN users u ON u.id = p.user_id
		JOIN user_security s ON s.user_id = u.id
		WHERE p.id = ? AND p.rp_id = ? AND s.user_handle = ? AND u.role = 'admin'
		LIMIT 1`,
		rawID, rpID, userHandle,
	).Scan(&u.id, &u.name, &u.handle)
	if err != nil {
		return nil, err
	}
	if err := loadUserCredentials(u, rpID); err != nil {
		return nil, err
	}
	return u, nil
}
