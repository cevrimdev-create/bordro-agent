package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/engine"
	"github.com/cevrim/bordro-agent/internal/rules"
)

const (
	callerConfigTrust    = "caller_supplied_unverified"
	maxCallerConfigBytes = 512 << 10
)

type callerConfigMetadata struct {
	SchemaVersion         string `json:"schema_version"`
	ProfileID             string `json:"profile_id"`
	InsuranceRegime       string `json:"insurance_regime"`
	RuleSetVersion        string `json:"rule_set_version"`
	RuleSetSHA256         string `json:"rule_set_sha256"`
	ValidFrom             string `json:"valid_from"`
	ValidTo               string `json:"valid_to"`
	Currency              string `json:"currency"`
	Trust                 string `json:"trust"`
	Stored                bool   `json:"stored"`
	LegalApprovalVerified bool   `json:"legal_approval_verified"`
}

type callerConfigValidationResponse struct {
	Valid  bool                 `json:"valid"`
	Config callerConfigMetadata `json:"config"`
}

type callerConfigCalculationResponse struct {
	Config callerConfigMetadata `json:"config"`
	Result any                  `json:"result"`
}

type calculateWithConfigRequest struct {
	Config      json.RawMessage         `json:"config"`
	Calculation domain.CalculationInput `json:"calculation"`
}

type calculateBatchWithConfigRequest struct {
	Config json.RawMessage              `json:"config"`
	Batch  domain.BatchCalculationInput `json:"batch"`
}

type allocateRetroactiveSGKWithConfigRequest struct {
	Config     json.RawMessage                      `json:"config"`
	Allocation domain.RetroactiveSGKAllocationInput `json:"allocation"`
}

func (s *Server) validateCallerConfig(w http.ResponseWriter, r *http.Request) {
	if !ValidateContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json olmalıdır", nil)
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	if len(bytes.TrimSpace(raw)) == 0 || !json.Valid(raw) {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body tek bir JSON nesnesi olmalıdır", nil)
		return
	}
	config, ok := loadCallerConfig(w, raw)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, callerConfigValidationResponse{
		Valid:  true,
		Config: callerConfigMetadataFor(config),
	})
}

func (s *Server) calculateWithConfig(w http.ResponseWriter, r *http.Request) {
	var request calculateWithConfigRequest
	if !decodeCallerConfigRequest(w, r, &request) {
		return
	}
	config, ok := loadCallerConfig(w, request.Config)
	if !ok {
		return
	}
	result, err := engine.New(config).Calculate(r.Context(), request.Calculation)
	if !writeCallerCalculationResult(w, err, "calculation", "girdi doğrulaması başarısız", "bordro hesabı yapılamadı") {
		return
	}
	writeJSON(w, http.StatusOK, callerConfigCalculationResponse{
		Config: callerConfigMetadataFor(config),
		Result: result,
	})
}

func (s *Server) calculateBatchWithConfig(w http.ResponseWriter, r *http.Request) {
	var request calculateBatchWithConfigRequest
	if !decodeCallerConfigRequest(w, r, &request) {
		return
	}
	config, ok := loadCallerConfig(w, request.Config)
	if !ok {
		return
	}
	result, err := engine.New(config).CalculateBatch(r.Context(), request.Batch)
	if !writeCallerCalculationResult(w, err, "batch", "batch girdi doğrulaması başarısız", "toplu bordro hesabı yapılamadı") {
		return
	}
	writeJSON(w, http.StatusOK, callerConfigCalculationResponse{
		Config: callerConfigMetadataFor(config),
		Result: result,
	})
}

func (s *Server) allocateRetroactiveSGKWithConfig(w http.ResponseWriter, r *http.Request) {
	var request allocateRetroactiveSGKWithConfigRequest
	if !decodeCallerConfigRequest(w, r, &request) {
		return
	}
	config, ok := loadCallerConfig(w, request.Config)
	if !ok {
		return
	}
	result, err := engine.New(config).AllocateRetroactiveSGK(r.Context(), request.Allocation)
	if !writeCallerCalculationResult(w, err, "allocation", "geriye dönük SGK tahsis girdisi doğrulanamadı", "geriye dönük SGK tahsisi yapılamadı") {
		return
	}
	writeJSON(w, http.StatusOK, callerConfigCalculationResponse{
		Config: callerConfigMetadataFor(config),
		Result: result,
	})
}

func decodeCallerConfigRequest(w http.ResponseWriter, r *http.Request, target any) bool {
	if !ValidateContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json olmalıdır", nil)
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return false
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body tek bir JSON nesnesi olmalıdır", nil)
		return false
	}
	return true
}

func loadCallerConfig(w http.ResponseWriter, raw json.RawMessage) (rules.Config, bool) {
	if len(raw) > maxCallerConfigBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "config_too_large", "config en fazla 512 KiB olabilir", nil)
		return rules.Config{}, false
	}
	normalized := bytes.TrimSpace(raw)
	if len(normalized) == 0 {
		writeCallerConfigValidationError(w, errors.New("config alanı zorunludur"))
		return rules.Config{}, false
	}
	config, err := rules.LoadJSON(normalized)
	if err != nil {
		writeCallerConfigValidationError(w, err)
		return rules.Config{}, false
	}
	return config, true
}

func writeCallerConfigValidationError(w http.ResponseWriter, err error) {
	writeError(w, http.StatusUnprocessableEntity, "invalid_config", "config doğrulaması başarısız", []engine.Issue{{
		Code:    "invalid_config",
		Field:   "config",
		Message: err.Error(),
	}})
}

func writeCallerCalculationResult(w http.ResponseWriter, err error, fieldPrefix, validationMessage, calculationMessage string) bool {
	if err == nil {
		return true
	}
	var validation *engine.ValidationError
	if errors.As(err, &validation) {
		issues := make([]engine.Issue, len(validation.Issues))
		for index, issue := range validation.Issues {
			issues[index] = issue
			if issue.Field != "" {
				issues[index].Field = fieldPrefix + "." + issue.Field
			}
		}
		writeError(w, http.StatusUnprocessableEntity, "validation_error", validationMessage, issues)
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	writeError(w, http.StatusInternalServerError, "calculation_error", calculationMessage, nil)
	return false
}

func callerConfigMetadataFor(config rules.Config) callerConfigMetadata {
	return callerConfigMetadata{
		SchemaVersion:         config.SchemaVersion,
		ProfileID:             config.ProfileID,
		InsuranceRegime:       config.EffectiveInsuranceRegime(),
		RuleSetVersion:        config.RuleSetVersion,
		RuleSetSHA256:         config.ArtifactSHA256,
		ValidFrom:             config.ValidFrom,
		ValidTo:               config.ValidTo,
		Currency:              config.Currency,
		Trust:                 callerConfigTrust,
		Stored:                false,
		LegalApprovalVerified: false,
	}
}
