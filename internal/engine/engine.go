package engine

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

type Calculator interface {
	Calculate(context.Context, domain.CalculationInput) (domain.CalculationResult, error)
}

type Engine struct {
	config rules.Config
}

func New(config rules.Config) *Engine {
	return &Engine{config: config}
}

type Issue struct {
	Code    string `json:"code"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

type ValidationError struct {
	Issues []Issue `json:"issues"`
}

func (e *ValidationError) Error() string {
	if len(e.Issues) == 0 {
		return "input validation failed"
	}
	parts := make([]string, 0, len(e.Issues))
	for _, issue := range e.Issues {
		parts = append(parts, issue.Field+": "+issue.Message)
	}
	return strings.Join(parts, "; ")
}

func (e *Engine) Calculate(ctx context.Context, in domain.CalculationInput) (domain.CalculationResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.CalculationResult{}, err
	}
	if err := e.validateInput(in); err != nil {
		return domain.CalculationResult{}, err
	}
	appliedIncentives := e.appliedIncentives(in)

	result := domain.CalculationResult{
		ProfileID:      e.config.ProfileID,
		RuleSetVersion: e.config.RuleSetVersion,
		Period:         in.Period,
		EmployeeID:     in.Employee.OpaqueID,
		Explanations: []string{
			"Standart özel sektör 4/a aylık brüt ücret hesabı uygulandı.",
			"Kümülatif gelir vergisi ve asgari ücret istisnası matrahları prior_state üzerinden alındı ve next_state olarak döndürüldü.",
		},
		Warnings:           []domain.Warning{{Code: "minimum_wage_support_not_applied", Message: "2026 asgari ücret desteği bu sürümde uygulanmamıştır."}},
		EmployerIncentives: []domain.LineItem{},
	}
	if len(appliedIncentives) == 0 {
		result.Warnings = append(result.Warnings, domain.Warning{
			Code:    "employer_incentives_not_applied",
			Message: "İstek içinde uygunluğu doğrulanmış bir SGK işveren indirimi gönderilmedi.",
		})
	}

	var grossTotal, rawSGKBase, incomeTaxGross, stampTaxGross, employerGross money.Money
	for index, earning := range in.Earnings {
		if index%16 == 0 {
			if err := ctx.Err(); err != nil {
				return domain.CalculationResult{}, err
			}
		}
		rule, _ := e.config.EarningType(earning.Code)
		amount := earning.Amount.MulInt(earning.Quantity)
		grossTotal = grossTotal.Add(amount)
		if rule.SGKBase {
			rawSGKBase = rawSGKBase.Add(amount)
		}
		if rule.IncomeTaxBase {
			incomeTaxGross = incomeTaxGross.Add(amount)
		}
		if rule.StampTaxBase {
			stampTaxGross = stampTaxGross.Add(amount)
		}
		if rule.EmployerCost {
			employerGross = employerGross.Add(amount)
		}
		addTrace(&result, rule.RuleID, rule.SourceID, e.config)
	}

	days := int64(in.Employee.Days)
	minimumSGKBase := e.config.Parameters.DailySGKBaseMinimum.MulInt(days)
	maximumSGKBase := e.config.Parameters.DailySGKBaseMaximum.MulInt(days)
	sgkBase := rawSGKBase
	if rawSGKBase > 0 && sgkBase < minimumSGKBase {
		sgkBase = minimumSGKBase
		result.Warnings = append(result.Warnings, domain.Warning{
			Code:    "sgk_base_minimum_applied",
			Message: "Prime esas kazanç günlük alt sınırı uygulandı.",
		})
	}
	if sgkBase > maximumSGKBase {
		sgkBase = maximumSGKBase
		result.Warnings = append(result.Warnings, domain.Warning{
			Code:    "sgk_base_maximum_applied",
			Message: "Prime esas kazanç günlük üst sınırı uygulandı.",
		})
	}

	params := e.config.Parameters
	employeeSGK := params.EmployeeSGKRate.Multiply(sgkBase)
	employeeUnemployment := params.EmployeeUnemploymentRate.Multiply(sgkBase)
	employeeSocialContributions := employeeSGK.Add(employeeUnemployment)
	incomeTaxBase := incomeTaxGross.Sub(employeeSocialContributions)
	if incomeTaxBase < 0 {
		incomeTaxBase = 0
	}

	priorTaxBase := in.PriorState.CumulativeIncomeTaxBaseBeforePeriod
	currentCumulativeTaxBase := priorTaxBase.Add(incomeTaxBase)
	incomeTaxBeforeExemption := e.taxDelta(priorTaxBase, currentCumulativeTaxBase)

	minimumWageGross := divideHalfUp(params.MonthlyGrossMinimumWage.MulInt(days), 30)
	minimumWageSGK := params.EmployeeSGKRate.Multiply(minimumWageGross)
	minimumWageUnemployment := params.EmployeeUnemploymentRate.Multiply(minimumWageGross)
	minimumWageTaxBase := minimumWageGross.Sub(minimumWageSGK).Sub(minimumWageUnemployment)
	if minimumWageTaxBase < 0 {
		minimumWageTaxBase = 0
	}
	priorMinimumWageTaxBase := in.PriorState.CumulativeMinimumWageTaxBaseBeforePeriod
	currentCumulativeMinimumWageTaxBase := priorMinimumWageTaxBase.Add(minimumWageTaxBase)
	minimumWageTax := e.taxDelta(priorMinimumWageTaxBase, currentCumulativeMinimumWageTaxBase)
	incomeTaxExemption := money.Min(incomeTaxBeforeExemption, minimumWageTax)
	incomeTax := incomeTaxBeforeExemption.Sub(incomeTaxExemption)
	if incomeTax < 0 {
		incomeTax = 0
	}
	if incomeTaxExemption > 0 {
		result.Explanations = append(result.Explanations, "Asgari ücret gelir vergisi istisnası uygulandı.")
	}

	stampTaxExempt := money.Min(stampTaxGross, minimumWageGross)
	stampTaxBase := stampTaxGross.Sub(stampTaxExempt)
	if stampTaxBase < 0 {
		stampTaxBase = 0
	}
	stampTax := params.StampTaxRate.Multiply(stampTaxBase)
	if stampTaxExempt > 0 {
		result.Explanations = append(result.Explanations, "Asgari ücret damga vergisi istisnası uygulandı.")
	}

	employerLongTermRate := params.EmployerLongTermRate
	for _, incentive := range appliedIncentives {
		employerLongTermRate -= incentive.Rate
	}
	employerLongTerm := employerLongTermRate.Multiply(sgkBase)
	undiscountedEmployerLongTerm := params.EmployerLongTermRate.Multiply(sgkBase)
	employerIncentiveTotal := undiscountedEmployerLongTerm.Sub(employerLongTerm)
	employerHealth := params.EmployerHealthRate.Multiply(sgkBase)
	employerShortTerm := params.EmployerShortTermRate.Multiply(sgkBase)
	employerUnemployment := params.EmployerUnemploymentRate.Multiply(sgkBase)
	employerSocial := employerLongTerm.Add(employerHealth).Add(employerShortTerm)
	employerTotal := employerGross.Add(employerSocial).Add(employerUnemployment)

	result.GrossTotal = grossTotal
	result.Bases = domain.Bases{
		SGKRaw:                      rawSGKBase,
		SGK:                         sgkBase,
		IncomeTaxGross:              incomeTaxGross,
		EmployeeSocialContributions: employeeSocialContributions,
		IncomeTax:                   incomeTax,
		IncomeTaxBase:               incomeTaxBase,
		IncomeTaxBeforeExemption:    incomeTaxBeforeExemption,
		IncomeTaxExemption:          incomeTaxExemption,
		StampTaxGross:               stampTaxGross,
		StampTaxExempt:              stampTaxExempt,
		StampTaxBase:                stampTaxBase,
		StampTax:                    stampTax,
	}
	result.EmployeeDeductions = []domain.LineItem{
		line("employee_sgk", "Çalışan SGK primi", employeeSGK, e.config.RuleRefs.EmployeeSGK),
		line("employee_unemployment", "Çalışan işsizlik sigortası primi", employeeUnemployment, e.config.RuleRefs.EmployeeUnemployment),
		line("income_tax", "Gelir vergisi kesintisi", incomeTax, e.config.RuleRefs.IncomeTax),
		line("stamp_tax", "Damga vergisi kesintisi", stampTax, e.config.RuleRefs.StampTax),
	}
	result.Taxes = []domain.LineItem{
		line("income_tax", "Gelir vergisi", incomeTax, e.config.RuleRefs.IncomeTax),
		line("stamp_tax", "Damga vergisi", stampTax, e.config.RuleRefs.StampTax),
	}
	result.EmployerCosts = []domain.LineItem{
		line("employer_long_term", "İşveren uzun vadeli sigorta kolları", employerLongTerm, e.config.RuleRefs.EmployerLongTerm),
		line("employer_health", "İşveren genel sağlık sigortası", employerHealth, e.config.RuleRefs.EmployerHealth),
		line("employer_short_term", "İşveren kısa vadeli sigorta kolları", employerShortTerm, e.config.RuleRefs.EmployerShortTerm),
		line("employer_unemployment", "İşveren işsizlik sigortası", employerUnemployment, e.config.RuleRefs.EmployerUnemployment),
		line("total_employer_cost", "İşveren toplam maliyeti", employerTotal, e.config.RuleRefs.EmployerTotalCost),
	}
	for _, incentive := range appliedIncentives {
		result.EmployerIncentives = append(result.EmployerIncentives, line(
			incentive.Code,
			incentive.Description,
			employerIncentiveTotal,
			rules.RuleRef{ID: incentive.RuleID, SourceID: incentive.SourceID},
		))
		result.Explanations = append(result.Explanations, incentive.Description+" uygulandı.")
	}
	result.NetPay = grossTotal.Sub(employeeSGK).Sub(employeeUnemployment).Sub(incomeTax).Sub(stampTax)
	result.NextState = domain.PriorState{
		Year:                                     in.PriorState.Year,
		AsOfPeriod:                               in.Period,
		CumulativeIncomeTaxBaseBeforePeriod:      currentCumulativeTaxBase,
		CumulativeMinimumWageTaxBaseBeforePeriod: currentCumulativeMinimumWageTaxBase,
	}

	for _, ref := range []rules.RuleRef{
		e.config.RuleRefs.EmployeeSGK,
		e.config.RuleRefs.EmployeeUnemployment,
		e.config.RuleRefs.IncomeTax,
		e.config.RuleRefs.MinimumWageIncomeTaxExemption,
		e.config.RuleRefs.StampTax,
		e.config.RuleRefs.MinimumWageStampTaxExemption,
		e.config.RuleRefs.EmployerLongTerm,
		e.config.RuleRefs.EmployerHealth,
		e.config.RuleRefs.EmployerShortTerm,
		e.config.RuleRefs.EmployerUnemployment,
		e.config.RuleRefs.EmployerTotalCost,
	} {
		addTrace(&result, ref.ID, ref.SourceID, e.config)
	}
	for _, incentive := range appliedIncentives {
		addTrace(&result, incentive.RuleID, incentive.SourceID, e.config)
	}

	return result, nil
}

func (e *Engine) validateInput(in domain.CalculationInput) error {
	validation := &ValidationError{}
	add := func(code, field, message string) {
		validation.Issues = append(validation.Issues, Issue{Code: code, Field: field, Message: message})
	}

	if in.ProfileID != e.config.ProfileID {
		add("unsupported_profile", "profile_id", "profile_id config ile eşleşmiyor")
	}
	if in.RuleSetVersion != e.config.RuleSetVersion {
		add("rule_set_mismatch", "rule_set_version", "rule_set_version config ile eşleşmiyor")
	}
	periodTime, periodErr := time.Parse("2006-01", in.Period)
	if periodErr != nil || !e.config.PeriodSupported(in.Period) {
		add("unsupported_period", "period", "period config yürürlük aralığında değil")
	}
	if in.PaymentDate == "" {
		add("missing_required_fact", "payment_date", "payment_date zorunludur")
	} else if paymentDate, err := time.Parse("2006-01-02", in.PaymentDate); err != nil {
		add("invalid_date", "payment_date", "payment_date YYYY-MM-DD olmalıdır")
	} else if periodErr == nil && (paymentDate.Year() != periodTime.Year() || paymentDate.Month() != periodTime.Month()) {
		add("period_mismatch", "payment_date", "payment_date period ile aynı ayda olmalıdır")
	}
	if in.PriorState.Year == 0 {
		add("missing_required_fact", "prior_state.year", "prior_state.year zorunludur")
	} else if periodErr == nil && in.PriorState.Year != periodTime.Year() {
		add("state_year_mismatch", "prior_state.year", "prior_state.year period yılı ile eşleşmiyor")
	}
	if in.PriorState.CumulativeIncomeTaxBaseBeforePeriod < 0 {
		add("invalid_amount", "prior_state.cumulative_income_tax_base_before_period", "kümülatif matrah negatif olamaz")
	}
	if in.PriorState.CumulativeMinimumWageTaxBaseBeforePeriod < 0 {
		add("invalid_amount", "prior_state.cumulative_minimum_wage_tax_base_before_period", "asgari ücret istisnası kümülatif matrahı negatif olamaz")
	}
	if in.PriorState.AsOfPeriod != "" {
		asOf, err := time.Parse("2006-01", in.PriorState.AsOfPeriod)
		if err != nil {
			add("invalid_period", "prior_state.as_of_period", "as_of_period YYYY-MM olmalıdır")
		} else if periodErr == nil && !asOf.Before(periodTime) {
			add("invalid_state_sequence", "prior_state.as_of_period", "as_of_period hesaplanan period'dan önce olmalıdır")
		}
		if in.PriorState.CumulativeMinimumWageTaxBaseBeforePeriod <= 0 {
			add("missing_required_fact", "prior_state.cumulative_minimum_wage_tax_base_before_period", "as_of_period doluysa asgari ücret istisnası kümülatif matrahı zorunludur")
		}
	}

	if in.Employee.OpaqueID == "" {
		add("missing_required_fact", "employee.opaque_id", "opaque_id zorunludur")
	}
	if in.Employee.InsuranceProfile != "4a" {
		add("unsupported_profile", "employee.insurance_profile", "ilk sürüm yalnızca 4a destekler")
	}
	if in.Employee.Days < 1 || in.Employee.Days > 30 {
		add("invalid_range", "employee.days", "days 1 ile 30 arasında olmalıdır")
	}
	if in.Employee.Hours < 0 {
		add("invalid_range", "employee.hours", "hours negatif olamaz")
	}
	if in.Employee.RetiredOrSGDP {
		add("unsupported_profile", "employee.retired_or_sgdp", "emekli/SGDP profili ilk sürümde desteklenmiyor")
	}
	var employmentStart, employmentEnd time.Time
	var hasEmploymentStart, hasEmploymentEnd bool
	for field, value := range map[string]string{
		"employee.employment_start": in.Employee.EmploymentStart,
		"employee.employment_end":   in.Employee.EmploymentEnd,
	} {
		if value != "" {
			parsed, err := time.Parse("2006-01-02", value)
			if err != nil {
				add("invalid_date", field, "tarih YYYY-MM-DD olmalıdır")
				continue
			}
			switch field {
			case "employee.employment_start":
				employmentStart = parsed
				hasEmploymentStart = true
			case "employee.employment_end":
				employmentEnd = parsed
				hasEmploymentEnd = true
			}
		}
	}
	if hasEmploymentStart && hasEmploymentEnd && employmentEnd.Before(employmentStart) {
		add("invalid_date_range", "employee.employment_end", "employment_end employment_start tarihinden önce olamaz")
	}

	seenIncentiveGroups := make(map[string]string, len(in.Incentives))
	seenIncentiveKinds := make(map[string]string, len(in.Incentives))
	for index, claim := range in.Incentives {
		field := fmt.Sprintf("incentives[%d]", index)
		if claim.Code == "" {
			add("missing_required_fact", field+".code", "teşvik kodu zorunludur")
			continue
		}
		incentive, exists := e.config.Incentive(claim.Code)
		if !exists {
			add("unknown_incentive_code", field+".code", "teşvik kodu config içinde tanımlı değil")
			continue
		}
		if !claim.EligibilityConfirmed {
			add("incentive_not_confirmed", field+".eligibility_confirmed", "teşvik uygunluğu çağıran sistem tarafından doğrulanmalıdır")
		}
		if periodErr == nil && !incentivePeriodSupported(incentive, in.Period) {
			add("incentive_not_valid_for_period", field+".code", "teşvik kodu hesaplanan period için yürürlükte değil")
		}
		if incentive.RequiresManufacturing != nil && *incentive.RequiresManufacturing != in.Company.Manufacturing {
			add("incentive_not_applicable", field+".code", "teşvik kodu company.manufacturing bilgisiyle uyumlu değil")
		}
		if previous, exists := seenIncentiveGroups[incentive.MutuallyExclusiveGroup]; exists {
			add("conflicting_incentives", field+".code", "teşvik kodu "+previous+" ile aynı karşılıklı dışlama grubunda")
		} else {
			seenIncentiveGroups[incentive.MutuallyExclusiveGroup] = incentive.Code
		}
		if previous, exists := seenIncentiveKinds[incentive.Kind]; exists {
			add("conflicting_incentives", field+".code", "teşvik kodu "+previous+" ile aynı teşvik türünde üst üste uygulanamaz")
		} else {
			seenIncentiveKinds[incentive.Kind] = incentive.Code
		}
	}

	if len(in.Earnings) == 0 {
		add("missing_required_fact", "earnings", "en az bir kazanç kalemi zorunludur")
	}
	for index, earning := range in.Earnings {
		field := fmt.Sprintf("earnings[%d]", index)
		if earning.Code == "" {
			add("missing_required_fact", field+".code", "kazanç kodu zorunludur")
		} else if _, exists := e.config.EarningType(earning.Code); !exists {
			add("unknown_earning_code", field+".code", "kazanç kodu config içinde tanımlı değil")
		}
		if earning.Amount < 0 {
			add("invalid_amount", field+".amount", "kazanç tutarı negatif olamaz")
		}
		if earning.Quantity <= 0 {
			add("invalid_range", field+".quantity", "quantity pozitif olmalıdır")
		}
	}
	if len(validation.Issues) > 0 {
		return validation
	}
	return nil
}

func (e *Engine) appliedIncentives(in domain.CalculationInput) []rules.IncentiveRule {
	if len(in.Incentives) == 0 {
		return nil
	}
	applied := make([]rules.IncentiveRule, 0, len(in.Incentives))
	for _, claim := range in.Incentives {
		incentive, exists := e.config.Incentive(claim.Code)
		if exists {
			applied = append(applied, incentive)
		}
	}
	return applied
}

func incentivePeriodSupported(incentive rules.IncentiveRule, period string) bool {
	periodTime, err := time.Parse("2006-01", period)
	if err != nil {
		return false
	}
	from, fromErr := time.Parse("2006-01-02", incentive.ValidFrom)
	to, toErr := time.Parse("2006-01-02", incentive.ValidTo)
	if fromErr != nil || toErr != nil {
		return false
	}
	periodStart := time.Date(periodTime.Year(), periodTime.Month(), 1, 0, 0, 0, 0, time.UTC)
	periodEnd := time.Date(periodTime.Year(), periodTime.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	return !periodEnd.Before(from) && !periodStart.After(to)
}

func (e *Engine) taxDelta(before, after money.Money) money.Money {
	if after <= before {
		return 0
	}
	result := e.taxAt(after).Sub(e.taxAt(before))
	if result < 0 {
		return 0
	}
	return result
}

func (e *Engine) taxAt(base money.Money) money.Money {
	if base <= 0 {
		return 0
	}
	var tax, lower money.Money
	for _, bracket := range e.config.IncomeTaxBrackets {
		upper := base
		if bracket.UpTo != nil && *bracket.UpTo < upper {
			upper = *bracket.UpTo
		}
		if upper > lower {
			tax = tax.Add(bracket.Rate.Multiply(upper.Sub(lower)))
		}
		if bracket.UpTo == nil || base <= *bracket.UpTo {
			break
		}
		lower = *bracket.UpTo
	}
	return tax
}

func addTrace(result *domain.CalculationResult, ruleID, sourceID string, config rules.Config) {
	if ruleID == "" {
		return
	}
	for _, trace := range result.RuleTrace {
		if trace.RuleID == ruleID {
			return
		}
	}
	source := config.Source(sourceID)
	result.RuleTrace = append(result.RuleTrace, domain.RuleTrace{
		RuleID:    ruleID,
		SourceID:  sourceID,
		SourceURL: source.URL,
	})
}

func line(code, description string, amount money.Money, ref rules.RuleRef) domain.LineItem {
	return domain.LineItem{
		Code:        code,
		Description: description,
		Amount:      amount,
		RuleID:      ref.ID,
		SourceID:    ref.SourceID,
	}
}

func divideHalfUp(value money.Money, divisor int64) money.Money {
	numerator := int64(value)
	if numerator < 0 {
		return money.Money((numerator - divisor/2) / divisor)
	}
	return money.Money((numerator + divisor/2) / divisor)
}
