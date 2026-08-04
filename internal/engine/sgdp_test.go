package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestSGDPGrossSalaryBenchmark(t *testing.T) {
	calculator := sgdpCalculator(t)
	result, err := calculator.Calculate(context.Background(), sgdpCalculationInput("100000.00"))
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertMoney(t, "gross total", result.GrossTotal, "100000.00")
	assertMoney(t, "SGDP base", result.Bases.SGK, "100000.00")
	assertMoney(t, "employee social contributions", result.Bases.EmployeeSocialContributions, "7500.00")
	assertMoney(t, "income tax base", result.Bases.IncomeTaxBase, "92500.00")
	assertMoney(t, "income tax exemption", result.Bases.IncomeTaxExemption, "4211.33")
	assertMoney(t, "income tax", result.Bases.IncomeTax, "9663.67")
	assertMoney(t, "stamp tax", result.Bases.StampTax, "508.30")
	assertMoney(t, "net pay", result.NetPay, "82328.03")

	employeeSGDP := requireLineItem(t, result.EmployeeDeductions, "employee_sgdp")
	assertMoney(t, "employee SGDP", employeeSGDP.Amount, "7500.00")
	rejectLineItem(t, result.EmployeeDeductions, "employee_unemployment")

	employerSGDP := requireLineItem(t, result.EmployerCosts, "employer_sgdp")
	assertMoney(t, "employer SGDP", employerSGDP.Amount, "22500.00")
	shortTerm := requireLineItem(t, result.EmployerCosts, "employer_short_term")
	assertMoney(t, "employer short term", shortTerm.Amount, "2250.00")
	rejectLineItem(t, result.EmployerCosts, "employer_health")
	rejectLineItem(t, result.EmployerCosts, "employer_unemployment")
	totalCost := requireLineItem(t, result.EmployerCosts, "total_employer_cost")
	assertMoney(t, "employer total cost", totalCost.Amount, "124750.00")

	if hasWarning(result, "employer_incentives_not_applied") || hasWarning(result, "minimum_wage_support_not_applied") {
		t.Fatal("SGDP profile must not suggest unsupported incentive or employer-support claims")
	}
}

func TestSGDPRequiresExplicitEmployeeFacts(t *testing.T) {
	calculator := sgdpCalculator(t)

	t.Run("insurance profile", func(t *testing.T) {
		input := sgdpCalculationInput("33030.00")
		input.Employee.InsuranceProfile = "4a"
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "unsupported_profile", "employee.insurance_profile")
	})

	t.Run("retired or SGDP", func(t *testing.T) {
		input := sgdpCalculationInput("33030.00")
		input.Employee.RetiredOrSGDP = false
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "profile_fact_mismatch", "employee.retired_or_sgdp")
	})
}

func sgdpCalculator(t *testing.T) Calculator {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026-sgdp.01.json"))
	if err != nil {
		t.Fatalf("load SGDP config: %v", err)
	}
	return New(config)
}

func sgdpCalculationInput(salary string) domain.CalculationInput {
	amount, _ := money.Parse(salary)
	return domain.CalculationInput{
		ProfileID:      "tr-private-4a-sgdp",
		RuleSetVersion: "tr-2026-sgdp.01",
		Period:         "2026-07",
		PaymentDate:    "2026-07-31",
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-sgdp-1",
			InsuranceProfile: "4a-sgdp",
			Days:             30,
			Hours:            225,
			RetiredOrSGDP:    true,
		},
		Earnings:   []domain.Earning{{Code: "base_salary", Amount: amount, Quantity: 1}},
		PriorState: domain.PriorState{Year: 2026},
	}
}

func requireLineItem(t *testing.T, items []domain.LineItem, code string) domain.LineItem {
	t.Helper()
	for _, item := range items {
		if item.Code == code {
			return item
		}
	}
	t.Fatalf("line item %q not found", code)
	return domain.LineItem{}
}

func rejectLineItem(t *testing.T, items []domain.LineItem, code string) {
	t.Helper()
	for _, item := range items {
		if item.Code == code {
			t.Fatalf("unexpected line item %q", code)
		}
	}
}
