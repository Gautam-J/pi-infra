-- +goose Up
-- His Lichess studies, as the API gives them. The app reads the lines from
-- the PGN; the studies themselves are written on Lichess only.
create table chess.studies (
    id text primary key,
    name text not null,
    created_at timestamptz not null,
    updated_at timestamptz not null,
    pgn text not null,
    -- What he set in the app; null lets the app go by the names.
    choice text check (choice in ('white', 'black', 'off')),
    fetched_at timestamptz not null default now(),
    -- Set when the study is not public any more. It comes back with its choice.
    gone_at timestamptz
);

create table chess.study_sync (
    only_row boolean primary key default true check (only_row),
    last_run_at timestamptz,
    last_ok_at timestamptz,
    last_error text
);

-- One row for each position of his lines that he was asked for. The position
-- is the start of a FEN: pieces, side to move, castling, en passant.
create table chess.line_cards (
    side text not null check (side in ('white', 'black')),
    position text not null,
    -- The move that he learned here. A different one in the study starts again.
    move text not null,
    stage int not null default 0,
    due_on date not null,
    primary key (side, position)
);

create table chess.line_attempts (
    id bigint generated always as identity primary key,
    side text not null check (side in ('white', 'black')),
    position text not null,
    move text not null,
    solved boolean not null,
    at timestamptz not null default now()
);
create index line_attempts_at on chess.line_attempts (at desc);

-- What the cloud evaluation of Lichess says about a gap: [{san, uci, cp | mate, line}].
create table chess.position_ideas (
    position text primary key,
    ideas jsonb not null default '[]',
    depth int,
    fetched_at timestamptz not null default now()
);

revoke all on chess.studies, chess.study_sync, chess.line_cards, chess.line_attempts, chess.position_ideas from public;
grant select, insert, update, delete on chess.studies, chess.study_sync, chess.line_cards, chess.line_attempts, chess.position_ideas to chess_review;

-- +goose StatementBegin
do $$
declare r text;
begin
    foreach r in array array['postgres', 'grafana_reader'] loop
        if exists (select 1 from pg_roles where rolname = r) then
            execute format('grant select on chess.studies, chess.study_sync, chess.line_cards, chess.line_attempts, chess.position_ideas to %I', r);
        end if;
    end loop;
end $$;
-- +goose StatementEnd

-- +goose Down
drop table chess.position_ideas;
drop table chess.line_attempts;
drop table chess.line_cards;
drop table chess.study_sync;
drop table chess.studies;
