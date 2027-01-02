-- +goose Up
-- The analyses that he saves: a position with his lines, comments and marks.
-- doc is analysis.Doc of the Go code: {fen, tags, note, marks, next, flipped, at}.
create table chess.analyses (
    id bigint generated always as identity primary key,
    name text not null check (name <> ''),
    doc jsonb not null,
    -- The position where he left it, for the small board of the list.
    fen text not null,
    -- Counts the saves, so that two devices do not overwrite each other.
    version int not null default 1,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);

revoke all on chess.analyses from public;
grant select, insert, update, delete on chess.analyses to chess_review;

-- +goose StatementBegin
do $$
declare r text;
begin
    foreach r in array array['postgres', 'grafana_reader'] loop
        if exists (select 1 from pg_roles where rolname = r) then
            execute format('grant select on chess.analyses to %I', r);
        end if;
    end loop;
end $$;
-- +goose StatementEnd

-- +goose Down
drop table chess.analyses;
