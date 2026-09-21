// Package auditlog serves the endpoints under /audit-logs.
package auditlog

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/netgroup-polito/prognose/backend/internal/platform/auth"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

const (
	defaultPageSize      = 20
	shortDetailsLimit    = 50
	shortDetailsCut      = 47
	administratorLogType = "ADMIN"
	userLogType          = "USER"
	errorSeverity        = "ERROR"
)

// PeopleDirectory answers what somebody is allowed to see.
type PeopleDirectory interface {
	HasGlobalAdministratorRole(callContext context.Context, userID string) bool
	AdministeredSiteNames(callContext context.Context, userID string) []string
}

// Reader reads audit logs from storage.
type Reader interface {
	ListNewestFirst(queryContext context.Context, page int, size int) ([]Entry, error)
	SearchDetails(queryContext context.Context, searchText string) ([]Entry, error)
	FindByIdentifier(queryContext context.Context, identifier int64) (Entry, error)
	Statistics(queryContext context.Context) (Statistics, error)
}

// Response is one audit log entry as the API returns it. shortDetails is last because Java
// derives it from a getter rather than a field.
type Response struct {
	Identifier   int64                 `json:"id"`
	Timestamp    *wire.UTCMilliseconds `json:"timestamp,omitempty"`
	Username     *string               `json:"username,omitempty"`
	SiteName     *string               `json:"siteName,omitempty"`
	LogType      *string               `json:"logType,omitempty"`
	EntityType   *string               `json:"entityType,omitempty"`
	Action       *string               `json:"action,omitempty"`
	EntityID     *string               `json:"entityId,omitempty"`
	Details      *string               `json:"details,omitempty"`
	Severity     *string               `json:"severity,omitempty"`
	ShortDetails *string               `json:"shortDetails,omitempty"`
}

// Page is the payload the listing endpoint puts in the data member of the envelope.
type Page struct {
	Logs                 []Response `json:"logs"`
	TotalElements        int64      `json:"totalElements"`
	AdministratorEntries int64      `json:"adminLogsCount"`
	UserEntries          int64      `json:"userLogsCount"`
	ErrorEntries         int64      `json:"errorLogsCount"`
}

// Feature serves the audit log endpoints.
type Feature struct {
	store     Reader
	directory PeopleDirectory
	logger    *slog.Logger
}

// NewFeature builds the feature from what it reads.
func NewFeature(store Reader, directory PeopleDirectory, logger *slog.Logger) *Feature {
	return &Feature{store: store, directory: directory, logger: logger}
}

// Register mounts the audit log routes.
func (feature *Feature) Register(router web.Router) {
	router.Get("/audit-logs", feature.listEntries)
	router.Get("/audit-logs/{id}", feature.showEntry)
}

func (feature *Feature) listEntries(responseWriter http.ResponseWriter, request *http.Request) {
	caller, _ := auth.IdentityFrom(request.Context())

	if !feature.mayReadLogs(request.Context(), caller.Subject) {
		feature.writeAccessDenied(responseWriter, "Only administrators can access audit logs")
		return
	}

	parameters := request.URL.Query()

	page, ok := wholeNumber(responseWriter, parameters.Get("page"), 0)
	if !ok {
		return
	}
	size, ok := wholeNumber(responseWriter, parameters.Get("size"), defaultPageSize)
	if !ok {
		return
	}

	entries, err := feature.gatherEntries(request.Context(), parameters, page, size)
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	statistics, err := feature.store.Statistics(request.Context())
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	payload := Page{
		Logs:                 describeAll(entries),
		TotalElements:        statistics.TotalEntries,
		AdministratorEntries: statistics.AdministratorEntries,
		UserEntries:          statistics.UserEntries,
		ErrorEntries:         statistics.ErrorEntries,
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK,
		wire.NewAPIResponseWithData(true, "Logs retrieved successfully", payload))
}

func (feature *Feature) showEntry(responseWriter http.ResponseWriter, request *http.Request) {
	identifier, isNumber := web.IdentifierFromPath(responseWriter, request, "id")
	if !isNumber {
		return
	}

	caller, _ := auth.IdentityFrom(request.Context())

	if !feature.mayReadLogs(request.Context(), caller.Subject) {
		feature.writeAccessDenied(responseWriter, "Only administrators can access audit logs")
		return
	}

	entry, err := feature.store.FindByIdentifier(request.Context(), identifier)
	if err != nil {
		feature.writeFailure(responseWriter, err)
		return
	}

	// A site administrator may read only the entries of the sites they administer, and the
	// entry names its site by name rather than by identifier.
	if !feature.directory.HasGlobalAdministratorRole(request.Context(), caller.Subject) {
		administered := feature.directory.AdministeredSiteNames(request.Context(), caller.Subject)
		if !slices.Contains(administered, valueOrEmpty(entry.SiteName)) {
			feature.writeAccessDenied(responseWriter, "Not authorized to access this log")
			return
		}
	}

	_ = wire.WriteJSON(responseWriter, http.StatusOK, Describe(entry))
}

// gatherEntries reproduces the Java order of operations, which matters: without a search
// the page is read from the database first and the filters are then applied to that page
// alone, so filtering never reaches beyond the rows the page happens to contain. With a
// search the whole result is read, filtered, and only then cut into a page.
func (feature *Feature) gatherEntries(requestContext context.Context, parameters map[string][]string,
	page int, size int) ([]Entry, error) {

	searchText := firstValue(parameters, "query")
	searching := strings.TrimSpace(searchText) != ""

	var entries []Entry
	var err error

	if searching {
		entries, err = feature.store.SearchDetails(requestContext, searchText)
	} else {
		entries, err = feature.store.ListNewestFirst(requestContext, page, size)
	}
	if err != nil {
		return nil, err
	}

	entries = keepMatching(entries, parameters)

	if searching && len(entries) > size {
		from := page * size
		if from >= len(entries) {
			return []Entry{}, nil
		}

		until := min(from+size, len(entries))
		entries = entries[from:until]
	}

	return entries, nil
}

func keepMatching(entries []Entry, parameters map[string][]string) []Entry {
	filters := []struct {
		parameter string
		valueOf   func(Entry) string
	}{
		{"entityType", func(entry Entry) string { return valueOrEmpty(entry.EntityType) }},
		{"entityId", func(entry Entry) string { return valueOrEmpty(entry.EntityID) }},
		{"username", func(entry Entry) string { return valueOrEmpty(entry.Username) }},
		{"action", func(entry Entry) string { return valueOrEmpty(entry.Action) }},
		{"severity", func(entry Entry) string { return valueOrEmpty(entry.Severity) }},
		{"logType", func(entry Entry) string { return valueOrEmpty(entry.LogType) }},
	}

	for _, filter := range filters {
		wanted := firstValue(parameters, filter.parameter)
		if wanted == "" {
			continue
		}

		kept := make([]Entry, 0, len(entries))
		for _, entry := range entries {
			if filter.valueOf(entry) == wanted {
				kept = append(kept, entry)
			}
		}
		entries = kept
	}

	from := firstValue(parameters, "startDate")
	until := firstValue(parameters, "endDate")
	if from != "" && until != "" {
		startOfPeriod, startReadable := wire.ParseInstant(from)
		endOfPeriod, endReadable := wire.ParseInstant(until)
		if startReadable == nil && endReadable == nil {
			entries = keepWithinPeriod(entries, startOfPeriod, endOfPeriod)
		}
	}

	return entries
}

func keepWithinPeriod(entries []Entry, from time.Time, until time.Time) []Entry {
	kept := make([]Entry, 0, len(entries))

	for _, entry := range entries {
		if entry.Timestamp == nil {
			continue
		}

		moment := *entry.Timestamp
		if !moment.Before(from) && moment.Before(until) {
			kept = append(kept, entry)
		}
	}

	return kept
}

func (feature *Feature) mayReadLogs(requestContext context.Context, userID string) bool {
	if feature.directory.HasGlobalAdministratorRole(requestContext, userID) {
		return true
	}

	return len(feature.directory.AdministeredSiteNames(requestContext, userID)) > 0
}

func (feature *Feature) writeAccessDenied(responseWriter http.ResponseWriter, reason string) {
	_ = wire.WriteJSON(responseWriter, http.StatusForbidden,
		wire.NewAPIResponse(false, "Access denied: "+reason))
}

func (feature *Feature) writeFailure(responseWriter http.ResponseWriter, failure error) {
	if errors.Is(failure, ErrNotFound) {
		_ = wire.WriteJSON(responseWriter, http.StatusNotFound,
			wire.NewAPIResponse(false, failure.Error()))
		return
	}

	feature.logger.Error("serving audit logs failed", slog.String("error.message", failure.Error()))
	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError,
		wire.NewAPIResponse(false, "An unexpected error occurred: "+failure.Error()))
}

func describeAll(entries []Entry) []Response {
	responses := make([]Response, 0, len(entries))
	for _, entry := range entries {
		responses = append(responses, Describe(entry))
	}
	return responses
}

// Describe renders an entry the way the Java mapper and DTO render it.
func Describe(entry Entry) Response {
	response := Response{
		Identifier: entry.Identifier,
		Username:   entry.Username,
		SiteName:   entry.SiteName,
		LogType:    entry.LogType,
		EntityType: entry.EntityType,
		Action:     entry.Action,
		EntityID:   entry.EntityID,
		Details:    entry.Details,
		Severity:   entry.Severity,
	}

	if entry.Timestamp != nil {
		timestamp := wire.NewUTCMilliseconds(*entry.Timestamp)
		response.Timestamp = &timestamp
	}

	response.ShortDetails = shortenDetails(entry.Details)
	return response
}

// shortenDetails reproduces AuditLogDTO.getShortDetails: the text as it is when it is
// short enough, and otherwise its first 47 characters followed by an ellipsis.
//
// Java counts and cuts in UTF-16 code units, which is what String.length and
// String.substring work in, so the same counting is used here. Counting bytes would agree
// for plain text and cut accented or non-Latin details at the wrong place.
func shortenDetails(details *string) *string {
	if details == nil {
		return nil
	}

	codeUnits := utf16.Encode([]rune(*details))
	if len(codeUnits) <= shortDetailsLimit {
		return details
	}

	shortened := string(utf16.Decode(codeUnits[:shortDetailsCut])) + "..."
	return &shortened
}

func wholeNumber(responseWriter http.ResponseWriter, rawValue string, fallback int) (int, bool) {
	if rawValue == "" {
		return fallback, true
	}

	number, err := strconv.Atoi(rawValue)
	if err != nil {
		web.WriteIntegerConversionFailure(responseWriter, rawValue)
		return 0, false
	}

	return number, true
}

func firstValue(parameters map[string][]string, name string) string {
	if values, present := parameters[name]; present && len(values) > 0 {
		return values[0]
	}
	return ""
}

func valueOrEmpty(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
