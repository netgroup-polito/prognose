package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/coreos/go-oidc/v3/oidc"
)

const decodeFailurePrefix = "An error occurred while attempting to decode the Jwt: "

var (
	errMalformedToken = errors.New("malformed token")
	errInvalidToken   = errors.New("invalid token")
)

// KeycloakVerifier checks access tokens against the realm's published signing keys. It
// mirrors the Java configuration, which points Spring at the realm's jwk-set-uri: the
// signature and the validity window are checked, while the issuer and the audience are
// not, because no issuer-uri is configured there.
type KeycloakVerifier struct {
	verifier *oidc.IDTokenVerifier
}

// NewKeycloakVerifier builds a verifier that fetches and caches the realm's signing keys.
func NewKeycloakVerifier(backgroundContext context.Context, authServerURL string, realm string) *KeycloakVerifier {
	realmURL := strings.TrimSuffix(authServerURL, "/") + "/realms/" + realm
	keySet := oidc.NewRemoteKeySet(backgroundContext, realmURL+"/protocol/openid-connect/certs")

	return &KeycloakVerifier{
		verifier: oidc.NewVerifier(realmURL, keySet, &oidc.Config{
			SkipClientIDCheck:    true,
			SkipIssuerCheck:      true,
			SupportedSigningAlgs: []string{oidc.RS256},
		}),
	}
}

// Verify returns the caller the token represents, or an error describing why it was
// rejected.
func (keycloakVerifier *KeycloakVerifier) Verify(request *http.Request, rawToken string) (Identity, error) {
	if strings.Count(rawToken, ".") != 2 {
		return Identity{}, errMalformedToken
	}

	token, err := keycloakVerifier.verifier.Verify(request.Context(), rawToken)
	if err != nil {
		return Identity{}, fmt.Errorf("%w: %w", errInvalidToken, err)
	}

	var claims struct {
		PreferredUsername string `json:"preferred_username"`
		RealmAccess       struct {
			Roles []string `json:"roles"`
		} `json:"realm_access"`
	}
	if err := token.Claims(&claims); err != nil {
		return Identity{}, fmt.Errorf("%w: %w", errMalformedToken, err)
	}

	return Identity{
		Subject:  token.Subject,
		Username: claims.PreferredUsername,
		Roles:    claims.RealmAccess.Roles,
	}, nil
}

// describeTokenFailure produces the error_description Spring puts in the
// WWW-Authenticate header, so that a rejected token reads the same from both services.
func describeTokenFailure(failure error) string {
	switch {
	case errors.Is(failure, errMalformedToken):
		return decodeFailurePrefix + "Malformed token"
	case strings.Contains(failure.Error(), "expired"):
		return decodeFailurePrefix + "Jwt expired"
	default:
		return decodeFailurePrefix + "Signed JWT rejected: Invalid signature"
	}
}
