package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
)

type benchmarkSuite struct {
	SchemaVersion string              `json:"schema_version"`
	RetrievedAt   string              `json:"retrieved_at"`
	Methodology   string              `json:"methodology"`
	Cases         []benchmarkCase     `json:"cases"`
	Sequences     []benchmarkSequence `json:"sequences"`
}

type benchmarkCase struct {
	ID           string                  `json:"id"`
	Description  string                  `json:"description"`
	Input        domain.CalculationInput `json:"input"`
	Expected     map[string]string       `json:"expected"`
	Observations []benchmarkObservation  `json:"observations"`
}

type benchmarkSequence struct {
	ID            string                         `json:"id"`
	Description   string                         `json:"description"`
	InputTemplate domain.CalculationInput        `json:"input_template"`
	Steps         []benchmarkSequenceStep        `json:"steps"`
	Observations  []benchmarkSequenceObservation `json:"observations"`
}

type benchmarkSequenceStep struct {
	Period      string            `json:"period"`
	PaymentDate string            `json:"payment_date"`
	Expected    map[string]string `json:"expected"`
}

type benchmarkObservation struct {
	Source             string            `json:"source"`
	URL                string            `json:"url"`
	Notes              string            `json:"notes"`
	MaxDifferenceKurus int64             `json:"max_difference_kurus"`
	Fields             map[string]string `json:"fields"`
}

type benchmarkSequenceObservation struct {
	Source             string              `json:"source"`
	URL                string              `json:"url"`
	Notes              string              `json:"notes"`
	MaxDifferenceKurus int64               `json:"max_difference_kurus"`
	Fields             map[string][]string `json:"fields"`
}

func TestResearchBenchmarks2026(t *testing.T) {
	suite := loadBenchmarkSuite(t)
	if suite.SchemaVersion != "1" {
		t.Fatalf("benchmark schema version: got %q, want 1", suite.SchemaVersion)
	}
	if suite.RetrievedAt == "" || suite.Methodology == "" {
		t.Fatal("benchmark fixture must record retrieval date and methodology")
	}

	calculator := testCalculator(t)
	for _, benchmark := range suite.Cases {
		benchmark := benchmark
		t.Run(benchmark.ID, func(t *testing.T) {
			result, err := calculator.Calculate(context.Background(), benchmark.Input)
			if err != nil {
				t.Fatalf("calculate %s: %v", benchmark.Description, err)
			}
			assertBenchmarkFields(t, result, benchmark.Expected, 0, "engine")
			for _, observation := range benchmark.Observations {
				if observation.Source == "" || observation.URL == "" {
					t.Errorf("benchmark observation must include source and URL")
				}
				assertBenchmarkFields(t, result, observation.Fields, observation.MaxDifferenceKurus, observation.Source)
			}
		})
	}

	for _, sequence := range suite.Sequences {
		sequence := sequence
		t.Run(sequence.ID, func(t *testing.T) {
			if len(sequence.Steps) == 0 {
				t.Fatal("sequence must contain at least one step")
			}

			priorState := sequence.InputTemplate.PriorState
			results := make([]domain.CalculationResult, 0, len(sequence.Steps))
			for index, step := range sequence.Steps {
				input := sequence.InputTemplate
				input.Period = step.Period
				input.PaymentDate = step.PaymentDate
				input.PriorState = priorState

				result, err := calculator.Calculate(context.Background(), input)
				if err != nil {
					t.Fatalf("calculate step %d (%s): %v", index+1, step.Period, err)
				}
				assertBenchmarkFields(t, result, step.Expected, 0, fmt.Sprintf("engine step %d", index+1))
				results = append(results, result)
				priorState = result.NextState
			}

			for _, observation := range sequence.Observations {
				if observation.Source == "" || observation.URL == "" {
					t.Errorf("benchmark sequence observation must include source and URL")
				}
				for field, values := range observation.Fields {
					if len(values) != len(results) {
						t.Errorf("%s %s: got %d values, want %d", observation.Source, field, len(values), len(results))
						continue
					}
					for index, expected := range values {
						assertBenchmarkField(t, results[index], field, expected, observation.MaxDifferenceKurus, fmt.Sprintf("%s step %d", observation.Source, index+1))
					}
				}
			}
		})
	}
}

func loadBenchmarkSuite(t *testing.T) benchmarkSuite {
	t.Helper()
	path := filepath.Join("testdata", "benchmarks_2026.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read benchmark fixture %q: %v", path, err)
	}

	var suite benchmarkSuite
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&suite); err != nil {
		t.Fatalf("decode benchmark fixture %q: %v", path, err)
	}
	return suite
}

func assertBenchmarkFields(t *testing.T, result domain.CalculationResult, fields map[string]string, maxDifferenceKurus int64, source string) {
	t.Helper()
	if maxDifferenceKurus < 0 {
		t.Fatalf("%s: max_difference_kurus cannot be negative", source)
	}
	for field, expected := range fields {
		assertBenchmarkField(t, result, field, expected, maxDifferenceKurus, source)
	}
}

func assertBenchmarkField(t *testing.T, result domain.CalculationResult, field, expected string, maxDifferenceKurus int64, source string) {
	t.Helper()
	expectedAmount, err := money.Parse(expected)
	if err != nil {
		t.Fatalf("%s %s: invalid expected amount %q: %v", source, field, expected, err)
	}
	actual, err := benchmarkField(result, field)
	if err != nil {
		t.Fatalf("%s %s: %v", source, field, err)
	}
	difference := actual - expectedAmount
	if difference < 0 {
		difference = -difference
	}
	if difference > money.Money(maxDifferenceKurus) {
		t.Errorf("%s %s: got %s, want %s (allowed difference %d kuruş)", source, field, actual.String(), expectedAmount.String(), maxDifferenceKurus)
	}
}

func benchmarkField(result domain.CalculationResult, field string) (money.Money, error) {
	switch field {
	case "gross_total":
		return result.GrossTotal, nil
	case "net_pay":
		return result.NetPay, nil
	case "bases.sgk_raw":
		return result.Bases.SGKRaw, nil
	case "bases.sgk":
		return result.Bases.SGK, nil
	case "bases.employee_social_contributions":
		return result.Bases.EmployeeSocialContributions, nil
	case "bases.income_tax_gross":
		return result.Bases.IncomeTaxGross, nil
	case "bases.income_tax_base":
		return result.Bases.IncomeTaxBase, nil
	case "bases.income_tax_before_exemption":
		return result.Bases.IncomeTaxBeforeExemption, nil
	case "bases.income_tax_exemption":
		return result.Bases.IncomeTaxExemption, nil
	case "bases.income_tax":
		return result.Bases.IncomeTax, nil
	case "bases.stamp_tax_gross":
		return result.Bases.StampTaxGross, nil
	case "bases.stamp_tax_exempt":
		return result.Bases.StampTaxExempt, nil
	case "bases.stamp_tax_base":
		return result.Bases.StampTaxBase, nil
	case "bases.stamp_tax":
		return result.Bases.StampTax, nil
	case "next_state.cumulative_income_tax_base_before_period":
		return result.NextState.CumulativeIncomeTaxBaseBeforePeriod, nil
	case "next_state.cumulative_minimum_wage_tax_base_before_period":
		return result.NextState.CumulativeMinimumWageTaxBaseBeforePeriod, nil
	}
	if strings.HasPrefix(field, "employer_supports.") {
		code := strings.TrimPrefix(field, "employer_supports.")
		for _, item := range result.EmployerSupports {
			if item.Code == code {
				return item.Amount, nil
			}
		}
		return 0, fmt.Errorf("line item %q not found", field)
	}

	for _, prefix := range []struct {
		name  string
		items []domain.LineItem
	}{
		{name: "employee_deductions.", items: result.EmployeeDeductions},
		{name: "employer_costs.", items: result.EmployerCosts},
		{name: "employer_incentives.", items: result.EmployerIncentives},
	} {
		if strings.HasPrefix(field, prefix.name) {
			code := strings.TrimPrefix(field, prefix.name)
			for _, item := range prefix.items {
				if item.Code == code {
					return item.Amount, nil
				}
			}
			return 0, fmt.Errorf("line item %q not found", field)
		}
	}

	return 0, fmt.Errorf("unknown benchmark field %q", field)
}
