-- +goose Up
-- An update of the agent of a worker, and how the last one ended.
ALTER TABLE worker_nodes
    ADD COLUMN update_target varchar(32),
    ADD COLUMN update_started_at timestamptz,
    ADD COLUMN update_error text;

-- +goose Down
ALTER TABLE worker_nodes
    DROP COLUMN update_target,
    DROP COLUMN update_started_at,
    DROP COLUMN update_error;
