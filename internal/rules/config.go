package rules

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/cevrim/bordro-agent/internal/money"
)

const (
	IncentiveKindEmployerLongTermRateReduction        = "employer_long_term_rate_reduction"
	IncentiveKindEmployerComponentRateReduction       = "employer_premium_component_rate_reduction"
	IncentiveKindEmployerRemainingBalanceCoverage     = "employer_premium_remaining_balance_coverage"
	IncentiveKindEmployerRemainingBalanceRateCoverage = "employer_premium_remaining_balance_rate_coverage"

	WageTaxIncentiveKindWithholdingRelief          = "withholding_relief"
	IncomeTaxDeductionKindEmployeeInsurancePremium = "employee_insurance_premium"
	EmployerBenefitKindPrivateHealthInsurance      = "employer_private_health_insurance"
	EmployerBenefitKindPensionContribution         = "employer_pension_contribution"

	TaxDeductionPriorityWageFirst    = "wage_deductions_first"
	TaxDeductionPriorityPensionFirst = "employer_pension_first"

	PostTaxDeductionKindAlimony             = "alimony"
	PostTaxDeductionKindOrdinaryGarnishment = "ordinary_garnishment"
	PostTaxDeductionKindAdvanceRepayment    = "advance_repayment"
	PostTaxDeductionKindPrivate             = "private_deduction"
	PostTaxCalculationKindAmount            = "amount"
	PostTaxCalculationKindRate              = "rate"
	RetroactivePaymentKindWage              = "wage"
	RetroactivePaymentKindNonWage           = "non_wage"

	EmployerComponentLongTerm     = "employer_long_term"
	EmployerComponentHealth       = "employer_health"
	EmployerComponentShortTerm    = "employer_short_term"
	EmployerComponentUnemployment = "employer_unemployment"

	ClaimFactTypeBoolean = "boolean"
	ClaimFactTypeEnum    = "enum"

	EmployerSupportKindPerEligiblePremiumDayCredit = "per_allocated_eligible_premium_day_credit"
	EmployerSupportUnitEligiblePremiumDay          = "eligible_premium_day"

	EarningQuantityUnitPayment   = "payment"
	EarningQuantityUnitWorkedDay = "worked_day"
	EarningQuantityUnitHour      = "hour"

	EarningBaseSGK       = "sgk"
	EarningBaseIncomeTax = "income_tax"
	EarningBaseStampTax  = "stamp_tax"

	EarningBaseTreatmentIncluded              = "included"
	EarningBaseTreatmentExcluded              = "excluded"
	EarningBaseTreatmentPerUnitExemption      = "per_unit_exemption"
	EarningBaseTreatmentDatedPerUnitExemption = "dated_per_unit_exemption"

	InsuranceRegimeStandard4A = "standard_4a"
	InsuranceRegimeSGDP4A     = "sgdp_4a"
)

type Config struct {
	SchemaVersion            string                    `json:"schema_version"`
	ProfileID                string                    `json:"profile_id"`
	InsuranceRegime          string                    `json:"insurance_regime,omitempty"`
	RuleSetVersion           string                    `json:"rule_set_version"`
	ValidFrom                string                    `json:"valid_from"`
	ValidTo                  string                    `json:"valid_to"`
	Currency                 string                    `json:"currency"`
	Rounding                 RoundingConfig            `json:"rounding"`
	Parameters               Parameters                `json:"parameters"`
	RuleRefs                 RuleRefs                  `json:"rule_refs"`
	EarningTypes             []EarningType             `json:"earning_types"`
	IncomeTaxDeductionLimits *IncomeTaxDeductionLimits `json:"income_tax_deduction_limits,omitempty"`
	IncomeTaxDeductions      []IncomeTaxDeductionRule  `json:"income_tax_deductions,omitempty"`
	EmployerBenefitLimits    *EmployerBenefitLimits    `json:"employer_benefit_limits,omitempty"`
	EmployerBenefits         []EmployerBenefitRule     `json:"employer_benefits,omitempty"`
	PostTaxDeductionLimits   *PostTaxDeductionLimits   `json:"post_tax_deduction_limits,omitempty"`
	PostTaxDeductions        []PostTaxDeductionRule    `json:"post_tax_deductions,omitempty"`
	TimekeepingPolicy        *TimekeepingPolicy        `json:"timekeeping_policy,omitempty"`
	RetroactiveSGKPolicy     *RetroactiveSGKPolicy     `json:"retroactive_sgk_policy,omitempty"`
	Incentives               []IncentiveRule           `json:"incentives"`
	WageTaxIncentives        []WageTaxIncentiveRule    `json:"wage_tax_incentives,omitempty"`
	EmployerSupports         []EmployerSupportRule     `json:"employer_supports,omitempty"`
	IncomeTaxBrackets        []IncomeTaxBracket        `json:"income_tax_brackets"`
	Sources                  []Source                  `json:"sources"`
	ArtifactSHA256           string                    `json:"-"`
}

// IncomeTaxDeductionLimits is shared by employee-paid insurance premiums and
// future employer BES allocations so the monthly and annual caps cannot be
// consumed independently by two rule families.
type IncomeTaxDeductionLimits struct {
	MonthlyGrossWageRate        money.Rate `json:"monthly_gross_wage_rate"`
	AnnualMinimumWageMultiplier int64      `json:"annual_minimum_wage_multiplier"`
	RuleID                      string     `json:"rule_id"`
	SourceID                    string     `json:"source_id"`
}

type IncomeTaxDeductionRule struct {
	Code                string                 `json:"code"`
	Description         string                 `json:"description"`
	Kind                string                 `json:"kind"`
	EligibleRate        money.Rate             `json:"eligible_rate"`
	ValidFrom           string                 `json:"valid_from"`
	ValidTo             string                 `json:"valid_to"`
	RequiredClaimFacts  []ClaimFactRequirement `json:"required_claim_facts,omitempty"`
	RuleID              string                 `json:"rule_id"`
	SourceID            string                 `json:"source_id"`
	AdditionalSourceIDs []string               `json:"additional_source_ids,omitempty"`
}

// EmployerBenefitLimits contains only statutory amounts shared across benefit
// kinds. The engine owns the deterministic calculation flow; rates and legal
// provenance remain versioned config data.
type EmployerBenefitLimits struct {
	SGKExemptionMinimumWageRate    money.Rate `json:"sgk_exemption_minimum_wage_rate"`
	AllowedTaxAllocationPriorities []string   `json:"allowed_tax_allocation_priorities"`
	RuleID                         string     `json:"rule_id"`
	SourceID                       string     `json:"source_id"`
}

type EmployerBenefitRule struct {
	Code                string                 `json:"code"`
	Description         string                 `json:"description"`
	Kind                string                 `json:"kind"`
	ValidFrom           string                 `json:"valid_from"`
	ValidTo             string                 `json:"valid_to"`
	RequiredClaimFacts  []ClaimFactRequirement `json:"required_claim_facts,omitempty"`
	RuleID              string                 `json:"rule_id"`
	SourceID            string                 `json:"source_id"`
	AdditionalSourceIDs []string               `json:"additional_source_ids,omitempty"`
}

type PostTaxDeductionLimits struct {
	OrdinaryGarnishmentMaximumNetRate money.Rate `json:"ordinary_garnishment_maximum_net_rate"`
	RuleID                            string     `json:"rule_id"`
	SourceID                          string     `json:"source_id"`
}

type PostTaxDeductionRule struct {
	Code                    string                 `json:"code"`
	Description             string                 `json:"description"`
	Kind                    string                 `json:"kind"`
	PriorityGroup           int                    `json:"priority_group"`
	AllowedCalculationKinds []string               `json:"allowed_calculation_kinds"`
	ValidFrom               string                 `json:"valid_from"`
	ValidTo                 string                 `json:"valid_to"`
	RequiredClaimFacts      []ClaimFactRequirement `json:"required_claim_facts,omitempty"`
	RuleID                  string                 `json:"rule_id"`
	SourceID                string                 `json:"source_id"`
	AdditionalSourceIDs     []string               `json:"additional_source_ids,omitempty"`
}

type TimekeepingPolicy struct {
	SalaryMonthDays              int        `json:"salary_month_days"`
	MonthlyNormalHours           int        `json:"monthly_normal_hours"`
	OvertimePayMultiplier        money.Rate `json:"overtime_pay_multiplier"`
	ExtraHoursPayMultiplier      money.Rate `json:"extra_hours_pay_multiplier"`
	AnnualOvertimeMaximumMinutes int        `json:"annual_overtime_maximum_minutes"`
	BaseSalaryEarningCode        string     `json:"base_salary_earning_code"`
	OvertimeEarningCode          string     `json:"overtime_earning_code"`
	ExtraHoursEarningCode        string     `json:"extra_hours_earning_code"`
	RuleID                       string     `json:"rule_id"`
	SourceID                     string     `json:"source_id"`
	AdditionalSourceIDs          []string   `json:"additional_source_ids,omitempty"`
}

type RetroactiveSGKPolicy struct {
	WageUsesEarningPeriod  bool     `json:"wage_uses_earning_period"`
	NonWageFollowingMonths int      `json:"non_wage_following_months"`
	RuleID                 string   `json:"rule_id"`
	SourceID               string   `json:"source_id"`
	AdditionalSourceIDs    []string `json:"additional_source_ids,omitempty"`
}

func (p RetroactiveSGKPolicy) SourceIDs() []string {
	result := make([]string, 0, 1+len(p.AdditionalSourceIDs))
	result = append(result, p.SourceID)
	return append(result, p.AdditionalSourceIDs...)
}

func (p TimekeepingPolicy) SourceIDs() []string {
	result := make([]string, 0, 1+len(p.AdditionalSourceIDs))
	result = append(result, p.SourceID)
	return append(result, p.AdditionalSourceIDs...)
}

func (r PostTaxDeductionRule) SourceIDs() []string {
	result := make([]string, 0, 1+len(r.AdditionalSourceIDs))
	result = append(result, r.SourceID)
	return append(result, r.AdditionalSourceIDs...)
}

func (r PostTaxDeductionRule) AllowsCalculationKind(kind string) bool {
	for _, allowed := range r.AllowedCalculationKinds {
		if allowed == kind {
			return true
		}
	}
	return false
}

func (r EmployerBenefitRule) SourceIDs() []string {
	result := make([]string, 0, 1+len(r.AdditionalSourceIDs))
	result = append(result, r.SourceID)
	return append(result, r.AdditionalSourceIDs...)
}

func (r EmployerBenefitRule) IsPrivateHealthInsurance() bool {
	return r.Kind == EmployerBenefitKindPrivateHealthInsurance
}

func (r EmployerBenefitRule) IsPensionContribution() bool {
	return r.Kind == EmployerBenefitKindPensionContribution
}

func (r IncomeTaxDeductionRule) SourceIDs() []string {
	result := make([]string, 0, 1+len(r.AdditionalSourceIDs))
	result = append(result, r.SourceID)
	return append(result, r.AdditionalSourceIDs...)
}

type RoundingConfig struct {
	Money string `json:"money"`
	Mode  string `json:"mode"`
}

type Parameters struct {
	MonthlyGrossMinimumWage                      money.Money `json:"monthly_gross_minimum_wage"`
	DailySGKBaseMinimum                          money.Money `json:"daily_sgk_base_minimum"`
	DailySGKBaseMaximum                          money.Money `json:"daily_sgk_base_maximum"`
	EmployeeSGKRate                              money.Rate  `json:"employee_sgk_rate"`
	EmployeeUnemploymentRate                     money.Rate  `json:"employee_unemployment_rate"`
	MinimumWageExemptionEmployeeSGKRate          *money.Rate `json:"minimum_wage_exemption_employee_sgk_rate,omitempty"`
	MinimumWageExemptionEmployeeUnemploymentRate *money.Rate `json:"minimum_wage_exemption_employee_unemployment_rate,omitempty"`
	EmployerLongTermRate                         money.Rate  `json:"employer_long_term_rate"`
	EmployerHealthRate                           money.Rate  `json:"employer_health_rate"`
	EmployerShortTermRate                        money.Rate  `json:"employer_short_term_rate"`
	EmployerUnemploymentRate                     money.Rate  `json:"employer_unemployment_rate"`
	StampTaxRate                                 money.Rate  `json:"stamp_tax_rate"`
}

func (p Parameters) EffectiveMinimumWageExemptionEmployeeRates() (money.Rate, money.Rate) {
	if p.MinimumWageExemptionEmployeeSGKRate == nil || p.MinimumWageExemptionEmployeeUnemploymentRate == nil {
		return p.EmployeeSGKRate, p.EmployeeUnemploymentRate
	}
	return *p.MinimumWageExemptionEmployeeSGKRate, *p.MinimumWageExemptionEmployeeUnemploymentRate
}

type RuleRefs struct {
	EmployeeSGK                   RuleRef `json:"employee_sgk"`
	EmployeeUnemployment          RuleRef `json:"employee_unemployment"`
	EmployerLongTerm              RuleRef `json:"employer_long_term"`
	EmployerHealth                RuleRef `json:"employer_health"`
	EmployerShortTerm             RuleRef `json:"employer_short_term"`
	EmployerUnemployment          RuleRef `json:"employer_unemployment"`
	EmployerTotalCost             RuleRef `json:"employer_total_cost"`
	IncomeTax                     RuleRef `json:"income_tax"`
	MinimumWageIncomeTaxExemption RuleRef `json:"minimum_wage_income_tax_exemption"`
	StampTax                      RuleRef `json:"stamp_tax"`
	MinimumWageStampTaxExemption  RuleRef `json:"minimum_wage_stamp_tax_exemption"`
}

type RuleRef struct {
	ID       string `json:"id"`
	SourceID string `json:"source_id"`
}

type EarningType struct {
	Code                string                 `json:"code"`
	Description         string                 `json:"description"`
	SGKBase             bool                   `json:"sgk_base,omitempty"`
	IncomeTaxBase       bool                   `json:"income_tax_base,omitempty"`
	StampTaxBase        bool                   `json:"stamp_tax_base,omitempty"`
	QuantityUnit        string                 `json:"quantity_unit,omitempty"`
	MaximumUnitAmount   *money.Money           `json:"maximum_unit_amount,omitempty"`
	CashPayable         *bool                  `json:"cash_payable,omitempty"`
	BaseTreatments      *EarningBaseTreatments `json:"base_treatments,omitempty"`
	EmployerCost        bool                   `json:"employer_cost"`
	RequiredClaimFacts  []ClaimFactRequirement `json:"required_claim_facts,omitempty"`
	RuleID              string                 `json:"rule_id"`
	SourceID            string                 `json:"source_id"`
	AdditionalSourceIDs []string               `json:"additional_source_ids,omitempty"`
}

type EarningBaseTreatments struct {
	SGK       EarningBaseTreatment `json:"sgk"`
	IncomeTax EarningBaseTreatment `json:"income_tax"`
	StampTax  EarningBaseTreatment `json:"stamp_tax"`
}

type EarningBaseTreatment struct {
	Kind             string                       `json:"kind"`
	ExemptionPerUnit money.Money                  `json:"exemption_per_unit,omitempty"`
	Periods          []EarningBaseTreatmentPeriod `json:"periods,omitempty"`
}

type EarningBaseTreatmentPeriod struct {
	ValidFrom        string      `json:"valid_from"`
	ValidTo          string      `json:"valid_to"`
	ExemptionPerUnit money.Money `json:"exemption_per_unit"`
}

func (t EarningBaseTreatment) PeriodForRange(from, to time.Time) (EarningBaseTreatmentPeriod, bool) {
	if from.After(to) {
		return EarningBaseTreatmentPeriod{}, false
	}
	for _, period := range t.Periods {
		periodFrom, fromErr := parseDate(period.ValidFrom)
		periodTo, toErr := parseDate(period.ValidTo)
		if fromErr == nil && toErr == nil && !from.Before(periodFrom) && !to.After(periodTo) {
			return period, true
		}
	}
	return EarningBaseTreatmentPeriod{}, false
}

func (e EarningType) HasDatedBaseTreatment() bool {
	for _, base := range []string{EarningBaseSGK, EarningBaseIncomeTax, EarningBaseStampTax} {
		if e.BaseTreatment(base).Kind == EarningBaseTreatmentDatedPerUnitExemption {
			return true
		}
	}
	return false
}

func (e EarningType) EffectiveQuantityUnit() string {
	if e.QuantityUnit == "" {
		return EarningQuantityUnitPayment
	}
	return e.QuantityUnit
}

func (e EarningType) IsCashPayable() bool {
	if e.CashPayable == nil {
		return true
	}
	return *e.CashPayable
}

func (e EarningType) BaseTreatment(base string) EarningBaseTreatment {
	if e.BaseTreatments != nil {
		switch base {
		case EarningBaseSGK:
			return e.BaseTreatments.SGK
		case EarningBaseIncomeTax:
			return e.BaseTreatments.IncomeTax
		case EarningBaseStampTax:
			return e.BaseTreatments.StampTax
		}
	}
	included := false
	switch base {
	case EarningBaseSGK:
		included = e.SGKBase
	case EarningBaseIncomeTax:
		included = e.IncomeTaxBase
	case EarningBaseStampTax:
		included = e.StampTaxBase
	}
	if included {
		return EarningBaseTreatment{Kind: EarningBaseTreatmentIncluded}
	}
	return EarningBaseTreatment{Kind: EarningBaseTreatmentExcluded}
}

func (e EarningType) SourceIDs() []string {
	result := make([]string, 0, 1+len(e.AdditionalSourceIDs))
	result = append(result, e.SourceID)
	return append(result, e.AdditionalSourceIDs...)
}

type IncentiveRule struct {
	Code                   string                 `json:"code"`
	Description            string                 `json:"description"`
	Kind                   string                 `json:"kind"`
	AppliesTo              []string               `json:"applies_to,omitempty"`
	Rate                   *money.Rate            `json:"rate,omitempty"`
	ValidFrom              string                 `json:"valid_from"`
	ValidTo                string                 `json:"valid_to"`
	RequiresManufacturing  *bool                  `json:"requires_manufacturing"`
	RequiredClaimFacts     []ClaimFactRequirement `json:"required_claim_facts,omitempty"`
	MutuallyExclusiveGroup string                 `json:"mutually_exclusive_group"`
	RuleID                 string                 `json:"rule_id"`
	SourceID               string                 `json:"source_id"`
	AdditionalSourceIDs    []string               `json:"additional_source_ids,omitempty"`
}

type ClaimFactRequirement struct {
	Code            string   `json:"code"`
	Type            string   `json:"type"`
	ExpectedBoolean *bool    `json:"expected_boolean,omitempty"`
	AllowedValues   []string `json:"allowed_values,omitempty"`
}

type EmployerSupportRule struct {
	Code                string                 `json:"code"`
	Description         string                 `json:"description"`
	Kind                string                 `json:"kind"`
	Unit                string                 `json:"unit"`
	UnitAmount          money.Money            `json:"unit_amount"`
	ValidFrom           string                 `json:"valid_from"`
	ValidTo             string                 `json:"valid_to"`
	RequiredClaimFacts  []ClaimFactRequirement `json:"required_claim_facts,omitempty"`
	RuleID              string                 `json:"rule_id"`
	SourceID            string                 `json:"source_id"`
	AdditionalSourceIDs []string               `json:"additional_source_ids,omitempty"`
}

func (r IncentiveRule) TargetComponents() []string {
	if r.Kind == IncentiveKindEmployerLongTermRateReduction {
		return []string{EmployerComponentLongTerm}
	}
	return r.AppliesTo
}

func (r IncentiveRule) CoversRemainingBalance() bool {
	return r.Kind == IncentiveKindEmployerRemainingBalanceCoverage || r.Kind == IncentiveKindEmployerRemainingBalanceRateCoverage
}

func (r IncentiveRule) CoversRemainingBalanceByRate() bool {
	return r.Kind == IncentiveKindEmployerRemainingBalanceRateCoverage
}

// WageTaxIncentiveRule models employer-side withholding relief and the related
// wage stamp-tax exemption without treating either as an earning exemption.
// A rule uses either a fixed income_tax_relief_rate (4691) or a rate selected
// by a verified enum fact (5746 qualification band).
type WageTaxIncentiveRule struct {
	Code                              string                 `json:"code"`
	Description                       string                 `json:"description"`
	Kind                              string                 `json:"kind"`
	IncomeTaxReliefRate               *money.Rate            `json:"income_tax_relief_rate,omitempty"`
	IncomeTaxReliefRateFact           string                 `json:"income_tax_relief_rate_fact,omitempty"`
	IncomeTaxReliefRates              map[string]money.Rate  `json:"income_tax_relief_rates,omitempty"`
	StampTaxExemption                 bool                   `json:"stamp_tax_exemption"`
	GrossLimitMinimumWageMultiplier   int64                  `json:"gross_limit_minimum_wage_multiplier"`
	RequiresTechnologyDevelopmentZone *bool                  `json:"requires_technology_development_zone,omitempty"`
	RequiresResearchDesignCenter      *bool                  `json:"requires_research_design_center,omitempty"`
	ValidFrom                         string                 `json:"valid_from"`
	ValidTo                           string                 `json:"valid_to"`
	RequiredClaimFacts                []ClaimFactRequirement `json:"required_claim_facts,omitempty"`
	MutuallyExclusiveGroup            string                 `json:"mutually_exclusive_group"`
	RuleID                            string                 `json:"rule_id"`
	SourceID                          string                 `json:"source_id"`
	AdditionalSourceIDs               []string               `json:"additional_source_ids,omitempty"`
}

func (r WageTaxIncentiveRule) SourceIDs() []string {
	result := make([]string, 0, 1+len(r.AdditionalSourceIDs))
	result = append(result, r.SourceID)
	return append(result, r.AdditionalSourceIDs...)
}

func (r WageTaxIncentiveRule) IncomeTaxRateForValue(value string) (money.Rate, bool) {
	if r.IncomeTaxReliefRate != nil {
		return *r.IncomeTaxReliefRate, true
	}
	rate, exists := r.IncomeTaxReliefRates[value]
	return rate, exists
}

type IncomeTaxBracket struct {
	UpTo     *money.Money `json:"up_to"`
	Rate     money.Rate   `json:"rate"`
	RuleID   string       `json:"rule_id"`
	SourceID string       `json:"source_id"`
}

type Source struct {
	ID          string `json:"id"`
	URL         string `json:"url"`
	RetrievedAt string `json:"retrieved_at"`
}

func (c Config) EffectiveInsuranceRegime() string {
	if c.InsuranceRegime == "" {
		return InsuranceRegimeStandard4A
	}
	return c.InsuranceRegime
}

func (c Config) UsesStructuredEarnings() bool {
	return c.SchemaVersion == "2" || c.SchemaVersion == "3"
}

func LoadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	config, err := LoadJSON(data)
	if err != nil {
		return Config{}, fmt.Errorf("load config %q: %w", path, err)
	}
	return config, nil
}

// LoadJSON decodes and validates one immutable rule-set JSON artifact. The
// SHA-256 identity is calculated from the exact bytes supplied by the caller;
// the config is never normalized or re-encoded before hashing.
func LoadJSON(data []byte) (Config, error) {
	var config Config
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			err = errors.New("config must contain exactly one JSON object")
		}
		return Config{}, fmt.Errorf("decode config: trailing data: %w", err)
	}
	if err := config.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config: %w", err)
	}
	config.ArtifactSHA256 = fmt.Sprintf("%x", sha256.Sum256(data))
	return config, nil
}

func (c Config) Validate() error {
	var problems []string
	if c.SchemaVersion != "1" && c.SchemaVersion != "2" && c.SchemaVersion != "3" {
		problems = append(problems, "schema_version must be \"1\", \"2\" or \"3\"")
	}
	if c.ProfileID == "" {
		problems = append(problems, "profile_id is required")
	}
	if c.SchemaVersion == "3" && c.InsuranceRegime == "" {
		problems = append(problems, "insurance_regime is required for schema_version 3")
	}
	if c.SchemaVersion != "3" && c.InsuranceRegime != "" {
		problems = append(problems, "insurance_regime requires schema_version 3")
	}
	switch c.EffectiveInsuranceRegime() {
	case InsuranceRegimeStandard4A:
		if c.ProfileID != "" && c.ProfileID != "tr-private-4a" {
			problems = append(problems, "standard_4a insurance_regime requires profile_id tr-private-4a")
		}
	case InsuranceRegimeSGDP4A:
		if c.ProfileID != "tr-private-4a-sgdp" {
			problems = append(problems, "sgdp_4a insurance_regime requires profile_id tr-private-4a-sgdp")
		}
	default:
		problems = append(problems, "insurance_regime must be standard_4a or sgdp_4a")
	}
	if c.RuleSetVersion == "" {
		problems = append(problems, "rule_set_version is required")
	}
	if c.Currency != "TRY" {
		problems = append(problems, "currency must be TRY")
	}
	from, fromErr := parseDate(c.ValidFrom)
	to, toErr := parseDate(c.ValidTo)
	if fromErr != nil {
		problems = append(problems, "valid_from must be YYYY-MM-DD")
	}
	if toErr != nil {
		problems = append(problems, "valid_to must be YYYY-MM-DD")
	}
	if fromErr == nil && toErr == nil && from.After(to) {
		problems = append(problems, "valid_from cannot be after valid_to")
	}
	if c.Rounding.Money != "0.01" || c.Rounding.Mode != "half_up" {
		problems = append(problems, "rounding must be money=0.01 and mode=half_up")
	}

	if c.Parameters.MonthlyGrossMinimumWage <= 0 {
		problems = append(problems, "parameters.monthly_gross_minimum_wage must be positive")
	}
	if c.Parameters.DailySGKBaseMinimum <= 0 {
		problems = append(problems, "parameters.daily_sgk_base_minimum must be positive")
	}
	if c.Parameters.DailySGKBaseMaximum < c.Parameters.DailySGKBaseMinimum {
		problems = append(problems, "parameters.daily_sgk_base_maximum must be >= daily_sgk_base_minimum")
	}
	for name, value := range map[string]money.Money{
		"monthly_gross_minimum_wage": c.Parameters.MonthlyGrossMinimumWage,
		"daily_sgk_base_minimum":     c.Parameters.DailySGKBaseMinimum,
		"daily_sgk_base_maximum":     c.Parameters.DailySGKBaseMaximum,
	} {
		if _, err := value.MulIntChecked(30); err != nil {
			problems = append(problems, fmt.Sprintf("parameters.%s is too large for day-based calculations", name))
		}
	}
	for name, rate := range map[string]money.Rate{
		"employee_sgk_rate":          c.Parameters.EmployeeSGKRate,
		"employee_unemployment_rate": c.Parameters.EmployeeUnemploymentRate,
		"employer_long_term_rate":    c.Parameters.EmployerLongTermRate,
		"employer_health_rate":       c.Parameters.EmployerHealthRate,
		"employer_short_term_rate":   c.Parameters.EmployerShortTermRate,
		"employer_unemployment_rate": c.Parameters.EmployerUnemploymentRate,
		"stamp_tax_rate":             c.Parameters.StampTaxRate,
	} {
		if rate < 0 || rate > 1_000_000 {
			problems = append(problems, fmt.Sprintf("parameters.%s must be between 0 and 1", name))
		}
	}
	if (c.Parameters.MinimumWageExemptionEmployeeSGKRate == nil) != (c.Parameters.MinimumWageExemptionEmployeeUnemploymentRate == nil) {
		problems = append(problems, "minimum-wage exemption employee rates must be defined together")
	}
	for name, rate := range map[string]*money.Rate{
		"minimum_wage_exemption_employee_sgk_rate":          c.Parameters.MinimumWageExemptionEmployeeSGKRate,
		"minimum_wage_exemption_employee_unemployment_rate": c.Parameters.MinimumWageExemptionEmployeeUnemploymentRate,
	} {
		if rate != nil && (*rate < 0 || *rate > 1_000_000) {
			problems = append(problems, fmt.Sprintf("parameters.%s must be between 0 and 1", name))
		}
	}
	if c.EffectiveInsuranceRegime() == InsuranceRegimeSGDP4A {
		if c.Parameters.EmployeeUnemploymentRate != 0 || c.Parameters.EmployerHealthRate != 0 || c.Parameters.EmployerUnemploymentRate != 0 {
			problems = append(problems, "sgdp_4a insurance_regime must not define employee unemployment, employer health or employer unemployment rates")
		}
		if len(c.Incentives) != 0 || len(c.WageTaxIncentives) != 0 || len(c.EmployerSupports) != 0 {
			problems = append(problems, "sgdp_4a insurance_regime does not support incentive or employer-support catalogs until separately approved rules are published")
		}
		if c.Parameters.MinimumWageExemptionEmployeeSGKRate == nil || c.Parameters.MinimumWageExemptionEmployeeUnemploymentRate == nil {
			problems = append(problems, "sgdp_4a insurance_regime requires explicit minimum-wage exemption employee rates")
		}
	}

	sourceIDs := make(map[string]struct{}, len(c.Sources))
	for _, source := range c.Sources {
		if source.ID == "" || source.URL == "" {
			problems = append(problems, "sources require id and url")
			continue
		}
		if _, exists := sourceIDs[source.ID]; exists {
			problems = append(problems, "duplicate source id "+source.ID)
		}
		if _, err := parseDate(source.RetrievedAt); err != nil {
			problems = append(problems, "source "+source.ID+" retrieved_at must be YYYY-MM-DD")
		}
		sourceIDs[source.ID] = struct{}{}
	}

	earningCodes := make(map[string]struct{}, len(c.EarningTypes))
	for index, earning := range c.EarningTypes {
		prefix := fmt.Sprintf("earning_types[%d]", index)
		if earning.Code == "" {
			problems = append(problems, "earning_types require code")
			continue
		}
		if _, exists := earningCodes[earning.Code]; exists {
			problems = append(problems, "duplicate earning type "+earning.Code)
		}
		earningCodes[earning.Code] = struct{}{}
		if earning.Description == "" {
			problems = append(problems, prefix+".description is required")
		}
		if c.UsesStructuredEarnings() {
			if earning.SGKBase || earning.IncomeTaxBase || earning.StampTaxBase {
				problems = append(problems, prefix+" uses schema_version 1 base flags")
			}
			switch earning.QuantityUnit {
			case EarningQuantityUnitPayment, EarningQuantityUnitWorkedDay, EarningQuantityUnitHour:
			default:
				problems = append(problems, prefix+".quantity_unit is not supported")
			}
			if earning.CashPayable == nil {
				problems = append(problems, prefix+".cash_payable is required for schema_version 2")
			}
			if earning.MaximumUnitAmount != nil && *earning.MaximumUnitAmount <= 0 {
				problems = append(problems, prefix+".maximum_unit_amount must be positive")
			}
			if earning.BaseTreatments == nil {
				problems = append(problems, prefix+".base_treatments is required for schema_version 2")
			} else {
				problems = append(problems, validateEarningBaseTreatment(prefix+".base_treatments.sgk", earning.BaseTreatments.SGK, from, to)...)
				problems = append(problems, validateEarningBaseTreatment(prefix+".base_treatments.income_tax", earning.BaseTreatments.IncomeTax, from, to)...)
				problems = append(problems, validateEarningBaseTreatment(prefix+".base_treatments.stamp_tax", earning.BaseTreatments.StampTax, from, to)...)
			}
			if earning.HasDatedBaseTreatment() && earning.EffectiveQuantityUnit() != EarningQuantityUnitWorkedDay {
				problems = append(problems, prefix+" dated base treatments require worked_day quantity_unit")
			}
		} else if earning.BaseTreatments != nil || earning.CashPayable != nil || earning.QuantityUnit != "" || earning.MaximumUnitAmount != nil || len(earning.RequiredClaimFacts) > 0 {
			problems = append(problems, prefix+" uses schema_version 2 earning fields")
		}
		problems = append(problems, validateClaimFactRequirements(prefix, earning.RequiredClaimFacts)...)
		if earning.RuleID == "" {
			problems = append(problems, "earning type "+earning.Code+" requires rule_id")
		}
		if earning.SourceID == "" {
			problems = append(problems, "earning type "+earning.Code+" requires source_id")
		} else if _, exists := sourceIDs[earning.SourceID]; !exists {
			problems = append(problems, "earning type "+earning.Code+" references unknown source_id "+earning.SourceID)
		}
		seenEarningSources := map[string]struct{}{earning.SourceID: {}}
		for _, sourceID := range earning.AdditionalSourceIDs {
			if _, duplicate := seenEarningSources[sourceID]; duplicate {
				problems = append(problems, prefix+".additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenEarningSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, prefix+".additional_source_ids references unknown source_id "+sourceID)
			}
		}
		if c.UsesStructuredEarnings() && earning.Code == "base_salary" {
			if !earning.IsCashPayable() || !earning.EmployerCost || earning.EffectiveQuantityUnit() != EarningQuantityUnitPayment {
				problems = append(problems, "base_salary must be a cash-payable employer cost with payment quantity")
			}
			for _, base := range []string{EarningBaseSGK, EarningBaseIncomeTax, EarningBaseStampTax} {
				if earning.BaseTreatment(base).Kind != EarningBaseTreatmentIncluded {
					problems = append(problems, "base_salary must be included in "+base+" base")
				}
			}
		}
	}
	if _, exists := earningCodes["base_salary"]; !exists {
		problems = append(problems, "earning_types must define base_salary")
	}

	if len(c.IncomeTaxDeductions) == 0 {
		if c.IncomeTaxDeductionLimits != nil {
			problems = append(problems, "income_tax_deduction_limits must be omitted when income_tax_deductions is empty")
		}
	} else if c.IncomeTaxDeductionLimits == nil {
		problems = append(problems, "income_tax_deduction_limits is required when income_tax_deductions is not empty")
	} else {
		limits := c.IncomeTaxDeductionLimits
		if limits.MonthlyGrossWageRate <= 0 || limits.MonthlyGrossWageRate > 1_000_000 {
			problems = append(problems, "income_tax_deduction_limits.monthly_gross_wage_rate must be between 0 and 1")
		}
		if limits.AnnualMinimumWageMultiplier <= 0 {
			problems = append(problems, "income_tax_deduction_limits.annual_minimum_wage_multiplier must be positive")
		} else if _, err := c.Parameters.MonthlyGrossMinimumWage.MulIntChecked(limits.AnnualMinimumWageMultiplier); err != nil {
			problems = append(problems, "income_tax_deduction_limits.annual_minimum_wage_multiplier produces an out-of-range amount")
		}
		if limits.RuleID == "" {
			problems = append(problems, "income_tax_deduction_limits.rule_id is required")
		}
		if limits.SourceID == "" {
			problems = append(problems, "income_tax_deduction_limits.source_id is required")
		} else if _, exists := sourceIDs[limits.SourceID]; !exists {
			problems = append(problems, "income_tax_deduction_limits.source_id references unknown source_id "+limits.SourceID)
		}
	}

	incomeTaxDeductionCodes := make(map[string]struct{}, len(c.IncomeTaxDeductions))
	for index, deduction := range c.IncomeTaxDeductions {
		prefix := fmt.Sprintf("income_tax_deductions[%d]", index)
		if deduction.Code == "" {
			problems = append(problems, prefix+".code is required")
		} else if _, duplicate := incomeTaxDeductionCodes[deduction.Code]; duplicate {
			problems = append(problems, "duplicate income tax deduction code "+deduction.Code)
		}
		incomeTaxDeductionCodes[deduction.Code] = struct{}{}
		if deduction.Description == "" {
			problems = append(problems, prefix+".description is required")
		}
		if deduction.Kind != IncomeTaxDeductionKindEmployeeInsurancePremium {
			problems = append(problems, prefix+".kind is not supported")
		}
		if deduction.EligibleRate <= 0 || deduction.EligibleRate > 1_000_000 {
			problems = append(problems, prefix+".eligible_rate must be between 0 and 1")
		}
		problems = append(problems, validateClaimFactRequirements(prefix, deduction.RequiredClaimFacts)...)
		validFrom, validFromErr := parseDate(deduction.ValidFrom)
		validTo, validToErr := parseDate(deduction.ValidTo)
		if validFromErr != nil {
			problems = append(problems, prefix+".valid_from must be YYYY-MM-DD")
		}
		if validToErr != nil {
			problems = append(problems, prefix+".valid_to must be YYYY-MM-DD")
		}
		if validFromErr == nil && validToErr == nil && validFrom.After(validTo) {
			problems = append(problems, prefix+".valid_from cannot be after valid_to")
		}
		if deduction.RuleID == "" {
			problems = append(problems, prefix+".rule_id is required")
		}
		if deduction.SourceID == "" {
			problems = append(problems, prefix+".source_id is required")
		} else if _, exists := sourceIDs[deduction.SourceID]; !exists {
			problems = append(problems, prefix+".source_id references unknown source_id "+deduction.SourceID)
		}
		seenSources := map[string]struct{}{deduction.SourceID: {}}
		for _, sourceID := range deduction.AdditionalSourceIDs {
			if _, duplicate := seenSources[sourceID]; duplicate {
				problems = append(problems, prefix+".additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, prefix+".additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	if len(c.EmployerBenefits) == 0 {
		if c.EmployerBenefitLimits != nil {
			problems = append(problems, "employer_benefit_limits must be omitted when employer_benefits is empty")
		}
	} else if c.EmployerBenefitLimits == nil {
		problems = append(problems, "employer_benefit_limits is required when employer_benefits is not empty")
	} else {
		limits := c.EmployerBenefitLimits
		if limits.SGKExemptionMinimumWageRate <= 0 || limits.SGKExemptionMinimumWageRate > 1_000_000 {
			problems = append(problems, "employer_benefit_limits.sgk_exemption_minimum_wage_rate must be between 0 and 1")
		}
		seenPriorities := make(map[string]struct{}, len(limits.AllowedTaxAllocationPriorities))
		for _, priority := range limits.AllowedTaxAllocationPriorities {
			switch priority {
			case TaxDeductionPriorityWageFirst, TaxDeductionPriorityPensionFirst:
			default:
				problems = append(problems, "employer_benefit_limits.allowed_tax_allocation_priorities contains unsupported value "+priority)
			}
			if _, duplicate := seenPriorities[priority]; duplicate {
				problems = append(problems, "employer_benefit_limits.allowed_tax_allocation_priorities contains duplicate value "+priority)
			}
			seenPriorities[priority] = struct{}{}
		}
		if len(seenPriorities) != 2 {
			problems = append(problems, "employer_benefit_limits.allowed_tax_allocation_priorities must contain both supported priorities")
		}
		if limits.RuleID == "" {
			problems = append(problems, "employer_benefit_limits.rule_id is required")
		}
		if limits.SourceID == "" {
			problems = append(problems, "employer_benefit_limits.source_id is required")
		} else if _, exists := sourceIDs[limits.SourceID]; !exists {
			problems = append(problems, "employer_benefit_limits.source_id references unknown source_id "+limits.SourceID)
		}
		if c.IncomeTaxDeductionLimits == nil {
			problems = append(problems, "income_tax_deduction_limits is required for employer-benefit tax allocation")
		}
	}

	employerBenefitCodes := make(map[string]struct{}, len(c.EmployerBenefits))
	seenEmployerBenefitKinds := make(map[string]struct{}, len(c.EmployerBenefits))
	for index, benefit := range c.EmployerBenefits {
		prefix := fmt.Sprintf("employer_benefits[%d]", index)
		if benefit.Code == "" {
			problems = append(problems, prefix+".code is required")
		} else if _, duplicate := employerBenefitCodes[benefit.Code]; duplicate {
			problems = append(problems, "duplicate employer benefit code "+benefit.Code)
		}
		employerBenefitCodes[benefit.Code] = struct{}{}
		if benefit.Description == "" {
			problems = append(problems, prefix+".description is required")
		}
		switch benefit.Kind {
		case EmployerBenefitKindPrivateHealthInsurance, EmployerBenefitKindPensionContribution:
			if _, duplicate := seenEmployerBenefitKinds[benefit.Kind]; duplicate {
				problems = append(problems, "employer benefit kind may be configured only once: "+benefit.Kind)
			}
			seenEmployerBenefitKinds[benefit.Kind] = struct{}{}
		default:
			problems = append(problems, prefix+".kind is not supported")
		}
		problems = append(problems, validateClaimFactRequirements(prefix, benefit.RequiredClaimFacts)...)
		validFrom, validFromErr := parseDate(benefit.ValidFrom)
		validTo, validToErr := parseDate(benefit.ValidTo)
		if validFromErr != nil {
			problems = append(problems, prefix+".valid_from must be YYYY-MM-DD")
		}
		if validToErr != nil {
			problems = append(problems, prefix+".valid_to must be YYYY-MM-DD")
		}
		if validFromErr == nil && validToErr == nil && validFrom.After(validTo) {
			problems = append(problems, prefix+".valid_from cannot be after valid_to")
		}
		if benefit.RuleID == "" {
			problems = append(problems, prefix+".rule_id is required")
		}
		if benefit.SourceID == "" {
			problems = append(problems, prefix+".source_id is required")
		} else if _, exists := sourceIDs[benefit.SourceID]; !exists {
			problems = append(problems, prefix+".source_id references unknown source_id "+benefit.SourceID)
		}
		seenSources := map[string]struct{}{benefit.SourceID: {}}
		for _, sourceID := range benefit.AdditionalSourceIDs {
			if _, duplicate := seenSources[sourceID]; duplicate {
				problems = append(problems, prefix+".additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, prefix+".additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	if len(c.PostTaxDeductions) == 0 {
		if c.PostTaxDeductionLimits != nil {
			problems = append(problems, "post_tax_deduction_limits must be omitted when post_tax_deductions is empty")
		}
	} else if c.PostTaxDeductionLimits == nil {
		problems = append(problems, "post_tax_deduction_limits is required when post_tax_deductions is not empty")
	} else {
		limits := c.PostTaxDeductionLimits
		if limits.OrdinaryGarnishmentMaximumNetRate <= 0 || limits.OrdinaryGarnishmentMaximumNetRate > 1_000_000 {
			problems = append(problems, "post_tax_deduction_limits.ordinary_garnishment_maximum_net_rate must be between 0 and 1")
		}
		if limits.RuleID == "" {
			problems = append(problems, "post_tax_deduction_limits.rule_id is required")
		}
		if limits.SourceID == "" {
			problems = append(problems, "post_tax_deduction_limits.source_id is required")
		} else if _, exists := sourceIDs[limits.SourceID]; !exists {
			problems = append(problems, "post_tax_deduction_limits.source_id references unknown source_id "+limits.SourceID)
		}
	}

	postTaxDeductionCodes := make(map[string]struct{}, len(c.PostTaxDeductions))
	for index, deduction := range c.PostTaxDeductions {
		prefix := fmt.Sprintf("post_tax_deductions[%d]", index)
		if deduction.Code == "" {
			problems = append(problems, prefix+".code is required")
		} else if _, duplicate := postTaxDeductionCodes[deduction.Code]; duplicate {
			problems = append(problems, "duplicate post-tax deduction code "+deduction.Code)
		}
		postTaxDeductionCodes[deduction.Code] = struct{}{}
		if deduction.Description == "" {
			problems = append(problems, prefix+".description is required")
		}
		switch deduction.Kind {
		case PostTaxDeductionKindAlimony, PostTaxDeductionKindOrdinaryGarnishment, PostTaxDeductionKindAdvanceRepayment, PostTaxDeductionKindPrivate:
		default:
			problems = append(problems, prefix+".kind is not supported")
		}
		if deduction.PriorityGroup < 0 {
			problems = append(problems, prefix+".priority_group cannot be negative")
		}
		seenCalculationKinds := make(map[string]struct{}, len(deduction.AllowedCalculationKinds))
		for _, kind := range deduction.AllowedCalculationKinds {
			switch kind {
			case PostTaxCalculationKindAmount, PostTaxCalculationKindRate:
			default:
				problems = append(problems, prefix+".allowed_calculation_kinds contains unsupported value "+kind)
			}
			if _, duplicate := seenCalculationKinds[kind]; duplicate {
				problems = append(problems, prefix+".allowed_calculation_kinds contains duplicate value "+kind)
			}
			seenCalculationKinds[kind] = struct{}{}
		}
		if len(seenCalculationKinds) == 0 {
			problems = append(problems, prefix+".allowed_calculation_kinds must not be empty")
		}
		problems = append(problems, validateClaimFactRequirements(prefix, deduction.RequiredClaimFacts)...)
		validFrom, validFromErr := parseDate(deduction.ValidFrom)
		validTo, validToErr := parseDate(deduction.ValidTo)
		if validFromErr != nil {
			problems = append(problems, prefix+".valid_from must be YYYY-MM-DD")
		}
		if validToErr != nil {
			problems = append(problems, prefix+".valid_to must be YYYY-MM-DD")
		}
		if validFromErr == nil && validToErr == nil && validFrom.After(validTo) {
			problems = append(problems, prefix+".valid_from cannot be after valid_to")
		}
		if deduction.RuleID == "" {
			problems = append(problems, prefix+".rule_id is required")
		}
		if deduction.SourceID == "" {
			problems = append(problems, prefix+".source_id is required")
		} else if _, exists := sourceIDs[deduction.SourceID]; !exists {
			problems = append(problems, prefix+".source_id references unknown source_id "+deduction.SourceID)
		}
		seenSources := map[string]struct{}{deduction.SourceID: {}}
		for _, sourceID := range deduction.AdditionalSourceIDs {
			if _, duplicate := seenSources[sourceID]; duplicate {
				problems = append(problems, prefix+".additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, prefix+".additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	if policy := c.TimekeepingPolicy; policy != nil {
		if policy.SalaryMonthDays <= 0 {
			problems = append(problems, "timekeeping_policy.salary_month_days must be positive")
		}
		if policy.MonthlyNormalHours <= 0 {
			problems = append(problems, "timekeeping_policy.monthly_normal_hours must be positive")
		}
		if policy.OvertimePayMultiplier <= 1_000_000 {
			problems = append(problems, "timekeeping_policy.overtime_pay_multiplier must be greater than 1")
		}
		if policy.ExtraHoursPayMultiplier <= 1_000_000 {
			problems = append(problems, "timekeeping_policy.extra_hours_pay_multiplier must be greater than 1")
		}
		if policy.AnnualOvertimeMaximumMinutes <= 0 {
			problems = append(problems, "timekeeping_policy.annual_overtime_maximum_minutes must be positive")
		}
		generatedCodes := []struct {
			field string
			code  string
		}{
			{field: "base_salary_earning_code", code: policy.BaseSalaryEarningCode},
			{field: "overtime_earning_code", code: policy.OvertimeEarningCode},
			{field: "extra_hours_earning_code", code: policy.ExtraHoursEarningCode},
		}
		seenGeneratedCodes := make(map[string]struct{}, len(generatedCodes))
		for _, generated := range generatedCodes {
			if generated.code == "" {
				problems = append(problems, "timekeeping_policy."+generated.field+" is required")
				continue
			}
			if _, duplicate := seenGeneratedCodes[generated.code]; duplicate {
				problems = append(problems, "timekeeping_policy generated earning codes must be distinct")
			}
			seenGeneratedCodes[generated.code] = struct{}{}
			if _, exists := c.EarningType(generated.code); !exists {
				problems = append(problems, "timekeeping_policy."+generated.field+" references unknown earning code "+generated.code)
			}
		}
		if policy.RuleID == "" {
			problems = append(problems, "timekeeping_policy.rule_id is required")
		}
		if policy.SourceID == "" {
			problems = append(problems, "timekeeping_policy.source_id is required")
		} else if _, exists := sourceIDs[policy.SourceID]; !exists {
			problems = append(problems, "timekeeping_policy.source_id references unknown source_id "+policy.SourceID)
		}
		seenSources := map[string]struct{}{policy.SourceID: {}}
		for _, sourceID := range policy.AdditionalSourceIDs {
			if _, duplicate := seenSources[sourceID]; duplicate {
				problems = append(problems, "timekeeping_policy.additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, "timekeeping_policy.additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	if policy := c.RetroactiveSGKPolicy; policy != nil {
		if !policy.WageUsesEarningPeriod {
			problems = append(problems, "retroactive_sgk_policy.wage_uses_earning_period must be true")
		}
		if policy.NonWageFollowingMonths < 0 {
			problems = append(problems, "retroactive_sgk_policy.non_wage_following_months cannot be negative")
		}
		if policy.RuleID == "" {
			problems = append(problems, "retroactive_sgk_policy.rule_id is required")
		}
		if policy.SourceID == "" {
			problems = append(problems, "retroactive_sgk_policy.source_id is required")
		} else if _, exists := sourceIDs[policy.SourceID]; !exists {
			problems = append(problems, "retroactive_sgk_policy.source_id references unknown source_id "+policy.SourceID)
		}
		seenSources := map[string]struct{}{policy.SourceID: {}}
		for _, sourceID := range policy.AdditionalSourceIDs {
			if _, duplicate := seenSources[sourceID]; duplicate {
				problems = append(problems, "retroactive_sgk_policy.additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, "retroactive_sgk_policy.additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	incentiveCodes := make(map[string]struct{}, len(c.Incentives))
	for index, incentive := range c.Incentives {
		prefix := fmt.Sprintf("incentives[%d]", index)
		if incentive.Code == "" {
			problems = append(problems, prefix+".code is required")
		} else {
			if _, exists := incentiveCodes[incentive.Code]; exists {
				problems = append(problems, "duplicate incentive code "+incentive.Code)
			}
			incentiveCodes[incentive.Code] = struct{}{}
		}
		if incentive.Description == "" {
			problems = append(problems, prefix+".description is required")
		}
		fixedRate := false
		switch incentive.Kind {
		case IncentiveKindEmployerLongTermRateReduction:
			fixedRate = true
			if len(incentive.AppliesTo) > 0 {
				problems = append(problems, prefix+".applies_to must be omitted for legacy employer_long_term_rate_reduction rules")
			}
		case IncentiveKindEmployerComponentRateReduction:
			fixedRate = true
			if len(incentive.AppliesTo) == 0 {
				problems = append(problems, prefix+".applies_to must contain at least one employer premium component")
			}
		case IncentiveKindEmployerRemainingBalanceCoverage:
			if len(incentive.AppliesTo) == 0 {
				problems = append(problems, prefix+".applies_to must contain at least one employer premium component")
			}
			if incentive.Rate != nil {
				problems = append(problems, prefix+".rate must be omitted for remaining balance coverage rules")
			}
		case IncentiveKindEmployerRemainingBalanceRateCoverage:
			if len(incentive.AppliesTo) == 0 {
				problems = append(problems, prefix+".applies_to must contain at least one employer premium component")
			}
			if incentive.Rate == nil || *incentive.Rate <= 0 || *incentive.Rate > 1_000_000 {
				problems = append(problems, prefix+".rate must be between 0 and 1 for remaining balance rate coverage rules")
			}
		default:
			problems = append(problems, prefix+".kind is not supported")
		}
		if fixedRate && (incentive.Rate == nil || *incentive.Rate <= 0) {
			problems = append(problems, prefix+".rate must be positive")
		}
		seenComponents := make(map[string]struct{}, len(incentive.TargetComponents()))
		for _, component := range incentive.TargetComponents() {
			baseRate, exists := c.EmployerRate(component)
			if !exists {
				problems = append(problems, prefix+".applies_to contains unknown employer premium component "+component)
				continue
			}
			if _, duplicate := seenComponents[component]; duplicate {
				problems = append(problems, prefix+".applies_to contains duplicate component "+component)
			}
			seenComponents[component] = struct{}{}
			if fixedRate && incentive.Rate != nil && *incentive.Rate > baseRate {
				problems = append(problems, prefix+".rate cannot exceed the base rate of "+component)
			}
		}
		problems = append(problems, validateClaimFactRequirements(prefix, incentive.RequiredClaimFacts)...)
		validFrom, validFromErr := parseDate(incentive.ValidFrom)
		validTo, validToErr := parseDate(incentive.ValidTo)
		if validFromErr != nil {
			problems = append(problems, prefix+".valid_from must be YYYY-MM-DD")
		}
		if validToErr != nil {
			problems = append(problems, prefix+".valid_to must be YYYY-MM-DD")
		}
		if validFromErr == nil && validToErr == nil && validFrom.After(validTo) {
			problems = append(problems, prefix+".valid_from cannot be after valid_to")
		}
		if incentive.MutuallyExclusiveGroup == "" {
			problems = append(problems, prefix+".mutually_exclusive_group is required")
		}
		if incentive.RuleID == "" {
			problems = append(problems, prefix+".rule_id is required")
		}
		if incentive.SourceID == "" {
			problems = append(problems, prefix+".source_id is required")
		} else if _, exists := sourceIDs[incentive.SourceID]; !exists {
			problems = append(problems, prefix+".source_id references unknown source_id "+incentive.SourceID)
		}
		seenIncentiveSources := map[string]struct{}{incentive.SourceID: {}}
		for _, sourceID := range incentive.AdditionalSourceIDs {
			if _, duplicate := seenIncentiveSources[sourceID]; duplicate {
				problems = append(problems, prefix+".additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenIncentiveSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, prefix+".additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	wageTaxCodes := make(map[string]struct{}, len(c.WageTaxIncentives))
	for index, incentive := range c.WageTaxIncentives {
		prefix := fmt.Sprintf("wage_tax_incentives[%d]", index)
		if incentive.Code == "" {
			problems = append(problems, prefix+".code is required")
		} else if _, duplicate := wageTaxCodes[incentive.Code]; duplicate {
			problems = append(problems, "duplicate wage tax incentive code "+incentive.Code)
		}
		wageTaxCodes[incentive.Code] = struct{}{}
		if incentive.Description == "" {
			problems = append(problems, prefix+".description is required")
		}
		if incentive.Kind != WageTaxIncentiveKindWithholdingRelief {
			problems = append(problems, prefix+".kind is not supported")
		}
		fixedRate := incentive.IncomeTaxReliefRate != nil
		factRates := incentive.IncomeTaxReliefRateFact != "" || len(incentive.IncomeTaxReliefRates) > 0
		if fixedRate == factRates {
			problems = append(problems, prefix+" must define exactly one fixed or fact-selected income tax relief rate")
		}
		if fixedRate && (*incentive.IncomeTaxReliefRate <= 0 || *incentive.IncomeTaxReliefRate > 1_000_000) {
			problems = append(problems, prefix+".income_tax_relief_rate must be between 0 and 1")
		}
		if factRates {
			if !validClaimFactCode(incentive.IncomeTaxReliefRateFact) {
				problems = append(problems, prefix+".income_tax_relief_rate_fact must use lower_snake_case")
			}
			if len(incentive.IncomeTaxReliefRates) == 0 {
				problems = append(problems, prefix+".income_tax_relief_rates must contain at least one rate")
			}
			var rateRequirement *ClaimFactRequirement
			for requirementIndex := range incentive.RequiredClaimFacts {
				if incentive.RequiredClaimFacts[requirementIndex].Code == incentive.IncomeTaxReliefRateFact {
					rateRequirement = &incentive.RequiredClaimFacts[requirementIndex]
					break
				}
			}
			if rateRequirement == nil || rateRequirement.Type != ClaimFactTypeEnum {
				problems = append(problems, prefix+".income_tax_relief_rate_fact must reference a required enum fact")
			} else {
				allowedRateValues := make(map[string]struct{}, len(rateRequirement.AllowedValues))
				for _, value := range rateRequirement.AllowedValues {
					allowedRateValues[value] = struct{}{}
					if _, exists := incentive.IncomeTaxReliefRates[value]; !exists {
						problems = append(problems, prefix+".income_tax_relief_rates is missing enum value "+value)
					}
				}
				for value := range incentive.IncomeTaxReliefRates {
					if _, exists := allowedRateValues[value]; !exists {
						problems = append(problems, prefix+".income_tax_relief_rates contains unknown enum value "+value)
					}
				}
			}
			for value, rate := range incentive.IncomeTaxReliefRates {
				if strings.TrimSpace(value) == "" || rate <= 0 || rate > 1_000_000 {
					problems = append(problems, prefix+".income_tax_relief_rates contains an invalid value")
				}
			}
		}
		if incentive.GrossLimitMinimumWageMultiplier <= 0 {
			problems = append(problems, prefix+".gross_limit_minimum_wage_multiplier must be positive")
		} else if _, err := c.Parameters.MonthlyGrossMinimumWage.MulIntChecked(incentive.GrossLimitMinimumWageMultiplier); err != nil {
			problems = append(problems, prefix+".gross_limit_minimum_wage_multiplier produces an out-of-range amount")
		}
		problems = append(problems, validateClaimFactRequirements(prefix, incentive.RequiredClaimFacts)...)
		validFrom, validFromErr := parseDate(incentive.ValidFrom)
		validTo, validToErr := parseDate(incentive.ValidTo)
		if validFromErr != nil {
			problems = append(problems, prefix+".valid_from must be YYYY-MM-DD")
		}
		if validToErr != nil {
			problems = append(problems, prefix+".valid_to must be YYYY-MM-DD")
		}
		if validFromErr == nil && validToErr == nil && validFrom.After(validTo) {
			problems = append(problems, prefix+".valid_from cannot be after valid_to")
		}
		if incentive.MutuallyExclusiveGroup == "" {
			problems = append(problems, prefix+".mutually_exclusive_group is required")
		}
		if incentive.RuleID == "" {
			problems = append(problems, prefix+".rule_id is required")
		}
		if incentive.SourceID == "" {
			problems = append(problems, prefix+".source_id is required")
		} else if _, exists := sourceIDs[incentive.SourceID]; !exists {
			problems = append(problems, prefix+".source_id references unknown source_id "+incentive.SourceID)
		}
		seenSources := map[string]struct{}{incentive.SourceID: {}}
		for _, sourceID := range incentive.AdditionalSourceIDs {
			if _, duplicate := seenSources[sourceID]; duplicate {
				problems = append(problems, prefix+".additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, prefix+".additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	supportCodes := make(map[string]struct{}, len(c.EmployerSupports))
	for index, support := range c.EmployerSupports {
		prefix := fmt.Sprintf("employer_supports[%d]", index)
		if support.Code == "" {
			problems = append(problems, prefix+".code is required")
		} else if _, duplicate := supportCodes[support.Code]; duplicate {
			problems = append(problems, "duplicate employer support code "+support.Code)
		}
		supportCodes[support.Code] = struct{}{}
		if support.Description == "" {
			problems = append(problems, prefix+".description is required")
		}
		if support.Kind != EmployerSupportKindPerEligiblePremiumDayCredit {
			problems = append(problems, prefix+".kind is not supported")
		}
		if support.Unit != EmployerSupportUnitEligiblePremiumDay {
			problems = append(problems, prefix+".unit must be eligible_premium_day")
		}
		if support.UnitAmount <= 0 {
			problems = append(problems, prefix+".unit_amount must be positive")
		} else if support.UnitAmount > c.Parameters.DailySGKBaseMinimum {
			problems = append(problems, prefix+".unit_amount cannot exceed daily_sgk_base_minimum")
		}
		problems = append(problems, validateClaimFactRequirements(prefix, support.RequiredClaimFacts)...)
		validFrom, validFromErr := parseDate(support.ValidFrom)
		validTo, validToErr := parseDate(support.ValidTo)
		if validFromErr != nil {
			problems = append(problems, prefix+".valid_from must be YYYY-MM-DD")
		}
		if validToErr != nil {
			problems = append(problems, prefix+".valid_to must be YYYY-MM-DD")
		}
		if validFromErr == nil && validToErr == nil && validFrom.After(validTo) {
			problems = append(problems, prefix+".valid_from cannot be after valid_to")
		}
		if support.RuleID == "" {
			problems = append(problems, prefix+".rule_id is required")
		}
		if support.SourceID == "" {
			problems = append(problems, prefix+".source_id is required")
		} else if _, exists := sourceIDs[support.SourceID]; !exists {
			problems = append(problems, prefix+".source_id references unknown source_id "+support.SourceID)
		}
		seenSupportSources := map[string]struct{}{support.SourceID: {}}
		for _, sourceID := range support.AdditionalSourceIDs {
			if _, duplicate := seenSupportSources[sourceID]; duplicate {
				problems = append(problems, prefix+".additional_source_ids contains duplicate source_id "+sourceID)
			}
			seenSupportSources[sourceID] = struct{}{}
			if _, exists := sourceIDs[sourceID]; !exists {
				problems = append(problems, prefix+".additional_source_ids references unknown source_id "+sourceID)
			}
		}
	}

	last := money.Money(0)
	lastOpen := false
	for index, bracket := range c.IncomeTaxBrackets {
		if bracket.Rate < 0 || bracket.Rate > 1_000_000 {
			problems = append(problems, fmt.Sprintf("income_tax_brackets[%d].rate is invalid", index))
		}
		if bracket.RuleID == "" {
			problems = append(problems, fmt.Sprintf("income_tax_brackets[%d].rule_id is required", index))
		}
		if bracket.SourceID == "" {
			problems = append(problems, fmt.Sprintf("income_tax_brackets[%d].source_id is required", index))
		} else if _, exists := sourceIDs[bracket.SourceID]; !exists {
			problems = append(problems, fmt.Sprintf("income_tax_brackets[%d] references unknown source_id %s", index, bracket.SourceID))
		}
		if bracket.UpTo == nil {
			if index != len(c.IncomeTaxBrackets)-1 {
				problems = append(problems, "an open-ended income tax bracket must be last")
			}
			lastOpen = true
			continue
		}
		if lastOpen || *bracket.UpTo <= last {
			problems = append(problems, fmt.Sprintf("income_tax_brackets[%d].up_to must be strictly increasing", index))
		}
		last = *bracket.UpTo
	}
	if len(c.IncomeTaxBrackets) == 0 || c.IncomeTaxBrackets[len(c.IncomeTaxBrackets)-1].UpTo != nil {
		problems = append(problems, "income_tax_brackets must end with an open-ended bracket")
	}

	for name, ref := range c.ruleRefs() {
		if ref.ID == "" {
			problems = append(problems, "rule_refs."+name+".id is required")
		}
		if ref.SourceID == "" {
			problems = append(problems, "rule_refs."+name+".source_id is required")
		} else if _, exists := sourceIDs[ref.SourceID]; !exists {
			problems = append(problems, "rule_refs."+name+" references unknown source_id "+ref.SourceID)
		}
	}

	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}

func validateEarningBaseTreatment(prefix string, treatment EarningBaseTreatment, configFrom, configTo time.Time) []string {
	var problems []string
	switch treatment.Kind {
	case EarningBaseTreatmentIncluded, EarningBaseTreatmentExcluded:
		if treatment.ExemptionPerUnit != 0 {
			problems = append(problems, prefix+".exemption_per_unit must be omitted")
		}
		if len(treatment.Periods) > 0 {
			problems = append(problems, prefix+".periods must be omitted")
		}
	case EarningBaseTreatmentPerUnitExemption:
		if treatment.ExemptionPerUnit <= 0 {
			problems = append(problems, prefix+".exemption_per_unit must be positive")
		}
		if len(treatment.Periods) > 0 {
			problems = append(problems, prefix+".periods must be omitted")
		}
	case EarningBaseTreatmentDatedPerUnitExemption:
		if treatment.ExemptionPerUnit != 0 {
			problems = append(problems, prefix+".exemption_per_unit must be omitted")
		}
		if len(treatment.Periods) == 0 {
			problems = append(problems, prefix+".periods must contain at least one period")
			break
		}
		var previousTo time.Time
		for index, period := range treatment.Periods {
			periodPrefix := fmt.Sprintf("%s.periods[%d]", prefix, index)
			periodFrom, fromErr := parseDate(period.ValidFrom)
			periodTo, toErr := parseDate(period.ValidTo)
			if fromErr != nil {
				problems = append(problems, periodPrefix+".valid_from must be YYYY-MM-DD")
			}
			if toErr != nil {
				problems = append(problems, periodPrefix+".valid_to must be YYYY-MM-DD")
			}
			if period.ExemptionPerUnit <= 0 {
				problems = append(problems, periodPrefix+".exemption_per_unit must be positive")
			}
			if fromErr != nil || toErr != nil {
				continue
			}
			if periodFrom.After(periodTo) {
				problems = append(problems, periodPrefix+".valid_from cannot be after valid_to")
				continue
			}
			if index == 0 {
				if !configFrom.IsZero() && !periodFrom.Equal(configFrom) {
					problems = append(problems, prefix+".periods must start at config valid_from")
				}
			} else if !periodFrom.Equal(previousTo.AddDate(0, 0, 1)) {
				problems = append(problems, periodPrefix+" must immediately follow the previous period")
			}
			previousTo = periodTo
		}
		if !configTo.IsZero() && !previousTo.IsZero() && !previousTo.Equal(configTo) {
			problems = append(problems, prefix+".periods must end at config valid_to")
		}
	default:
		problems = append(problems, prefix+".kind is not supported")
	}
	return problems
}

func validateClaimFactRequirements(prefix string, requirements []ClaimFactRequirement) []string {
	var problems []string
	seenClaimFacts := make(map[string]struct{}, len(requirements))
	for factIndex, requirement := range requirements {
		factPrefix := fmt.Sprintf("%s.required_claim_facts[%d]", prefix, factIndex)
		if !validClaimFactCode(requirement.Code) {
			problems = append(problems, factPrefix+".code must use lower_snake_case")
		} else if _, duplicate := seenClaimFacts[requirement.Code]; duplicate {
			problems = append(problems, factPrefix+".code is duplicated")
		}
		seenClaimFacts[requirement.Code] = struct{}{}
		switch requirement.Type {
		case ClaimFactTypeBoolean:
			if requirement.ExpectedBoolean == nil {
				problems = append(problems, factPrefix+".expected_boolean is required for boolean facts")
			}
			if len(requirement.AllowedValues) > 0 {
				problems = append(problems, factPrefix+".allowed_values must be omitted for boolean facts")
			}
		case ClaimFactTypeEnum:
			if requirement.ExpectedBoolean != nil {
				problems = append(problems, factPrefix+".expected_boolean must be omitted for enum facts")
			}
			if len(requirement.AllowedValues) == 0 {
				problems = append(problems, factPrefix+".allowed_values must contain at least one value for enum facts")
			}
			seenValues := make(map[string]struct{}, len(requirement.AllowedValues))
			for _, value := range requirement.AllowedValues {
				if strings.TrimSpace(value) == "" {
					problems = append(problems, factPrefix+".allowed_values cannot contain blank values")
				}
				if _, duplicate := seenValues[value]; duplicate {
					problems = append(problems, factPrefix+".allowed_values contains duplicate value "+value)
				}
				seenValues[value] = struct{}{}
			}
		default:
			problems = append(problems, factPrefix+".type must be boolean or enum")
		}
	}
	return problems
}

func (c Config) ruleRefs() map[string]RuleRef {
	return map[string]RuleRef{
		"employee_sgk":                      c.RuleRefs.EmployeeSGK,
		"employee_unemployment":             c.RuleRefs.EmployeeUnemployment,
		"employer_long_term":                c.RuleRefs.EmployerLongTerm,
		"employer_health":                   c.RuleRefs.EmployerHealth,
		"employer_short_term":               c.RuleRefs.EmployerShortTerm,
		"employer_unemployment":             c.RuleRefs.EmployerUnemployment,
		"employer_total_cost":               c.RuleRefs.EmployerTotalCost,
		"income_tax":                        c.RuleRefs.IncomeTax,
		"minimum_wage_income_tax_exemption": c.RuleRefs.MinimumWageIncomeTaxExemption,
		"stamp_tax":                         c.RuleRefs.StampTax,
		"minimum_wage_stamp_tax_exemption":  c.RuleRefs.MinimumWageStampTaxExemption,
	}
}

func (c Config) RuleRef(name string) RuleRef {
	return c.ruleRefs()[name]
}

func (c Config) EarningType(code string) (EarningType, bool) {
	for _, earning := range c.EarningTypes {
		if earning.Code == code {
			return earning, true
		}
	}
	return EarningType{}, false
}

func (c Config) Incentive(code string) (IncentiveRule, bool) {
	for _, incentive := range c.Incentives {
		if incentive.Code == code {
			return incentive, true
		}
	}
	return IncentiveRule{}, false
}

func (c Config) IncomeTaxDeduction(code string) (IncomeTaxDeductionRule, bool) {
	for _, deduction := range c.IncomeTaxDeductions {
		if deduction.Code == code {
			return deduction, true
		}
	}
	return IncomeTaxDeductionRule{}, false
}

func (c Config) EmployerBenefit(code string) (EmployerBenefitRule, bool) {
	for _, benefit := range c.EmployerBenefits {
		if benefit.Code == code {
			return benefit, true
		}
	}
	return EmployerBenefitRule{}, false
}

func (c Config) PostTaxDeduction(code string) (PostTaxDeductionRule, bool) {
	for _, deduction := range c.PostTaxDeductions {
		if deduction.Code == code {
			return deduction, true
		}
	}
	return PostTaxDeductionRule{}, false
}

func (c Config) WageTaxIncentive(code string) (WageTaxIncentiveRule, bool) {
	for _, incentive := range c.WageTaxIncentives {
		if incentive.Code == code {
			return incentive, true
		}
	}
	return WageTaxIncentiveRule{}, false
}

func (c Config) EmployerSupport(code string) (EmployerSupportRule, bool) {
	for _, support := range c.EmployerSupports {
		if support.Code == code {
			return support, true
		}
	}
	return EmployerSupportRule{}, false
}

func (c Config) Source(id string) Source {
	for _, source := range c.Sources {
		if source.ID == id {
			return source
		}
	}
	return Source{}
}

func (c Config) EmployerRate(component string) (money.Rate, bool) {
	switch component {
	case EmployerComponentLongTerm:
		return c.Parameters.EmployerLongTermRate, true
	case EmployerComponentHealth:
		return c.Parameters.EmployerHealthRate, true
	case EmployerComponentShortTerm:
		return c.Parameters.EmployerShortTermRate, true
	case EmployerComponentUnemployment:
		return c.Parameters.EmployerUnemploymentRate, true
	default:
		return 0, false
	}
}

func (c Config) PeriodSupported(period string) bool {
	start, err := time.Parse("2006-01", period)
	if err != nil {
		return false
	}
	from, fromErr := parseDate(c.ValidFrom)
	to, toErr := parseDate(c.ValidTo)
	if fromErr != nil || toErr != nil {
		return false
	}
	return !start.Before(time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, time.UTC)) &&
		!start.After(time.Date(to.Year(), to.Month(), 1, 0, 0, 0, 0, time.UTC))
}

func SortedBrackets(brackets []IncomeTaxBracket) []IncomeTaxBracket {
	copyOf := append([]IncomeTaxBracket(nil), brackets...)
	sort.SliceStable(copyOf, func(i, j int) bool {
		if copyOf[i].UpTo == nil {
			return false
		}
		if copyOf[j].UpTo == nil {
			return true
		}
		return *copyOf[i].UpTo < *copyOf[j].UpTo
	})
	return copyOf
}

func parseDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", value)
}

func validClaimFactCode(code string) bool {
	if code == "" || code[0] < 'a' || code[0] > 'z' {
		return false
	}
	for index := 1; index < len(code); index++ {
		character := code[index]
		if (character < 'a' || character > 'z') && (character < '0' || character > '9') && character != '_' {
			return false
		}
	}
	return true
}
