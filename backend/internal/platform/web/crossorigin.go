package web

import (
	"net/http"
	"strings"
)

// Before a browser sends a cross-origin request that carries an Authorization header, it
// first sends an OPTIONS request asking whether it may. That request carries no
// credentials, because the browser has not been told yet that it is allowed to send any.
//
// The service therefore has to answer it before authentication runs. Answering 401 instead
// means the browser never sends the real request, and every page renders empty with
// "Failed to fetch" — which is what this service did until this file existed.
//
// The values below reproduce the Java service's CorsConfiguration in SecurityConfig, and
// were checked against it by request: the methods and the max age are fixed lists, and the
// allowed origins come from FRONTEND_APP_URL plus http://localhost:3000.

var allowedCrossOriginMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS", "PATCH"}

var allowedCrossOriginHeaders = []string{"authorization", "content-type", "x-requested-with"}

const crossOriginMaxAgeSeconds = "3600"

// allowCrossOrigin answers preflight requests and marks ordinary answers as shareable with
// the frontend's origin.
func allowCrossOrigin(allowedHosts []string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			origin := request.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(writer, request)
				return
			}

			// Present on every answer to a request that carried an Origin, including the
			// refusals below, so that a cache does not serve one origin's answer to another.
			header := writer.Header()
			header.Add("Vary", "Origin")
			header.Add("Vary", "Access-Control-Request-Method")
			header.Add("Vary", "Access-Control-Request-Headers")

			requestedMethod := request.Header.Get("Access-Control-Request-Method")
			isPreflight := request.Method == http.MethodOptions && requestedMethod != ""

			if !permitted(origin, allowedHosts) || (isPreflight && !mayUse(requestedMethod, request)) {
				refuseCrossOrigin(writer)
				return
			}

			header.Set("Access-Control-Allow-Origin", origin)
			header.Set("Access-Control-Allow-Credentials", "true")

			if !isPreflight {
				next.ServeHTTP(writer, request)
				return
			}

			header.Set("Access-Control-Allow-Methods", strings.Join(allowedCrossOriginMethods, ","))
			if requestedHeaders := request.Header.Get("Access-Control-Request-Headers"); requestedHeaders != "" {
				// Echoed back as the browser spelled them, which is what Spring does, rather
				// than as the full list of everything that would have been allowed.
				header.Set("Access-Control-Allow-Headers", requestedHeaders)
			}
			header.Set("Access-Control-Max-Age", crossOriginMaxAgeSeconds)

			// A preflight is answered here and never reaches a route, so it never needs a
			// token and never depends on the path existing.
			writer.WriteHeader(http.StatusOK)
		})
	}
}

// refuseCrossOrigin answers as the Java service does when it does not recognise the origin.
func refuseCrossOrigin(writer http.ResponseWriter) {
	writer.WriteHeader(http.StatusForbidden)
	_, _ = writer.Write([]byte("Invalid CORS request"))
}

func permitted(origin string, allowedHosts []string) bool {
	for _, allowed := range allowedHosts {
		if allowed == origin {
			return true
		}
	}
	return false
}

// mayUse reports whether a preflight asked for a method and headers that are allowed.
func mayUse(requestedMethod string, request *http.Request) bool {
	if !contains(allowedCrossOriginMethods, strings.ToUpper(requestedMethod)) {
		return false
	}
	for _, requested := range strings.Split(request.Header.Get("Access-Control-Request-Headers"), ",") {
		trimmed := strings.ToLower(strings.TrimSpace(requested))
		if trimmed != "" && !contains(allowedCrossOriginHeaders, trimmed) {
			return false
		}
	}
	return true
}

func contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}
