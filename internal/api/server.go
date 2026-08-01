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
	calculator engine.Calculator
	config     rules.Config
}

type capabilitiesResponse struct {
	ProfileID                string                              `json:"profile_id"`
	RuleSetVersion           string                              `json:"rule_set_version"`
	RuleSetSHA256            string                              `json:"rule_set_sha256"`
	ValidFrom                string                              `json:"valid_from"`
	ValidTo                  string                              `json:"valid_to"`
	Currency                 string                              `json:"currency"`
	EarningTypes             []earningCapability                 `json:"earning_types"`
	IncomeTaxDeductionLimits *incomeTaxDeductionLimitsCapability `json:"income_tax_deduction_limits,omitempty"`
	IncomeTaxDeductions      []incomeTaxDeductionCapability      `json:"income_tax_deductions"`
	Incentives               []incentiveCapability               `json:"incentives"`
	WageTaxIncentives        []wageTaxIncentiveCapability        `json:"wage_tax_incentives"`
	EmployerSupports         []employerSupportCapability         `json:"employer_supports"`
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
	return &Server{calculator: calculator, config: config}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /v1/capabilities", s.capabilities)
	mux.HandleFunc("POST /v1/calculate", s.calculate)
	mux.HandleFunc("POST /v1/calculate-batch", s.calculateBatch)
	return noStoreHeaders(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":           "ok",
		"profile_id":       s.config.ProfileID,
		"rule_set_version": s.config.RuleSetVersion,
		"rule_set_sha256":  s.config.ArtifactSHA256,
	})
}

func (s *Server) capabilities(w http.ResponseWriter, _ *http.Request) {
	earningTypes := make([]earningCapability, 0, len(s.config.EarningTypes))
	for _, earning := range s.config.EarningTypes {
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
	incomeTaxDeductions := make([]incomeTaxDeductionCapability, 0, len(s.config.IncomeTaxDeductions))
	for _, deduction := range s.config.IncomeTaxDeductions {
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
	if limits := s.config.IncomeTaxDeductionLimits; limits != nil {
		incomeTaxDeductionLimits = &incomeTaxDeductionLimitsCapability{
			MonthlyGrossWageRate:        limits.MonthlyGrossWageRate.String(),
			AnnualMinimumWageMultiplier: limits.AnnualMinimumWageMultiplier,
			RuleID:                      limits.RuleID,
			SourceID:                    limits.SourceID,
		}
	}
	incentives := make([]incentiveCapability, 0, len(s.config.Incentives))
	for _, incentive := range s.config.Incentives {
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
	employerSupports := make([]employerSupportCapability, 0, len(s.config.EmployerSupports))
	for _, support := range s.config.EmployerSupports {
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
	wageTaxIncentives := make([]wageTaxIncentiveCapability, 0, len(s.config.WageTaxIncentives))
	for _, incentive := range s.config.WageTaxIncentives {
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
		ProfileID:                s.config.ProfileID,
		RuleSetVersion:           s.config.RuleSetVersion,
		RuleSetSHA256:            s.config.ArtifactSHA256,
		ValidFrom:                s.config.ValidFrom,
		ValidTo:                  s.config.ValidTo,
		Currency:                 s.config.Currency,
		EarningTypes:             earningTypes,
		IncomeTaxDeductionLimits: incomeTaxDeductionLimits,
		IncomeTaxDeductions:      incomeTaxDeductions,
		Incentives:               incentives,
		WageTaxIncentives:        wageTaxIncentives,
		EmployerSupports:         employerSupports,
	})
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
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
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

	result, err := s.calculator.Calculate(r.Context(), input)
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
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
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

	result, err := s.calculator.CalculateBatch(r.Context(), input)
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
