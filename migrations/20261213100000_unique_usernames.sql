-- +goose Up

CREATE UNIQUE INDEX users_username_unique ON users (username);
ALTER TABLE bid_history ALTER COLUMN winner TYPE INTEGER USING winner::integer;

-- +goose Down

DROP INDEX users_username_unique;
ALTER TABLE bid_history ALTER COLUMN winner TYPE VARCHAR(50) USING winner::text;
