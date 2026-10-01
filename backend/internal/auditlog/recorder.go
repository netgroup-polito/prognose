package auditlog

import (
	"context"
	"fmt"
	"time"
)

// Action names what happened to the entity. The database constrains the column to these
// three values.
type Action string

// The actions the audit log accepts.
const (
	ActionCreate Action = "CREATE"
	ActionUpdate Action = "UPDATE"
	ActionDelete Action = "DELETE"
)

// Kind separates what an ordinary person did from what an administrator did.
type Kind string

// The kinds the audit log accepts.
const (
	KindUser          Kind = "USER"
	KindAdministrator Kind = "ADMIN"
)

// RecordedAction is one action to write to the audit log.
type RecordedAction struct {
	Kind       Kind
	Action     Action
	EntityType string
	EntityID   string
	Details    string
	SiteName   string
}

// Record writes one entry to the audit log.
//
// The username is deliberately left empty. The Java service fills it from the request's
// thread-local security context inside an @Async method, where that context is gone, so
// every row it has ever written has a null username. Reproducing the empty column keeps
// the audit pages identical. The fix is to take the caller from the request before the
// write, rather than from a context the write no longer has.
func (store *Store) Record(writeContext context.Context, action RecordedAction) error {
	const statement = `
		INSERT INTO audit_logs (timestamp, log_type, entity_type, action, details, username, site_name, entity_id, severity)
		VALUES ($1, $2, $3, $4, $5, NULL, $6, $7, 'INFO')`

	_, err := store.querier.Exec(writeContext, statement, time.Now(), string(action.Kind),
		action.EntityType, string(action.Action), action.Details, action.SiteName,
		textOrNull(action.EntityID))
	if err != nil {
		return fmt.Errorf("recording an audit log entry: %w", err)
	}

	return nil
}

// textOrNull keeps an empty entity identifier out of the column. The Java service records
// a null there when the action names no single entity, as marking every notification as
// read does, and an empty string would not compare equal to it.
func textOrNull(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
