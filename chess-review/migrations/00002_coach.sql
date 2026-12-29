-- +goose Up
-- One row for each move of Gautam that gave something away.
create table chess.mistakes (
    game_id bigint not null references chess.games on delete cascade,
    ply int not null,
    label text not null,
    -- The motif, in the names of Lichess puzzle themes: fork, hangingPiece.
    theme text not null,
    -- missed: he had it and did not see it. allowed: he let the opponent have it.
    side text not null check (side in ('missed', 'allowed')),
    phase text not null check (phase in ('opening', 'middlegame', 'endgame')),
    loss numeric(5, 2) not null,
    -- A position to practise: only where the engine has a clear best move.
    drill boolean not null default false,
    -- Spaced repetition: how often it was solved in a row, and when it is due.
    stage int not null default 0,
    due_on date,
    primary key (game_id, ply)
);
create index mistakes_due on chess.mistakes (due_on) where drill;

create table chess.puzzles (
    id text primary key,
    fen text not null,
    -- The move that led to the position, in UCI.
    last_uci text not null,
    -- The solution in UCI: his move, the reply, his move.
    moves text[] not null check (cardinality(moves) > 0),
    rating int not null,
    themes text[] not null,
    -- The theme and level that it was fetched for.
    theme text not null,
    level text not null,
    fetched_at timestamptz not null default now()
);
create index puzzles_theme on chess.puzzles (theme, level);

create table chess.attempts (
    id bigint generated always as identity primary key,
    puzzle_id text references chess.puzzles on delete cascade,
    game_id bigint,
    ply int,
    theme text not null,
    solved boolean not null,
    spent_ms bigint,
    at timestamptz not null default now(),
    foreign key (game_id, ply) references chess.mistakes on delete cascade,
    check ((puzzle_id is null) <> (game_id is null)),
    check ((game_id is null) = (ply is null))
);
create index attempts_at on chess.attempts (at desc);
create index attempts_puzzle on chess.attempts (puzzle_id);

revoke all on chess.mistakes, chess.puzzles, chess.attempts from public;
grant select, insert, update, delete on chess.mistakes, chess.puzzles, chess.attempts to chess_review;

-- +goose StatementBegin
do $$
declare r text;
begin
    foreach r in array array['postgres', 'grafana_reader'] loop
        if exists (select 1 from pg_roles where rolname = r) then
            execute format('grant select on chess.mistakes, chess.puzzles, chess.attempts to %I', r);
        end if;
    end loop;
end $$;
-- +goose StatementEnd

-- +goose Down
drop table chess.attempts;
drop table chess.puzzles;
drop table chess.mistakes;
