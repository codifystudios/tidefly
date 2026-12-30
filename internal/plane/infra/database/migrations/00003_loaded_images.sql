-- +goose Up
CREATE TABLE loaded_images (
    worker_id    varchar(64)  NOT NULL,
    ref          text         NOT NULL,
    image_id     varchar(128) NOT NULL,
    unused_since timestamptz,
    PRIMARY KEY (worker_id, ref)
);

-- +goose Down
DROP TABLE loaded_images;
