-- +goose Up
CREATE UNIQUE INDEX players_token_hash ON players (token_hash);

-- +goose Down
DROP INDEX players_token_hash;
