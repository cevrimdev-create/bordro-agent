#!/usr/bin/env python3
import argparse
import json
import sys
import urllib.error
import urllib.request
from decimal import Decimal, InvalidOperation
from pathlib import Path


def load_case(path):
    with path.open(encoding="utf-8") as handle:
        document = json.load(handle)
    required = {"case_id", "calculation", "expected"}
    missing = sorted(required - document.keys())
    if missing:
        raise ValueError(f"eksik alanlar: {', '.join(missing)}")
    if not isinstance(document["expected"], dict) or not document["expected"]:
        raise ValueError("expected boş olmayan bir nesne olmalıdır")
    return document


def calculate(base_url, api_key, calculation):
    request = urllib.request.Request(
        base_url.rstrip("/") + "/v1/calculate",
        data=json.dumps(calculation, ensure_ascii=False).encode("utf-8"),
        headers={
            "Authorization": f"Bearer {api_key}",
            "Content-Type": "application/json",
        },
        method="POST",
    )
    try:
        with urllib.request.urlopen(request, timeout=30) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        body = error.read().decode("utf-8", errors="replace")
        raise RuntimeError(f"API HTTP {error.code}: {body}") from error


def resolve_field(result, field):
    value = result
    for part in field.split("."):
        if isinstance(value, dict) and part in value:
            value = value[part]
            continue
        if isinstance(value, list):
            matches = [item for item in value if isinstance(item, dict) and item.get("code") == part]
            if len(matches) == 1:
                value = matches[0]
                continue
        raise KeyError(f"sonuç alanı bulunamadı: {field}")
    if isinstance(value, dict) and "amount" in value:
        value = value["amount"]
    return value


def money(value, field):
    try:
        amount = Decimal(str(value))
    except InvalidOperation as error:
        raise ValueError(f"{field} para değeri değil: {value!r}") from error
    if amount.as_tuple().exponent < -2:
        raise ValueError(f"{field} ikiden fazla ondalık içeriyor: {value!r}")
    return amount


def compare_case(document, result):
    tolerance_kurus = document.get("max_difference_kurus", 0)
    if not isinstance(tolerance_kurus, int) or tolerance_kurus < 0:
        raise ValueError("max_difference_kurus negatif olmayan tam sayı olmalıdır")
    tolerance = Decimal(tolerance_kurus) / Decimal(100)
    rows = []
    passed = True
    for field, expected_value in sorted(document["expected"].items()):
        actual = money(resolve_field(result, field), field)
        expected = money(expected_value, field)
        difference = actual - expected
        within_tolerance = abs(difference) <= tolerance
        passed = passed and within_tolerance
        rows.append((field, expected, actual, difference, within_tolerance))
    return passed, tolerance_kurus, rows


def print_case(case_id, tolerance_kurus, rows):
    print(f"\n{case_id} — tolerans {tolerance_kurus} kuruş")
    print(f"{'Alan':<55} {'Beklenen':>14} {'Motor':>14} {'Fark':>14}  Durum")
    print("-" * 108)
    for field, expected, actual, difference, passed in rows:
        status = "OK" if passed else "FARK"
        print(f"{field:<55} {expected:>14.2f} {actual:>14.2f} {difference:>+14.2f}  {status}")


def main():
    parser = argparse.ArgumentParser(description="Anonim gerçek bordroları Bordro Agent sonucuyla karşılaştırır.")
    parser.add_argument("--base-url", required=True)
    parser.add_argument("--api-key", required=True)
    parser.add_argument("cases", nargs="+", type=Path)
    args = parser.parse_args()

    total = 0
    failed = 0
    for path in args.cases:
        try:
            document = load_case(path)
            result = calculate(args.base_url, args.api_key, document["calculation"])
            passed, tolerance_kurus, rows = compare_case(document, result)
            print_case(document["case_id"], tolerance_kurus, rows)
            total += 1
            if not passed:
                failed += 1
        except (OSError, ValueError, KeyError, RuntimeError, json.JSONDecodeError) as error:
            print(f"\n{path}: HATA — {error}", file=sys.stderr)
            total += 1
            failed += 1

    print(f"\nPilot özeti: {total - failed}/{total} vaka geçti, {failed} vaka inceleme istiyor.")
    return 1 if failed else 0


if __name__ == "__main__":
    raise SystemExit(main())
