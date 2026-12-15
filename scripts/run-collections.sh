#!/usr/bin/env bash
# Runs the Postman (newman) and Bruno collections end to end against the real binary (port 8091, *_test DB, Redis DB 15).
# Needs Node.js; both CLIs are fetched by npx on first use. Exits non-zero if any request check fails.
source "$(dirname "$0")/lib.sh"
trap 'stop_server; rm -rf "$WORK"' EXIT
setup
"$BIN" seed >/dev/null
password=$(sed -n 's/^const DevPassword = "\(.*\)"$/\1/p' seeders/seeders.go)

echo "== Postman (newman)"
npx --yes newman@6 run api/postman/collection.json -e api/postman/e2e.environment.json \
	--env-var "adminPassword=$password" --bail --reporters cli --reporter-cli-no-banner --reporter-cli-no-console
redis_test --scan --pattern 'auth:*' | while read -r k; do redis_test DEL "$k" >/dev/null; done

echo "== Bruno"
# the Bruno CLI can exit 0 when a test script throws, so the JSON report is checked instead (its output echoes request bodies)
(cd api/bruno && npx --yes @usebruno/cli@2 run --env e2e --env-var "adminPassword=$password" --reporter-json "$WORK/bruno.json" >"$WORK/bruno.log" 2>&1) || true
jq 'if type == "array" then .[0] else . end' "$WORK/bruno.json" >"$WORK/report.json" && mv "$WORK/report.json" "$WORK/bruno.json"
jq -e '[.results[] | (.testResults // [])[]] as $t | ($t | length) > 0 and ($t | all(.status == "pass")) and (.summary.totalRequests == .summary.passedRequests)' "$WORK/bruno.json" >/dev/null \
	|| { echo "bruno failed"; jq -c '.summary' "$WORK/bruno.json"; jq -r '.results[] | select(any((.testResults // [])[]; .status != "pass") or (.error != null)) | .test.filename + " " + ((.error // "") | tostring)' "$WORK/bruno.json" | head; exit 1; }
jq -r '.summary | "bruno: \(.totalRequests) requests, \(.passedRequests) passed; \(.totalTests) tests, \(.passedTests) passed"' "$WORK/bruno.json"
echo "both collections passed"
