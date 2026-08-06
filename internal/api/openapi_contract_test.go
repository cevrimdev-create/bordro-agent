package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenAPIContractIsValidJSONAndListsRoutes(t *testing.T) {
	path := filepath.Join("..", "..", "api", "openapi.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read OpenAPI contract: %v", err)
	}
	var document struct {
		OpenAPI string `json:"openapi"`
		Info    struct {
			Version string `json:"version"`
		} `json:"info"`
		Security   []map[string][]string      `json:"security"`
		Paths      map[string]json.RawMessage `json:"paths"`
		Components struct {
			Schemas         map[string]json.RawMessage `json:"schemas"`
			SecuritySchemes map[string]struct {
				Type   string `json:"type"`
				Scheme string `json:"scheme"`
			} `json:"securitySchemes"`
		} `json:"components"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatalf("decode OpenAPI contract: %v", err)
	}
	if document.OpenAPI != "3.1.0" || document.Info.Version != "0.18.0" {
		t.Fatalf("unexpected OpenAPI identity: version=%q api=%q", document.OpenAPI, document.Info.Version)
	}
	if len(document.Security) != 1 {
		t.Fatalf("expected global bearer security, got %#v", document.Security)
	}
	if _, exists := document.Security[0]["bearerAuth"]; !exists {
		t.Fatalf("global bearer security is missing: %#v", document.Security)
	}
	bearer, exists := document.Components.SecuritySchemes["bearerAuth"]
	if !exists || bearer.Type != "http" || bearer.Scheme != "bearer" {
		t.Fatalf("unexpected bearer security scheme: %#v", document.Components.SecuritySchemes)
	}
	var healthOperation struct {
		Get struct {
			Security []map[string][]string `json:"security"`
		} `json:"get"`
	}
	if err := json.Unmarshal(document.Paths["/healthz"], &healthOperation); err != nil {
		t.Fatalf("decode health operation: %v", err)
	}
	if healthOperation.Get.Security == nil || len(healthOperation.Get.Security) != 0 {
		t.Fatalf("health endpoint must explicitly disable authentication: %#v", healthOperation.Get.Security)
	}
	for _, route := range []string{"/healthz", "/v1/configs", "/v1/configs/activate", "/v1/capabilities", "/v1/configs/validate", "/v1/calculate", "/v1/calculate-with-config", "/v1/calculate-batch", "/v1/calculate-batch-with-config", "/v1/allocate-retroactive-sgk", "/v1/allocate-retroactive-sgk-with-config"} {
		if _, exists := document.Paths[route]; !exists {
			t.Errorf("OpenAPI contract is missing route %s", route)
		}
	}
	for _, schema := range []string{"RuntimeConfigMetadata", "RuntimeConfigsResponse", "ActivateConfigRequest", "ActivateConfigResponse", "CallerRuleConfig", "CallerConfigMetadata", "CallerConfigValidationResponse", "CallerConfigCalculationRequest", "CallerConfigBatchRequest", "CallerConfigRetroactiveSGKRequest", "CallerConfigCalculationResponse", "CallerConfigBatchResponse", "CallerConfigRetroactiveSGKResponse", "CalculationInput", "CalculationResult", "IncomeTaxDeductionClaim", "IncomeTaxDeductionLineItem", "IncomeTaxDeductionLimitsCapability", "IncomeTaxDeductionCapability", "EmployerBenefitClaim", "EmployerBenefitLineItem", "EmployerBenefitLimitsCapability", "EmployerBenefitCapability", "PostTaxDeductionClaim", "PostTaxDeductionLineItem", "PostTaxDeductionLimitsCapability", "PostTaxDeductionCapability", "TimekeepingInput", "TimekeepingDerivation", "TimekeepingPolicyCapability", "RetroactiveSGKAllocationInput", "RetroactiveSGKPeriodInput", "RetroactiveSGKAllocationResult", "RetroactiveSGKPeriodAllocation", "RetroactiveSGKPolicyCapability", "WageTaxIncentiveClaim", "WageTaxIncentiveLineItem", "WageTaxIncentiveCapability", "EarningSegment", "EarningLineItem", "EarningSegmentLineItem", "EarningCapability", "EarningBaseTreatmentCapability", "EarningBaseTreatmentPeriodCapability", "BatchCalculationInput", "BatchCalculationResult", "BatchCalculationTotals", "EmployerSupportReconciliationInput", "EmployerSupportReconciliationResult", "CapabilitiesResponse", "ErrorResponse"} {
		if _, exists := document.Components.Schemas[schema]; !exists {
			t.Errorf("OpenAPI contract is missing schema %s", schema)
		}
	}
	for schemaName, requiredProperties := range map[string][]string{
		"CallerConfigMetadata":              {"insurance_regime", "trust", "stored", "legal_approval_verified", "rule_set_sha256"},
		"CallerConfigCalculationRequest":    {"config", "calculation"},
		"CallerConfigBatchRequest":          {"config", "batch"},
		"CallerConfigRetroactiveSGKRequest": {"config", "allocation"},
		"Earning":                           {"facts", "segments"},
		"EarningLineItem":                   {"segments"},
		"EarningCapability":                 {"maximum_unit_amount", "required_claim_facts"},
		"EarningBaseTreatmentCapability":    {"periods"},
		"PriorState":                        {"cumulative_insurance_pension_deduction_before_period"},
		"CalculationInput":                  {"salary_input_mode", "income_tax_deductions", "employer_benefits", "post_tax_deductions", "timekeeping", "tax_deduction_allocation_priority", "wage_tax_incentives"},
		"Bases":                             {"income_tax_base_before_deductions", "income_tax_deductions", "employer_benefit_gross_up", "employer_benefit_settlement", "employer_pension_business_deduction"},
		"CalculationResult":                 {"salary_input_mode", "net_salary_target", "income_tax_deductions", "employer_benefits", "post_tax_deductions", "timekeeping", "net_pay_before_post_tax_deductions", "employer_tax_incentives"},
		"BatchCalculationTotals":            {"income_tax_deductions_total"},
		"CapabilitiesResponse":              {"insurance_regime", "salary_input_modes", "income_tax_deduction_limits", "income_tax_deductions", "employer_benefit_limits", "employer_benefits", "post_tax_deduction_limits", "post_tax_deductions", "timekeeping_policy", "retroactive_sgk_policy", "wage_tax_incentives"},
		"RetroactiveSGKAllocationInput":     {"payment_kind", "earning_period", "payment_period", "periods"},
		"RetroactiveSGKAllocationResult":    {"allocations", "allocated_amount", "unallocated_amount", "allocation_status"},
	} {
		var schema struct {
			Properties map[string]json.RawMessage `json:"properties"`
		}
		if err := json.Unmarshal(document.Components.Schemas[schemaName], &schema); err != nil {
			t.Fatalf("decode OpenAPI schema %s: %v", schemaName, err)
		}
		for _, property := range requiredProperties {
			if _, exists := schema.Properties[property]; !exists {
				t.Errorf("OpenAPI schema %s is missing property %s", schemaName, property)
			}
		}
	}

	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("decode OpenAPI reference tree: %v", err)
	}
	var checkReferences func(any)
	checkReferences = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			if reference, ok := typed["$ref"].(string); ok {
				const prefix = "#/components/schemas/"
				if len(reference) <= len(prefix) || reference[:len(prefix)] != prefix {
					t.Errorf("unsupported OpenAPI reference %q", reference)
				} else if _, exists := document.Components.Schemas[reference[len(prefix):]]; !exists {
					t.Errorf("OpenAPI reference %q points to a missing schema", reference)
				}
			}
			for _, child := range typed {
				checkReferences(child)
			}
		case []any:
			for _, child := range typed {
				checkReferences(child)
			}
		}
	}
	checkReferences(raw)
}
