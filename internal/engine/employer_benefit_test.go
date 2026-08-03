package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestEmployerPrivateHealthUsesSharedSGKExemptionAndGrossUp(t *testing.T) {
	calculator := employerBenefitCalculator(t)
	input := employerBenefitInput(t, "100000.00")
	input.EmployerBenefits = []domain.EmployerBenefitClaim{{
		Code:                 "employer_private_health_insurance",
		EligibilityConfirmed: true,
		Amount:               mustMoney(t, "10000.00"),
		Facts:                validEmployerPrivateHealthFacts(),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate employer private health: %v", err)
	}

	assertMoney(t, "cash gross remains unchanged", result.GrossTotal, "100000.00")
	assertMoney(t, "cash net remains unchanged", result.NetPay, "75953.03")
	assertMoney(t, "shared SGK exemption", result.EmployerBenefits[0].SGKExemptAmount, "9909.00")
	assertMoney(t, "benefit SGK base", result.EmployerBenefits[0].SGKBaseAmount, "91.00")
	assertMoney(t, "combined SGK base", result.Bases.SGK, "100091.00")
	assertMoney(t, "wage income-tax deduction", result.EmployerBenefits[0].WageIncomeTaxDeductionAmount, "10000.00")
	assertMoney(t, "annual shared state", result.NextState.CumulativeInsurancePensionDeductionBeforePeriod, "10000.00")
	assertMoney(t, "provider settlement", result.Bases.EmployerBenefitSettlement, "10000.00")
	if result.EmployerBenefits[0].GrossedUpWageAmount <= result.EmployerBenefits[0].PaidAmount {
		t.Fatalf("grossed wage %s must exceed paid premium %s", result.EmployerBenefits[0].GrossedUpWageAmount, result.EmployerBenefits[0].PaidAmount)
	}
	if !hasRuleTraceSource(result, "tr-2026.sgk.80.employer_health_pension.shared_exemption", "sgk-pek-2026") {
		t.Fatal("expected SGK employer-benefit exemption provenance")
	}
}

func TestEmployerPensionUsesBusinessDeductionAndTaxesOnlyExcess(t *testing.T) {
	calculator := employerBenefitCalculator(t)
	input := employerBenefitInput(t, "100000.00")
	input.TaxDeductionAllocationPriority = rules.TaxDeductionPriorityPensionFirst
	input.EmployerBenefits = []domain.EmployerBenefitClaim{{
		Code:                 "employer_pension_contribution",
		EligibilityConfirmed: true,
		Amount:               mustMoney(t, "20000.00"),
		Facts:                validEmployerPensionFacts(),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate employer pension: %v", err)
	}

	benefit := result.EmployerBenefits[0]
	assertMoney(t, "cash gross remains unchanged", result.GrossTotal, "100000.00")
	assertMoney(t, "cash net remains unchanged", result.NetPay, "75953.03")
	assertMoney(t, "shared SGK exemption", benefit.SGKExemptAmount, "9909.00")
	assertMoney(t, "benefit SGK base", benefit.SGKBaseAmount, "10091.00")
	if benefit.BusinessProfitDeductionAmount <= 0 || benefit.BusinessProfitDeductionAmount >= benefit.PaidAmount {
		t.Fatalf("expected a partial business deduction, got %s of %s", benefit.BusinessProfitDeductionAmount, benefit.PaidAmount)
	}
	assertMoney(t, "taxable benefit plus business allocation", benefit.TaxableNetBenefitAmount+benefit.BusinessProfitDeductionAmount, "20000.00")
	assertMoney(t, "annual state follows business allocation", result.NextState.CumulativeInsurancePensionDeductionBeforePeriod, benefit.BusinessProfitDeductionAmount.String())
	assertMoney(t, "aggregate business allocation", result.Bases.EmployerPensionBusinessDeduction, benefit.BusinessProfitDeductionAmount.String())
	if !hasWarning(result, "employer_pension_business_deduction_limited") {
		t.Fatal("expected limited employer-pension business deduction warning")
	}
}

func TestEmployerPensionAndEmployeeInsuranceRespectSelectedPriority(t *testing.T) {
	calculator := employerBenefitCalculator(t)
	calculate := func(priority string) domain.CalculationResult {
		input := employerBenefitInput(t, "100000.00")
		input.TaxDeductionAllocationPriority = priority
		input.IncomeTaxDeductions = []domain.IncomeTaxDeductionClaim{{
			Code:                 "employee_private_health_insurance",
			EligibilityConfirmed: true,
			PremiumAmount:        mustMoney(t, "10000.00"),
			Facts:                validInsuranceDeductionFacts(),
		}}
		input.EmployerBenefits = []domain.EmployerBenefitClaim{{
			Code:                 "employer_pension_contribution",
			EligibilityConfirmed: true,
			Amount:               mustMoney(t, "10000.00"),
			Facts:                validEmployerPensionFacts(),
		}}
		result, err := calculator.Calculate(context.Background(), input)
		if err != nil {
			t.Fatalf("calculate priority %s: %v", priority, err)
		}
		return result
	}

	wageFirst := calculate(rules.TaxDeductionPriorityWageFirst)
	pensionFirst := calculate(rules.TaxDeductionPriorityPensionFirst)
	if wageFirst.IncomeTaxDeductions[0].AppliedAmount <= pensionFirst.IncomeTaxDeductions[0].AppliedAmount {
		t.Fatalf("wage-first allocation did not prioritize wage deduction: wage=%s pension=%s",
			wageFirst.IncomeTaxDeductions[0].AppliedAmount, pensionFirst.IncomeTaxDeductions[0].AppliedAmount)
	}
	if wageFirst.EmployerBenefits[0].BusinessProfitDeductionAmount >= pensionFirst.EmployerBenefits[0].BusinessProfitDeductionAmount {
		t.Fatalf("pension-first allocation did not prioritize business deduction: wage=%s pension=%s",
			wageFirst.EmployerBenefits[0].BusinessProfitDeductionAmount, pensionFirst.EmployerBenefits[0].BusinessProfitDeductionAmount)
	}
	assertMoney(t, "wage-first cash net", wageFirst.NetPay, "77453.03")
	assertMoney(t, "pension-first cash net", pensionFirst.NetPay, "77453.03")
}

func TestEmployerBenefitClaimsRejectUnsafeInputs(t *testing.T) {
	calculator := employerBenefitCalculator(t)

	t.Run("allocation priority is required", func(t *testing.T) {
		input := employerBenefitInput(t, "100000.00")
		input.TaxDeductionAllocationPriority = ""
		input.EmployerBenefits = []domain.EmployerBenefitClaim{{
			Code: "employer_private_health_insurance", EligibilityConfirmed: true,
			Amount: mustMoney(t, "10000.00"), Facts: validEmployerPrivateHealthFacts(),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "invalid_tax_deduction_allocation_priority", "tax_deduction_allocation_priority")
	})

	t.Run("provider payment must be verified", func(t *testing.T) {
		input := employerBenefitInput(t, "100000.00")
		facts := validEmployerPensionFacts()
		facts["employer_payment_verified"] = domain.BooleanClaimFact(false)
		input.EmployerBenefits = []domain.EmployerBenefitClaim{{
			Code: "employer_pension_contribution", EligibilityConfirmed: true,
			Amount: mustMoney(t, "10000.00"), Facts: facts,
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "employer_benefit_fact_not_satisfied", "employer_benefits[0].facts.employer_payment_verified")
	})
}

func employerBenefitCalculator(t *testing.T) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.09.json"))
	if err != nil {
		t.Fatalf("load employer-benefit config: %v", err)
	}
	return New(config)
}

func employerBenefitInput(t *testing.T, salary string) domain.CalculationInput {
	t.Helper()
	input := incomeTaxDeductionInput(t, salary)
	input.RuleSetVersion = "tr-2026.09"
	input.TaxDeductionAllocationPriority = rules.TaxDeductionPriorityWageFirst
	return input
}

func validEmployerPrivateHealthFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"insured_relation":                     domain.EnumClaimFact("self"),
		"employer_payment_verified":            domain.BooleanClaimFact(true),
		"turkey_resident_insurer_verified":     domain.BooleanClaimFact(true),
		"premium_period_matches_payroll_month": domain.BooleanClaimFact(true),
		"payment_document_verified":            domain.BooleanClaimFact(true),
		"no_duplicate_deduction":               domain.BooleanClaimFact(true),
	}
}

func validEmployerPensionFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"employee_beneficiary_verified":             domain.BooleanClaimFact(true),
		"employer_payment_verified":                 domain.BooleanClaimFact(true),
		"turkey_resident_pension_company_verified":  domain.BooleanClaimFact(true),
		"contribution_period_matches_payroll_month": domain.BooleanClaimFact(true),
		"business_deduction_eligibility_verified":   domain.BooleanClaimFact(true),
		"no_duplicate_deduction":                    domain.BooleanClaimFact(true),
	}
}
