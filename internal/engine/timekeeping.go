package engine

import (
	"fmt"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
)

func (e *Engine) applyTimekeepingDerivation(in *domain.CalculationInput) (*domain.TimekeepingDerivation, error) {
	if in.Timekeeping == nil {
		return nil, nil
	}
	policy := e.config.TimekeepingPolicy
	if policy == nil {
		return nil, fmt.Errorf("timekeeping: config policy is missing after validation")
	}
	summary := in.Timekeeping

	dailyWage := divideHalfUp(summary.MonthlyGrossSalary, int64(policy.SalaryMonthDays))
	baseSalaryNumerator, err := checkedMulInt(summary.MonthlyGrossSalary, int64(summary.PaidDays), "timekeeping.paid_days")
	if err != nil {
		return nil, err
	}
	baseSalary := divideHalfUp(baseSalaryNumerator, int64(policy.SalaryMonthDays))
	normalHourlyWage := divideHalfUp(summary.MonthlyGrossSalary, int64(policy.MonthlyNormalHours))
	overtimePay, err := timekeepingMinutesPay(normalHourlyWage, policy.OvertimePayMultiplier, summary.OvertimeMinutes, "timekeeping.overtime_minutes")
	if err != nil {
		return nil, err
	}
	extraHoursPay, err := timekeepingMinutesPay(normalHourlyWage, policy.ExtraHoursPayMultiplier, summary.ExtraHoursMinutes, "timekeeping.extra_hours_minutes")
	if err != nil {
		return nil, err
	}

	generated := []domain.Earning{{Code: policy.BaseSalaryEarningCode, Amount: baseSalary, Quantity: 1}}
	generatedCodes := []string{policy.BaseSalaryEarningCode}
	if overtimePay > 0 {
		generated = append(generated, domain.Earning{Code: policy.OvertimeEarningCode, Amount: overtimePay, Quantity: 1})
		generatedCodes = append(generatedCodes, policy.OvertimeEarningCode)
	}
	if extraHoursPay > 0 {
		generated = append(generated, domain.Earning{Code: policy.ExtraHoursEarningCode, Amount: extraHoursPay, Quantity: 1})
		generatedCodes = append(generatedCodes, policy.ExtraHoursEarningCode)
	}
	in.Earnings = append(generated, in.Earnings...)

	priorOvertime := *summary.PriorAnnualOvertimeMinutes
	return &domain.TimekeepingDerivation{
		MonthlyGrossSalary:           summary.MonthlyGrossSalary,
		WorkedDays:                   summary.WorkedDays,
		PaidDays:                     summary.PaidDays,
		PaidNonWorkDays:              summary.PaidDays - summary.WorkedDays,
		UnpaidDays:                   summary.UnpaidDays,
		DailyWage:                    dailyWage,
		NormalHourlyWage:             normalHourlyWage,
		BaseSalaryAmount:             baseSalary,
		OvertimeMinutes:              summary.OvertimeMinutes,
		OvertimePayMultiplier:        policy.OvertimePayMultiplier,
		OvertimePayAmount:            overtimePay,
		ExtraHoursMinutes:            summary.ExtraHoursMinutes,
		ExtraHoursPayMultiplier:      policy.ExtraHoursPayMultiplier,
		ExtraHoursPayAmount:          extraHoursPay,
		PriorAnnualOvertimeMinutes:   priorOvertime,
		NextAnnualOvertimeMinutes:    priorOvertime + summary.OvertimeMinutes,
		AnnualOvertimeMaximumMinutes: policy.AnnualOvertimeMaximumMinutes,
		GeneratedEarningCodes:        generatedCodes,
		RuleID:                       policy.RuleID,
		SourceIDs:                    policy.SourceIDs(),
	}, nil
}

func timekeepingMinutesPay(hourly money.Money, multiplier money.Rate, minutes int, field string) (money.Money, error) {
	if minutes == 0 {
		return 0, nil
	}
	adjustedHourly, err := checkedRate(multiplier, hourly, field)
	if err != nil {
		return 0, err
	}
	numerator, err := checkedMulInt(adjustedHourly, int64(minutes), field)
	if err != nil {
		return 0, err
	}
	return divideHalfUp(numerator, 60), nil
}
