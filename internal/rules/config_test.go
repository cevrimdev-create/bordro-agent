package rules

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cevrim/bordro-agent/internal/money"
)

func TestLoadJSONRecordsExactCallerArtifactDigest(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("read fixture config: %v", err)
	}
	config, err := LoadJSON(data)
	if err != nil {
		t.Fatalf("load JSON config: %v", err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256(data))
	if config.ArtifactSHA256 != want {
		t.Fatalf("artifact digest: got %q, want %q", config.ArtifactSHA256, want)
	}

	modified, err := LoadJSON(append(append([]byte(nil), data...), '\n'))
	if err != nil {
		t.Fatalf("load whitespace-modified JSON config: %v", err)
	}
	if modified.ArtifactSHA256 == config.ArtifactSHA256 {
		t.Fatal("exact caller artifact digest did not change with transmitted bytes")
	}
}

func TestLoadFileRejectsTrailingJSON(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("read fixture config: %v", err)
	}
	data = append(data, []byte("\n{}\n")...)

	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if _, err := LoadFile(path); err == nil || !strings.Contains(err.Error(), "trailing data") {
		t.Fatalf("got error %v, want trailing data error", err)
	}
}

func TestLoadFileRecordsExactArtifactDigest(t *testing.T) {
	sourcePath := filepath.Join("..", "..", "config", "tr-2026.01.json")
	first, err := LoadFile(sourcePath)
	if err != nil {
		t.Fatalf("load first config: %v", err)
	}
	second, err := LoadFile(sourcePath)
	if err != nil {
		t.Fatalf("load second config: %v", err)
	}
	if len(first.ArtifactSHA256) != 64 || first.ArtifactSHA256 != second.ArtifactSHA256 {
		t.Fatalf("unstable artifact digest: first=%q second=%q", first.ArtifactSHA256, second.ArtifactSHA256)
	}

	data, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read fixture config: %v", err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		t.Fatalf("write modified config: %v", err)
	}
	modified, err := LoadFile(path)
	if err != nil {
		t.Fatalf("load modified config: %v", err)
	}
	if modified.ArtifactSHA256 == first.ArtifactSHA256 {
		t.Fatal("exact artifact digest did not change after file content changed")
	}
}

func TestValidateRejectsUnsafeParametersAndInvalidSourceDate(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load fixture config: %v", err)
	}
	config.Parameters.DailySGKBaseMaximum = money.Money(int64(^uint64(0) >> 1))
	config.Sources[0].RetrievedAt = "01.08.2026"

	err = config.Validate()
	if err == nil {
		t.Fatal("expected validation error")
	}
	for _, expected := range []string{
		"daily_sgk_base_maximum is too large",
		"retrieved_at must be YYYY-MM-DD",
	} {
		if !strings.Contains(err.Error(), expected) {
			t.Errorf("validation error %q does not contain %q", err, expected)
		}
	}
}

func TestValidateAcceptsComponentTargetedEmployerIncentive(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load fixture config: %v", err)
	}
	config.Incentives = append(config.Incentives, componentIncentive(t, []string{
		EmployerComponentHealth,
		EmployerComponentShortTerm,
	}, "0.01"))
	if err := config.Validate(); err != nil {
		t.Fatalf("validate component incentive: %v", err)
	}
}

func TestValidateAcceptsRemainingBalanceCoverageWithoutRate(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load fixture config: %v", err)
	}
	config.Incentives = append(config.Incentives, IncentiveRule{
		Code:                   "test_remaining_balance",
		Description:            "Test amaçlı kalan prim bakiyesi desteği",
		Kind:                   IncentiveKindEmployerRemainingBalanceCoverage,
		AppliesTo:              []string{EmployerComponentLongTerm, EmployerComponentHealth},
		ValidFrom:              "2026-01-01",
		ValidTo:                "2026-12-31",
		MutuallyExclusiveGroup: "test_remaining_balance",
		RuleID:                 "test.incentive.remaining_balance",
		SourceID:               "sgk-incentives-2026",
	})
	if err := config.Validate(); err != nil {
		t.Fatalf("validate remaining balance coverage: %v", err)
	}

	rate, err := money.ParseRate("0.01")
	if err != nil {
		t.Fatalf("parse rate: %v", err)
	}
	config.Incentives[len(config.Incentives)-1].Rate = &rate
	if err := config.Validate(); err == nil || !strings.Contains(err.Error(), "rate must be omitted") {
		t.Fatalf("got error %v, want rate omission error", err)
	}
}

func TestLoadResearchIncentiveRuleSet(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.07.json"))
	if err != nil {
		t.Fatalf("load research incentive config: %v", err)
	}
	if config.RuleSetVersion != "tr-2026.07" || len(config.WageTaxIncentives) != 2 {
		t.Fatalf("unexpected research rule-set identity: %#v", config)
	}
	sgk, exists := config.Incentive("sgk_5746_15746")
	if !exists || !sgk.CoversRemainingBalanceByRate() || sgk.Rate == nil || sgk.Rate.String() != "0.5" {
		t.Fatalf("unexpected 5746 SGK rule: %#v", sgk)
	}
	rd, exists := config.WageTaxIncentive("rd_5746")
	if !exists || rd.IncomeTaxReliefRateFact != "qualification_band" || rd.GrossLimitMinimumWageMultiplier != 40 {
		t.Fatalf("unexpected 5746 wage-tax rule: %#v", rd)
	}
	if rate, exists := rd.IncomeTaxRateForValue("doctoral_or_supported_masters"); !exists || rate.String() != "0.95" {
		t.Fatalf("unexpected qualification rate: %s, exists=%v", rate.String(), exists)
	}
}

func TestValidateResearchIncentiveRules(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.07.json"))
	if err != nil {
		t.Fatalf("load research incentive config: %v", err)
	}

	t.Run("remaining balance percentage requires rate", func(t *testing.T) {
		invalid := config
		invalid.Incentives = append([]IncentiveRule(nil), config.Incentives...)
		invalid.Incentives[len(invalid.Incentives)-1].Rate = nil
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "rate must be between 0 and 1") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("qualification map covers every enum value", func(t *testing.T) {
		invalid := config
		invalid.WageTaxIncentives = append([]WageTaxIncentiveRule(nil), config.WageTaxIncentives...)
		rd := invalid.WageTaxIncentives[1]
		rd.IncomeTaxReliefRates = map[string]money.Rate{
			"doctoral_or_supported_masters": rd.IncomeTaxReliefRates["doctoral_or_supported_masters"],
		}
		invalid.WageTaxIncentives[1] = rd
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "is missing enum value") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("fixed and fact rates are mutually exclusive", func(t *testing.T) {
		invalid := config
		invalid.WageTaxIncentives = append([]WageTaxIncentiveRule(nil), config.WageTaxIncentives...)
		rate, _ := money.ParseRate("1.00")
		invalid.WageTaxIncentives[1].IncomeTaxReliefRate = &rate
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "exactly one fixed or fact-selected") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})
}

func TestLoadIncomeTaxDeductionRuleSet(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.08.json"))
	if err != nil {
		t.Fatalf("load income-tax deduction config: %v", err)
	}
	if config.RuleSetVersion != "tr-2026.08" || config.IncomeTaxDeductionLimits == nil || len(config.IncomeTaxDeductions) != 3 {
		t.Fatalf("unexpected income-tax deduction config: %#v", config)
	}
	if config.IncomeTaxDeductionLimits.MonthlyGrossWageRate.String() != "0.15" || config.IncomeTaxDeductionLimits.AnnualMinimumWageMultiplier != 12 {
		t.Fatalf("unexpected shared limits: %#v", config.IncomeTaxDeductionLimits)
	}
	life, exists := config.IncomeTaxDeduction("employee_life_insurance_savings")
	if !exists || life.EligibleRate.String() != "0.5" {
		t.Fatalf("unexpected life-insurance rule: %#v", life)
	}
}

func TestValidateIncomeTaxDeductionRules(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.08.json"))
	if err != nil {
		t.Fatalf("load income-tax deduction config: %v", err)
	}

	t.Run("rules require shared limits", func(t *testing.T) {
		invalid := config
		invalid.IncomeTaxDeductionLimits = nil
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "income_tax_deduction_limits is required") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("eligible rate cannot exceed one", func(t *testing.T) {
		invalid := config
		invalid.IncomeTaxDeductions = append([]IncomeTaxDeductionRule(nil), config.IncomeTaxDeductions...)
		invalid.IncomeTaxDeductions[0].EligibleRate = money.Rate(1_000_001)
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "eligible_rate must be between 0 and 1") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})
}

func TestLoadEmployerBenefitRuleSet(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.09.json"))
	if err != nil {
		t.Fatalf("load employer-benefit config: %v", err)
	}
	if config.RuleSetVersion != "tr-2026.09" || config.EmployerBenefitLimits == nil || len(config.EmployerBenefits) != 2 {
		t.Fatalf("unexpected employer-benefit config: %#v", config)
	}
	if config.EmployerBenefitLimits.SGKExemptionMinimumWageRate.String() != "0.3" {
		t.Fatalf("unexpected SGK exemption rate: %s", config.EmployerBenefitLimits.SGKExemptionMinimumWageRate)
	}
	health, exists := config.EmployerBenefit("employer_private_health_insurance")
	if !exists || !health.IsPrivateHealthInsurance() {
		t.Fatalf("unexpected employer private-health rule: %#v", health)
	}
	pension, exists := config.EmployerBenefit("employer_pension_contribution")
	if !exists || !pension.IsPensionContribution() {
		t.Fatalf("unexpected employer pension rule: %#v", pension)
	}
}

func TestValidateEmployerBenefitRules(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.09.json"))
	if err != nil {
		t.Fatalf("load employer-benefit config: %v", err)
	}

	t.Run("rules require shared limits", func(t *testing.T) {
		invalid := config
		invalid.EmployerBenefitLimits = nil
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "employer_benefit_limits is required") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("SGK exemption rate cannot exceed one", func(t *testing.T) {
		invalid := config
		limits := *config.EmployerBenefitLimits
		limits.SGKExemptionMinimumWageRate = money.Rate(1_000_001)
		invalid.EmployerBenefitLimits = &limits
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "sgk_exemption_minimum_wage_rate must be between 0 and 1") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})
}

func TestLoadPostTaxDeductionRuleSet(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.10.json"))
	if err != nil {
		t.Fatalf("load post-tax deduction config: %v", err)
	}
	if config.RuleSetVersion != "tr-2026.10" || config.PostTaxDeductionLimits == nil || len(config.PostTaxDeductions) != 4 {
		t.Fatalf("unexpected post-tax deduction config: %#v", config)
	}
	if config.PostTaxDeductionLimits.OrdinaryGarnishmentMaximumNetRate.String() != "0.25" {
		t.Fatalf("unexpected ordinary garnishment cap: %s", config.PostTaxDeductionLimits.OrdinaryGarnishmentMaximumNetRate)
	}
	ordinary, exists := config.PostTaxDeduction("ordinary_wage_garnishment")
	if !exists || ordinary.Kind != PostTaxDeductionKindOrdinaryGarnishment || !ordinary.AllowsCalculationKind(PostTaxCalculationKindRate) {
		t.Fatalf("unexpected ordinary garnishment rule: %#v", ordinary)
	}
}

func TestValidatePostTaxDeductionRules(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.10.json"))
	if err != nil {
		t.Fatalf("load post-tax deduction config: %v", err)
	}

	t.Run("rules require limits", func(t *testing.T) {
		invalid := config
		invalid.PostTaxDeductionLimits = nil
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "post_tax_deduction_limits is required") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("ordinary garnishment cap cannot exceed one", func(t *testing.T) {
		invalid := config
		limits := *config.PostTaxDeductionLimits
		limits.OrdinaryGarnishmentMaximumNetRate = money.Rate(1_000_001)
		invalid.PostTaxDeductionLimits = &limits
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "ordinary_garnishment_maximum_net_rate must be between 0 and 1") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})
}

func TestLoadTimekeepingRuleSet(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.11.json"))
	if err != nil {
		t.Fatalf("load timekeeping config: %v", err)
	}
	policy := config.TimekeepingPolicy
	if config.RuleSetVersion != "tr-2026.11" || policy == nil || len(config.EarningTypes) != 11 {
		t.Fatalf("unexpected timekeeping config: %#v", config)
	}
	if policy.SalaryMonthDays != 30 || policy.MonthlyNormalHours != 225 || policy.OvertimePayMultiplier.String() != "1.5" || policy.ExtraHoursPayMultiplier.String() != "1.25" {
		t.Fatalf("unexpected timekeeping policy: %#v", policy)
	}
	if policy.AnnualOvertimeMaximumMinutes != 16200 {
		t.Fatalf("unexpected annual overtime cap: %d", policy.AnnualOvertimeMaximumMinutes)
	}
}

func TestValidateTimekeepingPolicy(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.11.json"))
	if err != nil {
		t.Fatalf("load timekeeping config: %v", err)
	}

	t.Run("generated earning must exist", func(t *testing.T) {
		invalid := config
		policy := *config.TimekeepingPolicy
		policy.OvertimeEarningCode = "missing"
		invalid.TimekeepingPolicy = &policy
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "references unknown earning code missing") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("premium multipliers must exceed one", func(t *testing.T) {
		invalid := config
		policy := *config.TimekeepingPolicy
		policy.OvertimePayMultiplier = money.Rate(1_000_000)
		invalid.TimekeepingPolicy = &policy
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "overtime_pay_multiplier must be greater than 1") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})
}

func TestLoadRetroactiveSGKRuleSet(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load retroactive SGK config: %v", err)
	}
	policy := config.RetroactiveSGKPolicy
	if config.RuleSetVersion != "tr-2026.12" || policy == nil {
		t.Fatalf("unexpected retroactive SGK config: %#v", config)
	}
	if !policy.WageUsesEarningPeriod || policy.NonWageFollowingMonths != 2 {
		t.Fatalf("unexpected retroactive SGK policy: %#v", policy)
	}
}

func TestValidateRetroactiveSGKPolicy(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load retroactive SGK config: %v", err)
	}
	invalid := config
	policy := *config.RetroactiveSGKPolicy
	policy.WageUsesEarningPeriod = false
	policy.NonWageFollowingMonths = -1
	invalid.RetroactiveSGKPolicy = &policy
	err = invalid.Validate()
	for _, expected := range []string{"wage_uses_earning_period must be true", "non_wage_following_months cannot be negative"} {
		if err == nil || !strings.Contains(err.Error(), expected) {
			t.Fatalf("validation error %v does not contain %q", err, expected)
		}
	}
}

func TestValidateEmployerSupportRule(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.03.json"))
	if err != nil {
		t.Fatalf("load support config: %v", err)
	}
	if len(config.EmployerSupports) != 1 || config.EmployerSupports[0].UnitAmount.String() != "42.33" {
		t.Fatalf("unexpected employer support config: %#v", config.EmployerSupports)
	}

	t.Run("invalid unit", func(t *testing.T) {
		invalid := config
		invalid.EmployerSupports = append([]EmployerSupportRule(nil), config.EmployerSupports...)
		invalid.EmployerSupports[0].Unit = "employee"
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "unit must be eligible_premium_day") {
			t.Fatalf("got error %v, want invalid unit", err)
		}
	})

	t.Run("invalid amount", func(t *testing.T) {
		invalid := config
		invalid.EmployerSupports = append([]EmployerSupportRule(nil), config.EmployerSupports...)
		invalid.EmployerSupports[0].UnitAmount = 0
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "unit_amount must be positive") {
			t.Fatalf("got error %v, want invalid amount", err)
		}
	})
}

func TestLoadSchema2EarningCatalog(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.04.json"))
	if err != nil {
		t.Fatalf("load schema 2 config: %v", err)
	}
	if config.SchemaVersion != "2" || config.RuleSetVersion != "tr-2026.04" || len(config.EarningTypes) != 7 {
		t.Fatalf("unexpected earning catalog identity: %#v", config)
	}
	meal, exists := config.EarningType("meal_allowance_cash")
	if !exists {
		t.Fatal("meal_allowance_cash not found")
	}
	if meal.EffectiveQuantityUnit() != EarningQuantityUnitWorkedDay || !meal.IsCashPayable() {
		t.Fatalf("unexpected meal payment contract: %#v", meal)
	}
	if got := meal.BaseTreatment(EarningBaseSGK); got.Kind != EarningBaseTreatmentPerUnitExemption || got.ExemptionPerUnit.String() != "158.00" {
		t.Fatalf("unexpected meal SGK treatment: %#v", got)
	}
	if got := meal.BaseTreatment(EarningBaseIncomeTax); got.Kind != EarningBaseTreatmentPerUnitExemption || got.ExemptionPerUnit.String() != "300.00" {
		t.Fatalf("unexpected meal income-tax treatment: %#v", got)
	}
}

func TestLoadTransportCardEarningContract(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.05.json"))
	if err != nil {
		t.Fatalf("load transport card config: %v", err)
	}
	transport, exists := config.EarningType("transport_card_in_kind")
	if !exists {
		t.Fatal("transport_card_in_kind not found")
	}
	if transport.MaximumUnitAmount == nil || transport.MaximumUnitAmount.String() != "158.00" {
		t.Fatalf("unexpected transport maximum: %#v", transport.MaximumUnitAmount)
	}
	if len(transport.RequiredClaimFacts) != 4 || transport.RequiredClaimFacts[0].Code != "employer_transport_service_not_provided" {
		t.Fatalf("unexpected transport facts: %#v", transport.RequiredClaimFacts)
	}
	if got := transport.BaseTreatment(EarningBaseIncomeTax); got.Kind != EarningBaseTreatmentPerUnitExemption || got.ExemptionPerUnit.String() != "158.00" {
		t.Fatalf("unexpected transport income-tax treatment: %#v", got)
	}
}

func TestLoadDatedMealExemptionContract(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.06.json"))
	if err != nil {
		t.Fatalf("load dated meal config: %v", err)
	}
	if config.RuleSetVersion != "tr-2026.06" || len(config.EarningTypes) != 9 {
		t.Fatalf("unexpected dated meal config identity: %#v", config)
	}
	meal, exists := config.EarningType("meal_allowance_cash")
	if !exists {
		t.Fatal("meal_allowance_cash not found")
	}
	sgk := meal.BaseTreatment(EarningBaseSGK)
	if sgk.Kind != EarningBaseTreatmentDatedPerUnitExemption || len(sgk.Periods) != 2 {
		t.Fatalf("unexpected dated SGK treatment: %#v", sgk)
	}
	if sgk.Periods[0].ValidTo != "2026-04-16" || sgk.Periods[0].ExemptionPerUnit.String() != "158.00" || sgk.Periods[1].ValidFrom != "2026-04-17" || sgk.Periods[1].ExemptionPerUnit.String() != "300.00" {
		t.Fatalf("unexpected SGK periods: %#v", sgk.Periods)
	}
	mealCard, exists := config.EarningType("meal_card_in_kind")
	if !exists || mealCard.IsCashPayable() || len(mealCard.RequiredClaimFacts) != 3 {
		t.Fatalf("unexpected meal card contract: %#v", mealCard)
	}
	mayFrom, _ := time.Parse("2006-01-02", "2026-05-01")
	mayTo, _ := time.Parse("2006-01-02", "2026-05-31")
	period, covered := sgk.PeriodForRange(mayFrom, mayTo)
	if !covered || period.ExemptionPerUnit.String() != "300.00" {
		t.Fatalf("May is not covered by 300 TL period: %#v", period)
	}
	aprilFrom, _ := time.Parse("2006-01-02", "2026-04-01")
	aprilTo, _ := time.Parse("2006-01-02", "2026-04-30")
	if _, covered := sgk.PeriodForRange(aprilFrom, aprilTo); covered {
		t.Fatal("April transition month must not resolve to one SGK period")
	}
}

func TestValidateDatedEarningTreatmentPeriods(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.06.json"))
	if err != nil {
		t.Fatalf("load dated meal config: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*EarningBaseTreatment)
		want   string
	}{
		{
			name: "gap",
			mutate: func(treatment *EarningBaseTreatment) {
				treatment.Periods[1].ValidFrom = "2026-04-18"
			},
			want: "must immediately follow the previous period",
		},
		{
			name: "overlap",
			mutate: func(treatment *EarningBaseTreatment) {
				treatment.Periods[1].ValidFrom = "2026-04-16"
			},
			want: "must immediately follow the previous period",
		},
		{
			name: "does not start at config boundary",
			mutate: func(treatment *EarningBaseTreatment) {
				treatment.Periods[0].ValidFrom = "2026-01-02"
			},
			want: "periods must start at config valid_from",
		},
		{
			name: "does not end at config boundary",
			mutate: func(treatment *EarningBaseTreatment) {
				treatment.Periods[1].ValidTo = "2026-12-30"
			},
			want: "periods must end at config valid_to",
		},
		{
			name: "zero amount",
			mutate: func(treatment *EarningBaseTreatment) {
				treatment.Periods[0].ExemptionPerUnit = 0
			},
			want: "exemption_per_unit must be positive",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			invalid := config
			invalid.EarningTypes = append([]EarningType(nil), config.EarningTypes...)
			meal := invalid.EarningTypes[3]
			treatments := *meal.BaseTreatments
			sgk := treatments.SGK
			sgk.Periods = append([]EarningBaseTreatmentPeriod(nil), sgk.Periods...)
			test.mutate(&sgk)
			treatments.SGK = sgk
			meal.BaseTreatments = &treatments
			invalid.EarningTypes[3] = meal
			if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("unexpected validation error: %v", err)
			}
		})
	}

	t.Run("dated treatment requires worked-day quantity", func(t *testing.T) {
		invalid := config
		invalid.EarningTypes = append([]EarningType(nil), config.EarningTypes...)
		invalid.EarningTypes[3].QuantityUnit = EarningQuantityUnitPayment
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "dated base treatments require worked_day") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})
}

func TestValidateSchema2EarningTreatments(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.04.json"))
	if err != nil {
		t.Fatalf("load schema 2 config: %v", err)
	}

	t.Run("missing treatments", func(t *testing.T) {
		invalid := config
		invalid.EarningTypes = append([]EarningType(nil), config.EarningTypes...)
		invalid.EarningTypes[1].BaseTreatments = nil
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "base_treatments is required") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("zero per-unit exemption", func(t *testing.T) {
		invalid := config
		invalid.EarningTypes = append([]EarningType(nil), config.EarningTypes...)
		meal := invalid.EarningTypes[3]
		treatments := *meal.BaseTreatments
		treatments.SGK.ExemptionPerUnit = 0
		meal.BaseTreatments = &treatments
		invalid.EarningTypes[3] = meal
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "exemption_per_unit must be positive") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("base salary cannot be non-cash", func(t *testing.T) {
		invalid := config
		invalid.EarningTypes = append([]EarningType(nil), config.EarningTypes...)
		cashPayable := false
		invalid.EarningTypes[0].CashPayable = &cashPayable
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "base_salary must be a cash-payable") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("legacy base flags cannot be mixed into schema 2", func(t *testing.T) {
		invalid := config
		invalid.EarningTypes = append([]EarningType(nil), config.EarningTypes...)
		invalid.EarningTypes[1].SGKBase = true
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "uses schema_version 1 base flags") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})

	t.Run("maximum unit amount must be positive", func(t *testing.T) {
		invalid := config
		invalid.EarningTypes = append([]EarningType(nil), config.EarningTypes...)
		zero := money.Money(0)
		invalid.EarningTypes[1].MaximumUnitAmount = &zero
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "maximum_unit_amount must be positive") {
			t.Fatalf("unexpected validation error: %v", err)
		}
	})
}

func TestValidateRejectsInvalidEmployerIncentiveComponents(t *testing.T) {
	for _, test := range []struct {
		name       string
		components []string
		rate       string
		want       string
	}{
		{name: "unknown component", components: []string{"employer_unknown"}, rate: "0.01", want: "unknown employer premium component"},
		{name: "duplicate component", components: []string{EmployerComponentHealth, EmployerComponentHealth}, rate: "0.01", want: "duplicate component"},
		{name: "rate exceeds component", components: []string{EmployerComponentShortTerm}, rate: "0.03", want: "cannot exceed the base rate"},
	} {
		t.Run(test.name, func(t *testing.T) {
			config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
			if err != nil {
				t.Fatalf("load fixture config: %v", err)
			}
			config.Incentives = append(config.Incentives, componentIncentive(t, test.components, test.rate))
			err = config.Validate()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got error %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestValidateClaimFactRequirements(t *testing.T) {
	expectedTrue := true
	validRequirements := []ClaimFactRequirement{
		{Code: "timely_declaration", Type: ClaimFactTypeBoolean, ExpectedBoolean: &expectedTrue},
		{Code: "debt_status", Type: ClaimFactTypeEnum, AllowedValues: []string{"clear", "restructured"}},
	}

	t.Run("valid", func(t *testing.T) {
		config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
		if err != nil {
			t.Fatalf("load fixture config: %v", err)
		}
		incentive := componentIncentive(t, []string{EmployerComponentHealth}, "0.01")
		incentive.RequiredClaimFacts = validRequirements
		config.Incentives = append(config.Incentives, incentive)
		if err := config.Validate(); err != nil {
			t.Fatalf("validate claim facts: %v", err)
		}
	})

	for _, test := range []struct {
		name         string
		requirements []ClaimFactRequirement
		want         string
	}{
		{name: "invalid code", requirements: []ClaimFactRequirement{{Code: "DebtStatus", Type: ClaimFactTypeEnum, AllowedValues: []string{"clear"}}}, want: "lower_snake_case"},
		{name: "boolean expectation missing", requirements: []ClaimFactRequirement{{Code: "timely_declaration", Type: ClaimFactTypeBoolean}}, want: "expected_boolean is required"},
		{name: "enum values missing", requirements: []ClaimFactRequirement{{Code: "debt_status", Type: ClaimFactTypeEnum}}, want: "allowed_values must contain"},
		{name: "duplicate fact", requirements: []ClaimFactRequirement{validRequirements[0], validRequirements[0]}, want: "code is duplicated"},
		{name: "duplicate enum value", requirements: []ClaimFactRequirement{{Code: "debt_status", Type: ClaimFactTypeEnum, AllowedValues: []string{"clear", "clear"}}}, want: "duplicate value"},
	} {
		t.Run(test.name, func(t *testing.T) {
			config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
			if err != nil {
				t.Fatalf("load fixture config: %v", err)
			}
			incentive := componentIncentive(t, []string{EmployerComponentHealth}, "0.01")
			incentive.RequiredClaimFacts = test.requirements
			config.Incentives = append(config.Incentives, incentive)
			err = config.Validate()
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got error %v, want containing %q", err, test.want)
			}
		})
	}
}

func componentIncentive(t *testing.T, components []string, rate string) IncentiveRule {
	t.Helper()
	parsedRate, err := money.ParseRate(rate)
	if err != nil {
		t.Fatalf("parse rate: %v", err)
	}
	return IncentiveRule{
		Code:                   "test_component_incentive",
		Description:            "Test amaçlı bileşen teşviki",
		Kind:                   IncentiveKindEmployerComponentRateReduction,
		AppliesTo:              components,
		Rate:                   &parsedRate,
		ValidFrom:              "2026-01-01",
		ValidTo:                "2026-12-31",
		MutuallyExclusiveGroup: "test_component_incentive",
		RuleID:                 "test.incentive.component",
		SourceID:               "sgk-incentives-2026",
	}
}
