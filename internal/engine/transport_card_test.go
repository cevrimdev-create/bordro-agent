package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestTransportCardWithin2026LimitIsNonCashAndBaseExempt(t *testing.T) {
	config := loadTransportCardConfig(t)
	input := earningCatalogInput(config)
	unitAmount, _ := money.Parse("158.00")
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "transport_card_in_kind",
		Amount:   unitAmount,
		Quantity: 20,
		Facts:    validTransportCardFacts(),
	})

	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate transport card: %v", err)
	}
	assertMoney(t, "cash gross", result.GrossTotal, "33030.00")
	assertMoney(t, "raw SGK base", result.Bases.SGKRaw, "33030.00")
	assertMoney(t, "income tax gross", result.Bases.IncomeTaxGross, "33030.00")
	assertMoney(t, "stamp tax gross", result.Bases.StampTaxGross, "33030.00")
	assertMoney(t, "net pay", result.NetPay, "28075.50")
	assertMoney(t, "employer cost", result.EmployerCosts[len(result.EmployerCosts)-1].Amount, "44034.63")

	transport := findEarningLine(t, result, "transport_card_in_kind")
	if transport.CashPayable || transport.QuantityUnit != rules.EarningQuantityUnitWorkedDay {
		t.Fatalf("unexpected transport card contract: %#v", transport)
	}
	assertMoney(t, "transport total", transport.TotalAmount, "3160.00")
	assertMoney(t, "transport cash", transport.CashPayableAmount, "0.00")
	assertMoney(t, "transport SGK base", transport.SGKBaseAmount, "0.00")
	assertMoney(t, "transport SGK exempt", transport.SGKExemptAmount, "3160.00")
	assertMoney(t, "transport income base", transport.IncomeTaxBaseAmount, "0.00")
	assertMoney(t, "transport income exempt", transport.IncomeTaxExemptAmount, "3160.00")
	assertMoney(t, "transport stamp base", transport.StampTaxBaseAmount, "0.00")
	assertMoney(t, "transport stamp exempt", transport.StampTaxExemptAmount, "3160.00")
	if len(transport.SourceIDs) != 4 {
		t.Fatalf("unexpected transport provenance: %#v", transport.SourceIDs)
	}
}

func TestTransportCardRejectsAmountAboveSupportedGrossUpBoundary(t *testing.T) {
	config := loadTransportCardConfig(t)
	input := earningCatalogInput(config)
	unitAmount, _ := money.Parse("158.01")
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "transport_card_in_kind",
		Amount:   unitAmount,
		Quantity: 20,
		Facts:    validTransportCardFacts(),
	})

	_, err := New(config).Calculate(context.Background(), input)
	assertValidationIssue(t, err, "earning_unit_amount_exceeds_limit", "earnings[1].amount")
}

func TestTransportCardRequiresVerifiedEarningFacts(t *testing.T) {
	config := loadTransportCardConfig(t)
	unitAmount, _ := money.Parse("100.00")

	tests := []struct {
		name      string
		facts     map[string]domain.ClaimFactValue
		wantCode  string
		wantField string
	}{
		{
			name: "missing",
			facts: map[string]domain.ClaimFactValue{
				"employer_transport_service_not_provided": domain.BooleanClaimFact(true),
				"public_transport_use_restricted":         domain.BooleanClaimFact(true),
				"amount_excludes_deductible_vat":          domain.BooleanClaimFact(true),
			},
			wantCode:  "missing_earning_fact",
			wantField: "earnings[1].facts.expense_documented",
		},
		{
			name:      "unsatisfied",
			facts:     validTransportCardFacts(),
			wantCode:  "earning_fact_not_satisfied",
			wantField: "earnings[1].facts.public_transport_use_restricted",
		},
		{
			name:      "unknown",
			facts:     validTransportCardFacts(),
			wantCode:  "unknown_earning_fact",
			wantField: "earnings[1].facts.document_number",
		},
		{
			name:      "invalid type",
			facts:     validTransportCardFacts(),
			wantCode:  "invalid_earning_fact_type",
			wantField: "earnings[1].facts.expense_documented",
		},
	}

	tests[1].facts["public_transport_use_restricted"] = domain.BooleanClaimFact(false)
	tests[2].facts["document_number"] = domain.EnumClaimFact("must-not-enter-engine")
	tests[3].facts["expense_documented"] = domain.EnumClaimFact("true")

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := earningCatalogInput(config)
			input.Earnings = append(input.Earnings, domain.Earning{
				Code:     "transport_card_in_kind",
				Amount:   unitAmount,
				Quantity: 20,
				Facts:    test.facts,
			})
			_, err := New(config).Calculate(context.Background(), input)
			assertValidationIssue(t, err, test.wantCode, test.wantField)
		})
	}
}

func TestSchema5CashMealRequiresWorkplaceMealFact(t *testing.T) {
	config := loadTransportCardConfig(t)
	input := earningCatalogInput(config)
	mealUnit, _ := money.Parse("150.00")
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "meal_allowance_cash",
		Amount:   mealUnit,
		Quantity: 20,
	})

	_, err := New(config).Calculate(context.Background(), input)
	assertValidationIssue(t, err, "missing_earning_fact", "earnings[1].facts.workplace_meal_not_provided")

	input.Earnings[1].Facts = map[string]domain.ClaimFactValue{
		"workplace_meal_not_provided": domain.BooleanClaimFact(true),
	}
	if _, err := New(config).Calculate(context.Background(), input); err != nil {
		t.Fatalf("calculate verified cash meal: %v", err)
	}
}

func loadTransportCardConfig(t *testing.T) rules.Config {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.05.json"))
	if err != nil {
		t.Fatalf("load transport card config: %v", err)
	}
	return config
}

func validTransportCardFacts() map[string]domain.ClaimFactValue {
	return map[string]domain.ClaimFactValue{
		"employer_transport_service_not_provided": domain.BooleanClaimFact(true),
		"public_transport_use_restricted":         domain.BooleanClaimFact(true),
		"expense_documented":                      domain.BooleanClaimFact(true),
		"amount_excludes_deductible_vat":          domain.BooleanClaimFact(true),
	}
}
