#!/usr/bin/env bash
# End-to-end auth check against the real binary, Postgres (*_test) and Redis DB 15.
source "$(dirname "$0")/lib.sh"
trap stop_server EXIT
setup

req GET /healthz ""; check "GET /healthz" 200 SUCCESS
req GET /readyz "";  check "GET /readyz" 200 SUCCESS

R='{"name":"E2E Viewer","email":"Viewer@E2E.test","password":"'$E2E_PASSWORD'"}'
req POST /api/auth/v1/register "" "$R"; check "register (email normalized, default role)" 201 SUCCESS
assert "registered user has only the viewer role" test "$(jq -c .data.roles <<<"$BODY_OUT")" = '["viewer"]'
assert "register response has no password field" no_password_field
req POST /api/auth/v1/register "" "$R"; check "duplicate registration" 409 EMAIL_TAKEN
req POST /api/auth/v1/register "" '{"name":"X","email":"x@e2e.test","password":"'$E2E_PASSWORD'","roles":["admin"]}'
check "register with roles field (mass assignment)" 400 VALIDATION_ERROR

req POST /api/auth/v1/login "" '{"email":"viewer@e2e.test","password":"wrong-password"}'; check "login wrong password" 401 INVALID_CREDENTIALS
req POST /api/auth/v1/login "" '{"email":"nobody@e2e.test","password":"wrong-password"}'; check "login unknown email" 401 INVALID_CREDENTIALS

login viewer@e2e.test; T1=$TOKEN; check "login" 200 SUCCESS
UID_=$(jq -r .data.user.id <<<"$BODY_OUT")
TTL=$(redis_test PTTL "auth:session:$UID_")
assert "redis session TTL is about 15m (got ${TTL}ms)" test "$TTL" -gt 890000 -a "$TTL" -le 900000

req GET /api/auth/v1/me "$T1"; check "GET /me with token" 200 SUCCESS
req GET /api/auth/v1/me "";    check "GET /me without token" 401 UNAUTHORIZED
req GET /api/master/v1/categories "$T1"; check "viewer can list categories" 200 SUCCESS
req POST /api/master/v1/categories "$T1" '{"name":"E2E"}'; check "viewer cannot create category" 403 FORBIDDEN

login viewer@e2e.test; T2=$TOKEN
req GET /api/auth/v1/me "$T1"; check "first token after second login (session replaced)" 401 SESSION_REVOKED
req GET /api/auth/v1/me "$T2"; check "second token" 200 SUCCESS

psql_test "BEGIN; INSERT INTO user_roles (user_id, role_id) SELECT $UID_, id FROM roles WHERE code='warehouse';
           UPDATE users SET security_version = security_version + 1 WHERE id = $UID_; COMMIT;" >/dev/null
req GET /api/auth/v1/me "$T2"; check "token after role change + security_version bump" 401 SESSION_REVOKED
login viewer@e2e.test; T3=$TOKEN
assert "re-login picks up the new role" has_role warehouse

req POST /api/auth/v1/logout "$T3"; check "logout" 200 SUCCESS
req GET /api/auth/v1/me "$T3"; check "token after logout" 401 SESSION_REVOKED
assert "session key deleted" test "$(redis_test EXISTS "auth:session:$UID_")" = 0

check_log_for "$E2E_PASSWORD" "wrong-password" "$T1" "$T2" "$T3" "$POSTGRES_PASSWORD" "$REDIS_PASSWORD"
finish
