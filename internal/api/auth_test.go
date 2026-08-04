package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const testAPIKey = "test-only-bordro-api-key-32-characters"

func TestNewAPIKeyAuthenticatorRejectsUnsafeKeys(t *testing.T) {
	for _, apiKey := range []string{"", "too-short", testAPIKey + " ", "test-only-bordro-api-key-with whitespace", strings.Repeat("ş", 32)} {
		if _, err := NewAPIKeyAuthenticator(apiKey); err == nil {
			t.Fatalf("expected API key %q to be rejected", apiKey)
		}
	}
}

func TestAPIKeyAuthenticatorAllowsHealthWithoutCredentials(t *testing.T) {
	handler := authenticatedTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/healthz", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status: got %d, want %d", recorder.Code, http.StatusNoContent)
	}
}

func TestAPIKeyAuthenticatorRejectsMissingInvalidAndDuplicateCredentials(t *testing.T) {
	tests := []struct {
		name    string
		headers []string
	}{
		{name: "missing"},
		{name: "wrong scheme", headers: []string{"Basic " + testAPIKey}},
		{name: "wrong token", headers: []string{"Bearer test-only-wrong-api-key-32-characters"}},
		{name: "token with whitespace", headers: []string{"Bearer " + testAPIKey + " extra"}},
		{name: "duplicate", headers: []string{"Bearer " + testAPIKey, "Bearer " + testAPIKey}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			handler := authenticatedTestHandler(t)
			request := httptest.NewRequest(http.MethodPost, "/v1/calculate", strings.NewReader(`{}`))
			for _, value := range test.headers {
				request.Header.Add("Authorization", value)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if recorder.Code != http.StatusUnauthorized || !strings.Contains(recorder.Body.String(), `"code":"unauthorized"`) {
				t.Fatalf("unexpected response: status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			if recorder.Header().Get("WWW-Authenticate") == "" || recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("missing authentication or cache headers: %#v", recorder.Header())
			}
		})
	}
}

func TestAPIKeyAuthenticatorAllowsValidBearerToken(t *testing.T) {
	handler := authenticatedTestHandler(t)
	request := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	request.Header.Set("Authorization", "bEaReR "+testAPIKey)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status: got %d, want %d; body=%s", recorder.Code, http.StatusNoContent, recorder.Body.String())
	}
}

func authenticatedTestHandler(t *testing.T) http.Handler {
	t.Helper()
	authenticator, err := NewAPIKeyAuthenticator(testAPIKey)
	if err != nil {
		t.Fatalf("create authenticator: %v", err)
	}
	return authenticator.Handler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
}
