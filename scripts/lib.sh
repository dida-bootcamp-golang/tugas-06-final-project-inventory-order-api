# Shared helpers for the e2e scripts. Runs the real binary against the *_test database and Redis DB 15,
# on port 8091, so development data (inventory_order, Redis DB 0) is never touched.
set -euo pipefail
cd "$(dirname "$0")/.."
set -a; source .env; set +a

PORT=8091
BASE="http://127.0.0.1:$PORT"
WORK=$(mktemp -d)
BIN="$WORK/api"
LOG="$WORK/server.log"
PASS=0
FAIL=0
SERVER_PID=""

export APP_POSTGRES_DSN="postgres://$POSTGRES_USER:$POSTGRES_PASSWORD@127.0.0.1:$POSTGRES_PORT/${POSTGRES_DB}_test?sslmode=disable"
export APP_REDIS_ADDR="127.0.0.1:$REDIS_PORT" APP_REDIS_PASSWORD="$REDIS_PASSWORD" APP_REDIS_DB=15
export APP_APP_PORT=$PORT APP_APP_ENV=development APP_LOG_LEVEL=info

psql_test() { docker exec -i fp-inventory-postgres psql -q -t -A -U "$POSTGRES_USER" -d "${POSTGRES_DB}_test" -c "$1"; }
redis_test() { docker exec -e REDISCLI_AUTH="$REDIS_PASSWORD" fp-inventory-redis redis-cli --no-auth-warning -n 15 "$@"; }

stop_server() { [ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null && wait "$SERVER_PID" 2>/dev/null; SERVER_PID=""; return 0; }

start_server() {
	"$BIN" serve >>"$LOG" 2>&1 &
	SERVER_PID=$!
	for _ in $(seq 1 50); do curl -fs "$BASE/healthz" >/dev/null 2>&1 && return 0; sleep 0.2; done
	echo "server did not start; last log lines:"; tail -5 "$LOG"; exit 1
}

setup() {
	go build -o "$BIN" .
	"$BIN" migrate up >/dev/null
	psql_test "DELETE FROM users WHERE email LIKE '%@e2e.test';" >/dev/null
	redis_test --scan --pattern 'auth:*' | while read -r k; do redis_test DEL "$k" >/dev/null; done
	start_server
}

# req METHOD PATH TOKEN BODY -> sets STATUS, CODE, BODY_OUT
req() {
	local args=(-s -o "$WORK/body" -w '%{http_code}' -X "$1" "$BASE$2" -H 'Content-Type: application/json')
	[ -n "$3" ] && args+=(-H "Authorization: Bearer $3")
	[ -n "${4:-}" ] && args+=(--data "$4")
	STATUS=$(curl "${args[@]}")
	BODY_OUT=$(cat "$WORK/body")
	CODE=$(jq -r '.meta.code // empty' <<<"$BODY_OUT" 2>/dev/null || true)
}

# check "description" EXPECTED_STATUS EXPECTED_CODE  (after req)
check() {
	if [ "$STATUS" = "$2" ] && [ "$CODE" = "$3" ]; then
		PASS=$((PASS + 1)); printf 'PASS  %-58s %s %s\n' "$1" "$STATUS" "$CODE"
	else
		FAIL=$((FAIL + 1)); printf 'FAIL  %-58s got %s %s, want %s %s\n' "$1" "$STATUS" "$CODE" "$2" "$3"
	fi
}

assert() { # assert "description" <command...>
	local d=$1; shift
	if "$@"; then PASS=$((PASS + 1)); printf 'PASS  %s\n' "$d"; else FAIL=$((FAIL + 1)); printf 'FAIL  %s\n' "$d"; fi
}

login() { # login EMAIL -> sets TOKEN (and STATUS/CODE/BODY_OUT); not in a subshell, so check still works
	req POST /api/auth/v1/login "" "{\"email\":\"$1\",\"password\":\"$E2E_PASSWORD\"}"
	TOKEN=$(jq -r '.data.access_token // empty' <<<"$BODY_OUT")
}
no_password_field() { ! grep -qi password <<<"$BODY_OUT"; }
has_role() { jq -e --arg r "$1" '.data.user.roles | index($r)' <<<"$BODY_OUT" >/dev/null; }

# Values that must never show up in the server log.
check_log_for() {
	local leaked=0 v
	for v in "$@"; do [ -n "$v" ] && grep -qF -- "$v" "$LOG" && leaked=1; done
	assert "server log contains no password, token or DB/Redis secret" test "$leaked" = 0
}

finish() {
	echo "--- $PASS passed, $FAIL failed (server log: $LOG)"
	[ "$FAIL" = 0 ]
}

E2E_PASSWORD="e2e-only-Pass#1" # test-only value, not a real credential
