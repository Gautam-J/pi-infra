#!/bin/bash
# Makes the Postgres role chess_review in the Postgres container of Supabase
# (supabase-db), or sets its password again, and lets it connect to the
# database postgres. Run it one time before the first migration. It can run
# again at any time. Needs CHESS_DB_PASSWORD in deploy/.env.
#
# The role gets no other right here: the migrations grant the table rights.
set -euo pipefail

cd "$(dirname "$0")"
set -a; . ./.env; set +a
: "${CHESS_DB_PASSWORD:?set CHESS_DB_PASSWORD in deploy/.env}"

# The password reaches psql as the variable pw (\getenv is the same as
# psql -v pw=...), and the SQL uses :'pw'. The value is in no SQL text
# (Postgres logs a failed statement) and in no command line (ps shows it).
docker exec -i -e CHESS_DB_PASSWORD supabase-db \
    psql -U supabase_admin -d postgres -v ON_ERROR_STOP=1 -q <<'SQL'
\getenv pw CHESS_DB_PASSWORD
SELECT 'CREATE ROLE chess_review LOGIN'
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'chess_review') \gexec
ALTER ROLE chess_review PASSWORD :'pw';
GRANT CONNECT ON DATABASE postgres TO chess_review;
SQL
echo "the role chess_review is ready"
