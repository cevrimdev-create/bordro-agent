package engine

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestCalculateBatchReconcilesWorkplaceEmployerSupport(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	calculator := New(config)
	first := batchSupportCalculation(config, "employee-batch-1", 30, 30, "33030.00")
	second := batchSupportCalculation(config, "employee-batch-2", 15, 15, "16515.00")

	result, err := calculator.CalculateBatch(context.Background(), domain.BatchCalculationInput{
		WorkplaceID:  "workplace-batch-1",
		Calculations: []domain.CalculationInput{first, second},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{{
			Code:                         "minimum_wage_support_2026",
			WorkplaceEligiblePremiumDays: 45,
			CompleteAllocationConfirmed:  true,
		}},
	})
	if err != nil {
		t.Fatalf("calculate batch: %v", err)
	}
	if result.CalculationCount != 2 || len(result.Calculations) != 2 {
		t.Fatalf("unexpected calculation count: %#v", result)
	}
	if result.Totals.GrossTotal.String() != "49545.00" || result.Totals.NetPayTotal.String() != "42113.25" || result.Totals.EmployerSupportsTotal.String() != "1904.85" {
		t.Fatalf("unexpected workplace totals: %#v", result.Totals)
	}
	if result.WorkplaceID != "workplace-batch-1" || result.ProfileID != config.ProfileID || result.RuleSetVersion != config.RuleSetVersion || result.RuleSetSHA256 != config.ArtifactSHA256 || result.Period != "2026-07" {
		t.Fatalf("unexpected batch identity: %#v", result)
	}
	if len(result.EmployerSupportReconciliations) != 1 {
		t.Fatalf("unexpected reconciliations: %#v", result.EmployerSupportReconciliations)
	}
	reconciliation := result.EmployerSupportReconciliations[0]
	if !reconciliation.Reconciled || reconciliation.WorkplaceEligiblePremiumDays != 45 || reconciliation.AllocatedEligiblePremiumDays != 45 {
		t.Fatalf("unexpected reconciliation days: %#v", reconciliation)
	}
	if reconciliation.UnitAmount.String() != "42.33" || reconciliation.Amount.String() != "1904.85" {
		t.Fatalf("unexpected reconciliation amount: %#v", reconciliation)
	}
}

func TestCalculateBatchRejectsAllocationMismatch(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	input := domain.BatchCalculationInput{
		WorkplaceID: "workplace-batch-1",
		Calculations: []domain.CalculationInput{
			batchSupportCalculation(config, "employee-batch-1", 30, 30, "33030.00"),
			batchSupportCalculation(config, "employee-batch-2", 15, 15, "16515.00"),
		},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{{
			Code:                         "minimum_wage_support_2026",
			WorkplaceEligiblePremiumDays: 44,
			CompleteAllocationConfirmed:  true,
		}},
	}

	_, err = New(config).CalculateBatch(context.Background(), input)
	assertValidationIssue(t, err, "employer_support_allocation_mismatch", "employer_support_reconciliations[0].workplace_eligible_premium_days")
}

func TestCalculateBatchRequiresReconciliationForAllocatedSupport(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	input := domain.BatchCalculationInput{
		WorkplaceID: "workplace-batch-1",
		Calculations: []domain.CalculationInput{
			batchSupportCalculation(config, "employee-batch-1", 30, 30, "33030.00"),
		},
	}

	_, err = New(config).CalculateBatch(context.Background(), input)
	assertValidationIssue(t, err, "missing_employer_support_reconciliation", "employer_support_reconciliations")
}

func TestCalculateBatchRejectsMixedCohortAndDuplicateEmployee(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	first := batchSupportCalculation(config, "employee-batch-1", 30, 30, "33030.00")
	second := batchSupportCalculation(config, "employee-batch-1", 15, 15, "16515.00")
	second.PaymentDate = "2026-07-30"
	input := domain.BatchCalculationInput{
		WorkplaceID:  "workplace-batch-1",
		Calculations: []domain.CalculationInput{first, second},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{{
			Code:                         "minimum_wage_support_2026",
			WorkplaceEligiblePremiumDays: 45,
			CompleteAllocationConfirmed:  true,
		}},
	}

	_, err = New(config).CalculateBatch(context.Background(), input)
	assertValidationIssue(t, err, "batch_cohort_mismatch", "calculations[1].payment_date")
	assertValidationIssue(t, err, "duplicate_employee", "calculations[1].employee.opaque_id")
}

func TestCalculateBatchPrefixesEmployeeValidationIssues(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	input := batchSupportCalculation(config, "employee-batch-1", 30, 30, "33030.00")
	input.Employee.Days = 0

	_, err = New(config).CalculateBatch(context.Background(), domain.BatchCalculationInput{WorkplaceID: "workplace-batch-1", Calculations: []domain.CalculationInput{input}, EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{}})
	assertValidationIssue(t, err, "invalid_range", "calculations[0].employee.days")
}

func TestCalculateBatchWithoutEmployerSupportUsesExplicitEmptyReconciliation(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	calculation := calculationInput("2026-07", "2026-07-31", 30, "33030.00", domain.PriorState{Year: 2026})
	calculation.RuleSetVersion = config.RuleSetVersion

	result, err := New(config).CalculateBatch(context.Background(), domain.BatchCalculationInput{
		WorkplaceID:                    "workplace-batch-1",
		Calculations:                   []domain.CalculationInput{calculation},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{},
	})
	if err != nil {
		t.Fatalf("calculate batch without support: %v", err)
	}
	if len(result.EmployerSupportReconciliations) != 0 || result.Totals.EmployerSupportsTotal.String() != "0.00" {
		t.Fatalf("unexpected empty reconciliation result: %#v", result)
	}
}

func TestCalculateBatchRequiresExplicitReconciliationArrayAndConfirmation(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	calculation := batchSupportCalculation(config, "employee-batch-1", 30, 30, "33030.00")

	_, err = New(config).CalculateBatch(context.Background(), domain.BatchCalculationInput{
		WorkplaceID:  "workplace-batch-1",
		Calculations: []domain.CalculationInput{calculation},
	})
	assertValidationIssue(t, err, "missing_required_fact", "employer_support_reconciliations")

	_, err = New(config).CalculateBatch(context.Background(), domain.BatchCalculationInput{
		WorkplaceID:  "workplace-batch-1",
		Calculations: []domain.CalculationInput{calculation},
		EmployerSupportReconciliations: []domain.EmployerSupportReconciliationInput{{
			Code:                         "minimum_wage_support_2026",
			WorkplaceEligiblePremiumDays: 30,
		}},
	})
	assertValidationIssue(t, err, "employer_support_reconciliation_not_confirmed", "employer_support_reconciliations[0].complete_allocation_confirmed")
}

func batchSupportCalculation(config rules.Config, employeeID string, employeeDays, allocatedDays int, salary string) domain.CalculationInput {
	input := calculationInput("2026-07", "2026-07-31", employeeDays, salary, domain.PriorState{Year: 2026})
	input.RuleSetVersion = config.RuleSetVersion
	input.Employee.OpaqueID = employeeID
	input.EmployerSupports = []domain.EmployerSupportClaim{{
		Code:                         "minimum_wage_support_2026",
		EligibilityConfirmed:         true,
		AllocatedEligiblePremiumDays: allocatedDays,
		Facts:                        validMinimumWageSupportFacts(),
	}}
	return input
}
