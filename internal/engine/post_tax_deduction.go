package engine

import (
	"fmt"
	"sort"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

type appliedPostTaxDeduction struct {
	claim domain.PostTaxDeductionClaim
	rule  rules.PostTaxDeductionRule
	index int
}

func (e *Engine) applyPostTaxDeductions(result domain.CalculationResult, claims []domain.PostTaxDeductionClaim) (domain.CalculationResult, error) {
	result.NetPayBeforePostTaxDeductions = result.NetPay
	result.PostTaxDeductions = []domain.PostTaxDeductionLineItem{}
	if len(claims) == 0 {
		return result, nil
	}

	applied := make([]appliedPostTaxDeduction, 0, len(claims))
	for index, claim := range claims {
		rule, _ := e.config.PostTaxDeduction(claim.Code)
		applied = append(applied, appliedPostTaxDeduction{claim: claim, rule: rule, index: index})
	}
	sort.SliceStable(applied, func(i, j int) bool {
		if applied[i].rule.PriorityGroup != applied[j].rule.PriorityGroup {
			return applied[i].rule.PriorityGroup < applied[j].rule.PriorityGroup
		}
		if applied[i].claim.Priority != applied[j].claim.Priority {
			return applied[i].claim.Priority < applied[j].claim.Priority
		}
		return applied[i].index < applied[j].index
	})

	base := result.NetPayBeforePostTaxDeductions
	ordinaryLimit, err := checkedRate(e.config.PostTaxDeductionLimits.OrdinaryGarnishmentMaximumNetRate, base, "post_tax_deductions")
	if err != nil {
		return domain.CalculationResult{}, err
	}
	ordinaryRemaining := ordinaryLimit
	remainingNet := base
	for _, item := range applied {
		field := fmt.Sprintf("post_tax_deductions[%d]", item.index)
		calculationKind := rules.PostTaxCalculationKindAmount
		var requested money.Money
		var appliedRate *money.Rate
		if item.claim.Amount != nil {
			requested = *item.claim.Amount
		} else {
			calculationKind = rules.PostTaxCalculationKindRate
			requested, err = checkedRate(*item.claim.Rate, base, field+".rate")
			if err != nil {
				return domain.CalculationResult{}, err
			}
			rateCopy := *item.claim.Rate
			appliedRate = &rateCopy
		}

		appliedAmount := money.Min(requested, remainingNet)
		if item.rule.Kind == rules.PostTaxDeductionKindOrdinaryGarnishment {
			appliedAmount = money.Min(appliedAmount, ordinaryRemaining)
			ordinaryRemaining, err = checkedSub(ordinaryRemaining, appliedAmount, field)
			if err != nil {
				return domain.CalculationResult{}, err
			}
		}
		unappliedAmount, err := checkedSub(requested, appliedAmount, field)
		if err != nil {
			return domain.CalculationResult{}, err
		}
		remainingNet, err = checkedSub(remainingNet, appliedAmount, field)
		if err != nil {
			return domain.CalculationResult{}, err
		}
		result.PostTaxDeductions = append(result.PostTaxDeductions, domain.PostTaxDeductionLineItem{
			Code: item.rule.Code, Description: item.rule.Description, Priority: item.claim.Priority,
			CalculationKind: calculationKind, RequestedAmount: requested,
			AppliedAmount: appliedAmount, UnappliedAmount: unappliedAmount,
			DeductionBase: base, AppliedRate: appliedRate, RuleID: item.rule.RuleID,
			SourceIDs: item.rule.SourceIDs(),
		})
		result.EmployeeDeductions = append(result.EmployeeDeductions, domain.LineItem{
			Code: item.rule.Code, Description: item.rule.Description, Amount: appliedAmount,
			RuleID: item.rule.RuleID, SourceID: item.rule.SourceID,
		})
		for _, sourceID := range item.rule.SourceIDs() {
			addTrace(&result, item.rule.RuleID, sourceID, e.config)
		}
		if unappliedAmount > 0 {
			result.Warnings = append(result.Warnings, domain.Warning{
				Code:    "post_tax_deduction_limited",
				Message: "Net ücret kesintisinin bir bölümü yasal haciz tavanı veya kalan net ücret sınırı nedeniyle uygulanamadı.",
			})
		}
	}
	result.NetPay = remainingNet
	result.Explanations = append(result.Explanations, "Doğrulanmış nafaka, haciz, avans ve özel kesinti talimatları config önceliğiyle net ücrete uygulandı.")
	if limits := e.config.PostTaxDeductionLimits; limits != nil {
		addTrace(&result, limits.RuleID, limits.SourceID, e.config)
	}
	return result, nil
}
