#!/usr/bin/env bash
# Stops the PROJECT Redis and Postgres containers (fp-inventory-*) one at a time and checks that the
# API fails closed (503) and recovers. The trap restarts both containers even if a check fails.
source "$(dirname "$0")/lib.sh"
restore() {
	docker start fp-inventory-redis fp-inventory-postgres >/dev/null 2>&1 || true
	stop_server
}
trap restore EXIT
setup

req POST /api/auth/v1/register "" '{"name":"E2E","email":"outage@e2e.test","password":"'$E2E_PASSWORD'"}'
login outage@e2e.test; T=$TOKEN; check "login before outage" 200 SUCCESS

wait_healthy() { for _ in $(seq 1 60); do [ "$(docker inspect -f '{{.State.Health.Status}}' "$1")" = healthy ] && return 0; sleep 1; done; return 1; }

echo "== redis down"
docker stop fp-inventory-redis >/dev/null
req GET /readyz "";                         check "readyz while redis is down" 503 SERVICE_UNAVAILABLE
req GET /api/auth/v1/me "$T";               check "protected route while redis is down" 503 SERVICE_UNAVAILABLE
req GET /api/master/v1/categories "$T";     check "category route while redis is down" 503 SERVICE_UNAVAILABLE
req POST /api/auth/v1/login "" '{"email":"outage@e2e.test","password":"'$E2E_PASSWORD'"}'
check "login while redis is down" 503 SERVICE_UNAVAILABLE
docker start fp-inventory-redis >/dev/null; assert "redis container healthy again" wait_healthy fp-inventory-redis
req GET /readyz "";           check "readyz after redis recovery" 200 SUCCESS
req GET /api/auth/v1/me "$T"; check "same token after redis recovery (AOF keeps session)" 200 SUCCESS

echo "== postgres down"
docker stop fp-inventory-postgres >/dev/null
req GET /readyz "";           check "readyz while postgres is down" 503 SERVICE_UNAVAILABLE
req GET /api/auth/v1/me "$T"; check "protected route while postgres is down" 503 SERVICE_UNAVAILABLE
req POST /api/auth/v1/login "" '{"email":"outage@e2e.test","password":"'$E2E_PASSWORD'"}'
check "login while postgres is down" 503 SERVICE_UNAVAILABLE
docker start fp-inventory-postgres >/dev/null; assert "postgres container healthy again" wait_healthy fp-inventory-postgres
sleep 1
req GET /readyz "";           check "readyz after postgres recovery" 200 SUCCESS
req GET /api/auth/v1/me "$T"; check "same token after postgres recovery" 200 SUCCESS

check_log_for "$E2E_PASSWORD" "$T" "$POSTGRES_PASSWORD" "$REDIS_PASSWORD"
finish
