package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

// RequestIDHeader carries a correlation identifier in and out of the service.
const RequestIDHeader = "X-Request-Id"

type contextKey string

const requestIDContextKey contextKey = "requestID"

// NewLogger builds the structured logger the service uses everywhere: JSON on standard
// output, which is what a container platform expects to collect. Levels are debug, info,
// warn and error; anything unrecognised falls back to info.
func NewLogger(level string) *slog.Logger {
	var parsedLevel slog.Level
	switch strings.ToLower(level) {
	case "debug":
		parsedLevel = slog.LevelDebug
	case "warn", "warning":
		parsedLevel = slog.LevelWarn
	case "error":
		parsedLevel = slog.LevelError
	default:
		parsedLevel = slog.LevelInfo
	}

	handler := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parsedLevel})
	return slog.New(handler)
}

// RequestIDFrom returns the correlation identifier attached to the request being handled,
// or an empty string outside a request.
func RequestIDFrom(requestContext context.Context) string {
	requestID, _ := requestContext.Value(requestIDContextKey).(string)
	return requestID
}

// TrackRequests assigns each request a correlation identifier, echoes it back to the
// caller, and writes one access log line per request once the response is complete.
// Field names follow the OpenTelemetry semantic conventions so that existing dashboards
// and any tracing added later agree on them.
func TrackRequests(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(responseWriter http.ResponseWriter, request *http.Request) {
			requestID := request.Header.Get(RequestIDHeader)
			if requestID == "" {
				requestID = newRequestID()
			}

			responseWriter.Header().Set(RequestIDHeader, requestID)
			requestWithID := request.WithContext(
				context.WithValue(request.Context(), requestIDContextKey, requestID))

			recorder := &statusRecorder{ResponseWriter: responseWriter, statusCode: http.StatusOK}
			startedAt := time.Now()

			next.ServeHTTP(recorder, requestWithID)

			logger.LogAttrs(requestWithID.Context(), slog.LevelInfo, "http request",
				slog.String("http.request.method", request.Method),
				slog.String("url.path", routedPath(requestWithID)),
				slog.Int("http.response.status_code", recorder.statusCode),
				slog.Float64("http.server.request.duration", time.Since(startedAt).Seconds()),
				slog.String("request.id", requestID),
			)
		})
	}
}

func routedPath(request *http.Request) string {
	if routeContext := chi.RouteContext(request.Context()); routeContext != nil {
		if pattern := routeContext.RoutePattern(); pattern != "" {
			return pattern
		}
	}
	return request.URL.Path
}

func newRequestID() string {
	randomBytes := make([]byte, 8)
	if _, err := rand.Read(randomBytes); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(randomBytes)
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (recorder *statusRecorder) WriteHeader(statusCode int) {
	recorder.statusCode = statusCode
	recorder.ResponseWriter.WriteHeader(statusCode)
}
