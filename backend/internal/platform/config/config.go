package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// AnnouncerMode says what the service does about bookings that start, end or are cancelled.
type AnnouncerMode string

const (
	// AnnounceNormally sends the announcements, records on each booking that they were sent,
	// and removes cancelled bookings once they have been announced.
	AnnounceNormally AnnouncerMode = "normal"

	// AnnounceWithoutWriting sends the announcements and writes nothing: no booking is marked
	// as announced and nothing is removed. It exists for a second deployment reading another
	// deployment's database, which must not take that deployment's announcements away from it.
	AnnounceWithoutWriting AnnouncerMode = "observe"

	// AnnounceNothing leaves announcing to another replica.
	AnnounceNothing AnnouncerMode = "off"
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

	// What the service does about bookings starting, ending or being cancelled.
	AnnouncerMode AnnouncerMode

	// Whether the service brings the database schema up to date when it starts. On by
	// default, because a deployment that cannot create its own tables cannot start at all.
	// Turn it off where migrations are applied out of band, by a job or by hand.
	RunMigrations bool

	// A file listing the provisioners to send announcements to. When set, the webhooks stored
	// in the database are ignored and cannot be changed through the API.
	ProvisionersFile string

	// The name this service gives its database connections, which is what Postgres shows in
	// pg_stat_activity and its logs. Empty leaves the driver's default.
	DatabaseApplicationName string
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
	settings.ProvisionersFile = os.Getenv("PROVISIONERS_FILE")
	settings.DatabaseApplicationName = os.Getenv("DB_APPLICATION_NAME")

	// Each of these refuses to start on a value it cannot read. Guessing is how a deployment
	// that wrote RUN_MIGRATIONS=False, or EVENT_PROCESSOR_MODE=observed, would end up doing
	// exactly what it asked not to.
	var unreadable []error

	if settings.AnnounceInterval, err = announceInterval(); err != nil {
		unreadable = append(unreadable, err)
	}
	if settings.RunMigrations, err = switchOrDefault("RUN_MIGRATIONS", true); err != nil {
		unreadable = append(unreadable, err)
	}
	if settings.AnnouncerMode, err = announcerMode(); err != nil {
		unreadable = append(unreadable, err)
	}

	if len(missingVariables) > 0 {
		unreadable = append(unreadable, fmt.Errorf("missing required environment variables: %s",
			strings.Join(missingVariables, ", ")))
	}
	if len(unreadable) > 0 {
		return Settings{}, errors.Join(unreadable...)
	}

	// Observe mode reads bookings another deployment owns. Sending them to the webhooks in
	// that deployment's database would provision its machines a second time, so it is only
	// allowed with a list of provisioners of its own.
	if settings.AnnouncerMode == AnnounceWithoutWriting && settings.ProvisionersFile == "" {
		return Settings{}, errors.New("EVENT_PROCESSOR_MODE=observe needs PROVISIONERS_FILE: " +
			"without it, announcements would go to the webhooks stored in the database, " +
			"which belong to whichever deployment owns it")
	}

	return settings, nil
}

// DatabaseConnectionString converts the JDBC url the chart provides into the form the
// Postgres driver expects, so that the same DB_URL works for both backends.
//
// The credentials are set as the URL's user information, which escapes them, so a password
// holding &, @, / or # connects rather than being cut short or read as another parameter.
// Anything already in DB_URL's query, such as sslmode or pool_max_conns, is kept.
func (settings Settings) DatabaseConnectionString() (string, error) {
	address, err := url.Parse(strings.TrimPrefix(settings.DatabaseURL, "jdbc:"))
	if err != nil {
		return "", fmt.Errorf("DB_URL is not a URL: %w", err)
	}
	if address.Scheme != "postgres" && address.Scheme != "postgresql" {
		return "", fmt.Errorf("DB_URL must start with postgresql:// or jdbc:postgresql://, not %q",
			address.Scheme+"://")
	}

	address.User = url.UserPassword(settings.DatabaseUser, settings.DatabasePassword)

	if settings.DatabaseApplicationName != "" {
		query := address.Query()
		query.Set("application_name", settings.DatabaseApplicationName)
		address.RawQuery = query.Encode()
	}

	return address.String(), nil
}

// announceInterval reads EVENT_PROCESSOR_RATE, in milliseconds, as the Java service did.
func announceInterval() (time.Duration, error) {
	configured := variableOrDefault("EVENT_PROCESSOR_RATE", "60000")
	milliseconds, err := strconv.Atoi(configured)
	if err != nil || milliseconds <= 0 {
		return 0, fmt.Errorf("EVENT_PROCESSOR_RATE must be a positive number of milliseconds, not %q",
			configured)
	}
	return time.Duration(milliseconds) * time.Millisecond, nil
}

func announcerMode() (AnnouncerMode, error) {
	configured := AnnouncerMode(variableOrDefault("EVENT_PROCESSOR_MODE", string(AnnounceNormally)))
	switch configured {
	case AnnounceNormally, AnnounceWithoutWriting, AnnounceNothing:
		return configured, nil
	default:
		return "", fmt.Errorf("EVENT_PROCESSOR_MODE must be normal, observe or off, not %q", configured)
	}
}

// switchOrDefault reads a true or false setting the way strconv.ParseBool does: 1, t, true,
// TRUE, True and their opposites. Anything else is an error rather than a guess.
func switchOrDefault(name string, fallback bool) (bool, error) {
	configured := os.Getenv(name)
	if configured == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(configured)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false, not %q", name, configured)
	}
	return value, nil
}

// allowedCrossOriginHosts reads FRONTEND_APP_URL as a comma-separated list of origins, each
// compared exactly with a request's Origin header. An origin has no path, so the setting is
// documented without a trailing slash; one written with a slash is still accepted, and the
// slash dropped, as Spring did. Kept, it would match no browser's Origin, and every write
// from the frontend would be refused with nothing in the configuration looking wrong.
func allowedCrossOriginHosts() []string {
	configured := variableOrDefault("FRONTEND_APP_URL", "")

	hosts := []string{"http://localhost:3000"}
	for _, host := range strings.Split(configured, ",") {
		trimmed := strings.TrimRight(strings.TrimSpace(host), "/")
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
