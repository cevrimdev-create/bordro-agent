package api

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/cevrim/bordro-agent/internal/engine"
	"github.com/cevrim/bordro-agent/internal/rules"
)

var errRuntimeConfigNotFound = errors.New("runtime config bulunamadı")

type runtimeConfigIdentity struct {
	profileID      string
	ruleSetVersion string
}

type runtimeConfigState struct {
	calculator engine.Calculator
	config     rules.Config
}

// ConfigManager keeps every catalog calculation engine and its config together.
// A request resolves one immutable state, so concurrent requests cannot mix an
// engine from one rule-set with metadata from another rule-set.
type ConfigManager struct {
	mu      sync.RWMutex
	active  runtimeConfigState
	configs map[runtimeConfigIdentity]runtimeConfigState
}

func NewConfigManager(initial rules.Config, catalog []rules.Config) (*ConfigManager, error) {
	return newConfigManager(initial, engine.New(initial), catalog)
}

func newConfigManager(initial rules.Config, calculator engine.Calculator, catalog []rules.Config) (*ConfigManager, error) {
	manager := &ConfigManager{
		active: runtimeConfigState{
			calculator: calculator,
			config:     initial,
		},
		configs: make(map[runtimeConfigIdentity]runtimeConfigState, len(catalog)+1),
	}

	if err := manager.addConfig(initial, calculator); err != nil {
		return nil, err
	}
	for _, config := range catalog {
		if err := manager.addConfig(config, engine.New(config)); err != nil {
			return nil, err
		}
	}
	return manager, nil
}

func (m *ConfigManager) addConfig(config rules.Config, calculator engine.Calculator) error {
	key := runtimeConfigIdentity{profileID: config.ProfileID, ruleSetVersion: config.RuleSetVersion}
	if strings.TrimSpace(key.profileID) == "" || strings.TrimSpace(key.ruleSetVersion) == "" {
		return errors.New("runtime config profile_id ve rule_set_version içermelidir")
	}
	if existing, ok := m.configs[key]; ok {
		if existing.config.ArtifactSHA256 != config.ArtifactSHA256 {
			return fmt.Errorf("aynı config kimliği farklı SHA256 ile birden fazla kez yüklendi: %s/%s", key.profileID, key.ruleSetVersion)
		}
		return nil
	}
	m.configs[key] = runtimeConfigState{calculator: calculator, config: config}
	return nil
}

func (m *ConfigManager) snapshot() (engine.Calculator, rules.Config) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.active.calculator, m.active.config
}

func (m *ConfigManager) currentConfig() rules.Config {
	_, config := m.snapshot()
	return config
}

func (m *ConfigManager) availableConfigs() []rules.Config {
	m.mu.RLock()
	defer m.mu.RUnlock()

	configs := make([]rules.Config, 0, len(m.configs))
	for _, state := range m.configs {
		configs = append(configs, state.config)
	}
	sort.Slice(configs, func(i, j int) bool {
		if configs[i].ProfileID != configs[j].ProfileID {
			return configs[i].ProfileID < configs[j].ProfileID
		}
		return configs[i].RuleSetVersion < configs[j].RuleSetVersion
	})
	return configs
}

func (m *ConfigManager) activate(profileID, ruleSetVersion string) (rules.Config, rules.Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	key := runtimeConfigIdentity{profileID: strings.TrimSpace(profileID), ruleSetVersion: strings.TrimSpace(ruleSetVersion)}
	state, ok := m.configs[key]
	if !ok {
		return m.active.config, rules.Config{}, errRuntimeConfigNotFound
	}
	previous := m.active.config
	m.active = state
	return previous, state.config, nil
}

func (m *ConfigManager) resolve(profileID, ruleSetVersion string) (engine.Calculator, rules.Config, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	key := runtimeConfigIdentity{profileID: strings.TrimSpace(profileID), ruleSetVersion: strings.TrimSpace(ruleSetVersion)}
	state, ok := m.configs[key]
	if !ok {
		return nil, rules.Config{}, errRuntimeConfigNotFound
	}
	return state.calculator, state.config, nil
}

func runtimeConfigMetadataFor(config rules.Config, active bool) runtimeConfigMetadata {
	return runtimeConfigMetadata{
		SchemaVersion:   config.SchemaVersion,
		ProfileID:       config.ProfileID,
		InsuranceRegime: config.EffectiveInsuranceRegime(),
		RuleSetVersion:  config.RuleSetVersion,
		RuleSetSHA256:   config.ArtifactSHA256,
		ValidFrom:       config.ValidFrom,
		ValidTo:         config.ValidTo,
		Currency:        config.Currency,
		Active:          active,
	}
}
