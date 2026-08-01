package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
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

func TestComponentTargetedEmployerIncentive(t *testing.T) {
	incentive := testComponentIncentive(t, "health_and_short_term", "health_and_short_term", []string{
		rules.EmployerComponentHealth,
		rules.EmployerComponentShortTerm,
	}, "0.01")
	calculator := testCalculatorWithIncentives(t, incentive)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Incentives = []domain.IncentiveClaim{{Code: incentive.Code, EligibilityConfirmed: true}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	assertBenchmarkFields(t, result, map[string]string{
		"employer_costs.employer_long_term":         "3963.60",
		"employer_costs.employer_health":            "2146.95",
		"employer_costs.employer_short_term":        "412.88",
		"employer_costs.employer_unemployment":      "660.60",
		"employer_costs.total_employer_cost":        "40214.03",
		"employer_incentives.health_and_short_term": "660.60",
	}, 0, "component targeted employer incentive")
}

func TestDisjointEmployerIncentivesCanBeCombined(t *testing.T) {
	healthIncentive := testComponentIncentive(t, "health_one_point", "health_one_point", []string{
		rules.EmployerComponentHealth,
	}, "0.01")
	calculator := testCalculatorWithIncentives(t, healthIncentive)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Incentives = []domain.IncentiveClaim{
		{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
		{Code: healthIncentive.Code, EligibilityConfirmed: true},
	}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	assertBenchmarkFields(t, result, map[string]string{
		"employer_costs.employer_long_term":         "3303.00",
		"employer_costs.employer_health":            "2146.95",
		"employer_costs.employer_short_term":        "743.18",
		"employer_costs.employer_unemployment":      "660.60",
		"employer_costs.total_employer_cost":        "39883.73",
		"employer_incentives.sgk_employer_2_points": "660.60",
		"employer_incentives.health_one_point":      "330.30",
	}, 0, "disjoint employer incentives")
}

func TestOverlappingEmployerIncentiveComponentsAreRejected(t *testing.T) {
	first := testComponentIncentive(t, "health_first", "health_first", []string{rules.EmployerComponentHealth}, "0.01")
	second := testComponentIncentive(t, "health_second", "health_second", []string{rules.EmployerComponentHealth}, "0.01")
	calculator := testCalculatorWithIncentives(t, first, second)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Incentives = []domain.IncentiveClaim{
		{Code: first.Code, EligibilityConfirmed: true},
		{Code: second.Code, EligibilityConfirmed: true},
	}
	_, err := calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "conflicting_incentives", "incentives[1].code")
}

func TestRemainingBalanceCoverageAppliesAfterFixedRateReduction(t *testing.T) {
	coverage := testRemainingBalanceCoverage("remaining_social_share", []string{
		rules.EmployerComponentLongTerm,
		rules.EmployerComponentHealth,
		rules.EmployerComponentShortTerm,
	})
	calculator := testCalculatorWithIncentives(t, coverage)

	for _, claims := range [][]domain.IncentiveClaim{
		{
			{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
			{Code: coverage.Code, EligibilityConfirmed: true},
		},
		{
			{Code: coverage.Code, EligibilityConfirmed: true},
			{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
		},
	} {
		input := calculationInput("2026-01", "2026-01-31", 30, "50000.00", domain.PriorState{Year: 2026})
		input.Company.Sector = "other"
		input.Incentives = claims
		result, err := calculator.Calculate(context.Background(), input)
		if err != nil {
			t.Fatalf("calculate coordinated incentives: %v", err)
		}
		assertBenchmarkFields(t, result, map[string]string{
			"employer_costs.employer_long_term":          "0.00",
			"employer_costs.employer_health":             "0.00",
			"employer_costs.employer_short_term":         "0.00",
			"employer_costs.employer_unemployment":       "1000.00",
			"employer_costs.total_employer_cost":         "51000.00",
			"employer_incentives.sgk_employer_2_points":  "1000.00",
			"employer_incentives.remaining_social_share": "9875.00",
		}, 0, "remaining balance coverage after fixed reduction")
	}
}

func TestSGK06111From202602RuleSet(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.02.json"))
	if err != nil {
		t.Fatalf("load 2026.02 config: %v", err)
	}
	calculator := New(config)
	input := calculationInput("2026-07", "2026-07-31", 30, "50000.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = config.RuleSetVersion
	input.Company.Sector = "other"
	input.Incentives = []domain.IncentiveClaim{
		{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
		{Code: "sgk_06111", EligibilityConfirmed: true, Facts: validSGK06111Facts()},
	}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate 06111: %v", err)
	}
	assertBenchmarkFields(t, result, map[string]string{
		"employer_costs.employer_long_term":         "0.00",
		"employer_costs.employer_health":            "0.00",
		"employer_costs.employer_short_term":        "0.00",
		"employer_costs.employer_unemployment":      "1000.00",
		"employer_costs.total_employer_cost":        "51000.00",
		"employer_incentives.sgk_employer_2_points": "1000.00",
		"employer_incentives.sgk_06111":             "9875.00",
	}, 0, "SGK 06111 coordinated benchmark")
	if !hasRuleTraceSource(result, "tr-2026.incentive.4447.temporary_10.06111", "sgk-incentives-2026") {
		t.Fatal("expected current SGK incentive page in 06111 rule trace")
	}
	if !hasRuleTraceSource(result, "tr-2026.incentive.4447.temporary_10.06111", "sgk-circular-2011-45") {
		t.Fatal("expected SGK 2011/45 circular in 06111 rule trace")
	}
}

func TestOverlappingRemainingBalanceCoveragesAreRejected(t *testing.T) {
	first := testRemainingBalanceCoverage("remaining_health_first", []string{rules.EmployerComponentHealth})
	second := testRemainingBalanceCoverage("remaining_health_second", []string{rules.EmployerComponentHealth})
	calculator := testCalculatorWithIncentives(t, first, second)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Incentives = []domain.IncentiveClaim{
		{Code: first.Code, EligibilityConfirmed: true},
		{Code: second.Code, EligibilityConfirmed: true},
	}
	_, err := calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "conflicting_incentives", "incentives[1].code")
}

func TestDuplicateIncentiveClaimIsRejected(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Incentives = []domain.IncentiveClaim{
		{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
		{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
	}
	_, err := calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "duplicate_incentive", "incentives[1].code")
}

func TestIncentiveClaimFactsAreValidatedAgainstConfig(t *testing.T) {
	expectedTrue := true
	incentive := testComponentIncentive(t, "verified_health_incentive", "verified_health_incentive", []string{
		rules.EmployerComponentHealth,
	}, "0.01")
	incentive.RequiredClaimFacts = []rules.ClaimFactRequirement{
		{Code: "timely_declaration", Type: rules.ClaimFactTypeBoolean, ExpectedBoolean: &expectedTrue},
		{Code: "debt_status", Type: rules.ClaimFactTypeEnum, AllowedValues: []string{"clear", "restructured"}},
	}
	calculator := testCalculatorWithIncentives(t, incentive)

	validFacts := func() map[string]domain.ClaimFactValue {
		return map[string]domain.ClaimFactValue{
			"timely_declaration": domain.BooleanClaimFact(true),
			"debt_status":        domain.EnumClaimFact("clear"),
		}
	}
	calculate := func(facts map[string]domain.ClaimFactValue) (domain.CalculationResult, error) {
		input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
		input.Incentives = []domain.IncentiveClaim{{
			Code:                 incentive.Code,
			EligibilityConfirmed: true,
			Facts:                facts,
		}}
		return calculator.Calculate(context.Background(), input)
	}

	_, err := calculate(nil)
	assertValidationIssue(t, err, "missing_incentive_fact", "incentives[0].facts.timely_declaration")

	wrongType := validFacts()
	wrongType["timely_declaration"] = domain.EnumClaimFact("true")
	_, err = calculate(wrongType)
	assertValidationIssue(t, err, "invalid_incentive_fact_type", "incentives[0].facts.timely_declaration")

	unsatisfiedBoolean := validFacts()
	unsatisfiedBoolean["timely_declaration"] = domain.BooleanClaimFact(false)
	_, err = calculate(unsatisfiedBoolean)
	assertValidationIssue(t, err, "incentive_fact_not_satisfied", "incentives[0].facts.timely_declaration")

	unsatisfiedEnum := validFacts()
	unsatisfiedEnum["debt_status"] = domain.EnumClaimFact("blocked")
	_, err = calculate(unsatisfiedEnum)
	assertValidationIssue(t, err, "incentive_fact_not_satisfied", "incentives[0].facts.debt_status")

	unknownFact := validFacts()
	unknownFact["employee_name"] = domain.EnumClaimFact("must-not-be-sent")
	_, err = calculate(unknownFact)
	assertValidationIssue(t, err, "unknown_incentive_fact", "incentives[0].facts.employee_name")

	result, err := calculate(validFacts())
	if err != nil {
		t.Fatalf("calculate valid facts: %v", err)
	}
	assertBenchmarkFields(t, result, map[string]string{
		"employer_costs.employer_health":                "2146.95",
		"employer_incentives.verified_health_incentive": "330.30",
	}, 0, "verified incentive facts")
}

func testCalculatorWithIncentives(t *testing.T, incentives ...rules.IncentiveRule) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	config.Incentives = append(config.Incentives, incentives...)
	if err := config.Validate(); err != nil {
		t.Fatalf("validate config: %v", err)
	}
	return New(config)
}

func testComponentIncentive(t *testing.T, code, group string, components []string, rate string) rules.IncentiveRule {
	t.Helper()
	parsedRate, err := money.ParseRate(rate)
	if err != nil {
		t.Fatalf("parse rate: %v", err)
	}
	return rules.IncentiveRule{
		Code:                   code,
		Description:            "Test amaçlı işveren prim bileşeni indirimi",
		Kind:                   rules.IncentiveKindEmployerComponentRateReduction,
		AppliesTo:              components,
		Rate:                   &parsedRate,
		ValidFrom:              "2026-01-01",
		ValidTo:                "2026-12-31",
		MutuallyExclusiveGroup: group,
		RuleID:                 "test.incentive." + code,
		SourceID:               "sgk-incentives-2026",
	}
}

func testRemainingBalanceCoverage(code string, components []string) rules.IncentiveRule {
	return rules.IncentiveRule{
		Code:                   code,
		Description:            "Test amaçlı kalan işveren prim bakiyesi desteği",
		Kind:                   rules.IncentiveKindEmployerRemainingBalanceCoverage,
		AppliesTo:              components,
		ValidFrom:              "2026-01-01",
		ValidTo:                "2026-12-31",
		MutuallyExclusiveGroup: code,
		RuleID:                 "test.incentive." + code,
		SourceID:               "sgk-incentives-2026",
	}
}

func validSGK06111Facts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"hire_date_in_legal_window":          domain.BooleanClaimFact(true),
		"age_over_18_at_hire":                domain.BooleanClaimFact(true),
		"unemployed_previous_six_months":     domain.BooleanClaimFact(true),
		"additional_to_average_headcount":    domain.BooleanClaimFact(true),
		"actually_worked":                    domain.BooleanClaimFact(true),
		"eligible_insurance_document_type":   domain.BooleanClaimFact(true),
		"declaration_submitted_on_time":      domain.BooleanClaimFact(true),
		"premiums_paid_on_time":              domain.BooleanClaimFact(true),
		"sgk_debt_status":                    domain.EnumClaimFact("clear"),
		"no_unregistered_employment_finding": domain.BooleanClaimFact(true),
		"support_period_active":              domain.BooleanClaimFact(true),
	}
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

func hasRuleTraceSource(result domain.CalculationResult, ruleID, sourceID string) bool {
	for _, trace := range result.RuleTrace {
		if trace.RuleID == ruleID && trace.SourceID == sourceID {
			return true
		}
	}
	return false
}
