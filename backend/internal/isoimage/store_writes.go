package isoimage

import (
	"context"
	"errors"
	"fmt"
)

// ErrImageNotFound reports that no published image has the requested identifier or name.
var ErrImageNotFound = errors.New("iso image not found")

// ErrFavouriteNotFound reports that no saved image has the requested identifier.
var ErrFavouriteNotFound = errors.New("favourite not found")

// FindImageByName returns the published image with this internal name.
func (store *Store) FindImageByName(queryContext context.Context, name string) (Image, error) {
	return store.findImage(queryContext, selectImages+` WHERE name = $1`, name)
}

// FindImageByIdentifier returns one published image.
func (store *Store) FindImageByIdentifier(queryContext context.Context, identifier int64) (Image, error) {
	return store.findImage(queryContext, selectImages+` WHERE id = $1`, identifier)
}

func (store *Store) findImage(queryContext context.Context, query string, argument any) (Image, error) {
	row := store.querier.QueryRow(queryContext, query, argument)

	var found Image
	if err := row.Scan(&found.Identifier, &found.Name, &found.DisplayName, &found.ImageURL,
		&found.ChecksumURL, &found.ChecksumType, &found.Active); err != nil {
		return Image{}, ErrImageNotFound
	}

	return found, nil
}

// AddImage writes a new published image and returns it as stored.
func (store *Store) AddImage(writeContext context.Context, wanted Image) (Image, error) {
	const statement = `
		INSERT INTO iso_images (name, display_name, image_url, checksum_url, checksum_type, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`

	row := store.querier.QueryRow(writeContext, statement, wanted.Name, wanted.DisplayName,
		wanted.ImageURL, wanted.ChecksumURL, wanted.ChecksumType, wanted.Active)

	if err := row.Scan(&wanted.Identifier); err != nil {
		return Image{}, fmt.Errorf("writing a published image: %w", err)
	}

	return wanted, nil
}

// ReplaceImage writes a changed published image back.
func (store *Store) ReplaceImage(writeContext context.Context, changed Image) error {
	const statement = `
		UPDATE iso_images
		SET name = $2, display_name = $3, image_url = $4, checksum_url = $5,
		    checksum_type = $6, is_active = $7
		WHERE id = $1`

	_, err := store.querier.Exec(writeContext, statement, changed.Identifier, changed.Name,
		changed.DisplayName, changed.ImageURL, changed.ChecksumURL, changed.ChecksumType,
		changed.Active)
	if err != nil {
		return fmt.Errorf("updating a published image: %w", err)
	}

	return nil
}

// RemoveImage deletes a published image and reports whether there was one to delete.
func (store *Store) RemoveImage(writeContext context.Context, identifier int64) (bool, error) {
	outcome, err := store.querier.Exec(writeContext,
		`DELETE FROM iso_images WHERE id = $1`, identifier)
	if err != nil {
		return false, fmt.Errorf("deleting a published image: %w", err)
	}

	return outcome.RowsAffected() > 0, nil
}

// FindFavourite returns one saved image.
func (store *Store) FindFavourite(queryContext context.Context, identifier int64) (Favourite, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT id, user_id, alias, image_url, checksum_url, created_at
		 FROM user_iso_favorites WHERE id = $1`, identifier)

	var found Favourite
	if err := row.Scan(&found.Identifier, &found.UserID, &found.Alias, &found.ImageURL,
		&found.ChecksumURL, &found.CreatedAt); err != nil {
		return Favourite{}, ErrFavouriteNotFound
	}

	return found, nil
}

// RemoveFavourite deletes a saved image.
func (store *Store) RemoveFavourite(writeContext context.Context, identifier int64) error {
	if _, err := store.querier.Exec(writeContext,
		`DELETE FROM user_iso_favorites WHERE id = $1`, identifier); err != nil {
		return fmt.Errorf("deleting a saved image: %w", err)
	}

	return nil
}
