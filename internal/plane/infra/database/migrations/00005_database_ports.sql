-- +goose Up
-- The public port of a database. The row stays when the database is closed, so
-- that opening it again keeps the address its clients know.
CREATE TABLE database_ports (
    service_id uuid PRIMARY KEY,
    port integer NOT NULL,
    token_hash text NOT NULL DEFAULT '',
    cert text NOT NULL DEFAULT ''
);
CREATE UNIQUE INDEX idx_database_ports_port ON database_ports (port);

-- +goose Down
DROP TABLE database_ports;
