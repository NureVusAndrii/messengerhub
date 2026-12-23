CREATE TABLE messages (
                          id INTEGER PRIMARY KEY AUTOINCREMENT,
                          content TEXT NOT NULL,
                          created_at TEXT NOT NULL
);

CREATE TABLE deliveries (
                            id INTEGER PRIMARY KEY AUTOINCREMENT,
                            message_id INTEGER NOT NULL,
                            destination TEXT NOT NULL,
                            platform TEXT NOT NULL,
                            status TEXT NOT NULL CHECK (status IN ('success', 'failed')),
                            error_kind TEXT NOT NULL DEFAULT '',
                            error_message TEXT NOT NULL DEFAULT '',
                            status_code INTEGER NOT NULL DEFAULT 0,
                            duration_ms INTEGER NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
                            created_at TEXT NOT NULL,

                            FOREIGN KEY (message_id)
                                REFERENCES messages(id)
                                ON DELETE CASCADE
);

CREATE INDEX idx_messages_created_at
    ON messages(created_at);

CREATE INDEX idx_deliveries_message_id
    ON deliveries(message_id);

CREATE INDEX idx_deliveries_destination
    ON deliveries(destination);

CREATE INDEX idx_deliveries_status
    ON deliveries(status);
