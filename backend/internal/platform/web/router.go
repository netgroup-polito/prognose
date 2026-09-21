package web

import (
	"log/slog"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/netgroup-polito/prognose/backend/internal/platform/observability"
	"github.com/netgroup-polito/prognose/backend/internal/platform/web/wire"
)

// ContextPath prefixes every route, matching the Java service's server.servlet.context-path.
const ContextPath = "/api"

// PathsWithoutAuthentication are the routes the Java security configuration serves
// without an access token: the probes, the API documentation, and the two endpoints the
// webhook clients call with a signature instead of a token.
var PathsWithoutAuthentication = []string{
	ContextPath + "/actuator/**",
	ContextPath + "/api-docs/**",
	ContextPath + "/swagger-ui/**",
	ContextPath + "/swagger-ui.html",
	ContextPath + "/v3/api-docs/**",
	ContextPath + "/notifications/webhook",
	ContextPath + "/webhooks/log",
}

// Router is the subset of the routing library a feature package needs, so that feature
// packages depend on this small interface rather than on the library itself.
type Router interface {
	Get(pattern string, handler http.HandlerFunc)
	Post(pattern string, handler http.HandlerFunc)
	Put(pattern string, handler http.HandlerFunc)
	Patch(pattern string, handler http.HandlerFunc)
	Delete(pattern string, handler http.HandlerFunc)
}

// Feature is a part of the service that mounts its own routes, such as bookings.
type Feature interface {
	Register(router Router)
}

// HandlerOptions gathers what the HTTP handler is built from.
type HandlerOptions struct {
	Logger *slog.Logger

	// AllowedCrossOriginHosts are the origins a browser may call this service from.
	// Answering the browser's preflight has to happen before Authenticate, because that
	// request deliberately carries no token.
	AllowedCrossOriginHosts []string

	// Authenticate rejects requests without a valid token. It wraps the router rather
	// than individual routes, so that, as in Spring, authentication is decided before
	// anything looks at whether the path exists.
	Authenticate func(http.Handler) http.Handler

	Features []Feature
}

// NewHandler builds the service's HTTP handler.
func NewHandler(options HandlerOptions) http.Handler {
	router := chi.NewRouter()
	router.Use(observability.TrackRequests(options.Logger))
	router.Use(allowCrossOrigin(options.AllowedCrossOriginHosts))
	if options.Authenticate != nil {
		router.Use(options.Authenticate)
	}

	router.MethodNotAllowed(unsupportedMethod)
	router.NotFound(unknownRoute)

	router.Route(ContextPath, func(contextPathRouter chi.Router) {
		for _, feature := range options.Features {
			feature.Register(contextPathRouter)
		}
	})

	return router
}

func unsupportedMethod(responseWriter http.ResponseWriter, request *http.Request) {
	message := "An unexpected error occurred: Request method '" + request.Method + "' is not supported"
	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}

func unknownRoute(responseWriter http.ResponseWriter, request *http.Request) {
	requestedResource := strings.Trim(strings.TrimPrefix(request.URL.Path, ContextPath), "/")
	message := "An unexpected error occurred: No static resource " + requestedResource + "."
	_ = wire.WriteJSON(responseWriter, http.StatusInternalServerError, wire.NewAPIResponse(false, message))
}
