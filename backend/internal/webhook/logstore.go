package webhook

import (
	"context"
	"fmt"
	"strings"
)

const selectLogs = `
	SELECT log.id, log.created_at, log.updated_at, log.event_type, log.payload, log.status_code,
	       log.response, log.success, log.retry_count, log.next_retry_at,
	       configuration.id, configuration.created_at, configuration.updated_at, configuration.name,
	       configuration.url, configuration.event_type, configuration.secret, configuration.enabled,
	       configuration.site_id, configuration.include_sub_resources, configuration.max_retries,
	       configuration.retry_delay_seconds, configuration.resource_id,
	       resource.id, resource.created_at, resource.updated_at, resource.name, resource.specs,
	       resource.location, resource.status, resource.site_id, resource.type_id
	FROM webhook_logs log
	LEFT JOIN webhook_configs configuration ON configuration.id = log.webhook_id
	LEFT JOIN resources resource ON resource.id = log.resource_id`

// LogsOfWebhook returns one page of a webhook's logs, newest first, and how many there are.
func (store *Store) LogsOfWebhook(queryContext context.Context, webhookID int64, success *bool,
	page int, size int) ([]Log, int64, error) {

	where := ` WHERE log.webhook_id = $1`
	arguments := []any{webhookID}

	if success != nil {
		where += ` AND log.success = $2`
		arguments = append(arguments, *success)
	}

	return store.pageOfLogs(queryContext, where, arguments, page, size)
}

// FindLog returns one log entry, with the webhook and the resource attached to it the way
// the stored entity carries them.
func (store *Store) FindLog(queryContext context.Context, identifier int64) (Log, error) {
	found, _, err := store.pageOfLogs(queryContext, ` WHERE log.id = $1`, []any{identifier}, 0, 1)
	if err != nil {
		return Log{}, err
	}
	if len(found) == 0 {
		return Log{}, ErrNotFound
	}

	return found[0], nil
}

// AccessibleLogs returns one page of the logs of the given webhooks, or of every webhook
// when the caller may see them all.
func (store *Store) AccessibleLogs(queryContext context.Context, webhookIDs []int64, everything bool,
	success *bool, query string, page int, size int) ([]Log, int64, error) {

	var conditions []string
	var arguments []any

	if !everything {
		arguments = append(arguments, webhookIDs)
		conditions = append(conditions, fmt.Sprintf("log.webhook_id = ANY($%d)", len(arguments)))
	}

	if success != nil {
		arguments = append(arguments, *success)
		conditions = append(conditions, fmt.Sprintf("log.success = $%d", len(arguments)))
	}

	// The column searched depends on the combination of filters: with a success filter the
	// Java repository searches the response, and without one it searches the payload.
	if query != "" {
		arguments = append(arguments, "%"+query+"%")
		column := "log.payload"
		if success != nil && everything {
			column = "log.response"
		}
		conditions = append(conditions, fmt.Sprintf("lower(%s) LIKE lower($%d)", column, len(arguments)))
	}

	where := ""
	if len(conditions) > 0 {
		where = " WHERE " + strings.Join(conditions, " AND ")
	}

	return store.pageOfLogs(queryContext, where, arguments, page, size)
}

func (store *Store) pageOfLogs(queryContext context.Context, where string, arguments []any,
	page int, size int) ([]Log, int64, error) {

	var total int64
	countRow := store.querier.QueryRow(queryContext,
		`SELECT count(*) FROM webhook_logs log`+where, arguments...)
	if err := countRow.Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("counting webhook logs: %w", err)
	}

	paged := fmt.Sprintf("%s%s ORDER BY log.created_at DESC LIMIT $%d OFFSET $%d",
		selectLogs, where, len(arguments)+1, len(arguments)+2)
	arguments = append(arguments, size, page*size)

	rows, err := store.querier.Query(queryContext, paged, arguments...)
	if err != nil {
		return nil, 0, fmt.Errorf("listing webhook logs: %w", err)
	}
	defer rows.Close()

	logs := make([]Log, 0)
	typeIdentifiers := map[int64]bool{}

	for rows.Next() {
		var found Log
		var configuration LoggedConfiguration
		var configurationIdentifier *int64
		var configurationResourceID *int64
		var resource LoggedResource
		var resourceIdentifier *int64
		var resourceTypeID *int64

		if err := rows.Scan(&found.Identifier, &found.CreatedAt, &found.UpdatedAt, &found.EventType,
			&found.Payload, &found.StatusCode, &found.Response, &found.Success, &found.RetryCount,
			&found.NextRetryAt,
			&configurationIdentifier, &configuration.CreatedAt, &configuration.UpdatedAt,
			&configuration.Name, &configuration.URL, &configuration.EventType, &configuration.Secret,
			&configuration.Enabled, &configuration.SiteID, &configuration.IncludeSubResources,
			&configuration.MaximumRetries, &configuration.RetryDelaySeconds, &configurationResourceID,
			&resourceIdentifier, &resource.CreatedAt, &resource.UpdatedAt, &resource.Name,
			&resource.Specifications, &resource.Location, &resource.Status, &resource.SiteID,
			&resourceTypeID); err != nil {
			return nil, 0, fmt.Errorf("reading a webhook log row: %w", err)
		}

		if resourceIdentifier != nil {
			resource.Identifier = *resourceIdentifier
			if resourceTypeID != nil {
				resource.Type = &LoggedResourceType{Identifier: *resourceTypeID}
				typeIdentifiers[*resourceTypeID] = true
			}
			found.Resource = &resource
		}

		if configurationIdentifier != nil {
			configuration.Identifier = *configurationIdentifier
			configuration.Resource = found.Resource
			found.Configuration = &configuration
		}

		logs = append(logs, found)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	if err := store.attachResourceTypes(queryContext, logs, typeIdentifiers); err != nil {
		return nil, 0, err
	}

	return logs, total, nil
}

func (store *Store) attachResourceTypes(queryContext context.Context, logs []Log,
	typeIdentifiers map[int64]bool) error {

	if len(typeIdentifiers) == 0 {
		return nil
	}

	wanted := make([]int64, 0, len(typeIdentifiers))
	for identifier := range typeIdentifiers {
		wanted = append(wanted, identifier)
	}

	rows, err := store.querier.Query(queryContext,
		`SELECT id, created_at, updated_at, name, color, custom_parameters, site_id
		 FROM resource_types WHERE id = ANY($1)`, wanted)
	if err != nil {
		return fmt.Errorf("reading the types of logged resources: %w", err)
	}
	defer rows.Close()

	knownTypes := map[int64]LoggedResourceType{}
	for rows.Next() {
		var found LoggedResourceType

		if err := rows.Scan(&found.Identifier, &found.CreatedAt, &found.UpdatedAt, &found.Name,
			&found.Colour, &found.CustomParameters, &found.SiteID); err != nil {
			return fmt.Errorf("reading a resource type row: %w", err)
		}
		knownTypes[found.Identifier] = found
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, found := range logs {
		if found.Resource != nil && found.Resource.Type != nil {
			if complete, known := knownTypes[found.Resource.Type.Identifier]; known {
				*found.Resource.Type = complete
			}
		}
	}

	return nil
}
