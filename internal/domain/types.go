package domain

import "github.com/cevrim/bordro-agent/internal/money"

type CalculationInput struct {
	ProfileID      string           `json:"profile_id"`
	RuleSetVersion string           `json:"rule_set_version"`
	Period         string           `json:"period"`
	PaymentDate    string           `json:"payment_date"`
	Company        CompanyFacts     `json:"company"`
	Employee       EmployeeFacts    `json:"employee"`
	Earnings       []Earning        `json:"earnings"`
	Incentives     []IncentiveClaim `json:"incentives"`
	PriorState     PriorState       `json:"prior_state"`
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
	Code     string      `json:"code"`
	Amount   money.Money `json:"amount"`
	Quantity int64       `json:"quantity"`
}

// IncentiveClaim is a caller-provided, already-reviewed eligibility claim.
// The stateless engine does not discover or prove legal eligibility itself.
type IncentiveClaim struct {
	Code                 string `json:"code"`
	EligibilityConfirmed bool   `json:"eligibility_confirmed"`
}

type PriorState struct {
	Year                                     int         `json:"year"`
	AsOfPeriod                               string      `json:"as_of_period"`
	CumulativeIncomeTaxBaseBeforePeriod      money.Money `json:"cumulative_income_tax_base_before_period"`
	CumulativeMinimumWageTaxBaseBeforePeriod money.Money `json:"cumulative_minimum_wage_tax_base_before_period"`
}

type CalculationResult struct {
	ProfileID          string      `json:"profile_id"`
	RuleSetVersion     string      `json:"rule_set_version"`
	Period             string      `json:"period"`
	EmployeeID         string      `json:"employee_id"`
	GrossTotal         money.Money `json:"gross_total"`
	Bases              Bases       `json:"bases"`
	EmployeeDeductions []LineItem  `json:"employee_deductions"`
	EmployerCosts      []LineItem  `json:"employer_costs"`
	EmployerIncentives []LineItem  `json:"employer_incentives"`
	Taxes              []LineItem  `json:"taxes"`
	NetPay             money.Money `json:"net_pay"`
	NextState          PriorState  `json:"next_state"`
	Explanations       []string    `json:"explanations"`
	Warnings           []Warning   `json:"warnings"`
	RuleTrace          []RuleTrace `json:"rule_trace"`
}

type Bases struct {
	SGKRaw                      money.Money `json:"sgk_raw"`
	SGK                         money.Money `json:"sgk"`
	IncomeTaxGross              money.Money `json:"income_tax_gross"`
	EmployeeSocialContributions money.Money `json:"employee_social_contributions"`
	IncomeTax                   money.Money `json:"income_tax"`
	IncomeTaxBase               money.Money `json:"income_tax_base"`
	IncomeTaxBeforeExemption    money.Money `json:"income_tax_before_exemption"`
	IncomeTaxExemption          money.Money `json:"income_tax_exemption"`
	StampTaxGross               money.Money `json:"stamp_tax_gross"`
	StampTaxExempt              money.Money `json:"stamp_tax_exempt"`
	StampTaxBase                money.Money `json:"stamp_tax_base"`
	StampTax                    money.Money `json:"stamp_tax"`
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
