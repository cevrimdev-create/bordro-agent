#!/usr/bin/env bash
set -euo pipefail

base_url="${BORDRO_BASE_URL:-http://127.0.0.1:8080}"
api_key="${BORDRO_API_KEY:-}"
config_path="${1:-config/tr-2026.12.json}"
calculation_path="${2:-demo/request-standard.json}"
request_file="$(mktemp)"

cleanup() {
  rm -f "$request_file"
}
trap cleanup EXIT INT TERM

if [[ ! -f "$config_path" ]]; then
  echo "Config bulunamadı: $config_path" >&2
  exit 1
fi
if [[ ${#api_key} -lt 32 ]]; then
  echo "BORDRO_API_KEY en az 32 karakterlik bir API anahtarı olmalıdır." >&2
  exit 1
fi
if [[ ! -f "$calculation_path" ]]; then
  echo "Hesap girdisi bulunamadı: $calculation_path" >&2
  exit 1
fi
if ! command -v jq >/dev/null 2>&1; then
  echo "Bu demo jq gerektirir." >&2
  exit 1
fi

echo "Config doğrulanıyor: $config_path"
curl -fsS "$base_url/v1/configs/validate" \
  -H "Authorization: Bearer $api_key" \
  -H 'Content-Type: application/json' \
  --data-binary "@$config_path" \
  | jq '{valid, config}'

printf '{"config":' > "$request_file"
command cat "$config_path" >> "$request_file"
printf ',"calculation":' >> "$request_file"
command cat "$calculation_path" >> "$request_file"
printf '}' >> "$request_file"

echo "Bordro caller-supplied config ile hesaplanıyor"
curl -fsS "$base_url/v1/calculate-with-config" \
  -H "Authorization: Bearer $api_key" \
  -H 'Content-Type: application/json' \
  --data-binary "@$request_file" \
  | jq '{config, result: {profile_id: .result.profile_id, rule_set_version: .result.rule_set_version, rule_set_sha256: .result.rule_set_sha256, period: .result.period, employee_id: .result.employee_id, gross_total: .result.gross_total, net_pay: .result.net_pay}}'
