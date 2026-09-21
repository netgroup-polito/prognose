package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// ErrKeyNotFound reports that no saved key has the requested identifier.
var ErrKeyNotFound = errors.New("ssh key not found")

// Key is one public key somebody has saved for connecting to their bookings.
type Key struct {
	Identifier int64
	Label      *string
	PublicKey  *string
}

// KeyResponse is one saved key as the API returns it.
type KeyResponse struct {
	Identifier int64   `json:"id"`
	Label      *string `json:"label,omitempty"`
	PublicKey  *string `json:"sshPublicKey,omitempty"`
}

// KeyStore reads saved keys from the database.
type KeyStore struct {
	querier postgres.Querier
}

// NewKeyStore builds a store over a connection pool or a transaction.
func NewKeyStore(querier postgres.Querier) *KeyStore {
	return &KeyStore{querier: querier}
}

// ListKeysOf returns the keys somebody has saved.
func (store *KeyStore) ListKeysOf(queryContext context.Context, userID string) ([]Key, error) {
	rows, err := store.querier.Query(queryContext,
		`SELECT id, label, ssh_key FROM ssh_keys WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing keys: %w", err)
	}
	defer rows.Close()

	keys := make([]Key, 0)
	for rows.Next() {
		var key Key

		if err := rows.Scan(&key.Identifier, &key.Label, &key.PublicKey); err != nil {
			return nil, fmt.Errorf("reading a key row: %w", err)
		}

		keys = append(keys, key)
	}

	return keys, rows.Err()
}

func describeKey(key Key) KeyResponse {
	return KeyResponse{Identifier: key.Identifier, Label: key.Label, PublicKey: key.PublicKey}
}

// FindKey returns one saved key, whoever it belongs to.
func (store *KeyStore) FindKey(queryContext context.Context, identifier int64) (Key, string, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT id, label, ssh_key, user_id FROM ssh_keys WHERE id = $1`, identifier)

	var key Key
	var ownerID string
	if err := row.Scan(&key.Identifier, &key.Label, &key.PublicKey, &ownerID); err != nil {
		return Key{}, "", ErrKeyNotFound
	}

	return key, ownerID, nil
}

// FindKeyByLabel returns the key somebody saved under a label.
func (store *KeyStore) FindKeyByLabel(queryContext context.Context, userID string, label string) (Key, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT id, label, ssh_key FROM ssh_keys WHERE user_id = $1 AND label = $2`, userID, label)

	var key Key
	if err := row.Scan(&key.Identifier, &key.Label, &key.PublicKey); err != nil {
		return Key{}, ErrKeyNotFound
	}

	return key, nil
}

// AddKey saves a new key and returns it as stored.
func (store *KeyStore) AddKey(writeContext context.Context, userID string, label string,
	publicKey string, savedBy string) (Key, error) {

	// The identifier comes from ssh_keys_seq. The column has no default: Hibernate maps it
	// with a bare @GeneratedValue, which allocates from that sequence in blocks held in the
	// Java process's memory. Taking one value at a time is correct and safe here, and it is
	// why the two services hand out different identifiers for the same key — the parity
	// validator pairs them rather than expecting them to match.
	const statement = `
		INSERT INTO ssh_keys (id, user_id, label, ssh_key, created_at, updated_at, created_by, updated_by)
		VALUES (nextval('ssh_keys_seq'), $1, $2, $3, NOW(), NOW(), $4, $4)
		RETURNING id, label, ssh_key`

	row := store.querier.QueryRow(writeContext, statement, userID, label, publicKey, savedBy)

	var key Key
	if err := row.Scan(&key.Identifier, &key.Label, &key.PublicKey); err != nil {
		return Key{}, fmt.Errorf("saving a key: %w", err)
	}

	return key, nil
}

// ReplaceKey writes a changed key back and returns it as stored.
func (store *KeyStore) ReplaceKey(writeContext context.Context, identifier int64, label string,
	publicKey string, changedBy string) (Key, error) {

	const statement = `
		UPDATE ssh_keys
		SET label = $2, ssh_key = $3, updated_at = NOW(), updated_by = $4
		WHERE id = $1
		RETURNING id, label, ssh_key`

	row := store.querier.QueryRow(writeContext, statement, identifier, label, publicKey, changedBy)

	var key Key
	if err := row.Scan(&key.Identifier, &key.Label, &key.PublicKey); err != nil {
		return Key{}, fmt.Errorf("updating a key: %w", err)
	}

	return key, nil
}

// RemoveKey deletes one of somebody's saved keys and reports whether there was one.
func (store *KeyStore) RemoveKey(writeContext context.Context, identifier int64, userID string) (bool, error) {
	outcome, err := store.querier.Exec(writeContext,
		`DELETE FROM ssh_keys WHERE id = $1 AND user_id = $2`, identifier, userID)
	if err != nil {
		return false, fmt.Errorf("deleting a key: %w", err)
	}

	return outcome.RowsAffected() > 0, nil
}
