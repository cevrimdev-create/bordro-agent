package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestEmployeePrivateHealthPremiumReducesOnlyIncomeTaxBase(t *testing.T) {
	calculator := incomeTaxDeductionCalculator(t)
	input := incomeTaxDeductionInput(t, "100000.00")
	input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
		Code:                 "employee_private_health_insurance",
		EligibilityConfirmed: true,
		PremiumAmount:        mustMoney(t, "10000.00"),
		Facts:                validInsuranceDeductionFacts(),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate private health deduction: %v", err)
	}

	assertMoney(t, "income-tax base before deductions", result.Bases.IncomeTaxBaseBeforeDeductions, "85000.00")
	assertMoney(t, "income-tax deductions", result.Bases.IncomeTaxDeductions, "10000.00")
	assertMoney(t, "income-tax base", result.Bases.IncomeTaxBase, "75000.00")
	assertMoney(t, "employee SGK remains unchanged", result.EmployeeDeductions[0].Amount, "14000.00")
	assertMoney(t, "stamp tax remains unchanged", result.Bases.StampTax, "508.30")
	assertMoney(t, "income tax", result.Bases.IncomeTax, "7038.67")
	assertMoney(t, "net pay", result.NetPay, "77453.03")
	assertMoney(t, "next annual shared state", result.NextState.CumulativeInsurancePensionDeductionBeforePeriod, "10000.00")

	line := result.IncomeTaxDeductions[0]
	assertMoney(t, "premium", line.PremiumAmount, "10000.00")
	assertMoney(t, "eligible premium", line.EligibleAmount, "10000.00")
	assertMoney(t, "applied premium", line.AppliedAmount, "10000.00")
	assertMoney(t, "monthly limit", line.MonthlyGrossWageLimit, "15000.00")
	assertMoney(t, "annual remaining", line.AnnualLimitRemainingBefore, "396360.00")
	if !hasRuleTraceSource(result, "tr-2026.gvk.63.3.employee_private_health", "gib-life-personal-insurance-2026") {
		t.Fatal("expected GIB insurance guide provenance")
	}
}

func TestSavingsLifeInsuranceUsesFiftyPercentEligibilityRate(t *testing.T) {
	calculator := incomeTaxDeductionCalculator(t)
	input := incomeTaxDeductionInput(t, "100000.00")
	input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
		Code:                 "employee_life_insurance_savings",
		EligibilityConfirmed: true,
		PremiumAmount:        mustMoney(t, "10000.00"),
		Facts:                validInsuranceDeductionFacts(),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate life-insurance deduction: %v", err)
	}

	line := result.IncomeTaxDeductions[0]
	if line.EligibleRate.String() != "0.5" {
		t.Fatalf("eligible rate: got %s, want 0.5", line.EligibleRate.String())
	}
	assertMoney(t, "eligible amount", line.EligibleAmount, "5000.00")
	assertMoney(t, "applied amount", line.AppliedAmount, "5000.00")
	assertMoney(t, "income-tax base", result.Bases.IncomeTaxBase, "80000.00")
	assertMoney(t, "income tax", result.Bases.IncomeTax, "7788.67")
	assertMoney(t, "net pay", result.NetPay, "76703.03")
}

func TestInsuranceDeductionsShareMonthlyAndAnnualLimits(t *testing.T) {
	calculator := incomeTaxDeductionCalculator(t)

	t.Run("monthly gross wage limit is shared", func(t *testing.T) {
		input := incomeTaxDeductionInput(t, "100000.00")
		input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{
			{Code: "employee_private_health_insurance", EligibilityConfirmed: true, PremiumAmount: mustMoney(t, "10000.00"), Facts: validInsuranceDeductionFacts()},
			{Code: "employee_life_insurance_savings", EligibilityConfirmed: true, PremiumAmount: mustMoney(t, "20000.00"), Facts: validInsuranceDeductionFacts()},
		}

		result, err := calculator.Calculate(context.Background(), input)
		if err != nil {
			t.Fatalf("calculate shared monthly limit: %v", err)
		}
		assertMoney(t, "total deduction", result.Bases.IncomeTaxDeductions, "15000.00")
		assertMoney(t, "first applied", result.IncomeTaxDeductions[0].AppliedAmount, "10000.00")
		assertMoney(t, "second applied", result.IncomeTaxDeductions[1].AppliedAmount, "5000.00")
		assertMoney(t, "second unapplied", result.IncomeTaxDeductions[1].UnappliedAmount, "5000.00")
		assertMoney(t, "second annual remaining before", result.IncomeTaxDeductions[1].AnnualLimitRemainingBefore, "386360.00")
		if !hasWarning(result, "income_tax_deduction_limited") {
			t.Fatal("expected shared-limit warning")
		}
	})

	t.Run("annual minimum wage limit carries through prior state", func(t *testing.T) {
		input := incomeTaxDeductionInput(t, "100000.00")
		input.Period = "2026-12"
		input.PaymentDate = "2026-12-31"
		input.PriorState.AsOfPeriod = "2026-11"
		input.PriorState.CumulativeMinimumWageTaxBaseBeforePeriod = mustMoney(t, "1000.00")
		input.PriorState.CumulativeInsurancePensionDeductionBeforePeriod = mustMoney(t, "392000.00")
		input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
			Code: "employee_private_health_insurance", EligibilityConfirmed: true,
			PremiumAmount: mustMoney(t, "10000.00"), Facts: validInsuranceDeductionFacts(),
		}}

		result, err := calculator.Calculate(context.Background(), input)
		if err != nil {
			t.Fatalf("calculate annual limit: %v", err)
		}
		assertMoney(t, "annual remaining", result.IncomeTaxDeductions[0].AnnualLimitRemainingBefore, "4360.00")
		assertMoney(t, "annual applied", result.IncomeTaxDeductions[0].AppliedAmount, "4360.00")
		assertMoney(t, "annual unapplied", result.IncomeTaxDeductions[0].UnappliedAmount, "5640.00")
		assertMoney(t, "next annual state", result.NextState.CumulativeInsurancePensionDeductionBeforePeriod, "396360.00")
		if !hasWarning(result, "income_tax_deduction_limited") {
			t.Fatal("expected annual-limit warning")
		}
	})
}

func TestMultiplePoliciesUsingSameDeductionCodeAreAllowed(t *testing.T) {
	calculator := incomeTaxDeductionCalculator(t)
	input := incomeTaxDeductionInput(t, "100000.00")
	spouseFacts := validInsuranceDeductionFacts()
	spouseFacts["insured_relation"] = domain.EnumClaimFact("spouse")
	input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{
		{Code: "employee_private_health_insurance", EligibilityConfirmed: true, PremiumAmount: mustMoney(t, "4000.00"), Facts: validInsuranceDeductionFacts()},
		{Code: "employee_private_health_insurance", EligibilityConfirmed: true, PremiumAmount: mustMoney(t, "6000.00"), Facts: spouseFacts},
	}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate multiple private-health policies: %v", err)
	}
	if len(result.IncomeTaxDeductions) != 2 {
		t.Fatalf("deduction line count: got %d, want 2", len(result.IncomeTaxDeductions))
	}
	assertMoney(t, "multiple-policy total", result.Bases.IncomeTaxDeductions, "10000.00")
}

func TestIncomeTaxDeductionClaimsRejectUnsafeInputs(t *testing.T) {
	calculator := incomeTaxDeductionCalculator(t)

	t.Run("eligibility must be confirmed", func(t *testing.T) {
		input := incomeTaxDeductionInput(t, "100000.00")
		input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
			Code: "employee_private_health_insurance", PremiumAmount: mustMoney(t, "10000.00"), Facts: validInsuranceDeductionFacts(),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "income_tax_deduction_not_confirmed", "income_tax_deductions[0].eligibility_confirmed")
	})

	t.Run("document fact is required", func(t *testing.T) {
		input := incomeTaxDeductionInput(t, "100000.00")
		facts := validInsuranceDeductionFacts()
		delete(facts, "payment_document_verified")
		input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
			Code: "employee_private_health_insurance", EligibilityConfirmed: true,
			PremiumAmount: mustMoney(t, "10000.00"), Facts: facts,
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "missing_income_tax_deduction_fact", "income_tax_deductions[0].facts.payment_document_verified")
	})

	t.Run("4691 or 5746 coordination is explicit", func(t *testing.T) {
		input := incomeTaxDeductionInput(t, "100000.00")
		input.Company.TechnologyDevelopmentZone = true
		input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
			Code: "employee_private_health_insurance", EligibilityConfirmed: true,
			PremiumAmount: mustMoney(t, "10000.00"), Facts: validInsuranceDeductionFacts(),
		}}
		input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
			Code: "technopark_4691", EligibilityConfirmed: true,
			EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: valid4691Facts(),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "unsupported_tax_relief_combination", "income_tax_deductions")
	})
}

func TestIncomeTaxDeductionsAggregateInBatch(t *testing.T) {
	calculator := incomeTaxDeductionCalculator(t)
	input := incomeTaxDeductionInput(t, "100000.00")
	input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
		Code: "employee_private_health_insurance", EligibilityConfirmed: true,
		PremiumAmount: mustMoney(t, "10000.00"), Facts: validInsuranceDeductionFacts(),
	}}

	result, err := calculator.CalculateBatch(context.Background(), domain.BatchCalculationInput{
		WorkplaceID:                    "insurance-workplace-1",
		Calculations:                   []domain.CalculationInput{input},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{},
	})
	if err != nil {
		t.Fatalf("calculate batch: %v", err)
	}
	assertMoney(t, "batch income-tax deductions", result.Totals.IncomeTaxDeductionsTotal, "10000.00")
}

func incomeTaxDeductionCalculator(t *testing.T) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.08.json"))
	if err != nil {
		t.Fatalf("load income-tax deduction config: %v", err)
	}
	return New(config)
}

func incomeTaxDeductionInput(t *testing.T, salary string) domain.CalculationInput {
	t.Helper()
	input := researchIncentiveInput(salary)
	input.RuleSetVersion = "tr-2026.08"
	return input
}

func validInsuranceDeductionFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"insured_relation":                     domain.EnumClaimFact("self"),
		"turkey_resident_insurer_verified":     domain.BooleanClaimFact(true),
		"premium_period_matches_payroll_month": domain.BooleanClaimFact(true),
		"premium_paid_by_period_end":           domain.BooleanClaimFact(true),
		"payment_document_verified":            domain.BooleanClaimFact(true),
		"payment_document_submitted_in_period": domain.BooleanClaimFact(true),
		"no_duplicate_deduction":               domain.BooleanClaimFact(true),
	}
}
