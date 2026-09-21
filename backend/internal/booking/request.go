package booking

import (
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const (
	titleLimit           = 100
	descriptionLimit     = 500
	customParameterLimit = 1000
)

// Request is a booking as a caller sends it. Everything is a pointer, because the rules
// distinguish a member left out from one sent empty.
type Request struct {
	Title                    *string               `json:"title"`
	Description              *string               `json:"description"`
	Start                    *wire.UTCMilliseconds `json:"start"`
	End                      *wire.UTCMilliseconds `json:"end"`
	ResourceID               *int64                `json:"resourceId"`
	UserID                   *string               `json:"userId"`
	OperatingSystem          *string               `json:"operatingSystem"`
	CustomParameters         *string               `json:"customParameters"`
	OperatingSystemSelection *string               `json:"osSelectionType"`
	SelectedIsoID            *int64                `json:"selectedIsoId"`
	SelectedFavouriteID      *int64                `json:"selectedFavoriteId"`
	CustomImageURL           *string               `json:"customImageUrl"`
	CustomChecksumURL        *string               `json:"customChecksumUrl"`
	CustomChecksumType       *string               `json:"customChecksumType"`
	SaveAsFavourite          *bool                 `json:"saveAsFavorite"`
	FavouriteAlias           *string               `json:"favoriteAlias"`
}

// Validate returns the messages the Java bean validation produces for a booking, keyed by
// the member that was rejected. An empty result means the request is acceptable.
func (wanted Request) Validate() wire.ValidationFailures {
	failures := wire.ValidationFailures{}

	switch {
	case wire.IsBlank(wanted.Title):
		failures["title"] = "Title is required"
	case wire.TooLong(wanted.Title, titleLimit):
		failures["title"] = "Title cannot exceed 100 characters"
	}

	if wire.TooLong(wanted.Description, descriptionLimit) {
		failures["description"] = "Description cannot exceed 500 characters"
	}
	if wire.TooLong(wanted.CustomParameters, customParameterLimit) {
		failures["customParameters"] = "Custom parameters cannot exceed 1000 characters"
	}
	if wanted.Start == nil {
		failures["start"] = "Start date is required"
	}
	if wanted.End == nil {
		failures["end"] = "End date is required"
	}
	if wanted.ResourceID == nil {
		failures["resourceId"] = "Resource is required"
	}

	return failures
}
