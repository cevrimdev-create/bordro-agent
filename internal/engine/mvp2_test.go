package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestMultipleConfiguredEarningsAreAggregated(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-01", "2026-01-31", 30, "40000.00", domain.PriorState{Year: 2026})
	bonus, err := money.Parse("5000.00")
	if err != nil {
		t.Fatalf("parse bonus: %v", err)
	}
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "gross_bonus",
		Amount:   bonus,
		Quantity: 2,
	})

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertBenchmarkFields(t, result, map[string]string{
		"gross_total":                                         "50000.00",
		"bases.sgk_raw":                                       "50000.00",
		"bases.sgk":                                           "50000.00",
		"bases.income_tax_gross":                              "50000.00",
		"bases.income_tax_base":                               "42500.00",
		"bases.income_tax_before_exemption":                   "6375.00",
		"bases.income_tax_exemption":                          "4211.33",
		"bases.income_tax":                                    "2163.67",
		"bases.stamp_tax_base":                                "16970.00",
		"bases.stamp_tax":                                     "128.80",
		"employee_deductions.employee_sgk":                    "7000.00",
		"employee_deductions.employee_unemployment":           "500.00",
		"employee_deductions.income_tax":                      "2163.67",
		"employer_costs.total_employer_cost":                  "61875.00",
		"net_pay":                                             "40207.53",
		"next_state.cumulative_income_tax_base_before_period": "42500.00",
	}, 0, "multiple earnings")
}

func TestEarningTypeFlagsControlBases(t *testing.T) {
	configPath := filepath.Join("..", "..", "config", "tr-2026.01.json")
	config, err := rules.LoadFile(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	config.EarningTypes = append(config.EarningTypes, rules.EarningType{
		Code:          "taxable_non_sgk_allowance",
		Description:   "Test amaçlı SGK dışı vergiye tabi kazanç",
		SGKBase:       false,
		IncomeTaxBase: true,
		StampTaxBase:  true,
		EmployerCost:  true,
		RuleID:        "test.earning.taxable_non_sgk_allowance",
		SourceID:      "sgk-pek-2026",
	})
	calculator := New(config)

	allowance, err := money.Parse("10000.00")
	if err != nil {
		t.Fatalf("parse allowance: %v", err)
	}
	input := calculationInput("2026-01", "2026-01-31", 30, "40000.00", domain.PriorState{Year: 2026})
	input.Earnings = append(input.Earnings, domain.Earning{
		Code:     "taxable_non_sgk_allowance",
		Amount:   allowance,
		Quantity: 1,
	})

	result, err := calculator.Calculate(context.Background(), input)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertBenchmarkFields(t, result, map[string]string{
		"gross_total":                               "50000.00",
		"bases.sgk_raw":                             "40000.00",
		"bases.sgk":                                 "40000.00",
		"bases.employee_social_contributions":       "6000.00",
		"bases.income_tax_gross":                    "50000.00",
		"bases.income_tax_base":                     "44000.00",
		"bases.income_tax_before_exemption":         "6600.00",
		"bases.income_tax_exemption":                "4211.33",
		"bases.income_tax":                          "2388.67",
		"bases.stamp_tax_base":                      "16970.00",
		"bases.stamp_tax":                           "128.80",
		"employee_deductions.employee_sgk":          "5600.00",
		"employee_deductions.employee_unemployment": "400.00",
		"employee_deductions.income_tax":            "2388.67",
		"employer_costs.total_employer_cost":        "59500.00",
		"net_pay":                                   "41482.53",
	}, 0, "config earning flags")
}

func TestDayBasedCalculationMatrix(t *testing.T) {
	tests := []struct {
		name     string
		days     int
		gross    string
		expected map[string]string
	}{
		{
			name:  "one day minimum wage",
			days:  1,
			gross: "1101.00",
			expected: map[string]string{
				"gross_total":                                               "1101.00",
				"bases.sgk_raw":                                             "1101.00",
				"bases.sgk":                                                 "1101.00",
				"bases.employee_social_contributions":                       "165.15",
				"bases.income_tax_base":                                     "935.85",
				"bases.income_tax_before_exemption":                         "140.38",
				"bases.income_tax_exemption":                                "140.38",
				"bases.income_tax":                                          "0.00",
				"bases.stamp_tax_base":                                      "0.00",
				"bases.stamp_tax":                                           "0.00",
				"employer_costs.employer_long_term":                         "132.12",
				"employer_costs.employer_health":                            "82.58",
				"employer_costs.employer_short_term":                        "24.77",
				"employer_costs.employer_unemployment":                      "22.02",
				"employer_costs.total_employer_cost":                        "1362.49",
				"net_pay":                                                   "935.85",
				"next_state.cumulative_income_tax_base_before_period":       "935.85",
				"next_state.cumulative_minimum_wage_tax_base_before_period": "935.85",
			},
		},
		{
			name:  "fifteen days minimum wage",
			days:  15,
			gross: "16515.00",
			expected: map[string]string{
				"gross_total":                                               "16515.00",
				"bases.sgk_raw":                                             "16515.00",
				"bases.sgk":                                                 "16515.00",
				"bases.employee_social_contributions":                       "2477.25",
				"bases.income_tax_base":                                     "14037.75",
				"bases.income_tax_before_exemption":                         "2105.66",
				"bases.income_tax_exemption":                                "2105.66",
				"bases.income_tax":                                          "0.00",
				"bases.stamp_tax_base":                                      "0.00",
				"bases.stamp_tax":                                           "0.00",
				"employer_costs.employer_long_term":                         "1981.80",
				"employer_costs.employer_health":                            "1238.63",
				"employer_costs.employer_short_term":                        "371.59",
				"employer_costs.employer_unemployment":                      "330.30",
				"employer_costs.total_employer_cost":                        "20437.32",
				"net_pay":                                                   "14037.75",
				"next_state.cumulative_income_tax_base_before_period":       "14037.75",
				"next_state.cumulative_minimum_wage_tax_base_before_period": "14037.75",
			},
		},
	}

	calculator := testCalculator(t)
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			result, err := calculator.Calculate(context.Background(), calculationInput("2026-01", "2026-01-31", test.days, test.gross, domain.PriorState{Year: 2026}))
			if err != nil {
				t.Fatalf("calculate: %v", err)
			}
			assertBenchmarkFields(t, result, test.expected, 0, test.name)
		})
	}
}

func TestSGKMinimumLimitIsAppliedForLowGross(t *testing.T) {
	calculator := testCalculator(t)
	result, err := calculator.Calculate(context.Background(), calculationInput("2026-01", "2026-01-31", 30, "10000.00", domain.PriorState{Year: 2026}))
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertBenchmarkFields(t, result, map[string]string{
		"gross_total":                               "10000.00",
		"bases.sgk_raw":                             "10000.00",
		"bases.sgk":                                 "33030.00",
		"bases.employee_social_contributions":       "4954.50",
		"bases.income_tax_base":                     "5045.50",
		"bases.income_tax_before_exemption":         "756.83",
		"bases.income_tax_exemption":                "756.83",
		"bases.income_tax":                          "0.00",
		"bases.stamp_tax":                           "0.00",
		"employee_deductions.employee_sgk":          "4624.20",
		"employee_deductions.employee_unemployment": "330.30",
		"employer_costs.total_employer_cost":        "17844.63",
		"net_pay":                                   "5045.50",
	}, 0, "sgk minimum")
	if !hasWarning(result, "sgk_base_minimum_applied") {
		t.Fatal("expected sgk_base_minimum_applied warning")
	}
}

func TestIncomeTaxAt2026WageBracketBoundaries(t *testing.T) {
	tests := []struct {
		name       string
		gross      string
		sgkBase    string
		incomeBase string
		before     string
		incomeTax  string
	}{
		{name: "190 thousand", gross: "223529.41", sgkBase: "223529.41", incomeBase: "190000.00", before: "28500.00", incomeTax: "24288.67"},
		{name: "400 thousand", gross: "444590.50", sgkBase: "297270.00", incomeBase: "400000.00", before: "70500.00", incomeTax: "66288.67"},
		{name: "one point five million", gross: "1544590.50", sgkBase: "297270.00", incomeBase: "1500000.00", before: "367500.00", incomeTax: "363288.67"},
		{name: "five point three million", gross: "5344590.50", sgkBase: "297270.00", incomeBase: "5300000.00", before: "1697500.00", incomeTax: "1693288.67"},
	}

	calculator := testCalculator(t)
	for _, test := range tests {
		test := test
		t.Run(test.name, func(t *testing.T) {
			result, err := calculator.Calculate(context.Background(), calculationInput("2026-01", "2026-01-31", 30, test.gross, domain.PriorState{Year: 2026}))
			if err != nil {
				t.Fatalf("calculate: %v", err)
			}
			assertMoney(t, "sgk base", result.Bases.SGK, test.sgkBase)
			assertMoney(t, "income tax base", result.Bases.IncomeTaxBase, test.incomeBase)
			assertMoney(t, "income tax before exemption", result.Bases.IncomeTaxBeforeExemption, test.before)
			assertMoney(t, "income tax", result.Bases.IncomeTax, test.incomeTax)
		})
	}
}

func TestPriorStateRequiresMinimumWageCumulativeBase(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-02", "2026-02-28", 30, "50000.00", domain.PriorState{
		Year:       2026,
		AsOfPeriod: "2026-01",
	})
	_, err := calculator.Calculate(context.Background(), input)
	if err == nil {
		t.Fatal("expected validation error")
	}
	validation, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("unexpected error type: %T", err)
	}
	for _, issue := range validation.Issues {
		if issue.Code == "missing_required_fact" && issue.Field == "prior_state.cumulative_minimum_wage_tax_base_before_period" {
			return
		}
	}
	t.Fatalf("expected missing minimum wage state issue, got %#v", validation.Issues)
}

func TestEmploymentDatesMustBeOrdered(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-01", "2026-01-31", 30, "33030.00", domain.PriorState{Year: 2026})
	input.Employee.EmploymentStart = "2026-01-20"
	input.Employee.EmploymentEnd = "2026-01-10"

	_, err := calculator.Calculate(context.Background(), input)
	if err == nil {
		t.Fatal("expected validation error")
	}
	validation, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("unexpected error type: %T", err)
	}
	for _, issue := range validation.Issues {
		if issue.Code == "invalid_date_range" && issue.Field == "employee.employment_end" {
			return
		}
	}
	t.Fatalf("expected employment date range issue, got %#v", validation.Issues)
}
