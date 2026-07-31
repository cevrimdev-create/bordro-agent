package rules

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/cevrim/bordro-agent/internal/money"
)

type Config struct {
	SchemaVersion     string             `json:"schema_version"`
	ProfileID         string             `json:"profile_id"`
	RuleSetVersion    string             `json:"rule_set_version"`
	ValidFrom         string             `json:"valid_from"`
	ValidTo           string             `json:"valid_to"`
	Currency          string             `json:"currency"`
	Rounding          RoundingConfig     `json:"rounding"`
	Parameters        Parameters         `json:"parameters"`
	RuleRefs          RuleRefs           `json:"rule_refs"`
	EarningTypes      []EarningType      `json:"earning_types"`
	Incentives        []IncentiveRule    `json:"incentives"`
	IncomeTaxBrackets []IncomeTaxBracket `json:"income_tax_brackets"`
	Sources           []Source           `json:"sources"`
}

type RoundingConfig struct {
	Money string `json:"money"`
	Mode  string `json:"mode"`
}

type Parameters struct {
	MonthlyGrossMinimumWage  money.Money `json:"monthly_gross_minimum_wage"`
	DailySGKBaseMinimum      money.Money `json:"daily_sgk_base_minimum"`
	DailySGKBaseMaximum      money.Money `json:"daily_sgk_base_maximum"`
	EmployeeSGKRate          money.Rate  `json:"employee_sgk_rate"`
	EmployeeUnemploymentRate money.Rate  `json:"employee_unemployment_rate"`
	EmployerLongTermRate     money.Rate  `json:"employer_long_term_rate"`
	EmployerHealthRate       money.Rate  `json:"employer_health_rate"`
	EmployerShortTermRate    money.Rate  `json:"employer_short_term_rate"`
	EmployerUnemploymentRate money.Rate  `json:"employer_unemployment_rate"`
	StampTaxRate             money.Rate  `json:"stamp_tax_rate"`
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
	Code          string `json:"code"`
	Description   string `json:"description"`
	SGKBase       bool   `json:"sgk_base"`
	IncomeTaxBase bool   `json:"income_tax_base"`
	StampTaxBase  bool   `json:"stamp_tax_base"`
	EmployerCost  bool   `json:"employer_cost"`
	RuleID        string `json:"rule_id"`
	SourceID      string `json:"source_id"`
}

type IncentiveRule struct {
	Code                   string     `json:"code"`
	Description            string     `json:"description"`
	Kind                   string     `json:"kind"`
	Rate                   money.Rate `json:"rate"`
	ValidFrom              string     `json:"valid_from"`
	ValidTo                string     `json:"valid_to"`
	RequiresManufacturing  *bool      `json:"requires_manufacturing"`
	MutuallyExclusiveGroup string     `json:"mutually_exclusive_group"`
	RuleID                 string     `json:"rule_id"`
	SourceID               string     `json:"source_id"`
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

func LoadFile(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %q: %w", path, err)
	}
	var config Config
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("decode config %q: %w", path, err)
	}
	if err := config.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config %q: %w", path, err)
	}
	return config, nil
}

func (c Config) Validate() error {
	var problems []string
	if c.SchemaVersion != "1" {
		problems = append(problems, "schema_version must be \"1\"")
	}
	if c.ProfileID == "" {
		problems = append(problems, "profile_id is required")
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

	sourceIDs := make(map[string]struct{}, len(c.Sources))
	for _, source := range c.Sources {
		if source.ID == "" || source.URL == "" {
			problems = append(problems, "sources require id and url")
			continue
		}
		if _, exists := sourceIDs[source.ID]; exists {
			problems = append(problems, "duplicate source id "+source.ID)
		}
		sourceIDs[source.ID] = struct{}{}
	}

	earningCodes := make(map[string]struct{}, len(c.EarningTypes))
	for _, earning := range c.EarningTypes {
		if earning.Code == "" {
			problems = append(problems, "earning_types require code")
			continue
		}
		if _, exists := earningCodes[earning.Code]; exists {
			problems = append(problems, "duplicate earning type "+earning.Code)
		}
		earningCodes[earning.Code] = struct{}{}
		if earning.RuleID == "" {
			problems = append(problems, "earning type "+earning.Code+" requires rule_id")
		}
		if earning.SourceID == "" {
			problems = append(problems, "earning type "+earning.Code+" requires source_id")
		} else if _, exists := sourceIDs[earning.SourceID]; !exists {
			problems = append(problems, "earning type "+earning.Code+" references unknown source_id "+earning.SourceID)
		}
	}
	if _, exists := earningCodes["base_salary"]; !exists {
		problems = append(problems, "earning_types must define base_salary")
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
		if incentive.Kind != "employer_long_term_rate_reduction" {
			problems = append(problems, prefix+".kind must be employer_long_term_rate_reduction")
		}
		if incentive.Rate <= 0 || incentive.Rate > c.Parameters.EmployerLongTermRate {
			problems = append(problems, prefix+".rate must be positive and not exceed employer_long_term_rate")
		}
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

func (c Config) Source(id string) Source {
	for _, source := range c.Sources {
		if source.ID == id {
			return source
		}
	}
	return Source{}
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
