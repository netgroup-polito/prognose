// Package isoimage serves the endpoints under /iso-images: the operating system images an
// administrator publishes, and the addresses each person has saved as a favourite.
package isoimage

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/postgres"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// PeopleDirectory answers whether somebody may act on everybody's behalf.
type PeopleDirectory interface {
	HasGlobalAdministratorRole(callContext context.Context, userID string) bool
}

// Image is an operating system image an administrator has published.
type Image struct {
	Identifier   int64
	Name         *string
	DisplayName  *string
	ImageURL     *string
	ChecksumURL  *string
	ChecksumType *string
	Active       bool
}

// Favourite is an image address somebody has saved for their own use.
type Favourite struct {
	Identifier  int64
	UserID      *string
	Alias       *string
	ImageURL    *string
	ChecksumURL *string
	CreatedAt   *time.Time
}

// ImageResponse is one published image as the API returns it.
type ImageResponse struct {
	Identifier   int64   `json:"id"`
	Name         *string `json:"name,omitempty"`
	DisplayName  *string `json:"displayName,omitempty"`
	ImageURL     *string `json:"imageUrl,omitempty"`
	ChecksumURL  *string `json:"checksumUrl,omitempty"`
	ChecksumType *string `json:"checksumType,omitempty"`
	Active       bool    `json:"active"`
}

// FavouriteResponse is one saved favourite. The Java endpoint returns the entity itself
// rather than a dedicated payload, so the members are the entity's fields and the instant
// is written without a zone, the way Jackson writes a LocalDateTime.
type FavouriteResponse struct {
	Identifier  int64        `json:"id"`
	UserID      *string      `json:"userId,omitempty"`
	Alias       *string      `json:"alias,omitempty"`
	ImageURL    *string      `json:"imageUrl,omitempty"`
	ChecksumURL *string      `json:"checksumUrl,omitempty"`
	CreatedAt   *localMoment `json:"createdAt,omitempty"`
}

// Reader reads images and favourites from storage.
type Reader interface {
	ListActiveImages(queryContext context.Context) ([]Image, error)
	ListAllImages(queryContext context.Context) ([]Image, error)
	ListFavouritesOf(queryContext context.Context, userID string) ([]Favourite, error)
}

// Store reads images and favourites from the database.
type Store struct {
	querier postgres.Querier
}

// NewStore builds a store over a connection pool or a transaction.
func NewStore(querier postgres.Querier) *Store {
	return &Store{querier: querier}
}

const selectImages = `SELECT id, name, display_name, image_url, checksum_url, checksum_type, is_active FROM iso_images`

// ListActiveImages returns the images that are switched on, ordered by the name shown in
// the interface, as the Java query orders them.
func (store *Store) ListActiveImages(queryContext context.Context) ([]Image, error) {
	return store.listImages(queryContext, selectImages+` WHERE is_active = true ORDER BY display_name ASC`)
}

// ListAllImages returns every image, in the order the database returns them.
func (store *Store) ListAllImages(queryContext context.Context) ([]Image, error) {
	return store.listImages(queryContext, selectImages)
}

func (store *Store) listImages(queryContext context.Context, query string) ([]Image, error) {
	rows, err := store.querier.Query(queryContext, query)
	if err != nil {
		return nil, fmt.Errorf("listing images: %w", err)
	}
	defer rows.Close()

	images := make([]Image, 0)
	for rows.Next() {
		var found Image
		var active *bool

		if err := rows.Scan(&found.Identifier, &found.Name, &found.DisplayName, &found.ImageURL,
			&found.ChecksumURL, &found.ChecksumType, &active); err != nil {
			return nil, fmt.Errorf("reading an image row: %w", err)
		}

		found.Active = active != nil && *active
		images = append(images, found)
	}

	return images, rows.Err()
}

// ListFavouritesOf returns the favourites somebody has saved.
func (store *Store) ListFavouritesOf(queryContext context.Context, userID string) ([]Favourite, error) {
	rows, err := store.querier.Query(queryContext,
		`SELECT id, user_id, alias, image_url, checksum_url, created_at
		 FROM user_iso_favorites WHERE user_id = $1`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing favourites: %w", err)
	}
	defer rows.Close()

	favourites := make([]Favourite, 0)
	for rows.Next() {
		var found Favourite

		if err := rows.Scan(&found.Identifier, &found.UserID, &found.Alias, &found.ImageURL,
			&found.ChecksumURL, &found.CreatedAt); err != nil {
			return nil, fmt.Errorf("reading a favourite row: %w", err)
		}

		favourites = append(favourites, found)
	}

	return favourites, rows.Err()
}

// Feature serves the image endpoints.
type Feature struct {
	store     Reader
	changes   Transactor
	directory PeopleDirectory
	logger    *slog.Logger
}

// NewFeature builds the feature from what it reads and what it changes.
func NewFeature(store Reader, changes Transactor, directory PeopleDirectory, logger *slog.Logger) *Feature {
	return &Feature{store: store, changes: changes, directory: directory, logger: logger}
}

// Register mounts the image routes.
func (feature *Feature) Register(router web.Router) {
	router.Get("/iso-images", feature.listActiveImages)
	router.Get("/iso-images/admin", feature.listAllImages)
	router.Get("/iso-images/favorites", feature.listFavourites)
	router.Post("/iso-images", feature.saveImage)
	router.Delete("/iso-images/favorites/{id}", feature.deleteFavourite)
	router.Delete("/iso-images/{id}", feature.deleteImage)
}

// listActiveImages returns the images anybody may choose. The Java service also leaves out
// images whose address has not been filled in, so that a half-configured entry cannot be
// selected.
func (feature *Feature) listActiveImages(responseWriter http.ResponseWriter, request *http.Request) {
	images, err := feature.store.ListActiveImages(request.Context())
	if err != nil {
		feature.fail(responseWriter, err)
		return
	}

	usable := make([]ImageResponse, 0, len(images))
	for _, found := range images {
		if found.ImageURL == nil || strings.TrimSpace(*found.ImageURL) == "" {
			continue
		}
		usable = append(usable, describeImage(found))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, usable)
}

func (feature *Feature) listAllImages(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	if !feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	images, err := feature.store.ListAllImages(request.Context())
	if err != nil {
		feature.fail(responseWriter, err)
		return
	}

	responses := make([]ImageResponse, 0, len(images))
	for _, found := range images {
		responses = append(responses, describeImage(found))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

func (feature *Feature) listFavourites(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	requestedUser := request.URL.Query().Get("userId")
	if requestedUser == "" {
		web.WriteMissingParameterFailure(responseWriter, "userId", "String")
		return
	}

	if requestedUser != caller.Subject &&
		!feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	favourites, err := feature.store.ListFavouritesOf(request.Context(), requestedUser)
	if err != nil {
		feature.fail(responseWriter, err)
		return
	}

	responses := make([]FavouriteResponse, 0, len(favourites))
	for _, found := range favourites {
		responses = append(responses, DescribeFavourite(found))
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, responses)
}

func (feature *Feature) fail(responseWriter http.ResponseWriter, failure error) {
	feature.logger.Error("serving images failed", slog.String("error.message", failure.Error()))
	wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
}

func describeImage(found Image) ImageResponse {
	return ImageResponse{
		Identifier:   found.Identifier,
		Name:         found.Name,
		DisplayName:  found.DisplayName,
		ImageURL:     found.ImageURL,
		ChecksumURL:  found.ChecksumURL,
		ChecksumType: found.ChecksumType,
		Active:       found.Active,
	}
}

// DescribeFavourite renders a favourite the way the Java endpoint renders the entity.
func DescribeFavourite(found Favourite) FavouriteResponse {
	response := FavouriteResponse{
		Identifier:  found.Identifier,
		UserID:      found.UserID,
		Alias:       found.Alias,
		ImageURL:    found.ImageURL,
		ChecksumURL: found.ChecksumURL,
	}

	if found.CreatedAt != nil {
		moment := localMoment(*found.CreatedAt)
		response.CreatedAt = &moment
	}

	return response
}

// localMoment writes an instant without a zone, the way Jackson writes a LocalDateTime:
// seconds are always present, and the fraction is written only when it is not zero.
type localMoment time.Time

// MarshalJSON writes the moment as a quoted ISO-8601 local date and time.
func (moment localMoment) MarshalJSON() ([]byte, error) {
	instant := time.Time(moment)

	formatted := instant.Format("2006-01-02T15:04:05")
	if nanoseconds := instant.Nanosecond(); nanoseconds != 0 {
		fraction := strings.TrimRight(fmt.Sprintf("%09d", nanoseconds), "0")
		formatted += "." + fraction
	}

	return []byte(`"` + formatted + `"`), nil
}
