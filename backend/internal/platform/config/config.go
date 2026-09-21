package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Settings holds everything the service reads from its environment. The names match the
// variables the Helm chart already sets for the Java backend, so a deployment can switch
// from one to the other without touching its configuration.
type Settings struct {
	ServerPort              int
	DatabaseURL             string
	DatabaseUser            string
	DatabasePassword        string
	KeycloakAuthServerURL   string
	KeycloakRealm           string
	KeycloakClientID        string
	KeycloakClientSecret    string
	AllowedCrossOriginHosts []string
	LogLevel                string

	// How often bookings are checked for starting, ending or having been cancelled. The
	// name and the default are the Java event processor's, so anything already setting it
	// keeps working.
	AnnounceInterval time.Duration

	// Whether the service brings the database schema up to date when it starts. On by
	// default, because a deployment that cannot create its own tables cannot start at all.
	// Turn it off where migrations are applied out of band, by a job or by hand.
	RunMigrations bool
}

// Load reads the settings from the environment, reporting every missing required value
// at once rather than failing on the first one.
func Load() (Settings, error) {
	var missingVariables []string

	settings := Settings{
		DatabaseURL:           requireVariable("DB_URL", &missingVariables),
		DatabaseUser:          requireVariable("DB_USER", &missingVariables),
		DatabasePassword:      requireVariable("DB_PASSWORD", &missingVariables),
		KeycloakAuthServerURL: requireVariable("KEYCLOAK_AUTH_SERVER_URL", &missingVariables),
		KeycloakRealm:         requireVariable("KEYCLOAK_REALM", &missingVariables),
		KeycloakClientID:      requireVariable("KEYCLOAK_CLIENT_ID", &missingVariables),
		KeycloakClientSecret:  requireVariable("KEYCLOAK_CLIENT_SECRET", &missingVariables),
		LogLevel:              variableOrDefault("LOG_LEVEL", "info"),
	}

	serverPort, err := strconv.Atoi(variableOrDefault("SERVER_PORT", "8080"))
	if err != nil {
		return Settings{}, fmt.Errorf("SERVER_PORT must be a number: %w", err)
	}
	settings.ServerPort = serverPort

	settings.AllowedCrossOriginHosts = allowedCrossOriginHosts()
	settings.AnnounceInterval = announceInterval()
	settings.RunMigrations = variableOrDefault("RUN_MIGRATIONS", "true") != "false"

	if len(missingVariables) > 0 {
		return Settings{}, fmt.Errorf("missing required environment variables: %s",
			strings.Join(missingVariables, ", "))
	}

	return settings, nil
}

// DatabaseConnectionString converts the JDBC url the chart provides into the form the
// Postgres driver expects, so that the same DB_URL works for both backends.
func (settings Settings) DatabaseConnectionString() string {
	withoutJDBCPrefix := strings.TrimPrefix(settings.DatabaseURL, "jdbc:")
	return fmt.Sprintf("%s?user=%s&password=%s", withoutJDBCPrefix,
		settings.DatabaseUser, settings.DatabasePassword)
}

// announceInterval reads EVENT_PROCESSOR_RATE, in milliseconds, as the Java service did.
func announceInterval() time.Duration {
	milliseconds, err := strconv.Atoi(variableOrDefault("EVENT_PROCESSOR_RATE", "60000"))
	if err != nil || milliseconds <= 0 {
		return time.Minute
	}
	return time.Duration(milliseconds) * time.Millisecond
}

func allowedCrossOriginHosts() []string {
	configured := variableOrDefault("FRONTEND_APP_URL", "")

	hosts := []string{"http://localhost:3000"}
	for _, host := range strings.Split(configured, ",") {
		trimmed := strings.TrimSpace(host)
		if trimmed != "" {
			hosts = append([]string{trimmed}, hosts...)
		}
	}
	return hosts
}

func requireVariable(name string, missingVariables *[]string) string {
	value := os.Getenv(name)
	if value == "" {
		*missingVariables = append(*missingVariables, name)
	}
	return value
}

func variableOrDefault(name string, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
