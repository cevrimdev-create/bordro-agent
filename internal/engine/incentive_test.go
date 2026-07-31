package engine

import (
	"context"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
)

func TestEmployerTwoPointIncentiveForOtherSector(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-01", "2026-01-31", 30, "50000.00", domain.PriorState{Year: 2026})
	input.Company.Sector = "other"
	input.Incentives = []domain.IncentiveClaim{{
		Code:                 "sgk_employer_2_points",
		EligibilityConfirmed: true,
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertBenchmarkFields(t, result, map[string]string{
		"employer_costs.employer_long_term":         "5000.00",
		"employer_costs.employer_health":            "3750.00",
		"employer_costs.employer_short_term":        "1125.00",
		"employer_costs.employer_unemployment":      "1000.00",
		"employer_costs.total_employer_cost":        "60875.00",
		"employer_incentives.sgk_employer_2_points": "1000.00",
		"net_pay": "40207.53",
	}, 0, "two point employer incentive")
	if hasWarning(result, "employer_incentives_not_applied") {
		t.Fatal("did not expect employer_incentives_not_applied warning")
	}
	if len(result.EmployerIncentives) != 1 {
		t.Fatalf("employer incentives: got %d, want 1", len(result.EmployerIncentives))
	}
	if !hasRuleTrace(result, "tr-2026.incentive.sgk.employer.long_term.2_points") {
		t.Fatal("expected two point incentive rule trace")
	}
}

func TestEmployerFivePointIncentiveForManufacturing(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Company.Manufacturing = true
	input.Company.Sector = "manufacturing"
	input.Incentives = []domain.IncentiveClaim{{
		Code:                 "sgk_employer_5_points_manufacturing",
		EligibilityConfirmed: true,
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertBenchmarkFields(t, result, map[string]string{
		"employer_costs.employer_long_term":                       "2312.10",
		"employer_costs.employer_health":                          "2477.25",
		"employer_costs.employer_short_term":                      "743.18",
		"employer_costs.employer_unemployment":                    "660.60",
		"employer_costs.total_employer_cost":                      "39223.13",
		"employer_incentives.sgk_employer_5_points_manufacturing": "1651.50",
		"net_pay": "28075.50",
	}, 0, "five point manufacturing incentive")
}

func TestIncentiveClaimMustBeConfirmedAndApplicable(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-01", "2026-01-31", 30, "50000.00", domain.PriorState{Year: 2026})
	input.Incentives = []domain.IncentiveClaim{{
		Code: "sgk_employer_2_points",
	}}
	_, err := calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "incentive_not_confirmed", "incentives[0].eligibility_confirmed")

	input.Incentives = []domain.IncentiveClaim{{
		Code:                 "sgk_employer_5_points_manufacturing",
		EligibilityConfirmed: true,
	}}
	_, err = calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "incentive_not_applicable", "incentives[0].code")
}

func TestConflictingEmployerIncentivesAreRejected(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-01", "2026-01-31", 30, "50000.00", domain.PriorState{Year: 2026})
	input.Company.Manufacturing = true
	input.Incentives = []domain.IncentiveClaim{
		{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
		{Code: "sgk_employer_5_points_manufacturing", EligibilityConfirmed: true},
	}
	_, err := calculator.Calculate(context.Background(), input)
	validation, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("unexpected error type: %T", err)
	}
	for _, issue := range validation.Issues {
		if issue.Code == "conflicting_incentives" {
			return
		}
	}
	t.Fatalf("expected conflicting incentive issue, got %#v", validation.Issues)
}

func assertValidationIssue(t *testing.T, err error, code, field string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected validation error")
	}
	validation, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("unexpected error type: %T", err)
	}
	for _, issue := range validation.Issues {
		if issue.Code == code && issue.Field == field {
			return
		}
	}
	t.Fatalf("expected issue %s/%s, got %#v", code, field, validation.Issues)
}

func hasRuleTrace(result domain.CalculationResult, ruleID string) bool {
	for _, trace := range result.RuleTrace {
		if trace.RuleID == ruleID {
			return true
		}
	}
	return false
}
