#!/usr/bin/env bash
# Saves the reviews and the practice of the chess app as CSV files.
. "$(dirname "$0")/lib.sh"
umask 077
mkdir "$dir" # must not exist yet
for t in $tables; do
  sql -c "copy (select * from chess.$t) to stdout (format csv)" > "$dir/$t.csv"
done
sql -At -c "select 'moves saved: ' || count(*) from chess.moves" -c "select 'lists with a repeat: ' || count(*) from chess.moves where $repeats"
ls -l "$dir"
