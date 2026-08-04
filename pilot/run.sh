#!/usr/bin/env bash
set -euo pipefail

pilot_dir="$(cd "$(dirname "$0")" && pwd)"
project_dir="$(cd "$pilot_dir/.." && pwd)"
pilot_port="${BORDRO_PILOT_PORT:-18090}"
pilot_api_key="${BORDRO_PILOT_API_KEY:-bordro-pilot-local-only-api-key-2026}"
pilot_tmp="$(mktemp -d)"
server_pid=""

cleanup() {
  if [[ -n "$server_pid" ]]; then
    kill "$server_pid" 2>/dev/null || true
    wait "$server_pid" 2>/dev/null || true
  fi
  rm -r "$pilot_tmp"
}
trap cleanup EXIT INT TERM

if [[ "$#" -eq 0 ]]; then
  set -- "$pilot_dir"/cases.local/*.json
  if [[ ! -e "$1" ]]; then
    echo "Pilot vakası bulunamadı. pilot/example-case.json dosyasını pilot/cases.local/ altına kopyalayıp anonim gerçek değerlerle güncelleyin." >&2
    exit 1
  fi
fi

cd "$project_dir"
BORDRO_API_KEY="$pilot_api_key" go run ./cmd/bordro-api -config config/tr-2026.12.json -addr ":$pilot_port" >"$pilot_tmp/server.log" 2>&1 &
server_pid="$!"

for _ in {1..50}; do
  if curl -fsS "http://127.0.0.1:$pilot_port/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.1
done

if ! curl -fsS "http://127.0.0.1:$pilot_port/healthz" >/dev/null; then
  echo "Pilot servisi başlatılamadı:" >&2
  sed -n '1,120p' "$pilot_tmp/server.log" >&2
  exit 1
fi

python3 "$pilot_dir/compare.py" \
  --base-url "http://127.0.0.1:$pilot_port" \
  --api-key "$pilot_api_key" \
  "$@"
