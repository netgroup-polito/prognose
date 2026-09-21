package booking

import (
	"context"
	"errors"
	"net/url"
	"strings"
)

const customImageRoleName = "custom-iso-uploader"

const defaultChecksumType = "sha256"

// errUnsupportedRequest is a request the service refuses because of what it says, not
// because of who asked. Java raises IllegalArgumentException for these, which no handler
// catches, so they surface as 500 responses; see RECORDED-BEHAVIOUR.md.
type errUnsupportedRequest struct {
	reason string
}

func (failure errUnsupportedRequest) Error() string {
	return failure.reason
}

// resolveProvisioning works out which installation image a booking should use. The request
// names one of three ways to choose it, and each of them fills the same four members.
func (feature *Feature) resolveProvisioning(requestContext context.Context, workspace Changing,
	wanted Request, userID string, existing Provisioning) (Provisioning, error) {

	if wanted.OperatingSystemSelection == nil {
		if wanted.OperatingSystem != nil {
			existing.OperatingSystem = wanted.OperatingSystem
		}
		return existing, nil
	}

	switch *wanted.OperatingSystemSelection {
	case "STANDARD":
		return feature.provisionFromManagedImage(requestContext, workspace, wanted, existing)
	case "FAVORITE":
		return feature.provisionFromSavedImage(requestContext, workspace, wanted, userID, existing)
	case "CUSTOM":
		return feature.provisionFromCustomURL(requestContext, workspace, wanted, userID, existing)
	default:
		return Provisioning{}, errUnsupportedRequest{
			reason: "Unknown OS Selection Type: " + *wanted.OperatingSystemSelection}
	}
}

func (feature *Feature) provisionFromManagedImage(requestContext context.Context, workspace Changing,
	wanted Request, provisioning Provisioning) (Provisioning, error) {

	if wanted.SelectedIsoID == nil {
		return Provisioning{}, errUnsupportedRequest{
			reason: "Selected ISO ID is mandatory for STANDARD type"}
	}

	image, err := workspace.Bookings.FindIsoImage(requestContext, *wanted.SelectedIsoID)
	if err != nil {
		return Provisioning{}, err
	}

	if image.Active == nil || !*image.Active {
		return Provisioning{}, errRefused{reason: "Selected ISO is not active"}
	}
	if image.ImageURL == nil || strings.TrimSpace(*image.ImageURL) == "" {
		return Provisioning{}, errRefused{reason: "Selected ISO has no URL configured"}
	}

	provisioning.ImageURL = image.ImageURL
	provisioning.ChecksumURL = image.ChecksumURL
	provisioning.ChecksumType = image.ChecksumType
	provisioning.OperatingSystem = image.DisplayName

	return provisioning, nil
}

func (feature *Feature) provisionFromSavedImage(requestContext context.Context, workspace Changing,
	wanted Request, userID string, provisioning Provisioning) (Provisioning, error) {

	if wanted.SelectedFavouriteID == nil {
		return Provisioning{}, errUnsupportedRequest{
			reason: "Selected Favorite ID is mandatory for FAVORITE type"}
	}

	favourite, err := workspace.Bookings.FindFavourite(requestContext, *wanted.SelectedFavouriteID)
	if err != nil {
		return Provisioning{}, err
	}

	if favourite.UserID != userID {
		return Provisioning{}, errDenied{
			reason: "You cannot use a favorite that belongs to another user"}
	}

	checksumType := defaultChecksumType
	provisioning.ImageURL = &favourite.ImageURL
	provisioning.ChecksumURL = &favourite.ChecksumURL
	provisioning.ChecksumType = &checksumType
	provisioning.OperatingSystem = favourite.Alias

	return provisioning, nil
}

func (feature *Feature) provisionFromCustomURL(requestContext context.Context, workspace Changing,
	wanted Request, userID string, provisioning Provisioning) (Provisioning, error) {

	if !isValidURLSyntax(wanted.CustomImageURL) {
		return Provisioning{}, errUnsupportedRequest{reason: "Invalid Custom Image URL format"}
	}
	if wanted.CustomChecksumURL != nil && strings.TrimSpace(*wanted.CustomChecksumURL) != "" &&
		!isValidURLSyntax(wanted.CustomChecksumURL) {
		return Provisioning{}, errUnsupportedRequest{reason: "Invalid Custom Checksum URL format"}
	}

	isGlobalAdministrator := feature.directory.HasGlobalAdministratorRole(requestContext, userID)
	mayUseCustomImages := feature.directory.HasRole(requestContext, userID, customImageRoleName)

	if !isGlobalAdministrator && !mayUseCustomImages {
		return Provisioning{}, errDenied{
			reason: "You do not have permission to use Custom Image URLs. Required role: " + customImageRoleName}
	}

	checksumType := defaultChecksumType
	if wanted.CustomChecksumType != nil {
		checksumType = *wanted.CustomChecksumType
	}

	label := "Custom: User defined"
	if wanted.FavouriteAlias != nil {
		label = "Custom: " + *wanted.FavouriteAlias
	}

	provisioning.ImageURL = wanted.CustomImageURL
	provisioning.ChecksumURL = wanted.CustomChecksumURL
	provisioning.ChecksumType = &checksumType
	provisioning.OperatingSystem = &label

	if wanted.SaveAsFavourite != nil && *wanted.SaveAsFavourite &&
		wanted.FavouriteAlias != nil && strings.TrimSpace(*wanted.FavouriteAlias) != "" {

		if err := feature.saveFavourite(requestContext, workspace, userID, *wanted.FavouriteAlias,
			*wanted.CustomImageURL, wanted.CustomChecksumURL); err != nil {
			return Provisioning{}, err
		}
	}

	return provisioning, nil
}

func (feature *Feature) saveFavourite(requestContext context.Context, workspace Changing,
	userID string, alias string, imageURL string, checksumURL *string) error {

	alreadySaved, err := workspace.Bookings.FavouriteExists(requestContext, userID, alias)
	if err != nil {
		return err
	}
	if alreadySaved {
		return nil
	}

	return workspace.Bookings.AddFavourite(requestContext, userID, alias, imageURL, checksumURL)
}

// isValidURLSyntax accepts what the Java validator accepts: a non-blank address that begins
// with http:// or https:// and parses as a URI.
func isValidURLSyntax(address *string) bool {
	if address == nil || strings.TrimSpace(*address) == "" {
		return false
	}

	lowered := strings.ToLower(*address)
	if !strings.HasPrefix(lowered, "http://") && !strings.HasPrefix(lowered, "https://") {
		return false
	}

	_, err := url.Parse(*address)
	return err == nil
}

// errRefused is a request the service refuses because of the state of something it reads.
type errRefused struct {
	reason string
}

func (failure errRefused) Error() string {
	return failure.reason
}

// errDenied is a request the caller is not allowed to make.
type errDenied struct {
	reason string
}

func (failure errDenied) Error() string {
	return failure.reason
}

func reasonOf(failure error) string {
	var refused errRefused
	var denied errDenied
	var unsupported errUnsupportedRequest

	switch {
	case errors.As(failure, &refused):
		return refused.reason
	case errors.As(failure, &denied):
		return denied.reason
	case errors.As(failure, &unsupported):
		return unsupported.reason
	default:
		return failure.Error()
	}
}
