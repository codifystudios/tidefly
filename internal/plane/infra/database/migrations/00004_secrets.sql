-- +goose Up
CREATE TABLE project_secrets (
    id         uuid         NOT NULL,
    project_id varchar(36)  NOT NULL,
    name       varchar(128) NOT NULL,
    version    bigint       NOT NULL,
    created_at timestamptz,
    updated_at timestamptz,
    PRIMARY KEY (id)
);
CREATE UNIQUE INDEX idx_project_secret ON project_secrets (project_id, name);

CREATE TABLE project_secret_versions (
    secret_id       uuid   NOT NULL,
    version         bigint NOT NULL,
    value_encrypted text   NOT NULL,
    created_at      timestamptz,
    PRIMARY KEY (secret_id, version)
);

ALTER TABLE services ADD COLUMN secret_versions text;

-- +goose Down
ALTER TABLE services DROP COLUMN secret_versions;
DROP TABLE project_secret_versions;
DROP TABLE project_secrets;
