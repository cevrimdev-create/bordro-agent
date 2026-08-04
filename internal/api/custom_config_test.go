package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/engine"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestValidateCallerConfigReturnsExactIdentityWithoutStoring(t *testing.T) {
	handler := customConfigTestHandler(t)
	raw := customConfigFixture(t)
	expected, err := rules.LoadJSON(bytes.TrimSpace(raw))
	if err != nil {
		t.Fatalf("load expected config: %v", err)
	}

	recorder := postCustomConfigRequest(handler, "/v1/configs/validate", raw)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response callerConfigValidationResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Valid || response.Config.RuleSetVersion != "tr-2026.12" || response.Config.RuleSetSHA256 != expected.ArtifactSHA256 {
		t.Fatalf("unexpected validation response: %#v", response)
	}
	if response.Config.Trust != callerConfigTrust || response.Config.Stored || response.Config.LegalApprovalVerified {
		t.Fatalf("caller config trust boundary is not explicit: %#v", response.Config)
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected no-store cache header")
	}
}

func TestValidateCallerConfigRejectsMalformedAndUnknownFields(t *testing.T) {
	handler := customConfigTestHandler(t)

	malformed := postCustomConfigRequest(handler, "/v1/configs/validate", []byte(`{"schema_version":`))
	if malformed.Code != http.StatusBadRequest || !strings.Contains(malformed.Body.String(), `"code":"invalid_json"`) {
		t.Fatalf("unexpected malformed response: status=%d body=%s", malformed.Code, malformed.Body.String())
	}

	var document map[string]any
	if err := json.Unmarshal(customConfigFixture(t), &document); err != nil {
		t.Fatalf("decode fixture: %v", err)
	}
	document["unknown_config_field"] = true
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatalf("marshal invalid config: %v", err)
	}
	unknown := postCustomConfigRequest(handler, "/v1/configs/validate", raw)
	if unknown.Code != http.StatusUnprocessableEntity || !strings.Contains(unknown.Body.String(), `"code":"invalid_config"`) || !strings.Contains(unknown.Body.String(), "unknown field") {
		t.Fatalf("unexpected unknown-field response: status=%d body=%s", unknown.Code, unknown.Body.String())
	}
}

func TestValidateCallerConfigRejectsOversizedArtifact(t *testing.T) {
	handler := customConfigTestHandler(t)
	raw := append([]byte{'"'}, bytes.Repeat([]byte{'a'}, maxCallerConfigBytes)...)
	raw = append(raw, '"')
	recorder := postCustomConfigRequest(handler, "/v1/configs/validate", raw)
	if recorder.Code != http.StatusRequestEntityTooLarge || !strings.Contains(recorder.Body.String(), `"code":"config_too_large"`) {
		t.Fatalf("unexpected oversized response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCalculateWithCallerConfigUsesSuppliedRuleSet(t *testing.T) {
	handler := customConfigTestHandler(t)
	configRaw := customConfigFixture(t)
	expectedConfig, err := rules.LoadJSON(bytes.TrimSpace(configRaw))
	if err != nil {
		t.Fatalf("load expected config: %v", err)
	}
	calculationRaw := readTestFile(t, filepath.Join("..", "..", "demo", "request-standard.json"))
	body := callerConfigEnvelope("calculation", configRaw, calculationRaw)

	recorder := postCustomConfigRequest(handler, "/v1/calculate-with-config", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response struct {
		Config callerConfigMetadata     `json:"config"`
		Result domain.CalculationResult `json:"result"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Result.RuleSetVersion != "tr-2026.12" || response.Result.NetPay.String() != "75953.03" {
		t.Fatalf("unexpected calculation result: %#v", response.Result)
	}
	if response.Config.RuleSetSHA256 != expectedConfig.ArtifactSHA256 || response.Config.RuleSetSHA256 != response.Result.RuleSetSHA256 || response.Config.Trust != callerConfigTrust {
		t.Fatalf("config/result identity mismatch: config=%#v result=%#v", response.Config, response.Result)
	}

	healthRequest := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	healthRecorder := httptest.NewRecorder()
	handler.ServeHTTP(healthRecorder, healthRequest)
	if healthRecorder.Code != http.StatusOK || !strings.Contains(healthRecorder.Body.String(), `"rule_set_version":"tr-2026.01"`) {
		t.Fatalf("caller config mutated server config: status=%d body=%s", healthRecorder.Code, healthRecorder.Body.String())
	}
}

func TestCalculateWithCallerConfigPrefixesValidationFields(t *testing.T) {
	handler := customConfigTestHandler(t)
	configRaw := customConfigFixture(t)
	calculationRaw := readTestFile(t, filepath.Join("..", "..", "demo", "request-standard.json"))
	calculationRaw = bytes.Replace(calculationRaw, []byte(`"tr-2026.12"`), []byte(`"tr-2026.11"`), 1)
	body := callerConfigEnvelope("calculation", configRaw, calculationRaw)

	recorder := postCustomConfigRequest(handler, "/v1/calculate-with-config", body)
	if recorder.Code != http.StatusUnprocessableEntity || !strings.Contains(recorder.Body.String(), `"field":"calculation.rule_set_version"`) {
		t.Fatalf("unexpected mismatch response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestCalculateBatchWithCallerConfig(t *testing.T) {
	handler := customConfigTestHandler(t)
	configRaw := customConfigFixture(t)
	config, err := rules.LoadJSON(configRaw)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	batchRaw, err := json.Marshal(batchAPIInput(config, 45))
	if err != nil {
		t.Fatalf("marshal batch: %v", err)
	}
	body := callerConfigEnvelope("batch", configRaw, batchRaw)

	recorder := postCustomConfigRequest(handler, "/v1/calculate-batch-with-config", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response struct {
		Config callerConfigMetadata          `json:"config"`
		Result domain.BatchCalculationResult `json:"result"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Result.CalculationCount != 2 || response.Result.RuleSetSHA256 != response.Config.RuleSetSHA256 {
		t.Fatalf("unexpected batch response: %#v", response)
	}
}

func TestAllocateRetroactiveSGKWithCallerConfig(t *testing.T) {
	handler := customConfigTestHandler(t)
	configRaw := customConfigFixture(t)
	allocationRaw := readTestFile(t, filepath.Join("..", "..", "demo", "request-retroactive-sgk.json"))
	body := callerConfigEnvelope("allocation", configRaw, allocationRaw)

	recorder := postCustomConfigRequest(handler, "/v1/allocate-retroactive-sgk-with-config", body)
	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var response struct {
		Config callerConfigMetadata                  `json:"config"`
		Result domain.RetroactiveSGKAllocationResult `json:"result"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if response.Result.AllocatedAmount.String() != "30000.00" || response.Result.UnallocatedAmount.String() != "20000.00" || response.Result.RuleSetSHA256 != response.Config.RuleSetSHA256 {
		t.Fatalf("unexpected retroactive response: %#v", response)
	}
}

func TestCallerConfigEnvelopeRejectsMissingConfigAndUnknownFields(t *testing.T) {
	handler := customConfigTestHandler(t)
	missing := postCustomConfigRequest(handler, "/v1/calculate-with-config", []byte(`{"calculation":{}}`))
	if missing.Code != http.StatusUnprocessableEntity || !strings.Contains(missing.Body.String(), `"field":"config"`) {
		t.Fatalf("unexpected missing-config response: status=%d body=%s", missing.Code, missing.Body.String())
	}

	unknown := postCustomConfigRequest(handler, "/v1/calculate-with-config", []byte(`{"config":{},"calculation":{},"unknown":true}`))
	if unknown.Code != http.StatusBadRequest || !strings.Contains(unknown.Body.String(), "unknown field") {
		t.Fatalf("unexpected unknown-field response: status=%d body=%s", unknown.Code, unknown.Body.String())
	}
}

func customConfigTestHandler(t *testing.T) http.Handler {
	t.Helper()
	loaded, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load server config: %v", err)
	}
	return NewServer(engine.New(loaded), loaded).Handler()
}

func customConfigFixture(t *testing.T) []byte {
	t.Helper()
	return readTestFile(t, filepath.Join("..", "..", "config", "tr-2026.12.json"))
}

func readTestFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return raw
}

func postCustomConfigRequest(handler http.Handler, path string, body []byte) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

func callerConfigEnvelope(field string, configRaw, inputRaw []byte) []byte {
	var body bytes.Buffer
	body.WriteString(`{"config":`)
	body.Write(configRaw)
	body.WriteString(`,"`)
	body.WriteString(field)
	body.WriteString(`":`)
	body.Write(inputRaw)
	body.WriteByte('}')
	return body.Bytes()
}
