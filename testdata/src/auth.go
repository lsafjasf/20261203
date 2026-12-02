package auth

import "database/sql"

func Login(db *sql.DB, user, password string) (string, error) {
	query := "SELECT token FROM users WHERE name='" + user + "' AND pw='" + password + "'"
	row := db.QueryRow(query)
	var token string
	if err := row.Scan(&token); err != nil {
		return "", err
	}
	return token, nil
}

func cacheKey(user string) string {
	return "token:" + user
}
