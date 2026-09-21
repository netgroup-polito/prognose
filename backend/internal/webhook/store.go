package webhook

import (
	"context"
	"errors"
	"fmt"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// ErrNotFound reports that no webhook configuration has the requested identifier.
var ErrNotFound = errors.New("webhook not found")

// Configuration says where the service sends notifications, and for what.
type Configuration struct {
	Identifier          int64
	Name                *string
	URL                 *string
	EventType           *string
	Enabled             bool
	ResourceID          *int64
	ResourceName        *string
	ResourceTypeID      *int64
	ResourceTypeName    *string
	SiteID              *string
	IncludeSubResources bool
	MaximumRetries      int
	RetryDelaySeconds   int
}

// Store reads webhook configurations from the database.
type Store struct {
	querier postgres.Querier
}

// NewStore builds a store over a connection pool or a transaction.
func NewStore(querier postgres.Querier) *Store {
	return &Store{querier: querier}
}

const selectConfigurations = `
	SELECT id, name, url, event_type, enabled, resource_id, resource_type_id, site_id,
	       include_sub_resources, max_retries, retry_delay_seconds
	FROM webhook_configs`

// ListAll returns every configuration.
func (store *Store) ListAll(queryContext context.Context) ([]Configuration, error) {
	return store.list(queryContext, selectConfigurations)
}

// ListBySites returns the configurations of the given sites. The Java service asks for one
// site at a time and joins the answers, so the order follows the order of the sites.
func (store *Store) ListBySites(queryContext context.Context, siteIDs []string) ([]Configuration, error) {
	gathered := make([]Configuration, 0)

	for _, siteID := range siteIDs {
		found, err := store.list(queryContext, selectConfigurations+` WHERE site_id = $1`, siteID)
		if err != nil {
			return nil, err
		}
		gathered = append(gathered, found...)
	}

	return gathered, nil
}

// FindByIdentifier returns one configuration, or ErrNotFound.
func (store *Store) FindByIdentifier(queryContext context.Context, identifier int64) (Configuration, error) {
	found, err := store.list(queryContext, selectConfigurations+` WHERE id = $1`, identifier)
	if err != nil {
		return Configuration{}, err
	}
	if len(found) == 0 {
		return Configuration{}, ErrNotFound
	}

	return found[0], nil
}

func (store *Store) list(queryContext context.Context, query string, arguments ...any) ([]Configuration, error) {
	rows, err := store.querier.Query(queryContext, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("listing webhooks: %w", err)
	}
	defer rows.Close()

	configurations := make([]Configuration, 0)
	for rows.Next() {
		var found Configuration

		if err := rows.Scan(&found.Identifier, &found.Name, &found.URL, &found.EventType,
			&found.Enabled, &found.ResourceID, &found.ResourceTypeID, &found.SiteID,
			&found.IncludeSubResources, &found.MaximumRetries, &found.RetryDelaySeconds); err != nil {
			return nil, fmt.Errorf("reading a webhook row: %w", err)
		}

		configurations = append(configurations, found)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return configurations, store.attachNames(queryContext, configurations)
}

// attachNames fills in the names of the resource and the resource type each configuration
// points at, the way Hibernate loads those relations after the driving query.
func (store *Store) attachNames(queryContext context.Context, configurations []Configuration) error {
	for index := range configurations {
		if identifier := configurations[index].ResourceID; identifier != nil {
			name, err := store.nameOf(queryContext, `SELECT name FROM resources WHERE id = $1`, *identifier)
			if err != nil {
				return err
			}
			configurations[index].ResourceName = name
		}

		if identifier := configurations[index].ResourceTypeID; identifier != nil {
			name, err := store.nameOf(queryContext, `SELECT name FROM resource_types WHERE id = $1`, *identifier)
			if err != nil {
				return err
			}
			configurations[index].ResourceTypeName = name
		}
	}

	return nil
}

func (store *Store) nameOf(queryContext context.Context, query string, identifier int64) (*string, error) {
	var name *string

	if err := store.querier.QueryRow(queryContext, query, identifier).Scan(&name); err != nil {
		return nil, nil
	}

	return name, nil
}
