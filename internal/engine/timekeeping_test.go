package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestTimekeepingDerivesPartialSalaryAndPremiumHours(t *testing.T) {
	calculator := timekeepingCalculator(t)
	input := calculationInput("2026-07", "2026-07-31", 25, "1.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = "tr-2026.11"
	input.Earnings = nil
	prior := 1200
	input.Timekeeping = &domain.TimekeepingInput{
		MonthlyGrossSalary:              mustMoney(t, "60000.00"),
		WorkedDays:                      20,
		PaidDays:                        25,
		UnpaidDays:                      5,
		OvertimeMinutes:                 600,
		ExtraHoursMinutes:               120,
		PriorAnnualOvertimeMinutes:      &prior,
		AttendanceConfirmed:             true,
		OvertimeClassificationConfirmed: true,
	}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	if result.Timekeeping == nil {
		t.Fatal("expected timekeeping derivation")
	}
	if result.Timekeeping.PaidNonWorkDays != 5 {
		t.Fatalf("paid non-work days: got %d, want 5", result.Timekeeping.PaidNonWorkDays)
	}
	assertMoney(t, "daily wage", result.Timekeeping.DailyWage, "2000.00")
	assertMoney(t, "normal hourly wage", result.Timekeeping.NormalHourlyWage, "266.67")
	assertMoney(t, "partial base salary", result.Timekeeping.BaseSalaryAmount, "50000.00")
	assertMoney(t, "overtime pay", result.Timekeeping.OvertimePayAmount, "4000.10")
	assertMoney(t, "extra-hours pay", result.Timekeeping.ExtraHoursPayAmount, "666.68")
	assertMoney(t, "gross total", result.GrossTotal, "54666.78")
	if result.Timekeeping.NextAnnualOvertimeMinutes != 1800 {
		t.Fatalf("next annual overtime: got %d, want 1800", result.Timekeeping.NextAnnualOvertimeMinutes)
	}
	if len(result.Timekeeping.GeneratedEarningCodes) != 3 || len(result.Earnings) != 3 {
		t.Fatalf("unexpected generated earnings: derivation=%#v earnings=%#v", result.Timekeeping.GeneratedEarningCodes, result.Earnings)
	}
	if !hasRuleTrace(result, "tr-2026.4857.41.timekeeping_derivation") {
		t.Fatal("expected timekeeping rule trace")
	}
}

func TestTimekeepingValidatesEvidenceDaysAndAnnualLimit(t *testing.T) {
	calculator := timekeepingCalculator(t)
	base := calculationInput("2026-07", "2026-07-31", 25, "1.00", domain.PriorState{Year: 2026})
	base.RuleSetVersion = "tr-2026.11"
	base.Earnings = nil
	prior := 16000
	base.Timekeeping = &domain.TimekeepingInput{
		MonthlyGrossSalary:         mustMoney(t, "60000.00"),
		WorkedDays:                 20,
		PaidDays:                   24,
		UnpaidDays:                 5,
		OvertimeMinutes:            300,
		PriorAnnualOvertimeMinutes: &prior,
	}

	_, err := calculator.Calculate(context.Background(), base)
	for _, expected := range []struct{ code, field string }{
		{"timekeeping_day_mismatch", "timekeeping"},
		{"timekeeping_day_mismatch", "employee.days"},
		{"annual_overtime_limit_exceeded", "timekeeping.overtime_minutes"},
		{"timekeeping_not_confirmed", "timekeeping.attendance_confirmed"},
		{"overtime_classification_not_confirmed", "timekeeping.overtime_classification_confirmed"},
	} {
		assertValidationIssue(t, err, expected.code, expected.field)
	}
}

func TestTimekeepingRejectsCallerSuppliedGeneratedEarning(t *testing.T) {
	calculator := timekeepingCalculator(t)
	input := calculationInput("2026-07", "2026-07-31", 30, "60000.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = "tr-2026.11"
	prior := 0
	input.Timekeeping = &domain.TimekeepingInput{
		MonthlyGrossSalary:         mustMoney(t, "60000.00"),
		WorkedDays:                 22,
		PaidDays:                   30,
		UnpaidDays:                 0,
		PriorAnnualOvertimeMinutes: &prior,
		AttendanceConfirmed:        true,
	}

	_, err := calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "conflicting_earning", "earnings[0].code")
}

func TestTimekeepingGeneratedCodesAreReserved(t *testing.T) {
	calculator := timekeepingCalculator(t)
	input := calculationInput("2026-07", "2026-07-31", 30, "100.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = "tr-2026.11"
	input.Earnings[0].Code = "derived_overtime_pay"

	_, err := calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "reserved_earning_code", "earnings[0].code")
}

func timekeepingCalculator(t *testing.T) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.11.json"))
	if err != nil {
		t.Fatalf("load timekeeping config: %v", err)
	}
	return New(config)
}
