package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestRetroactiveWageUsesOnlyEarningPeriodCapacity(t *testing.T) {
	calculator := retroactiveCalculator(t)
	result, err := calculator.AllocateRetroactiveSGK(context.Background(), domain.RetroactiveSGKAllocationInput{
		ProfileID:            "tr-private-4a",
		RuleSetVersion:       "tr-2026.12",
		PaymentKind:          rules.RetroactivePaymentKindWage,
		Amount:               mustMoney(t, "100000.00"),
		EarningPeriod:        "2026-06",
		PaymentPeriod:        "2026-08",
		EligibilityConfirmed: true,
		Periods: []domain.RetroactiveSGKPeriodInput{{
			Period: "2026-06", PremiumDays: 30, ExistingSGKBase: mustMoney(t, "250000.00"),
		}},
	})
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	if len(result.Allocations) != 1 || result.Allocations[0].Period != "2026-06" {
		t.Fatalf("unexpected wage allocations: %#v", result.Allocations)
	}
	assertMoney(t, "wage period capacity", result.Allocations[0].AvailableCapacity, "47270.00")
	assertMoney(t, "allocated wage", result.AllocatedAmount, "47270.00")
	assertMoney(t, "unallocated wage", result.UnallocatedAmount, "52730.00")
	if result.AllocationStatus != retroactiveAllocationPeriodCapExhausted || len(result.Warnings) != 1 || result.Warnings[0].Code != "retroactive_wage_period_cap_exhausted" {
		t.Fatalf("unexpected wage allocation status: %#v", result)
	}
}

func TestRetroactiveNonWageCarriesAcrossPaymentAndTwoFollowingMonths(t *testing.T) {
	calculator := retroactiveCalculator(t)
	result, err := calculator.AllocateRetroactiveSGK(context.Background(), domain.RetroactiveSGKAllocationInput{
		ProfileID:            "tr-private-4a",
		RuleSetVersion:       "tr-2026.12",
		PaymentKind:          rules.RetroactivePaymentKindNonWage,
		Amount:               mustMoney(t, "50000.00"),
		PaymentPeriod:        "2026-09",
		EligibilityConfirmed: true,
		Periods: []domain.RetroactiveSGKPeriodInput{
			{Period: "2026-09", PremiumDays: 30, ExistingSGKBase: mustMoney(t, "290000.00")},
			{Period: "2026-10", PremiumDays: 0, ExistingSGKBase: mustMoney(t, "0.00")},
			{Period: "2026-11", PremiumDays: 30, ExistingSGKBase: mustMoney(t, "274540.00")},
		},
	})
	if err != nil {
		t.Fatalf("allocate: %v", err)
	}
	if len(result.Allocations) != 3 {
		t.Fatalf("unexpected allocation count: %#v", result.Allocations)
	}
	assertMoney(t, "payment month allocation", result.Allocations[0].AllocatedAmount, "7270.00")
	assertMoney(t, "zero-day month allocation", result.Allocations[1].AllocatedAmount, "0.00")
	assertMoney(t, "second following month allocation", result.Allocations[2].AllocatedAmount, "22730.00")
	assertMoney(t, "allocated non-wage", result.AllocatedAmount, "30000.00")
	assertMoney(t, "unallocated non-wage", result.UnallocatedAmount, "20000.00")
	if result.Warnings[0].Code != "retroactive_non_wage_carry_limit_exhausted" {
		t.Fatalf("unexpected non-wage warning: %#v", result.Warnings)
	}
}

func TestRetroactiveSGKValidatesPeriodSequenceAndExistingBase(t *testing.T) {
	calculator := retroactiveCalculator(t)
	_, err := calculator.AllocateRetroactiveSGK(context.Background(), domain.RetroactiveSGKAllocationInput{
		ProfileID:            "tr-private-4a",
		RuleSetVersion:       "tr-2026.12",
		PaymentKind:          rules.RetroactivePaymentKindNonWage,
		Amount:               mustMoney(t, "50000.00"),
		PaymentPeriod:        "2026-09",
		EligibilityConfirmed: true,
		Periods: []domain.RetroactiveSGKPeriodInput{
			{Period: "2026-10", PremiumDays: 30, ExistingSGKBase: mustMoney(t, "0.00")},
			{Period: "2026-09", PremiumDays: 30, ExistingSGKBase: mustMoney(t, "400000.00")},
		},
	})
	assertValidationIssue(t, err, "retroactive_period_count_mismatch", "periods")
	assertValidationIssue(t, err, "retroactive_period_sequence_mismatch", "periods[0].period")
	assertValidationIssue(t, err, "sgk_base_exceeds_period_maximum", "periods[1].existing_sgk_base")
}

func retroactiveCalculator(t *testing.T) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load retroactive config: %v", err)
	}
	return New(config)
}
