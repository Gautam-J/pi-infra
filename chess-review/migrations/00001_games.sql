-- +goose Up
comment on schema chess is 'chess-review: games, reviews, mistakes and puzzles';

create table chess.games (
    id bigint generated always as identity primary key,
    source text not null check (source in ('lichess', 'chesscom', 'pgn')),
    source_id text not null,
    url text,
    pgn text not null,
    -- The hash of the start position, the moves and the players: a pasted
    -- game that is here already is found by it.
    moves_hash text not null,
    variant text not null default 'standard',
    speed text,
    rated boolean,
    time_control text,
    played_at timestamptz not null,
    white text not null,
    black text not null,
    white_rating int,
    black_rating int,
    result text not null check (result in ('1-0', '0-1', '1/2-1/2', '*')),
    -- How it ended: mate, resign, time, abandoned, stalemate, draw, other.
    ended_by text not null default 'other',
    -- The side that Gautam played, null when neither name is his.
    my_color text check (my_color in ('white', 'black')),
    eco text,
    opening text,
    ply_count int not null,
    -- The accuracy that the site itself gave, by its own method.
    site_white_accuracy numeric(5, 2),
    site_black_accuracy numeric(5, 2),
    created_at timestamptz not null default now(),
    unique (source, source_id)
);
create index games_played_at on chess.games (played_at desc, id desc);
create index games_moves_hash on chess.games (moves_hash);

create table chess.reviews (
    game_id bigint primary key references chess.games on delete cascade,
    status text not null default 'queued' check (status in ('queued', 'running', 'done', 'failed')),
    -- 10: asked for in the app, 5: a new game, 0: the backlog.
    priority int not null default 0,
    progress int not null default 0,
    error text,
    attempts int not null default 0,
    engine text,
    nodes int,
    deep_nodes int,
    white_accuracy numeric(4, 1),
    black_accuracy numeric(4, 1),
    phases jsonb not null default '[]',
    counts jsonb not null default '{}',
    -- The ply that decided the game.
    turning_ply int,
    requested_at timestamptz not null default now(),
    started_at timestamptz,
    finished_at timestamptz
);
create index reviews_queue on chess.reviews (priority desc, game_id) where status = 'queued';

create table chess.moves (
    game_id bigint not null references chess.games on delete cascade,
    ply int not null, -- from 1
    color text not null check (color in ('white', 'black')),
    san text not null,
    uci text not null,
    fen_before text not null,
    clock_ms bigint,
    spent_ms bigint,
    -- The evaluation after the move, from White's side.
    eval_cp int,
    eval_mate int,
    white_win numeric(5, 2) not null,
    label text not null,
    accuracy numeric(5, 2) not null,
    loss numeric(5, 2) not null,
    best_uci text,
    best_san text,
    second_uci text,
    second_loss numeric(5, 2),
    line text[] not null default '{}',
    reply text[] not null default '{}',
    comment text not null default '',
    primary key (game_id, ply)
);

create table chess.sync_state (
    source text primary key check (source in ('lichess', 'chesscom')),
    cursor text not null default '',
    last_run_at timestamptz,
    last_ok_at timestamptz,
    last_error text,
    imported int not null default 0
);

revoke all on all tables in schema chess from public;
grant usage on schema chess to chess_review;
grant select, insert, update, delete on chess.games, chess.reviews, chess.moves, chess.sync_state to chess_review;

-- Claude's SQL connector (postgres) and Grafana read the tables, where these
-- roles exist.
-- +goose StatementBegin
do $$
declare r text;
begin
    foreach r in array array['postgres', 'grafana_reader'] loop
        if exists (select 1 from pg_roles where rolname = r) then
            execute format('grant usage on schema chess to %I', r);
            execute format('grant select on all tables in schema chess to %I', r);
        end if;
    end loop;
end $$;
-- +goose StatementEnd

-- +goose Down
drop table chess.sync_state;
drop table chess.moves;
drop table chess.reviews;
drop table chess.games;
revoke usage on schema chess from chess_review;
