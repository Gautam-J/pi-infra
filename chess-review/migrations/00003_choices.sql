-- +goose Up
-- The engine's best moves before each move, best first: [{san, uci, cp | mate}],
-- from White's side. Empty for reviews made before this column.
alter table chess.moves add column choices jsonb not null default '[]';

-- +goose Down
alter table chess.moves drop column choices;
