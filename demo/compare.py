#!/usr/bin/env python3
import json
import sys
from decimal import Decimal


def load(path):
    with open(path, encoding="utf-8") as handle:
        return json.load(handle)


def tr_money(value):
    amount = Decimal(value)
    rendered = f"{amount:,.2f}"
    return rendered.replace(",", "_").replace(".", ",").replace("_", ".") + " TL"


def row(label, standard, private_health):
    delta = Decimal(private_health) - Decimal(standard)
    sign = "+" if delta > 0 else ""
    delta_text = tr_money(str(delta))
    if sign:
        delta_text = "+" + delta_text
    print(f"{label:<29} {tr_money(standard):>15} {tr_money(private_health):>15} {delta_text:>16}")


standard = load(sys.argv[1])
private_health = load(sys.argv[2])
capabilities = load(sys.argv[3])
timekeeping_result = load(sys.argv[4])
retroactive_result = load(sys.argv[5])

print("\nBORDRO AGENT — FAZ 3 CANLI DEMO")
print("=" * 79)
print(f"Kural paketi: {capabilities['rule_set_version']}")
print(f"Desteklenen çalışan sigorta indirimi: {len(capabilities['income_tax_deductions'])} kod")
print(f"Ortak aylık limit: brüt ücretin %{Decimal(capabilities['income_tax_deduction_limits']['monthly_gross_wage_rate']) * 100:g}")
print("\n100.000 TL brüt ücret karşılaştırması")
print(f"{'Kalem':<29} {'Standart':>15} {'Özel sağlık':>15} {'Fark':>16}")
print("-" * 79)
row("Gelir vergisi matrahı", standard["bases"]["income_tax_base"], private_health["bases"]["income_tax_base"])
row("Gelir vergisi", standard["bases"]["income_tax"], private_health["bases"]["income_tax"])
row("Damga vergisi", standard["bases"]["stamp_tax"], private_health["bases"]["stamp_tax"])
row("Net ücret", standard["net_pay"], private_health["net_pay"])
row(
    "Yıllık ortak limit durumu",
    standard["next_state"]["cumulative_insurance_pension_deduction_before_period"],
    private_health["next_state"]["cumulative_insurance_pension_deduction_before_period"],
)

deduction = private_health["income_tax_deductions"][0]
print("\nMotorun açıkladığı indirim kırılımı")
print(f"  Prim: {tr_money(deduction['premium_amount'])}")
print(f"  Uygun oran: %{Decimal(deduction['eligible_rate']) * 100:g}")
print(f"  Uygulanan tutar: {tr_money(deduction['applied_amount'])}")
print(f"  Aylık sınır: {tr_money(deduction['monthly_gross_wage_limit'])}")
print("\nSonuç: SGK ve damga vergisi değişmeden gelir vergisi 1.500 TL azalıyor;")
print("        çalışanın net ücreti 1.500 TL artıyor.")

timekeeping = timekeeping_result["timekeeping"]
print("\nPuantajdan üretilen kazançlar")
print(f"  Çalışılan / ücretli çalışılmayan / ücretsiz gün: {timekeeping['worked_days']} / {timekeeping['paid_non_work_days']} / {timekeeping['unpaid_days']}")
print(f"  Kıst aylık ücret: {tr_money(timekeeping['base_salary_amount'])}")
print(f"  600 dakika fazla çalışma: {tr_money(timekeeping['overtime_pay_amount'])}")
print(f"  120 dakika fazla sürelerle çalışma: {tr_money(timekeeping['extra_hours_pay_amount'])}")
print(f"  Bordro brütü: {tr_money(timekeeping_result['gross_total'])}")
print(f"  Yıllık fazla çalışma durumu: {timekeeping['prior_annual_overtime_minutes']} → {timekeeping['next_annual_overtime_minutes']} dakika")

print("\nGeriye dönük ücret dışı SGK tahsisi")
for allocation in retroactive_result["allocations"]:
    print(
        f"  {allocation['period']}: kapasite {tr_money(allocation['available_capacity'])}, "
        f"tahsis {tr_money(allocation['allocated_amount'])}"
    )
print(f"  Toplam tahsis: {tr_money(retroactive_result['allocated_amount'])}")
print(f"  Tahsis edilemeyen: {tr_money(retroactive_result['unallocated_amount'])}")
print(f"  Durum: {retroactive_result['allocation_status']}\n")
