#!/usr/bin/env bash
set -euo pipefail

demo_dir="$(cd "$(dirname "$0")" && pwd)"
project_dir="$(cd "$demo_dir/.." && pwd)"
demo_port="${BORDRO_DEMO_PORT:-18080}"
demo_api_key="${BORDRO_DEMO_API_KEY:-bordro-demo-local-only-api-key-2026}"
demo_tmp="$(mktemp -d)"
server_pid=""

cleanup() {
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  rm -r "$demo_tmp"
}
trap cleanup EXIT INT TERM

cd "$project_dir"
BORDRO_API_KEY="$demo_api_key" go run ./cmd/bordro-api -config config/tr-2026.12.json -addr ":$demo_port" >"$demo_tmp/server.log" 2>&1 &
server_pid="$!"

for _ in {1..50}; do
  if curl -fs "http://127.0.0.1:$demo_port/healthz" >"$demo_tmp/health.json" 2>/dev/null; then
    break
  fi
  sleep 0.1
done

if ! curl -fsS "http://127.0.0.1:$demo_port/healthz" >/dev/null; then
  echo "Demo servisi başlatılamadı:" >&2
  sed -n '1,120p' "$demo_tmp/server.log" >&2
  exit 1
fi

anonymous_status="$(curl -sS -o "$demo_tmp/anonymous.json" -w '%{http_code}' "http://127.0.0.1:$demo_port/v1/capabilities")"
if [[ "$anonymous_status" != "401" ]]; then
  echo "Anonim API çağrısı beklenen 401 yerine $anonymous_status döndürdü." >&2
  exit 1
fi

curl -fsS -H "Authorization: Bearer $demo_api_key" "http://127.0.0.1:$demo_port/v1/capabilities" >"$demo_tmp/capabilities.json"
curl -fsS -X POST -H "Content-Type: application/json" \
  -H "Authorization: Bearer $demo_api_key" \
  --data-binary "@$demo_dir/request-standard.json" \
  "http://127.0.0.1:$demo_port/v1/calculate" >"$demo_tmp/standard.json"
curl -fsS -X POST -H "Content-Type: application/json" \
  -H "Authorization: Bearer $demo_api_key" \
  --data-binary "@$demo_dir/request-private-health.json" \
  "http://127.0.0.1:$demo_port/v1/calculate" >"$demo_tmp/private-health.json"
curl -fsS -X POST -H "Content-Type: application/json" \
  -H "Authorization: Bearer $demo_api_key" \
  --data-binary "@$demo_dir/request-timekeeping.json" \
  "http://127.0.0.1:$demo_port/v1/calculate" >"$demo_tmp/timekeeping.json"
curl -fsS -X POST -H "Content-Type: application/json" \
  -H "Authorization: Bearer $demo_api_key" \
  --data-binary "@$demo_dir/request-retroactive-sgk.json" \
  "http://127.0.0.1:$demo_port/v1/allocate-retroactive-sgk" >"$demo_tmp/retroactive-sgk.json"

python3 "$demo_dir/compare.py" \
  "$demo_tmp/standard.json" \
  "$demo_tmp/private-health.json" \
  "$demo_tmp/capabilities.json" \
  "$demo_tmp/timekeeping.json" \
  "$demo_tmp/retroactive-sgk.json"
