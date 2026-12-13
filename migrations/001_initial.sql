CREATE TABLE IF NOT EXISTS status_data (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    status TEXT NOT NULL DEFAULT 'undefined',
    timestamp INTEGER NOT NULL DEFAULT 0
);

INSERT OR IGNORE INTO status_data (id, status, timestamp)
VALUES (1, 'undefined', 0);