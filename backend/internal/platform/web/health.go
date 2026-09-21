package web

import (
	"context"
	"net/http"
)

// ActuatorContentType is the content type Spring Boot Actuator sends, which the
// Kubernetes probes and any existing monitoring already accept.
const ActuatorContentType = "application/vnd.spring-boot.actuator.v3+json"

// DependencyCheck reports whether a dependency the service needs is reachable.
type DependencyCheck func(context.Context) error

// HealthHandler answers the three actuator endpoints the deployment probes, reproducing
// the paths, bodies and content type of the Java service.
type HealthHandler struct {
	readinessChecks []DependencyCheck
}

// NewHealthHandler builds the handler from the checks that decide readiness. Liveness
// deliberately has no checks: a process that is running is alive, and restarting it
// because a dependency is down would only make an outage worse.
func NewHealthHandler(readinessChecks ...DependencyCheck) *HealthHandler {
	return &HealthHandler{readinessChecks: readinessChecks}
}

// Register mounts the actuator routes on the given router.
func (handler *HealthHandler) Register(router Router) {
	router.Get("/actuator/health", handler.overallHealth)
	router.Get("/actuator/health/liveness", handler.liveness)
	router.Get("/actuator/health/readiness", handler.readiness)
}

func (handler *HealthHandler) overallHealth(responseWriter http.ResponseWriter, request *http.Request) {
	if err := handler.checkDependencies(request.Context()); err != nil {
		writeActuator(responseWriter, http.StatusServiceUnavailable,
			`{"status":"DOWN","groups":["liveness","readiness"]}`)
		return
	}

	writeActuator(responseWriter, http.StatusOK, `{"status":"UP","groups":["liveness","readiness"]}`)
}

func (handler *HealthHandler) liveness(responseWriter http.ResponseWriter, _ *http.Request) {
	writeActuator(responseWriter, http.StatusOK, `{"status":"UP"}`)
}

func (handler *HealthHandler) readiness(responseWriter http.ResponseWriter, request *http.Request) {
	if err := handler.checkDependencies(request.Context()); err != nil {
		writeActuator(responseWriter, http.StatusServiceUnavailable, `{"status":"DOWN"}`)
		return
	}

	writeActuator(responseWriter, http.StatusOK, `{"status":"UP"}`)
}

func (handler *HealthHandler) checkDependencies(requestContext context.Context) error {
	for _, check := range handler.readinessChecks {
		if err := check(requestContext); err != nil {
			return err
		}
	}
	return nil
}

func writeActuator(responseWriter http.ResponseWriter, statusCode int, body string) {
	responseWriter.Header().Set("Content-Type", ActuatorContentType)
	responseWriter.WriteHeader(statusCode)
	_, _ = responseWriter.Write([]byte(body))
}
