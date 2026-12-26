#Requires -Version 7.2
[CmdletBinding()]
param(
    [switch]$ResetPassword
)

$ErrorActionPreference = 'Stop'

$docker = Get-Command docker -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $docker) {
    throw 'Docker is not installed or is not on PATH. See docs/manual/docker-postgresql.md.'
}

# Use the local Unix socket inside the existing PostgreSQL container.
$psqlArgs = @('-X', '-w', '-U', 'postgres', '-d', 'kesha_ai', '-v', 'ON_ERROR_STOP=1')

Write-Host 'Target: kesha-postgres / kesha_ai / app role kesha_app'

# Grant only the privileges needed by the initial application.
# Do not silently change the attributes of an existing role or revoke extra grants.
$setupSql = @'
BEGIN;

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'kesha_app') THEN
        CREATE ROLE kesha_app LOGIN;
    END IF;

    IF EXISTS (
        SELECT 1 FROM pg_roles
        WHERE rolname = 'kesha_app'
          AND (NOT rolcanlogin OR rolsuper OR rolcreatedb OR rolcreaterole
               OR rolreplication OR rolbypassrls)
    ) OR EXISTS (
        SELECT 1 FROM pg_auth_members m
        JOIN pg_roles r ON r.oid = m.member
        WHERE r.rolname = 'kesha_app'
    ) THEN
        RAISE EXCEPTION 'kesha_app has unexpected role attributes or memberships; review manually';
    END IF;
END;
$$;

GRANT CONNECT ON DATABASE kesha_ai TO kesha_app;
GRANT USAGE ON SCHEMA public TO kesha_app;
GRANT SELECT, INSERT ON TABLE
    public.users, public.conversations, public.messages TO kesha_app;

DO $$
DECLARE
    app_table text;
BEGIN
    IF NOT has_database_privilege('kesha_app', 'kesha_ai', 'CONNECT')
       OR NOT has_schema_privilege('kesha_app', 'public', 'USAGE')
       OR has_database_privilege('kesha_app', 'kesha_ai', 'CREATE')
       OR has_schema_privilege('kesha_app', 'public', 'CREATE') THEN
        RAISE EXCEPTION 'Unexpected database or schema privileges; review manually';
    END IF;

    FOREACH app_table IN ARRAY ARRAY['public.users', 'public.conversations', 'public.messages']
    LOOP
        IF NOT has_table_privilege('kesha_app', app_table, 'SELECT')
           OR NOT has_table_privilege('kesha_app', app_table, 'INSERT')
           OR has_table_privilege('kesha_app', app_table,
                                  'UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER, MAINTAIN')
           OR has_table_privilege('kesha_app', app_table,
                                  'SELECT WITH GRANT OPTION, INSERT WITH GRANT OPTION') THEN
            RAISE EXCEPTION 'Unexpected privileges for %; review manually', app_table;
        END IF;
    END LOOP;

    IF has_table_privilege('kesha_app', 'public.goose_db_version',
                           'SELECT, INSERT, UPDATE, DELETE, TRUNCATE, REFERENCES, TRIGGER, MAINTAIN') THEN
        RAISE EXCEPTION 'kesha_app must not have access to goose_db_version';
    END IF;
END;
$$;

COMMIT;

SELECT app_table,
       has_table_privilege('kesha_app', app_table, 'SELECT') AS can_read,
       has_table_privilege('kesha_app', app_table, 'INSERT') AS can_insert,
       has_table_privilege('kesha_app', app_table, 'UPDATE') AS can_update,
       has_table_privilege('kesha_app', app_table, 'DELETE') AS can_delete
FROM (VALUES ('public.users'), ('public.conversations'), ('public.messages')) AS t(app_table);
'@

$setupSql | & $docker.Source exec -i kesha-postgres psql @psqlArgs -f -
if ($LASTEXITCODE -ne 0) {
    throw "Role setup failed (exit code $LASTEXITCODE). Check Docker and applied migrations."
}

# Query only whether a password exists; never return or display its verifier.
$needsPassword = & $docker.Source exec kesha-postgres psql @psqlArgs -At -c "SELECT rolpassword IS NULL FROM pg_authid WHERE rolname = 'kesha_app';"
if ($LASTEXITCODE -ne 0 -or $needsPassword -notin @('t', 'f')) {
    throw 'Could not determine whether kesha_app has a password.'
}

if ($needsPassword -eq 't' -or $ResetPassword) {
    Write-Host 'Set a non-empty password for kesha_app (input is hidden).'
    & $docker.Source exec -it kesha-postgres psql @psqlArgs -c '\password kesha_app'
    if ($LASTEXITCODE -ne 0) {
        throw "Password setup failed (exit code $LASTEXITCODE). Run the script again to retry."
    }
} else {
    Write-Host 'Existing kesha_app password preserved.'
}

$hasPassword = & $docker.Source exec kesha-postgres psql @psqlArgs -At -c "SELECT rolpassword IS NOT NULL FROM pg_authid WHERE rolname = 'kesha_app';"
if ($LASTEXITCODE -ne 0 -or $hasPassword -ne 't') {
    throw 'kesha_app does not have a confirmed non-empty password. Run the script again.'
}

Write-Host 'Role and table privileges verified. See docs/manual/database-access.md to test TCP login.'
