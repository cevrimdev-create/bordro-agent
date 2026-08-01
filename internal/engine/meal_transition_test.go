package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestCashMealUses2026DatedSGKExemptionOutsideTransitionMonth(t *testing.T) {
	config := loadMealTransitionConfig(t)
	tests := []struct {
		name          string
		period        string
		paymentDate   string
		wantSGKBase   string
		wantSGKExempt string
		wantNet       string
	}{
		{name: "before law change", period: "2026-01", paymentDate: "2026-01-31", wantSGKBase: "3840.00", wantSGKExempt: "3160.00", wantNet: "34428.31"},
		{name: "after law change", period: "2026-05", paymentDate: "2026-05-31", wantSGKBase: "1000.00", wantSGKExempt: "6000.00", wantNet: "34790.41"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := mealTransitionInput(config, test.period, test.paymentDate)
			input.Earnings = append(input.Earnings, cashMealEarning(nil))

			result, err := New(config).Calculate(context.Background(), input)
			if err != nil {
				t.Fatalf("calculate cash meal: %v", err)
			}
			meal := findEarningLine(t, result, "meal_allowance_cash")
			assertMoney(t, "meal SGK base", meal.SGKBaseAmount, test.wantSGKBase)
			assertMoney(t, "meal SGK exempt", meal.SGKExemptAmount, test.wantSGKExempt)
			assertMoney(t, "net pay", result.NetPay, test.wantNet)
			if len(meal.Segments) != 0 {
				t.Fatalf("non-transition month unexpectedly returned segments: %#v", meal.Segments)
			}
		})
	}
}

func TestCashMealSplitsApril2026AcrossDatedSGKExemptions(t *testing.T) {
	config := loadMealTransitionConfig(t)
	input := mealTransitionInput(config, "2026-04", "2026-04-30")
	input.Earnings = append(input.Earnings, cashMealEarning([]domain.EarningSegment{
		{ValidFrom: "2026-04-01", ValidTo: "2026-04-16", Quantity: 10},
		{ValidFrom: "2026-04-17", ValidTo: "2026-04-30", Quantity: 10},
	}))

	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate April transition: %v", err)
	}
	meal := findEarningLine(t, result, "meal_allowance_cash")
	assertMoney(t, "meal SGK base", meal.SGKBaseAmount, "2420.00")
	assertMoney(t, "meal SGK exempt", meal.SGKExemptAmount, "4580.00")
	assertMoney(t, "raw SGK base", result.Bases.SGKRaw, "35450.00")
	assertMoney(t, "meal income base", meal.IncomeTaxBaseAmount, "1000.00")
	assertMoney(t, "meal stamp base", meal.StampTaxBaseAmount, "1000.00")
	assertMoney(t, "net pay", result.NetPay, "34609.36")
	if len(meal.Segments) != 2 {
		t.Fatalf("unexpected segment breakdown: %#v", meal.Segments)
	}
	assertMoney(t, "first segment SGK base", meal.Segments[0].SGKBaseAmount, "1920.00")
	assertMoney(t, "first segment SGK exempt", meal.Segments[0].SGKExemptAmount, "1580.00")
	assertMoney(t, "second segment SGK base", meal.Segments[1].SGKBaseAmount, "500.00")
	assertMoney(t, "second segment SGK exempt", meal.Segments[1].SGKExemptAmount, "3000.00")
}

func TestMealCardUsesSameDatedSGKLimitWithoutIncreasingCashGross(t *testing.T) {
	config := loadMealTransitionConfig(t)
	input := mealTransitionInput(config, "2026-05", "2026-05-31")
	mealUnit, _ := money.Parse("350.00")
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "meal_card_in_kind",
		Amount:   mealUnit,
		Quantity: 20,
		Facts: map[string]domain.ClaimFactValue{
			"workplace_meal_not_provided": domain.BooleanClaimFact(true),
			"food_use_restricted":         domain.BooleanClaimFact(true),
			"expense_documented":          domain.BooleanClaimFact(true),
		},
	})

	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate meal card: %v", err)
	}
	meal := findEarningLine(t, result, "meal_card_in_kind")
	if meal.CashPayable {
		t.Fatal("meal card must not increase cash gross")
	}
	assertMoney(t, "cash gross", result.GrossTotal, "33030.00")
	assertMoney(t, "meal card total", meal.TotalAmount, "7000.00")
	assertMoney(t, "meal card cash", meal.CashPayableAmount, "0.00")
	assertMoney(t, "meal card SGK base", meal.SGKBaseAmount, "1000.00")
	assertMoney(t, "meal card SGK exempt", meal.SGKExemptAmount, "6000.00")
	assertMoney(t, "meal card income base", meal.IncomeTaxBaseAmount, "1000.00")
	assertMoney(t, "net pay", result.NetPay, "27790.41")
}

func TestWorkplaceMealRequiresVerifiedServiceFactAndRemainsFullyExempt(t *testing.T) {
	config := loadMealTransitionConfig(t)
	input := mealTransitionInput(config, "2026-05", "2026-05-31")
	mealUnit, _ := money.Parse("500.00")
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "meal_benefit_in_kind",
		Amount:   mealUnit,
		Quantity: 20,
	})

	_, err := New(config).Calculate(context.Background(), input)
	assertValidationIssue(t, err, "missing_earning_fact", "earnings[1].facts.workplace_or_annex_meal_service_provided")

	input.Earnings[1].Facts = map[string]domain.ClaimFactValue{
		"workplace_or_annex_meal_service_provided": domain.BooleanClaimFact(true),
	}
	result, err := New(config).Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate workplace meal: %v", err)
	}
	meal := findEarningLine(t, result, "meal_benefit_in_kind")
	assertMoney(t, "workplace meal total", meal.TotalAmount, "10000.00")
	assertMoney(t, "workplace meal SGK base", meal.SGKBaseAmount, "0.00")
	assertMoney(t, "workplace meal income base", meal.IncomeTaxBaseAmount, "0.00")
	assertMoney(t, "workplace meal stamp base", meal.StampTaxBaseAmount, "0.00")
	assertMoney(t, "cash gross", result.GrossTotal, "33030.00")
	assertMoney(t, "net pay", result.NetPay, "28075.50")
	assertMoney(t, "employer cost", result.EmployerCosts[len(result.EmployerCosts)-1].Amount, "50874.63")
}

func TestAprilDatedEarningSegmentValidation(t *testing.T) {
	config := loadMealTransitionConfig(t)
	tests := []struct {
		name      string
		earning   domain.Earning
		wantCode  string
		wantField string
	}{
		{
			name:      "missing segments",
			earning:   cashMealEarning(nil),
			wantCode:  "earning_segments_required",
			wantField: "earnings[1].segments",
		},
		{
			name: "segment crosses rule boundary",
			earning: cashMealEarning([]domain.EarningSegment{
				{ValidFrom: "2026-04-01", ValidTo: "2026-04-30", Quantity: 20},
			}),
			wantCode:  "earning_segment_crosses_rule_boundary",
			wantField: "earnings[1].segments[0]",
		},
		{
			name: "quantity mismatch",
			earning: cashMealEarning([]domain.EarningSegment{
				{ValidFrom: "2026-04-01", ValidTo: "2026-04-16", Quantity: 10},
				{ValidFrom: "2026-04-17", ValidTo: "2026-04-30", Quantity: 9},
			}),
			wantCode:  "earning_segment_quantity_mismatch",
			wantField: "earnings[1].segments",
		},
		{
			name: "overlap",
			earning: cashMealEarning([]domain.EarningSegment{
				{ValidFrom: "2026-04-01", ValidTo: "2026-04-16", Quantity: 10},
				{ValidFrom: "2026-04-16", ValidTo: "2026-04-30", Quantity: 10},
			}),
			wantCode:  "overlapping_earning_segments",
			wantField: "earnings[1].segments[1].valid_from",
		},
		{
			name: "outside payroll month",
			earning: cashMealEarning([]domain.EarningSegment{
				{ValidFrom: "2026-03-31", ValidTo: "2026-04-16", Quantity: 10},
				{ValidFrom: "2026-04-17", ValidTo: "2026-04-30", Quantity: 10},
			}),
			wantCode:  "earning_segment_period_mismatch",
			wantField: "earnings[1].segments[0]",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := mealTransitionInput(config, "2026-04", "2026-04-30")
			input.Earnings = append(input.Earnings, test.earning)
			_, err := New(config).Calculate(context.Background(), input)
			assertValidationIssue(t, err, test.wantCode, test.wantField)
		})
	}
}

func TestEarningSegmentsRejectNonWorkedDayEarning(t *testing.T) {
	config := loadMealTransitionConfig(t)
	input := mealTransitionInput(config, "2026-05", "2026-05-31")
	input.Earnings[0].Segments = []domain.EarningSegment{
		{ValidFrom: "2026-05-01", ValidTo: "2026-05-31", Quantity: 1},
	}
	_, err := New(config).Calculate(context.Background(), input)
	assertValidationIssue(t, err, "earning_segments_not_supported", "earnings[0].segments")
}

func loadMealTransitionConfig(t *testing.T) rules.Config {
	t.Helper()
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.06.json"))
	if err != nil {
		t.Fatalf("load meal transition config: %v", err)
	}
	return config
}

func mealTransitionInput(config rules.Config, period, paymentDate string) domain.CalculationInput {
	input := calculationInput(period, paymentDate, 30, "33030.00", domain.PriorState{Year: 2026})
	input.RuleSetVersion = config.RuleSetVersion
	return input
}

func cashMealEarning(segments []domain.EarningSegment) domain.Earning {
	mealUnit, _ := money.Parse("350.00")
	return domain.Earning{
		Code:     "meal_allowance_cash",
		Amount:   mealUnit,
		Quantity: 20,
		Facts: map[string]domain.ClaimFactValue{
			"workplace_meal_not_provided": domain.BooleanClaimFact(true),
		},
		Segments: segments,
	}
}
