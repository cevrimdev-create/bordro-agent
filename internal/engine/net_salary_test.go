package engine

import (
	"context"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
)

func TestNetSalaryInputGrossesUpToTarget(t *testing.T) {
	calculator := testCalculator(t)
	grossInput := calculationInput("2026-07", "2026-07-31", 30, "100000.00", domain.PriorState{Year: 2026})
	grossResult, err := calculator.Calculate(context.Background(), grossInput)
	if err != nil {
		t.Fatalf("gross calculation: %v", err)
	}

	netInput := calculationInput("2026-07", "2026-07-31", 30, grossResult.NetPay.String(), domain.PriorState{Year: 2026})
	netInput.SalaryInputMode = domain.SalaryInputModeNet
	netResult, err := calculator.Calculate(context.Background(), netInput)
	if err != nil {
		t.Fatalf("net calculation: %v", err)
	}

	assertMoney(t, "resolved gross", netResult.GrossTotal, "100000.00")
	assertMoney(t, "resolved net", netResult.NetPay, grossResult.NetPay.String())
	if netResult.SalaryInputMode != domain.SalaryInputModeNet {
		t.Fatalf("salary input mode: got %q, want %q", netResult.SalaryInputMode, domain.SalaryInputModeNet)
	}
	if netResult.NetSalaryTarget == nil || netResult.NetSalaryTarget.String() != grossResult.NetPay.String() {
		t.Fatalf("unexpected net salary target: %#v", netResult.NetSalaryTarget)
	}
	if hasWarning(netResult, "net_salary_target_rounded") {
		t.Fatal("did not expect a rounded net salary target")
	}
}

func TestNetSalaryInputWorksWithTimekeeping(t *testing.T) {
	calculator := timekeepingCalculator(t)
	priorOvertime := 0
	grossInput := calculationInput("2026-07", "2026-07-31", 30, "1.00", domain.PriorState{Year: 2026})
	grossInput.RuleSetVersion = "tr-2026.11"
	grossInput.Earnings = nil
	grossInput.Timekeeping = &domain.TimekeepingInput{
		MonthlyGrossSalary:              mustMoney(t, "60000.00"),
		WorkedDays:                      30,
		PaidDays:                        30,
		UnpaidDays:                      0,
		OvertimeMinutes:                 600,
		ExtraHoursMinutes:               120,
		PriorAnnualOvertimeMinutes:      &priorOvertime,
		AttendanceConfirmed:             true,
		OvertimeClassificationConfirmed: true,
	}
	grossResult, err := calculator.Calculate(context.Background(), grossInput)
	if err != nil {
		t.Fatalf("gross timekeeping calculation: %v", err)
	}

	netInput := grossInput
	timekeeping := *grossInput.Timekeeping
	timekeeping.MonthlyGrossSalary = 0
	timekeeping.MonthlyNetSalary = grossResult.NetPay
	netInput.Timekeeping = &timekeeping
	netInput.SalaryInputMode = domain.SalaryInputModeNet
	netResult, err := calculator.Calculate(context.Background(), netInput)
	if err != nil {
		t.Fatalf("net timekeeping calculation: %v", err)
	}

	assertMoney(t, "timekeeping resolved gross", netResult.Timekeeping.MonthlyGrossSalary, "60000.00")
	assertMoney(t, "timekeeping resolved net", netResult.NetPay, grossResult.NetPay.String())
}

func TestNetSalaryInputWorksWithEmployerBenefits(t *testing.T) {
	calculator := employerBenefitCalculator(t)
	grossInput := employerBenefitInput(t, "100000.00")
	grossInput.EmployerBenefits = []domain.EmployerBenefitClaim{{
		Code:                 "employer_private_health_insurance",
		EligibilityConfirmed: true,
		Amount:               mustMoney(t, "10000.00"),
		Facts:                validEmployerPrivateHealthFacts(),
	}}
	grossResult, err := calculator.Calculate(context.Background(), grossInput)
	if err != nil {
		t.Fatalf("gross employer-benefit calculation: %v", err)
	}

	netInput := grossInput
	netInput.SalaryInputMode = domain.SalaryInputModeNet
	netInput.Earnings = []domain.Earning{{Code: "base_salary", Amount: grossResult.NetPay, Quantity: 1}}
	netResult, err := calculator.Calculate(context.Background(), netInput)
	if err != nil {
		t.Fatalf("net employer-benefit calculation: %v", err)
	}

	assertMoney(t, "employer-benefit resolved gross", netResult.GrossTotal, "100000.00")
	assertMoney(t, "employer-benefit resolved net", netResult.NetPay, grossResult.NetPay.String())
}

func TestNetSalaryInputRequiresBaseSalary(t *testing.T) {
	calculator := testCalculator(t)
	input := calculationInput("2026-07", "2026-07-31", 30, "100000.00", domain.PriorState{Year: 2026})
	input.SalaryInputMode = domain.SalaryInputModeNet
	input.Earnings = nil

	_, err := calculator.Calculate(context.Background(), input)
	assertValidationIssue(t, err, "missing_required_fact", "earnings")
}
