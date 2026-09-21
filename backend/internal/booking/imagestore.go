package booking

import (
	"context"
	"errors"
	"fmt"
)

// ErrIsoImageNotFound reports that no managed image has the requested identifier.
var ErrIsoImageNotFound = errors.New("Selected ISO Image not found")

// ErrFavouriteNotFound reports that no saved image has the requested identifier.
var ErrFavouriteNotFound = errors.New("Favorite not found")

// IsoImage is a managed installation image an administrator published.
type IsoImage struct {
	Identifier   int64
	DisplayName  *string
	ImageURL     *string
	ChecksumURL  *string
	ChecksumType *string
	Active       *bool
}

// Favourite is an installation image somebody saved for their own use.
type Favourite struct {
	Identifier  int64
	UserID      string
	Alias       *string
	ImageURL    string
	ChecksumURL string
}

// FindIsoImage returns one managed image.
func (store *Store) FindIsoImage(queryContext context.Context, identifier int64) (IsoImage, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT id, display_name, image_url, checksum_url, checksum_type, is_active
		 FROM iso_images WHERE id = $1`, identifier)

	var image IsoImage
	if err := row.Scan(&image.Identifier, &image.DisplayName, &image.ImageURL, &image.ChecksumURL,
		&image.ChecksumType, &image.Active); err != nil {
		return IsoImage{}, ErrIsoImageNotFound
	}

	return image, nil
}

// FindFavourite returns one saved image.
func (store *Store) FindFavourite(queryContext context.Context, identifier int64) (Favourite, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT id, user_id, alias, image_url, checksum_url FROM user_iso_favorites WHERE id = $1`,
		identifier)

	var favourite Favourite
	if err := row.Scan(&favourite.Identifier, &favourite.UserID, &favourite.Alias,
		&favourite.ImageURL, &favourite.ChecksumURL); err != nil {
		return Favourite{}, ErrFavouriteNotFound
	}

	return favourite, nil
}

// FavouriteExists reports whether somebody already saved an image under this name.
func (store *Store) FavouriteExists(queryContext context.Context, userID string, alias string) (bool, error) {
	row := store.querier.QueryRow(queryContext,
		`SELECT EXISTS (SELECT 1 FROM user_iso_favorites WHERE user_id = $1 AND alias = $2)`,
		userID, alias)

	var exists bool
	if err := row.Scan(&exists); err != nil {
		return false, fmt.Errorf("looking for a saved image: %w", err)
	}

	return exists, nil
}

// AddFavourite saves an image under a name for somebody.
func (store *Store) AddFavourite(writeContext context.Context, userID string, alias string,
	imageURL string, checksumURL *string) error {

	const statement = `
		INSERT INTO user_iso_favorites (created_at, user_id, alias, image_url, checksum_url)
		VALUES (NOW(), $1, $2, $3, $4)`

	if _, err := store.querier.Exec(writeContext, statement, userID, alias, imageURL, checksumURL); err != nil {
		return fmt.Errorf("saving an image: %w", err)
	}

	return nil
}
