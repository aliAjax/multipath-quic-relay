#!/bin/sh
set -eu
base=${BASE_URL:-http://127.0.0.1:8080}
curl -fsS "$base/healthz" >/dev/null
curl -fsS -X POST "$base/api/v1/quotas" -H 'content-type: application/json' -d '{"tenant_id":"demo","bytes_per_second":1048576,"concurrent":4,"priority":1}' >/dev/null
curl -fsS -X POST "$base/api/v1/connections" -H 'content-type: application/json' -d '{"tenant_id":"demo"}' >/dev/null
curl -fsS "$base/api/v1/connections" >/dev/null
echo smoke-ok
