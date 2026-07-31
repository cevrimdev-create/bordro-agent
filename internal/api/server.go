package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/cevrim/bordro-agent/internal/domain"
	"github.com/cevrim/bordro-agent/internal/engine"
	"github.com/cevrim/bordro-agent/internal/rules"
)

type Server struct {
	calculator engine.Calculator
	config     rules.Config
}

func NewServer(calculator engine.Calculator, config rules.Config) *Server {
	return &Server{calculator: calculator, config: config}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("POST /v1/calculate", s.calculate)
	return noStoreHeaders(mux)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":           "ok",
		"profile_id":       s.config.ProfileID,
		"rule_set_version": s.config.RuleSetVersion,
	})
}

func (s *Server) calculate(w http.ResponseWriter, r *http.Request) {
	if !ValidateContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "Content-Type application/json olmalıdır", nil)
		return
	}
	var input domain.CalculationInput
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error(), nil)
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid_json", "request body tek bir JSON nesnesi olmalıdır", nil)
		return
	}

	result, err := s.calculator.Calculate(r.Context(), input)
	if err != nil {
		var validation *engine.ValidationError
		if errors.As(err, &validation) {
			writeError(w, http.StatusUnprocessableEntity, "validation_error", "girdi doğrulaması başarısız", validation.Issues)
			return
		}
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return
		}
		writeError(w, http.StatusInternalServerError, "calculation_error", "bordro hesabı yapılamadı", nil)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func noStoreHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, code, message string, details any) {
	payload := map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	}
	if details != nil {
		payload["error"].(map[string]any)["details"] = details
	}
	writeJSON(w, status, payload)
}

func NewHTTPServer(handler http.Handler, address string) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func ValidateContentType(r *http.Request) bool {
	contentType := r.Header.Get("Content-Type")
	return strings.HasPrefix(strings.ToLower(contentType), "application/json")
}
