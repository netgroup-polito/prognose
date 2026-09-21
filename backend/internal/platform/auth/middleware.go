package auth

import (
	"net/http"
	"strings"
)

const (
	authorizationHeader      = "Authorization"
	bearerPrefix             = "Bearer "
	authenticateHeader       = "WWW-Authenticate"
	bearerErrorDocumentation = "https://tools.ietf.org/html/rfc6750#section-3.1"
)

// TokenVerifier turns the raw bearer token of a request into the caller it represents.
type TokenVerifier interface {
	Verify(request *http.Request, rawToken string) (Identity, error)
}

// Authenticate rejects requests that carry no valid access token, except for the paths
// the Java security configuration permits without one. It runs before routing, as
// Spring's filter chain does, so an unknown path without a token is answered with 401
// rather than with a routing error.
func Authenticate(verifier TokenVerifier, pathsWithoutAuthentication []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
			if isPermitted(request.URL.Path, pathsWithoutAuthentication) {
				next.ServeHTTP(responseWriter, request)
				return
			}

			rawToken, present := bearerTokenOf(request)
			if !present {
				rejectWithoutDetail(responseWriter)
				return
			}

			identity, err := verifier.Verify(request, rawToken)
			if err != nil {
				rejectWithDetail(responseWriter, describeTokenFailure(err))
				return
			}

			next.ServeHTTP(responseWriter, request.WithContext(
				NewContextWithIdentity(request.Context(), identity)))
		})
	}
}

func bearerTokenOf(request *http.Request) (string, bool) {
	header := request.Header.Get(authorizationHeader)
	if !strings.HasPrefix(header, bearerPrefix) {
		return "", false
	}

	rawToken := strings.TrimSpace(strings.TrimPrefix(header, bearerPrefix))
	return rawToken, rawToken != ""
}

func isPermitted(requestPath string, pathsWithoutAuthentication []string) bool {
	for _, permitted := range pathsWithoutAuthentication {
		if prefix, isPrefixPattern := strings.CutSuffix(permitted, "/**"); isPrefixPattern {
			if requestPath == prefix || strings.HasPrefix(requestPath, prefix+"/") {
				return true
			}
			continue
		}

		if requestPath == permitted {
			return true
		}
	}
	return false
}

func rejectWithoutDetail(responseWriter http.ResponseWriter) {
	responseWriter.Header().Set(authenticateHeader, "Bearer")
	responseWriter.WriteHeader(http.StatusUnauthorized)
}

func rejectWithDetail(responseWriter http.ResponseWriter, description string) {
	header := `Bearer error="invalid_token", error_description="` + description +
		`", error_uri="` + bearerErrorDocumentation + `"`

	responseWriter.Header().Set(authenticateHeader, header)
	responseWriter.WriteHeader(http.StatusUnauthorized)
}
