# Shared by before.sh, check.sh and undo.sh. PSQL can name another psql.
set -euo pipefail
PSQL=${PSQL:-docker exec -i supabase-db psql -U supabase_admin -d postgres}
dir=${1:?the folder of the backup, such as ~/backups/chess-choices}
sql() { $PSQL -X -q -v ON_ERROR_STOP=1 "$@"; }

# What the correction may change is in moves, mistakes.drill and
# reviews.counts. The rest is saved to show that it did not change.
tables="moves mistakes reviews attempts line_attempts line_cards games"

# Loads the backup into temporary tables old_moves, old_mistakes and so on.
load() {
  for t in $tables; do
    echo "create temp table old_$t (like chess.$t);"
    echo "copy old_$t from stdin (format csv);"
    cat "$dir/$t.csv"
    echo '\.'
  done
}
repeats="jsonb_array_length(choices) > (select count(distinct c->>'uci') from jsonb_array_elements(choices) c)"
