package webhook

import (
	"time"

	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// Log is one delivery attempt, with the whole graph the Java endpoints serialise: the
// configuration it belongs to, the resource it concerns, and that resource's type.
type Log struct {
	Identifier    int64
	CreatedAt     *time.Time
	UpdatedAt     *time.Time
	EventType     *string
	Payload       *string
	StatusCode    *int
	Response      *string
	Success       bool
	RetryCount    int
	NextRetryAt   *time.Time
	Configuration *LoggedConfiguration
	Resource      *LoggedResource
}

// LoggedConfiguration is the configuration as it appears inside a log.
type LoggedConfiguration struct {
	Identifier          int64
	CreatedAt           *time.Time
	UpdatedAt           *time.Time
	Name                *string
	URL                 *string
	EventType           *string
	Secret              *string
	Enabled             bool
	SiteID              *string
	Resource            *LoggedResource
	IncludeSubResources bool
	MaximumRetries      int
	RetryDelaySeconds   int
}

// LoggedResource is the resource as it appears inside a log.
type LoggedResource struct {
	Identifier     int64
	CreatedAt      *time.Time
	UpdatedAt      *time.Time
	Name           *string
	Specifications *string
	Location       *string
	Status         *string
	SiteID         *string
	Type           *LoggedResourceType
}

// LoggedResourceType is the resource type as it appears inside a log.
type LoggedResourceType struct {
	Identifier       int64
	CreatedAt        *time.Time
	UpdatedAt        *time.Time
	Name             *string
	Colour           *string
	CustomParameters *string
	SiteID           *string
}

// LogResponse is one log as the API returns it. These endpoints serialise the stored
// entity, so the members follow the entity's own fields, the inherited createdAt and
// updatedAt come first, and the signing secret of the configuration is included. All of
// that is reproduced rather than corrected; see RECORDED-BEHAVIOUR.md.
type LogResponse struct {
	CreatedAt     *wire.EntityMoment     `json:"createdAt,omitempty"`
	UpdatedAt     *wire.EntityMoment     `json:"updatedAt,omitempty"`
	Identifier    int64                  `json:"id"`
	Configuration *ConfigurationResponse `json:"webhook,omitempty"`
	EventType     *string                `json:"eventType,omitempty"`
	Payload       *string                `json:"payload,omitempty"`
	StatusCode    *int                   `json:"statusCode,omitempty"`
	Response      *string                `json:"response,omitempty"`
	Success       bool                   `json:"success"`
	RetryCount    int                    `json:"retryCount"`
	NextRetryAt   *wire.EntityMoment     `json:"nextRetryAt,omitempty"`
	Resource      *ResourceResponse      `json:"resource,omitempty"`
}

// ConfigurationResponse is the configuration as it appears inside a log.
type ConfigurationResponse struct {
	CreatedAt           *wire.EntityMoment `json:"createdAt,omitempty"`
	UpdatedAt           *wire.EntityMoment `json:"updatedAt,omitempty"`
	Identifier          int64              `json:"id"`
	Name                *string            `json:"name,omitempty"`
	URL                 *string            `json:"url,omitempty"`
	EventType           *string            `json:"eventType,omitempty"`
	Secret              *string            `json:"secret,omitempty"`
	Enabled             bool               `json:"enabled"`
	SiteID              *string            `json:"siteId,omitempty"`
	Resource            *ResourceResponse  `json:"resource,omitempty"`
	IncludeSubResources bool               `json:"includeSubResources"`
	MaximumRetries      int                `json:"maxRetries"`
	RetryDelaySeconds   int                `json:"retryDelaySeconds"`
}

// ResourceResponse is the resource as it appears inside a log.
type ResourceResponse struct {
	CreatedAt      *wire.EntityMoment    `json:"createdAt,omitempty"`
	UpdatedAt      *wire.EntityMoment    `json:"updatedAt,omitempty"`
	Identifier     int64                 `json:"id"`
	Name           *string               `json:"name,omitempty"`
	Specifications *string               `json:"specs,omitempty"`
	Location       *string               `json:"location,omitempty"`
	Status         *string               `json:"status,omitempty"`
	Type           *ResourceTypeResponse `json:"type,omitempty"`
	SiteID         *string               `json:"siteId,omitempty"`
}

// ResourceTypeResponse is the resource type as it appears inside a log.
type ResourceTypeResponse struct {
	CreatedAt        *wire.EntityMoment `json:"createdAt,omitempty"`
	UpdatedAt        *wire.EntityMoment `json:"updatedAt,omitempty"`
	Identifier       int64              `json:"id"`
	Name             *string            `json:"name,omitempty"`
	Colour           *string            `json:"color,omitempty"`
	CustomParameters *string            `json:"customParameters,omitempty"`
	SiteID           *string            `json:"siteId,omitempty"`
}

// Sorting describes how a page is ordered, in the shape Spring writes it.
type Sorting struct {
	Empty    bool `json:"empty"`
	Sorted   bool `json:"sorted"`
	Unsorted bool `json:"unsorted"`
}

// Placement is the pageable member of a page.
type Placement struct {
	PageNumber int     `json:"pageNumber"`
	PageSize   int     `json:"pageSize"`
	Sort       Sorting `json:"sort"`
	Offset     int64   `json:"offset"`
	Paged      bool    `json:"paged"`
	Unpaged    bool    `json:"unpaged"`
}

// PageResponse is a page of logs in the shape Spring Data serialises one. The service
// hands the page object straight to Jackson, so this whole structure is part of the API.
type PageResponse struct {
	Content          []LogResponse `json:"content"`
	Pageable         Placement     `json:"pageable"`
	Last             bool          `json:"last"`
	TotalPages       int           `json:"totalPages"`
	TotalElements    int64         `json:"totalElements"`
	First            bool          `json:"first"`
	Size             int           `json:"size"`
	Number           int           `json:"number"`
	Sort             Sorting       `json:"sort"`
	NumberOfElements int           `json:"numberOfElements"`
	Empty            bool          `json:"empty"`
}

// LogsWithPagination is the payload of the endpoint that lists every accessible log: the
// page itself plus the counts the Java DTO repeats beside it.
type LogsWithPagination struct {
	Logs          PageResponse `json:"logs"`
	TotalElements int64        `json:"totalElements"`
	TotalPages    int          `json:"totalPages"`
	CurrentPage   int          `json:"currentPage"`
	HasNext       bool         `json:"hasNext"`
	HasPrevious   bool         `json:"hasPrevious"`
}

// NewPageResponse assembles a page the way Spring Data assembles one, with the ordering
// always reported as sorted because every query here asks for newest first.
func NewPageResponse(logs []Log, page int, size int, totalElements int64) PageResponse {
	sorting := Sorting{Empty: false, Sorted: true, Unsorted: false}

	totalPages := 0
	if size > 0 {
		totalPages = int((totalElements + int64(size) - 1) / int64(size))
	}

	content := make([]LogResponse, 0, len(logs))
	for _, found := range logs {
		content = append(content, describeLog(found))
	}

	return PageResponse{
		Content: content,
		Pageable: Placement{
			PageNumber: page,
			PageSize:   size,
			Sort:       sorting,
			Offset:     int64(page) * int64(size),
			Paged:      true,
			Unpaged:    false,
		},
		Last:             page+1 >= totalPages,
		TotalPages:       totalPages,
		TotalElements:    totalElements,
		First:            page == 0,
		Size:             size,
		Number:           page,
		Sort:             sorting,
		NumberOfElements: len(content),
		Empty:            len(content) == 0,
	}
}

func describeLog(found Log) LogResponse {
	response := LogResponse{
		Identifier:  found.Identifier,
		EventType:   found.EventType,
		Payload:     found.Payload,
		StatusCode:  found.StatusCode,
		Response:    found.Response,
		Success:     found.Success,
		RetryCount:  found.RetryCount,
		CreatedAt:   entityMomentOrNil(found.CreatedAt),
		UpdatedAt:   entityMomentOrNil(found.UpdatedAt),
		NextRetryAt: entityMomentOrNil(found.NextRetryAt),
		Resource:    describeLoggedResource(found.Resource),
	}

	if found.Configuration != nil {
		configuration := found.Configuration
		response.Configuration = &ConfigurationResponse{
			CreatedAt:           entityMomentOrNil(configuration.CreatedAt),
			UpdatedAt:           entityMomentOrNil(configuration.UpdatedAt),
			Identifier:          configuration.Identifier,
			Name:                configuration.Name,
			URL:                 configuration.URL,
			EventType:           configuration.EventType,
			Secret:              configuration.Secret,
			Enabled:             configuration.Enabled,
			SiteID:              configuration.SiteID,
			Resource:            describeLoggedResource(configuration.Resource),
			IncludeSubResources: configuration.IncludeSubResources,
			MaximumRetries:      configuration.MaximumRetries,
			RetryDelaySeconds:   configuration.RetryDelaySeconds,
		}
	}

	return response
}

func describeLoggedResource(resource *LoggedResource) *ResourceResponse {
	if resource == nil {
		return nil
	}

	response := &ResourceResponse{
		CreatedAt:      entityMomentOrNil(resource.CreatedAt),
		UpdatedAt:      entityMomentOrNil(resource.UpdatedAt),
		Identifier:     resource.Identifier,
		Name:           resource.Name,
		Specifications: resource.Specifications,
		Location:       resource.Location,
		Status:         resource.Status,
		SiteID:         resource.SiteID,
	}

	if resource.Type != nil {
		response.Type = &ResourceTypeResponse{
			CreatedAt:        entityMomentOrNil(resource.Type.CreatedAt),
			UpdatedAt:        entityMomentOrNil(resource.Type.UpdatedAt),
			Identifier:       resource.Type.Identifier,
			Name:             resource.Type.Name,
			Colour:           resource.Type.Colour,
			CustomParameters: resource.Type.CustomParameters,
			SiteID:           resource.Type.SiteID,
		}
	}

	return response
}

func entityMomentOrNil(instant *time.Time) *wire.EntityMoment {
	if instant == nil {
		return nil
	}

	moment := wire.NewEntityMoment(*instant)
	return &moment
}
