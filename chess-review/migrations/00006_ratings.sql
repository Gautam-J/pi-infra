-- +goose Up
-- His ratings as a site gave them last: a list of store.Rating of the Go code.
alter table chess.sync_state
    add column ratings jsonb not null default '[]',
    add column ratings_at timestamptz;

-- +goose Down
alter table chess.sync_state drop column ratings, drop column ratings_at;
