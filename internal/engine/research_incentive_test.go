package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestTechnopark4691SeparatesEmployeeWithholdingAndEmployerRelief(t *testing.T) {
	calculator := researchIncentiveCalculator(t)
	input := researchIncentiveInput("100000.00")
	input.Company.TechnologyDevelopmentZone = true
	input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
		Code:                 "technopark_4691",
		EligibilityConfirmed: true,
		EligibleGrossAmount:  mustMoney(t, "100000.00"),
		Facts:                valid4691Facts(),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate 4691: %v", err)
	}

	assertMoney(t, "employee income-tax withholding", result.Bases.IncomeTax, "8538.67")
	assertMoney(t, "employer withholding relief", result.Bases.IncomeTaxWithholdingRelief, "8538.67")
	assertMoney(t, "income tax payable", result.Bases.IncomeTaxPayable, "0.00")
	assertMoney(t, "stamp incentive exempt base", result.Bases.StampTaxIncentiveExempt, "66970.00")
	assertMoney(t, "stamp tax", result.Bases.StampTax, "0.00")
	assertMoney(t, "net pay", result.NetPay, "76461.33")
	assertMoney(t, "employer total cost", result.EmployerCosts[len(result.EmployerCosts)-1].Amount, "115211.33")

	if len(result.EmployerTaxIncentives) != 1 {
		t.Fatalf("employer tax incentives: got %d, want 1", len(result.EmployerTaxIncentives))
	}
	line := result.EmployerTaxIncentives[0]
	assertMoney(t, "4691 gross limit", line.GrossLimit, "1321200.00")
	assertMoney(t, "4691 capped eligible gross", line.CappedEligibleGrossAmount, "100000.00")
	assertMoney(t, "4691 stamp relief", line.StampTaxRelief, "508.30")
	if line.IncomeTaxReliefRate.String() != "1" {
		t.Fatalf("income tax relief rate: got %s, want 1", line.IncomeTaxReliefRate.String())
	}
	if !hasRuleTraceSource(result, "tr-2026.wage_tax.4691.temporary_2", "gib-income-tax-331-2025") {
		t.Fatal("expected GIB 331 provenance")
	}
}

func TestTUBITAK5746AppliesQualificationRateAndFortyMinimumWageCap(t *testing.T) {
	calculator := researchIncentiveCalculator(t)
	input := researchIncentiveInput("1600000.00")
	input.Company.ResearchDesignCenter = true
	input.Incentives = []domain.IncentiveClaim{
		{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
		{
			Code:                 "sgk_5746_15746",
			EligibilityConfirmed: true,
			EligiblePremiumBase:  mustMoney(t, "297270.00"),
			Facts:                validSGK5746Facts(),
		},
	}
	input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
		Code:                 "rd_5746",
		EligibilityConfirmed: true,
		EligibleGrossAmount:  mustMoney(t, "1600000.00"),
		Facts:                valid5746TaxFacts("doctoral_or_supported_masters"),
	}}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate 5746: %v", err)
	}

	assertMoney(t, "income tax before minimum wage exemption", result.Bases.IncomeTaxBeforeExemption, "386893.33")
	assertMoney(t, "employee income-tax withholding", result.Bases.IncomeTax, "382682.00")
	assertMoney(t, "5746 income-tax relief", result.Bases.IncomeTaxWithholdingRelief, "299262.04")
	assertMoney(t, "income tax payable", result.Bases.IncomeTaxPayable, "83419.96")
	assertMoney(t, "5746 incremental stamp exempt base", result.Bases.StampTaxIncentiveExempt, "1288170.00")
	assertMoney(t, "stamp tax above 40x cap", result.Bases.StampTax, "2116.09")
	assertMoney(t, "net pay keeps withholding employer-side", result.NetPay, "1170611.41")
	assertMoney(t, "employer cost after tax and SGK incentives", result.EmployerCosts[len(result.EmployerCosts)-1].Amount, "1336038.77")

	line := result.EmployerTaxIncentives[0]
	assertMoney(t, "5746 40x gross limit", line.GrossLimit, "1321200.00")
	assertMoney(t, "5746 capped eligible gross", line.CappedEligibleGrossAmount, "1321200.00")
	assertMoney(t, "5746 stamp relief", line.StampTaxRelief, "9777.21")
	if line.IncomeTaxReliefRate.String() != "0.95" {
		t.Fatalf("5746 relief rate: got %s, want 0.95", line.IncomeTaxReliefRate.String())
	}
	assertLineItemAmount(t, result.EmployerIncentives, "sgk_employer_2_points", "5945.40")
	assertLineItemAmount(t, result.EmployerIncentives, "sgk_5746_15746", "29355.42")
	if !hasRuleTraceSource(result, "tr-2026.wage_tax.5746.3.2", "gib-5746-series-10-2025") {
		t.Fatal("expected 5746 Series 10 provenance")
	}
}

func Test5746QualificationBandsSelectConfiguredReliefRate(t *testing.T) {
	calculator := researchIncentiveCalculator(t)
	for _, test := range []struct {
		band    string
		relief  string
		payable string
	}{
		{band: "doctoral_or_supported_masters", relief: "8111.74", payable: "426.93"},
		{band: "masters_or_supported_bachelors", relief: "7684.80", payable: "853.87"},
		{band: "other", relief: "6830.94", payable: "1707.73"},
	} {
		t.Run(test.band, func(t *testing.T) {
			input := researchIncentiveInput("100000.00")
			input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
				Code: "rd_5746", EligibilityConfirmed: true,
				EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: valid5746TaxFacts(test.band),
			}}
			result, err := calculator.Calculate(context.Background(), input)
			if err != nil {
				t.Fatalf("calculate %s: %v", test.band, err)
			}
			assertMoney(t, "withholding relief", result.Bases.IncomeTaxWithholdingRelief, test.relief)
			assertMoney(t, "income tax payable", result.Bases.IncomeTaxPayable, test.payable)
		})
	}
}

func TestSGK5746UsesOnlyVerifiedEligiblePremiumBase(t *testing.T) {
	calculator := researchIncentiveCalculator(t)
	input := researchIncentiveInput("100000.00")
	input.Incentives = []domain.IncentiveClaim{
		{Code: "sgk_employer_2_points", EligibilityConfirmed: true},
		{
			Code:                 "sgk_5746_15746",
			EligibilityConfirmed: true,
			EligiblePremiumBase:  mustMoney(t, "50000.00"),
			Facts:                validSGK5746Facts(),
		},
	}

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate partial 5746 SGK base: %v", err)
	}
	assertLineItemAmount(t, result.EmployerIncentives, "sgk_employer_2_points", "2000.00")
	assertLineItemAmount(t, result.EmployerIncentives, "sgk_5746_15746", "4937.50")
	assertMoney(t, "partial 5746 employer cost", result.EmployerCosts[len(result.EmployerCosts)-1].Amount, "116812.50")
}

func TestResearchTaxIncentiveIsAggregatedInBatchTotals(t *testing.T) {
	calculator := researchIncentiveCalculator(t)
	input := researchIncentiveInput("100000.00")
	input.Company.TechnologyDevelopmentZone = true
	input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
		Code: "technopark_4691", EligibilityConfirmed: true,
		EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: valid4691Facts(),
	}}

	result, err := calculator.CalculateBatch(context.Background(), domain.BatchCalculationInput{
		WorkplaceID:                    "research-workplace-1",
		Calculations:                   []domain.CalculationInput{input},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{},
	})
	if err != nil {
		t.Fatalf("calculate research batch: %v", err)
	}
	assertMoney(t, "batch employer tax incentives", result.Totals.EmployerTaxIncentivesTotal, "8538.67")
	assertMoney(t, "batch tax payable", result.Totals.TaxesTotal, "0.00")
	assertMoney(t, "batch employer cost", result.Totals.EmployerCostTotal, "115211.33")
}

func TestResearchIncentiveClaimsRejectUnsafeAllocationsAndConflicts(t *testing.T) {
	calculator := researchIncentiveCalculator(t)

	t.Run("wage-tax eligibility must be confirmed", func(t *testing.T) {
		input := researchIncentiveInput("100000.00")
		input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
			Code: "rd_5746", EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: valid5746TaxFacts("other"),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "wage_tax_incentive_not_confirmed", "wage_tax_incentives[0].eligibility_confirmed")
	})

	t.Run("qualification fact is required", func(t *testing.T) {
		input := researchIncentiveInput("100000.00")
		facts := valid5746TaxFacts("other")
		delete(facts, "qualification_band")
		input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
			Code: "rd_5746", EligibilityConfirmed: true,
			EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: facts,
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "missing_wage_tax_incentive_fact", "wage_tax_incentives[0].facts.qualification_band")
	})

	t.Run("proportional SGK support requires eligible PEK", func(t *testing.T) {
		input := researchIncentiveInput("100000.00")
		input.Incentives = []domain.IncentiveClaim{{
			Code: "sgk_5746_15746", EligibilityConfirmed: true, Facts: validSGK5746Facts(),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "missing_required_fact", "incentives[0].eligible_premium_base")
	})

	t.Run("4691 requires zone company fact", func(t *testing.T) {
		input := researchIncentiveInput("100000.00")
		input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
			Code: "technopark_4691", EligibilityConfirmed: true,
			EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: valid4691Facts(),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "wage_tax_incentive_not_applicable", "wage_tax_incentives[0].code")
	})

	t.Run("eligible gross cannot exceed taxable gross", func(t *testing.T) {
		input := researchIncentiveInput("100000.00")
		input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{{
			Code: "rd_5746", EligibilityConfirmed: true,
			EligibleGrossAmount: mustMoney(t, "100000.01"), Facts: valid5746TaxFacts("other"),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "wage_tax_incentive_base_exceeds_wage", "wage_tax_incentives[0].eligible_gross_amount")
	})

	t.Run("4691 and 5746 cannot overlap", func(t *testing.T) {
		input := researchIncentiveInput("100000.00")
		input.Company.TechnologyDevelopmentZone = true
		input.WageTaxIncentives = []domain.WageTaxIncentiveClaim{
			{Code: "technopark_4691", EligibilityConfirmed: true, EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: valid4691Facts()},
			{Code: "rd_5746", EligibilityConfirmed: true, EligibleGrossAmount: mustMoney(t, "100000.00"), Facts: valid5746TaxFacts("other")},
		}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "conflicting_wage_tax_incentives", "wage_tax_incentives[1].code")
	})

	t.Run("eligible PEK cannot exceed calculated SGK base", func(t *testing.T) {
		input := researchIncentiveInput("100000.00")
		input.Incentives = []domain.IncentiveClaim{{
			Code: "sgk_5746_15746", EligibilityConfirmed: true,
			EligiblePremiumBase: mustMoney(t, "100000.01"), Facts: validSGK5746Facts(),
		}}
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "incentive_base_exceeds_sgk_base", "incentives[0].eligible_premium_base")
	})
}

func researchIncentiveCalculator(t *testing.T) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.07.json"))
	if err != nil {
		t.Fatalf("load research incentive config: %v", err)
	}
	return New(config)
}

func researchIncentiveInput(salary string) domain.CalculationInput {
	amount, _ := money.Parse(salary)
	return domain.CalculationInput{
		ProfileID:      "tr-private-4a",
		RuleSetVersion: "tr-2026.07",
		Period:         "2026-09",
		PaymentDate:    "2026-09-30",
		Company:        domain.CompanyFacts{Sector: "other"},
		Employee: domain.EmployeeFacts{
			OpaqueID: "research-employee-1", InsuranceProfile: "4a", Days: 30, Hours: 225,
		},
		Earnings:   []domain.Earning{{Code: "base_salary", Amount: amount, Quantity: 1}},
		PriorState: domain.PriorState{Year: 2026},
	}
}

func valid4691Facts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"personnel_type":                    domain.EnumClaimFact("research"),
		"zone_management_approval_verified": domain.BooleanClaimFact(true),
		"eligible_work_allocation_verified": domain.BooleanClaimFact(true),
		"outside_zone_time_compliant":       domain.BooleanClaimFact(true),
		"support_personnel_limit_satisfied": domain.BooleanClaimFact(true),
		"no_double_benefit":                 domain.BooleanClaimFact(true),
	}
}

func valid5746TaxFacts(band string) map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"eligibility_basis":                 domain.EnumClaimFact("tubitak_supported_project"),
		"personnel_type":                    domain.EnumClaimFact("research"),
		"qualification_band":                domain.EnumClaimFact(band),
		"project_or_center_approval_active": domain.BooleanClaimFact(true),
		"eligible_work_allocation_verified": domain.BooleanClaimFact(true),
		"support_personnel_limit_satisfied": domain.BooleanClaimFact(true),
		"public_employee_excluded":          domain.BooleanClaimFact(true),
		"no_double_benefit":                 domain.BooleanClaimFact(true),
	}
}

func validSGK5746Facts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"eligibility_basis":                  domain.EnumClaimFact("5746_tubitak_supported_project"),
		"personnel_type":                     domain.EnumClaimFact("research"),
		"personnel_eligibility_verified":     domain.BooleanClaimFact(true),
		"eligible_premium_base_verified":     domain.BooleanClaimFact(true),
		"actually_worked":                    domain.BooleanClaimFact(true),
		"support_personnel_limit_satisfied":  domain.BooleanClaimFact(true),
		"declaration_submitted_on_time":      domain.BooleanClaimFact(true),
		"premiums_paid_on_time":              domain.BooleanClaimFact(true),
		"sgk_debt_status":                    domain.EnumClaimFact("clear"),
		"no_unregistered_employment_finding": domain.BooleanClaimFact(true),
		"support_period_active":              domain.BooleanClaimFact(true),
	}
}

func mustMoney(t *testing.T, value string) money.Money {
	t.Helper()
	parsed, err := money.Parse(value)
	if err != nil {
		t.Fatalf("parse money %s: %v", value, err)
	}
	return parsed
}

func assertLineItemAmount(t *testing.T, items []domain.LineItem, code, expected string) {
	t.Helper()
	for _, item := range items {
		if item.Code == code {
			assertMoney(t, code, item.Amount, expected)
			return
		}
	}
	t.Fatalf("line item %s not found", code)
}
