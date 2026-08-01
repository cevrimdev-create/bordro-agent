package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestMinimumWage2026(t *testing.T) {
	calculator := testCalculator(t)
	result, err := calculator.Calculate(context.Background(), calculationInput("2026-07", "2026-07-31", 30, "33030.00", domain.PriorState{Year: 2026}))
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertMoney(t, "gross_total", result.GrossTotal, "33030.00")
	assertMoney(t, "sgk_base", result.Bases.SGK, "33030.00")
	assertMoney(t, "employee_sgk", result.EmployeeDeductions[0].Amount, "4624.20")
	assertMoney(t, "employee_unemployment", result.EmployeeDeductions[1].Amount, "330.30")
	assertMoney(t, "income_tax", result.Bases.IncomeTax, "0.00")
	assertMoney(t, "stamp_tax", result.Bases.StampTax, "0.00")
	assertMoney(t, "net_pay", result.NetPay, "28075.50")
	assertMoney(t, "next_state", result.NextState.CumulativeIncomeTaxBaseBeforePeriod, "28075.50")
	assertMoney(t, "next minimum wage state", result.NextState.CumulativeMinimumWageTaxBaseBeforePeriod, "28075.50")
}

func TestCumulativeStateCanBePassedToNextPeriod(t *testing.T) {
	calculator := testCalculator(t)
	first, err := calculator.Calculate(context.Background(), calculationInput("2026-07", "2026-07-31", 30, "33030.00", domain.PriorState{Year: 2026}))
	if err != nil {
		t.Fatalf("first calculation: %v", err)
	}
	secondInput := calculationInput("2026-08", "2026-08-31", 30, "33030.00", first.NextState)
	second, err := calculator.Calculate(context.Background(), secondInput)
	if err != nil {
		t.Fatalf("second calculation: %v", err)
	}

	assertMoney(t, "second income tax", second.Bases.IncomeTax, "0.00")
	assertMoney(t, "second next state", second.NextState.CumulativeIncomeTaxBaseBeforePeriod, "56151.00")
	assertMoney(t, "second minimum wage state", second.NextState.CumulativeMinimumWageTaxBaseBeforePeriod, "56151.00")
}

func TestGrossSalaryAboveMinimumWage(t *testing.T) {
	calculator := testCalculator(t)
	result, err := calculator.Calculate(context.Background(), calculationInput("2026-07", "2026-07-31", 30, "100000.00", domain.PriorState{Year: 2026}))
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertMoney(t, "income tax base", result.Bases.IncomeTaxBase, "85000.00")
	assertMoney(t, "income tax before exemption", result.Bases.IncomeTaxBeforeExemption, "12750.00")
	assertMoney(t, "income tax exemption", result.Bases.IncomeTaxExemption, "4211.33")
	assertMoney(t, "income tax", result.Bases.IncomeTax, "8538.67")
	assertMoney(t, "stamp tax", result.Bases.StampTax, "508.30")
	assertMoney(t, "net pay", result.NetPay, "75953.03")
	assertMoney(t, "employer total cost", result.EmployerCosts[len(result.EmployerCosts)-1].Amount, "123750.00")
}

func TestSGKUpperLimitIsApplied(t *testing.T) {
	calculator := testCalculator(t)
	result, err := calculator.Calculate(context.Background(), calculationInput("2026-07", "2026-07-31", 30, "400000.00", domain.PriorState{Year: 2026}))
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	assertMoney(t, "sgk base", result.Bases.SGK, "297270.00")
	if !hasWarning(result, "sgk_base_maximum_applied") {
		t.Fatal("expected sgk_base_maximum_applied warning")
	}
}

func TestUnknownEarningCodeIsRejected(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-07", "2026-07-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Earnings[0].Code = "unknown"
	_, err := calculator.Calculate(context.Background(), input)
	if err == nil {
		t.Fatal("expected validation error")
	}
	validation, ok := err.(*ValidationError)
	if !ok || len(validation.Issues) != 1 || validation.Issues[0].Code != "unknown_earning_code" {
		t.Fatalf("unexpected validation error: %#v", err)
	}
}

func TestEarningAmountsCannotOverflowCalculation(t *testing.T) {
	calculator := testCalculator(t)

	t.Run("amount multiplied by quantity", func(t *testing.T) {
		input := calculationInput("2026-07", "2026-07-31", 30, "92233720368547758.07", domain.PriorState{Year: 2026})
		input.Earnings[0].Quantity = 2
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "amount_out_of_range", "earnings[0].quantity")
	})

	t.Run("aggregated earnings", func(t *testing.T) {
		input := calculationInput("2026-07", "2026-07-31", 30, "50000000000000000.00", domain.PriorState{Year: 2026})
		input.Earnings = append(input.Earnings, input.Earnings[0])
		_, err := calculator.Calculate(context.Background(), input)
		assertValidationIssue(t, err, "amount_out_of_range", "earnings[1].amount")
	})
}

func TestPartialMonthMinimumWage(t *testing.T) {
	calculator := testCalculator(t)
	result, err := calculator.Calculate(context.Background(), calculationInput("2026-07", "2026-07-31", 15, "16515.00", domain.PriorState{Year: 2026}))
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	assertMoney(t, "partial month sgk", result.Bases.SGK, "16515.00")
	assertMoney(t, "partial month net", result.NetPay, "14037.75")
}

func testCalculator(t *testing.T) Calculator {
	t.Helper()
	configPath := filepath.Join("..", "..", "config", "tr-2026.01.json")
	config, err := rules.LoadFile(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	return New(config)
}

func calculationInput(period, paymentDate string, days int, salary string, priorState domain.PriorState) domain.CalculationInput {
	amount, _ := money.Parse(salary)
	return domain.CalculationInput{
		ProfileID:      "tr-private-4a",
		RuleSetVersion: "tr-2026.01",
		Period:         period,
		PaymentDate:    paymentDate,
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-test-1",
			InsuranceProfile: "4a",
			Days:             days,
			Hours:            225,
		},
		Earnings:   []domain.Earning{{Code: "base_salary", Amount: amount, Quantity: 1}},
		PriorState: priorState,
	}
}

func assertMoney(t *testing.T, name string, actual money.Money, expected string) {
	t.Helper()
	if actual.String() != expected {
		t.Fatalf("%s: got %s, want %s", name, actual.String(), expected)
	}
}

func hasWarning(result domain.CalculationResult, code string) bool {
	for _, warning := range result.Warnings {
		if warning.Code == code {
			return true
		}
	}
	return false
}
