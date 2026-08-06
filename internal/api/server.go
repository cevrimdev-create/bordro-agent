package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/engine"
	"github.com/cevrim/bordro-agent/internal/rules"
)

type Server struct {
	configManager *ConfigManager
}

const maxRequestBodyBytes int64 = 1 << 20

type capabilitiesResponse struct {
	ProfileID                string                              `json:"profile_id"`
	InsuranceRegime          string                              `json:"insurance_regime"`
	RuleSetVersion           string                              `json:"rule_set_version"`
	RuleSetSHA256            string                              `json:"rule_set_sha256"`
	ValidFrom                string                              `json:"valid_from"`
	ValidTo                  string                              `json:"valid_to"`
	Currency                 string                              `json:"currency"`
	SalaryInputModes         []string                            `json:"salary_input_modes"`
	EarningTypes             []earningCapability                 `json:"earning_types"`
	IncomeTaxDeductionLimits *incomeTaxDeductionLimitsCapability `json:"income_tax_deduction_limits,omitempty"`
	IncomeTaxDeductions      []incomeTaxDeductionCapability      `json:"income_tax_deductions"`
	EmployerBenefitLimits    *employerBenefitLimitsCapability    `json:"employer_benefit_limits,omitempty"`
	EmployerBenefits         []employerBenefitCapability         `json:"employer_benefits"`
	PostTaxDeductionLimits   *postTaxDeductionLimitsCapability   `json:"post_tax_deduction_limits,omitempty"`
	PostTaxDeductions        []postTaxDeductionCapability        `json:"post_tax_deductions"`
	TimekeepingPolicy        *timekeepingPolicyCapability        `json:"timekeeping_policy,omitempty"`
	RetroactiveSGKPolicy     *retroactiveSGKPolicyCapability     `json:"retroactive_sgk_policy,omitempty"`
	Incentives               []incentiveCapability               `json:"incentives"`
	WageTaxIncentives        []wageTaxIncentiveCapability        `json:"wage_tax_incentives"`
	EmployerSupports         []employerSupportCapability         `json:"employer_supports"`
}

type runtimeConfigMetadata struct {
	SchemaVersion   string `json:"schema_version"`
	ProfileID       string `json:"profile_id"`
	InsuranceRegime string `json:"insurance_regime"`
	RuleSetVersion  string `json:"rule_set_version"`
	RuleSetSHA256   string `json:"rule_set_sha256"`
	ValidFrom       string `json:"valid_from"`
	ValidTo         string `json:"valid_to"`
	Currency        string `json:"currency"`
	Active          bool   `json:"active"`
}

type runtimeConfigsResponse struct {
	Active  runtimeConfigMetadata   `json:"active"`
	Configs []runtimeConfigMetadata `json:"configs"`
}

type activateConfigRequest struct {
	ProfileID      string `json:"profile_id"`
	RuleSetVersion string `json:"rule_set_version"`
}

type activateConfigResponse struct {
	Previous  runtimeConfigMetadata `json:"previous"`
	Active    runtimeConfigMetadata `json:"active"`
	Persisted bool                  `json:"persisted"`
}

type incomeTaxDeductionLimitsCapability struct {
	MonthlyGrossWageRate        string `json:"monthly_gross_wage_rate"`
	AnnualMinimumWageMultiplier int64  `json:"annual_minimum_wage_multiplier"`
	RuleID                      string `json:"rule_id"`
	SourceID                    string `json:"source_id"`
}

type incomeTaxDeductionCapability struct {
	Code               string                `json:"code"`
	Description        string                `json:"description"`
	Kind               string                `json:"kind"`
	EligibleRate       string                `json:"eligible_rate"`
	ValidFrom          string                `json:"valid_from"`
	ValidTo            string                `json:"valid_to"`
	RequiredClaimFacts []claimFactCapability `json:"required_claim_facts"`
	RuleID             string                `json:"rule_id"`
	SourceIDs          []string              `json:"source_ids"`
}

type employerBenefitLimitsCapability struct {
	SGKExemptionMinimumWageRate    string   `json:"sgk_exemption_minimum_wage_rate"`
	AllowedTaxAllocationPriorities []string `json:"allowed_tax_allocation_priorities"`
	RuleID                         string   `json:"rule_id"`
	SourceID                       string   `json:"source_id"`
}

type employerBenefitCapability struct {
	Code               string                `json:"code"`
	Description        string                `json:"description"`
	Kind               string                `json:"kind"`
	ValidFrom          string                `json:"valid_from"`
	ValidTo            string                `json:"valid_to"`
	RequiredClaimFacts []claimFactCapability `json:"required_claim_facts"`
	RuleID             string                `json:"rule_id"`
	SourceIDs          []string              `json:"source_ids"`
}

type postTaxDeductionLimitsCapability struct {
	OrdinaryGarnishmentMaximumNetRate string `json:"ordinary_garnishment_maximum_net_rate"`
	RuleID                            string `json:"rule_id"`
	SourceID                          string `json:"source_id"`
}

type postTaxDeductionCapability struct {
	Code                    string                `json:"code"`
	Description             string                `json:"description"`
	Kind                    string                `json:"kind"`
	PriorityGroup           int                   `json:"priority_group"`
	AllowedCalculationKinds []string              `json:"allowed_calculation_kinds"`
	ValidFrom               string                `json:"valid_from"`
	ValidTo                 string                `json:"valid_to"`
	RequiredClaimFacts      []claimFactCapability `json:"required_claim_facts"`
	RuleID                  string                `json:"rule_id"`
	SourceIDs               []string              `json:"source_ids"`
}

type timekeepingPolicyCapability struct {
	SalaryMonthDays              int      `json:"salary_month_days"`
	MonthlyNormalHours           int      `json:"monthly_normal_hours"`
	OvertimePayMultiplier        string   `json:"overtime_pay_multiplier"`
	ExtraHoursPayMultiplier      string   `json:"extra_hours_pay_multiplier"`
	AnnualOvertimeMaximumMinutes int      `json:"annual_overtime_maximum_minutes"`
	BaseSalaryEarningCode        string   `json:"base_salary_earning_code"`
	OvertimeEarningCode          string   `json:"overtime_earning_code"`
	ExtraHoursEarningCode        string   `json:"extra_hours_earning_code"`
	RuleID                       string   `json:"rule_id"`
	SourceIDs                    []string `json:"source_ids"`
}

type retroactiveSGKPolicyCapability struct {
	WageUsesEarningPeriod  bool     `json:"wage_uses_earning_period"`
	NonWageFollowingMonths int      `json:"non_wage_following_months"`
	RuleID                 string   `json:"rule_id"`
	SourceIDs              []string `json:"source_ids"`
}

type earningCapability struct {
	Code               string                          `json:"code"`
	Description        string                          `json:"description"`
	QuantityUnit       string                          `json:"quantity_unit"`
	MaximumUnitAmount  *string                         `json:"maximum_unit_amount,omitempty"`
	CashPayable        bool                            `json:"cash_payable"`
	EmployerCost       bool                            `json:"employer_cost"`
	BaseTreatments     earningBaseTreatmentsCapability `json:"base_treatments"`
	RequiredClaimFacts []claimFactCapability           `json:"required_claim_facts"`
	RuleID             string                          `json:"rule_id"`
	SourceIDs          []string                        `json:"source_ids"`
}

type earningBaseTreatmentsCapability struct {
	SGK       earningBaseTreatmentCapability `json:"sgk"`
	IncomeTax earningBaseTreatmentCapability `json:"income_tax"`
	StampTax  earningBaseTreatmentCapability `json:"stamp_tax"`
}

type earningBaseTreatmentCapability struct {
	Kind             string                                 `json:"kind"`
	ExemptionPerUnit *string                                `json:"exemption_per_unit,omitempty"`
	Periods          []earningBaseTreatmentPeriodCapability `json:"periods"`
}

type earningBaseTreatmentPeriodCapability struct {
	ValidFrom        string `json:"valid_from"`
	ValidTo          string `json:"valid_to"`
	ExemptionPerUnit string `json:"exemption_per_unit"`
}

type incentiveCapability struct {
	Code                  string                `json:"code"`
	Description           string                `json:"description"`
	Kind                  string                `json:"kind"`
	AppliesTo             []string              `json:"applies_to"`
	Rate                  *string               `json:"rate,omitempty"`
	ValidFrom             string                `json:"valid_from"`
	ValidTo               string                `json:"valid_to"`
	RequiresManufacturing *bool                 `json:"requires_manufacturing"`
	RequiredClaimFacts    []claimFactCapability `json:"required_claim_facts"`
	RuleID                string                `json:"rule_id"`
	SourceIDs             []string              `json:"source_ids"`
}

type wageTaxIncentiveCapability struct {
	Code                              string                `json:"code"`
	Description                       string                `json:"description"`
	Kind                              string                `json:"kind"`
	IncomeTaxReliefRate               *string               `json:"income_tax_relief_rate,omitempty"`
	IncomeTaxReliefRateFact           string                `json:"income_tax_relief_rate_fact,omitempty"`
	IncomeTaxReliefRates              map[string]string     `json:"income_tax_relief_rates,omitempty"`
	StampTaxExemption                 bool                  `json:"stamp_tax_exemption"`
	GrossLimitMinimumWageMultiplier   int64                 `json:"gross_limit_minimum_wage_multiplier"`
	RequiresTechnologyDevelopmentZone *bool                 `json:"requires_technology_development_zone,omitempty"`
	RequiresResearchDesignCenter      *bool                 `json:"requires_research_design_center,omitempty"`
	ValidFrom                         string                `json:"valid_from"`
	ValidTo                           string                `json:"valid_to"`
	RequiredClaimFacts                []claimFactCapability `json:"required_claim_facts"`
	RuleID                            string                `json:"rule_id"`
	SourceIDs                         []string              `json:"source_ids"`
}

type claimFactCapability struct {
	Code            string   `json:"code"`
	Type            string   `json:"type"`
	ExpectedBoolean *bool    `json:"expected_boolean,omitempty"`
	AllowedValues   []string `json:"allowed_values,omitempty"`
}

type employerSupportCapability struct {
	Code               string                `json:"code"`
	Description        string                `json:"description"`
	Kind               string                `json:"kind"`
	Unit               string                `json:"unit"`
	UnitAmount         string                `json:"unit_amount"`
	ValidFrom          string                `json:"valid_from"`
	ValidTo            string                `json:"valid_to"`
	RequiredClaimFacts []claimFactCapability `json:"required_claim_facts"`
	RuleID             string                `json:"rule_id"`
	SourceIDs          []string              `json:"source_ids"`
}

func NewServer(calculator engine.Calculator, config rules.Config) *Server {
	manager, err := newConfigManager(config, calculator, []rules.Config{config})
	if err != nil {
		panic(err)
	}
	return NewServerWithConfigManager(manager)
}

func NewServerWithConfigManager(manager *ConfigManager) *Server {
	if manager == nil {
		panic("config manager is required")
	}
	return &Server{configManager: manager}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/configs", s.listConfigs)
	mux.HandleFunc("POST /v1/configs/activate", s.activateConfig)
	mux.HandleFunc("GET /v1/capabilities", s.capabilities)
	mux.HandleFunc("POST /v1/configs/validate", s.validateCallerConfig)
	mux.HandleFunc("POST /v1/calculate", s.calculate)
	mux.HandleFunc("POST /v1/calculate-with-config", s.calculateWithConfig)
	mux.HandleFunc("POST /v1/calculate-batch", s.calculateBatch)
	mux.HandleFunc("POST /v1/calculate-batch-with-config", s.calculateBatchWithConfig)
	mux.HandleFunc("POST /v1/allocate-retroactive-sgk", s.allocateRetroactiveSGK)
	mux.HandleFunc("POST /v1/allocate-retroactive-sgk-with-config", s.allocateRetroactiveSGKWithConfig)
	return noStoreHeaders(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	config := s.configManager.currentConfig()
	writeJSON(w, http.StatusOK, map[string]string{
		"status":           "ok",
		"profile_id":       config.ProfileID,
		"rule_set_version": config.RuleSetVersion,
		"rule_set_sha256":  config.ArtifactSHA256,
	})
}

func (s *Server) listConfigs(w http.ResponseWriter, _ *http.Request) {
	active := s.configManager.currentConfig()
	available := s.configManager.availableConfigs()
	metadata := make([]runtimeConfigMetadata, 0, len(available))
	for _, config := range available {
		isActive := config.ProfileID == active.ProfileID &&
			config.RuleSetVersion == active.RuleSetVersion &&
			config.ArtifactSHA256 == active.ArtifactSHA256
		metadata = append(metadata, runtimeConfigMetadataFor(config, isActive))
	}
	writeJSON(w, http.StatusOK, runtimeConfigsResponse{
		Active:  runtimeConfigMetadataFor(active, true),
		Configs: metadata,
	})
}

func (s *Server) activateConfig(w http.ResponseWriter, r *http.Request) {
	var request activateConfigRequest
	if !decodeCallerConfigRequest(w, r, &request) {
		return
	}
	if strings.TrimSpace(request.ProfileID) == "" || strings.TrimSpace(request.RuleSetVersion) == "" {
		writeError(w, http.StatusBadRequest, "invalid_config_selection", "profile_id ve rule_set_version zorunludur", nil)
		return
	}
	previous, active, err := s.configManager.activate(request.ProfileID, request.RuleSetVersion)
	if errors.Is(err, errRuntimeConfigNotFound) {
		writeError(w, http.StatusNotFound, "config_not_found", "istenen config bu servisin katalogunda yok", nil)
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "config_activation_error", "config aktifleştirilemedi", nil)
		return
	}
	writeJSON(w, http.StatusOK, activateConfigResponse{
		Previous:  runtimeConfigMetadataFor(previous, false),
		Active:    runtimeConfigMetadataFor(active, true),
		Persisted: false,
	})
}

func (s *Server) requestCalculator(w http.ResponseWriter, profileID, ruleSetVersion string) (engine.Calculator, bool) {
	issues := make([]engine.Issue, 0, 2)
	if strings.TrimSpace(profileID) == "" {
		issues = append(issues, engine.Issue{
			Code:    "missing_required_fact",
			Field:   "profile_id",
			Message: "config seçimi için profile_id zorunludur",
		})
	}
	if strings.TrimSpace(ruleSetVersion) == "" {
		issues = append(issues, engine.Issue{
			Code:    "missing_required_fact",
			Field:   "rule_set_version",
			Message: "config seçimi için rule_set_version zorunludur",
		})
	}
	if len(issues) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "validation_error", "config seçimi doğrulanamadı", issues)
		return nil, false
	}

	calculator, _, err := s.configManager.resolve(profileID, ruleSetVersion)
	if errors.Is(err, errRuntimeConfigNotFound) {
		writeError(w, http.StatusUnprocessableEntity, "config_not_available", "istenen profile_id ve rule_set_version runtime config kataloğunda yok", []engine.Issue{{
			Code:    "config_not_available",
			Field:   "rule_set_version",
			Message: "servis başlangıcında yüklenmiş bir config seçilmelidir",
		}})
		return nil, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "config_resolution_error", "istek config’i çözümlenemedi", nil)
		return nil, false
	}
	return calculator, true
}

func (s *Server) capabilities(w http.ResponseWriter, r *http.Request) {
	config, ok := s.capabilitiesConfig(w, r)
	if !ok {
		return
	}
	earningTypes := make([]earningCapability, 0, len(config.EarningTypes))
	for _, earning := range config.EarningTypes {
		var maximumUnitAmount *string
		if earning.MaximumUnitAmount != nil {
			value := earning.MaximumUnitAmount.String()
			maximumUnitAmount = &value
		}
		requiredFacts := make([]claimFactCapability, 0, len(earning.RequiredClaimFacts))
		for _, requirement := range earning.RequiredClaimFacts {
			requiredFacts = append(requiredFacts, claimFactCapability{
				Code:            requirement.Code,
				Type:            requirement.Type,
				ExpectedBoolean: requirement.ExpectedBoolean,
				AllowedValues:   append([]string(nil), requirement.AllowedValues...),
			})
		}
		baseTreatments := earningBaseTreatmentsCapability{
			SGK:       earningTreatmentCapability(earning.BaseTreatment(rules.EarningBaseSGK)),
			IncomeTax: earningTreatmentCapability(earning.BaseTreatment(rules.EarningBaseIncomeTax)),
			StampTax:  earningTreatmentCapability(earning.BaseTreatment(rules.EarningBaseStampTax)),
		}
		earningTypes = append(earningTypes, earningCapability{
			Code:               earning.Code,
			Description:        earning.Description,
			QuantityUnit:       earning.EffectiveQuantityUnit(),
			MaximumUnitAmount:  maximumUnitAmount,
			CashPayable:        earning.IsCashPayable(),
			EmployerCost:       earning.EmployerCost,
			BaseTreatments:     baseTreatments,
			RequiredClaimFacts: requiredFacts,
			RuleID:             earning.RuleID,
			SourceIDs:          earning.SourceIDs(),
		})
	}
	incomeTaxDeductions := make([]incomeTaxDeductionCapability, 0, len(config.IncomeTaxDeductions))
	for _, deduction := range config.IncomeTaxDeductions {
		requiredFacts := make([]claimFactCapability, 0, len(deduction.RequiredClaimFacts))
		for _, requirement := range deduction.RequiredClaimFacts {
			requiredFacts = append(requiredFacts, claimFactCapability{
				Code:            requirement.Code,
				Type:            requirement.Type,
				ExpectedBoolean: requirement.ExpectedBoolean,
				AllowedValues:   append([]string(nil), requirement.AllowedValues...),
			})
		}
		incomeTaxDeductions = append(incomeTaxDeductions, incomeTaxDeductionCapability{
			Code:               deduction.Code,
			Description:        deduction.Description,
			Kind:               deduction.Kind,
			EligibleRate:       deduction.EligibleRate.String(),
			ValidFrom:          deduction.ValidFrom,
			ValidTo:            deduction.ValidTo,
			RequiredClaimFacts: requiredFacts,
			RuleID:             deduction.RuleID,
			SourceIDs:          deduction.SourceIDs(),
		})
	}
	var incomeTaxDeductionLimits *incomeTaxDeductionLimitsCapability
	if limits := config.IncomeTaxDeductionLimits; limits != nil {
		incomeTaxDeductionLimits = &incomeTaxDeductionLimitsCapability{
			MonthlyGrossWageRate:        limits.MonthlyGrossWageRate.String(),
			AnnualMinimumWageMultiplier: limits.AnnualMinimumWageMultiplier,
			RuleID:                      limits.RuleID,
			SourceID:                    limits.SourceID,
		}
	}
	var employerBenefitLimits *employerBenefitLimitsCapability
	if limits := config.EmployerBenefitLimits; limits != nil {
		employerBenefitLimits = &employerBenefitLimitsCapability{
			SGKExemptionMinimumWageRate:    limits.SGKExemptionMinimumWageRate.String(),
			AllowedTaxAllocationPriorities: append([]string(nil), limits.AllowedTaxAllocationPriorities...),
			RuleID:                         limits.RuleID,
			SourceID:                       limits.SourceID,
		}
	}
	employerBenefits := make([]employerBenefitCapability, 0, len(config.EmployerBenefits))
	for _, benefit := range config.EmployerBenefits {
		requiredFacts := make([]claimFactCapability, 0, len(benefit.RequiredClaimFacts))
		for _, requirement := range benefit.RequiredClaimFacts {
			requiredFacts = append(requiredFacts, claimFactCapability{
				Code: requirement.Code, Type: requirement.Type,
				ExpectedBoolean: requirement.ExpectedBoolean,
				AllowedValues:   append([]string(nil), requirement.AllowedValues...),
			})
		}
		employerBenefits = append(employerBenefits, employerBenefitCapability{
			Code: benefit.Code, Description: benefit.Description, Kind: benefit.Kind,
			ValidFrom: benefit.ValidFrom, ValidTo: benefit.ValidTo,
			RequiredClaimFacts: requiredFacts, RuleID: benefit.RuleID,
			SourceIDs: benefit.SourceIDs(),
		})
	}
	var postTaxDeductionLimits *postTaxDeductionLimitsCapability
	if limits := config.PostTaxDeductionLimits; limits != nil {
		postTaxDeductionLimits = &postTaxDeductionLimitsCapability{
			OrdinaryGarnishmentMaximumNetRate: limits.OrdinaryGarnishmentMaximumNetRate.String(),
			RuleID:                            limits.RuleID, SourceID: limits.SourceID,
		}
	}
	postTaxDeductions := make([]postTaxDeductionCapability, 0, len(config.PostTaxDeductions))
	for _, deduction := range config.PostTaxDeductions {
		requiredFacts := make([]claimFactCapability, 0, len(deduction.RequiredClaimFacts))
		for _, requirement := range deduction.RequiredClaimFacts {
			requiredFacts = append(requiredFacts, claimFactCapability{
				Code: requirement.Code, Type: requirement.Type,
				ExpectedBoolean: requirement.ExpectedBoolean,
				AllowedValues:   append([]string(nil), requirement.AllowedValues...),
			})
		}
		postTaxDeductions = append(postTaxDeductions, postTaxDeductionCapability{
			Code: deduction.Code, Description: deduction.Description, Kind: deduction.Kind,
			PriorityGroup:           deduction.PriorityGroup,
			AllowedCalculationKinds: append([]string(nil), deduction.AllowedCalculationKinds...),
			ValidFrom:               deduction.ValidFrom, ValidTo: deduction.ValidTo,
			RequiredClaimFacts: requiredFacts, RuleID: deduction.RuleID,
			SourceIDs: deduction.SourceIDs(),
		})
	}
	var timekeepingPolicy *timekeepingPolicyCapability
	if policy := config.TimekeepingPolicy; policy != nil {
		timekeepingPolicy = &timekeepingPolicyCapability{
			SalaryMonthDays:              policy.SalaryMonthDays,
			MonthlyNormalHours:           policy.MonthlyNormalHours,
			OvertimePayMultiplier:        policy.OvertimePayMultiplier.String(),
			ExtraHoursPayMultiplier:      policy.ExtraHoursPayMultiplier.String(),
			AnnualOvertimeMaximumMinutes: policy.AnnualOvertimeMaximumMinutes,
			BaseSalaryEarningCode:        policy.BaseSalaryEarningCode,
			OvertimeEarningCode:          policy.OvertimeEarningCode,
			ExtraHoursEarningCode:        policy.ExtraHoursEarningCode,
			RuleID:                       policy.RuleID,
			SourceIDs:                    policy.SourceIDs(),
		}
	}
	var retroactiveSGKPolicy *retroactiveSGKPolicyCapability
	if policy := config.RetroactiveSGKPolicy; policy != nil {
		retroactiveSGKPolicy = &retroactiveSGKPolicyCapability{
			WageUsesEarningPeriod:  policy.WageUsesEarningPeriod,
			NonWageFollowingMonths: policy.NonWageFollowingMonths,
			RuleID:                 policy.RuleID,
			SourceIDs:              policy.SourceIDs(),
		}
	}
	incentives := make([]incentiveCapability, 0, len(config.Incentives))
	for _, incentive := range config.Incentives {
		var rate *string
		if incentive.Rate != nil {
			value := incentive.Rate.String()
			rate = &value
		}
		sourceIDs := make([]string, 0, 1+len(incentive.AdditionalSourceIDs))
		sourceIDs = append(sourceIDs, incentive.SourceID)
		sourceIDs = append(sourceIDs, incentive.AdditionalSourceIDs...)
		requiredFacts := make([]claimFactCapability, 0, len(incentive.RequiredClaimFacts))
		for _, requirement := range incentive.RequiredClaimFacts {
			requiredFacts = append(requiredFacts, claimFactCapability{
				Code:            requirement.Code,
				Type:            requirement.Type,
				ExpectedBoolean: requirement.ExpectedBoolean,
				AllowedValues:   append([]string(nil), requirement.AllowedValues...),
			})
		}
		incentives = append(incentives, incentiveCapability{
			Code:                  incentive.Code,
			Description:           incentive.Description,
			Kind:                  incentive.Kind,
			AppliesTo:             append([]string(nil), incentive.TargetComponents()...),
			Rate:                  rate,
			ValidFrom:             incentive.ValidFrom,
			ValidTo:               incentive.ValidTo,
			RequiresManufacturing: incentive.RequiresManufacturing,
			RequiredClaimFacts:    requiredFacts,
			RuleID:                incentive.RuleID,
			SourceIDs:             sourceIDs,
		})
	}
	employerSupports := make([]employerSupportCapability, 0, len(config.EmployerSupports))
	for _, support := range config.EmployerSupports {
		requiredFacts := make([]claimFactCapability, 0, len(support.RequiredClaimFacts))
		for _, requirement := range support.RequiredClaimFacts {
			requiredFacts = append(requiredFacts, claimFactCapability{
				Code:            requirement.Code,
				Type:            requirement.Type,
				ExpectedBoolean: requirement.ExpectedBoolean,
				AllowedValues:   append([]string(nil), requirement.AllowedValues...),
			})
		}
		sourceIDs := make([]string, 0, 1+len(support.AdditionalSourceIDs))
		sourceIDs = append(sourceIDs, support.SourceID)
		sourceIDs = append(sourceIDs, support.AdditionalSourceIDs...)
		employerSupports = append(employerSupports, employerSupportCapability{
			Code:               support.Code,
			Description:        support.Description,
			Kind:               support.Kind,
			Unit:               support.Unit,
			UnitAmount:         support.UnitAmount.String(),
			ValidFrom:          support.ValidFrom,
			ValidTo:            support.ValidTo,
			RequiredClaimFacts: requiredFacts,
			RuleID:             support.RuleID,
			SourceIDs:          sourceIDs,
		})
	}
	wageTaxIncentives := make([]wageTaxIncentiveCapability, 0, len(config.WageTaxIncentives))
	for _, incentive := range config.WageTaxIncentives {
		var fixedRate *string
		if incentive.IncomeTaxReliefRate != nil {
			value := incentive.IncomeTaxReliefRate.String()
			fixedRate = &value
		}
		rates := make(map[string]string, len(incentive.IncomeTaxReliefRates))
		for value, rate := range incentive.IncomeTaxReliefRates {
			rates[value] = rate.String()
		}
		requiredFacts := make([]claimFactCapability, 0, len(incentive.RequiredClaimFacts))
		for _, requirement := range incentive.RequiredClaimFacts {
			requiredFacts = append(requiredFacts, claimFactCapability{
				Code:            requirement.Code,
				Type:            requirement.Type,
				ExpectedBoolean: requirement.ExpectedBoolean,
				AllowedValues:   append([]string(nil), requirement.AllowedValues...),
			})
		}
		wageTaxIncentives = append(wageTaxIncentives, wageTaxIncentiveCapability{
			Code:                              incentive.Code,
			Description:                       incentive.Description,
			Kind:                              incentive.Kind,
			IncomeTaxReliefRate:               fixedRate,
			IncomeTaxReliefRateFact:           incentive.IncomeTaxReliefRateFact,
			IncomeTaxReliefRates:              rates,
			StampTaxExemption:                 incentive.StampTaxExemption,
			GrossLimitMinimumWageMultiplier:   incentive.GrossLimitMinimumWageMultiplier,
			RequiresTechnologyDevelopmentZone: incentive.RequiresTechnologyDevelopmentZone,
			RequiresResearchDesignCenter:      incentive.RequiresResearchDesignCenter,
			ValidFrom:                         incentive.ValidFrom,
			ValidTo:                           incentive.ValidTo,
			RequiredClaimFacts:                requiredFacts,
			RuleID:                            incentive.RuleID,
			SourceIDs:                         incentive.SourceIDs(),
		})
	}
	writeJSON(w, http.StatusOK, capabilitiesResponse{
		ProfileID:                config.ProfileID,
		InsuranceRegime:          config.EffectiveInsuranceRegime(),
		RuleSetVersion:           config.RuleSetVersion,
		RuleSetSHA256:            config.ArtifactSHA256,
		ValidFrom:                config.ValidFrom,
		ValidTo:                  config.ValidTo,
		Currency:                 config.Currency,
		SalaryInputModes:         []string{string(domain.SalaryInputModeGross), string(domain.SalaryInputModeNet)},
		EarningTypes:             earningTypes,
		IncomeTaxDeductionLimits: incomeTaxDeductionLimits,
		IncomeTaxDeductions:      incomeTaxDeductions,
		EmployerBenefitLimits:    employerBenefitLimits,
		EmployerBenefits:         employerBenefits,
		PostTaxDeductionLimits:   postTaxDeductionLimits,
		PostTaxDeductions:        postTaxDeductions,
		TimekeepingPolicy:        timekeepingPolicy,
		RetroactiveSGKPolicy:     retroactiveSGKPolicy,
		Incentives:               incentives,
		WageTaxIncentives:        wageTaxIncentives,
		EmployerSupports:         employerSupports,
	})
}

func (s *Server) capabilitiesConfig(w http.ResponseWriter, r *http.Request) (rules.Config, bool) {
	profileID := strings.TrimSpace(r.URL.Query().Get("profile_id"))
	ruleSetVersion := strings.TrimSpace(r.URL.Query().Get("rule_set_version"))
	if profileID == "" && ruleSetVersion == "" {
		return s.configManager.currentConfig(), true
	}
	if profileID == "" || ruleSetVersion == "" {
		writeError(w, http.StatusBadRequest, "invalid_config_selection", "profile_id ve rule_set_version birlikte verilmelidir", nil)
		return rules.Config{}, false
	}
	_, config, err := s.configManager.resolve(profileID, ruleSetVersion)
	if errors.Is(err, errRuntimeConfigNotFound) {
		writeError(w, http.StatusNotFound, "config_not_found", "istenen config bu servisin kataloğunda yok", nil)
		return rules.Config{}, false
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "config_resolution_error", "capabilities config’i çözümlenemedi", nil)
		return rules.Config{}, false
	}
	return config, true
}

func earningTreatmentCapability(treatment rules.EarningBaseTreatment) earningBaseTreatmentCapability {
	var exemption *string
	if treatment.Kind == rules.EarningBaseTreatmentPerUnitExemption {
		value := treatment.ExemptionPerUnit.String()
		exemption = &value
	}
	periods := make([]earningBaseTreatmentPeriodCapability, 0, len(treatment.Periods))
	for _, period := range treatment.Periods {
		periods = append(periods, earningBaseTreatmentPeriodCapability{
			ValidFrom:        period.ValidFrom,
			ValidTo:          period.ValidTo,
			ExemptionPerUnit: period.ExemptionPerUnit.String(),
		})
	}
	return earningBaseTreatmentCapability{
		Kind:             treatment.Kind,
		ExemptionPerUnit: exemption,
		Periods:          periods,
	}
}

func (s *Server) calculate(w http.ResponseWriter, r *http.Request) {
	if !ValidateContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json olmalıdır", nil)
		return
	}
	var input domain.CalculationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body tek bir JSON nesnesi olmalıdır", nil)
		return
	}

	calculator, ok := s.requestCalculator(w, input.ProfileID, input.RuleSetVersion)
	if !ok {
		return
	}
	result, err := calculator.Calculate(r.Context(), input)
	if err != nil {
		var validation *engine.ValidationError
		if errors.As(err, &validation) {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", "girdi doğrulaması başarısız", validation.Issues)
			return
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusInternalServerError, "calculation_error", "bordro hesabı yapılamadı", nil)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) calculateBatch(w http.ResponseWriter, r *http.Request) {
	if !ValidateContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json olmalıdır", nil)
		return
	}
	var input domain.BatchCalculationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body tek bir JSON nesnesi olmalıdır", nil)
		return
	}

	calculator, _ := s.configManager.snapshot()
	if len(input.Calculations) > 0 {
		requestCalculator, ok := s.requestCalculator(w, input.Calculations[0].ProfileID, input.Calculations[0].RuleSetVersion)
		if !ok {
			return
		}
		calculator = requestCalculator
	}
	result, err := calculator.CalculateBatch(r.Context(), input)
	if err != nil {
		var validation *engine.ValidationError
		if errors.As(err, &validation) {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", "batch girdi doğrulaması başarısız", validation.Issues)
			return
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusInternalServerError, "calculation_error", "toplu bordro hesabı yapılamadı", nil)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) allocateRetroactiveSGK(w http.ResponseWriter, r *http.Request) {
	if !ValidateContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json olmalıdır", nil)
		return
	}
	var input domain.RetroactiveSGKAllocationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body tek bir JSON nesnesi olmalıdır", nil)
		return
	}

	calculator, ok := s.requestCalculator(w, input.ProfileID, input.RuleSetVersion)
	if !ok {
		return
	}
	result, err := calculator.AllocateRetroactiveSGK(r.Context(), input)
	if err != nil {
		var validation *engine.ValidationError
		if errors.As(err, &validation) {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", "geriye dönük SGK tahsis girdisi doğrulanamadı", validation.Issues)
			return
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusInternalServerError, "calculation_error", "geriye dönük SGK tahsisi yapılamadı", nil)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func noStoreHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string, details any) {
	payload := map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
	if details != nil {
		payload["error"].(map[string]any)["details"] = details
	}
	writeJSON(w, status, payload)
}

func NewHTTPServer(handler http.Handler, address string) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func ValidateContentType(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && strings.EqualFold(mediaType, "application/json")
}
