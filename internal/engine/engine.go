package engine

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

type Calculator interface {
	Calculate(context.Context, domain.CalculationInput) (domain.CalculationResult, error)
	CalculateBatch(context.Context, domain.BatchCalculationInput) (domain.BatchCalculationResult, error)
	AllocateRetroactiveSGK(context.Context, domain.RetroactiveSGKAllocationInput) (domain.RetroactiveSGKAllocationResult, error)
}

const maxBatchCalculations = 500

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

func insuranceRegimeExplanation(regime string) string {
	if regime == rules.InsuranceRegimeSGDP4A {
		return "Özel sektör 4/a sosyal güvenlik destek primi (SGDP) aylık brüt ücret hesabı uygulandı."
	}
	return "Standart özel sektör 4/a aylık brüt ücret hesabı uygulandı."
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
	if err := e.validateInput(in); err != nil {
		return domain.CalculationResult{}, err
	}
	salaryInputMode := in.EffectiveSalaryInputMode()
	var netSalaryTarget *money.Money
	if salaryInputMode == domain.SalaryInputModeNet {
		target, err := e.netSalaryTarget(in)
		if err != nil {
			return domain.CalculationResult{}, err
		}
		netSalaryTarget = &target
		in, err = e.solveNetSalary(ctx, in)
		if err != nil {
			return domain.CalculationResult{}, err
		}
	}

	postTaxClaims := append([]domain.PostTaxDeductionClaim(nil), in.PostTaxDeductions...)
	in.PostTaxDeductions = nil
	result, timekeeping, err := e.calculateGrossInput(ctx, in)
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.SalaryInputMode = salaryInputMode
	result.NetSalaryTarget = netSalaryTarget
	if salaryInputMode == domain.SalaryInputModeNet {
		result.Explanations = append(result.Explanations, "Net ücret hedefi, vergi ve SGK kuralları uygulanarak kuruş bazında brüte çözüldü; hedef post-tax kesintilerinden önceki net ücrettir.")
		if netSalaryTarget != nil && result.NetPay != *netSalaryTarget {
			result.Warnings = append(result.Warnings, domain.Warning{
				Code:    "net_salary_target_rounded",
				Message: "Net ücret hedefi kuruş bazındaki vergi/prim yuvarlamaları nedeniyle hedefin hemen üzerindeki uygulanabilir tutara çözüldü.",
			})
		}
	}
	if timekeeping != nil {
		result.Timekeeping = timekeeping
		result.Explanations = append(result.Explanations, "Doğrulanmış puantaj özetinden aylık ücret, eksik gün ve zamlı çalışma kazançları config politikasıyla türetildi.")
		for _, sourceID := range timekeeping.SourceIDs {
			addTrace(&result, timekeeping.RuleID, sourceID, e.config)
		}
	}
	return e.applyPostTaxDeductions(result, postTaxClaims)
}

func (e *Engine) calculateGrossInput(ctx context.Context, in domain.CalculationInput) (domain.CalculationResult, *domain.TimekeepingDerivation, error) {
	timekeeping, err := e.applyTimekeepingDerivation(&in)
	if err != nil {
		return domain.CalculationResult{}, nil, err
	}
	var result domain.CalculationResult
	if len(in.EmployerBenefits) > 0 {
		result, err = e.calculateWithEmployerBenefits(ctx, in)
	} else {
		result, err = e.calculateCore(ctx, in, false)
	}
	if err != nil {
		return domain.CalculationResult{}, nil, err
	}
	return result, timekeeping, nil
}

func (e *Engine) calculateCore(ctx context.Context, in domain.CalculationInput, validate bool) (domain.CalculationResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.CalculationResult{}, err
	}
	if validate {
		if err := e.validateInput(in); err != nil {
			return domain.CalculationResult{}, err
		}
	}
	appliedIncentives := e.appliedIncentives(in)
	appliedWageTaxIncentives := e.appliedWageTaxIncentives(in)
	appliedEmployerSupports := e.appliedEmployerSupports(in)

	result := domain.CalculationResult{
		ProfileID:      e.config.ProfileID,
		RuleSetVersion: e.config.RuleSetVersion,
		RuleSetSHA256:  e.config.ArtifactSHA256,
		Period:         in.Period,
		EmployeeID:     in.Employee.OpaqueID,
		Explanations: []string{
			insuranceRegimeExplanation(e.config.EffectiveInsuranceRegime()),
			"Kümülatif gelir vergisi ve asgari ücret istisnası matrahları prior_state üzerinden alındı ve next_state olarak döndürüldü.",
		},
		Earnings:              []domain.EarningLineItem{},
		IncomeTaxDeductions:   []domain.IncomeTaxDeductionLineItem{},
		EmployerBenefits:      []domain.EmployerBenefitLineItem{},
		EmployerIncentives:    []domain.LineItem{},
		EmployerTaxIncentives: []domain.WageTaxIncentiveLineItem{},
		EmployerSupports:      []domain.EmployerSupportLineItem{},
	}
	if e.config.EffectiveInsuranceRegime() == rules.InsuranceRegimeStandard4A && len(appliedIncentives) == 0 {
		result.Warnings = append(result.Warnings, domain.Warning{
			Code:    "employer_incentives_not_applied",
			Message: "İstek içinde uygunluğu doğrulanmış bir SGK işveren indirimi gönderilmedi.",
		})
	}
	if e.config.EffectiveInsuranceRegime() == rules.InsuranceRegimeStandard4A && len(appliedEmployerSupports) == 0 {
		result.Warnings = append(result.Warnings, domain.Warning{
			Code:    "minimum_wage_support_not_applied",
			Message: "Uygunluğu ve tahsis edilen prim günü doğrulanmış bir asgari ücret desteği claim'i gönderilmedi.",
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
		field := fmt.Sprintf("earnings[%d]", index)
		calculated, err := calculateEarningAmounts(rule, earning, in.Period, field)
		if err != nil {
			return domain.CalculationResult{}, err
		}
		amount := calculated.TotalAmount
		cashPayableAmount := money.Money(0)
		if rule.IsCashPayable() {
			cashPayableAmount = amount
			grossTotal, err = checkedAdd(grossTotal, amount, field+".amount")
			if err != nil {
				return domain.CalculationResult{}, err
			}
		}
		employerCostAmount := money.Money(0)
		if rule.EmployerCost {
			employerCostAmount = amount
			employerGross, err = checkedAdd(employerGross, amount, field+".amount")
			if err != nil {
				return domain.CalculationResult{}, err
			}
		}
		sgkBaseAmount := calculated.SGKBaseAmount
		sgkExemptAmount := calculated.SGKExemptAmount
		incomeTaxBaseAmount := calculated.IncomeTaxBaseAmount
		incomeTaxExemptAmount := calculated.IncomeTaxExemptAmount
		stampTaxBaseAmount := calculated.StampTaxBaseAmount
		stampTaxExemptAmount := calculated.StampTaxExemptAmount
		rawSGKBase, err = checkedAdd(rawSGKBase, sgkBaseAmount, field+".sgk_base")
		if err != nil {
			return domain.CalculationResult{}, err
		}
		incomeTaxGross, err = checkedAdd(incomeTaxGross, incomeTaxBaseAmount, field+".income_tax_base")
		if err != nil {
			return domain.CalculationResult{}, err
		}
		stampTaxGross, err = checkedAdd(stampTaxGross, stampTaxBaseAmount, field+".stamp_tax_base")
		if err != nil {
			return domain.CalculationResult{}, err
		}
		result.Earnings = append(result.Earnings, domain.EarningLineItem{
			Code:                  earning.Code,
			Description:           rule.Description,
			QuantityUnit:          rule.EffectiveQuantityUnit(),
			Quantity:              earning.Quantity,
			UnitAmount:            earning.Amount,
			TotalAmount:           amount,
			CashPayable:           rule.IsCashPayable(),
			CashPayableAmount:     cashPayableAmount,
			EmployerCostAmount:    employerCostAmount,
			SGKBaseAmount:         sgkBaseAmount,
			SGKExemptAmount:       sgkExemptAmount,
			IncomeTaxBaseAmount:   incomeTaxBaseAmount,
			IncomeTaxExemptAmount: incomeTaxExemptAmount,
			StampTaxBaseAmount:    stampTaxBaseAmount,
			StampTaxExemptAmount:  stampTaxExemptAmount,
			Segments:              calculated.Segments,
			RuleID:                rule.RuleID,
			SourceIDs:             rule.SourceIDs(),
		})
		for _, sourceID := range rule.SourceIDs() {
			addTrace(&result, rule.RuleID, sourceID, e.config)
		}
		if sgkExemptAmount > 0 || incomeTaxExemptAmount > 0 || stampTaxExemptAmount > 0 {
			result.Explanations = append(result.Explanations, rule.Description+" için config matrah istisnaları uygulandı.")
		}
	}
	var err error
	for field, adjustment := range map[string]struct {
		target *money.Money
		amount money.Money
	}{
		"internal.cash_gross_adjustment":       {target: &grossTotal, amount: in.InternalCashGrossAdjustment},
		"internal.employer_gross_adjustment":   {target: &employerGross, amount: in.InternalEmployerGrossAdjustment},
		"internal.raw_sgk_base_adjustment":     {target: &rawSGKBase, amount: in.InternalRawSGKBaseAdjustment},
		"internal.income_tax_gross_adjustment": {target: &incomeTaxGross, amount: in.InternalIncomeTaxGrossAdjustment},
		"internal.stamp_tax_gross_adjustment":  {target: &stampTaxGross, amount: in.InternalStampTaxGrossAdjustment},
	} {
		if adjustment.amount == 0 {
			continue
		}
		*adjustment.target, err = checkedAdd(*adjustment.target, adjustment.amount, field)
		if err != nil {
			return domain.CalculationResult{}, err
		}
	}

	days := int64(in.Employee.Days)
	minimumSGKBase, err := checkedMulInt(e.config.Parameters.DailySGKBaseMinimum, days, "employee.days")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	maximumSGKBase, err := checkedMulInt(e.config.Parameters.DailySGKBaseMaximum, days, "employee.days")
	if err != nil {
		return domain.CalculationResult{}, err
	}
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
	employeeSGK, err := checkedRate(params.EmployeeSGKRate, sgkBase, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	employeeUnemployment, err := checkedRate(params.EmployeeUnemploymentRate, sgkBase, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	employeeSocialContributions, err := checkedAdd(employeeSGK, employeeUnemployment, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	incomeTaxBase, err := checkedSub(incomeTaxGross, employeeSocialContributions, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	if incomeTaxBase < 0 {
		incomeTaxBase = 0
	}
	incomeTaxBaseBeforeDeductions := incomeTaxBase
	incomeTaxDeductionTotal, currentCumulativeInsurancePensionDeduction, incomeTaxDeductionLines, sharedLimitReservations, err := e.calculateIncomeTaxDeductions(in, incomeTaxGross, incomeTaxBaseBeforeDeductions)
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.IncomeTaxDeductions = incomeTaxDeductionLines
	result.InternalSharedLimitReservations = sharedLimitReservations
	for _, deduction := range incomeTaxDeductionLines {
		if deduction.UnappliedAmount > 0 {
			result.Warnings = append(result.Warnings, domain.Warning{
				Code:    "income_tax_deduction_limited",
				Message: "Sigorta primi indiriminin bir bölümü aylık, yıllık veya vergi matrahı sınırı nedeniyle uygulanamadı.",
			})
			break
		}
	}
	incomeTaxBase, err = checkedSub(incomeTaxBase, incomeTaxDeductionTotal, "income_tax_deductions")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	if incomeTaxDeductionTotal > 0 {
		result.Explanations = append(result.Explanations, "Çalışan tarafından ödenen doğrulanmış hayat/şahıs sigortası primleri ortak aylık ve yıllık sınırlar içinde gelir vergisi matrahından indirildi.")
	}

	priorTaxBase := in.PriorState.CumulativeIncomeTaxBaseBeforePeriod
	currentCumulativeTaxBase, err := checkedAdd(priorTaxBase, incomeTaxBase, "prior_state.cumulative_income_tax_base_before_period")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	incomeTaxBeforeExemption, err := e.taxDelta(priorTaxBase, currentCumulativeTaxBase, "prior_state.cumulative_income_tax_base_before_period")
	if err != nil {
		return domain.CalculationResult{}, err
	}

	minimumWageForDays, err := checkedMulInt(params.MonthlyGrossMinimumWage, days, "employee.days")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	minimumWageGross := divideHalfUp(minimumWageForDays, 30)
	minimumWageExemptionSGKRate, minimumWageExemptionUnemploymentRate := params.EffectiveMinimumWageExemptionEmployeeRates()
	minimumWageSGK, err := checkedRate(minimumWageExemptionSGKRate, minimumWageGross, "employee.days")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	minimumWageUnemployment, err := checkedRate(minimumWageExemptionUnemploymentRate, minimumWageGross, "employee.days")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	minimumWageTaxBase, err := checkedSub(minimumWageGross, minimumWageSGK, "employee.days")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	minimumWageTaxBase, err = checkedSub(minimumWageTaxBase, minimumWageUnemployment, "employee.days")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	if minimumWageTaxBase < 0 {
		minimumWageTaxBase = 0
	}
	priorMinimumWageTaxBase := in.PriorState.CumulativeMinimumWageTaxBaseBeforePeriod
	currentCumulativeMinimumWageTaxBase, err := checkedAdd(priorMinimumWageTaxBase, minimumWageTaxBase, "prior_state.cumulative_minimum_wage_tax_base_before_period")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	minimumWageTax, err := e.taxDelta(priorMinimumWageTaxBase, currentCumulativeMinimumWageTaxBase, "prior_state.cumulative_minimum_wage_tax_base_before_period")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	incomeTaxExemption := money.Min(incomeTaxBeforeExemption, minimumWageTax)
	incomeTax, err := checkedSub(incomeTaxBeforeExemption, incomeTaxExemption, "prior_state")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	if incomeTax < 0 {
		incomeTax = 0
	}
	if incomeTaxExemption > 0 {
		result.Explanations = append(result.Explanations, "Asgari ücret gelir vergisi istisnası uygulandı.")
	}

	var incomeTaxWithholdingRelief money.Money
	incomeTaxPayable := incomeTax
	var wageTaxGrossLimit money.Money
	var appliedWageTaxRate money.Rate
	var appliedWageTaxEligibleGross money.Money
	var appliedWageTaxCappedGross money.Money
	if len(appliedWageTaxIncentives) > 0 {
		applied := appliedWageTaxIncentives[0]
		if applied.Claim.EligibleGrossAmount > incomeTaxGross {
			return domain.CalculationResult{}, &ValidationError{Issues: []Issue{{
				Code:    "wage_tax_incentive_base_exceeds_wage",
				Field:   applied.Field + ".eligible_gross_amount",
				Message: "uygun brüt ücret gelir vergisine tabi brüt kazanç toplamını aşamaz",
			}}}
		}
		wageTaxGrossLimit, err = checkedMulInt(params.MonthlyGrossMinimumWage, applied.Rule.GrossLimitMinimumWageMultiplier, applied.Field+".eligible_gross_amount")
		if err != nil {
			return domain.CalculationResult{}, err
		}
		appliedWageTaxEligibleGross = applied.Claim.EligibleGrossAmount
		appliedWageTaxCappedGross = money.Min(appliedWageTaxEligibleGross, wageTaxGrossLimit)
		eligibleCumulativeTaxBase, addErr := checkedAdd(priorTaxBase, appliedWageTaxCappedGross, applied.Field+".eligible_gross_amount")
		if addErr != nil {
			return domain.CalculationResult{}, addErr
		}
		eligibleGrossTax, taxErr := e.taxDelta(priorTaxBase, eligibleCumulativeTaxBase, applied.Field+".eligible_gross_amount")
		if taxErr != nil {
			return domain.CalculationResult{}, taxErr
		}
		eligibleTaxAfterMinimumWage, subErr := checkedSub(eligibleGrossTax, incomeTaxExemption, applied.Field+".eligible_gross_amount")
		if subErr != nil {
			return domain.CalculationResult{}, subErr
		}
		if eligibleTaxAfterMinimumWage < 0 {
			eligibleTaxAfterMinimumWage = 0
		}
		eligibleTaxAfterMinimumWage = money.Min(eligibleTaxAfterMinimumWage, incomeTax)
		appliedWageTaxRate, err = wageTaxReliefRate(applied)
		if err != nil {
			return domain.CalculationResult{}, err
		}
		incomeTaxWithholdingRelief, err = checkedRate(appliedWageTaxRate, eligibleTaxAfterMinimumWage, applied.Field+".eligible_gross_amount")
		if err != nil {
			return domain.CalculationResult{}, err
		}
		incomeTaxPayable, err = checkedSub(incomeTax, incomeTaxWithholdingRelief, applied.Field+".eligible_gross_amount")
		if err != nil {
			return domain.CalculationResult{}, err
		}
	}

	minimumWageStampTaxExempt := money.Min(stampTaxGross, minimumWageGross)
	stampTaxExempt := minimumWageStampTaxExempt
	var stampTaxIncentiveExempt money.Money
	if len(appliedWageTaxIncentives) > 0 && appliedWageTaxIncentives[0].Rule.StampTaxExemption {
		incentiveExemptTarget := money.Min(stampTaxGross, appliedWageTaxCappedGross)
		if incentiveExemptTarget > stampTaxExempt {
			stampTaxIncentiveExempt, err = checkedSub(incentiveExemptTarget, stampTaxExempt, appliedWageTaxIncentives[0].Field+".eligible_gross_amount")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			stampTaxExempt = incentiveExemptTarget
		}
	}
	stampTaxBase, err := checkedSub(stampTaxGross, stampTaxExempt, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	if stampTaxBase < 0 {
		stampTaxBase = 0
	}
	stampTax, err := checkedRate(params.StampTaxRate, stampTaxBase, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	if stampTaxExempt > 0 {
		result.Explanations = append(result.Explanations, "Asgari ücret damga vergisi istisnası uygulandı.")
	}
	var stampTaxRelief money.Money
	if stampTaxIncentiveExempt > 0 {
		stampTaxRelief, err = checkedRate(params.StampTaxRate, stampTaxIncentiveExempt, "wage_tax_incentives")
		if err != nil {
			return domain.CalculationResult{}, err
		}
	}
	if len(appliedWageTaxIncentives) > 0 {
		applied := appliedWageTaxIncentives[0]
		result.EmployerTaxIncentives = append(result.EmployerTaxIncentives, domain.WageTaxIncentiveLineItem{
			Code:                       applied.Rule.Code,
			Description:                applied.Rule.Description,
			EligibleGrossAmount:        appliedWageTaxEligibleGross,
			CappedEligibleGrossAmount:  appliedWageTaxCappedGross,
			GrossLimit:                 wageTaxGrossLimit,
			IncomeTaxReliefRate:        appliedWageTaxRate,
			IncomeTaxWithholdingRelief: incomeTaxWithholdingRelief,
			StampTaxExemptBase:         stampTaxIncentiveExempt,
			StampTaxRelief:             stampTaxRelief,
			RuleID:                     applied.Rule.RuleID,
			SourceIDs:                  applied.Rule.SourceIDs(),
		})
		result.Explanations = append(result.Explanations, applied.Rule.Description+" uygulandı; gelir vergisi kesintisi ile işveren stopaj terkini ayrı gösterildi.")
	}

	employerRates := map[string]money.Rate{
		rules.EmployerComponentLongTerm:     params.EmployerLongTermRate,
		rules.EmployerComponentHealth:       params.EmployerHealthRate,
		rules.EmployerComponentShortTerm:    params.EmployerShortTermRate,
		rules.EmployerComponentUnemployment: params.EmployerUnemploymentRate,
	}
	incentiveAmounts := make(map[string]money.Money, len(appliedIncentives))
	for _, incentive := range appliedIncentives {
		if incentive.CoversRemainingBalance() {
			continue
		}
		rate := *incentive.Rate
		for _, component := range incentive.TargetComponents() {
			before, err := checkedRate(employerRates[component], sgkBase, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			employerRates[component] -= rate
			after, err := checkedRate(employerRates[component], sgkBase, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			reduction, err := checkedSub(before, after, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			incentiveAmounts[incentive.Code], err = checkedAdd(incentiveAmounts[incentive.Code], reduction, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
		}
	}
	for _, incentive := range appliedIncentives {
		if !incentive.CoversRemainingBalance() {
			continue
		}
		if incentive.CoversRemainingBalanceByRate() && incentive.Claim.EligiblePremiumBase > sgkBase {
			return domain.CalculationResult{}, &ValidationError{Issues: []Issue{{
				Code:    "incentive_base_exceeds_sgk_base",
				Field:   incentive.Field + ".eligible_premium_base",
				Message: "teşvike uygun PEK hesaplanan SGK matrahını aşamaz",
			}}}
		}
	}
	employerComponentAmounts := make(map[string]money.Money, len(employerRates))
	for component, rate := range employerRates {
		employerComponentAmounts[component], err = checkedRate(rate, sgkBase, "incentives")
		if err != nil {
			return domain.CalculationResult{}, err
		}
	}
	for _, incentive := range appliedIncentives {
		if !incentive.CoversRemainingBalance() {
			continue
		}
		eligibleBase := sgkBase
		coverageRate := money.Rate(1_000_000)
		if incentive.CoversRemainingBalanceByRate() {
			eligibleBase = incentive.Claim.EligiblePremiumBase
			coverageRate = *incentive.Rate
		}
		for _, component := range incentive.TargetComponents() {
			eligibleRemaining, err := checkedRate(employerRates[component], eligibleBase, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			covered, err := checkedRate(coverageRate, eligibleRemaining, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			covered = money.Min(covered, employerComponentAmounts[component])
			incentiveAmounts[incentive.Code], err = checkedAdd(incentiveAmounts[incentive.Code], covered, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			employerComponentAmounts[component], err = checkedSub(employerComponentAmounts[component], covered, "incentives")
			if err != nil {
				return domain.CalculationResult{}, err
			}
		}
	}
	employerLongTerm := employerComponentAmounts[rules.EmployerComponentLongTerm]
	employerHealth := employerComponentAmounts[rules.EmployerComponentHealth]
	employerShortTerm := employerComponentAmounts[rules.EmployerComponentShortTerm]
	employerUnemployment := employerComponentAmounts[rules.EmployerComponentUnemployment]
	employerSocial, err := checkedAdd(employerLongTerm, employerHealth, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	employerSocial, err = checkedAdd(employerSocial, employerShortTerm, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	employerTotal, err := checkedAdd(employerGross, employerSocial, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	employerTotal, err = checkedAdd(employerTotal, employerUnemployment, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	if incomeTaxWithholdingRelief > 0 {
		employerTotal, err = checkedSub(employerTotal, incomeTaxWithholdingRelief, "wage_tax_incentives")
		if err != nil {
			return domain.CalculationResult{}, err
		}
	}
	for _, appliedSupport := range appliedEmployerSupports {
		supportAmount, err := appliedSupport.Rule.UnitAmount.MulIntChecked(int64(appliedSupport.Claim.AllocatedEligiblePremiumDays))
		if err != nil {
			return domain.CalculationResult{}, amountRangeError(appliedSupport.Field + ".allocated_eligible_premium_days")
		}
		if supportAmount > employerTotal {
			return domain.CalculationResult{}, &ValidationError{Issues: []Issue{{
				Code:    "employer_support_exceeds_cost",
				Field:   appliedSupport.Field + ".allocated_eligible_premium_days",
				Message: "tahsis edilen destek tutarı bu hesap sonucundaki işveren maliyetini aşamaz",
			}}}
		}
		employerTotal, err = checkedSub(employerTotal, supportAmount, "employer_supports")
		if err != nil {
			return domain.CalculationResult{}, err
		}
		result.EmployerSupports = append(result.EmployerSupports, domain.EmployerSupportLineItem{
			Code:                         appliedSupport.Rule.Code,
			Description:                  appliedSupport.Rule.Description,
			AllocatedEligiblePremiumDays: appliedSupport.Claim.AllocatedEligiblePremiumDays,
			UnitAmount:                   appliedSupport.Rule.UnitAmount,
			Amount:                       supportAmount,
			RuleID:                       appliedSupport.Rule.RuleID,
			SourceID:                     appliedSupport.Rule.SourceID,
		})
		result.Explanations = append(result.Explanations, appliedSupport.Rule.Description+" uygulandı.")
	}

	result.GrossTotal = grossTotal
	result.Bases = domain.Bases{
		SGKRaw:                        rawSGKBase,
		SGK:                           sgkBase,
		IncomeTaxGross:                incomeTaxGross,
		EmployeeSocialContributions:   employeeSocialContributions,
		IncomeTaxBaseBeforeDeductions: incomeTaxBaseBeforeDeductions,
		IncomeTaxDeductions:           incomeTaxDeductionTotal,
		IncomeTax:                     incomeTax,
		IncomeTaxBase:                 incomeTaxBase,
		IncomeTaxBeforeExemption:      incomeTaxBeforeExemption,
		IncomeTaxExemption:            incomeTaxExemption,
		IncomeTaxWithholdingRelief:    incomeTaxWithholdingRelief,
		IncomeTaxPayable:              incomeTaxPayable,
		StampTaxGross:                 stampTaxGross,
		StampTaxExempt:                stampTaxExempt,
		StampTaxIncentiveExempt:       stampTaxIncentiveExempt,
		StampTaxBase:                  stampTaxBase,
		StampTax:                      stampTax,
	}
	if e.config.EffectiveInsuranceRegime() == rules.InsuranceRegimeSGDP4A {
		result.EmployeeDeductions = []domain.LineItem{
			line("employee_sgdp", "Çalışan sosyal güvenlik destek primi", employeeSGK, e.config.RuleRefs.EmployeeSGK),
			line("income_tax", "Gelir vergisi kesintisi", incomeTax, e.config.RuleRefs.IncomeTax),
			line("stamp_tax", "Damga vergisi kesintisi", stampTax, e.config.RuleRefs.StampTax),
		}
	} else {
		result.EmployeeDeductions = []domain.LineItem{
			line("employee_sgk", "Çalışan SGK primi", employeeSGK, e.config.RuleRefs.EmployeeSGK),
			line("employee_unemployment", "Çalışan işsizlik sigortası primi", employeeUnemployment, e.config.RuleRefs.EmployeeUnemployment),
			line("income_tax", "Gelir vergisi kesintisi", incomeTax, e.config.RuleRefs.IncomeTax),
			line("stamp_tax", "Damga vergisi kesintisi", stampTax, e.config.RuleRefs.StampTax),
		}
	}
	result.Taxes = []domain.LineItem{
		line("income_tax", "Terkin sonrası vergi dairesine ödenecek gelir vergisi", incomeTaxPayable, e.config.RuleRefs.IncomeTax),
		line("stamp_tax", "Damga vergisi", stampTax, e.config.RuleRefs.StampTax),
	}
	if e.config.EffectiveInsuranceRegime() == rules.InsuranceRegimeSGDP4A {
		result.EmployerCosts = []domain.LineItem{
			line("employer_sgdp", "İşveren sosyal güvenlik destek primi", employerLongTerm, e.config.RuleRefs.EmployerLongTerm),
			line("employer_short_term", "İşveren kısa vadeli sigorta kolları", employerShortTerm, e.config.RuleRefs.EmployerShortTerm),
			line("total_employer_cost", "İşveren toplam maliyeti", employerTotal, e.config.RuleRefs.EmployerTotalCost),
		}
	} else {
		result.EmployerCosts = []domain.LineItem{
			line("employer_long_term", "İşveren uzun vadeli sigorta kolları", employerLongTerm, e.config.RuleRefs.EmployerLongTerm),
			line("employer_health", "İşveren genel sağlık sigortası", employerHealth, e.config.RuleRefs.EmployerHealth),
			line("employer_short_term", "İşveren kısa vadeli sigorta kolları", employerShortTerm, e.config.RuleRefs.EmployerShortTerm),
			line("employer_unemployment", "İşveren işsizlik sigortası", employerUnemployment, e.config.RuleRefs.EmployerUnemployment),
			line("total_employer_cost", "İşveren toplam maliyeti", employerTotal, e.config.RuleRefs.EmployerTotalCost),
		}
	}
	for _, incentive := range appliedIncentives {
		result.EmployerIncentives = append(result.EmployerIncentives, line(
			incentive.Code,
			incentive.Description,
			incentiveAmounts[incentive.Code],
			rules.RuleRef{ID: incentive.RuleID, SourceID: incentive.SourceID},
		))
		result.Explanations = append(result.Explanations, incentive.Description+" uygulandı.")
	}
	result.NetPay, err = checkedSub(grossTotal, employeeSGK, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.NetPay, err = checkedSub(result.NetPay, employeeUnemployment, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.NetPay, err = checkedSub(result.NetPay, incomeTax, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.NetPay, err = checkedSub(result.NetPay, stampTax, "earnings")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.NextState = domain.PriorState{
		Year:                                     in.PriorState.Year,
		AsOfPeriod:                               in.Period,
		CumulativeIncomeTaxBaseBeforePeriod:      currentCumulativeTaxBase,
		CumulativeMinimumWageTaxBaseBeforePeriod: currentCumulativeMinimumWageTaxBase,
		CumulativeInsurancePensionDeductionBeforePeriod: currentCumulativeInsurancePensionDeduction,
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
		for _, sourceID := range incentive.AdditionalSourceIDs {
			addTrace(&result, incentive.RuleID, sourceID, e.config)
		}
	}
	for _, appliedSupport := range appliedEmployerSupports {
		addTrace(&result, appliedSupport.Rule.RuleID, appliedSupport.Rule.SourceID, e.config)
		for _, sourceID := range appliedSupport.Rule.AdditionalSourceIDs {
			addTrace(&result, appliedSupport.Rule.RuleID, sourceID, e.config)
		}
	}
	for _, applied := range appliedWageTaxIncentives {
		addTrace(&result, applied.Rule.RuleID, applied.Rule.SourceID, e.config)
		for _, sourceID := range applied.Rule.AdditionalSourceIDs {
			addTrace(&result, applied.Rule.RuleID, sourceID, e.config)
		}
	}
	for _, deduction := range result.IncomeTaxDeductions {
		for _, sourceID := range deduction.SourceIDs {
			addTrace(&result, deduction.RuleID, sourceID, e.config)
		}
	}
	if len(result.IncomeTaxDeductions) > 0 && e.config.IncomeTaxDeductionLimits != nil {
		limits := e.config.IncomeTaxDeductionLimits
		addTrace(&result, limits.RuleID, limits.SourceID, e.config)
	}

	return result, nil
}

type calculatedEarningAmounts struct {
	TotalAmount           money.Money
	SGKBaseAmount         money.Money
	SGKExemptAmount       money.Money
	IncomeTaxBaseAmount   money.Money
	IncomeTaxExemptAmount money.Money
	StampTaxBaseAmount    money.Money
	StampTaxExemptAmount  money.Money
	Segments              []domain.EarningSegmentLineItem
}

func calculateEarningAmounts(rule rules.EarningType, earning domain.Earning, period, field string) (calculatedEarningAmounts, error) {
	if len(earning.Segments) == 0 {
		amount, err := checkedMulInt(earning.Amount, earning.Quantity, field+".quantity")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		from, to, err := payrollMonthRange(period)
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		sgkBase, sgkExempt, err := earningBaseAmountsForRange(rule.BaseTreatment(rules.EarningBaseSGK), amount, earning.Quantity, from, to, field+".sgk_base")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		incomeBase, incomeExempt, err := earningBaseAmountsForRange(rule.BaseTreatment(rules.EarningBaseIncomeTax), amount, earning.Quantity, from, to, field+".income_tax_base")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		stampBase, stampExempt, err := earningBaseAmountsForRange(rule.BaseTreatment(rules.EarningBaseStampTax), amount, earning.Quantity, from, to, field+".stamp_tax_base")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		return calculatedEarningAmounts{
			TotalAmount:           amount,
			SGKBaseAmount:         sgkBase,
			SGKExemptAmount:       sgkExempt,
			IncomeTaxBaseAmount:   incomeBase,
			IncomeTaxExemptAmount: incomeExempt,
			StampTaxBaseAmount:    stampBase,
			StampTaxExemptAmount:  stampExempt,
		}, nil
	}

	result := calculatedEarningAmounts{Segments: make([]domain.EarningSegmentLineItem, 0, len(earning.Segments))}
	for index, segment := range earning.Segments {
		segmentField := fmt.Sprintf("%s.segments[%d]", field, index)
		from, fromErr := time.Parse("2006-01-02", segment.ValidFrom)
		to, toErr := time.Parse("2006-01-02", segment.ValidTo)
		if fromErr != nil || toErr != nil {
			return calculatedEarningAmounts{}, fmt.Errorf("%s: invalid earning segment date", segmentField)
		}
		amount, err := checkedMulInt(earning.Amount, segment.Quantity, segmentField+".quantity")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		sgkBase, sgkExempt, err := earningBaseAmountsForRange(rule.BaseTreatment(rules.EarningBaseSGK), amount, segment.Quantity, from, to, segmentField+".sgk_base")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		incomeBase, incomeExempt, err := earningBaseAmountsForRange(rule.BaseTreatment(rules.EarningBaseIncomeTax), amount, segment.Quantity, from, to, segmentField+".income_tax_base")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		stampBase, stampExempt, err := earningBaseAmountsForRange(rule.BaseTreatment(rules.EarningBaseStampTax), amount, segment.Quantity, from, to, segmentField+".stamp_tax_base")
		if err != nil {
			return calculatedEarningAmounts{}, err
		}
		for _, accumulator := range []struct {
			target *money.Money
			value  money.Money
		}{
			{target: &result.TotalAmount, value: amount},
			{target: &result.SGKBaseAmount, value: sgkBase},
			{target: &result.SGKExemptAmount, value: sgkExempt},
			{target: &result.IncomeTaxBaseAmount, value: incomeBase},
			{target: &result.IncomeTaxExemptAmount, value: incomeExempt},
			{target: &result.StampTaxBaseAmount, value: stampBase},
			{target: &result.StampTaxExemptAmount, value: stampExempt},
		} {
			*accumulator.target, err = checkedAdd(*accumulator.target, accumulator.value, segmentField)
			if err != nil {
				return calculatedEarningAmounts{}, err
			}
		}
		result.Segments = append(result.Segments, domain.EarningSegmentLineItem{
			ValidFrom:             segment.ValidFrom,
			ValidTo:               segment.ValidTo,
			Quantity:              segment.Quantity,
			TotalAmount:           amount,
			SGKBaseAmount:         sgkBase,
			SGKExemptAmount:       sgkExempt,
			IncomeTaxBaseAmount:   incomeBase,
			IncomeTaxExemptAmount: incomeExempt,
			StampTaxBaseAmount:    stampBase,
			StampTaxExemptAmount:  stampExempt,
		})
	}
	return result, nil
}

func earningBaseAmountsForRange(treatment rules.EarningBaseTreatment, amount money.Money, quantity int64, from, to time.Time, field string) (money.Money, money.Money, error) {
	if treatment.Kind == rules.EarningBaseTreatmentDatedPerUnitExemption {
		period, exists := treatment.PeriodForRange(from, to)
		if !exists {
			return 0, 0, fmt.Errorf("%s: earning segment is not covered by one dated treatment period", field)
		}
		treatment = rules.EarningBaseTreatment{
			Kind:             rules.EarningBaseTreatmentPerUnitExemption,
			ExemptionPerUnit: period.ExemptionPerUnit,
		}
	}
	return earningBaseAmounts(treatment, amount, quantity, field)
}

func earningBaseAmounts(treatment rules.EarningBaseTreatment, amount money.Money, quantity int64, field string) (money.Money, money.Money, error) {
	switch treatment.Kind {
	case rules.EarningBaseTreatmentIncluded:
		return amount, 0, nil
	case rules.EarningBaseTreatmentExcluded:
		return 0, amount, nil
	case rules.EarningBaseTreatmentPerUnitExemption:
		maximumExemption, err := checkedMulInt(treatment.ExemptionPerUnit, quantity, field+".exemption_per_unit")
		if err != nil {
			return 0, 0, err
		}
		exempt := money.Min(amount, maximumExemption)
		base, err := checkedSub(amount, exempt, field)
		if err != nil {
			return 0, 0, err
		}
		return base, exempt, nil
	default:
		return 0, 0, fmt.Errorf("%s: unsupported earning base treatment %q", field, treatment.Kind)
	}
}

func payrollMonthRange(period string) (time.Time, time.Time, error) {
	start, err := time.Parse("2006-01", period)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid payroll period %q", period)
	}
	return start, start.AddDate(0, 1, -1), nil
}

func (e *Engine) calculateIncomeTaxDeductions(in domain.CalculationInput, grossWage, taxBaseBeforeDeductions money.Money) (money.Money, money.Money, []domain.IncomeTaxDeductionLineItem, []domain.InternalSharedLimitReservationResult, error) {
	prior := in.PriorState.CumulativeInsurancePensionDeductionBeforePeriod
	lines := make([]domain.IncomeTaxDeductionLineItem, 0, len(in.IncomeTaxDeductions)+len(in.InternalIncomeTaxDeductions))
	reservationResults := make([]domain.InternalSharedLimitReservationResult, 0, len(in.InternalSharedLimitReservations))
	if len(in.IncomeTaxDeductions) == 0 && len(in.InternalIncomeTaxDeductions) == 0 && len(in.InternalSharedLimitReservations) == 0 {
		return 0, prior, lines, reservationResults, nil
	}

	limits := e.config.IncomeTaxDeductionLimits
	monthlyLimit, err := checkedRate(limits.MonthlyGrossWageRate, grossWage, "income_tax_deductions")
	if err != nil {
		return 0, 0, nil, nil, err
	}
	annualLimit, err := checkedMulInt(e.config.Parameters.MonthlyGrossMinimumWage, limits.AnnualMinimumWageMultiplier, "prior_state.cumulative_insurance_pension_deduction_before_period")
	if err != nil {
		return 0, 0, nil, nil, err
	}
	annualRemaining, err := checkedSub(annualLimit, prior, "prior_state.cumulative_insurance_pension_deduction_before_period")
	if err != nil {
		return 0, 0, nil, nil, err
	}
	if annualRemaining < 0 {
		annualRemaining = 0
	}
	sharedRemaining := money.Min(monthlyLimit, annualRemaining)
	wageBaseRemaining := taxBaseBeforeDeductions
	annualRemainingForLine := annualRemaining
	var wageAppliedTotal, sharedAppliedTotal money.Money

	type deductionCandidate struct {
		code          string
		description   string
		premiumAmount money.Money
		eligibleRate  money.Rate
		ruleID        string
		sourceIDs     []string
		field         string
	}
	candidates := make([]deductionCandidate, 0, len(in.IncomeTaxDeductions)+len(in.InternalIncomeTaxDeductions))
	for index, claim := range in.IncomeTaxDeductions {
		rule, _ := e.config.IncomeTaxDeduction(claim.Code)
		candidates = append(candidates, deductionCandidate{
			code: rule.Code, description: rule.Description, premiumAmount: claim.PremiumAmount,
			eligibleRate: rule.EligibleRate, ruleID: rule.RuleID, sourceIDs: rule.SourceIDs(),
			field: fmt.Sprintf("income_tax_deductions[%d].premium_amount", index),
		})
	}
	for index, candidate := range in.InternalIncomeTaxDeductions {
		candidates = append(candidates, deductionCandidate{
			code: candidate.Code, description: candidate.Description, premiumAmount: candidate.PremiumAmount,
			eligibleRate: candidate.EligibleRate, ruleID: candidate.RuleID,
			sourceIDs: append([]string(nil), candidate.SourceIDs...),
			field:     fmt.Sprintf("internal_income_tax_deductions[%d].premium_amount", index),
		})
	}

	allocateWageDeductions := func() error {
		for _, candidate := range candidates {
			eligibleAmount, err := checkedRate(candidate.eligibleRate, candidate.premiumAmount, candidate.field)
			if err != nil {
				return err
			}
			appliedAmount := money.Min(eligibleAmount, sharedRemaining)
			appliedAmount = money.Min(appliedAmount, wageBaseRemaining)
			unappliedAmount, err := checkedSub(eligibleAmount, appliedAmount, candidate.field)
			if err != nil {
				return err
			}
			sharedRemaining, err = checkedSub(sharedRemaining, appliedAmount, candidate.field)
			if err != nil {
				return err
			}
			wageBaseRemaining, err = checkedSub(wageBaseRemaining, appliedAmount, candidate.field)
			if err != nil {
				return err
			}
			wageAppliedTotal, err = checkedAdd(wageAppliedTotal, appliedAmount, candidate.field)
			if err != nil {
				return err
			}
			sharedAppliedTotal, err = checkedAdd(sharedAppliedTotal, appliedAmount, candidate.field)
			if err != nil {
				return err
			}
			lines = append(lines, domain.IncomeTaxDeductionLineItem{
				Code: candidate.code, Description: candidate.description, PremiumAmount: candidate.premiumAmount,
				EligibleRate: candidate.eligibleRate, EligibleAmount: eligibleAmount, AppliedAmount: appliedAmount,
				UnappliedAmount: unappliedAmount, MonthlyGrossWageLimit: monthlyLimit,
				AnnualLimitRemainingBefore: annualRemainingForLine, RuleID: candidate.ruleID,
				SourceIDs: append([]string(nil), candidate.sourceIDs...),
			})
			annualRemainingForLine, err = checkedSub(annualRemainingForLine, appliedAmount, candidate.field)
			if err != nil {
				return err
			}
		}
		return nil
	}

	allocateReservations := func() error {
		for index, reservation := range in.InternalSharedLimitReservations {
			field := fmt.Sprintf("internal_shared_limit_reservations[%d].amount", index)
			appliedAmount := money.Min(reservation.Amount, sharedRemaining)
			unappliedAmount, err := checkedSub(reservation.Amount, appliedAmount, field)
			if err != nil {
				return err
			}
			sharedRemaining, err = checkedSub(sharedRemaining, appliedAmount, field)
			if err != nil {
				return err
			}
			sharedAppliedTotal, err = checkedAdd(sharedAppliedTotal, appliedAmount, field)
			if err != nil {
				return err
			}
			reservationResults = append(reservationResults, domain.InternalSharedLimitReservationResult{
				Code: reservation.Code, RequestedAmount: reservation.Amount,
				AppliedAmount: appliedAmount, UnappliedAmount: unappliedAmount,
			})
			annualRemainingForLine, err = checkedSub(annualRemainingForLine, appliedAmount, field)
			if err != nil {
				return err
			}
		}
		return nil
	}

	if in.TaxDeductionAllocationPriority == rules.TaxDeductionPriorityPensionFirst {
		if err := allocateReservations(); err != nil {
			return 0, 0, nil, nil, err
		}
		if err := allocateWageDeductions(); err != nil {
			return 0, 0, nil, nil, err
		}
	} else {
		if err := allocateWageDeductions(); err != nil {
			return 0, 0, nil, nil, err
		}
		if err := allocateReservations(); err != nil {
			return 0, 0, nil, nil, err
		}
	}

	current, err := checkedAdd(prior, sharedAppliedTotal, "prior_state.cumulative_insurance_pension_deduction_before_period")
	if err != nil {
		return 0, 0, nil, nil, err
	}
	return wageAppliedTotal, current, lines, reservationResults, nil
}

// CalculateBatch validates the complete workplace-period allocation before it
// calculates any employee. A validation failure therefore never returns a
// partially calculated batch.
func (e *Engine) CalculateBatch(ctx context.Context, in domain.BatchCalculationInput) (domain.BatchCalculationResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.BatchCalculationResult{}, err
	}
	if err := e.validateBatchInput(in); err != nil {
		return domain.BatchCalculationResult{}, err
	}

	results := make([]domain.CalculationResult, 0, len(in.Calculations))
	var totals domain.BatchCalculationTotals
	for _, calculation := range in.Calculations {
		if err := ctx.Err(); err != nil {
			return domain.BatchCalculationResult{}, err
		}
		result, err := e.Calculate(ctx, calculation)
		if err != nil {
			return domain.BatchCalculationResult{}, err
		}
		if err := accumulateBatchTotals(&totals, result); err != nil {
			return domain.BatchCalculationResult{}, err
		}
		results = append(results, result)
	}

	reconciliations := make([]domain.EmployerSupportReconciliationResult, 0, len(in.EmployerSupportReconciliations))
	for _, requested := range in.EmployerSupportReconciliations {
		support, _ := e.config.EmployerSupport(requested.Code)
		amount, err := support.UnitAmount.MulIntChecked(int64(requested.WorkplaceEligiblePremiumDays))
		if err != nil {
			return domain.BatchCalculationResult{}, fmt.Errorf("employer support reconciliation %s: %w", requested.Code, err)
		}
		reconciliations = append(reconciliations, domain.EmployerSupportReconciliationResult{
			Code:                         requested.Code,
			WorkplaceEligiblePremiumDays: requested.WorkplaceEligiblePremiumDays,
			AllocatedEligiblePremiumDays: requested.WorkplaceEligiblePremiumDays,
			UnitAmount:                   support.UnitAmount,
			Amount:                       amount,
			Reconciled:                   true,
			RuleID:                       support.RuleID,
			SourceID:                     support.SourceID,
		})
	}

	return domain.BatchCalculationResult{
		WorkplaceID:                    in.WorkplaceID,
		ProfileID:                      e.config.ProfileID,
		RuleSetVersion:                 e.config.RuleSetVersion,
		RuleSetSHA256:                  e.config.ArtifactSHA256,
		Period:                         in.Calculations[0].Period,
		CalculationCount:               len(results),
		Totals:                         totals,
		Calculations:                   results,
		EmployerSupportReconciliations: reconciliations,
	}, nil
}

func accumulateBatchTotals(totals *domain.BatchCalculationTotals, result domain.CalculationResult) error {
	add := func(target *money.Money, value money.Money, field string) error {
		total, err := target.AddChecked(value)
		if err != nil {
			return &ValidationError{Issues: []Issue{{
				Code:    "batch_total_out_of_range",
				Field:   "totals." + field,
				Message: "batch toplamı desteklenen para aralığını aşıyor",
			}}}
		}
		*target = total
		return nil
	}
	if err := add(&totals.GrossTotal, result.GrossTotal, "gross_total"); err != nil {
		return err
	}
	if err := add(&totals.NetPayTotal, result.NetPay, "net_pay_total"); err != nil {
		return err
	}
	for _, item := range result.EmployeeDeductions {
		if err := add(&totals.EmployeeDeductionsTotal, item.Amount, "employee_deductions_total"); err != nil {
			return err
		}
	}
	for _, item := range result.Taxes {
		if err := add(&totals.TaxesTotal, item.Amount, "taxes_total"); err != nil {
			return err
		}
	}
	for _, item := range result.EmployerCosts {
		if item.Code == "total_employer_cost" {
			if err := add(&totals.EmployerCostTotal, item.Amount, "employer_cost_total"); err != nil {
				return err
			}
		}
	}
	for _, item := range result.EmployerIncentives {
		if err := add(&totals.EmployerIncentivesTotal, item.Amount, "employer_incentives_total"); err != nil {
			return err
		}
	}
	for _, item := range result.EmployerTaxIncentives {
		if err := add(&totals.EmployerTaxIncentivesTotal, item.IncomeTaxWithholdingRelief, "employer_tax_incentives_total"); err != nil {
			return err
		}
	}
	for _, item := range result.EmployerSupports {
		if err := add(&totals.EmployerSupportsTotal, item.Amount, "employer_supports_total"); err != nil {
			return err
		}
	}
	for _, item := range result.IncomeTaxDeductions {
		if err := add(&totals.IncomeTaxDeductionsTotal, item.AppliedAmount, "income_tax_deductions_total"); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) validateBatchInput(in domain.BatchCalculationInput) error {
	validation := &ValidationError{}
	add := func(code, field, message string) {
		validation.Issues = append(validation.Issues, Issue{Code: code, Field: field, Message: message})
	}
	if strings.TrimSpace(in.WorkplaceID) == "" {
		add("missing_required_fact", "workplace_id", "opaque işyeri kimliği zorunludur")
	}
	if in.EmployerSupportReconciliations == nil {
		add("missing_required_fact", "employer_support_reconciliations", "işveren desteği kullanılmasa da mutabakat dizisi açıkça gönderilmelidir")
	}
	if len(in.Calculations) == 0 {
		add("missing_required_fact", "calculations", "en az bir çalışan hesabı zorunludur")
		return validation
	}
	if len(in.Calculations) > maxBatchCalculations {
		add("batch_too_large", "calculations", "bir batch isteği en fazla 500 çalışan hesabı içerebilir")
	}

	first := in.Calculations[0]
	seenEmployees := make(map[string]int, len(in.Calculations))
	allocatedDays := make(map[string]int)
	for index, calculation := range in.Calculations {
		if err := e.validateInput(calculation); err != nil {
			var inputValidation *ValidationError
			if errors.As(err, &inputValidation) {
				for _, issue := range inputValidation.Issues {
					add(issue.Code, fmt.Sprintf("calculations[%d].%s", index, issue.Field), issue.Message)
				}
			}
		}
		prefix := fmt.Sprintf("calculations[%d]", index)
		if index > 0 {
			if calculation.ProfileID != first.ProfileID {
				add("batch_cohort_mismatch", prefix+".profile_id", "batch içindeki tüm hesaplar aynı profile_id değerini kullanmalıdır")
			}
			if calculation.RuleSetVersion != first.RuleSetVersion {
				add("batch_cohort_mismatch", prefix+".rule_set_version", "batch içindeki tüm hesaplar aynı rule_set_version değerini kullanmalıdır")
			}
			if calculation.Period != first.Period {
				add("batch_cohort_mismatch", prefix+".period", "batch içindeki tüm hesaplar aynı period değerini kullanmalıdır")
			}
			if calculation.PaymentDate != first.PaymentDate {
				add("batch_cohort_mismatch", prefix+".payment_date", "batch içindeki tüm hesaplar aynı payment_date değerini kullanmalıdır")
			}
			if calculation.Company != first.Company {
				add("batch_cohort_mismatch", prefix+".company", "batch içindeki tüm hesaplar aynı işyeri gerçeklerini kullanmalıdır")
			}
		}
		if previous, duplicate := seenEmployees[calculation.Employee.OpaqueID]; calculation.Employee.OpaqueID != "" && duplicate {
			add("duplicate_employee", prefix+".employee.opaque_id", fmt.Sprintf("çalışan kimliği calculations[%d] içinde zaten kullanıldı", previous))
		} else if calculation.Employee.OpaqueID != "" {
			seenEmployees[calculation.Employee.OpaqueID] = index
		}
		for _, claim := range calculation.EmployerSupports {
			if claim.AllocatedEligiblePremiumDays >= 1 && claim.AllocatedEligiblePremiumDays <= 30 && claim.AllocatedEligiblePremiumDays <= calculation.Employee.Days {
				allocatedDays[claim.Code] += claim.AllocatedEligiblePremiumDays
			}
		}
	}

	seenReconciliations := make(map[string]struct{}, len(in.EmployerSupportReconciliations))
	for index, reconciliation := range in.EmployerSupportReconciliations {
		field := fmt.Sprintf("employer_support_reconciliations[%d]", index)
		if reconciliation.Code == "" {
			add("missing_required_fact", field+".code", "işveren desteği kodu zorunludur")
			continue
		}
		if _, duplicate := seenReconciliations[reconciliation.Code]; duplicate {
			add("duplicate_employer_support_reconciliation", field+".code", "aynı işveren desteği mutabakatı yalnızca bir kez gönderilebilir")
			continue
		}
		seenReconciliations[reconciliation.Code] = struct{}{}
		support, exists := e.config.EmployerSupport(reconciliation.Code)
		if !exists {
			add("unknown_employer_support_code", field+".code", "işveren desteği kodu config içinde tanımlı değil")
			continue
		}
		if !reconciliation.CompleteAllocationConfirmed {
			add("employer_support_reconciliation_not_confirmed", field+".complete_allocation_confirmed", "işyeri uygun günlerinin eksiksiz tahsis edildiği çağıran sistem tarafından doğrulanmalıdır")
		}
		if reconciliation.WorkplaceEligiblePremiumDays < 1 {
			add("invalid_range", field+".workplace_eligible_premium_days", "işyeri uygun prim günü pozitif olmalıdır")
		}
		if !rulePeriodSupported(support.ValidFrom, support.ValidTo, first.Period) {
			add("employer_support_not_valid_for_period", field+".code", "işveren desteği batch dönemi için yürürlükte değil")
		}
		if allocatedDays[reconciliation.Code] != reconciliation.WorkplaceEligiblePremiumDays {
			add(
				"employer_support_allocation_mismatch",
				field+".workplace_eligible_premium_days",
				fmt.Sprintf("işyeri uygun gün toplamı %d, çalışanlara tahsis edilen toplam %d", reconciliation.WorkplaceEligiblePremiumDays, allocatedDays[reconciliation.Code]),
			)
		}
	}
	allocatedCodes := make([]string, 0, len(allocatedDays))
	for code := range allocatedDays {
		allocatedCodes = append(allocatedCodes, code)
	}
	sort.Strings(allocatedCodes)
	for _, code := range allocatedCodes {
		days := allocatedDays[code]
		if code == "" || days <= 0 {
			continue
		}
		if _, exists := seenReconciliations[code]; !exists {
			add("missing_employer_support_reconciliation", "employer_support_reconciliations", "çalışanlara tahsis edilen "+code+" desteği için işyeri toplamı zorunludur")
		}
	}

	if len(validation.Issues) > 0 {
		return validation
	}
	return nil
}

func (e *Engine) validateInput(in domain.CalculationInput) error {
	validation := &ValidationError{}
	add := func(code, field, message string) {
		validation.Issues = append(validation.Issues, Issue{Code: code, Field: field, Message: message})
	}
	salaryInputMode := in.EffectiveSalaryInputMode()
	if salaryInputMode != domain.SalaryInputModeGross && salaryInputMode != domain.SalaryInputModeNet {
		add("invalid_enum", "salary_input_mode", "salary_input_mode gross veya net olmalıdır")
	}
	e.validateSalaryInput(in, salaryInputMode, add)
	for _, field := range in.MissingRequiredJSONFields() {
		add("missing_required_fact", field, "alan JSON isteğinde açıkça gönderilmelidir")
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
	if in.PriorState.CumulativeInsurancePensionDeductionBeforePeriod < 0 {
		add("invalid_amount", "prior_state.cumulative_insurance_pension_deduction_before_period", "sigorta/BES ortak kümülatif indirim tutarı negatif olamaz")
	}
	if len(e.config.IncomeTaxDeductions) > 0 {
		if !in.HasExplicitInsurancePensionDeductionState() {
			add("missing_required_fact", "prior_state.cumulative_insurance_pension_deduction_before_period", "sigorta/BES yıllık ortak limiti için alan JSON isteğinde açıkça gönderilmelidir")
		}
		if limits := e.config.IncomeTaxDeductionLimits; limits != nil {
			annualLimit, limitErr := e.config.Parameters.MonthlyGrossMinimumWage.MulIntChecked(limits.AnnualMinimumWageMultiplier)
			if limitErr == nil && in.PriorState.CumulativeInsurancePensionDeductionBeforePeriod > annualLimit {
				add("state_exceeds_annual_limit", "prior_state.cumulative_insurance_pension_deduction_before_period", "sigorta/BES kümülatif indirim tutarı config yıllık sınırını aşamaz")
			}
		}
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
	switch e.config.EffectiveInsuranceRegime() {
	case rules.InsuranceRegimeSGDP4A:
		if in.Employee.InsuranceProfile != "4a-sgdp" {
			add("unsupported_profile", "employee.insurance_profile", "SGDP profili employee.insurance_profile=4a-sgdp gerektirir")
		}
		if !in.Employee.RetiredOrSGDP {
			add("profile_fact_mismatch", "employee.retired_or_sgdp", "SGDP profili retired_or_sgdp=true gerektirir")
		}
	default:
		if in.Employee.InsuranceProfile != "4a" {
			add("unsupported_profile", "employee.insurance_profile", "standart 4/a profili employee.insurance_profile=4a gerektirir")
		}
		if in.Employee.RetiredOrSGDP {
			add("profile_fact_mismatch", "employee.retired_or_sgdp", "standart 4/a profili retired_or_sgdp=false gerektirir")
		}
	}
	if in.Employee.Days < 1 || in.Employee.Days > 30 {
		add("invalid_range", "employee.days", "days 1 ile 30 arasında olmalıdır")
	}
	if in.Employee.Hours < 0 {
		add("invalid_range", "employee.hours", "hours negatif olamaz")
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

	for index, claim := range in.IncomeTaxDeductions {
		field := fmt.Sprintf("income_tax_deductions[%d]", index)
		if claim.Code == "" {
			add("missing_required_fact", field+".code", "gelir vergisi indirimi kodu zorunludur")
			continue
		}
		rule, exists := e.config.IncomeTaxDeduction(claim.Code)
		if !exists {
			add("unknown_income_tax_deduction_code", field+".code", "gelir vergisi indirimi kodu config içinde tanımlı değil")
			continue
		}
		if !claim.EligibilityConfirmed {
			add("income_tax_deduction_not_confirmed", field+".eligibility_confirmed", "sigorta primi indirimi uygunluğu çağıran sistem tarafından doğrulanmalıdır")
		}
		if claim.PremiumAmount <= 0 {
			add("invalid_amount", field+".premium_amount", "ödenmiş sigorta primi pozitif olmalıdır")
		}
		if periodErr == nil && !rulePeriodSupported(rule.ValidFrom, rule.ValidTo, in.Period) {
			add("income_tax_deduction_not_valid_for_period", field+".code", "gelir vergisi indirimi hesaplanan period için yürürlükte değil")
		}
		validateIncomeTaxDeductionClaimFacts(claim, rule, field, add)
	}
	if len(in.IncomeTaxDeductions) > 0 && len(in.WageTaxIncentives) > 0 {
		add("unsupported_tax_relief_combination", "income_tax_deductions", "sigorta primi indirimi ile 4691/5746 stopaj terkini aynı hesapta koordinasyon kuralı yayınlanana kadar birlikte kullanılamaz")
	}

	if len(in.EmployerBenefits) == 0 {
		if in.TaxDeductionAllocationPriority != "" {
			add("unexpected_field", "tax_deduction_allocation_priority", "işveren menfaati yoksa vergi indirimi tahsis önceliği gönderilmemelidir")
		}
	} else {
		if e.config.EmployerBenefitLimits == nil || len(e.config.EmployerBenefits) == 0 {
			add("unsupported_employer_benefits", "employer_benefits", "aktif config işveren özel sağlık/BES menfaatlerini desteklemiyor")
		}
		priorityAllowed := false
		if e.config.EmployerBenefitLimits != nil {
			for _, allowed := range e.config.EmployerBenefitLimits.AllowedTaxAllocationPriorities {
				if in.TaxDeductionAllocationPriority == allowed {
					priorityAllowed = true
					break
				}
			}
		}
		if !priorityAllowed {
			add("invalid_tax_deduction_allocation_priority", "tax_deduction_allocation_priority", "config tarafından ilan edilen tahsis önceliklerinden biri seçilmelidir")
		}
	}
	seenEmployerBenefitCodes := make(map[string]struct{}, len(in.EmployerBenefits))
	for index, claim := range in.EmployerBenefits {
		field := fmt.Sprintf("employer_benefits[%d]", index)
		if claim.Code == "" {
			add("missing_required_fact", field+".code", "işveren menfaati kodu zorunludur")
			continue
		}
		if _, duplicate := seenEmployerBenefitCodes[claim.Code]; duplicate {
			add("duplicate_employer_benefit", field+".code", "aynı işveren menfaati kodu bir istekte yalnızca bir kez gönderilebilir")
			continue
		}
		seenEmployerBenefitCodes[claim.Code] = struct{}{}
		rule, exists := e.config.EmployerBenefit(claim.Code)
		if !exists {
			add("unknown_employer_benefit_code", field+".code", "işveren menfaati kodu config içinde tanımlı değil")
			continue
		}
		if !claim.EligibilityConfirmed {
			add("employer_benefit_not_confirmed", field+".eligibility_confirmed", "işveren menfaati uygunluğu çağıran sistem tarafından doğrulanmalıdır")
		}
		if claim.Amount <= 0 {
			add("invalid_amount", field+".amount", "işveren tarafından ödenen tutar pozitif olmalıdır")
		}
		if periodErr == nil && !rulePeriodSupported(rule.ValidFrom, rule.ValidTo, in.Period) {
			add("employer_benefit_not_valid_for_period", field+".code", "işveren menfaati hesaplanan period için yürürlükte değil")
		}
		validateEmployerBenefitClaimFacts(claim, rule, field, add)
	}

	seenPostTaxPriorities := make(map[int]map[int]struct{})
	for index, claim := range in.PostTaxDeductions {
		field := fmt.Sprintf("post_tax_deductions[%d]", index)
		if claim.Code == "" {
			add("missing_required_fact", field+".code", "net ücret kesintisi kodu zorunludur")
			continue
		}
		rule, exists := e.config.PostTaxDeduction(claim.Code)
		if !exists {
			add("unknown_post_tax_deduction_code", field+".code", "net ücret kesintisi kodu config içinde tanımlı değil")
			continue
		}
		if !claim.EligibilityConfirmed {
			add("post_tax_deduction_not_confirmed", field+".eligibility_confirmed", "net ücret kesintisi talimatı çağıran sistem tarafından doğrulanmalıdır")
		}
		if claim.Priority < 1 {
			add("invalid_range", field+".priority", "kesinti önceliği 1 veya daha büyük olmalıdır")
		} else {
			if seenPostTaxPriorities[rule.PriorityGroup] == nil {
				seenPostTaxPriorities[rule.PriorityGroup] = make(map[int]struct{})
			}
			if _, duplicate := seenPostTaxPriorities[rule.PriorityGroup][claim.Priority]; duplicate {
				add("duplicate_post_tax_deduction_priority", field+".priority", "aynı kesinti grubunda öncelik değeri benzersiz olmalıdır")
			}
			seenPostTaxPriorities[rule.PriorityGroup][claim.Priority] = struct{}{}
		}
		calculationKind := ""
		switch {
		case claim.Amount != nil && claim.Rate != nil:
			add("conflicting_fields", field, "amount ve rate aynı anda gönderilemez")
		case claim.Amount == nil && claim.Rate == nil:
			add("missing_required_fact", field, "amount veya rate alanlarından biri zorunludur")
		case claim.Amount != nil:
			calculationKind = rules.PostTaxCalculationKindAmount
			if *claim.Amount <= 0 {
				add("invalid_amount", field+".amount", "kesinti tutarı pozitif olmalıdır")
			}
		case claim.Rate != nil:
			calculationKind = rules.PostTaxCalculationKindRate
			if *claim.Rate <= 0 || *claim.Rate > 1_000_000 {
				add("invalid_rate", field+".rate", "kesinti oranı 0 ile 1 arasında olmalıdır")
			}
		}
		if calculationKind != "" && !rule.AllowsCalculationKind(calculationKind) {
			add("unsupported_post_tax_calculation_kind", field, "seçilen kesinti kuralı bu hesap türünü desteklemiyor")
		}
		if periodErr == nil && !rulePeriodSupported(rule.ValidFrom, rule.ValidTo, in.Period) {
			add("post_tax_deduction_not_valid_for_period", field+".code", "net ücret kesintisi hesaplanan period için yürürlükte değil")
		}
		validatePostTaxDeductionClaimFacts(claim, rule, field, add)
	}

	if summary := in.Timekeeping; summary != nil {
		policy := e.config.TimekeepingPolicy
		if policy == nil {
			add("unsupported_timekeeping", "timekeeping", "aktif config puantajdan kazanç türetmeyi desteklemiyor")
		} else {
			if salaryInputMode == domain.SalaryInputModeNet {
				if summary.MonthlyNetSalary <= 0 {
					add("invalid_amount", "timekeeping.monthly_net_salary", "aylık net sözleşme ücreti pozitif olmalıdır")
				}
				if summary.MonthlyGrossSalary != 0 {
					add("unexpected_field", "timekeeping.monthly_gross_salary", "salary_input_mode net iken monthly_gross_salary gönderilmemelidir")
				}
			} else {
				if summary.MonthlyGrossSalary <= 0 {
					add("invalid_amount", "timekeeping.monthly_gross_salary", "aylık brüt sözleşme ücreti pozitif olmalıdır")
				}
				if summary.MonthlyNetSalary != 0 {
					add("unexpected_field", "timekeeping.monthly_net_salary", "salary_input_mode gross iken monthly_net_salary gönderilmemelidir")
				}
			}
			if summary.WorkedDays < 0 || summary.WorkedDays > policy.SalaryMonthDays {
				add("invalid_range", "timekeeping.worked_days", "çalışılan gün sayısı config maaş ayı gün aralığında olmalıdır")
			}
			if summary.PaidDays < 1 || summary.PaidDays > policy.SalaryMonthDays {
				add("invalid_range", "timekeeping.paid_days", "ücret ödenen gün sayısı 1 ile config maaş ayı gün sayısı arasında olmalıdır")
			}
			if summary.UnpaidDays < 0 || summary.UnpaidDays > policy.SalaryMonthDays {
				add("invalid_range", "timekeeping.unpaid_days", "ücretsiz gün sayısı config maaş ayı gün aralığında olmalıdır")
			}
			if summary.PaidDays+summary.UnpaidDays != policy.SalaryMonthDays {
				add("timekeeping_day_mismatch", "timekeeping", "paid_days ve unpaid_days toplamı config maaş ayı gün sayısına eşit olmalıdır")
			}
			if summary.WorkedDays > summary.PaidDays {
				add("timekeeping_day_mismatch", "timekeeping.worked_days", "worked_days paid_days değerini aşamaz")
			}
			if summary.PaidDays != in.Employee.Days {
				add("timekeeping_day_mismatch", "employee.days", "employee.days puantaj paid_days değeriyle eşleşmelidir")
			}
			if summary.OvertimeMinutes < 0 {
				add("invalid_range", "timekeeping.overtime_minutes", "fazla çalışma dakikası negatif olamaz")
			}
			if summary.ExtraHoursMinutes < 0 {
				add("invalid_range", "timekeeping.extra_hours_minutes", "fazla sürelerle çalışma dakikası negatif olamaz")
			}
			if summary.PriorAnnualOvertimeMinutes == nil {
				add("missing_required_fact", "timekeeping.prior_annual_overtime_minutes", "yıllık fazla çalışma sınırı için önceki dakika toplamı açıkça gönderilmelidir")
			} else if *summary.PriorAnnualOvertimeMinutes < 0 {
				add("invalid_range", "timekeeping.prior_annual_overtime_minutes", "önceki yıllık fazla çalışma dakikası negatif olamaz")
			} else if *summary.PriorAnnualOvertimeMinutes+summary.OvertimeMinutes > policy.AnnualOvertimeMaximumMinutes {
				add("annual_overtime_limit_exceeded", "timekeeping.overtime_minutes", "önceki ve cari fazla çalışma toplamı config yıllık sınırını aşıyor")
			}
			if !summary.AttendanceConfirmed {
				add("timekeeping_not_confirmed", "timekeeping.attendance_confirmed", "puantaj özeti çağıran sistem tarafından doğrulanmalıdır")
			}
			if summary.OvertimeMinutes+summary.ExtraHoursMinutes > 0 && !summary.OvertimeClassificationConfirmed {
				add("overtime_classification_not_confirmed", "timekeeping.overtime_classification_confirmed", "zamlı çalışma dakikalarının haftalık kayıtlardan sınıflandırıldığı doğrulanmalıdır")
			}
			generatedCodes := map[string]struct{}{
				policy.BaseSalaryEarningCode: {},
				policy.OvertimeEarningCode:   {},
				policy.ExtraHoursEarningCode: {},
			}
			for index, earning := range in.Earnings {
				if _, conflict := generatedCodes[earning.Code]; conflict {
					add("conflicting_earning", fmt.Sprintf("earnings[%d].code", index), "puantaj tarafından üretilecek kazanç kodu ayrıca gönderilemez")
				}
			}
		}
	}

	seenIncentiveGroups := make(map[string]string, len(in.Incentives))
	seenIncentiveCodes := make(map[string]struct{}, len(in.Incentives))
	seenFixedIncentiveComponents := make(map[string]string, len(in.Incentives))
	seenCoverageIncentiveComponents := make(map[string]string, len(in.Incentives))
	for index, claim := range in.Incentives {
		field := fmt.Sprintf("incentives[%d]", index)
		if claim.Code == "" {
			add("missing_required_fact", field+".code", "teşvik kodu zorunludur")
			continue
		}
		if _, duplicate := seenIncentiveCodes[claim.Code]; duplicate {
			add("duplicate_incentive", field+".code", "aynı teşvik kodu bir istekte yalnızca bir kez gönderilebilir")
			continue
		}
		seenIncentiveCodes[claim.Code] = struct{}{}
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
		validateIncentiveClaimFacts(claim, incentive, field, add)
		if incentive.CoversRemainingBalanceByRate() {
			if claim.EligiblePremiumBase <= 0 {
				add("missing_required_fact", field+".eligible_premium_base", "oranlı kalan prim desteği için doğrulanmış uygun PEK tutarı pozitif olmalıdır")
			}
		} else if claim.EligiblePremiumBase != 0 {
			add("unexpected_incentive_base", field+".eligible_premium_base", "bu teşvik türü eligible_premium_base kabul etmez")
		}
		if previous, exists := seenIncentiveGroups[incentive.MutuallyExclusiveGroup]; exists {
			add("conflicting_incentives", field+".code", "teşvik kodu "+previous+" ile aynı karşılıklı dışlama grubunda")
		} else {
			seenIncentiveGroups[incentive.MutuallyExclusiveGroup] = incentive.Code
		}
		for _, component := range incentive.TargetComponents() {
			seenComponents := seenFixedIncentiveComponents
			if incentive.CoversRemainingBalance() {
				seenComponents = seenCoverageIncentiveComponents
			}
			if previous, exists := seenComponents[component]; exists {
				add("conflicting_incentives", field+".code", "teşvik kodu "+previous+" ile "+component+" bileşeninde aynı hesap aşamasında üst üste uygulanamaz")
			} else {
				seenComponents[component] = incentive.Code
			}
		}
	}

	seenWageTaxCodes := make(map[string]struct{}, len(in.WageTaxIncentives))
	seenWageTaxGroups := make(map[string]string, len(in.WageTaxIncentives))
	for index, claim := range in.WageTaxIncentives {
		field := fmt.Sprintf("wage_tax_incentives[%d]", index)
		if index > 0 {
			add("conflicting_wage_tax_incentives", field+".code", "bir çalışan-dönem hesabında yalnızca bir ücret vergi teşvik rejimi uygulanabilir")
		}
		if claim.Code == "" {
			add("missing_required_fact", field+".code", "ücret vergi teşviki kodu zorunludur")
			continue
		}
		if _, duplicate := seenWageTaxCodes[claim.Code]; duplicate {
			add("duplicate_wage_tax_incentive", field+".code", "aynı ücret vergi teşviki yalnızca bir kez gönderilebilir")
			continue
		}
		seenWageTaxCodes[claim.Code] = struct{}{}
		incentive, exists := e.config.WageTaxIncentive(claim.Code)
		if !exists {
			add("unknown_wage_tax_incentive_code", field+".code", "ücret vergi teşviki kodu config içinde tanımlı değil")
			continue
		}
		if !claim.EligibilityConfirmed {
			add("wage_tax_incentive_not_confirmed", field+".eligibility_confirmed", "ücret vergi teşviki uygunluğu çağıran sistem tarafından doğrulanmalıdır")
		}
		if claim.EligibleGrossAmount <= 0 {
			add("invalid_amount", field+".eligible_gross_amount", "doğrulanmış uygun brüt ücret pozitif olmalıdır")
		}
		if periodErr == nil && !rulePeriodSupported(incentive.ValidFrom, incentive.ValidTo, in.Period) {
			add("wage_tax_incentive_not_valid_for_period", field+".code", "ücret vergi teşviki hesaplanan period için yürürlükte değil")
		}
		if incentive.RequiresTechnologyDevelopmentZone != nil && *incentive.RequiresTechnologyDevelopmentZone != in.Company.TechnologyDevelopmentZone {
			add("wage_tax_incentive_not_applicable", field+".code", "teşvik company.technology_development_zone bilgisiyle uyumlu değil")
		}
		if incentive.RequiresResearchDesignCenter != nil && *incentive.RequiresResearchDesignCenter != in.Company.ResearchDesignCenter {
			add("wage_tax_incentive_not_applicable", field+".code", "teşvik company.research_design_center bilgisiyle uyumlu değil")
		}
		validateWageTaxIncentiveClaimFacts(claim, incentive, field, add)
		if previous, duplicate := seenWageTaxGroups[incentive.MutuallyExclusiveGroup]; duplicate {
			add("conflicting_wage_tax_incentives", field+".code", "ücret vergi teşviki "+previous+" ile aynı karşılıklı dışlama grubunda")
		} else {
			seenWageTaxGroups[incentive.MutuallyExclusiveGroup] = incentive.Code
		}
	}

	seenSupportCodes := make(map[string]struct{}, len(in.EmployerSupports))
	for index, claim := range in.EmployerSupports {
		field := fmt.Sprintf("employer_supports[%d]", index)
		if claim.Code == "" {
			add("missing_required_fact", field+".code", "işveren desteği kodu zorunludur")
			continue
		}
		if _, duplicate := seenSupportCodes[claim.Code]; duplicate {
			add("duplicate_employer_support", field+".code", "aynı işveren desteği kodu bir istekte yalnızca bir kez gönderilebilir")
			continue
		}
		seenSupportCodes[claim.Code] = struct{}{}
		support, exists := e.config.EmployerSupport(claim.Code)
		if !exists {
			add("unknown_employer_support_code", field+".code", "işveren desteği kodu config içinde tanımlı değil")
			continue
		}
		if !claim.EligibilityConfirmed {
			add("employer_support_not_confirmed", field+".eligibility_confirmed", "işveren desteği uygunluğu çağıran sistem tarafından doğrulanmalıdır")
		}
		if periodErr == nil && !rulePeriodSupported(support.ValidFrom, support.ValidTo, in.Period) {
			add("employer_support_not_valid_for_period", field+".code", "işveren desteği hesaplanan period için yürürlükte değil")
		}
		if claim.AllocatedEligiblePremiumDays < 1 || claim.AllocatedEligiblePremiumDays > in.Employee.Days {
			add("invalid_range", field+".allocated_eligible_premium_days", "tahsis edilen uygun prim günü 1 ile employee.days arasında olmalıdır")
		}
		validateEmployerSupportClaimFacts(claim, support, field, add)
	}

	if len(in.Earnings) == 0 && in.Timekeeping == nil {
		add("missing_required_fact", "earnings", "en az bir kazanç kalemi zorunludur")
	}
	for index, earning := range in.Earnings {
		field := fmt.Sprintf("earnings[%d]", index)
		if earning.Code == "" {
			add("missing_required_fact", field+".code", "kazanç kodu zorunludur")
		} else if earningRule, exists := e.config.EarningType(earning.Code); !exists {
			add("unknown_earning_code", field+".code", "kazanç kodu config içinde tanımlı değil")
		} else {
			if policy := e.config.TimekeepingPolicy; policy != nil && in.Timekeeping == nil && (earning.Code == policy.OvertimeEarningCode || earning.Code == policy.ExtraHoursEarningCode) {
				add("reserved_earning_code", field+".code", "bu kazanç kodu yalnız timekeeping politikası tarafından üretilebilir")
			}
			if earningRule.EffectiveQuantityUnit() == rules.EarningQuantityUnitWorkedDay && earning.Quantity > int64(in.Employee.Days) {
				add("invalid_range", field+".quantity", "worked_day miktarı employee.days değerini aşamaz")
			}
			if earningRule.MaximumUnitAmount != nil && earning.Amount > *earningRule.MaximumUnitAmount {
				add("earning_unit_amount_exceeds_limit", field+".amount", "kazanç birim tutarı config üst sınırını aşıyor")
			}
			validateEarningFacts(earning, earningRule, field, add)
			if periodErr == nil {
				validateEarningSegments(earning, earningRule, periodTime, field, add)
			}
		}
		if earning.Amount < 0 {
			add("invalid_amount", field+".amount", "kazanç tutarı negatif olamaz")
		}
		if earning.Quantity <= 0 {
			add("invalid_range", field+".quantity", "quantity pozitif olmalıdır")
		} else if _, err := earning.Amount.MulIntChecked(earning.Quantity); err != nil {
			add("amount_out_of_range", field+".quantity", "kazanç tutarı ile quantity çarpımı desteklenen para aralığını aşıyor")
		}
	}
	if len(validation.Issues) > 0 {
		return validation
	}
	return nil
}

func validateEarningFacts(earning domain.Earning, rule rules.EarningType, field string, add func(string, string, string)) {
	validateClaimFacts(earning.Facts, rule.RequiredClaimFacts, field, add, claimFactIssueCodes{
		missing:     "missing_earning_fact",
		invalidType: "invalid_earning_fact_type",
		unsatisfied: "earning_fact_not_satisfied",
		unknown:     "unknown_earning_fact",
	})
}

func validateEarningSegments(earning domain.Earning, rule rules.EarningType, periodStart time.Time, field string, add func(string, string, string)) {
	periodEnd := periodStart.AddDate(0, 1, -1)
	requiresSegments := false
	if rule.HasDatedBaseTreatment() {
		for _, base := range []string{rules.EarningBaseSGK, rules.EarningBaseIncomeTax, rules.EarningBaseStampTax} {
			treatment := rule.BaseTreatment(base)
			if treatment.Kind != rules.EarningBaseTreatmentDatedPerUnitExemption {
				continue
			}
			if _, covered := treatment.PeriodForRange(periodStart, periodEnd); !covered {
				requiresSegments = true
				break
			}
		}
	}
	if len(earning.Segments) == 0 {
		if requiresSegments {
			add("earning_segments_required", field+".segments", "kazanç ay içinde değişen config kuralı için tarih segmentleriyle gönderilmelidir")
		}
		return
	}
	if rule.EffectiveQuantityUnit() != rules.EarningQuantityUnitWorkedDay {
		add("earning_segments_not_supported", field+".segments", "tarih segmentleri yalnız worked_day kazançlarında kullanılabilir")
		return
	}

	var quantityTotal int64
	var previousTo time.Time
	for index, segment := range earning.Segments {
		segmentField := fmt.Sprintf("%s.segments[%d]", field, index)
		from, fromErr := time.Parse("2006-01-02", segment.ValidFrom)
		to, toErr := time.Parse("2006-01-02", segment.ValidTo)
		if fromErr != nil {
			add("invalid_earning_segment_date", segmentField+".valid_from", "valid_from YYYY-MM-DD olmalıdır")
		}
		if toErr != nil {
			add("invalid_earning_segment_date", segmentField+".valid_to", "valid_to YYYY-MM-DD olmalıdır")
		}
		if segment.Quantity <= 0 {
			add("invalid_range", segmentField+".quantity", "segment quantity pozitif olmalıdır")
		} else if quantityTotal > int64(1<<63-1)-segment.Quantity {
			add("amount_out_of_range", segmentField+".quantity", "segment quantity toplamı desteklenen aralığı aşıyor")
		} else {
			quantityTotal += segment.Quantity
		}
		if fromErr != nil || toErr != nil {
			continue
		}
		if from.After(to) {
			add("invalid_earning_segment_range", segmentField+".valid_to", "valid_to valid_from tarihinden önce olamaz")
			continue
		}
		if from.Before(periodStart) || to.After(periodEnd) {
			add("earning_segment_period_mismatch", segmentField, "segment tarihleri hesaplanan payroll ayı içinde olmalıdır")
		}
		if !previousTo.IsZero() && !from.After(previousTo) {
			add("overlapping_earning_segments", segmentField+".valid_from", "kazanç segmentleri kronolojik ve çakışmasız olmalıdır")
		}
		previousTo = to
		calendarDays := int64(to.Sub(from).Hours()/24) + 1
		if segment.Quantity > calendarDays {
			add("invalid_range", segmentField+".quantity", "segment quantity tarih aralığındaki takvim günü sayısını aşamaz")
		}
		for _, base := range []string{rules.EarningBaseSGK, rules.EarningBaseIncomeTax, rules.EarningBaseStampTax} {
			treatment := rule.BaseTreatment(base)
			if treatment.Kind != rules.EarningBaseTreatmentDatedPerUnitExemption {
				continue
			}
			if _, covered := treatment.PeriodForRange(from, to); !covered {
				add("earning_segment_crosses_rule_boundary", segmentField, "segment tek bir config yürürlük dilimi içinde kalmalıdır")
				break
			}
		}
	}
	if quantityTotal != earning.Quantity {
		add("earning_segment_quantity_mismatch", field+".segments", "segment quantity toplamı earning quantity ile eşleşmelidir")
	}
}

func validateIncentiveClaimFacts(claim domain.IncentiveClaim, incentive rules.IncentiveRule, field string, add func(string, string, string)) {
	validateClaimFacts(claim.Facts, incentive.RequiredClaimFacts, field, add, claimFactIssueCodes{
		missing:     "missing_incentive_fact",
		invalidType: "invalid_incentive_fact_type",
		unsatisfied: "incentive_fact_not_satisfied",
		unknown:     "unknown_incentive_fact",
	})
}

func validateIncomeTaxDeductionClaimFacts(claim domain.IncomeTaxDeductionClaim, deduction rules.IncomeTaxDeductionRule, field string, add func(string, string, string)) {
	validateClaimFacts(claim.Facts, deduction.RequiredClaimFacts, field, add, claimFactIssueCodes{
		missing:     "missing_income_tax_deduction_fact",
		invalidType: "invalid_income_tax_deduction_fact_type",
		unsatisfied: "income_tax_deduction_fact_not_satisfied",
		unknown:     "unknown_income_tax_deduction_fact",
	})
}

func validateEmployerBenefitClaimFacts(claim domain.EmployerBenefitClaim, benefit rules.EmployerBenefitRule, field string, add func(string, string, string)) {
	validateClaimFacts(claim.Facts, benefit.RequiredClaimFacts, field, add, claimFactIssueCodes{
		missing:     "missing_employer_benefit_fact",
		invalidType: "invalid_employer_benefit_fact_type",
		unsatisfied: "employer_benefit_fact_not_satisfied",
		unknown:     "unknown_employer_benefit_fact",
	})
}

func validatePostTaxDeductionClaimFacts(claim domain.PostTaxDeductionClaim, deduction rules.PostTaxDeductionRule, field string, add func(string, string, string)) {
	validateClaimFacts(claim.Facts, deduction.RequiredClaimFacts, field, add, claimFactIssueCodes{
		missing:     "missing_post_tax_deduction_fact",
		invalidType: "invalid_post_tax_deduction_fact_type",
		unsatisfied: "post_tax_deduction_fact_not_satisfied",
		unknown:     "unknown_post_tax_deduction_fact",
	})
}

func validateWageTaxIncentiveClaimFacts(claim domain.WageTaxIncentiveClaim, incentive rules.WageTaxIncentiveRule, field string, add func(string, string, string)) {
	validateClaimFacts(claim.Facts, incentive.RequiredClaimFacts, field, add, claimFactIssueCodes{
		missing:     "missing_wage_tax_incentive_fact",
		invalidType: "invalid_wage_tax_incentive_fact_type",
		unsatisfied: "wage_tax_incentive_fact_not_satisfied",
		unknown:     "unknown_wage_tax_incentive_fact",
	})
}

func validateEmployerSupportClaimFacts(claim domain.EmployerSupportClaim, support rules.EmployerSupportRule, field string, add func(string, string, string)) {
	validateClaimFacts(claim.Facts, support.RequiredClaimFacts, field, add, claimFactIssueCodes{
		missing:     "missing_employer_support_fact",
		invalidType: "invalid_employer_support_fact_type",
		unsatisfied: "employer_support_fact_not_satisfied",
		unknown:     "unknown_employer_support_fact",
	})
}

type claimFactIssueCodes struct {
	missing     string
	invalidType string
	unsatisfied string
	unknown     string
}

func validateClaimFacts(facts map[string]domain.ClaimFactValue, required []rules.ClaimFactRequirement, field string, add func(string, string, string), codes claimFactIssueCodes) {
	requirements := make(map[string]rules.ClaimFactRequirement, len(required))
	for _, requirement := range required {
		requirements[requirement.Code] = requirement
		value, exists := facts[requirement.Code]
		factField := field + ".facts." + requirement.Code
		if !exists {
			add(codes.missing, factField, "kural için zorunlu doğrulanmış fact gönderilmelidir")
			continue
		}
		switch requirement.Type {
		case rules.ClaimFactTypeBoolean:
			actual, validType := value.Boolean()
			if !validType {
				add(codes.invalidType, factField, "fact boolean olmalıdır")
				continue
			}
			if requirement.ExpectedBoolean == nil || actual != *requirement.ExpectedBoolean {
				add(codes.unsatisfied, factField, "fact kural için beklenen boolean değerini sağlamıyor")
			}
		case rules.ClaimFactTypeEnum:
			actual, validType := value.Enum()
			if !validType {
				add(codes.invalidType, factField, "fact string enum olmalıdır")
				continue
			}
			allowed := false
			for _, candidate := range requirement.AllowedValues {
				if actual == candidate {
					allowed = true
					break
				}
			}
			if !allowed {
				add(codes.unsatisfied, factField, "fact kural için izin verilen enum değerlerinden biri değil")
			}
		}
	}

	unknown := make([]string, 0)
	for code := range facts {
		if _, exists := requirements[code]; !exists {
			unknown = append(unknown, code)
		}
	}
	sort.Strings(unknown)
	for _, code := range unknown {
		add(codes.unknown, field+".facts."+code, "fact seçilen kuralın config sözleşmesinde tanımlı değil")
	}
}

type appliedIncentive struct {
	rules.IncentiveRule
	Claim domain.IncentiveClaim
	Field string
}

func (e *Engine) appliedIncentives(in domain.CalculationInput) []appliedIncentive {
	if len(in.Incentives) == 0 {
		return nil
	}
	applied := make([]appliedIncentive, 0, len(in.Incentives))
	for index, claim := range in.Incentives {
		incentive, exists := e.config.Incentive(claim.Code)
		if exists {
			applied = append(applied, appliedIncentive{
				IncentiveRule: incentive,
				Claim:         claim,
				Field:         fmt.Sprintf("incentives[%d]", index),
			})
		}
	}
	return applied
}

type appliedWageTaxIncentive struct {
	Rule  rules.WageTaxIncentiveRule
	Claim domain.WageTaxIncentiveClaim
	Field string
}

func (e *Engine) appliedWageTaxIncentives(in domain.CalculationInput) []appliedWageTaxIncentive {
	if len(in.WageTaxIncentives) == 0 {
		return nil
	}
	applied := make([]appliedWageTaxIncentive, 0, len(in.WageTaxIncentives))
	for index, claim := range in.WageTaxIncentives {
		incentive, exists := e.config.WageTaxIncentive(claim.Code)
		if exists {
			applied = append(applied, appliedWageTaxIncentive{
				Rule:  incentive,
				Claim: claim,
				Field: fmt.Sprintf("wage_tax_incentives[%d]", index),
			})
		}
	}
	return applied
}

func wageTaxReliefRate(applied appliedWageTaxIncentive) (money.Rate, error) {
	if applied.Rule.IncomeTaxReliefRate != nil {
		return *applied.Rule.IncomeTaxReliefRate, nil
	}
	fact, exists := applied.Claim.Facts[applied.Rule.IncomeTaxReliefRateFact]
	if !exists {
		return 0, fmt.Errorf("%s: missing configured relief-rate fact", applied.Field)
	}
	value, validType := fact.Enum()
	if !validType {
		return 0, fmt.Errorf("%s: configured relief-rate fact is not an enum", applied.Field)
	}
	rate, exists := applied.Rule.IncomeTaxRateForValue(value)
	if !exists {
		return 0, fmt.Errorf("%s: no relief rate configured for %q", applied.Field, value)
	}
	return rate, nil
}

type appliedEmployerSupport struct {
	Rule  rules.EmployerSupportRule
	Claim domain.EmployerSupportClaim
	Field string
}

func (e *Engine) appliedEmployerSupports(in domain.CalculationInput) []appliedEmployerSupport {
	if len(in.EmployerSupports) == 0 {
		return nil
	}
	applied := make([]appliedEmployerSupport, 0, len(in.EmployerSupports))
	for index, claim := range in.EmployerSupports {
		support, exists := e.config.EmployerSupport(claim.Code)
		if exists {
			applied = append(applied, appliedEmployerSupport{
				Rule:  support,
				Claim: claim,
				Field: fmt.Sprintf("employer_supports[%d]", index),
			})
		}
	}
	return applied
}

func incentivePeriodSupported(incentive rules.IncentiveRule, period string) bool {
	return rulePeriodSupported(incentive.ValidFrom, incentive.ValidTo, period)
}

func rulePeriodSupported(validFrom, validTo, period string) bool {
	periodTime, err := time.Parse("2006-01", period)
	if err != nil {
		return false
	}
	from, fromErr := time.Parse("2006-01-02", validFrom)
	to, toErr := time.Parse("2006-01-02", validTo)
	if fromErr != nil || toErr != nil {
		return false
	}
	periodStart := time.Date(periodTime.Year(), periodTime.Month(), 1, 0, 0, 0, 0, time.UTC)
	periodEnd := time.Date(periodTime.Year(), periodTime.Month()+1, 0, 0, 0, 0, 0, time.UTC)
	return !periodEnd.Before(from) && !periodStart.After(to)
}

func (e *Engine) taxDelta(before, after money.Money, field string) (money.Money, error) {
	if after <= before {
		return 0, nil
	}
	afterTax, err := e.taxAt(after, field)
	if err != nil {
		return 0, err
	}
	beforeTax, err := e.taxAt(before, field)
	if err != nil {
		return 0, err
	}
	result, err := checkedSub(afterTax, beforeTax, field)
	if err != nil {
		return 0, err
	}
	if result < 0 {
		return 0, nil
	}
	return result, nil
}

func (e *Engine) taxAt(base money.Money, field string) (money.Money, error) {
	if base <= 0 {
		return 0, nil
	}
	var tax, lower money.Money
	for _, bracket := range e.config.IncomeTaxBrackets {
		upper := base
		if bracket.UpTo != nil && *bracket.UpTo < upper {
			upper = *bracket.UpTo
		}
		if upper > lower {
			bracketBase, err := checkedSub(upper, lower, field)
			if err != nil {
				return 0, err
			}
			bracketTax, err := checkedRate(bracket.Rate, bracketBase, field)
			if err != nil {
				return 0, err
			}
			tax, err = checkedAdd(tax, bracketTax, field)
			if err != nil {
				return 0, err
			}
		}
		if bracket.UpTo == nil || base <= *bracket.UpTo {
			break
		}
		lower = *bracket.UpTo
	}
	return tax, nil
}

func addTrace(result *domain.CalculationResult, ruleID, sourceID string, config rules.Config) {
	if ruleID == "" {
		return
	}
	for _, trace := range result.RuleTrace {
		if trace.RuleID == ruleID && trace.SourceID == sourceID {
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

func checkedAdd(left, right money.Money, field string) (money.Money, error) {
	result, err := left.AddChecked(right)
	if err != nil {
		return 0, amountRangeError(field)
	}
	return result, nil
}

func checkedSub(left, right money.Money, field string) (money.Money, error) {
	result, err := left.SubChecked(right)
	if err != nil {
		return 0, amountRangeError(field)
	}
	return result, nil
}

func checkedMulInt(value money.Money, multiplier int64, field string) (money.Money, error) {
	result, err := value.MulIntChecked(multiplier)
	if err != nil {
		return 0, amountRangeError(field)
	}
	return result, nil
}

func checkedRate(rate money.Rate, value money.Money, field string) (money.Money, error) {
	result, err := rate.MultiplyChecked(value)
	if err != nil {
		return 0, amountRangeError(field)
	}
	return result, nil
}

func amountRangeError(field string) error {
	return &ValidationError{Issues: []Issue{{
		Code:    "amount_out_of_range",
		Field:   field,
		Message: "hesap sonucu desteklenen para aralığını aşıyor",
	}}}
}
