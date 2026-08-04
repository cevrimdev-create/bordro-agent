package api

import (
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
)

const MinimumAPIKeyLength = 32

type APIKeyAuthenticator struct {
	expectedDigest [sha256.Size]byte
}

func NewAPIKeyAuthenticator(apiKey string) (APIKeyAuthenticator, error) {
	if len(apiKey) < MinimumAPIKeyLength {
		return APIKeyAuthenticator{}, errors.New("BORDRO_API_KEY en az 32 karakter olmalıdır")
	}
	for index := 0; index < len(apiKey); index++ {
		if apiKey[index] < 0x21 || apiKey[index] > 0x7e {
			return APIKeyAuthenticator{}, errors.New("BORDRO_API_KEY yalnız görünür ASCII karakterleri içermelidir")
		}
	}
	return APIKeyAuthenticator{expectedDigest: sha256.Sum256([]byte(apiKey))}, nil
}

func (a APIKeyAuthenticator) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Pragma", "no-cache")

		if r.Method == http.MethodGet && r.URL.Path == "/healthz" {
			next.ServeHTTP(w, r)
			return
		}

		values := r.Header.Values("Authorization")
		if len(values) != 1 || !a.matchesBearerToken(values[0]) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="bordro-agent"`)
			writeError(w, http.StatusUnauthorized, "unauthorized", "geçerli bir Bearer API anahtarı gereklidir", nil)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func (a APIKeyAuthenticator) matchesBearerToken(value string) bool {
	scheme, token, found := strings.Cut(value, " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || token == "" || strings.ContainsAny(token, " \t\r\n") {
		return false
	}
	candidateDigest := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(candidateDigest[:], a.expectedDigest[:]) == 1
}
