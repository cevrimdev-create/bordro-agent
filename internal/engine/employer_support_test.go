package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestMinimumWageSupport2026UsesAllocatedEligibleDays(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load 2026.03 config: %v", err)
	}
	calculator := New(config)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = config.RuleSetVersion
	input.EmployerSupports = []domain.EmployerSupportClaim{{
		Code:                         "minimum_wage_support_2026",
		EligibilityConfirmed:         true,
		AllocatedEligiblePremiumDays: 30,
		Facts:                        validMinimumWageSupportFacts(),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate minimum wage support: %v", err)
	}
	assertBenchmarkFields(t, result, map[string]string{
		"employer_supports.minimum_wage_support_2026": "1269.90",
		"employer_costs.total_employer_cost":          "39604.73",
	}, 0, "2026 minimum wage support")
	if hasWarning(result, "minimum_wage_support_not_applied") {
		t.Fatal("did not expect minimum wage support warning")
	}
	if len(result.EmployerSupports) != 1 || result.EmployerSupports[0].AllocatedEligiblePremiumDays != 30 || result.EmployerSupports[0].UnitAmount.String() != "42.33" {
		t.Fatalf("unexpected employer support breakdown: %#v", result.EmployerSupports)
	}
	if !hasRuleTraceSource(result, "tr-2026.support.minimum_wage.5510.temporary_112", "sgk-incentives-2026") {
		t.Fatal("expected SGK support source in rule trace")
	}
	if !hasRuleTraceSource(result, "tr-2026.support.minimum_wage.5510.temporary_112", "tbmm-law-7573") {
		t.Fatal("expected 7573 law source in rule trace")
	}
}

func TestMinimumWageSupportAppliesAfterEmployerIncentives(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load 2026.03 config: %v", err)
	}
	calculator := New(config)
	input := calculationInput("2026-07", "2026-07-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = config.RuleSetVersion
	input.Company.Sector = "other"
	input.Incentives = []domain.IncentiveClaim{{Code: "sgk_employer_2_points", EligibilityConfirmed: true}}
	input.EmployerSupports = []domain.EmployerSupportClaim{{
		Code:                         "minimum_wage_support_2026",
		EligibilityConfirmed:         true,
		AllocatedEligiblePremiumDays: 30,
		Facts:                        validMinimumWageSupportFacts(),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate coordinated support: %v", err)
	}
	assertBenchmarkFields(t, result, map[string]string{
		"employer_incentives.sgk_employer_2_points":   "660.60",
		"employer_supports.minimum_wage_support_2026": "1269.90",
		"employer_costs.total_employer_cost":          "38944.13",
	}, 0, "minimum wage support after employer incentive")
}

func TestMinimumWageSupportClaimValidation(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load 2026.03 config: %v", err)
	}
	calculator := New(config)
	baseInput := func() domain.CalculationInput {
		input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
		input.RuleSetVersion = config.RuleSetVersion
		return input
	}

	input := baseInput()
	input.EmployerSupports = []domain.EmployerSupportClaim{{Code: "minimum_wage_support_2026", EligibilityConfirmed: true, AllocatedEligiblePremiumDays: 30}}
	_, err = calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "missing_employer_support_fact", "employer_supports[0].facts.eligibility_basis")

	input = baseInput()
	input.EmployerSupports = []domain.EmployerSupportClaim{{Code: "minimum_wage_support_2026", EligibilityConfirmed: true, AllocatedEligiblePremiumDays: 31, Facts: validMinimumWageSupportFacts()}}
	_, err = calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "invalid_range", "employer_supports[0].allocated_eligible_premium_days")

	input = baseInput()
	input.EmployerSupports = []domain.EmployerSupportClaim{{Code: "minimum_wage_support_2026", AllocatedEligiblePremiumDays: 30, Facts: validMinimumWageSupportFacts()}}
	_, err = calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "employer_support_not_confirmed", "employer_supports[0].eligibility_confirmed")
}

func validMinimumWageSupportFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"eligibility_basis": domain.EnumClaimFact("existing_standard_1300"),
		"allocated_days_reconciled_with_workplace_total": domain.BooleanClaimFact(true),
		"not_5335_public_entity":                         domain.BooleanClaimFact(true),
		"declaration_submitted_on_time":                  domain.BooleanClaimFact(true),
		"premiums_paid_on_time":                          domain.BooleanClaimFact(true),
		"sgk_debt_status":                                domain.EnumClaimFact("clear"),
		"minimum_employee_count_condition_satisfied":     domain.BooleanClaimFact(true),
		"no_unregistered_employment_finding":             domain.BooleanClaimFact(true),
		"no_fake_insured_finding":                        domain.BooleanClaimFact(true),
		"earnings_understatement_status":                 domain.EnumClaimFact("none"),
	}
}
