package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

const (
	retroactiveAllocationFullyAllocated     = "fully_allocated"
	retroactiveAllocationPeriodCapExhausted = "period_cap_exhausted"
)

func (e *Engine) AllocateRetroactiveSGK(ctx context.Context, in domain.RetroactiveSGKAllocationInput) (domain.RetroactiveSGKAllocationResult, error) {
	if err := e.validateRetroactiveSGKInput(in); err != nil {
		return domain.RetroactiveSGKAllocationResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return domain.RetroactiveSGKAllocationResult{}, err
	}
	policy := e.config.RetroactiveSGKPolicy
	result := domain.RetroactiveSGKAllocationResult{
		ProfileID:        e.config.ProfileID,
		RuleSetVersion:   e.config.RuleSetVersion,
		RuleSetSHA256:    e.config.ArtifactSHA256,
		PaymentKind:      in.PaymentKind,
		Amount:           in.Amount,
		EarningPeriod:    in.EarningPeriod,
		PaymentPeriod:    in.PaymentPeriod,
		Allocations:      make([]domain.RetroactiveSGKPeriodAllocation, 0, len(in.Periods)),
		AllocationStatus: retroactiveAllocationFullyAllocated,
	}
	remaining := in.Amount
	for index, period := range in.Periods {
		if index%8 == 0 {
			if err := ctx.Err(); err != nil {
				return domain.RetroactiveSGKAllocationResult{}, err
			}
		}
		maximum, err := checkedMulInt(e.config.Parameters.DailySGKBaseMaximum, int64(period.PremiumDays), fmt.Sprintf("periods[%d].premium_days", index))
		if err != nil {
			return domain.RetroactiveSGKAllocationResult{}, err
		}
		capacity, err := checkedSub(maximum, period.ExistingSGKBase, fmt.Sprintf("periods[%d].existing_sgk_base", index))
		if err != nil {
			return domain.RetroactiveSGKAllocationResult{}, err
		}
		allocated := money.Min(remaining, capacity)
		resulting, err := checkedAdd(period.ExistingSGKBase, allocated, fmt.Sprintf("periods[%d].existing_sgk_base", index))
		if err != nil {
			return domain.RetroactiveSGKAllocationResult{}, err
		}
		result.Allocations = append(result.Allocations, domain.RetroactiveSGKPeriodAllocation{
			Period:            period.Period,
			PremiumDays:       period.PremiumDays,
			MaximumSGKBase:    maximum,
			ExistingSGKBase:   period.ExistingSGKBase,
			AvailableCapacity: capacity,
			AllocatedAmount:   allocated,
			ResultingSGKBase:  resulting,
		})
		result.AllocatedAmount, err = checkedAdd(result.AllocatedAmount, allocated, "amount")
		if err != nil {
			return domain.RetroactiveSGKAllocationResult{}, err
		}
		remaining, err = checkedSub(remaining, allocated, "amount")
		if err != nil {
			return domain.RetroactiveSGKAllocationResult{}, err
		}
	}
	result.UnallocatedAmount = remaining
	if remaining > 0 {
		result.AllocationStatus = retroactiveAllocationPeriodCapExhausted
		if in.PaymentKind == rules.RetroactivePaymentKindWage {
			result.Warnings = append(result.Warnings, domain.Warning{
				Code:    "retroactive_wage_period_cap_exhausted",
				Message: "Hak ediş döneminin SGK üst sınırını aşan ücret bölümü sonraki aya taşınmadı.",
			})
		} else {
			result.Warnings = append(result.Warnings, domain.Warning{
				Code:    "retroactive_non_wage_carry_limit_exhausted",
				Message: "Ücret dışı ödemenin ödeme ayı ve takip eden config süreleri sonunda tahsis edilemeyen bölümü kaldı.",
			})
		}
	}
	if in.PaymentKind == rules.RetroactivePaymentKindWage {
		result.Explanations = append(result.Explanations, "Geriye dönük ücret, ödeme tarihinden bağımsız olarak doğrulanmış hak ediş döneminin SGK kapasitesine tahsis edildi.")
	} else {
		result.Explanations = append(result.Explanations, "Ücret dışı ödeme, ödeme ayından başlayarak SGK üst sınırı kapasitesine ve config'teki takip eden ay sayısına göre sırayla tahsis edildi.")
	}
	for _, sourceID := range policy.SourceIDs() {
		source := e.config.Source(sourceID)
		result.RuleTrace = append(result.RuleTrace, domain.RuleTrace{
			RuleID: policy.RuleID, SourceID: sourceID, SourceURL: source.URL,
		})
	}
	return result, nil
}

func (e *Engine) validateRetroactiveSGKInput(in domain.RetroactiveSGKAllocationInput) error {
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
	policy := e.config.RetroactiveSGKPolicy
	if policy == nil {
		add("unsupported_retroactive_sgk", "payment_kind", "aktif config geriye dönük SGK tahsisini desteklemiyor")
	}
	if in.Amount <= 0 {
		add("invalid_amount", "amount", "SGK'ya dahil edilecek brüt tutar pozitif olmalıdır")
	}
	if !in.EligibilityConfirmed {
		add("retroactive_payment_not_confirmed", "eligibility_confirmed", "ödeme türü ve SGK kapsamı çağıran sistem tarafından doğrulanmalıdır")
	}
	paymentTime, paymentErr := time.Parse("2006-01", in.PaymentPeriod)
	if paymentErr != nil || !e.config.PeriodSupported(in.PaymentPeriod) {
		add("unsupported_period", "payment_period", "payment_period YYYY-MM olmalı ve config yürürlük aralığında bulunmalıdır")
	}

	expectedPeriods := make([]string, 0, 3)
	switch in.PaymentKind {
	case rules.RetroactivePaymentKindWage:
		earningTime, earningErr := time.Parse("2006-01", in.EarningPeriod)
		if earningErr != nil || !e.config.PeriodSupported(in.EarningPeriod) {
			add("unsupported_period", "earning_period", "ücret için hak ediş dönemi YYYY-MM olmalı ve config yürürlük aralığında bulunmalıdır")
		} else {
			expectedPeriods = append(expectedPeriods, in.EarningPeriod)
			if paymentErr == nil && earningTime.After(paymentTime) {
				add("invalid_period_sequence", "earning_period", "hak ediş dönemi ödeme döneminden sonra olamaz")
			}
		}
	case rules.RetroactivePaymentKindNonWage:
		if in.EarningPeriod != "" {
			add("unexpected_field", "earning_period", "ücret dışı ödeme için earning_period boş olmalıdır")
		}
		if policy != nil && paymentErr == nil {
			for offset := 0; offset <= policy.NonWageFollowingMonths; offset++ {
				expectedPeriods = append(expectedPeriods, paymentTime.AddDate(0, offset, 0).Format("2006-01"))
			}
		}
	default:
		add("unsupported_payment_kind", "payment_kind", "payment_kind wage veya non_wage olmalıdır")
	}
	if len(expectedPeriods) > 0 && len(in.Periods) != len(expectedPeriods) {
		add("retroactive_period_count_mismatch", "periods", fmt.Sprintf("bu ödeme türü için %d dönem kapasitesi zorunludur", len(expectedPeriods)))
	}
	for index, period := range in.Periods {
		field := fmt.Sprintf("periods[%d]", index)
		if _, err := time.Parse("2006-01", period.Period); err != nil || !e.config.PeriodSupported(period.Period) {
			add("unsupported_period", field+".period", "dönem YYYY-MM olmalı ve config yürürlük aralığında bulunmalıdır")
		}
		if index < len(expectedPeriods) && period.Period != expectedPeriods[index] {
			add("retroactive_period_sequence_mismatch", field+".period", "dönem config tahsis sırasıyla eşleşmiyor; beklenen "+expectedPeriods[index])
		}
		if period.PremiumDays < 0 || period.PremiumDays > 30 {
			add("invalid_range", field+".premium_days", "prim günü 0 ile 30 arasında olmalıdır")
		}
		if period.ExistingSGKBase < 0 {
			add("invalid_amount", field+".existing_sgk_base", "mevcut SGK matrahı negatif olamaz")
		} else if period.PremiumDays >= 0 && period.PremiumDays <= 30 {
			maximum, err := e.config.Parameters.DailySGKBaseMaximum.MulIntChecked(int64(period.PremiumDays))
			if err == nil && period.ExistingSGKBase > maximum {
				add("sgk_base_exceeds_period_maximum", field+".existing_sgk_base", "mevcut SGK matrahı prim gününe ait üst sınırı aşamaz")
			}
		}
	}
	if len(validation.Issues) > 0 {
		return validation
	}
	return nil
}
