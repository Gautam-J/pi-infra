# Restore: Supabase Auth on a fresh Pi image

Not yet tested end to end: on Dec 2 `auth.users` had 0 rows, so the restore test could not show real Auth rows coming back.

## Why a plain dump load fails

A fresh `supabase/postgres` container creates an older `auth` schema (7 rows in `auth.schema_migrations`; live has 84). GoTrue (`supabase-auth`) brings it up to date when it starts. If the dump is loaded before that, `CREATE TABLE auth.*` fails with "already exists" and `COPY auth.users ...` fails on missing columns (`is_sso_user`, `email_confirmed_at` and others), so Auth rows are dropped. This is what the Dec 2 test hit.

Fix: let GoTrue migrate the empty schema first, then load the data.

## Steps

Run after `restic restore` has put the files back at their own paths (`~/supabase` with its `.env`, the `supabase_db-config` volume with `pgsodium_root.key`, and `/var/backups/pi/dump/`). `volumes/db/data` is not in the backup, so the database starts empty.

1. Start the database only, and wait until it is healthy.
   ```bash
   cd ~/supabase && docker compose up -d db
   until docker exec supabase-db pg_isready -U supabase_admin -h localhost; do sleep 3; done
   ```
2. Start Auth once so it runs its migrations, then stop it. Use the same GoTrue image tag as before (v2.198.0 on Dec 2), so the schema matches the dump.
   ```bash
   docker compose up -d auth
   until [ "$(docker inspect -f '{{.State.Health.Status}}' supabase-auth)" = healthy ]; do sleep 3; done
   docker exec supabase-db psql -U supabase_admin -d postgres -Atc "select count(*) from auth.schema_migrations"   # expect the live count (84 on Dec 2)
   docker compose stop auth
   ```
3. Load the full dump. "already exists" errors and a duplicate key on `auth.schema_migrations` are expected; errors about missing `auth` columns are not.
   ```bash
   sudo gzip -dc /var/backups/pi/dump/supabase.sql.gz \
     | docker exec -i supabase-db psql -U supabase_admin -d postgres -q 2> ~/restore-load.log
   grep ERROR ~/restore-load.log | grep -v 'already exists' | grep -v schema_migrations_pkey | grep -v 'multiple primary keys'
   ```
4. Check Auth rows against the dump.
   ```bash
   docker exec supabase-db psql -U supabase_admin -d postgres -Atc \
     "select 'users', count(*) from auth.users union all select 'identities', count(*) from auth.identities"
   # rows of auth.users in the backup
   sudo gzip -dc /var/backups/pi/dump/auth-data.sql.gz \
     | awk '/^COPY auth.users /{f=1;next} f&&/^\\\.$/{exit} f{n++} END{print n+0}'
   ```
   If the counts match, skip to step 6.
5. Only if Auth rows are missing or short: reload `auth` from the separate data-only dump (made by `backup.sh`). This clears the `auth` tables and loads them again with triggers and foreign-key checks off for this session only.
   ```bash
   docker exec -i supabase-db psql -U supabase_admin -d postgres -v ON_ERROR_STOP=1 <<'SQL'
   SET session_replication_role = replica;
   DO $$ DECLARE t text; BEGIN
     FOR t IN SELECT format('%I.%I', schemaname, tablename) FROM pg_tables
              WHERE schemaname = 'auth' AND tablename <> 'schema_migrations' LOOP
       EXECUTE 'DELETE FROM ' || t;
     END LOOP; END $$;
   SQL
   { echo "SET session_replication_role = replica;"; sudo gzip -dc /var/backups/pi/dump/auth-data.sql.gz; } \
     | docker exec -i supabase-db psql -U supabase_admin -d postgres -v ON_ERROR_STOP=1 -q
   ```
   `DELETE` is used, not `TRUNCATE ... CASCADE`, because CASCADE would also empty any `public` table with a foreign key to `auth.users`.
6. Start the rest of the stack: `docker compose up -d`, then sign in once with a real Auth user.

## Testing it before you need it

Add one throwaway Auth user, wait for a nightly run, then do steps 1 to 4 in a throwaway container on an `--internal` Docker network, the same way as the Dec 2 test, and delete the user afterwards.
