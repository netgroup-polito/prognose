package webhook

import (
	"context"
	"fmt"
)

// Delivery is one attempt to reach a receiver, as it is written to the log.
type Delivery struct {
	WebhookID  int64
	ResourceID *int64
	EventType  string
	Payload    string
	StatusCode *int
	Response   string
	Succeeded  bool
}

// FindSecret returns the signing secret of a configuration.
func (store *Store) FindSecret(queryContext context.Context, identifier int64) (string, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT secret FROM webhook_configs WHERE id = $1`, identifier)

	var secret *string
	if err := row.Scan(&secret); err != nil {
		return "", ErrNotFound
	}
	if secret == nil {
		return "", nil
	}

	return *secret, nil
}

// ResourceSiteOf returns the site a resource belongs to.
func (store *Store) ResourceSiteOf(queryContext context.Context, resourceID int64) (string, error) {
	return store.siteOf(queryContext, `SELECT site_id FROM resources WHERE id = $1`, resourceID)
}

// ResourceTypeSiteOf returns the site a resource type belongs to.
func (store *Store) ResourceTypeSiteOf(queryContext context.Context, resourceTypeID int64) (string, error) {
	return store.siteOf(queryContext, `SELECT site_id FROM resource_types WHERE id = $1`, resourceTypeID)
}

func (store *Store) siteOf(queryContext context.Context, query string, identifier int64) (string, error) {
	row := store.querier.QueryRow(queryContext, query, identifier)

	var siteID *string
	if err := row.Scan(&siteID); err != nil {
		return "", ErrNotFound
	}
	if siteID == nil {
		return "", nil
	}

	return *siteID, nil
}

// Add writes a new configuration and returns it with the identifier the database assigned.
func (store *Store) Add(writeContext context.Context, wanted Configuration, secret string) (Configuration, error) {
	const statement = `
		INSERT INTO webhook_configs (created_at, updated_at, name, url, event_type, enabled,
		                             resource_id, resource_type_id, secret, site_id,
		                             include_sub_resources, max_retries, retry_delay_seconds)
		VALUES (NOW(), NOW(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id`

	row := store.querier.QueryRow(writeContext, statement, wanted.Name, wanted.URL,
		wanted.EventType, wanted.Enabled, wanted.ResourceID, wanted.ResourceTypeID, secret,
		wanted.SiteID, wanted.IncludeSubResources, wanted.MaximumRetries, wanted.RetryDelaySeconds)

	if err := row.Scan(&wanted.Identifier); err != nil {
		return Configuration{}, fmt.Errorf("writing a webhook configuration: %w", err)
	}

	return wanted, nil
}

// Replace writes a changed configuration back, leaving the secret alone.
func (store *Store) Replace(writeContext context.Context, changed Configuration) error {
	const statement = `
		UPDATE webhook_configs
		SET updated_at = NOW(), name = $2, url = $3, event_type = $4, enabled = $5,
		    resource_id = $6, resource_type_id = $7, site_id = $8,
		    include_sub_resources = $9, max_retries = $10, retry_delay_seconds = $11
		WHERE id = $1`

	_, err := store.querier.Exec(writeContext, statement, changed.Identifier, changed.Name,
		changed.URL, changed.EventType, changed.Enabled, changed.ResourceID,
		changed.ResourceTypeID, changed.SiteID, changed.IncludeSubResources,
		changed.MaximumRetries, changed.RetryDelaySeconds)
	if err != nil {
		return fmt.Errorf("updating a webhook configuration: %w", err)
	}

	return nil
}

// Remove deletes a configuration and the log entries that belong to it.
func (store *Store) Remove(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM webhook_logs WHERE webhook_id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting the logs of a webhook: %w", err)
	}

	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM webhook_configs WHERE id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting a webhook configuration: %w", err)
	}

	return nil
}

// RecordDelivery writes one attempt to the log.
func (store *Store) RecordDelivery(writeContext context.Context, delivery Delivery) error {
	const statement = `
		INSERT INTO webhook_logs (created_at, updated_at, webhook_id, resource_id, event_type,
		                          payload, status_code, response, success, retry_count)
		VALUES (NOW(), NOW(), $1, $2, $3, $4, $5, $6, $7, 0)`

	_, err := store.querier.Exec(writeContext, statement, delivery.WebhookID, delivery.ResourceID,
		delivery.EventType, delivery.Payload, delivery.StatusCode, delivery.Response,
		delivery.Succeeded)
	if err != nil {
		return fmt.Errorf("recording a webhook delivery: %w", err)
	}

	return nil
}

// AddReportedDelivery records a delivery a receiver reported and returns it as the API
// shows it, with the webhook and the resource attached the way the stored entity carries
// them.
func (store *Store) AddReportedDelivery(writeContext context.Context, delivery Delivery,
	retryCount int) (LogResponse, error) {

	const statement = `
		INSERT INTO webhook_logs (created_at, updated_at, webhook_id, resource_id, event_type,
		                          payload, status_code, response, success, retry_count)
		VALUES (NOW(), NOW(), $1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id`

	row := store.querier.QueryRow(writeContext, statement, delivery.WebhookID, delivery.ResourceID,
		delivery.EventType, delivery.Payload, delivery.StatusCode, delivery.Response,
		delivery.Succeeded, retryCount)

	var identifier int64
	if err := row.Scan(&identifier); err != nil {
		return LogResponse{}, fmt.Errorf("recording a reported delivery: %w", err)
	}

	stored, err := store.FindLog(writeContext, identifier)
	if err != nil {
		return LogResponse{}, err
	}

	return describeLog(stored), nil
}
