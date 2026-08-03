package engine

import (
	"context"
	"fmt"
	"math/big"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

type preparedEmployerBenefit struct {
	claim     domain.EmployerBenefitClaim
	rule      rules.EmployerBenefitRule
	sgkExempt money.Money
	sgkBase   money.Money
}

func (e *Engine) calculateWithEmployerBenefits(ctx context.Context, in domain.CalculationInput) (domain.CalculationResult, error) {
	baseInput := in
	baseInput.EmployerBenefits = nil
	baseInput.TaxDeductionAllocationPriority = ""
	clearInternalEmployerBenefitAdjustments(&baseInput)

	baseline, err := e.calculateCore(ctx, baseInput, false)
	if err != nil {
		return domain.CalculationResult{}, err
	}

	prepared, totalPaid, totalSGKBase, internalDeductions, reservations, err := e.prepareEmployerBenefits(in)
	if err != nil {
		return domain.CalculationResult{}, err
	}

	evaluate := func(grossedWage money.Money) (domain.CalculationResult, money.Money, money.Money, error) {
		candidate := baseInput
		candidate.TaxDeductionAllocationPriority = in.TaxDeductionAllocationPriority
		candidate.InternalCashGrossAdjustment = grossedWage
		candidate.InternalEmployerGrossAdjustment = grossedWage
		candidate.InternalRawSGKBaseAdjustment = totalSGKBase
		candidate.InternalIncomeTaxGrossAdjustment = grossedWage
		candidate.InternalStampTaxGrossAdjustment = grossedWage
		candidate.InternalIncomeTaxDeductions = append([]domain.InternalIncomeTaxDeductionCandidate(nil), internalDeductions...)
		candidate.InternalSharedLimitReservations = append([]domain.InternalSharedLimitReservation(nil), reservations...)

		result, err := e.calculateCore(ctx, candidate, false)
		if err != nil {
			return domain.CalculationResult{}, 0, 0, err
		}
		businessDeduction := sumReservationAllocations(result.InternalSharedLimitReservations)
		taxableNetBenefit, err := checkedSub(totalPaid, businessDeduction, "employer_benefits")
		if err != nil {
			return domain.CalculationResult{}, 0, 0, err
		}
		netIncrease, err := checkedSub(result.NetPay, baseline.NetPay, "employer_benefits")
		if err != nil {
			return domain.CalculationResult{}, 0, 0, err
		}
		return result, taxableNetBenefit, netIncrease, nil
	}

	high := totalPaid
	if high <= 0 {
		return domain.CalculationResult{}, fmt.Errorf("employer_benefits: total paid amount must be positive")
	}
	for {
		_, target, netIncrease, err := evaluate(high)
		if err != nil {
			return domain.CalculationResult{}, err
		}
		if netIncrease >= target {
			break
		}
		doubled, err := high.AddChecked(high)
		if err != nil {
			return domain.CalculationResult{}, amountRangeError("employer_benefits")
		}
		high = doubled
	}

	low := money.Money(0)
	for low < high {
		mid := low + (high-low)/2
		_, target, netIncrease, err := evaluate(mid)
		if err != nil {
			return domain.CalculationResult{}, err
		}
		if netIncrease >= target {
			high = mid
		} else {
			low = mid + 1
		}
	}

	result, taxableNetBenefit, _, err := evaluate(low)
	if err != nil {
		return domain.CalculationResult{}, err
	}
	businessDeduction := sumReservationAllocations(result.InternalSharedLimitReservations)
	result.GrossTotal, err = checkedSub(result.GrossTotal, low, "employer_benefits")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.NetPay, err = checkedSub(result.NetPay, taxableNetBenefit, "employer_benefits")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	grossUpAmount, err := checkedSub(low, taxableNetBenefit, "employer_benefits")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.Bases.EmployerBenefitGrossUp = grossUpAmount
	result.Bases.EmployerBenefitSettlement = taxableNetBenefit
	result.Bases.EmployerPensionBusinessDeduction = businessDeduction
	if businessDeduction > 0 {
		if err := addToTotalEmployerCost(&result, businessDeduction); err != nil {
			return domain.CalculationResult{}, err
		}
	}

	result.EmployerBenefits, err = buildEmployerBenefitLines(prepared, result, low, taxableNetBenefit)
	if err != nil {
		return domain.CalculationResult{}, err
	}
	result.Explanations = append(result.Explanations,
		"İşveren özel sağlık/BES ödemelerinde config'teki ortak SGK istisna tavanı uygulandı.",
		"Vergiye tabi işveren menfaatleri kuruş bazında netten brüte çözüldü; sağlayıcı ödemesi çalışan nakit netinden ayrıldı.",
	)
	for _, benefit := range prepared {
		for _, sourceID := range benefit.rule.SourceIDs() {
			addTrace(&result, benefit.rule.RuleID, sourceID, e.config)
		}
	}
	if limits := e.config.EmployerBenefitLimits; limits != nil {
		addTrace(&result, limits.RuleID, limits.SourceID, e.config)
	}
	for _, reservation := range result.InternalSharedLimitReservations {
		if reservation.UnappliedAmount > 0 {
			result.Warnings = append(result.Warnings, domain.Warning{
				Code:    "employer_pension_business_deduction_limited",
				Message: "İşveren BES katkısının bir bölümü ortak aylık/yıllık sınır nedeniyle ticari kazanç indirimine ayrılamadı ve ücret olarak vergilendirildi.",
			})
			break
		}
	}
	return result, nil
}

func (e *Engine) prepareEmployerBenefits(in domain.CalculationInput) ([]preparedEmployerBenefit, money.Money, money.Money, []domain.InternalIncomeTaxDeductionCandidate, []domain.InternalSharedLimitReservation, error) {
	prepared := make([]preparedEmployerBenefit, 0, len(in.EmployerBenefits))
	internalDeductions := make([]domain.InternalIncomeTaxDeductionCandidate, 0, len(in.EmployerBenefits))
	reservations := make([]domain.InternalSharedLimitReservation, 0, len(in.EmployerBenefits))
	var totalPaid money.Money
	for _, claim := range in.EmployerBenefits {
		rule, _ := e.config.EmployerBenefit(claim.Code)
		var err error
		totalPaid, err = checkedAdd(totalPaid, claim.Amount, "employer_benefits")
		if err != nil {
			return nil, 0, 0, nil, nil, err
		}
		prepared = append(prepared, preparedEmployerBenefit{claim: claim, rule: rule})
		if rule.IsPrivateHealthInsurance() {
			internalDeductions = append(internalDeductions, domain.InternalIncomeTaxDeductionCandidate{
				Code: rule.Code, Description: rule.Description, PremiumAmount: claim.Amount,
				EligibleRate: money.Rate(1_000_000), RuleID: rule.RuleID,
				SourceIDs: rule.SourceIDs(),
			})
		}
		if rule.IsPensionContribution() {
			reservations = append(reservations, domain.InternalSharedLimitReservation{
				Code: rule.Code, Description: rule.Description, Amount: claim.Amount,
				RuleID: rule.RuleID, SourceIDs: rule.SourceIDs(),
			})
		}
	}

	limits := e.config.EmployerBenefitLimits
	sgkExemptionLimit, err := checkedRate(limits.SGKExemptionMinimumWageRate, e.config.Parameters.MonthlyGrossMinimumWage, "employer_benefit_limits.sgk_exemption_minimum_wage_rate")
	if err != nil {
		return nil, 0, 0, nil, nil, err
	}
	remainingExemption := sgkExemptionLimit
	var totalSGKBase money.Money
	for index := range prepared {
		prepared[index].sgkExempt = money.Min(prepared[index].claim.Amount, remainingExemption)
		prepared[index].sgkBase, err = checkedSub(prepared[index].claim.Amount, prepared[index].sgkExempt, "employer_benefits")
		if err != nil {
			return nil, 0, 0, nil, nil, err
		}
		remainingExemption, err = checkedSub(remainingExemption, prepared[index].sgkExempt, "employer_benefits")
		if err != nil {
			return nil, 0, 0, nil, nil, err
		}
		totalSGKBase, err = checkedAdd(totalSGKBase, prepared[index].sgkBase, "employer_benefits")
		if err != nil {
			return nil, 0, 0, nil, nil, err
		}
	}
	return prepared, totalPaid, totalSGKBase, internalDeductions, reservations, nil
}

func buildEmployerBenefitLines(prepared []preparedEmployerBenefit, result domain.CalculationResult, grossedWage, taxableNetBenefit money.Money) ([]domain.EmployerBenefitLineItem, error) {
	reservationByCode := make(map[string]domain.InternalSharedLimitReservationResult, len(result.InternalSharedLimitReservations))
	for _, reservation := range result.InternalSharedLimitReservations {
		reservationByCode[reservation.Code] = reservation
	}
	wageDeductionByCode := make(map[string]money.Money, len(result.IncomeTaxDeductions))
	for _, deduction := range result.IncomeTaxDeductions {
		wageDeductionByCode[deduction.Code], _ = wageDeductionByCode[deduction.Code].AddChecked(deduction.AppliedAmount)
	}

	targets := make([]money.Money, len(prepared))
	for index, benefit := range prepared {
		targets[index] = benefit.claim.Amount
		if benefit.rule.IsPensionContribution() {
			var err error
			targets[index], err = checkedSub(targets[index], reservationByCode[benefit.rule.Code].AppliedAmount, "employer_benefits")
			if err != nil {
				return nil, err
			}
		}
	}
	if sumMoney(targets) != taxableNetBenefit {
		return nil, fmt.Errorf("employer_benefits: taxable benefit allocation mismatch")
	}
	grossedAllocations := allocateMoneyProRata(grossedWage, targets)

	lines := make([]domain.EmployerBenefitLineItem, 0, len(prepared))
	for index, benefit := range prepared {
		reservation := reservationByCode[benefit.rule.Code]
		grossUp, err := checkedSub(grossedAllocations[index], targets[index], "employer_benefits")
		if err != nil {
			return nil, err
		}
		lines = append(lines, domain.EmployerBenefitLineItem{
			Code: benefit.rule.Code, Description: benefit.rule.Description,
			PaidAmount: benefit.claim.Amount, TaxableNetBenefitAmount: targets[index],
			GrossedUpWageAmount: grossedAllocations[index], GrossUpAmount: grossUp,
			SGKExemptAmount: benefit.sgkExempt, SGKBaseAmount: benefit.sgkBase,
			WageIncomeTaxDeductionAmount:  wageDeductionByCode[benefit.rule.Code],
			BusinessProfitDeductionAmount: reservation.AppliedAmount,
			BusinessProfitUnappliedAmount: reservation.UnappliedAmount,
			RuleID:                        benefit.rule.RuleID, SourceIDs: benefit.rule.SourceIDs(),
		})
	}
	return lines, nil
}

func clearInternalEmployerBenefitAdjustments(in *domain.CalculationInput) {
	in.InternalCashGrossAdjustment = 0
	in.InternalEmployerGrossAdjustment = 0
	in.InternalRawSGKBaseAdjustment = 0
	in.InternalIncomeTaxGrossAdjustment = 0
	in.InternalStampTaxGrossAdjustment = 0
	in.InternalIncomeTaxDeductions = nil
	in.InternalSharedLimitReservations = nil
}

func sumReservationAllocations(reservations []domain.InternalSharedLimitReservationResult) money.Money {
	var total money.Money
	for _, reservation := range reservations {
		total, _ = total.AddChecked(reservation.AppliedAmount)
	}
	return total
}

func sumMoney(values []money.Money) money.Money {
	var total money.Money
	for _, value := range values {
		total, _ = total.AddChecked(value)
	}
	return total
}

func allocateMoneyProRata(total money.Money, weights []money.Money) []money.Money {
	allocations := make([]money.Money, len(weights))
	weightTotal := sumMoney(weights)
	if total == 0 || weightTotal == 0 {
		return allocations
	}
	lastPositive := -1
	for index, weight := range weights {
		if weight > 0 {
			lastPositive = index
		}
	}
	remaining := total
	for index, weight := range weights {
		if weight == 0 {
			continue
		}
		if index == lastPositive {
			allocations[index] = remaining
			break
		}
		product := new(big.Int).Mul(big.NewInt(int64(total)), big.NewInt(int64(weight)))
		share := new(big.Int).Quo(product, big.NewInt(int64(weightTotal))).Int64()
		allocations[index] = money.Money(share)
		remaining -= allocations[index]
	}
	return allocations
}

func addToTotalEmployerCost(result *domain.CalculationResult, amount money.Money) error {
	for index := range result.EmployerCosts {
		if result.EmployerCosts[index].Code != "total_employer_cost" {
			continue
		}
		updated, err := checkedAdd(result.EmployerCosts[index].Amount, amount, "employer_benefits")
		if err != nil {
			return err
		}
		result.EmployerCosts[index].Amount = updated
		return nil
	}
	return fmt.Errorf("employer_benefits: total employer cost line is missing")
}
