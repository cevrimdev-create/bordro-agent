package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/engine"
	"github.com/cevrim/bordro-agent/internal/money"
	"github.com/cevrim/bordro-agent/internal/rules"
)

func TestCalculateEndpoint(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()

	salary, _ := money.Parse("33030.00")
	input := domain.CalculationInput{
		ProfileID:      "tr-private-4a",
		RuleSetVersion: "tr-2026.01",
		Period:         "2026-07",
		PaymentDate:    "2026-07-31",
		Employee: domain.EmployeeFacts{
			OpaqueID:         "employee-api-test",
			InsuranceProfile: "4a",
			Days:             30,
			Hours:            225,
		},
		Earnings:   []domain.Earning{{Code: "base_salary", Amount: salary, Quantity: 1}},
		PriorState: domain.PriorState{Year: 2026},
	}
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("marshal input: %v", err)
	}

	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusOK, recorder.Body.String())
	}
	var result domain.CalculationResult
	if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result.NetPay.String() != "28075.50" {
		t.Fatalf("net pay: got %s, want 28075.50", result.NetPay.String())
	}
	if recorder.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected no-store cache header")
	}
}

func TestCalculateEndpointRejectsNonJSON(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026.01.json"))
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()
	request := httptest.NewRequest(http.MethodPost, "/v1/calculate", bytes.NewReader([]byte(`{}`)))
	request.Header.Set("Content-Type", "text/plain")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status: got %d, want %d", recorder.Code, http.StatusUnsupportedMediaType)
	}
}
