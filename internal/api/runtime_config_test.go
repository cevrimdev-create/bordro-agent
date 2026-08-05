package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestRuntimeConfigCatalogAndActivation(t *testing.T) {
	standard, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load standard config: %v", err)
	}
	sgdp, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026-sgdp.01.json"))
	if err != nil {
		t.Fatalf("load SGDP config: %v", err)
	}
	manager, err := NewConfigManager(standard, []rules.Config{standard, sgdp})
	if err != nil {
		t.Fatalf("create config manager: %v", err)
	}
	handler := NewServerWithConfigManager(manager).Handler()

	listRequest := httptest.NewRequest(http.MethodGet, "/v1/configs", nil)
	listRecorder := httptest.NewRecorder()
	handler.ServeHTTP(listRecorder, listRequest)
	if listRecorder.Code != http.StatusOK {
		t.Fatalf("list status: got %d; body=%s", listRecorder.Code, listRecorder.Body.String())
	}
	var listed runtimeConfigsResponse
	if err := json.Unmarshal(listRecorder.Body.Bytes(), &listed); err != nil {
		t.Fatalf("decode config list: %v", err)
	}
	if listed.Active.RuleSetVersion != standard.RuleSetVersion || len(listed.Configs) != 2 {
		t.Fatalf("unexpected initial config list: %#v", listed)
	}

	body, err := json.Marshal(activateConfigRequest{
		ProfileID:      sgdp.ProfileID,
		RuleSetVersion: sgdp.RuleSetVersion,
	})
	if err != nil {
		t.Fatalf("marshal activation: %v", err)
	}
	activateRequest := httptest.NewRequest(http.MethodPost, "/v1/configs/activate", bytes.NewReader(body))
	activateRequest.Header.Set("Content-Type", "application/json")
	activateRecorder := httptest.NewRecorder()
	handler.ServeHTTP(activateRecorder, activateRequest)
	if activateRecorder.Code != http.StatusOK {
		t.Fatalf("activate status: got %d; body=%s", activateRecorder.Code, activateRecorder.Body.String())
	}
	var activated activateConfigResponse
	if err := json.Unmarshal(activateRecorder.Body.Bytes(), &activated); err != nil {
		t.Fatalf("decode activation: %v", err)
	}
	if activated.Previous.RuleSetVersion != standard.RuleSetVersion || activated.Active.RuleSetVersion != sgdp.RuleSetVersion || activated.Persisted {
		t.Fatalf("unexpected activation response: %#v", activated)
	}

	capabilitiesRequest := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	capabilitiesRecorder := httptest.NewRecorder()
	handler.ServeHTTP(capabilitiesRecorder, capabilitiesRequest)
	if capabilitiesRecorder.Code != http.StatusOK {
		t.Fatalf("capabilities status: got %d; body=%s", capabilitiesRecorder.Code, capabilitiesRecorder.Body.String())
	}
	var capabilities capabilitiesResponse
	if err := json.Unmarshal(capabilitiesRecorder.Body.Bytes(), &capabilities); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if capabilities.ProfileID != sgdp.ProfileID || capabilities.RuleSetVersion != sgdp.RuleSetVersion {
		t.Fatalf("active config did not change: %#v", capabilities)
	}
}

func TestCapabilitiesCanResolveRequestedConfigWithoutActivation(t *testing.T) {
	standard, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load standard config: %v", err)
	}
	sgdp, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026-sgdp.01.json"))
	if err != nil {
		t.Fatalf("load SGDP config: %v", err)
	}
	manager, err := NewConfigManager(standard, []rules.Config{sgdp})
	if err != nil {
		t.Fatalf("create config manager: %v", err)
	}
	handler := NewServerWithConfigManager(manager).Handler()
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities?profile_id="+sgdp.ProfileID+"&rule_set_version="+sgdp.RuleSetVersion, nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d; body=%s", recorder.Code, recorder.Body.String())
	}
	var capabilities capabilitiesResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &capabilities); err != nil {
		t.Fatalf("decode capabilities: %v", err)
	}
	if capabilities.ProfileID != sgdp.ProfileID || capabilities.RuleSetVersion != sgdp.RuleSetVersion {
		t.Fatalf("requested capabilities resolved incorrectly: %#v", capabilities)
	}
	if active := manager.currentConfig(); active.RuleSetVersion != standard.RuleSetVersion {
		t.Fatalf("capabilities query changed active config: %s", active.RuleSetVersion)
	}
}

func TestRuntimeConfigActivationRejectsUnknownConfig(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	manager, err := NewConfigManager(config, nil)
	if err != nil {
		t.Fatalf("create config manager: %v", err)
	}
	handler := NewServerWithConfigManager(manager).Handler()
	body := []byte(`{"profile_id":"tr-private-4a","rule_set_version":"tr-does-not-exist"}`)
	request := httptest.NewRequest(http.MethodPost, "/v1/configs/activate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status: got %d; body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCalculationUsesRequestConfigWithoutChangingOtherRequests(t *testing.T) {
	latest, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.12.json"))
	if err != nil {
		t.Fatalf("load latest config: %v", err)
	}
	legacy, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load legacy config: %v", err)
	}
	manager, err := NewConfigManager(latest, []rules.Config{legacy})
	if err != nil {
		t.Fatalf("create config manager: %v", err)
	}
	handler := NewServerWithConfigManager(manager).Handler()

	for _, version := range []string{legacy.RuleSetVersion, latest.RuleSetVersion} {
		salary, _ := money.Parse("33030.00")
		input := domain.CalculationInput{
			ProfileID:      "tr-private-4a",
			RuleSetVersion: version,
			Period:         "2026-07",
			PaymentDate:    "2026-07-31",
			Company: domain.CompanyFacts{
				Sector:        "other",
				Manufacturing: false,
			},
			Employee: domain.EmployeeFacts{
				OpaqueID:         "request-scoped-" + version,
				InsuranceProfile: "4a",
				Days:             30,
				Hours:            225,
				RetiredOrSGDP:    false,
			},
			Earnings:   []domain.Earning{{Code: "base_salary", Amount: salary, Quantity: 1}},
			PriorState: domain.PriorState{Year: 2026},
		}
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatalf("marshal %s input: %v", version, err)
		}
		request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status: got %d; body=%s", version, recorder.Code, recorder.Body.String())
		}
		var result domain.CalculationResult
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode %s result: %v", version, err)
		}
		if result.RuleSetVersion != version {
			t.Fatalf("request %s used config %s", version, result.RuleSetVersion)
		}
	}
}
