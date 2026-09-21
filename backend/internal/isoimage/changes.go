package isoimage

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const defaultChecksumType = "sha256"

// saveIsoSignature is the Java method Spring names when a request arrives without a body.
const saveIsoSignature = "public org.springframework.http.ResponseEntity<it.polito.cloudresources.be.dto.IsoImageDTO> " +
	"it.polito.cloudresources.be.controller.IsoImageController.saveIso(" +
	"it.polito.cloudresources.be.dto.IsoImageDTO,org.springframework.security.core.Authentication)"

// Request is a published image as an administrator sends it. An identifier turns the call
// into an update of that image, and the active flag is a plain boolean in Java, so an
// image sent without it is switched off.
type Request struct {
	Identifier   *int64  `json:"id"`
	Name         *string `json:"name"`
	DisplayName  *string `json:"displayName"`
	ImageURL     *string `json:"imageUrl"`
	ChecksumURL  *string `json:"checksumUrl"`
	ChecksumType *string `json:"checksumType"`
	Active       bool    `json:"active"`
}

// saveImage publishes an image, or changes one when the payload names an identifier.
func (feature *Feature) saveImage(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	if !feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	var wanted Request
	if err := web.ReadJSONBody(request, &wanted, saveIsoSignature); err != nil {
		web.WriteUnreadableBodyFailure(responseWriter, err)
		return
	}

	if err := checkAddressesAreUsable(wanted); err != nil {
		writeRefusal(responseWriter, err.Error())
		return
	}

	var saved ImageResponse
	err := feature.changes.Within(request.Context(), func(store Repository) error {
		if wanted.Identifier != nil {
			return feature.replaceImage(request, store, wanted, &saved)
		}
		return feature.publishImage(request, store, wanted, &saved)
	})

	var refused errRefused
	switch {
	case errors.As(err, &refused):
		writeRefusal(responseWriter, refused.reason)
	case err != nil:
		feature.logger.Error("saving a published image failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
	default:
		_ = wire.WriteJSON(responseWriter, http.StatusCreated, saved)
	}
}

// publishImage writes a new image, refusing a name another image already uses.
func (feature *Feature) publishImage(request *http.Request, store Repository, wanted Request,
	saved *ImageResponse) error {

	if wanted.Name != nil {
		if _, err := store.FindImageByName(request.Context(), *wanted.Name); err == nil {
			return errRefused{reason: "Esiste già una ISO con questo ID interno: " + *wanted.Name}
		}
	}

	added, err := store.AddImage(request.Context(), imageFrom(wanted, 0))
	if err != nil {
		return err
	}

	*saved = describeImage(added)
	return nil
}

// replaceImage changes the image the payload names. An identifier that matches nothing
// creates an image instead, which is what the Java service does when its lookup falls back
// to a fresh entity.
func (feature *Feature) replaceImage(request *http.Request, store Repository, wanted Request,
	saved *ImageResponse) error {

	existing, err := store.FindImageByIdentifier(request.Context(), *wanted.Identifier)
	if errors.Is(err, ErrImageNotFound) {
		added, err := store.AddImage(request.Context(), imageFrom(wanted, 0))
		if err != nil {
			return err
		}
		*saved = describeImage(added)
		return nil
	}
	if err != nil {
		return err
	}

	changed := imageFrom(wanted, existing.Identifier)
	if err := store.ReplaceImage(request.Context(), changed); err != nil {
		return err
	}

	*saved = describeImage(changed)
	return nil
}

func (feature *Feature) deleteImage(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	if !feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject) {
		wire.WriteStatusOnly(responseWriter, http.StatusForbidden)
		return
	}

	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	// An image that is not there is not an error: the answer is the same 204 as for one
	// that was removed, because the Java service deletes by identifier without looking
	// first and Spring Data leaves a missing row alone.
	err := feature.changes.Within(request.Context(), func(store Repository) error {
		_, err := store.RemoveImage(request.Context(), identifier)
		return err
	})
	if err != nil {
		feature.logger.Error("deleting a published image failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	wire.WriteStatusOnly(responseWriter, http.StatusNoContent)
}

// deleteFavourite removes a saved image. Somebody may remove their own, and a global
// administrator may remove anybody's.
func (feature *Feature) deleteFavourite(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	var status int
	err := feature.changes.Within(request.Context(), func(store Repository) error {
		found, err := store.FindFavourite(request.Context(), identifier)
		if errors.Is(err, ErrFavouriteNotFound) {
			status = http.StatusNotFound
			return nil
		}
		if err != nil {
			return err
		}

		ownedByCaller := found.UserID != nil && *found.UserID == caller.Subject
		if !ownedByCaller && !feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject) {
			status = http.StatusForbidden
			return nil
		}

		if err := store.RemoveFavourite(request.Context(), identifier); err != nil {
			return err
		}

		status = http.StatusNoContent
		return nil
	})
	if err != nil {
		feature.logger.Error("deleting a saved image failed", slog.String("error.message", err.Error()))
		wire.WriteStatusOnly(responseWriter, http.StatusInternalServerError)
		return
	}

	wire.WriteStatusOnly(responseWriter, status)
}

func imageFrom(wanted Request, identifier int64) Image {
	checksumType := defaultChecksumType
	if wanted.ChecksumType != nil {
		checksumType = *wanted.ChecksumType
	}

	return Image{
		Identifier:   identifier,
		Name:         wanted.Name,
		DisplayName:  wanted.DisplayName,
		ImageURL:     wanted.ImageURL,
		ChecksumURL:  wanted.ChecksumURL,
		ChecksumType: &checksumType,
		Active:       wanted.Active,
	}
}

// checkAddressesAreUsable refuses an address that is not a URL at all. The Java service
// also asks the address whether it answers a HEAD request, which cannot be reproduced
// here: the reply depends on the network, and the message it builds repeats the wording of
// a Java exception. RECORDED-BEHAVIOUR.md says so; the parity scenarios stay on the
// addresses whose answer is decided by their spelling alone.
func checkAddressesAreUsable(wanted Request) error {
	if !isUsableAddress(wanted.ImageURL) {
		return errRefused{reason: "Image URL non valida o irraggiungibile: " +
			"Formato URL non valido: deve iniziare con http:// o https://"}
	}
	if !isUsableAddress(wanted.ChecksumURL) {
		return errRefused{reason: "Checksum URL non valida o irraggiungibile: " +
			"Formato URL non valido: deve iniziare con http:// o https://"}
	}

	return nil
}

// isUsableAddress accepts an address the Java validator would not reject outright. An
// address that is absent or blank is never checked at all.
func isUsableAddress(address *string) bool {
	if address == nil || strings.TrimSpace(*address) == "" {
		return true
	}

	lowered := strings.ToLower(*address)
	return strings.HasPrefix(lowered, "http://") || strings.HasPrefix(lowered, "https://")
}

// writeRefusal answers an IllegalArgumentException the way the global handler does, which
// prefixes the reason rather than repeating it alone.
func writeRefusal(responseWriter http.ResponseWriter, reason string) {
	_ = wire.WriteJSON(responseWriter, http.StatusBadRequest,
		wire.NewAPIResponse(false, "Input validation failed: "+reason))
}

type errRefused struct {
	reason string
}

func (failure errRefused) Error() string {
	return failure.reason
}
