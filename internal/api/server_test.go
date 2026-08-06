package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/engine"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestCalculateEndpoint(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()

	salary, _ := money.Parse("33030.00")
	input := domain.CalculationInput{
		ProfileID:      "tr-private-4a",
		RuleSetVersion: "tr-2026.01",
		Period:         "2026-07",
		PaymentDate:    "2026-07-31",
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-api-test",
			InsuranceProfile: "4a",
			Days:             30,
			Hours:            225,
		},
		Earnings:   []domain.Earning{{Code: "base_salary", Amount: salary, Quantity: 1}},
		PriorState: domain.PriorState{Year: 2026},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.CalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.NetPay.String() != "28075.50" {
		t.Fatalf("net pay: got %s, want 28075.50", result.NetPay.String())
	}
	if len(result.RuleSetSHA256) != 64 || result.RuleSetSHA256 != config.ArtifactSHA256 {
		t.Fatalf("rule set digest: got %q, want %q", result.RuleSetSHA256, config.ArtifactSHA256)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected no-store cache header")
	}
}

func TestCalculateEndpointAcceptsNetSalaryMode(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	target, _ := money.Parse("28075.50")
	input := domain.CalculationInput{
		ProfileID:       "tr-private-4a",
		RuleSetVersion:  "tr-2026.01",
		SalaryInputMode: domain.SalaryInputModeNet,
		Period:          "2026-07",
		PaymentDate:     "2026-07-31",
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-net-api-test",
			InsuranceProfile: "4a",
			Days:             30,
			Hours:            225,
		},
		Earnings:   []domain.Earning{{Code: "base_salary", Amount: target, Quantity: 1}},
		PriorState: domain.PriorState{Year: 2026},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}

	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.CalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.SalaryInputMode != domain.SalaryInputModeNet || result.NetSalaryTarget == nil || result.NetSalaryTarget.String() != "28075.50" {
		t.Fatalf("unexpected net salary metadata: %#v", result)
	}
	if result.GrossTotal.String() != "33030.00" || result.NetPay.String() != "28075.50" {
		t.Fatalf("unexpected net salary result: gross=%s net=%s", result.GrossTotal.String(), result.NetPay.String())
	}
}

func TestCapabilitiesEndpointDescribesLoadedRuleSet(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	expectedTrue := true
	config.Incentives[0].RequiredClaimFacts = []rules.ClaimFactRequirement{
		{Code: "timely_declaration", Type: rules.ClaimFactTypeBoolean, ExpectedBoolean: &expectedTrue},
		{Code: "debt_status", Type: rules.ClaimFactTypeEnum, AllowedValues: []string{"clear", "restructured"}},
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.ProfileID != config.ProfileID || response.RuleSetVersion != config.RuleSetVersion {
		t.Fatalf("unexpected rule set identity: %#v", response)
	}
	if response.RuleSetSHA256 != config.ArtifactSHA256 || len(response.RuleSetSHA256) != 64 {
		t.Fatalf("unexpected rule set digest: %q", response.RuleSetSHA256)
	}
	if len(response.SalaryInputModes) != 2 || response.SalaryInputModes[0] != "gross" || response.SalaryInputModes[1] != "net" {
		t.Fatalf("unexpected salary input modes: %#v", response.SalaryInputModes)
	}
	if len(response.EarningTypes) != len(config.EarningTypes) || response.EarningTypes[0].Code != "base_salary" {
		t.Fatalf("unexpected earning capabilities: %#v", response.EarningTypes)
	}
	if len(response.Incentives) != len(config.Incentives) || response.Incentives[0].Rate == nil || *response.Incentives[0].Rate != "0.02" {
		t.Fatalf("unexpected incentive capabilities: %#v", response.Incentives)
	}
	if len(response.Incentives[0].AppliesTo) != 1 || response.Incentives[0].AppliesTo[0] != rules.EmployerComponentLongTerm {
		t.Fatalf("unexpected incentive targets: %#v", response.Incentives[0].AppliesTo)
	}
	if len(response.Incentives[0].RequiredClaimFacts) != 2 || response.Incentives[0].RequiredClaimFacts[0].ExpectedBoolean == nil || !*response.Incentives[0].RequiredClaimFacts[0].ExpectedBoolean {
		t.Fatalf("unexpected required claim facts: %#v", response.Incentives[0].RequiredClaimFacts)
	}
	if got := response.Incentives[0].RequiredClaimFacts[1].AllowedValues; len(got) != 2 || got[0] != "clear" {
		t.Fatalf("unexpected enum fact values: %#v", got)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected no-store cache header")
	}
}

func TestCapabilitiesDescribesRemainingBalanceCoverage(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.02.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var capability *incentiveCapability
	for index := range response.Incentives {
		if response.Incentives[index].Code == "sgk_06111" {
			capability = &response.Incentives[index]
			break
		}
	}
	if capability == nil {
		t.Fatal("sgk_06111 capability not found")
	}
	if capability.Kind != rules.IncentiveKindEmployerRemainingBalanceCoverage || capability.Rate != nil {
		t.Fatalf("unexpected remaining balance capability: %#v", capability)
	}
	if len(capability.AppliesTo) != 3 || len(capability.RequiredClaimFacts) != 11 {
		t.Fatalf("unexpected 06111 targets or facts: %#v", capability)
	}
	if capability.RuleID == "" || len(capability.SourceIDs) != 2 || capability.SourceIDs[1] != "sgk-circular-2011-45" {
		t.Fatalf("unexpected 06111 provenance: %#v", capability)
	}
}

func TestCapabilitiesDescribesMinimumWageSupport(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.EmployerSupports) != 1 {
		t.Fatalf("unexpected employer supports: %#v", response.EmployerSupports)
	}
	support := response.EmployerSupports[0]
	if support.Code != "minimum_wage_support_2026" || support.Unit != rules.EmployerSupportUnitEligiblePremiumDay || support.UnitAmount != "42.33" {
		t.Fatalf("unexpected support capability: %#v", support)
	}
	if len(support.RequiredClaimFacts) != 10 || len(support.SourceIDs) != 2 || support.SourceIDs[1] != "tbmm-law-7573" {
		t.Fatalf("unexpected support contract/provenance: %#v", support)
	}
}

func TestCapabilitiesDescribesResearchIncentives(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.07.json"))
	if err != nil {
		t.Fatalf("load research incentive config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(response.WageTaxIncentives) != 2 {
		t.Fatalf("unexpected wage-tax capabilities: %#v", response.WageTaxIncentives)
	}
	technopark := response.WageTaxIncentives[0]
	if technopark.Code != "technopark_4691" || technopark.IncomeTaxReliefRate == nil || *technopark.IncomeTaxReliefRate != "1" || technopark.GrossLimitMinimumWageMultiplier != 40 {
		t.Fatalf("unexpected 4691 capability: %#v", technopark)
	}
	rd := response.WageTaxIncentives[1]
	if rd.Code != "rd_5746" || rd.IncomeTaxReliefRateFact != "qualification_band" || rd.IncomeTaxReliefRates["other"] != "0.8" {
		t.Fatalf("unexpected 5746 capability: %#v", rd)
	}
	var sgk5746 *incentiveCapability
	for index := range response.Incentives {
		if response.Incentives[index].Code == "sgk_5746_15746" {
			sgk5746 = &response.Incentives[index]
			break
		}
	}
	if sgk5746 == nil || sgk5746.Kind != rules.IncentiveKindEmployerRemainingBalanceRateCoverage || sgk5746.Rate == nil || *sgk5746.Rate != "0.5" {
		t.Fatalf("unexpected SGK 5746 capability: %#v", sgk5746)
	}
}

func TestCapabilitiesDescribesIncomeTaxDeductions(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.08.json"))
	if err != nil {
		t.Fatalf("load income-tax deduction config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.IncomeTaxDeductionLimits == nil || response.IncomeTaxDeductionLimits.MonthlyGrossWageRate != "0.15" || response.IncomeTaxDeductionLimits.AnnualMinimumWageMultiplier != 12 {
		t.Fatalf("unexpected deduction limits: %#v", response.IncomeTaxDeductionLimits)
	}
	if len(response.IncomeTaxDeductions) != 3 {
		t.Fatalf("unexpected deduction capabilities: %#v", response.IncomeTaxDeductions)
	}
	if response.IncomeTaxDeductions[1].Code != "employee_life_insurance_savings" || response.IncomeTaxDeductions[1].EligibleRate != "0.5" {
		t.Fatalf("unexpected life-insurance capability: %#v", response.IncomeTaxDeductions[1])
	}
}

func TestCapabilitiesDescribesEmployerBenefits(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.09.json"))
	if err != nil {
		t.Fatalf("load employer-benefit config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.EmployerBenefitLimits == nil || response.EmployerBenefitLimits.SGKExemptionMinimumWageRate != "0.3" {
		t.Fatalf("unexpected employer-benefit limits: %#v", response.EmployerBenefitLimits)
	}
	if len(response.EmployerBenefitLimits.AllowedTaxAllocationPriorities) != 2 || len(response.EmployerBenefits) != 2 {
		t.Fatalf("unexpected employer-benefit capabilities: limits=%#v benefits=%#v", response.EmployerBenefitLimits, response.EmployerBenefits)
	}
	if response.EmployerBenefits[0].Code != "employer_private_health_insurance" || len(response.EmployerBenefits[0].RequiredClaimFacts) == 0 {
		t.Fatalf("unexpected private-health capability: %#v", response.EmployerBenefits[0])
	}
}

func TestCapabilitiesDescribesPostTaxDeductions(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.10.json"))
	if err != nil {
		t.Fatalf("load post-tax deduction config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.PostTaxDeductionLimits == nil || response.PostTaxDeductionLimits.OrdinaryGarnishmentMaximumNetRate != "0.25" {
		t.Fatalf("unexpected post-tax limits: %#v", response.PostTaxDeductionLimits)
	}
	if len(response.PostTaxDeductions) != 4 || response.PostTaxDeductions[0].Kind != rules.PostTaxDeductionKindAlimony {
		t.Fatalf("unexpected post-tax capabilities: %#v", response.PostTaxDeductions)
	}
}

func TestCapabilitiesDescribesTimekeepingPolicy(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.11.json"))
	if err != nil {
		t.Fatalf("load timekeeping config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	policy := response.TimekeepingPolicy
	if policy == nil || policy.SalaryMonthDays != 30 || policy.MonthlyNormalHours != 225 {
		t.Fatalf("unexpected timekeeping policy: %#v", policy)
	}
	if policy.OvertimePayMultiplier != "1.5" || policy.ExtraHoursPayMultiplier != "1.25" || policy.AnnualOvertimeMaximumMinutes != 16200 {
		t.Fatalf("unexpected timekeeping limits: %#v", policy)
	}
}

func TestCapabilitiesDescribesRetroactiveSGKPolicy(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load retroactive SGK config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	policy := response.RetroactiveSGKPolicy
	if policy == nil || !policy.WageUsesEarningPeriod || policy.NonWageFollowingMonths != 2 {
		t.Fatalf("unexpected retroactive SGK policy: %#v", policy)
	}
}

func TestAllocateRetroactiveSGKEndpoint(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load retroactive SGK config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	amount, _ := money.Parse("20000.00")
	existingBase, _ := money.Parse("250000.00")
	input := domain.RetroactiveSGKAllocationInput{
		ProfileID:            "tr-private-4a",
		RuleSetVersion:       "tr-2026.12",
		PaymentKind:          rules.RetroactivePaymentKindWage,
		Amount:               amount,
		EarningPeriod:        "2026-06",
		PaymentPeriod:        "2026-08",
		EligibilityConfirmed: true,
		Periods: []domain.RetroactiveSGKPeriodInput{{
			Period: "2026-06", PremiumDays: 30, ExistingSGKBase: existingBase,
		}},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/allocate-retroactive-sgk", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.RetroactiveSGKAllocationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.AllocatedAmount.String() != "20000.00" || result.UnallocatedAmount.String() != "0.00" || len(result.RuleTrace) != 1 {
		t.Fatalf("unexpected retroactive SGK response: %#v", result)
	}
}

func TestCapabilitiesDescribesSchema2EarningTreatments(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.04.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var meal *earningCapability
	for index := range response.EarningTypes {
		if response.EarningTypes[index].Code == "meal_allowance_cash" {
			meal = &response.EarningTypes[index]
			break
		}
	}
	if meal == nil {
		t.Fatal("meal_allowance_cash capability not found")
	}
	if meal.QuantityUnit != rules.EarningQuantityUnitWorkedDay || !meal.CashPayable || !meal.EmployerCost {
		t.Fatalf("unexpected meal capability: %#v", meal)
	}
	if meal.BaseTreatments.SGK.Kind != rules.EarningBaseTreatmentPerUnitExemption || meal.BaseTreatments.SGK.ExemptionPerUnit == nil || *meal.BaseTreatments.SGK.ExemptionPerUnit != "158.00" {
		t.Fatalf("unexpected meal SGK treatment: %#v", meal.BaseTreatments.SGK)
	}
	if meal.BaseTreatments.IncomeTax.ExemptionPerUnit == nil || *meal.BaseTreatments.IncomeTax.ExemptionPerUnit != "300.00" || len(meal.SourceIDs) != 3 {
		t.Fatalf("unexpected meal tax treatment/provenance: %#v", meal)
	}
}

func TestCapabilitiesDescribesTransportCardLimitAndFacts(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.05.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var transport *earningCapability
	for index := range response.EarningTypes {
		if response.EarningTypes[index].Code == "transport_card_in_kind" {
			transport = &response.EarningTypes[index]
			break
		}
	}
	if transport == nil {
		t.Fatal("transport_card_in_kind capability not found")
	}
	if transport.MaximumUnitAmount == nil || *transport.MaximumUnitAmount != "158.00" || transport.CashPayable {
		t.Fatalf("unexpected transport capability: %#v", transport)
	}
	if len(transport.RequiredClaimFacts) != 4 || transport.RequiredClaimFacts[0].ExpectedBoolean == nil || !*transport.RequiredClaimFacts[0].ExpectedBoolean {
		t.Fatalf("unexpected transport claim facts: %#v", transport.RequiredClaimFacts)
	}
}

func TestCapabilitiesDescribesDatedMealExemptions(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.06.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	var cashMeal, mealCard *earningCapability
	for index := range response.EarningTypes {
		switch response.EarningTypes[index].Code {
		case "meal_allowance_cash":
			cashMeal = &response.EarningTypes[index]
		case "meal_card_in_kind":
			mealCard = &response.EarningTypes[index]
		}
	}
	if cashMeal == nil || mealCard == nil {
		t.Fatalf("meal capabilities missing: cash=%#v card=%#v", cashMeal, mealCard)
	}
	sgk := cashMeal.BaseTreatments.SGK
	if sgk.Kind != rules.EarningBaseTreatmentDatedPerUnitExemption || sgk.ExemptionPerUnit != nil || len(sgk.Periods) != 2 {
		t.Fatalf("unexpected dated SGK capability: %#v", sgk)
	}
	if sgk.Periods[0].ValidTo != "2026-04-16" || sgk.Periods[0].ExemptionPerUnit != "158.00" || sgk.Periods[1].ValidFrom != "2026-04-17" || sgk.Periods[1].ExemptionPerUnit != "300.00" {
		t.Fatalf("unexpected SGK periods: %#v", sgk.Periods)
	}
	if mealCard.CashPayable || len(mealCard.RequiredClaimFacts) != 3 {
		t.Fatalf("unexpected meal card capability: %#v", mealCard)
	}
}

func TestCalculateEndpointAcceptsDatedEarningSegments(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.06.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	salary, _ := money.Parse("33030.00")
	mealAmount, _ := money.Parse("350.00")
	input := domain.CalculationInput{
		ProfileID:      config.ProfileID,
		RuleSetVersion: config.RuleSetVersion,
		Period:         "2026-04",
		PaymentDate:    "2026-04-30",
		Company:        domain.CompanyFacts{Manufacturing: false},
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-meal-transition-api-test",
			InsuranceProfile: "4a",
			Days:             30,
			Hours:            225,
			RetiredOrSGDP:    false,
		},
		Earnings: []domain.Earning{
			{Code: "base_salary", Amount: salary, Quantity: 1},
			{
				Code:     "meal_allowance_cash",
				Amount:   mealAmount,
				Quantity: 20,
				Facts: map[string]domain.ClaimFactValue{
					"workplace_meal_not_provided": domain.BooleanClaimFact(true),
				},
				Segments: []domain.EarningSegment{
					{ValidFrom: "2026-04-01", ValidTo: "2026-04-16", Quantity: 10},
					{ValidFrom: "2026-04-17", ValidTo: "2026-04-30", Quantity: 10},
				},
			},
		},
		PriorState: domain.PriorState{Year: 2026},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.CalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if len(result.Earnings) != 2 || len(result.Earnings[1].Segments) != 2 || result.Earnings[1].SGKExemptAmount.String() != "4580.00" {
		t.Fatalf("unexpected dated meal calculation: %#v", result.Earnings)
	}
}

func TestCalculateEndpointAcceptsVerifiedEarningFacts(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.05.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	salary, _ := money.Parse("33030.00")
	transportAmount, _ := money.Parse("158.00")
	input := domain.CalculationInput{
		ProfileID:      config.ProfileID,
		RuleSetVersion: config.RuleSetVersion,
		Period:         "2026-07",
		PaymentDate:    "2026-07-31",
		Company:        domain.CompanyFacts{Manufacturing: false},
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-transport-api-test",
			InsuranceProfile: "4a",
			Days:             30,
			Hours:            225,
			RetiredOrSGDP:    false,
		},
		Earnings: []domain.Earning{
			{Code: "base_salary", Amount: salary, Quantity: 1},
			{
				Code:     "transport_card_in_kind",
				Amount:   transportAmount,
				Quantity: 20,
				Facts: map[string]domain.ClaimFactValue{
					"employer_transport_service_not_provided": domain.BooleanClaimFact(true),
					"public_transport_use_restricted":         domain.BooleanClaimFact(true),
					"expense_documented":                      domain.BooleanClaimFact(true),
					"amount_excludes_deductible_vat":          domain.BooleanClaimFact(true),
				},
			},
		},
		PriorState: domain.PriorState{Year: 2026},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.CalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode result: %v", err)
	}
	if result.NetPay.String() != "28075.50" || len(result.Earnings) != 2 || result.Earnings[1].CashPayable {
		t.Fatalf("unexpected transport calculation: %#v", result)
	}
}

func TestHealthEndpointIncludesRuleSetIdentity(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d", recorder.Code, http.StatusOK)
	}
	var response map[string]string
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response["rule_set_sha256"] != config.ArtifactSHA256 {
		t.Fatalf("rule set digest: got %q, want %q", response["rule_set_sha256"], config.ArtifactSHA256)
	}
}

func TestCalculateEndpointRejectsNonJSON(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader([]byte(`{}`)))
	request.Header.Set("Content-Type", "text/plain")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status: got %d, want %d", recorder.Code, http.StatusUnsupportedMediaType)
	}
}

func TestCalculateEndpointRejectsOmittedExplicitFacts(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	body := []byte(`{
		"profile_id":"tr-private-4a",
		"rule_set_version":"tr-2026.01",
		"period":"2026-07",
		"payment_date":"2026-07-31",
		"company":{"sector":"other"},
		"employee":{"opaque_id":"employee-missing-facts","insurance_profile":"4a","days":30},
		"earnings":[{"code":"base_salary","quantity":1}],
		"prior_state":{"year":2026}
	}`)

	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusUnprocessableEntity, recorder.Body.String())
	}
	for _, field := range []string{
		"company.manufacturing",
		"employee.retired_or_sgdp",
		"earnings[0].amount",
		"prior_state.as_of_period",
		"prior_state.cumulative_income_tax_base_before_period",
		"prior_state.cumulative_minimum_wage_tax_base_before_period",
	} {
		if !strings.Contains(recorder.Body.String(), `"field":"`+field+`"`) {
			t.Errorf("response does not contain missing field %s: %s", field, recorder.Body.String())
		}
	}
}

func TestCalculateEndpointRequiresInsuranceAnnualStateForRuleSet08(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.08.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	body := []byte(`{
		"profile_id":"tr-private-4a",
		"rule_set_version":"tr-2026.08",
		"period":"2026-09",
		"payment_date":"2026-09-30",
		"company":{"sector":"other","manufacturing":false},
		"employee":{"opaque_id":"employee-insurance-state","insurance_profile":"4a","days":30,"hours":225,"retired_or_sgdp":false},
		"earnings":[{"code":"base_salary","amount":"100000.00","quantity":1}],
		"income_tax_deductions":[],
		"prior_state":{
			"year":2026,
			"as_of_period":"",
			"cumulative_income_tax_base_before_period":"0.00",
			"cumulative_minimum_wage_tax_base_before_period":"0.00"
		}
	}`)

	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), `"field":"prior_state.cumulative_insurance_pension_deduction_before_period"`) {
		t.Fatalf("unexpected response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCalculateEndpointAcceptsTypedIncentiveFacts(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	expectedTrue := true
	config.Incentives[0].RequiredClaimFacts = []rules.ClaimFactRequirement{
		{Code: "timely_declaration", Type: rules.ClaimFactTypeBoolean, ExpectedBoolean: &expectedTrue},
		{Code: "debt_status", Type: rules.ClaimFactTypeEnum, AllowedValues: []string{"clear"}},
	}
	if err := config.Validate(); err != nil {
		t.Fatalf("validate config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	salary, _ := money.Parse("33030.00")
	input := domain.CalculationInput{
		ProfileID:      "tr-private-4a",
		RuleSetVersion: "tr-2026.01",
		Period:         "2026-07",
		PaymentDate:    "2026-07-31",
		Company:        domain.CompanyFacts{Manufacturing: false},
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-fact-test",
			InsuranceProfile: "4a",
			Days:             30,
			Hours:            225,
			RetiredOrSGDP:    false,
		},
		Earnings: []domain.Earning{{Code: "base_salary", Amount: salary, Quantity: 1}},
		Incentives: []domain.IncentiveClaim{{
			Code:                 "sgk_employer_2_points",
			EligibilityConfirmed: true,
			Facts: map[string]domain.ClaimFactValue{
				"timely_declaration": domain.BooleanClaimFact(true),
				"debt_status":        domain.EnumClaimFact("clear"),
			},
		}},
		PriorState: domain.PriorState{Year: 2026},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.CalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.EmployerIncentives) != 1 || result.EmployerIncentives[0].Amount.String() != "660.60" {
		t.Fatalf("unexpected employer incentives: %#v", result.EmployerIncentives)
	}
}

func TestCalculateEndpointAppliesMinimumWageSupportEndToEnd(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	salary, _ := money.Parse("33030.00")
	input := domain.CalculationInput{
		ProfileID:      config.ProfileID,
		RuleSetVersion: config.RuleSetVersion,
		Period:         "2026-07",
		PaymentDate:    "2026-07-31",
		Company:        domain.CompanyFacts{Manufacturing: false},
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-support-api-test",
			InsuranceProfile: "4a",
			Days:             30,
			Hours:            225,
			RetiredOrSGDP:    false,
		},
		Earnings: []domain.Earning{{Code: "base_salary", Amount: salary, Quantity: 1}},
		EmployerSupports: []domain.EmployerSupportClaim{{
			Code:                         "minimum_wage_support_2026",
			EligibilityConfirmed:         true,
			AllocatedEligiblePremiumDays: 30,
			Facts: map[string]domain.ClaimFactValue{
				"eligibility_basis": domain.EnumClaimFact("existing_standard_1300"),
				"allocated_days_reconciled_with_workplace_total": domain.BooleanClaimFact(true),
				"not_5335_public_entity":                         domain.BooleanClaimFact(true),
				"declaration_submitted_on_time":                  domain.BooleanClaimFact(true),
				"premiums_paid_on_time":                          domain.BooleanClaimFact(true),
				"sgk_debt_status":                                domain.EnumClaimFact("clear"),
				"minimum_employee_count_condition_satisfied":     domain.BooleanClaimFact(true),
				"no_unregistered_employment_finding":             domain.BooleanClaimFact(true),
				"no_fake_insured_finding":                        domain.BooleanClaimFact(true),
				"earnings_understatement_status":                 domain.EnumClaimFact("none"),
			},
		}},
		PriorState: domain.PriorState{Year: 2026},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.CalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.EmployerSupports) != 1 || result.EmployerSupports[0].Amount.String() != "1269.90" {
		t.Fatalf("unexpected employer supports: %#v", result.EmployerSupports)
	}
}

func TestCalculateEndpointStillRejectsUnknownJSONFields(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", strings.NewReader(`{"unknown":true}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "unknown field") {
		t.Fatalf("unexpected response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCalculateBatchEndpointReconcilesWorkplaceSupport(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	input := batchAPIInput(config, 45)
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate-batch", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.BatchCalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.WorkplaceID != "workplace-batch-api-1" || result.CalculationCount != 2 || len(result.EmployerSupportReconciliations) != 1 || result.EmployerSupportReconciliations[0].Amount.String() != "1904.85" {
		t.Fatalf("unexpected batch result: %#v", result)
	}
	if result.Totals.GrossTotal.String() != "49545.00" || result.Totals.EmployerSupportsTotal.String() != "1904.85" {
		t.Fatalf("unexpected batch totals: %#v", result.Totals)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected no-store cache header")
	}
}

func TestCalculateBatchEndpointRejectsAllocationMismatch(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	body, err := json.Marshal(batchAPIInput(config, 44))
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate-batch", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), "employer_support_allocation_mismatch") {
		t.Fatalf("unexpected response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCalculateBatchEndpointRejectsUnknownJSONFields(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate-batch", strings.NewReader(`{"calculations":[],"unknown":true}`))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "unknown field") {
		t.Fatalf("unexpected response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func batchAPIInput(config rules.Config, workplaceDays int) domain.BatchCalculationInput {
	makeCalculation := func(employeeID string, days, allocatedDays int, salary string) domain.CalculationInput {
		amount, _ := money.Parse(salary)
		return domain.CalculationInput{
			ProfileID:      config.ProfileID,
			RuleSetVersion: config.RuleSetVersion,
			Period:         "2026-07",
			PaymentDate:    "2026-07-31",
			Company:        domain.CompanyFacts{Sector: "other", Manufacturing: false},
			Employee: domain.EmployeeFacts{
				OpaqueID:         employeeID,
				InsuranceProfile: "4a",
				Days:             days,
				Hours:            days * 75 / 10,
				RetiredOrSGDP:    false,
			},
			Earnings: []domain.Earning{{Code: "base_salary", Amount: amount, Quantity: 1}},
			EmployerSupports: []domain.EmployerSupportClaim{{
				Code:                         "minimum_wage_support_2026",
				EligibilityConfirmed:         true,
				AllocatedEligiblePremiumDays: allocatedDays,
				Facts: map[string]domain.ClaimFactValue{
					"eligibility_basis": domain.EnumClaimFact("existing_standard_1300"),
					"allocated_days_reconciled_with_workplace_total": domain.BooleanClaimFact(true),
					"not_5335_public_entity":                         domain.BooleanClaimFact(true),
					"declaration_submitted_on_time":                  domain.BooleanClaimFact(true),
					"premiums_paid_on_time":                          domain.BooleanClaimFact(true),
					"sgk_debt_status":                                domain.EnumClaimFact("clear"),
					"minimum_employee_count_condition_satisfied":     domain.BooleanClaimFact(true),
					"no_unregistered_employment_finding":             domain.BooleanClaimFact(true),
					"no_fake_insured_finding":                        domain.BooleanClaimFact(true),
					"earnings_understatement_status":                 domain.EnumClaimFact("none"),
				},
			}},
			PriorState: domain.PriorState{Year: 2026},
		}
	}
	return domain.BatchCalculationInput{
		WorkplaceID: "workplace-batch-api-1",
		Calculations: []domain.CalculationInput{
			makeCalculation("employee-batch-api-1", 30, 30, "33030.00"),
			makeCalculation("employee-batch-api-2", 15, 15, "16515.00"),
		},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{{
			Code:                         "minimum_wage_support_2026",
			WorkplaceEligiblePremiumDays: workplaceDays,
			CompleteAllocationConfirmed:  true,
		}},
	}
}

func TestValidateContentType(t *testing.T) {
	for _, test := range []struct {
		name        string
		contentType string
		want        bool
	}{
		{name: "json", contentType: "application/json", want: true},
		{name: "json with charset", contentType: "application/json; charset=utf-8", want: true},
		{name: "lookalike", contentType: "application/json-malformed", want: false},
		{name: "json patch", contentType: "application/json-patch+json", want: false},
		{name: "missing", contentType: "", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/v1/calculate", nil)
			if test.contentType != "" {
				request.Header.Set("Content-Type", test.contentType)
			}
			if got := ValidateContentType(request); got != test.want {
				t.Fatalf("ValidateContentType(%q): got %t, want %t", test.contentType, got, test.want)
			}
		})
	}
}
