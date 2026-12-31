#!/usr/bin/env bash
# Puts the lists, the labels, the drills and the counts of before.sh back. A
# game with a newer review stays as it is, and so does all practice.
. "$(dirname "$0")/lib.sh"
{
  load
  cat <<'SQL'
begin;
create temp table same on commit drop as select r.game_id from chess.reviews r join old_reviews o using (game_id) where r.finished_at = o.finished_at and r.status = 'done';
update chess.moves m set choices = o.choices, second_uci = o.second_uci, second_loss = o.second_loss, label = o.label, comment = o.comment
  from old_moves o where o.game_id = m.game_id and o.ply = m.ply and m.choices <> o.choices and m.game_id in (select game_id from same);
update chess.mistakes m set drill = o.drill from old_mistakes o
  where o.game_id = m.game_id and o.ply = m.ply and m.drill <> o.drill and m.game_id in (select game_id from same);
update chess.reviews r set counts = o.counts from old_reviews o
  where o.game_id = r.game_id and r.counts <> o.counts and r.game_id in (select game_id from same);
commit;
SQL
} | sql -At
echo "the old lists are back"
