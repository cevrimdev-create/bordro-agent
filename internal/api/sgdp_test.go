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

func TestSGDPProfileThroughHTTPContract(t *testing.T) {
	config, err := rules.LoadFile(filepath.Join("..", "..", "config", "tr-2026-sgdp.01.json"))
	if err != nil {
		t.Fatalf("load SGDP config: %v", err)
	}
	handler := NewServer(engine.New(config), config).Handler()

	t.Run("capabilities", func(t *testing.T) {
		request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("status: got %d; body=%s", recorder.Code, recorder.Body.String())
		}
		var response capabilitiesResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode capabilities: %v", err)
		}
		if response.ProfileID != "tr-private-4a-sgdp" || response.InsuranceRegime != rules.InsuranceRegimeSGDP4A {
			t.Fatalf("unexpected SGDP capabilities: %#v", response)
		}
		if len(response.EarningTypes) != 1 || len(response.Incentives) != 0 || len(response.EmployerSupports) != 0 {
			t.Fatalf("unexpected SGDP capability scope: %#v", response)
		}
	})

	t.Run("calculate", func(t *testing.T) {
		salary, _ := money.Parse("100000.00")
		input := domain.CalculationInput{
			ProfileID:      "tr-private-4a-sgdp",
			RuleSetVersion: "tr-2026-sgdp.01",
			Period:         "2026-07",
			PaymentDate:    "2026-07-31",
			Employee: domain.EmployeeFacts{
				OpaqueID:         "employee-sgdp-api",
				InsuranceProfile: "4a-sgdp",
				Days:             30,
				Hours:            225,
				RetiredOrSGDP:    true,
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
			t.Fatalf("status: got %d; body=%s", recorder.Code, recorder.Body.String())
		}
		var result domain.CalculationResult
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatalf("decode result: %v", err)
		}
		if result.NetPay.String() != "82328.03" || result.EmployerCosts[len(result.EmployerCosts)-1].Amount.String() != "124750.00" {
			t.Fatalf("unexpected SGDP result: net=%s costs=%#v", result.NetPay, result.EmployerCosts)
		}
	})
}
