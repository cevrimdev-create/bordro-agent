package rules

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSGDPConfigIdentityAndGuardrails(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026-sgdp.01.json"))
	if err != nil {
		t.Fatalf("load SGDP config: %v", err)
	}
	if config.SchemaVersion != "3" || config.EffectiveInsuranceRegime() != InsuranceRegimeSGDP4A {
		t.Fatalf("unexpected SGDP identity: schema=%q regime=%q", config.SchemaVersion, config.EffectiveInsuranceRegime())
	}
	if config.ProfileID != "tr-private-4a-sgdp" || config.RuleSetVersion != "tr-2026-sgdp.01" {
		t.Fatalf("unexpected SGDP profile identity: profile=%q version=%q", config.ProfileID, config.RuleSetVersion)
	}
	exemptionSGKRate, exemptionUnemploymentRate := config.Parameters.EffectiveMinimumWageExemptionEmployeeRates()
	if exemptionSGKRate.String() != "0.14" || exemptionUnemploymentRate.String() != "0.01" {
		t.Fatalf("unexpected SGDP minimum-wage exemption rates: sgk=%s unemployment=%s", exemptionSGKRate, exemptionUnemploymentRate)
	}

	t.Run("unemployment rate rejected", func(t *testing.T) {
		invalid := config
		invalid.Parameters.EmployeeUnemploymentRate = 10_000
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "must not define employee unemployment") {
			t.Fatalf("unexpected validation result: %v", err)
		}
	})

	t.Run("incentive catalog rejected", func(t *testing.T) {
		invalid := config
		invalid.Incentives = []IncentiveRule{{Code: "unapproved"}}
		if err := invalid.Validate(); err == nil || !strings.Contains(err.Error(), "does not support incentive") {
			t.Fatalf("unexpected validation result: %v", err)
		}
	})
}

func TestLegacyConfigsDefaultToStandard4A(t *testing.T) {
	config, err := LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load standard config: %v", err)
	}
	if config.EffectiveInsuranceRegime() != InsuranceRegimeStandard4A {
		t.Fatalf("legacy config regime: got %q", config.EffectiveInsuranceRegime())
	}
}
