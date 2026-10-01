package webhook

import (
	"context"
	"strconv"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// Signatures answers whether a payload was signed with a webhook's own secret. The
// notification endpoint that receivers call needs the same answer as the webhook one, so
// the check lives here and is handed to whoever needs it.
type Signatures struct {
	pool postgres.Pool
}

// NewSignatures builds the checker over a connection pool.
func NewSignatures(pool postgres.Pool) *Signatures {
	return &Signatures{pool: pool}
}

// SignatureHolds reports whether the signature matches the payload under the secret of the
// webhook named. A webhook that is switched off never passes, whatever the signature says,
// and neither does one with no secret.
func (signatures *Signatures) SignatureHolds(callContext context.Context, webhookID string,
	signature string, payload string) bool {

	identifier, err := strconv.ParseInt(webhookID, 10, 64)
	if err != nil {
		return false
	}

	store := NewStore(signatures.pool)

	configuration, err := store.FindByIdentifier(callContext, identifier)
	if err != nil || !configuration.Enabled {
		return false
	}

	secret, err := store.FindSecret(callContext, identifier)
	if err != nil || secret == "" {
		return false
	}

	return SignatureMatches(payload, secret, signature)
}
