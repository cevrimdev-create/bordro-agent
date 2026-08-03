package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestPostTaxDeductionsApplyLegalGroupsAndOrdinaryGarnishmentCap(t *testing.T) {
	calculator := postTaxDeductionCalculator(t)
	input := postTaxDeductionInput(t, "100000.00")
	half := mustRate(t, "0.50")
	alimony := mustMoney(t, "10000.00")
	advance := mustMoney(t, "5000.00")
	input.PostTaxDeductions = []domain.PostTaxDeductionClaim{
		{Code: "advance_repayment", EligibilityConfirmed: true, Priority: 1, Amount: &advance, Facts: validAdvanceFacts()},
		{Code: "ordinary_wage_garnishment", EligibilityConfirmed: true, Priority: 1, Rate: &half, Facts: validOrdinaryGarnishmentFacts()},
		{Code: "alimony_order", EligibilityConfirmed: true, Priority: 1, Amount: &alimony, Facts: validCourtOrderFacts()},
	}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate post-tax deductions: %v", err)
	}

	assertMoney(t, "net before post-tax deductions", result.NetPayBeforePostTaxDeductions, "75953.03")
	if len(result.PostTaxDeductions) != 3 {
		t.Fatalf("deduction count: got %d, want 3", len(result.PostTaxDeductions))
	}
	if result.PostTaxDeductions[0].Code != "alimony_order" || result.PostTaxDeductions[1].Code != "ordinary_wage_garnishment" || result.PostTaxDeductions[2].Code != "advance_repayment" {
		t.Fatalf("unexpected legal ordering: %#v", result.PostTaxDeductions)
	}
	assertMoney(t, "alimony applied", result.PostTaxDeductions[0].AppliedAmount, "10000.00")
	assertMoney(t, "ordinary garnishment requested", result.PostTaxDeductions[1].RequestedAmount, "37976.52")
	assertMoney(t, "ordinary garnishment capped", result.PostTaxDeductions[1].AppliedAmount, "18988.26")
	assertMoney(t, "advance applied", result.PostTaxDeductions[2].AppliedAmount, "5000.00")
	assertMoney(t, "final cash net", result.NetPay, "41964.77")
	if !hasWarning(result, "post_tax_deduction_limited") {
		t.Fatal("expected legal-cap warning")
	}
	if !hasRuleTraceSource(result, "tr-2026.labor.35.ordinary_garnishment_limit", "csgb-labor-law-4857") {
		t.Fatal("expected Labor Law article 35 provenance")
	}
}

func TestMultipleOrdinaryGarnishmentsShareOneQuarterCapByPriority(t *testing.T) {
	calculator := postTaxDeductionCalculator(t)
	input := postTaxDeductionInput(t, "100000.00")
	first := mustMoney(t, "15000.00")
	second := mustMoney(t, "15000.00")
	input.PostTaxDeductions = []domain.PostTaxDeductionClaim{
		{Code: "ordinary_wage_garnishment", EligibilityConfirmed: true, Priority: 2, Amount: &second, Facts: validOrdinaryGarnishmentFacts()},
		{Code: "ordinary_wage_garnishment", EligibilityConfirmed: true, Priority: 1, Amount: &first, Facts: validOrdinaryGarnishmentFacts()},
	}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate multiple garnishments: %v", err)
	}
	assertMoney(t, "first order", result.PostTaxDeductions[0].AppliedAmount, "15000.00")
	assertMoney(t, "second order remaining cap", result.PostTaxDeductions[1].AppliedAmount, "3988.26")
	assertMoney(t, "shared ordinary cap", result.PostTaxDeductions[0].AppliedAmount+result.PostTaxDeductions[1].AppliedAmount, "18988.26")
}

func TestPostTaxDeductionRejectsAmbiguousOrUnverifiedInstruction(t *testing.T) {
	calculator := postTaxDeductionCalculator(t)

	t.Run("amount and rate are mutually exclusive", func(t *testing.T) {
		input := postTaxDeductionInput(t, "100000.00")
		amount := mustMoney(t, "1000.00")
		rate := mustRate(t, "0.10")
		input.PostTaxDeductions = []domain.PostTaxDeductionClaim{{
			Code: "ordinary_wage_garnishment", EligibilityConfirmed: true, Priority: 1,
			Amount: &amount, Rate: &rate, Facts: validOrdinaryGarnishmentFacts(),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "conflicting_fields", "post_tax_deductions[0]")
	})

	t.Run("written authorization is required for private deduction", func(t *testing.T) {
		input := postTaxDeductionInput(t, "100000.00")
		amount := mustMoney(t, "1000.00")
		facts := validPrivateDeductionFacts()
		facts["employee_written_authorization_verified"] = domain.BooleanClaimFact(false)
		input.PostTaxDeductions = []domain.PostTaxDeductionClaim{{
			Code: "authorized_private_deduction", EligibilityConfirmed: true, Priority: 1,
			Amount: &amount, Facts: facts,
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "post_tax_deduction_fact_not_satisfied", "post_tax_deductions[0].facts.employee_written_authorization_verified")
	})
}

func postTaxDeductionCalculator(t *testing.T) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.10.json"))
	if err != nil {
		t.Fatalf("load post-tax deduction config: %v", err)
	}
	return New(config)
}

func postTaxDeductionInput(t *testing.T, salary string) domain.CalculationInput {
	t.Helper()
	input := employerBenefitInput(t, salary)
	input.RuleSetVersion = "tr-2026.10"
	input.TaxDeductionAllocationPriority = ""
	return input
}

func mustRate(t *testing.T, value string) money.Rate {
	t.Helper()
	parsed, err := money.ParseRate(value)
	if err != nil {
		t.Fatalf("parse rate %s: %v", value, err)
	}
	return parsed
}

func validCourtOrderFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"active_order_verified":   domain.BooleanClaimFact(true),
		"amount_or_rate_verified": domain.BooleanClaimFact(true),
		"priority_verified":       domain.BooleanClaimFact(true),
	}
}

func validOrdinaryGarnishmentFacts() map[string]domain.ClaimFactValue {
	facts := validCourtOrderFacts()
	facts["employee_subject_to_labor_law_4857"] = domain.BooleanClaimFact(true)
	return facts
}

func validAdvanceFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"employee_written_authorization_verified": domain.BooleanClaimFact(true),
		"outstanding_balance_verified":            domain.BooleanClaimFact(true),
		"deduction_authorized_for_period":         domain.BooleanClaimFact(true),
	}
}

func validPrivateDeductionFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"employee_written_authorization_verified": domain.BooleanClaimFact(true),
		"deduction_amount_verified":               domain.BooleanClaimFact(true),
		"deduction_authorized_for_period":         domain.BooleanClaimFact(true),
	}
}
