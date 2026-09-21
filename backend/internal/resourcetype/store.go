package resourcetype

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
)

// ErrNotFound reports that no resource type has the requested identifier.
var ErrNotFound = errors.New("resource type not found")

// ResourceType is a kind of bookable thing, such as a server or a switch port. It belongs
// to one site.
type ResourceType struct {
	Identifier       int64
	Name             *string
	Colour           *string
	SiteID           *string
	CustomParameters *string
}

// Store reads resource types from the database.
type Store struct {
	querier postgres.Querier
}

// NewStore builds a store over a connection pool or a transaction.
func NewStore(querier postgres.Querier) *Store {
	return &Store{querier: querier}
}

const selectColumns = `SELECT id, name, color, site_id, custom_parameters FROM resource_types`

// ListAll returns every resource type, in the order the database returns them. The Java
// service sorts nowhere, so neither does this.
func (store *Store) ListAll(queryContext context.Context) ([]ResourceType, error) {
	return store.list(queryContext, selectColumns)
}

// ListBySite returns the resource types of one site.
func (store *Store) ListBySite(queryContext context.Context, siteID string) ([]ResourceType, error) {
	return store.list(queryContext, selectColumns+` WHERE site_id = $1`, siteID)
}

// ListBySites returns the resource types of several sites. With no sites it returns
// nothing, as the Java query does for an empty collection.
func (store *Store) ListBySites(queryContext context.Context, siteIDs []string) ([]ResourceType, error) {
	if len(siteIDs) == 0 {
		return nil, nil
	}

	return store.list(queryContext, selectColumns+` WHERE site_id = ANY($1)`, siteIDs)
}

// FindByIdentifier returns one resource type, or ErrNotFound.
func (store *Store) FindByIdentifier(queryContext context.Context, identifier int64) (ResourceType, error) {
	rows, err := store.querier.Query(queryContext, selectColumns+` WHERE id = $1`, identifier)
	if err != nil {
		return ResourceType{}, fmt.Errorf("reading resource type %d: %w", identifier, err)
	}
	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return ResourceType{}, fmt.Errorf("reading resource type %d: %w", identifier, err)
		}
		return ResourceType{}, ErrNotFound
	}

	resourceType, err := scanResourceType(rows)
	if err != nil {
		return ResourceType{}, err
	}

	return resourceType, rows.Err()
}

func (store *Store) list(queryContext context.Context, query string, arguments ...any) ([]ResourceType, error) {
	rows, err := store.querier.Query(queryContext, query, arguments...)
	if err != nil {
		return nil, fmt.Errorf("listing resource types: %w", err)
	}
	defer rows.Close()

	resourceTypes := make([]ResourceType, 0)
	for rows.Next() {
		resourceType, err := scanResourceType(rows)
		if err != nil {
			return nil, err
		}
		resourceTypes = append(resourceTypes, resourceType)
	}

	return resourceTypes, rows.Err()
}

func scanResourceType(rows pgx.Rows) (ResourceType, error) {
	var resourceType ResourceType

	if err := rows.Scan(&resourceType.Identifier, &resourceType.Name, &resourceType.Colour,
		&resourceType.SiteID, &resourceType.CustomParameters); err != nil {
		return ResourceType{}, fmt.Errorf("reading a resource type row: %w", err)
	}

	return resourceType, nil
}

// Add writes a new resource type and returns it with the identifier the database assigned.
func (store *Store) Add(writeContext context.Context, wanted ResourceType) (ResourceType, error) {
	const statement = `
		INSERT INTO resource_types (created_at, updated_at, name, color, site_id, custom_parameters)
		VALUES (NOW(), NOW(), $1, $2, $3, $4)
		RETURNING id`

	row := store.querier.QueryRow(writeContext, statement, wanted.Name, wanted.Colour,
		wanted.SiteID, wanted.CustomParameters)

	if err := row.Scan(&wanted.Identifier); err != nil {
		return ResourceType{}, fmt.Errorf("writing a resource type: %w", err)
	}

	return wanted, nil
}

// Replace writes a changed resource type back. The site is left alone, because the Java
// service copies only the name, the colour and the custom parameters onto the stored row.
func (store *Store) Replace(writeContext context.Context, changed ResourceType) error {
	const statement = `
		UPDATE resource_types
		SET updated_at = NOW(), name = $2, color = $3, custom_parameters = $4
		WHERE id = $1`

	_, err := store.querier.Exec(writeContext, statement, changed.Identifier, changed.Name,
		changed.Colour, changed.CustomParameters)
	if err != nil {
		return fmt.Errorf("updating a resource type: %w", err)
	}

	return nil
}

// Remove deletes a resource type.
func (store *Store) Remove(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM resource_types WHERE id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting a resource type: %w", err)
	}

	return nil
}

// IsInUse reports whether any resource is of this type.
func (store *Store) IsInUse(queryContext context.Context, identifier int64) (bool, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT EXISTS (SELECT 1 FROM resources WHERE type_id = $1)`, identifier)

	var inUse bool
	if err := row.Scan(&inUse); err != nil {
		return false, fmt.Errorf("looking for resources of a type: %w", err)
	}

	return inUse, nil
}
