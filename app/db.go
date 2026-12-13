package bot

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"
)

func OpenDB(dbName string) (*sql.DB, error) {
	if dbName == "" {
		return nil, fmt.Errorf("database name is empty")
	}

	db, err := sql.Open("sqlite", dbName)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping sqlite: %w", err)
	}
	return db, nil
}
