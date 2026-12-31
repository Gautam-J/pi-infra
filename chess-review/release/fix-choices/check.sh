#!/usr/bin/env bash
# Compares the database with the files of before.sh. It changes nothing.
. "$(dirname "$0")/lib.sh"
{
  load
  cat <<SQL
select 'lists with a repeat before: ' || count(*) from old_moves where $repeats;
select 'lists with a repeat now, must be 0: ' || count(*) from chess.moves where $repeats;
select 'lists changed: ' || count(*) from chess.moves m join old_moves o using (game_id, ply) where m.choices <> o.choices;
select 'lists changed that had no repeat, must be 0: ' || count(*) from chess.moves m join (select * from old_moves where not $repeats) o using (game_id, ply)
  where to_jsonb(m) <> to_jsonb(o);
select 'best moves or evaluations changed, must be 0: ' || count(*) from chess.moves m join old_moves o using (game_id, ply)
  where m.choices->0 <> o.choices->0
    or to_jsonb(m) - '{choices,second_uci,second_loss,label,comment}'::text[] <> to_jsonb(o) - '{choices,second_uci,second_loss,label,comment}'::text[];
select 'labels changed: ' || count(*) from chess.moves m join old_moves o using (game_id, ply) where m.label <> o.label;
select '  ' || o.label || ' to ' || m.label || ': ' || count(*) from chess.moves m join old_moves o using (game_id, ply) where m.label <> o.label group by o.label, m.label order by 1;
select 'positions to practise that came: ' || count(*) filter (where m.drill and not o.drill) || ', that went: ' || count(*) filter (where o.drill and not m.drill)
  from chess.mistakes m join old_mistakes o using (game_id, ply);
select 'practice progress changed, must be 0: ' || count(*) from old_mistakes o left join chess.mistakes m using (game_id, ply)
  where m.game_id is null or to_jsonb(m) - 'drill' <> to_jsonb(o) - 'drill';
select 'accuracies changed, must be 0: ' || count(*) from old_reviews o left join chess.reviews r using (game_id)
  where r.game_id is null or to_jsonb(r) - 'counts' <> to_jsonb(o) - 'counts';
select 'label counts that do not add up, must be 0: ' || count(*) from chess.reviews r where r.status = 'done' and exists (
  select 1 from chess.moves m where m.game_id = r.game_id group by m.color, m.label having count(*) <> coalesce((r.counts->m.color->>m.label)::int, 0));
select 'games, attempts or line cards changed, must be 0: ' ||
  (select count(*) from old_games o left join chess.games g using (id) where to_jsonb(g) is distinct from to_jsonb(o)) +
  (select count(*) from old_attempts o left join chess.attempts a using (id) where to_jsonb(a) is distinct from to_jsonb(o)) +
  (select count(*) from old_line_attempts o left join chess.line_attempts a using (id) where to_jsonb(a) is distinct from to_jsonb(o)) +
  (select count(*) from old_line_cards o left join chess.line_cards c using (side, position) where to_jsonb(c) is distinct from to_jsonb(o));
SQL
} | sql -At
