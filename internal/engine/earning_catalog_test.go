package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestCashMealAllowanceAppliesIndependent2026BaseExemptions(t *testing.T) {
	config := loadEarningCatalogConfig(t)
	input := earningCatalogInput(config)
	mealUnit, _ := money.Parse("350.00")
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "meal_allowance_cash",
		Amount:   mealUnit,
		Quantity: 20,
	})

	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate cash meal allowance: %v", err)
	}
	assertMoney(t, "cash gross", result.GrossTotal, "40030.00")
	assertMoney(t, "raw SGK base", result.Bases.SGKRaw, "36870.00")
	assertMoney(t, "income tax gross", result.Bases.IncomeTaxGross, "34030.00")
	assertMoney(t, "income tax base", result.Bases.IncomeTaxBase, "28499.50")
	assertMoney(t, "stamp tax gross", result.Bases.StampTaxGross, "34030.00")
	assertMoney(t, "stamp tax base", result.Bases.StampTaxBase, "1000.00")
	assertMoney(t, "net pay", result.NetPay, "34428.31")

	meal := findEarningLine(t, result, "meal_allowance_cash")
	assertMoney(t, "meal total", meal.TotalAmount, "7000.00")
	assertMoney(t, "meal cash", meal.CashPayableAmount, "7000.00")
	assertMoney(t, "meal SGK base", meal.SGKBaseAmount, "3840.00")
	assertMoney(t, "meal SGK exempt", meal.SGKExemptAmount, "3160.00")
	assertMoney(t, "meal income base", meal.IncomeTaxBaseAmount, "1000.00")
	assertMoney(t, "meal income exempt", meal.IncomeTaxExemptAmount, "6000.00")
	assertMoney(t, "meal stamp base", meal.StampTaxBaseAmount, "1000.00")
	assertMoney(t, "meal stamp exempt", meal.StampTaxExemptAmount, "6000.00")
	if meal.QuantityUnit != rules.EarningQuantityUnitWorkedDay || !meal.CashPayable || len(meal.SourceIDs) != 3 {
		t.Fatalf("unexpected meal contract/provenance: %#v", meal)
	}
}

func TestCashMealAllowanceBelowLimitsOnlyIncreasesCashAndEmployerCost(t *testing.T) {
	config := loadEarningCatalogConfig(t)
	input := earningCatalogInput(config)
	mealUnit, _ := money.Parse("150.00")
	input.Earnings = append(input.Earnings, domain.Earning{Code: "meal_allowance_cash", Amount: mealUnit, Quantity: 20})

	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate exempt meal allowance: %v", err)
	}
	assertMoney(t, "cash gross", result.GrossTotal, "36030.00")
	assertMoney(t, "raw SGK base", result.Bases.SGKRaw, "33030.00")
	assertMoney(t, "income tax gross", result.Bases.IncomeTaxGross, "33030.00")
	assertMoney(t, "net pay", result.NetPay, "31075.50")
	meal := findEarningLine(t, result, "meal_allowance_cash")
	assertMoney(t, "meal SGK exempt", meal.SGKExemptAmount, "3000.00")
	assertMoney(t, "meal income exempt", meal.IncomeTaxExemptAmount, "3000.00")
}

func TestInKindMealAndTransportDoNotIncreaseCashNetOrTaxBases(t *testing.T) {
	config := loadEarningCatalogConfig(t)
	input := earningCatalogInput(config)
	mealUnit, _ := money.Parse("250.00")
	transportUnit, _ := money.Parse("100.00")
	input.Earnings = append(input.Earnings,
		domain.Earning{Code: "meal_benefit_in_kind", Amount: mealUnit, Quantity: 20},
		domain.Earning{Code: "transport_service_in_kind", Amount: transportUnit, Quantity: 20},
	)

	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate in-kind benefits: %v", err)
	}
	assertMoney(t, "cash gross", result.GrossTotal, "33030.00")
	assertMoney(t, "raw SGK base", result.Bases.SGKRaw, "33030.00")
	assertMoney(t, "income tax gross", result.Bases.IncomeTaxGross, "33030.00")
	assertMoney(t, "net pay", result.NetPay, "28075.50")
	assertMoney(t, "employer cost", result.EmployerCosts[len(result.EmployerCosts)-1].Amount, "47874.63")
	for _, code := range []string{"meal_benefit_in_kind", "transport_service_in_kind"} {
		line := findEarningLine(t, result, code)
		if line.CashPayable {
			t.Fatalf("%s unexpectedly marked cash payable", code)
		}
		assertMoney(t, code+" cash amount", line.CashPayableAmount, "0.00")
		assertMoney(t, code+" SGK base", line.SGKBaseAmount, "0.00")
		assertMoney(t, code+" income base", line.IncomeTaxBaseAmount, "0.00")
		assertMoney(t, code+" stamp base", line.StampTaxBaseAmount, "0.00")
	}
}

func TestOvertimeAndCashTransportAreFullyIncluded(t *testing.T) {
	config := loadEarningCatalogConfig(t)
	input := earningCatalogInput(config)
	overtimeUnit, _ := money.Parse("200.00")
	transportUnit, _ := money.Parse("100.00")
	input.Earnings = append(input.Earnings,
		domain.Earning{Code: "overtime_pay", Amount: overtimeUnit, Quantity: 10},
		domain.Earning{Code: "transport_allowance_cash", Amount: transportUnit, Quantity: 20},
	)

	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate overtime and cash transport: %v", err)
	}
	assertMoney(t, "cash gross", result.GrossTotal, "37030.00")
	assertMoney(t, "raw SGK base", result.Bases.SGKRaw, "37030.00")
	assertMoney(t, "income tax gross", result.Bases.IncomeTaxGross, "37030.00")
	assertMoney(t, "stamp tax gross", result.Bases.StampTaxGross, "37030.00")
	if findEarningLine(t, result, "overtime_pay").QuantityUnit != rules.EarningQuantityUnitHour {
		t.Fatal("overtime quantity unit must be hour")
	}
}

func TestWorkedDayEarningCannotExceedEmployeeDays(t *testing.T) {
	config := loadEarningCatalogConfig(t)
	input := earningCatalogInput(config)
	mealUnit, _ := money.Parse("150.00")
	input.Earnings = append(input.Earnings, domain.Earning{Code: "meal_allowance_cash", Amount: mealUnit, Quantity: 31})

	_, err := New(config).Calculate(context.Background(), input)
	assertValidationIssue(t, err, "invalid_range", "earnings[1].quantity")
}

func loadEarningCatalogConfig(t *testing.T) rules.Config {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.04.json"))
	if err != nil {
		t.Fatalf("load earning catalog config: %v", err)
	}
	return config
}

func earningCatalogInput(config rules.Config) domain.CalculationInput {
	input := calculationInput("2026-07", "2026-07-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = config.RuleSetVersion
	return input
}

func findEarningLine(t *testing.T, result domain.CalculationResult, code string) domain.EarningLineItem {
	t.Helper()
	for _, line := range result.Earnings {
		if line.Code == code {
			return line
		}
	}
	t.Fatalf("earning line %s not found: %#v", code, result.Earnings)
	return domain.EarningLineItem{}
}
