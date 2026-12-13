package bot

import (
	"database/sql"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"
)

type SQLiteStatusRepository struct {
	db *sql.DB
}

func NewSQLiteStatusRepository(db *sql.DB) *SQLiteStatusRepository {
	return &SQLiteStatusRepository{db: db}
}

func ApplyMigrations(db *sql.DB, migrations fs.FS) error {
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("enable foreign keys: %w", err)
	}

	entries, err := fs.ReadDir(migrations, ".")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	for _, name := range names {
		sqlBytes, err := fs.ReadFile(migrations, name)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", name, err)
		}
		if _, err := db.Exec(string(sqlBytes)); err != nil {
			return fmt.Errorf("apply migration %s: %w", name, err)
		}
	}
	return dropStatusCounterIfExists(db)
}

func dropStatusCounterIfExists(db *sql.DB) error {
	var n int
	err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('status_data') WHERE name = 'counter'`).Scan(&n)
	if err != nil {
		return fmt.Errorf("inspect status_data: %w", err)
	}
	if n == 0 {
		return nil
	}
	if _, err := db.Exec(`ALTER TABLE status_data DROP COLUMN counter`); err != nil {
		return fmt.Errorf("drop status_data.counter: %w", err)
	}
	return nil
}

func (r *SQLiteStatusRepository) Load() (StatusData, error) {
	var (
		status    string
		timestamp int64
	)

	err := r.db.QueryRow(`SELECT status, timestamp FROM status_data WHERE id = 1`).
		Scan(&status, &timestamp)
	if err != nil {
		return StatusData{}, fmt.Errorf("load status: %w", err)
	}

	data := StatusData{
		Status: Status(status),
	}
	if timestamp > 0 {
		data.Timestamp = time.Unix(timestamp, 0)
	}
	return data, nil
}

func (r *SQLiteStatusRepository) Save(data StatusData) error {
	var ts int64
	if !data.Timestamp.IsZero() {
		ts = data.Timestamp.Unix()
	}

	_, err := r.db.Exec(
		`UPDATE status_data SET status = ?, timestamp = ? WHERE id = 1`,
		string(data.Status), ts,
	)
	if err != nil {
		return fmt.Errorf("save status: %w", err)
	}
	return nil
}
