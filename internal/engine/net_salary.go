package engine

import (
	"context"
	"fmt"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
)

type netSalarySource struct {
	target          money.Money
	earningIndex    int
	usesTimekeeping bool
}

func (e *Engine) baseSalaryEarningCode() string {
	if policy := e.config.TimekeepingPolicy; policy != nil && policy.BaseSalaryEarningCode != "" {
		return policy.BaseSalaryEarningCode
	}
	return "base_salary"
}

func (e *Engine) validateSalaryInput(in domain.CalculationInput, mode domain.SalaryInputMode, add func(string, string, string)) {
	if mode != domain.SalaryInputModeNet || in.Timekeeping != nil {
		return
	}

	baseSalaryCode := e.baseSalaryEarningCode()
	baseSalaryIndexes := make([]int, 0, 1)
	for index, earning := range in.Earnings {
		if earning.Code == baseSalaryCode {
			baseSalaryIndexes = append(baseSalaryIndexes, index)
		}
	}
	if len(baseSalaryIndexes) == 0 {
		add("missing_required_fact", "earnings", fmt.Sprintf("salary_input_mode net için %s kazanç kalemi zorunludur", baseSalaryCode))
		return
	}
	if len(baseSalaryIndexes) > 1 {
		add("ambiguous_net_salary_input", "earnings", fmt.Sprintf("salary_input_mode net için %s yalnızca bir kez gönderilmelidir", baseSalaryCode))
		return
	}

	earning := in.Earnings[baseSalaryIndexes[0]]
	field := fmt.Sprintf("earnings[%d]", baseSalaryIndexes[0])
	if earning.Amount <= 0 {
		add("invalid_amount", field+".amount", "net maaş hedefi pozitif olmalıdır")
	}
	if earning.Quantity != 1 {
		add("unsupported_net_salary_quantity", field+".quantity", "net maaş çözümünde base salary quantity 1 olmalıdır")
	}
	if len(earning.Segments) > 0 {
		add("unsupported_net_salary_segments", field+".segments", "net maaş çözümünde base salary segments gönderilemez")
	}
}

func (e *Engine) netSalaryTarget(in domain.CalculationInput) (money.Money, error) {
	if in.Timekeeping != nil {
		if in.Timekeeping.MonthlyNetSalary <= 0 {
			return 0, &ValidationError{Issues: []Issue{{
				Code:    "invalid_amount",
				Field:   "timekeeping.monthly_net_salary",
				Message: "aylık net sözleşme ücreti pozitif olmalıdır",
			}}}
		}
		return in.Timekeeping.MonthlyNetSalary, nil
	}

	baseSalaryCode := e.baseSalaryEarningCode()
	for _, earning := range in.Earnings {
		if earning.Code == baseSalaryCode {
			if earning.Quantity != 1 || len(earning.Segments) > 0 {
				return 0, &ValidationError{Issues: []Issue{{
					Code:    "unsupported_net_salary_shape",
					Field:   "earnings",
					Message: "net maaş çözümü için tek quantity=1 base salary kalemi ve segmentsiz giriş gerekir",
				}}}
			}
			return earning.Amount, nil
		}
	}
	return 0, &ValidationError{Issues: []Issue{{
		Code:    "missing_required_fact",
		Field:   "earnings",
		Message: fmt.Sprintf("salary_input_mode net için %s kazanç kalemi zorunludur", baseSalaryCode),
	}}}
}

func (e *Engine) netSalarySourceForInput(in domain.CalculationInput) (netSalarySource, error) {
	if in.Timekeeping != nil {
		return netSalarySource{target: in.Timekeeping.MonthlyNetSalary, usesTimekeeping: true}, nil
	}
	baseSalaryCode := e.baseSalaryEarningCode()
	for index, earning := range in.Earnings {
		if earning.Code == baseSalaryCode {
			return netSalarySource{target: earning.Amount, earningIndex: index}, nil
		}
	}
	return netSalarySource{}, &ValidationError{Issues: []Issue{{
		Code:    "missing_required_fact",
		Field:   "earnings",
		Message: fmt.Sprintf("salary_input_mode net için %s kazanç kalemi zorunludur", baseSalaryCode),
	}}}
}

func cloneCalculationInput(in domain.CalculationInput) domain.CalculationInput {
	clone := in
	clone.Earnings = append([]domain.Earning(nil), in.Earnings...)
	if in.Timekeeping != nil {
		timekeeping := *in.Timekeeping
		clone.Timekeeping = &timekeeping
	}
	return clone
}

func (source netSalarySource) applyGross(candidate *domain.CalculationInput, gross money.Money) {
	if source.usesTimekeeping {
		candidate.Timekeeping.MonthlyGrossSalary = gross
		candidate.Timekeeping.MonthlyNetSalary = 0
		return
	}
	candidate.Earnings[source.earningIndex].Amount = gross
}

func (e *Engine) solveNetSalary(ctx context.Context, in domain.CalculationInput) (domain.CalculationInput, error) {
	source, err := e.netSalarySourceForInput(in)
	if err != nil {
		return domain.CalculationInput{}, err
	}
	if source.target <= 0 {
		return domain.CalculationInput{}, &ValidationError{Issues: []Issue{{
			Code:    "invalid_amount",
			Field:   "net_salary_target",
			Message: "net maaş hedefi pozitif olmalıdır",
		}}}
	}

	evaluate := func(gross money.Money) (domain.CalculationResult, error) {
		candidate := cloneCalculationInput(in)
		candidate.SalaryInputMode = domain.SalaryInputModeGross
		candidate.PostTaxDeductions = nil
		source.applyGross(&candidate, gross)
		result, _, err := e.calculateGrossInput(ctx, candidate)
		return result, err
	}

	high := source.target
	for {
		if err := ctx.Err(); err != nil {
			return domain.CalculationInput{}, err
		}
		result, err := evaluate(high)
		if err != nil {
			return domain.CalculationInput{}, err
		}
		if result.NetPay >= source.target {
			break
		}
		doubled, err := high.AddChecked(high)
		if err != nil {
			return domain.CalculationInput{}, amountRangeError("net_salary_target")
		}
		high = doubled
	}

	low := money.Money(0)
	for low < high {
		if err := ctx.Err(); err != nil {
			return domain.CalculationInput{}, err
		}
		mid := low + (high-low)/2
		result, err := evaluate(mid)
		if err != nil {
			return domain.CalculationInput{}, err
		}
		if result.NetPay >= source.target {
			high = mid
		} else {
			low = mid + 1
		}
	}

	resolved := cloneCalculationInput(in)
	resolved.SalaryInputMode = domain.SalaryInputModeGross
	source.applyGross(&resolved, low)
	return resolved, nil
}
