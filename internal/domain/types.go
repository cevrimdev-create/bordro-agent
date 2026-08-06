package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"

	"github.com/cevrim/bordro-agent/internal/money"
)

type CalculationInput struct {
	ProfileID                      string                    `json:"profile_id"`
	RuleSetVersion                 string                    `json:"rule_set_version"`
	SalaryInputMode                SalaryInputMode           `json:"salary_input_mode,omitempty"`
	Period                         string                    `json:"period"`
	PaymentDate                    string                    `json:"payment_date"`
	Company                        CompanyFacts              `json:"company"`
	Employee                       EmployeeFacts             `json:"employee"`
	Earnings                       []Earning                 `json:"earnings"`
	IncomeTaxDeductions            []IncomeTaxDeductionClaim `json:"income_tax_deductions"`
	EmployerBenefits               []EmployerBenefitClaim    `json:"employer_benefits"`
	TaxDeductionAllocationPriority string                    `json:"tax_deduction_allocation_priority,omitempty"`
	PostTaxDeductions              []PostTaxDeductionClaim   `json:"post_tax_deductions"`
	Timekeeping                    *TimekeepingInput         `json:"timekeeping,omitempty"`
	Incentives                     []IncentiveClaim          `json:"incentives"`
	WageTaxIncentives              []WageTaxIncentiveClaim   `json:"wage_tax_incentives"`
	EmployerSupports               []EmployerSupportClaim    `json:"employer_supports"`
	PriorState                     PriorState                `json:"prior_state"`
	jsonPresence                   *calculationInputJSONPresence

	// Internal calculation adjustments are populated only by the engine while
	// solving employer-paid net benefits. They are deliberately absent from the
	// JSON contract and cannot be supplied by API callers.
	InternalCashGrossAdjustment      money.Money                           `json:"-"`
	InternalEmployerGrossAdjustment  money.Money                           `json:"-"`
	InternalRawSGKBaseAdjustment     money.Money                           `json:"-"`
	InternalIncomeTaxGrossAdjustment money.Money                           `json:"-"`
	InternalStampTaxGrossAdjustment  money.Money                           `json:"-"`
	InternalIncomeTaxDeductions      []InternalIncomeTaxDeductionCandidate `json:"-"`
	InternalSharedLimitReservations  []InternalSharedLimitReservation      `json:"-"`
}

// SalaryInputMode controls how the base salary amount is interpreted. The
// empty value is kept as a backwards-compatible alias for gross input.
type SalaryInputMode string

const (
	SalaryInputModeGross SalaryInputMode = "gross"
	SalaryInputModeNet   SalaryInputMode = "net"
)

func (in CalculationInput) EffectiveSalaryInputMode() SalaryInputMode {
	if in.SalaryInputMode == "" {
		return SalaryInputModeGross
	}
	return in.SalaryInputMode
}

// BatchCalculationInput groups a complete workplace-period calculation set.
// It remains stateless: all employee inputs and workplace-level reconciliation
// totals are supplied by the caller on every request.
type BatchCalculationInput struct {
	WorkplaceID                    string                               `json:"workplace_id"`
	Calculations                   []CalculationInput                   `json:"calculations"`
	EmployerSupportReconciliations []EmployerSupportReconciliationInput `json:"employer_support_reconciliations"`
}

// EmployerSupportReconciliationInput declares the legally eligible workplace
// total that employee-level support allocations must exactly consume.
type EmployerSupportReconciliationInput struct {
	Code                         string `json:"code"`
	WorkplaceEligiblePremiumDays int    `json:"workplace_eligible_premium_days"`
	CompleteAllocationConfirmed  bool   `json:"complete_allocation_confirmed"`
}

// RetroactiveSGKAllocationInput allocates an already-classified SGK-includable
// gross amount across explicit period capacities. It does not retain prior
// payrolls or amend declarations; the caller supplies the authoritative bases.
type RetroactiveSGKAllocationInput struct {
	ProfileID            string                      `json:"profile_id"`
	RuleSetVersion       string                      `json:"rule_set_version"`
	PaymentKind          string                      `json:"payment_kind"`
	Amount               money.Money                 `json:"amount"`
	EarningPeriod        string                      `json:"earning_period"`
	PaymentPeriod        string                      `json:"payment_period"`
	EligibilityConfirmed bool                        `json:"eligibility_confirmed"`
	Periods              []RetroactiveSGKPeriodInput `json:"periods"`
}

type RetroactiveSGKPeriodInput struct {
	Period          string      `json:"period"`
	PremiumDays     int         `json:"premium_days"`
	ExistingSGKBase money.Money `json:"existing_sgk_base"`
}

type calculationInputJSONPresence struct {
	companyManufacturing           bool
	employeeRetiredOrSGDP          bool
	earningAmounts                 []bool
	priorAsOfPeriod                bool
	priorIncomeTaxBase             bool
	priorMinimumWageTaxBase        bool
	priorInsurancePensionDeduction bool
}

// UnmarshalJSON keeps the distinction between a field omitted by a JSON caller
// and an explicit zero, false, or empty-string value. Programmatically-created
// CalculationInput values already express their zero values explicitly and do
// not need this transport-level presence metadata.
func (in *CalculationInput) UnmarshalJSON(data []byte) error {
	type inputWithoutMethods CalculationInput
	var decoded inputWithoutMethods
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("calculation input must contain one JSON object")
	}

	var raw struct {
		Company    map[string]json.RawMessage   `json:"company"`
		Employee   map[string]json.RawMessage   `json:"employee"`
		Earnings   []map[string]json.RawMessage `json:"earnings"`
		PriorState map[string]json.RawMessage   `json:"prior_state"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	presence := &calculationInputJSONPresence{
		earningAmounts: make([]bool, len(raw.Earnings)),
	}
	_, presence.companyManufacturing = raw.Company["manufacturing"]
	_, presence.employeeRetiredOrSGDP = raw.Employee["retired_or_sgdp"]
	for index, earning := range raw.Earnings {
		_, presence.earningAmounts[index] = earning["amount"]
	}
	_, presence.priorAsOfPeriod = raw.PriorState["as_of_period"]
	_, presence.priorIncomeTaxBase = raw.PriorState["cumulative_income_tax_base_before_period"]
	_, presence.priorMinimumWageTaxBase = raw.PriorState["cumulative_minimum_wage_tax_base_before_period"]
	_, presence.priorInsurancePensionDeduction = raw.PriorState["cumulative_insurance_pension_deduction_before_period"]

	*in = CalculationInput(decoded)
	in.jsonPresence = presence
	return nil
}

// HasExplicitInsurancePensionDeductionState reports whether a JSON caller
// explicitly supplied the annual insurance/BES shared-limit state. Older rule
// packages do not require the field; programmatic callers have no presence
// ambiguity and are treated as explicit.
func (in CalculationInput) HasExplicitInsurancePensionDeductionState() bool {
	return in.jsonPresence == nil || in.jsonPresence.priorInsurancePensionDeduction
}

func (in CalculationInput) MissingRequiredJSONFields() []string {
	if in.jsonPresence == nil {
		return nil
	}

	missing := make([]string, 0, 6)
	if !in.jsonPresence.companyManufacturing {
		missing = append(missing, "company.manufacturing")
	}
	if !in.jsonPresence.employeeRetiredOrSGDP {
		missing = append(missing, "employee.retired_or_sgdp")
	}
	for index, present := range in.jsonPresence.earningAmounts {
		if !present {
			missing = append(missing, fmt.Sprintf("earnings[%d].amount", index))
		}
	}
	if !in.jsonPresence.priorAsOfPeriod {
		missing = append(missing, "prior_state.as_of_period")
	}
	if !in.jsonPresence.priorIncomeTaxBase {
		missing = append(missing, "prior_state.cumulative_income_tax_base_before_period")
	}
	if !in.jsonPresence.priorMinimumWageTaxBase {
		missing = append(missing, "prior_state.cumulative_minimum_wage_tax_base_before_period")
	}
	return missing
}

type CompanyFacts struct {
	Sector                    string `json:"sector"`
	Manufacturing             bool   `json:"manufacturing"`
	TechnologyDevelopmentZone bool   `json:"technology_development_zone"`
	ResearchDesignCenter      bool   `json:"research_design_center"`
}

type EmployeeFacts struct {
	OpaqueID         string `json:"opaque_id"`
	InsuranceProfile string `json:"insurance_profile"`
	EmploymentStart  string `json:"employment_start"`
	EmploymentEnd    string `json:"employment_end"`
	Days             int    `json:"days"`
	Hours            int    `json:"hours"`
	RetiredOrSGDP    bool   `json:"retired_or_sgdp"`
}

type Earning struct {
	Code     string                    `json:"code"`
	Amount   money.Money               `json:"amount"`
	Quantity int64                     `json:"quantity"`
	Facts    map[string]ClaimFactValue `json:"facts,omitempty"`
	Segments []EarningSegment          `json:"segments,omitempty"`
}

// IncomeTaxDeductionClaim carries a premium paid by the employee and already
// verified by the caller. It reduces only the wage income-tax base; the engine
// does not collect the premium from net pay or retain policy documents.
type IncomeTaxDeductionClaim struct {
	Code                 string                    `json:"code"`
	EligibilityConfirmed bool                      `json:"eligibility_confirmed"`
	PremiumAmount        money.Money               `json:"premium_amount"`
	Facts                map[string]ClaimFactValue `json:"facts,omitempty"`
}

// EmployerBenefitClaim represents an amount paid directly by the employer for
// the employee. The amount is the actual net premium/contribution paid to the
// provider; gross-up and statutory allocations are calculated by the engine.
type EmployerBenefitClaim struct {
	Code                 string                    `json:"code"`
	EligibilityConfirmed bool                      `json:"eligibility_confirmed"`
	Amount               money.Money               `json:"amount"`
	Facts                map[string]ClaimFactValue `json:"facts,omitempty"`
}

// PostTaxDeductionClaim carries only a normalized deduction instruction. Court
// file numbers, bank details and other evidence remain outside the stateless
// calculation service.
type PostTaxDeductionClaim struct {
	Code                 string                    `json:"code"`
	EligibilityConfirmed bool                      `json:"eligibility_confirmed"`
	Priority             int                       `json:"priority"`
	Amount               *money.Money              `json:"amount,omitempty"`
	Rate                 *money.Rate               `json:"rate,omitempty"`
	Facts                map[string]ClaimFactValue `json:"facts,omitempty"`
}

// TimekeepingInput is a normalized payroll-period summary. The caller remains
// responsible for attendance evidence and for classifying hours from weekly
// records; the engine only applies the published config arithmetic.
type TimekeepingInput struct {
	MonthlyGrossSalary              money.Money `json:"monthly_gross_salary"`
	MonthlyNetSalary                money.Money `json:"monthly_net_salary,omitempty"`
	WorkedDays                      int         `json:"worked_days"`
	PaidDays                        int         `json:"paid_days"`
	UnpaidDays                      int         `json:"unpaid_days"`
	OvertimeMinutes                 int         `json:"overtime_minutes"`
	ExtraHoursMinutes               int         `json:"extra_hours_minutes"`
	PriorAnnualOvertimeMinutes      *int        `json:"prior_annual_overtime_minutes"`
	AttendanceConfirmed             bool        `json:"attendance_confirmed"`
	OvertimeClassificationConfirmed bool        `json:"overtime_classification_confirmed"`
}

// InternalIncomeTaxDeductionCandidate lets the employer-benefit solver share
// the existing monthly/annual limit without exposing synthetic claims through
// the public request schema.
type InternalIncomeTaxDeductionCandidate struct {
	Code          string
	Description   string
	PremiumAmount money.Money
	EligibleRate  money.Rate
	RuleID        string
	SourceIDs     []string
}

// InternalSharedLimitReservation consumes the same GVK monthly/annual limit as
// wage insurance deductions without reducing the employee's wage-tax base.
// Employer BES business-profit deductions use this allocation.
type InternalSharedLimitReservation struct {
	Code        string
	Description string
	Amount      money.Money
	RuleID      string
	SourceIDs   []string
}

// EarningSegment allocates a worked-day earning to a date range. It is needed
// when a rule changes inside a payroll month and the engine cannot infer how
// many of the caller-provided worked days fall on either side of the boundary.
type EarningSegment struct {
	ValidFrom string `json:"valid_from"`
	ValidTo   string `json:"valid_to"`
	Quantity  int64  `json:"quantity"`
}

// IncentiveClaim is a caller-provided, already-reviewed eligibility claim.
// The stateless engine does not discover or prove legal eligibility itself.
type IncentiveClaim struct {
	Code                 string                    `json:"code"`
	EligibilityConfirmed bool                      `json:"eligibility_confirmed"`
	EligiblePremiumBase  money.Money               `json:"eligible_premium_base,omitempty"`
	Facts                map[string]ClaimFactValue `json:"facts,omitempty"`
}

// WageTaxIncentiveClaim carries the exact gross wage amount that an external
// compliance process has allocated to an eligible 4691/5746 activity. The
// engine applies the configured statutory cap and tax formula; it does not
// infer eligible work from time sheets or project documents.
type WageTaxIncentiveClaim struct {
	Code                 string                    `json:"code"`
	EligibilityConfirmed bool                      `json:"eligibility_confirmed"`
	EligibleGrossAmount  money.Money               `json:"eligible_gross_amount"`
	Facts                map[string]ClaimFactValue `json:"facts,omitempty"`
}

// EmployerSupportClaim carries a caller-allocated portion of a workplace-level
// support. The caller remains responsible for reconciling allocated days with
// the workplace's legally eligible total before confirming the claim.
type EmployerSupportClaim struct {
	Code                         string                    `json:"code"`
	EligibilityConfirmed         bool                      `json:"eligibility_confirmed"`
	AllocatedEligiblePremiumDays int                       `json:"allocated_eligible_premium_days"`
	Facts                        map[string]ClaimFactValue `json:"facts,omitempty"`
}

type ClaimFactKind string

const (
	ClaimFactBoolean ClaimFactKind = "boolean"
	ClaimFactEnum    ClaimFactKind = "enum"
)

type ClaimFactValue struct {
	kind         ClaimFactKind
	booleanValue bool
	enumValue    string
}

func BooleanClaimFact(value bool) ClaimFactValue {
	return ClaimFactValue{kind: ClaimFactBoolean, booleanValue: value}
}

func EnumClaimFact(value string) ClaimFactValue {
	return ClaimFactValue{kind: ClaimFactEnum, enumValue: value}
}

func (v ClaimFactValue) Kind() ClaimFactKind {
	return v.kind
}

func (v ClaimFactValue) Boolean() (bool, bool) {
	return v.booleanValue, v.kind == ClaimFactBoolean
}

func (v ClaimFactValue) Enum() (string, bool) {
	return v.enumValue, v.kind == ClaimFactEnum
}

func (v ClaimFactValue) MarshalJSON() ([]byte, error) {
	switch v.kind {
	case ClaimFactBoolean:
		return json.Marshal(v.booleanValue)
	case ClaimFactEnum:
		return json.Marshal(v.enumValue)
	default:
		return nil, fmt.Errorf("claim fact value has no supported type")
	}
}

func (v *ClaimFactValue) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if bytes.Equal(data, []byte("true")) || bytes.Equal(data, []byte("false")) {
		var value bool
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		*v = BooleanClaimFact(value)
		return nil
	}
	if len(data) > 0 && data[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		*v = EnumClaimFact(value)
		return nil
	}
	return fmt.Errorf("claim fact value must be a boolean or string")
}

type PriorState struct {
	Year                                            int         `json:"year"`
	AsOfPeriod                                      string      `json:"as_of_period"`
	CumulativeIncomeTaxBaseBeforePeriod             money.Money `json:"cumulative_income_tax_base_before_period"`
	CumulativeMinimumWageTaxBaseBeforePeriod        money.Money `json:"cumulative_minimum_wage_tax_base_before_period"`
	CumulativeInsurancePensionDeductionBeforePeriod money.Money `json:"cumulative_insurance_pension_deduction_before_period"`
}

type CalculationResult struct {
	ProfileID                       string                                 `json:"profile_id"`
	RuleSetVersion                  string                                 `json:"rule_set_version"`
	RuleSetSHA256                   string                                 `json:"rule_set_sha256"`
	Period                          string                                 `json:"period"`
	EmployeeID                      string                                 `json:"employee_id"`
	SalaryInputMode                 SalaryInputMode                        `json:"salary_input_mode"`
	NetSalaryTarget                 *money.Money                           `json:"net_salary_target,omitempty"`
	GrossTotal                      money.Money                            `json:"gross_total"`
	Earnings                        []EarningLineItem                      `json:"earnings"`
	IncomeTaxDeductions             []IncomeTaxDeductionLineItem           `json:"income_tax_deductions"`
	EmployerBenefits                []EmployerBenefitLineItem              `json:"employer_benefits"`
	PostTaxDeductions               []PostTaxDeductionLineItem             `json:"post_tax_deductions"`
	Timekeeping                     *TimekeepingDerivation                 `json:"timekeeping,omitempty"`
	Bases                           Bases                                  `json:"bases"`
	EmployeeDeductions              []LineItem                             `json:"employee_deductions"`
	EmployerCosts                   []LineItem                             `json:"employer_costs"`
	EmployerIncentives              []LineItem                             `json:"employer_incentives"`
	EmployerTaxIncentives           []WageTaxIncentiveLineItem             `json:"employer_tax_incentives"`
	EmployerSupports                []EmployerSupportLineItem              `json:"employer_supports"`
	Taxes                           []LineItem                             `json:"taxes"`
	NetPay                          money.Money                            `json:"net_pay"`
	NetPayBeforePostTaxDeductions   money.Money                            `json:"net_pay_before_post_tax_deductions"`
	NextState                       PriorState                             `json:"next_state"`
	Explanations                    []string                               `json:"explanations"`
	Warnings                        []Warning                              `json:"warnings"`
	RuleTrace                       []RuleTrace                            `json:"rule_trace"`
	InternalSharedLimitReservations []InternalSharedLimitReservationResult `json:"-"`
}

type InternalSharedLimitReservationResult struct {
	Code            string
	RequestedAmount money.Money
	AppliedAmount   money.Money
	UnappliedAmount money.Money
}

// EmployerBenefitLineItem separates the provider payment, payroll gross-up,
// SGK exemption and GVK allocation so no one total is mistaken for another.
type EmployerBenefitLineItem struct {
	Code                          string      `json:"code"`
	Description                   string      `json:"description"`
	PaidAmount                    money.Money `json:"paid_amount"`
	TaxableNetBenefitAmount       money.Money `json:"taxable_net_benefit_amount"`
	GrossedUpWageAmount           money.Money `json:"grossed_up_wage_amount"`
	GrossUpAmount                 money.Money `json:"gross_up_amount"`
	SGKExemptAmount               money.Money `json:"sgk_exempt_amount"`
	SGKBaseAmount                 money.Money `json:"sgk_base_amount"`
	WageIncomeTaxDeductionAmount  money.Money `json:"wage_income_tax_deduction_amount"`
	BusinessProfitDeductionAmount money.Money `json:"business_profit_deduction_amount"`
	BusinessProfitUnappliedAmount money.Money `json:"business_profit_unapplied_amount"`
	RuleID                        string      `json:"rule_id"`
	SourceIDs                     []string    `json:"source_ids"`
}

type PostTaxDeductionLineItem struct {
	Code            string      `json:"code"`
	Description     string      `json:"description"`
	Priority        int         `json:"priority"`
	CalculationKind string      `json:"calculation_kind"`
	RequestedAmount money.Money `json:"requested_amount"`
	AppliedAmount   money.Money `json:"applied_amount"`
	UnappliedAmount money.Money `json:"unapplied_amount"`
	DeductionBase   money.Money `json:"deduction_base"`
	AppliedRate     *money.Rate `json:"applied_rate,omitempty"`
	RuleID          string      `json:"rule_id"`
	SourceIDs       []string    `json:"source_ids"`
}

type TimekeepingDerivation struct {
	MonthlyGrossSalary           money.Money `json:"monthly_gross_salary"`
	WorkedDays                   int         `json:"worked_days"`
	PaidDays                     int         `json:"paid_days"`
	PaidNonWorkDays              int         `json:"paid_non_work_days"`
	UnpaidDays                   int         `json:"unpaid_days"`
	DailyWage                    money.Money `json:"daily_wage"`
	NormalHourlyWage             money.Money `json:"normal_hourly_wage"`
	BaseSalaryAmount             money.Money `json:"base_salary_amount"`
	OvertimeMinutes              int         `json:"overtime_minutes"`
	OvertimePayMultiplier        money.Rate  `json:"overtime_pay_multiplier"`
	OvertimePayAmount            money.Money `json:"overtime_pay_amount"`
	ExtraHoursMinutes            int         `json:"extra_hours_minutes"`
	ExtraHoursPayMultiplier      money.Rate  `json:"extra_hours_pay_multiplier"`
	ExtraHoursPayAmount          money.Money `json:"extra_hours_pay_amount"`
	PriorAnnualOvertimeMinutes   int         `json:"prior_annual_overtime_minutes"`
	NextAnnualOvertimeMinutes    int         `json:"next_annual_overtime_minutes"`
	AnnualOvertimeMaximumMinutes int         `json:"annual_overtime_maximum_minutes"`
	GeneratedEarningCodes        []string    `json:"generated_earning_codes"`
	RuleID                       string      `json:"rule_id"`
	SourceIDs                    []string    `json:"source_ids"`
}

type IncomeTaxDeductionLineItem struct {
	Code                       string      `json:"code"`
	Description                string      `json:"description"`
	PremiumAmount              money.Money `json:"premium_amount"`
	EligibleRate               money.Rate  `json:"eligible_rate"`
	EligibleAmount             money.Money `json:"eligible_amount"`
	AppliedAmount              money.Money `json:"applied_amount"`
	UnappliedAmount            money.Money `json:"unapplied_amount"`
	MonthlyGrossWageLimit      money.Money `json:"monthly_gross_wage_limit"`
	AnnualLimitRemainingBefore money.Money `json:"annual_limit_remaining_before"`
	RuleID                     string      `json:"rule_id"`
	SourceIDs                  []string    `json:"source_ids"`
}

type EarningLineItem struct {
	Code                  string                   `json:"code"`
	Description           string                   `json:"description"`
	QuantityUnit          string                   `json:"quantity_unit"`
	Quantity              int64                    `json:"quantity"`
	UnitAmount            money.Money              `json:"unit_amount"`
	TotalAmount           money.Money              `json:"total_amount"`
	CashPayable           bool                     `json:"cash_payable"`
	CashPayableAmount     money.Money              `json:"cash_payable_amount"`
	EmployerCostAmount    money.Money              `json:"employer_cost_amount"`
	SGKBaseAmount         money.Money              `json:"sgk_base_amount"`
	SGKExemptAmount       money.Money              `json:"sgk_exempt_amount"`
	IncomeTaxBaseAmount   money.Money              `json:"income_tax_base_amount"`
	IncomeTaxExemptAmount money.Money              `json:"income_tax_exempt_amount"`
	StampTaxBaseAmount    money.Money              `json:"stamp_tax_base_amount"`
	StampTaxExemptAmount  money.Money              `json:"stamp_tax_exempt_amount"`
	Segments              []EarningSegmentLineItem `json:"segments,omitempty"`
	RuleID                string                   `json:"rule_id"`
	SourceIDs             []string                 `json:"source_ids"`
}

type EarningSegmentLineItem struct {
	ValidFrom             string      `json:"valid_from"`
	ValidTo               string      `json:"valid_to"`
	Quantity              int64       `json:"quantity"`
	TotalAmount           money.Money `json:"total_amount"`
	SGKBaseAmount         money.Money `json:"sgk_base_amount"`
	SGKExemptAmount       money.Money `json:"sgk_exempt_amount"`
	IncomeTaxBaseAmount   money.Money `json:"income_tax_base_amount"`
	IncomeTaxExemptAmount money.Money `json:"income_tax_exempt_amount"`
	StampTaxBaseAmount    money.Money `json:"stamp_tax_base_amount"`
	StampTaxExemptAmount  money.Money `json:"stamp_tax_exempt_amount"`
}

type BatchCalculationResult struct {
	WorkplaceID                    string                                `json:"workplace_id"`
	ProfileID                      string                                `json:"profile_id"`
	RuleSetVersion                 string                                `json:"rule_set_version"`
	RuleSetSHA256                  string                                `json:"rule_set_sha256"`
	Period                         string                                `json:"period"`
	CalculationCount               int                                   `json:"calculation_count"`
	Totals                         BatchCalculationTotals                `json:"totals"`
	Calculations                   []CalculationResult                   `json:"calculations"`
	EmployerSupportReconciliations []EmployerSupportReconciliationResult `json:"employer_support_reconciliations"`
}

type BatchCalculationTotals struct {
	GrossTotal                 money.Money `json:"gross_total"`
	EmployeeDeductionsTotal    money.Money `json:"employee_deductions_total"`
	TaxesTotal                 money.Money `json:"taxes_total"`
	NetPayTotal                money.Money `json:"net_pay_total"`
	EmployerCostTotal          money.Money `json:"employer_cost_total"`
	EmployerIncentivesTotal    money.Money `json:"employer_incentives_total"`
	EmployerTaxIncentivesTotal money.Money `json:"employer_tax_incentives_total"`
	EmployerSupportsTotal      money.Money `json:"employer_supports_total"`
	IncomeTaxDeductionsTotal   money.Money `json:"income_tax_deductions_total"`
}

type EmployerSupportReconciliationResult struct {
	Code                         string      `json:"code"`
	WorkplaceEligiblePremiumDays int         `json:"workplace_eligible_premium_days"`
	AllocatedEligiblePremiumDays int         `json:"allocated_eligible_premium_days"`
	UnitAmount                   money.Money `json:"unit_amount"`
	Amount                       money.Money `json:"amount"`
	Reconciled                   bool        `json:"reconciled"`
	RuleID                       string      `json:"rule_id"`
	SourceID                     string      `json:"source_id"`
}

type RetroactiveSGKAllocationResult struct {
	ProfileID         string                           `json:"profile_id"`
	RuleSetVersion    string                           `json:"rule_set_version"`
	RuleSetSHA256     string                           `json:"rule_set_sha256"`
	PaymentKind       string                           `json:"payment_kind"`
	Amount            money.Money                      `json:"amount"`
	EarningPeriod     string                           `json:"earning_period"`
	PaymentPeriod     string                           `json:"payment_period"`
	Allocations       []RetroactiveSGKPeriodAllocation `json:"allocations"`
	AllocatedAmount   money.Money                      `json:"allocated_amount"`
	UnallocatedAmount money.Money                      `json:"unallocated_amount"`
	AllocationStatus  string                           `json:"allocation_status"`
	Explanations      []string                         `json:"explanations"`
	Warnings          []Warning                        `json:"warnings"`
	RuleTrace         []RuleTrace                      `json:"rule_trace"`
}

type RetroactiveSGKPeriodAllocation struct {
	Period            string      `json:"period"`
	PremiumDays       int         `json:"premium_days"`
	MaximumSGKBase    money.Money `json:"maximum_sgk_base"`
	ExistingSGKBase   money.Money `json:"existing_sgk_base"`
	AvailableCapacity money.Money `json:"available_capacity"`
	AllocatedAmount   money.Money `json:"allocated_amount"`
	ResultingSGKBase  money.Money `json:"resulting_sgk_base"`
}

type EmployerSupportLineItem struct {
	Code                         string      `json:"code"`
	Description                  string      `json:"description"`
	AllocatedEligiblePremiumDays int         `json:"allocated_eligible_premium_days"`
	UnitAmount                   money.Money `json:"unit_amount"`
	Amount                       money.Money `json:"amount"`
	RuleID                       string      `json:"rule_id"`
	SourceID                     string      `json:"source_id"`
}

// WageTaxIncentiveLineItem separates the employer's income-tax withholding
// remission from the stamp-tax exemption that increases employee net pay.
type WageTaxIncentiveLineItem struct {
	Code                       string      `json:"code"`
	Description                string      `json:"description"`
	EligibleGrossAmount        money.Money `json:"eligible_gross_amount"`
	CappedEligibleGrossAmount  money.Money `json:"capped_eligible_gross_amount"`
	GrossLimit                 money.Money `json:"gross_limit"`
	IncomeTaxReliefRate        money.Rate  `json:"income_tax_relief_rate"`
	IncomeTaxWithholdingRelief money.Money `json:"income_tax_withholding_relief"`
	StampTaxExemptBase         money.Money `json:"stamp_tax_exempt_base"`
	StampTaxRelief             money.Money `json:"stamp_tax_relief"`
	RuleID                     string      `json:"rule_id"`
	SourceIDs                  []string    `json:"source_ids"`
}

type Bases struct {
	SGKRaw                           money.Money `json:"sgk_raw"`
	SGK                              money.Money `json:"sgk"`
	IncomeTaxGross                   money.Money `json:"income_tax_gross"`
	EmployeeSocialContributions      money.Money `json:"employee_social_contributions"`
	IncomeTaxBaseBeforeDeductions    money.Money `json:"income_tax_base_before_deductions"`
	IncomeTaxDeductions              money.Money `json:"income_tax_deductions"`
	IncomeTax                        money.Money `json:"income_tax"`
	IncomeTaxBase                    money.Money `json:"income_tax_base"`
	IncomeTaxBeforeExemption         money.Money `json:"income_tax_before_exemption"`
	IncomeTaxExemption               money.Money `json:"income_tax_exemption"`
	IncomeTaxWithholdingRelief       money.Money `json:"income_tax_withholding_relief"`
	IncomeTaxPayable                 money.Money `json:"income_tax_payable"`
	StampTaxGross                    money.Money `json:"stamp_tax_gross"`
	StampTaxExempt                   money.Money `json:"stamp_tax_exempt"`
	StampTaxIncentiveExempt          money.Money `json:"stamp_tax_incentive_exempt"`
	StampTaxBase                     money.Money `json:"stamp_tax_base"`
	StampTax                         money.Money `json:"stamp_tax"`
	EmployerBenefitGrossUp           money.Money `json:"employer_benefit_gross_up"`
	EmployerBenefitSettlement        money.Money `json:"employer_benefit_settlement"`
	EmployerPensionBusinessDeduction money.Money `json:"employer_pension_business_deduction"`
}

type LineItem struct {
	Code        string      `json:"code"`
	Description string      `json:"description"`
	Amount      money.Money `json:"amount"`
	RuleID      string      `json:"rule_id"`
	SourceID    string      `json:"source_id"`
}

type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type RuleTrace struct {
	RuleID    string `json:"rule_id"`
	SourceID  string `json:"source_id"`
	SourceURL string `json:"source_url"`
}
