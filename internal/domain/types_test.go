package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestCalculationInputTracksExplicitZeroValueFields(t *testing.T) {
	payload := `{
		"company":{"manufacturing":false},
		"employee":{"retired_or_sgdp":false},
		"earnings":[{"amount":"0.00"}],
		"prior_state":{
			"as_of_period":"",
			"cumulative_income_tax_base_before_period":"0.00",
			"cumulative_minimum_wage_tax_base_before_period":"0.00"
		}
	}`

	var input CalculationInput
	if err := json.Unmarshal([]byte(payload), &input); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if missing := input.MissingRequiredJSONFields(); len(missing) != 0 {
		t.Fatalf("explicit zero values reported missing: %v", missing)
	}
}

func TestCalculationInputReportsOmittedZeroValueFields(t *testing.T) {
	var input CalculationInput
	if err := json.Unmarshal([]byte(`{"earnings":[{}]}`), &input); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	want := []string{
		"company.manufacturing",
		"employee.retired_or_sgdp",
		"earnings[0].amount",
		"prior_state.as_of_period",
		"prior_state.cumulative_income_tax_base_before_period",
		"prior_state.cumulative_minimum_wage_tax_base_before_period",
	}
	if got := input.MissingRequiredJSONFields(); !reflect.DeepEqual(got, want) {
		t.Fatalf("missing fields: got %v, want %v", got, want)
	}
}

func TestCalculationInputStillRejectsUnknownFields(t *testing.T) {
	var input CalculationInput
	err := json.Unmarshal([]byte(`{"unknown":true}`), &input)
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("got error %v, want unknown field error", err)
	}
}

func TestCalculationInputDecodesEarningSegmentsStrictly(t *testing.T) {
	payload := `{
		"company":{"manufacturing":false},
		"employee":{"retired_or_sgdp":false},
		"earnings":[{
			"amount":"350.00",
			"segments":[{"valid_from":"2026-04-01","valid_to":"2026-04-16","quantity":10}]
		}],
		"prior_state":{
			"as_of_period":"",
			"cumulative_income_tax_base_before_period":"0.00",
			"cumulative_minimum_wage_tax_base_before_period":"0.00"
		}
	}`
	var input CalculationInput
	if err := json.Unmarshal([]byte(payload), &input); err != nil {
		t.Fatalf("unmarshal segments: %v", err)
	}
	if len(input.Earnings) != 1 || len(input.Earnings[0].Segments) != 1 || input.Earnings[0].Segments[0].Quantity != 10 {
		t.Fatalf("unexpected segments: %#v", input.Earnings)
	}

	unknown := strings.Replace(payload, `"quantity":10`, `"quantity":10,"unknown":true`, 1)
	if err := json.Unmarshal([]byte(unknown), &input); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("got error %v, want nested unknown field error", err)
	}
}

func TestCalculationInputDecodesResearchIncentiveAmountsStrictly(t *testing.T) {
	payload := `{
		"company":{"manufacturing":false},
		"employee":{"retired_or_sgdp":false},
		"earnings":[{"amount":"100000.00"}],
		"incentives":[{"code":"sgk_5746_15746","eligibility_confirmed":true,"eligible_premium_base":"50000.00"}],
		"wage_tax_incentives":[{"code":"rd_5746","eligibility_confirmed":true,"eligible_gross_amount":"100000.00"}],
		"prior_state":{
			"as_of_period":"",
			"cumulative_income_tax_base_before_period":"0.00",
			"cumulative_minimum_wage_tax_base_before_period":"0.00"
		}
	}`
	var input CalculationInput
	if err := json.Unmarshal([]byte(payload), &input); err != nil {
		t.Fatalf("unmarshal research incentives: %v", err)
	}
	if len(input.Incentives) != 1 || input.Incentives[0].EligiblePremiumBase.String() != "50000.00" {
		t.Fatalf("unexpected SGK incentive: %#v", input.Incentives)
	}
	if len(input.WageTaxIncentives) != 1 || input.WageTaxIncentives[0].EligibleGrossAmount.String() != "100000.00" {
		t.Fatalf("unexpected wage-tax incentive: %#v", input.WageTaxIncentives)
	}

	unknown := strings.Replace(payload, `"eligible_gross_amount":"100000.00"`, `"eligible_gross_amount":"100000.00","unknown":true`, 1)
	if err := json.Unmarshal([]byte(unknown), &input); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("got error %v, want nested unknown field error", err)
	}
}

func TestCalculationInputTracksInsuranceDeductionStateAndPremiumStrictly(t *testing.T) {
	payload := `{
		"company":{"manufacturing":false},
		"employee":{"retired_or_sgdp":false},
		"earnings":[{"amount":"100000.00"}],
		"income_tax_deductions":[{"code":"employee_private_health_insurance","eligibility_confirmed":true,"premium_amount":"10000.00"}],
		"prior_state":{
			"as_of_period":"",
			"cumulative_income_tax_base_before_period":"0.00",
			"cumulative_minimum_wage_tax_base_before_period":"0.00",
			"cumulative_insurance_pension_deduction_before_period":"0.00"
		}
	}`
	var input CalculationInput
	if err := json.Unmarshal([]byte(payload), &input); err != nil {
		t.Fatalf("unmarshal insurance deduction: %v", err)
	}
	if !input.HasExplicitInsurancePensionDeductionState() {
		t.Fatal("expected explicit insurance/BES annual state")
	}
	if len(input.IncomeTaxDeductions) != 1 || input.IncomeTaxDeductions[0].PremiumAmount.String() != "10000.00" {
		t.Fatalf("unexpected income-tax deductions: %#v", input.IncomeTaxDeductions)
	}

	omitted := strings.Replace(payload, ",\n\t\t\t\"cumulative_insurance_pension_deduction_before_period\":\"0.00\"", "", 1)
	if err := json.Unmarshal([]byte(omitted), &input); err != nil {
		t.Fatalf("unmarshal omitted state: %v", err)
	}
	if input.HasExplicitInsurancePensionDeductionState() {
		t.Fatal("expected omitted insurance/BES annual state to remain distinguishable")
	}

	unknown := strings.Replace(payload, `"premium_amount":"10000.00"`, `"premium_amount":"10000.00","unknown":true`, 1)
	if err := json.Unmarshal([]byte(unknown), &input); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("got error %v, want nested unknown field error", err)
	}
}

func TestClaimFactValueJSONTypes(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		kind  ClaimFactKind
		want  string
	}{
		{name: "boolean true", input: "true", kind: ClaimFactBoolean, want: "true"},
		{name: "boolean false", input: "false", kind: ClaimFactBoolean, want: "false"},
		{name: "enum", input: `"eligible"`, kind: ClaimFactEnum, want: `"eligible"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			var value ClaimFactValue
			if err := json.Unmarshal([]byte(test.input), &value); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if value.Kind() != test.kind {
				t.Fatalf("kind: got %q, want %q", value.Kind(), test.kind)
			}
			encoded, err := json.Marshal(value)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(encoded) != test.want {
				t.Fatalf("encoded: got %s, want %s", encoded, test.want)
			}
		})
	}
}

func TestClaimFactValueRejectsUnboundedJSONTypes(t *testing.T) {
	for _, input := range []string{"null", "1", "1.5", `{}`, `[]`} {
		var value ClaimFactValue
		if err := json.Unmarshal([]byte(input), &value); err == nil {
			t.Errorf("expected %s to be rejected", input)
		}
	}
}
