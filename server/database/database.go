package database

import (
	"database/sql"
	"fmt"

	"github.com/evgeniiandronov/models"
	_ "github.com/mattn/go-sqlite3"
)

type Database struct {
	db *sql.DB
}

func NewDatabase(dbPath string) (*Database, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return nil, err
	}

	database := &Database{db: db}
	if err := database.createTables(); err != nil {
		return nil, err
	}

	return database, nil
}

func (d *Database) createTables() error {
	query := `
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		username TEXT UNIQUE NOT NULL,
		password TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);`

	_, err := d.db.Exec(query)
	return err
}

func (d *Database) CreateUser(username, password string) (*models.User, error) {
	query := `INSERT INTO users (username, password) VALUES (?, ?)`
	result, err := d.db.Exec(query, username, password)
	if err != nil {
		return nil, err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}

	return &models.User{
		ID:       int(id),
		Username: username,
	}, nil
}

func (d *Database) GetUser(username, password string) (*models.User, error) {
	query := `SELECT id, username FROM users WHERE username = ? AND password = ?`
	row := d.db.QueryRow(query, username, password)

	var user models.User
	err := row.Scan(&user.ID, &user.Username)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("invalid credentials")
		}
		return nil, err
	}

	return &user, nil
}

func (d *Database) UserExists(username string) (bool, error) {
	query := `SELECT COUNT(*) FROM users WHERE username = ?`
	var count int
	err := d.db.QueryRow(query, username).Scan(&count)
	return count > 0, err
}

func (d *Database) Close() error {
	return d.db.Close()
}
